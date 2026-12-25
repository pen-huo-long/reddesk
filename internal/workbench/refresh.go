package workbench

import (
	"context"
	"errors"
	"sync"
	"time"

	"reddesk/internal/gitlab"
	r "reddesk/internal/redmine"
)

const maxAutoRefreshBackoff = 30 * time.Minute

func (m *Model) effectiveAutoRefreshInterval() time.Duration {
	base := m.autoRefreshInterval
	if base <= 0 {
		return 0
	}
	eff := base
	for i := 0; i < m.autoRefreshFailures && i < 4; i++ {
		eff *= 2
		if eff >= maxAutoRefreshBackoff {
			return maxAutoRefreshBackoff
		}
	}
	return eff
}

func (m *Model) noteAutoRefreshFailure() {
	if m.autoRefreshFailures < 4 {
		m.autoRefreshFailures++
	}
}

// SetAutoRefreshInterval configures the foreground auto-refresh cooldown & fallback interval.
// Setting d <= 0 disables periodic probing completely (zero background goroutines).
func (m *Model) SetAutoRefreshInterval(d time.Duration) {
	if d < 0 {
		d = 0
	}
	m.autoRefreshInterval = d
	m.syncAutoRefreshTimer()
}

// SetWindowActive notifies the workbench when the top-level window gains or loses focus.
func (m *Model) SetWindowActive(active bool) {
	prev := m.windowActive
	m.windowActive = active
	m.syncAutoRefreshTimer()
	if active && !prev {
		m.MaybeRefreshActive()
	}
}

// WindowActive reports whether the top-level window is focused and not minimized.
func (m *Model) WindowActive() bool {
	return m.windowActive && !m.windowMinimized
}

// SetWindowMinimized pauses background polling while the window is minimized.
func (m *Model) SetWindowMinimized(minimized bool) {
	prev := m.windowMinimized
	m.windowMinimized = minimized
	m.syncAutoRefreshTimer()
	if !minimized && prev && m.windowActive {
		m.MaybeRefreshActive()
	}
}

func (m *Model) syncAutoRefreshTimer() {
	if m.autoRefreshCancel != nil {
		m.autoRefreshCancel()
		m.autoRefreshCancel = nil
	}
	interval := m.autoRefreshInterval
	if interval <= 0 || !m.windowActive || m.windowMinimized || m.ctx == nil {
		return
	}
	ctx, cancel := context.WithCancel(m.ctx)
	m.autoRefreshCancel = cancel
	post := m.post
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if post == nil {
					continue
				}
				post(func() {
					m.MaybeRefreshActive()
				})
			}
		}
	}()
}

// MaybeRefreshActive runs a lightweight staleness probe on the currently visible view only.
// Background tabs, minimized windows, and issues currently being edited are skipped.
func (m *Model) MaybeRefreshActive() {
	eff := m.effectiveAutoRefreshInterval()
	if !m.Connected() || eff <= 0 || !m.windowActive || m.windowMinimized {
		return
	}
	if m.IsSearchActive() || (m.NewIssue != nil && m.NewIssue.Open) {
		return
	}
	t := m.ActiveTab()
	if t == nil {
		return
	}
	now := time.Now()
	switch t.Kind {
	case TabDashboard:
		for _, w := range m.Widgets {
			ws := m.WidgetState(w.ID)
			if ws.Busy || ws.LoadingMore || ws.refreshing || (!ws.LastCheckedAt.IsZero() && now.Sub(ws.LastCheckedAt) < eff) {
				continue
			}
			m.refreshWidgetMode(w.ID, true)
		}
	case TabIssue:
		if t.Issue.ID <= 0 || t.Loading || t.JournalEdit != nil {
			return
		}
		if ed := m.EditDrafts[t.Issue.ID]; ed != nil && ed.Open {
			return
		}
		if !t.LastCheckedAt.IsZero() && now.Sub(t.LastCheckedAt) < eff {
			return
		}
		t.LastCheckedAt = now
		m.probeIssueTab(t)
	}
}

func hasActivePipeline(mrs []gitlab.MergeRequest) bool {
	for _, mr := range mrs {
		if mr.HeadPipeline == nil {
			continue
		}
		st := mr.HeadPipeline.Status
		if st == "running" || st == "pending" || st == "preparing" || st == "waiting_for_resource" {
			return true
		}
	}
	return false
}

func (m *Model) probeIssueTab(t *Tab) {
	c := m.client
	gl := m.gitlabClient
	if c == nil || t == nil || t.Issue.ID <= 0 {
		return
	}
	detailSeq := t.detail.seq
	issueID := t.Issue.ID
	knownUpdated := t.Issue.Updated
	branches := append([]string(nil), t.GitLabBranches...)
	cfg := m.GitLabConfig
	needPipePoll := hasActivePipeline(t.GitLabAllMRs)
	ctx, seq := m.autoProbeTask.begin(m.ctx)
	post := m.post

	go func() {
		// 1. Redmine 轻量探测：仅查单个 issue 的 updated_on 摘要
		briefs, probeErr := c.IssueBriefs(ctx, []int{issueID})
		issueChanged := false
		if b, ok := briefs[issueID]; ok && b.Updated != "" && b.Updated != knownUpdated {
			issueChanged = true
		}

		// 2. GitLab 条件探测：利用 ETag/If-None-Match 304 跳过无变更分支
		var glChanged bool
		var branchMRs map[string][]gitlab.MergeRequest
		var primaryMR map[string]gitlab.MergeRequest
		var allMRs []gitlab.MergeRequest
		if gl != nil && len(branches) > 0 && ctx.Err() == nil {
			branchMRs = make(map[string][]gitlab.MergeRequest, len(branches))
			primaryMR = make(map[string]gitlab.MergeRequest, len(branches))
			allMRMap := make(map[int]gitlab.MergeRequest)
			var mu sync.Mutex
			var wg sync.WaitGroup
			sem := make(chan struct{}, gitlabMaxConcurrency)
			for _, br := range branches {
				br := br
				parsed := gitlab.ParseBranch(br, cfg.ProjectAliases)
				wg.Add(1)
				go func() {
					defer wg.Done()
					select {
					case sem <- struct{}{}:
						defer func() { <-sem }()
					case <-ctx.Done():
						return
					}
					mrs, changed, err := gl.BranchMergeRequestsIfModified(ctx, parsed)
					if err != nil {
						return
					}
					mu.Lock()
					defer mu.Unlock()
					if !changed {
						return
					}
					glChanged = true
					branchMRs[br] = mrs
					if p, ok := gitlab.SelectPrimaryMR(mrs); ok {
						primaryMR[br] = p
					}
					for _, mr := range mrs {
						if mr.ID > 0 {
							allMRMap[mr.ID] = mr
						}
					}
				}()
			}
			wg.Wait()
			if glChanged {
				for _, mr := range allMRMap {
					allMRs = append(allMRs, mr)
				}
				gitlab.SortMRsByTime(allMRs, "created_at", true)
				enrichMRPipelines(ctx, gl, allMRs, 20)
				pipeByID := make(map[int]*gitlab.Pipeline, len(allMRs))
				for _, mr := range allMRs {
					if mr.HeadPipeline != nil {
						pipeByID[mr.ID] = mr.HeadPipeline
					}
				}
				for br, list := range branchMRs {
					for i := range list {
						if p, ok := pipeByID[list[i].ID]; ok {
							list[i].HeadPipeline = p
						}
					}
					branchMRs[br] = list
				}
				for br, pmr := range primaryMR {
					if p, ok := pipeByID[pmr.ID]; ok {
						pmr.HeadPipeline = p
						primaryMR[br] = pmr
					}
				}
			}
		}

		post(func() {
			if seq != m.autoProbeTask.seq || m.findTab(t.Key) != t || m.client != c || t.detail.seq != detailSeq || t.Loading || t.JournalEdit != nil {
				return
			}
			if ed := m.EditDrafts[issueID]; ed != nil && ed.Open {
				return
			}
			now := time.Now()
			t.LastCheckedAt = now
			if probeErr != nil {
				if errors.Is(probeErr, r.Status(401)) {
					m.Logout(probeErr.Error())
					return
				}
				m.noteAutoRefreshFailure()
			} else {
				m.autoRefreshFailures = 0
			}
			if issueChanged {
				m.loadTabMode(t, true)
				return
			}
			if glChanged && m.gitlabClient == gl {
				// 合并未变化的分支缓存，避免 304 分支被覆盖为空
				if t.GitLabBranchMRs == nil {
					t.GitLabBranchMRs = make(map[string][]gitlab.MergeRequest)
				}
				if t.GitLabPrimaryMR == nil {
					t.GitLabPrimaryMR = make(map[string]gitlab.MergeRequest)
				}
				for br, list := range branchMRs {
					t.GitLabBranchMRs[br] = list
					delete(t.GitLabPrimaryMR, br)
				}
				for br, pmr := range primaryMR {
					t.GitLabPrimaryMR[br] = pmr
				}
				// 重建去重 MR 列表
				merged := make(map[int]gitlab.MergeRequest)
				for _, list := range t.GitLabBranchMRs {
					for _, mr := range list {
						if mr.ID > 0 {
							merged[mr.ID] = mr
						}
					}
				}
				rebuilt := make([]gitlab.MergeRequest, 0, len(merged))
				for _, mr := range merged {
					rebuilt = append(rebuilt, mr)
				}
				gitlab.SortMRsByTime(rebuilt, "created_at", true)
				t.GitLabAllMRs = rebuilt
				t.LastSyncedAt = now
				t.GitLabVer++
				m.autoRefreshFailures = 0
				return
			}
			if needPipePoll && m.gitlabClient == gl && len(t.GitLabAllMRs) > 0 {
				m.refreshActiveMRPipelines(t, gl)
			}
		})
	}()
}

func (m *Model) refreshActiveMRPipelines(t *Tab, gl gitlabReader) {
	version := t.GitLabVer
	mrs := make([]gitlab.MergeRequest, len(t.GitLabAllMRs))
	copy(mrs, t.GitLabAllMRs)
	ctx, seq := m.autoProbeTask.begin(m.ctx)
	post := m.post
	go func() {
		updated := make(map[int]*gitlab.Pipeline)
		var mu sync.Mutex
		var wg sync.WaitGroup
		for _, mr := range mrs {
			if mr.HeadPipeline == nil || mr.ProjectID <= 0 || mr.IID <= 0 {
				continue
			}
			st := mr.HeadPipeline.Status
			if st != "running" && st != "pending" && st != "preparing" && st != "waiting_for_resource" {
				continue
			}
			mrCopy := mr
			wg.Add(1)
			go func() {
				defer wg.Done()
				if p, err := gl.MergeRequestLatestPipeline(ctx, mrCopy.ProjectID, mrCopy.IID); err == nil && p != nil {
					if p.ID != mrCopy.HeadPipeline.ID || p.Status != mrCopy.HeadPipeline.Status {
						mu.Lock()
						updated[mrCopy.ID] = p
						mu.Unlock()
					}
				}
			}()
		}
		wg.Wait()
		if len(updated) == 0 {
			return
		}
		post(func() {
			if seq != m.autoProbeTask.seq || m.findTab(t.Key) != t || m.gitlabClient != gl || t.GitLabVer != version {
				return
			}
			for i := range t.GitLabAllMRs {
				if p, ok := updated[t.GitLabAllMRs[i].ID]; ok {
					t.GitLabAllMRs[i].HeadPipeline = p
				}
			}
			for br, pmr := range t.GitLabPrimaryMR {
				if p, ok := updated[pmr.ID]; ok {
					pmr.HeadPipeline = p
					t.GitLabPrimaryMR[br] = pmr
				}
			}
			for br, list := range t.GitLabBranchMRs {
				for i := range list {
					if p, ok := updated[list[i].ID]; ok {
						list[i].HeadPipeline = p
					}
				}
				t.GitLabBranchMRs[br] = list
			}
			t.LastSyncedAt = time.Now()
			t.GitLabVer++
		})
	}()
}

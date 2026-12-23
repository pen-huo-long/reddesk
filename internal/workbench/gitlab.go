package workbench

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"reddesk/internal/gitlab"
	r "reddesk/internal/redmine"
	"reddesk/internal/store"
)

const (
	gitlabListerCacheTTL = 5 * time.Minute
	gitlabMaxConcurrency = 6
)

type gitlabReader interface {
	TestConnection(context.Context) (string, error)
	BranchMergeRequests(context.Context, gitlab.ParsedBranch) ([]gitlab.MergeRequest, error)
	BranchMergeRequestsIfModified(context.Context, gitlab.ParsedBranch) ([]gitlab.MergeRequest, bool, error)
	IssueMergeRequests(context.Context, int) ([]gitlab.MergeRequest, error)
	BranchPipelines(context.Context, gitlab.ParsedBranch) ([]gitlab.Pipeline, error)
	MergeRequestLatestPipeline(context.Context, int, int) (*gitlab.Pipeline, error)
	MyMergeRequests(context.Context, string) ([]gitlab.MergeRequest, error)
	MyMergeRequestsIfModified(context.Context, string) ([]gitlab.MergeRequest, bool, error)
	CustomTestJobs(context.Context, []string) ([]gitlab.TestJob, error)
}

// GitLabListerIssue represents the main issue or one of its sub-tasks inside the MR lister modal.
type GitLabListerIssue struct {
	ID    int
	Title string
}

// GitLabListerCache keeps fetched MR aggregation results for 5 minutes per main issue.
type GitLabListerCache struct {
	Issues     []GitLabListerIssue
	MRsByIssue map[int][]gitlab.MergeRequest
	AllMRs     []gitlab.MergeRequest
	Stats      map[string]int
	Err        string
	FetchedAt  time.Time
}

// GitLabListerState holds UI state for the "关联 MR" popup.
type GitLabListerState struct {
	Open          bool
	IssueID       int
	Loading       bool
	Err           string
	AuthErrStatus int
	AuthErrMsg    string
	Issues        []GitLabListerIssue
	MRsByIssue    map[int][]gitlab.MergeRequest
	AllMRs        []gitlab.MergeRequest
	Stats         map[string]int
	StateFilter   string
	SubFilter     string
	SortKey       string
	SortAsc       bool
	FetchedAt     time.Time
}

// SetGitLabFixture injects a synthetic GitLab client for mock/headless builds.
func (m *Model) SetGitLabFixture(c *gitlab.Client, cfg gitlab.Config) {
	m.gitlabFixture = c
	m.gitlabFixtureCfg = cfg
	if c != nil {
		m.gitlabClient = c
		m.GitLabConfig = cfg
	}
}

// GitLabConfigured reports whether a GitLab client is ready to execute queries.
func (m *Model) GitLabConfigured() bool {
	return m.gitlabClient != nil
}

func enrichMRPipelines(ctx context.Context, client gitlabReader, mrs []gitlab.MergeRequest, maxCount int) {
	pipeByMR := make(map[int]*gitlab.Pipeline)
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, gitlabMaxConcurrency)
	limit := 0
	for _, mr := range mrs {
		if mr.HeadPipeline != nil || mr.ID <= 0 || mr.ProjectID <= 0 || mr.IID <= 0 {
			continue
		}
		if maxCount > 0 && limit >= maxCount {
			break
		}
		limit++
		mrCopy := mr
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}
			if p, err := client.MergeRequestLatestPipeline(ctx, mrCopy.ProjectID, mrCopy.IID); err == nil && p != nil {
				mu.Lock()
				pipeByMR[mrCopy.ID] = p
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if len(pipeByMR) > 0 {
		for i := range mrs {
			if p, ok := pipeByMR[mrs[i].ID]; ok {
				mrs[i].HeadPipeline = p
			}
		}
	}
}

func (m *Model) reloadOpenIssueGitLab() {
	for _, t := range m.Tabs {
		if t.Kind == TabIssue && t.Issue.ID > 0 {
			m.LoadTabGitLab(t)
		}
	}
	m.RefreshGitLabWidgets()
}

func (m *Model) loadGitLabConfig(base string, userID int) {
	if m.gitlabFixture != nil {
		m.gitlabClient = m.gitlabFixture
		m.GitLabConfig = m.gitlabFixtureCfg
		m.GitLabTokenSaved = true
		return
	}
	cfg := gitlab.DefaultConfig()
	f, err := store.GitLabAccount(base, userID)
	if err == nil {
		m.gitlabFile = f
		if loaded, lerr := f.Load(); lerr == nil {
			cfg = loaded
		}
	}
	m.GitLabConfig = cfg
	m.gitlabAccountKey = store.GitLabAccountKey(base, userID)
	accountKey := m.gitlabAccountKey
	ctx, seq := m.gitlabTestTask.begin(m.ctx)
	post := m.post
	go func() {
		tok := store.LoadGitLabToken(ctx, accountKey)
		post(func() {
			if seq != m.gitlabTestTask.seq || !m.Connected() || m.gitlabAccountKey != accountKey {
				return
			}
			m.GitLabToken = tok
			m.GitLabTokenSaved = tok != ""
			if cfg.Enabled() {
				if c, cerr := gitlab.New(cfg, tok); cerr == nil {
					m.gitlabClient = c
					m.reloadOpenIssueGitLab()
				}
			}
		})
	}()
}

// SaveGitLabConfig persists non-secret settings and updates the keyring token when modified.
func (m *Model) SaveGitLabConfig(cfg gitlab.Config, token string, tokenChanged bool) error {
	if cfg.Enabled() {
		if err := gitlab.ValidateConfig(cfg); err != nil {
			return err
		}
	}
	if len(cfg.BranchPrefixes) == 0 {
		cfg.BranchPrefixes = []string{"hotfix", "feature"}
	}
	if strings.TrimSpace(cfg.CustomTestBranchVar) == "" {
		cfg.CustomTestBranchVar = "BRANCH"
	}
	if m.gitlabFile != "" && m.gitlabFixture == nil {
		if err := m.gitlabFile.Save(cfg); err != nil {
			return errors.New("保存 GitLab 配置失败")
		}
	}
	m.GitLabConfig = cfg
	effectiveTok := m.GitLabToken
	if tokenChanged {
		effectiveTok = strings.TrimSpace(token)
		m.GitLabToken = effectiveTok
		m.GitLabTokenSaved = effectiveTok != ""
		if m.gitlabFixture == nil && m.gitlabAccountKey != "" {
			key := m.gitlabAccountKey
			tokCopy := effectiveTok
			ctx := m.ctx
			post := m.post
			go func() {
				var err error
				if tokCopy == "" {
					err = store.ClearGitLabToken(ctx, key)
				} else {
					err = store.SaveGitLabToken(ctx, key, tokCopy)
				}
				if err != nil && post != nil {
					post(func() {
						m.GitLabTestErr = err.Error()
					})
				}
			}()
		}
	}
	m.gitlabListerCache = make(map[int]*GitLabListerCache)
	if !cfg.Enabled() {
		m.gitlabClient = nil
		for _, t := range m.Tabs {
			clearTabGitLab(t)
		}
		return nil
	}
	c, err := gitlab.New(cfg, effectiveTok)
	if err != nil {
		return err
	}
	if m.gitlabFixture != nil && cfg.URL == m.gitlabFixtureCfg.URL {
		m.gitlabClient = m.gitlabFixture
		m.gitlabFixtureCfg = cfg
	} else {
		m.gitlabClient = c
	}
	if t := m.ActiveTab(); t != nil && t.Kind == TabIssue && t.Issue.ID > 0 {
		m.LoadTabGitLab(t)
	}
	m.RefreshGitLabWidgets()
	return nil
}

// ClearGitLabToken removes the stored GitLab PAT from memory and keyring.
func (m *Model) ClearGitLabToken() {
	m.GitLabToken = ""
	m.GitLabTokenSaved = false
	m.gitlabListerCache = make(map[int]*GitLabListerCache)
	if m.gitlabFixture == nil && m.gitlabAccountKey != "" {
		key := m.gitlabAccountKey
		ctx := m.ctx
		go func() {
			_ = store.ClearGitLabToken(ctx, key)
		}()
	}
	if m.GitLabConfig.Enabled() {
		if c, err := gitlab.New(m.GitLabConfig, ""); err == nil {
			m.gitlabClient = c
		}
	}
}

// TestGitLabConnection tests the candidate config and token asynchronously.
func (m *Model) TestGitLabConnection(cfg gitlab.Config, token string, useSavedToken bool) {
	if m.gitlabFixture != nil && cfg.URL == m.gitlabFixtureCfg.URL {
		m.GitLabTestBusy = true
		m.GitLabTestMsg = ""
		m.GitLabTestErr = ""
		ctx, seq := m.gitlabTestTask.begin(m.ctx)
		client := m.gitlabFixture
		post := m.post
		go func() {
			msg, err := client.TestConnection(ctx)
			post(func() {
				if seq != m.gitlabTestTask.seq {
					return
				}
				m.GitLabTestBusy = false
				if err != nil {
					m.GitLabTestErr = err.Error()
					return
				}
				m.GitLabTestMsg = msg
			})
		}()
		return
	}
	tok := strings.TrimSpace(token)
	if useSavedToken {
		tok = m.GitLabToken
	}
	c, err := gitlab.New(cfg, tok)
	if err != nil {
		m.GitLabTestBusy = false
		m.GitLabTestMsg = ""
		m.GitLabTestErr = err.Error()
		return
	}
	m.GitLabTestBusy = true
	m.GitLabTestMsg = ""
	m.GitLabTestErr = ""
	ctx, seq := m.gitlabTestTask.begin(m.ctx)
	post := m.post
	go func() {
		msg, terr := c.TestConnection(ctx)
		post(func() {
			if seq != m.gitlabTestTask.seq {
				return
			}
			m.GitLabTestBusy = false
			if terr != nil {
				m.GitLabTestErr = terr.Error()
				return
			}
			m.GitLabTestMsg = msg
		})
	}()
}

func clearTabGitLab(t *Tab) {
	t.gitlabTask.stop()
	t.GitLabBranches = nil
	t.GitLabBranchMRs = nil
	t.GitLabPrimaryMR = nil
	t.GitLabAllMRs = nil
	t.GitLabTests = nil
	t.GitLabLoading = false
	t.GitLabErr = ""
	t.GitLabVer++
}

func extractIssueBranches(issue r.Issue, cfg gitlab.Config) []string {
	prefixes := cfg.NormalizedPrefixes()
	var raw []string
	for _, f := range issue.Fields {
		if strings.TrimSpace(f.Name) == "分支名称" {
			if s, ok := f.Value.(string); ok {
				raw = append(raw, gitlab.ExtractBranchesFromField(s, prefixes)...)
			}
		}
	}
	raw = append(raw, gitlab.ExtractBranches(issue.Description, prefixes)...)
	for _, j := range issue.Journals {
		if strings.TrimSpace(j.Notes) != "" {
			raw = append(raw, gitlab.ExtractBranches(j.Notes, prefixes)...)
		}
	}
	return gitlab.DedupeStrings(raw)
}

// LoadTabGitLab extracts branches from an issue tab and fetches linked MRs and tests/pipelines.
func (m *Model) LoadTabGitLab(t *Tab) {
	if t == nil || t.Kind != TabIssue || t.Issue.ID <= 0 {
		return
	}
	client := m.gitlabClient
	if client == nil {
		clearTabGitLab(t)
		return
	}
	cfg := m.GitLabConfig
	branches := extractIssueBranches(t.Issue, cfg)
	if len(branches) == 0 {
		clearTabGitLab(t)
		return
	}
	ctx, seq := t.gitlabTask.begin(m.ctx)
	t.GitLabBranches = branches
	t.GitLabLoading = true
	t.GitLabErr = ""
	t.GitLabVer++
	post := m.post

	go func() {
		branchMRs := make(map[string][]gitlab.MergeRequest, len(branches))
		primaryMR := make(map[string]gitlab.MergeRequest, len(branches))
		allMRMap := make(map[int]gitlab.MergeRequest)
		var mu sync.Mutex
		var errs []string
		sem := make(chan struct{}, gitlabMaxConcurrency)
		var wg sync.WaitGroup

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
				mrs, err := client.BranchMergeRequests(ctx, parsed)
				mu.Lock()
				defer mu.Unlock()
				if err != nil {
					errs = append(errs, err.Error())
					return
				}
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

		var allMRs []gitlab.MergeRequest
		for _, mr := range allMRMap {
			allMRs = append(allMRs, mr)
		}
		gitlab.SortMRsByTime(allMRs, "created_at", true)

		var tests []gitlab.TestJob
		if ctx.Err() == nil {
			// 为每条尚未携带 head_pipeline 的 MR 补齐最新流水线状态
			pipeByMR := make(map[int]*gitlab.Pipeline, len(allMRs))
			var pmu sync.Mutex
			var pwg sync.WaitGroup
			for _, mr := range allMRs {
				if mr.HeadPipeline != nil || mr.ID <= 0 {
					continue
				}
				mrCopy := mr
				pwg.Add(1)
				go func() {
					defer pwg.Done()
					select {
					case sem <- struct{}{}:
						defer func() { <-sem }()
					case <-ctx.Done():
						return
					}
					var latest *gitlab.Pipeline
					if mrCopy.ProjectID > 0 && mrCopy.IID > 0 {
						if p, err := client.MergeRequestLatestPipeline(ctx, mrCopy.ProjectID, mrCopy.IID); err == nil {
							latest = p
						}
					}
					if latest == nil && mrCopy.SourceBranch != "" {
						parsed := gitlab.ParseBranch(mrCopy.SourceBranch, cfg.ProjectAliases)
						if ps, err := client.BranchPipelines(ctx, parsed); err == nil && len(ps) > 0 {
							p := ps[0]
							latest = &p
						}
					}
					if latest != nil {
						pmu.Lock()
						pipeByMR[mrCopy.ID] = latest
						pmu.Unlock()
					}
				}()
			}
			pwg.Wait()
			if len(pipeByMR) > 0 {
				for i := range allMRs {
					if p, ok := pipeByMR[allMRs[i].ID]; ok {
						allMRs[i].HeadPipeline = p
					}
				}
				for br, list := range branchMRs {
					for i := range list {
						if p, ok := pipeByMR[list[i].ID]; ok {
							list[i].HeadPipeline = p
						}
					}
					branchMRs[br] = list
				}
				for br, pmr := range primaryMR {
					if p, ok := pipeByMR[pmr.ID]; ok {
						pmr.HeadPipeline = p
						primaryMR[br] = pmr
					}
				}
			}

			if strings.TrimSpace(cfg.CustomTestURL) != "" {
				jobs, err := client.CustomTestJobs(ctx, branches)
				if err != nil {
					errs = append(errs, err.Error())
				} else {
					tests = jobs
					sort.SliceStable(tests, func(i, j int) bool {
						ti, _ := time.Parse(time.RFC3339, tests[i].CreationTime)
						tj, _ := time.Parse(time.RFC3339, tests[j].CreationTime)
						return ti.Before(tj)
					})
				}
			}
		}

		errText := ""
		if len(errs) > 0 && len(allMRs) == 0 && len(tests) == 0 {
			errText = errs[0]
		}
		post(func() {
			if seq != t.gitlabTask.seq || m.findTab(t.Key) != t || m.gitlabClient != client {
				return
			}
			t.GitLabLoading = false
			t.GitLabErr = errText
			t.GitLabBranchMRs = branchMRs
			t.GitLabPrimaryMR = primaryMR
			t.GitLabAllMRs = allMRs
			t.GitLabTests = tests
			t.GitLabVer++
		})
	}()
}

func collectListerIssues(issue r.Issue) []GitLabListerIssue {
	seen := make(map[int]bool)
	var out []GitLabListerIssue
	if issue.ID > 0 {
		seen[issue.ID] = true
		out = append(out, GitLabListerIssue{ID: issue.ID, Title: issue.Subject})
	}
	for _, ch := range issue.Children {
		if ch.ID <= 0 || seen[ch.ID] {
			continue
		}
		seen[ch.ID] = true
		out = append(out, GitLabListerIssue{ID: ch.ID, Title: ch.Subject})
	}
	return out
}

func defaultListerState(stats map[string]int) string {
	if stats["opened"] > 0 {
		return "opened"
	}
	return "total"
}

// OpenGitLabLister opens the aggregated MR modal for issue and all of its direct children.
func (m *Model) OpenGitLabLister(issue r.Issue, forceRefresh bool) {
	issues := collectListerIssues(issue)
	if !forceRefresh && m.gitlabListerCache != nil {
		if cached, ok := m.gitlabListerCache[issue.ID]; ok && time.Since(cached.FetchedAt) < gitlabListerCacheTTL {
			m.GitLabLister = &GitLabListerState{
				Open:        true,
				IssueID:     issue.ID,
				Issues:      cached.Issues,
				MRsByIssue:  cached.MRsByIssue,
				AllMRs:      cached.AllMRs,
				Stats:       cached.Stats,
				Err:         cached.Err,
				StateFilter: defaultListerState(cached.Stats),
				SortKey:     "updated_at",
				SortAsc:     false,
				FetchedAt:   cached.FetchedAt,
			}
			return
		}
	}
	st := &GitLabListerState{
		Open:        true,
		IssueID:     issue.ID,
		Issues:      issues,
		MRsByIssue:  make(map[int][]gitlab.MergeRequest),
		Stats:       make(map[string]int),
		StateFilter: "total",
		SortKey:     "updated_at",
		SortAsc:     false,
	}
	m.GitLabLister = st
	client := m.gitlabClient
	if client == nil {
		st.Err = "尚未配置 GitLab 实例地址与项目，请在设置中完成配置"
		return
	}
	if len(issues) == 0 {
		st.Err = "当前页面未找到可查询的工单编号"
		return
	}
	st.Loading = true
	ctx, seq := m.gitlabListerTask.begin(m.ctx)
	reqCtx, reqCancel := context.WithCancel(ctx)
	post := m.post
	go func() {
		defer reqCancel()
		mrsByIssue := make(map[int][]gitlab.MergeRequest)
		allMRMap := make(map[int]gitlab.MergeRequest)
		var authCode int
		var authMsg string
		var firstErr string
		var mu sync.Mutex
		sem := make(chan struct{}, gitlabMaxConcurrency)
		var wg sync.WaitGroup

		for _, it := range issues {
			it := it
			wg.Add(1)
			go func() {
				defer wg.Done()
				select {
				case sem <- struct{}{}:
					defer func() { <-sem }()
				case <-reqCtx.Done():
					return
				}
				mrs, err := client.IssueMergeRequests(reqCtx, it.ID)
				mu.Lock()
				defer mu.Unlock()
				if err != nil {
					if errors.Is(err, context.Canceled) {
						return
					}
					var se gitlab.StatusError
					if errors.As(err, &se) && (se.Code == http.StatusUnauthorized || se.Code == http.StatusForbidden || se.Code == http.StatusNotFound) {
						if authCode == 0 {
							authCode = se.Code
							authMsg = se.Error()
							reqCancel()
						}
						return
					}
					if firstErr == "" {
						firstErr = err.Error()
					}
					return
				}
				if len(mrs) > 0 {
					mrsByIssue[it.ID] = mrs
					for _, mr := range mrs {
						if mr.ID > 0 {
							allMRMap[mr.ID] = mr
						} else {
							allMRMap[-len(allMRMap)-1] = mr
						}
					}
				}
			}()
		}
		wg.Wait()

		var allMRs []gitlab.MergeRequest
		stats := map[string]int{"total": 0}
		for _, mr := range allMRMap {
			allMRs = append(allMRs, mr)
			stats["total"]++
			stats[mr.State]++
		}
		gitlab.SortMRsByTime(allMRs, "updated_at", false)
		// 为最多前 20 条 opened 且缺少 head_pipeline 的 MR 补齐最新流水线状态
		if authCode == 0 && ctx.Err() == nil {
			pipeByMR := make(map[int]*gitlab.Pipeline)
			var pmu sync.Mutex
			var pwg sync.WaitGroup
			limit := 0
			for _, mr := range allMRs {
				if mr.State != "opened" || mr.HeadPipeline != nil || mr.ID <= 0 || mr.ProjectID <= 0 || mr.IID <= 0 {
					continue
				}
				if limit >= 20 {
					break
				}
				limit++
				mrCopy := mr
				pwg.Add(1)
				go func() {
					defer pwg.Done()
					select {
					case sem <- struct{}{}:
						defer func() { <-sem }()
					case <-ctx.Done():
						return
					}
					if p, err := client.MergeRequestLatestPipeline(ctx, mrCopy.ProjectID, mrCopy.IID); err == nil && p != nil {
						pmu.Lock()
						pipeByMR[mrCopy.ID] = p
						pmu.Unlock()
					}
				}()
			}
			pwg.Wait()
			if len(pipeByMR) > 0 {
				for i := range allMRs {
					if p, ok := pipeByMR[allMRs[i].ID]; ok {
						allMRs[i].HeadPipeline = p
					}
				}
				for issueID, list := range mrsByIssue {
					for i := range list {
						if p, ok := pipeByMR[list[i].ID]; ok {
							list[i].HeadPipeline = p
						}
					}
					mrsByIssue[issueID] = list
				}
			}
		}
		now := time.Now()

		post(func() {
			if seq != m.gitlabListerTask.seq || m.GitLabLister == nil || m.gitlabClient != client {
				return
			}
			m.GitLabLister.Loading = false
			if authCode != 0 {
				m.GitLabLister.AuthErrStatus = authCode
				m.GitLabLister.AuthErrMsg = authMsg
				return
			}
			m.GitLabLister.MRsByIssue = mrsByIssue
			m.GitLabLister.AllMRs = allMRs
			m.GitLabLister.Stats = stats
			m.GitLabLister.Err = firstErr
			m.GitLabLister.FetchedAt = now
			m.GitLabLister.StateFilter = defaultListerState(stats)
			m.GitLabLister.SubFilter = ""
			if m.gitlabListerCache == nil {
				m.gitlabListerCache = make(map[int]*GitLabListerCache)
			}
			m.gitlabListerCache[issue.ID] = &GitLabListerCache{
				Issues:     issues,
				MRsByIssue: mrsByIssue,
				AllMRs:     allMRs,
				Stats:      stats,
				Err:        firstErr,
				FetchedAt:  now,
			}
		})
	}()
}

// CloseGitLabLister closes the modal and cancels any in-flight aggregation request.
func (m *Model) CloseGitLabLister() {
	m.gitlabListerTask.stop()
	if m.GitLabLister != nil {
		m.GitLabLister.Open = false
		m.GitLabLister.Loading = false
	}
}

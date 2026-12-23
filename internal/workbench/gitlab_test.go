package workbench

import (
	"context"
	"sync"
	"testing"
	"time"

	"reddesk/internal/gitlab"
	r "reddesk/internal/redmine"
	"reddesk/internal/store"
)

type fakeGitLabReader struct {
	mu          sync.Mutex
	branchCalls int
	issueCalls  int
	branchMRs   map[string][]gitlab.MergeRequest
	issueMRs    map[int][]gitlab.MergeRequest
	issueErr    error
	pipes       []gitlab.Pipeline
	tests       []gitlab.TestJob
}

func (f *fakeGitLabReader) TestConnection(context.Context) (string, error) {
	return "连接成功：Demo", nil
}

func (f *fakeGitLabReader) BranchMergeRequests(_ context.Context, p gitlab.ParsedBranch) ([]gitlab.MergeRequest, error) {
	f.mu.Lock()
	f.branchCalls++
	mrs := f.branchMRs[p.BranchName]
	f.mu.Unlock()
	return mrs, nil
}

func (f *fakeGitLabReader) BranchMergeRequestsIfModified(ctx context.Context, p gitlab.ParsedBranch) ([]gitlab.MergeRequest, bool, error) {
	mrs, err := f.BranchMergeRequests(ctx, p)
	return mrs, false, err
}

func (f *fakeGitLabReader) IssueMergeRequests(_ context.Context, issueID int) ([]gitlab.MergeRequest, error) {
	f.mu.Lock()
	f.issueCalls++
	err := f.issueErr
	mrs := f.issueMRs[issueID]
	f.mu.Unlock()
	return mrs, err
}

func (f *fakeGitLabReader) BranchPipelines(context.Context, gitlab.ParsedBranch) ([]gitlab.Pipeline, error) {
	return f.pipes, nil
}

func (f *fakeGitLabReader) MergeRequestLatestPipeline(context.Context, int, int) (*gitlab.Pipeline, error) {
	if len(f.pipes) == 0 {
		return nil, nil
	}
	p := f.pipes[0]
	return &p, nil
}

func (f *fakeGitLabReader) MyMergeRequests(_ context.Context, scope string) ([]gitlab.MergeRequest, error) {
	if scope == "assigned" {
		return []gitlab.MergeRequest{{ID: 201, IID: 21, ProjectID: 7, State: "opened", Title: "#8042 my assigned MR", SourceBranch: "feature/demo-1", MyAssigned: true}}, nil
	}
	return []gitlab.MergeRequest{
		{ID: 201, IID: 21, ProjectID: 7, State: "opened", Title: "#8042 my assigned MR", SourceBranch: "feature/demo-1", MyAssigned: true, MyAuthored: true},
		{ID: 202, IID: 22, ProjectID: 7, State: "opened", Title: "#8031 my review MR", SourceBranch: "hotfix/demo-2", MyReviewer: true},
	}, nil
}

func (f *fakeGitLabReader) MyMergeRequestsIfModified(ctx context.Context, scope string) ([]gitlab.MergeRequest, bool, error) {
	mrs, err := f.MyMergeRequests(ctx, scope)
	return mrs, false, err
}

func (f *fakeGitLabReader) CustomTestJobs(context.Context, []string) ([]gitlab.TestJob, error) {
	return f.tests, nil
}

func waitDelivered(t *testing.T, ch chan func()) {
	t.Helper()
	deadline := time.After(2 * time.Second)
	for {
		select {
		case fn := <-ch:
			fn()
			return
		case <-deadline:
			t.Fatal("timed out waiting for posted callback")
		}
	}
}

func TestLoadTabGitLabAndLister(t *testing.T) {
	ch := make(chan func(), 16)
	post := func(fn func()) bool {
		ch <- fn
		return true
	}
	m := New(t.Context(), post, "https://redmine.example.org", "key", nil)
	fake := &fakeGitLabReader{
		branchMRs: map[string][]gitlab.MergeRequest{
			"feature/demo-1": {
				{ID: 101, IID: 11, ProjectID: 7, State: "opened", SourceBranch: "feature/demo-1", Title: "MR 1", WebURL: "https://gitlab.example.org/mr/101"},
			},
		},
		issueMRs: map[int][]gitlab.MergeRequest{
			1: {{ID: 101, State: "opened", SourceBranch: "feature/demo-1", Assignee: &gitlab.UserRef{Name: "A"}, BlockingDiscussionsResolved: true}},
			2: {{ID: 102, State: "merged", SourceBranch: "hotfix/demo-2"}},
		},
		pipes: []gitlab.Pipeline{{ID: 50, Status: "success", Ref: "feature/demo-1"}},
	}
	m.gitlabClient = fake
	m.GitLabConfig = gitlab.DefaultConfig()
	m.GitLabConfig.URL = "https://gitlab.example.org"
	m.GitLabConfig.DefaultProject = "7"

	tab := &Tab{
		Key:  "issue:1",
		Kind: TabIssue,
		Issue: r.Issue{
			ID:          1,
			Subject:     "主任务",
			Description: "关联分支 feature/demo-1，忽略 <code>feature/ignored</code>",
			Children:    []r.ChildIssue{{ID: 2, Subject: "子任务"}},
		},
	}
	m.Tabs = []*Tab{tab}

	m.LoadTabGitLab(tab)
	waitDelivered(t, ch)
	if len(tab.GitLabBranches) != 1 || tab.GitLabBranches[0] != "feature/demo-1" {
		t.Fatalf("unexpected extracted branches: %v", tab.GitLabBranches)
	}
	if len(tab.GitLabAllMRs) != 1 || tab.GitLabAllMRs[0].ID != 101 {
		t.Fatalf("unexpected tab MRs: %+v", tab.GitLabAllMRs)
	}
	if tab.GitLabAllMRs[0].HeadPipeline == nil || tab.GitLabAllMRs[0].HeadPipeline.ID != 50 {
		t.Fatalf("expected head pipeline 50 on MR, got %+v", tab.GitLabAllMRs[0].HeadPipeline)
	}

	// Open lister -> fetches both #1 and #2, defaults to opened
	m.OpenGitLabLister(tab.Issue, false)
	waitDelivered(t, ch)
	if m.GitLabLister.Stats["total"] != 2 || m.GitLabLister.Stats["opened"] != 1 || m.GitLabLister.StateFilter != "opened" {
		t.Fatalf("unexpected lister state: %+v", m.GitLabLister)
	}
	callsAfterFirst := fake.issueCalls

	// Re-open without forceRefresh -> hits 5m cache
	m.OpenGitLabLister(tab.Issue, false)
	if fake.issueCalls != callsAfterFirst {
		t.Fatalf("expected cache hit without new calls, got %d vs %d", fake.issueCalls, callsAfterFirst)
	}

	// Auth error aborts and sets AuthErrStatus
	fake.issueErr = gitlab.StatusError{Code: 401}
	m.OpenGitLabLister(tab.Issue, true)
	waitDelivered(t, ch)
	if m.GitLabLister.AuthErrStatus != 401 {
		t.Fatalf("expected AuthErrStatus 401, got %d", m.GitLabLister.AuthErrStatus)
	}
}

func TestDashboardMyMRsWidget(t *testing.T) {
	ch := make(chan func(), 16)
	post := func(fn func()) bool {
		ch <- fn
		return true
	}
	m := New(t.Context(), post, "https://redmine.example.org", "key", nil)
	rc, err := r.New("https://redmine.example.org", "key")
	if err != nil {
		t.Fatal(err)
	}
	m.client = rc
	fake := &fakeGitLabReader{
		pipes: []gitlab.Pipeline{{ID: 88, Status: "running"}},
	}
	m.gitlabClient = fake
	m.GitLabConfig = gitlab.DefaultConfig()
	m.GitLabConfig.URL = "https://gitlab.example.org"

	ok := m.AddWidget(store.Widget{
		ID:    "builtin:my_mrs",
		Kind:  store.WidgetMyMRs,
		Title: "我的 MR",
	})
	if !ok {
		t.Fatal("failed to add my_mrs widget")
	}
	waitDelivered(t, ch)
	ws := m.WidgetState("builtin:my_mrs")
	if ws.Total != 2 || len(ws.MRs) != 2 {
		t.Fatalf("expected 2 MRs, got total=%d len=%d err=%q", ws.Total, len(ws.MRs), ws.Err)
	}
	if ws.MRs[0].HeadPipeline == nil || ws.MRs[0].HeadPipeline.ID != 88 {
		t.Fatalf("expected head pipeline 88, got %+v", ws.MRs[0].HeadPipeline)
	}
	all, authored, assigned, reviewer := ws.MRCounts()
	if all != 2 || authored != 1 || assigned != 1 || reviewer != 1 {
		t.Fatalf("expected counts (2,1,1,1), got (%d,%d,%d,%d)", all, authored, assigned, reviewer)
	}
	prevVer := ws.ListVersion
	if !m.UpdateWidgetMRScope("builtin:my_mrs", "assigned") {
		t.Fatal("failed to update MR scope")
	}
	if ws.ListVersion <= prevVer {
		t.Fatalf("expected scope switch to bump ListVersion without reload, got %d vs %d", ws.ListVersion, prevVer)
	}
	filtered := ws.FilteredMRs("assigned")
	if len(filtered) != 1 || filtered[0].ID != 201 {
		t.Fatalf("expected 1 assigned MR (201), got %+v", filtered)
	}
	if a2, _, _, _ := ws.MRCounts(); a2 != 2 {
		t.Fatalf("expected full MR counts preserved after scope switch, got %d", a2)
	}
}

func TestAutoRefreshCooldownAndInactive(t *testing.T) {
	ch := make(chan func(), 16)
	post := func(fn func()) bool {
		ch <- fn
		return true
	}
	m := New(t.Context(), post, "https://redmine.example.org", "key", nil)
	rc, err := r.New("https://redmine.example.org", "key")
	if err != nil {
		t.Fatal(err)
	}
	m.client = rc
	fake := &fakeGitLabReader{
		branchMRs: map[string][]gitlab.MergeRequest{
			"feature/demo-1": {{ID: 101, IID: 11, ProjectID: 7, State: "opened", SourceBranch: "feature/demo-1"}},
		},
	}
	m.gitlabClient = fake
	m.SetAutoRefreshInterval(5 * time.Minute)
	defer m.SetAutoRefreshInterval(0)

	tab := &Tab{
		Key:            "issue:1",
		Kind:           TabIssue,
		Issue:          r.Issue{ID: 1, Subject: "Test", Updated: "2026-12-22T00:00:00Z"},
		GitLabBranches: []string{"feature/demo-1"},
		LastCheckedAt:  time.Now(),
	}
	m.Tabs = []*Tab{tab}
	m.ActiveKey = tab.Key

	// Within 5m cooldown -> skipped
	m.MaybeRefreshActive()
	if fake.branchCalls != 0 {
		t.Fatalf("expected cooldown to skip probe, got %d calls", fake.branchCalls)
	}

	// Inactive window -> skipped even when stale
	tab.LastCheckedAt = time.Now().Add(-10 * time.Minute)
	m.SetWindowActive(false)
	m.MaybeRefreshActive()
	if fake.branchCalls != 0 {
		t.Fatalf("expected inactive window to skip probe, got %d calls", fake.branchCalls)
	}

	// Back to active -> triggers probe once
	m.SetWindowActive(true)
	waitDelivered(t, ch)
	if fake.branchCalls != 1 {
		t.Fatalf("expected 1 probe call on reactivate, got %d", fake.branchCalls)
	}
}

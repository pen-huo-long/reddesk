package workbench

import (
	"context"
	"testing"

	"reddesk/internal/gitlab"
	r "reddesk/internal/redmine"
	"reddesk/internal/store"
)

type changedIssueReader struct{ *stub }

func (*changedIssueReader) IssueBriefs(context.Context, []int) (map[int]r.IssueBrief, error) {
	return map[int]r.IssueBrief{1: {ID: 1, Updated: "v2"}}, nil
}

func (*changedIssueReader) Issue(context.Context, int) (r.Issue, error) {
	return r.Issue{ID: 1, Subject: "remote", Updated: "v2"}, nil
}

func issueTab(m *Model) *Tab {
	tab := &Tab{Key: "issue:1", Kind: TabIssue, Row: r.Row{ID: 1}, Issue: r.Issue{ID: 1, Subject: "old", Updated: "v1"}}
	m.Tabs = []*Tab{tab}
	m.ActiveKey = tab.Key
	return tab
}

func TestManualRefreshSupersedesProbe(t *testing.T) {
	m, next := setup(t)
	m.client = &changedIssueReader{&stub{}}
	tab := issueTab(m)
	m.probeIssueTab(tab)
	probe := next()
	m.ReloadTab(tab.Key)
	manual := next()
	probe()
	manual()
	if tab.Loading || tab.Issue.Subject != "remote" {
		t.Fatal("stale probe interrupted manual refresh")
	}
}

func TestChecklistRefreshKeepsSnapshotConsistent(t *testing.T) {
	m, next := setup(t)
	m.client = &changedIssueReader{&stub{}}
	tab := issueTab(m)
	tab.Issue.Checklists = []r.ChecklistItem{{ID: 7}}
	m.ToggleChecklist(1, 7, true)
	next()()
	if tab.Issue.Updated != "v1" {
		t.Fatal("advanced version before replacing fields")
	}
	next()()
	if tab.Issue.Subject != "remote" || tab.Issue.Updated != "v2" || len(tab.Issue.Checklists) != 0 {
		t.Fatal("inconsistent snapshot")
	}
}

func TestCommentAckPreservesLaterEdits(t *testing.T) {
	for _, tc := range []struct{ edit, want string }{{"sent", ""}, {"sent plus", " plus"}, {"replacement", "replacement"}} {
		m, next := setup(t)
		d := m.CommentDraft(1)
		d.Notes = "sent"
		d.Attachments = []DraftAttachment{{ID: 1, Token: "done"}}
		m.SubmitComment(1)
		ack := next()
		d.Notes = tc.edit
		d.Attachments = append(d.Attachments, DraftAttachment{ID: 2, Uploading: true})
		ack()
		if d.Submitting || d.Notes != tc.want || len(d.Attachments) != 1 || d.Attachments[0].ID != 2 {
			t.Fatalf("draft after ack: %+v", d)
		}
	}
}

func TestSilentRefreshAndPagination(t *testing.T) {
	m, next := setup(t)
	m.Widgets = []store.Widget{{ID: "a", Kind: store.WidgetAssigned}}
	m.RefreshWidget("a")
	next()()
	w := m.WidgetState("a")
	m.LoadMoreWidget("a")
	page := next()
	m.refreshWidgetMode("a", true)
	page()
	if w.LoadingMore || len(w.Rows) != 2 {
		t.Fatal("lost pending page")
	}
	m.refreshWidgetMode("a", true)
	next()()
	if len(w.Rows) != 2 || w.Offset != 3 || w.refreshing {
		t.Fatal("silent refresh dropped loaded range")
	}
}

type emptyBranchReader struct{ *fakeGitLabReader }

func (*emptyBranchReader) BranchMergeRequestsIfModified(_ context.Context, b gitlab.ParsedBranch) ([]gitlab.MergeRequest, bool, error) {
	return nil, b.BranchName == "gone", nil
}

func TestChangedEmptyBranchClearsPrimary(t *testing.T) {
	m, next := setup(t)
	tab := issueTab(m)
	m.gitlabClient = &emptyBranchReader{&fakeGitLabReader{}}
	tab.GitLabBranches = []string{"gone", "kept"}
	tab.GitLabPrimaryMR = map[string]gitlab.MergeRequest{"gone": {ID: 1}, "kept": {ID: 2}}
	tab.GitLabBranchMRs = map[string][]gitlab.MergeRequest{"gone": {{ID: 1}}, "kept": {{ID: 2}}}
	m.probeIssueTab(tab)
	next()()
	if len(tab.GitLabPrimaryMR) != 1 || tab.GitLabPrimaryMR["kept"].ID != 2 || len(tab.GitLabAllMRs) != 1 {
		t.Fatal("incorrect branch merge")
	}
}

type deniedReader struct{ *stub }

func (*deniedReader) IssueBriefs(context.Context, []int) (map[int]r.IssueBrief, error) {
	return nil, r.Status(403)
}

func TestRefRequestFailureIsNotMissing(t *testing.T) {
	m, next := setup(t)
	m.client = &deniedReader{&stub{}}
	m.EnsureIssueRefs([]int{9}, 0)
	next()()
	if m.issueRefMissing[9] || m.issueRefLoading[9] {
		t.Fatal("failed lookup poisoned reference cache")
	}
	m.client = &stub{}
	m.EnsureIssueRefs([]int{9}, 0)
	next()()
	if m.IssueRefs[9].ID != 9 {
		t.Fatal("retry did not populate reference")
	}
}

func TestSearchIndexPagingAndReset(t *testing.T) {
	b := SearchBucket{Rows: []r.Row{{ID: 11, Title: "Alpha"}, {ID: 12, Title: "Beta"}}}
	if len(b.FilteredRows(" ALPHA ")) != 1 {
		t.Fatal("case and space folding")
	}
	b.Rows = append(b.Rows, r.Row{ID: 13, Title: "alpha"})
	if len(b.FilteredRows("alpha")) != 2 || len(b.FilteredRows("#13")) != 1 {
		t.Fatal("page not indexed")
	}
	b.reset()
	b.Rows = []r.Row{{ID: 14, Title: "Beta"}}
	if len(b.FilteredRows("alpha")) != 0 {
		t.Fatal("stale search index")
	}
}

type refreshErrorReader struct{ *stub }

func (*refreshErrorReader) Issue(context.Context, int) (r.Issue, error) {
	return r.Issue{}, r.Status(503)
}

func TestSilentRefreshKeepsDisplayedContentUntilSuccess(t *testing.T) {
	m, next := setup(t)
	tab := issueTab(m)
	m.client = &changedIssueReader{&stub{}}
	m.loadTab(tab)
	next()()
	initial := tab.DetailContext
	if initial == nil {
		t.Fatal("missing detail context")
	}
	m.client = &refreshErrorReader{&stub{}}
	m.loadTabMode(tab, true)
	next()()
	if tab.DetailContext != initial || initial.Err() != nil {
		t.Fatal("failed refresh invalidated displayed content")
	}
	m.client = &changedIssueReader{&stub{}}
	m.loadTabMode(tab, true)
	done := next()
	if initial.Err() != nil {
		t.Fatal("refresh canceled content before delivery")
	}
	done()
	current := tab.DetailContext
	if initial.Err() == nil || current == nil || current.Err() != nil {
		t.Fatal("failed to replace content")
	}
	m.loadTabMode(tab, true)
	late := next()
	m.CloseTab(tab.Key, true)
	late()
	if current.Err() == nil || tab.DetailContext != nil {
		t.Fatal("closed tab retained content")
	}
}

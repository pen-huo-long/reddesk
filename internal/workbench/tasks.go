package workbench

import (
	"context"

	r "reddesk/internal/redmine"
)

type task struct {
	cancel context.CancelFunc
	seq    uint64
}

func (t *task) stop() {
	if t.cancel != nil {
		t.cancel()
	}
	t.seq++
}

func (t *task) begin(parent context.Context) (context.Context, uint64) {
	t.stop()
	ctx, cancel := context.WithCancel(parent)
	t.cancel = cancel
	return ctx, t.seq
}

type reader interface {
	Search(context.Context, r.Query, int) (r.Page, error)
	IssueList(context.Context, r.IssueListSpec, int, int) (r.Page, error)
	FetchIssueListMeta(context.Context, string) (r.IssueListMeta, error)
	FetchFilterValues(context.Context, string, string) ([]r.FilterOption, error)
	Issue(context.Context, int) (r.Issue, error)
	Wiki(context.Context, r.Row) (r.Wiki, error)
	ProjectOptions(context.Context, int) r.ProjectCatalog
	TrackerCustomFields(context.Context, int, int) []r.Ref
	TrackerFormMeta(context.Context, int, int, int) (r.IssuePageMeta, []r.Ref)
	IssueBriefs(context.Context, []int) (map[int]r.IssueBrief, error)
	UsersByIDs(context.Context, []int) map[int]r.User
	UserAvatar(context.Context, int, string) ([]byte, error)
	TimeEntries(context.Context, string, string) ([]r.TimeEntry, error)
	ParseLink(string) (r.Row, bool)
	ParseIssueListLink(string) (r.IssueListSpec, bool)
	UploadAttachment(context.Context, string, []byte) (r.UploadToken, error)
	AddComment(context.Context, int, string, bool, []r.UploadToken) error
	UpdateJournal(context.Context, r.JournalRevision, string) error
	UpdateIssue(context.Context, int, string, r.IssuePatch) error
	CreateIssue(context.Context, r.CreateIssueRequest) (r.Issue, error)
	CreateTimeEntry(context.Context, r.CreateTimeEntryRequest) (r.TimeEntry, error)
	UpdateTimeEntry(context.Context, r.UpdateTimeEntryRequest) error
	DeleteTimeEntry(context.Context, int) error
	UpdateWiki(context.Context, r.UpdateWikiRequest) error
	FetchIssuePageMeta(context.Context, int) (r.IssuePageMeta, error)
	ToggleChecklistItem(context.Context, int, int, string, bool) error
	CreateRelation(context.Context, int, int, string) (r.Relation, error)
}

package redmine

import (
	"context"
	"net/url"
	"strconv"
	"strings"
)

type TimeEntry struct {
	ID        int
	Project   Ref
	IssueID   int
	Subject   string
	Activity  Ref
	Hours     float64
	Comments  string
	SpentOn   string
	CreatedOn string
}

type timeEntryJSON struct {
	ID      int `json:"id"`
	Project Ref `json:"project"`
	Issue   *struct {
		ID int `json:"id"`
	} `json:"issue"`
	Activity  Ref     `json:"activity"`
	Hours     float64 `json:"hours"`
	Comments  string  `json:"comments"`
	SpentOn   string  `json:"spent_on"`
	CreatedOn string  `json:"created_on"`
}

func (c *Client) TimeEntries(ctx context.Context, from, to string) ([]TimeEntry, error) {
	var out []TimeEntry
	for offset := 0; offset < 500; {
		q := url.Values{
			"user_id": {"me"},
			"limit":   {"100"},
			"offset":  {strconv.Itoa(offset)},
		}
		if from != "" {
			q.Set("from", from)
		}
		if to != "" {
			q.Set("to", to)
		}
		var d struct {
			TimeEntries []timeEntryJSON `json:"time_entries"`
			TotalCount  int             `json:"total_count"`
		}
		if err := c.get(ctx, "time_entries.json", q, &d); err != nil {
			return nil, err
		}
		for _, item := range d.TimeEntries {
			issueID := 0
			if item.Issue != nil {
				issueID = item.Issue.ID
			}
			out = append(out, TimeEntry{
				ID:        item.ID,
				Project:   item.Project,
				IssueID:   issueID,
				Activity:  item.Activity,
				Hours:     item.Hours,
				Comments:  item.Comments,
				SpentOn:   item.SpentOn,
				CreatedOn: item.CreatedOn,
			})
		}
		offset += len(d.TimeEntries)
		if len(d.TimeEntries) == 0 || (d.TotalCount > 0 && offset >= d.TotalCount) {
			break
		}
	}
	c.fillTimeEntrySubjects(ctx, out)
	return out, nil
}

func (c *Client) fillTimeEntrySubjects(ctx context.Context, entries []TimeEntry) {
	seen := make(map[int]bool)
	var ids []int
	for _, e := range entries {
		if e.IssueID > 0 && !seen[e.IssueID] {
			seen[e.IssueID] = true
			ids = append(ids, e.IssueID)
		}
	}
	if len(ids) == 0 {
		return
	}
	subjects := make(map[int]string, len(ids))
	for start := 0; start < len(ids); start += 50 {
		end := min(start+50, len(ids))
		parts := make([]string, 0, end-start)
		for _, id := range ids[start:end] {
			parts = append(parts, strconv.Itoa(id))
		}
		var d struct {
			Issues []Issue `json:"issues"`
		}
		if err := c.get(ctx, "issues.json", url.Values{
			"issue_id":  {strings.Join(parts, ",")},
			"status_id": {"*"},
			"limit":     {"100"},
		}, &d); err != nil {
			continue
		}
		for _, item := range d.Issues {
			if item.ID > 0 {
				subjects[item.ID] = item.Subject
			}
		}
	}
	for i := range entries {
		if s, ok := subjects[entries[i].IssueID]; ok {
			entries[i].Subject = s
		}
	}
}

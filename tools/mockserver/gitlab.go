//go:build dev && mock

package mockserver

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"reddesk/internal/gitlab"
)

func syntheticMRs() []gitlab.MergeRequest {
	assignee1 := &gitlab.UserRef{ID: 1, Name: "林舟", Username: "linzhou", WebURL: "https://gitlab.example.org/linzhou"}
	assignee2 := &gitlab.UserRef{ID: 2, Name: "周宁", Username: "zhouning", WebURL: "https://gitlab.example.org/zhouning"}
	return []gitlab.MergeRequest{
		{
			ID:                          1001,
			IID:                         101,
			ProjectID:                   7,
			Title:                       "#8042 修复网络重连后进度未更新",
			State:                       "opened",
			Draft:                       false,
			SourceBranch:                "feature/demo-8042",
			TargetBranch:                "main",
			WebURL:                      "https://gitlab.example.org/demo-group/demo-core/-/merge_requests/101",
			CreatedAt:                   "2026-12-17T08:00:00Z",
			UpdatedAt:                   "2026-12-20T10:30:00Z",
			Author:                      *assignee2,
			Assignee:                    assignee1,
			Assignees:                   []gitlab.UserRef{*assignee1},
			Reviewers:                   []gitlab.UserRef{*assignee2},
			UserNotesCount:              3,
			BlockingDiscussionsResolved: true,
			References: struct {
				Full string `json:"full"`
			}{Full: "demo-group/demo-core!101"},
		},
		{
			ID:                          1002,
			IID:                         98,
			ProjectID:                   7,
			Title:                       "补充重连游标回归用例",
			State:                       "merged",
			Draft:                       false,
			SourceBranch:                "feature/demo-8042",
			TargetBranch:                "main",
			WebURL:                      "https://gitlab.example.org/demo-group/demo-core/-/merge_requests/98",
			CreatedAt:                   "2026-12-15T03:00:00Z",
			UpdatedAt:                   "2026-12-16T05:15:00Z",
			MergedAt:                    "2026-12-16T05:15:00Z",
			Author:                      *assignee1,
			Assignee:                    assignee2,
			Assignees:                   []gitlab.UserRef{*assignee2},
			Reviewers:                   []gitlab.UserRef{*assignee1},
			UserNotesCount:              1,
			BlockingDiscussionsResolved: true,
			References: struct {
				Full string `json:"full"`
			}{Full: "demo-group/demo-core!98"},
		},
		{
			ID:                          1003,
			IID:                         105,
			ProjectID:                   7,
			Title:                       "#8031 验证快照清理逻辑",
			State:                       "opened",
			Draft:                       false,
			SourceBranch:                "hotfix/demo-8031",
			TargetBranch:                "main",
			WebURL:                      "https://gitlab.example.org/demo-group/demo-core/-/merge_requests/105",
			CreatedAt:                   "2026-12-18T02:00:00Z",
			UpdatedAt:                   "2026-12-21T09:00:00Z",
			Author:                      *assignee2,
			Assignee:                    assignee1,
			Assignees:                   []gitlab.UserRef{*assignee1},
			Reviewers:                   []gitlab.UserRef{*assignee2},
			UserNotesCount:              2,
			BlockingDiscussionsResolved: false,
			References: struct {
				Full string `json:"full"`
			}{Full: "demo-group/demo-core!105"},
		},
		{
			ID:                          1004,
			IID:                         106,
			ProjectID:                   7,
			Title:                       "#8031 Draft: 清理任务退出句柄",
			State:                       "opened",
			Draft:                       true,
			SourceBranch:                "hotfix/demo-8031-draft",
			TargetBranch:                "main",
			WebURL:                      "https://gitlab.example.org/demo-group/demo-core/-/merge_requests/106",
			CreatedAt:                   "2026-12-19T04:00:00Z",
			UpdatedAt:                   "2026-12-21T11:00:00Z",
			Author:                      *assignee1,
			Assignee:                    assignee2,
			Assignees:                   []gitlab.UserRef{*assignee2},
			UserNotesCount:              0,
			BlockingDiscussionsResolved: true,
			References: struct {
				Full string `json:"full"`
			}{Full: "demo-group/demo-core!106"},
		},
	}
}

func (st *mockState) serveGitLab(w http.ResponseWriter, req *http.Request) {
	if req.Header.Get("PRIVATE-TOKEN") != "synthetic-gitlab-token" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	p := strings.TrimPrefix(req.URL.Path, "/gitlab")
	q := req.URL.Query()
	switch {
	case p == "/api/v4/user":
		_ = json.NewEncoder(w).Encode(map[string]any{"id": 1, "name": "林舟", "username": "linzhou"})
	case p == "/api/v4/projects":
		search := strings.ToLower(strings.TrimSpace(q.Get("search")))
		all := []map[string]any{
			{"id": 7, "name": "demo-core", "path": "demo-core", "path_with_namespace": "demo-group/demo-core"},
			{"id": 12, "name": "demo-web", "path": "demo-web", "path_with_namespace": "demo-group/demo-web"},
		}
		var out []map[string]any
		for _, item := range all {
			if search == "" || strings.Contains(item["path"].(string), search) || strings.Contains(item["name"].(string), search) {
				out = append(out, item)
			}
		}
		if out == nil {
			out = []map[string]any{}
		}
		_ = json.NewEncoder(w).Encode(out)
	case strings.Contains(p, "/merge_requests/") && strings.HasSuffix(p, "/pipelines"):
		segs := strings.Split(p, "/")
		iid := 0
		for i := 0; i < len(segs)-1; i++ {
			if segs[i] == "merge_requests" {
				iid, _ = strconv.Atoi(segs[i+1])
				break
			}
		}
		pipe := gitlab.Pipeline{
			ID:        700,
			IID:       10,
			Status:    "success",
			Source:    "merge_request_event",
			WebURL:    "https://gitlab.example.org/demo-group/demo-core/-/pipelines/700",
			CreatedAt: "2026-12-20T10:35:00Z",
			UpdatedAt: "2026-12-20T10:42:00Z",
		}
		if iid == 101 {
			pipe.ID = 701
			pipe.Status = "success"
			pipe.WebURL = "https://gitlab.example.org/demo-group/demo-core/-/pipelines/701"
		} else if iid == 105 {
			pipe.ID = 702
			pipe.Status = "failed"
			pipe.WebURL = "https://gitlab.example.org/demo-group/demo-core/-/pipelines/702"
		}
		_ = json.NewEncoder(w).Encode([]gitlab.Pipeline{pipe})
	case strings.HasSuffix(p, "/merge_requests"):
		all := syntheticMRs()
		var out []gitlab.MergeRequest
		sb := strings.TrimSpace(q.Get("source_branch"))
		search := strings.TrimSpace(q.Get("search"))
		stateFilter := strings.TrimSpace(q.Get("state"))
		scope := strings.TrimSpace(q.Get("scope"))
		revUser := strings.TrimSpace(q.Get("reviewer_username"))
		for _, mr := range all {
			if stateFilter != "" && stateFilter != "all" && mr.State != stateFilter {
				continue
			}
			if scope == "assigned_to_me" && (mr.Assignee == nil || mr.Assignee.Username != "linzhou") {
				continue
			}
			if scope == "created_by_me" && mr.Author.Username != "linzhou" {
				continue
			}
			if revUser != "" {
				foundRev := false
				for _, rv := range mr.Reviewers {
					if rv.Username == revUser {
						foundRev = true
						break
					}
				}
				if !foundRev {
					continue
				}
			}
			if sb != "" && mr.SourceBranch != sb {
				continue
			}
			if search != "" {
				if id, err := strconv.Atoi(search); err == nil && id > 0 {
					if !gitlab.MatchIssueInBranch(mr.SourceBranch, id) {
						continue
					}
				} else if !strings.Contains(mr.SourceBranch, search) {
					continue
				}
			}
			out = append(out, mr)
		}
		if out == nil {
			out = []gitlab.MergeRequest{}
		}
		_ = json.NewEncoder(w).Encode(out)
	case strings.HasSuffix(p, "/pipelines"):
		refName := strings.TrimSpace(q.Get("ref"))
		pipes := []gitlab.Pipeline{
			{
				ID:        701,
				IID:       12,
				Status:    "success",
				Ref:       refName,
				Source:    "merge_request_event",
				WebURL:    "https://gitlab.example.org/demo-group/demo-core/-/pipelines/701",
				CreatedAt: "2026-12-20T10:35:00Z",
				UpdatedAt: "2026-12-20T10:42:00Z",
			},
			{
				ID:        702,
				IID:       13,
				Status:    "running",
				Ref:       refName,
				Source:    "push",
				WebURL:    "https://gitlab.example.org/demo-group/demo-core/-/pipelines/702",
				CreatedAt: "2026-12-21T09:10:00Z",
				UpdatedAt: "2026-12-21T09:12:00Z",
			},
		}
		_ = json.NewEncoder(w).Encode(pipes)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

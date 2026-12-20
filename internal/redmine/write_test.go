package redmine

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWriteOperationsAndErrors(t *testing.T) {
	updated := "2026-12-18T02:20:00Z"
	var lastMethod, lastPath string
	var lastBody map[string]any

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Header.Get("X-Redmine-API-Key") != "secret-key" {
			w.WriteHeader(401)
			return
		}
		lastMethod = req.Method
		lastPath = req.URL.Path
		w.Header().Set("Content-Type", "application/json")
		switch {
		case req.Method == http.MethodPost && req.URL.Path == "/demo/uploads.json":
			data, _ := io.ReadAll(req.Body)
			if string(data) != "hello-file" || req.URL.Query().Get("filename") != "note.txt" {
				w.WriteHeader(422)
				_ = json.NewEncoder(w).Encode(map[string]any{"errors": []string{"附件内容不符"}})
				return
			}
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"upload": map[string]any{"token": "tok-1"}})

		case req.Method == http.MethodGet && req.URL.Path == "/demo/issues/42.json":
			_ = json.NewEncoder(w).Encode(map[string]any{"issue": map[string]any{"id": 42, "subject": "old", "updated_on": updated}})

		case req.Method == http.MethodPut && req.URL.Path == "/demo/issues/42.json":
			_ = json.NewDecoder(req.Body).Decode(&lastBody)
			iss, _ := lastBody["issue"].(map[string]any)
			if s, ok := iss["subject"].(string); ok && strings.TrimSpace(s) == "" {
				w.WriteHeader(422)
				_ = json.NewEncoder(w).Encode(map[string]any{"errors": []string{"主题不能为空"}})
				return
			}
			w.WriteHeader(http.StatusNoContent)

		case req.Method == http.MethodPost && req.URL.Path == "/demo/issues.json":
			_ = json.NewDecoder(req.Body).Decode(&lastBody)
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"issue": map[string]any{"id": 100, "subject": "new task"}})

		case req.Method == http.MethodPost && req.URL.Path == "/demo/time_entries.json":
			_ = json.NewDecoder(req.Body).Decode(&lastBody)
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"time_entry": map[string]any{"id": 77, "hours": 1.5, "issue": map[string]any{"id": 42}}})

		case req.Method == http.MethodPut && req.URL.Path == "/demo/issues/99.json":
			w.WriteHeader(403)

		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()

	c, err := New(srv.URL+"/demo", "secret-key")
	if err != nil {
		t.Fatal(err)
	}
	c.http = srv.Client()

	// 1. 上传附件
	tok, err := c.UploadAttachment(t.Context(), "note.txt", []byte("hello-file"))
	if err != nil || tok.Token != "tok-1" || tok.Filename != "note.txt" {
		t.Fatalf("UploadAttachment = %+v, %v", tok, err)
	}

	// 2. 发表带私有备注与附件的评论
	if err := c.AddComment(t.Context(), 42, "检查通过", true, []UploadToken{tok}); err != nil {
		t.Fatalf("AddComment: %v", err)
	}
	if lastMethod != http.MethodPut || lastPath != "/demo/issues/42.json" {
		t.Fatalf("unexpected request: %s %s", lastMethod, lastPath)
	}
	issMap := lastBody["issue"].(map[string]any)
	if issMap["notes"] != "检查通过" || issMap["private_notes"] != true || len(issMap["uploads"].([]any)) != 1 {
		t.Fatalf("unexpected comment payload: %+v", issMap)
	}

	// 3. Diff 局部更新与清空字段
	zero := 0
	subj := "新标题"
	if err := c.UpdateIssue(t.Context(), 42, updated, IssuePatch{Subject: &subj, AssignedToID: &zero, ClearEstimate: true}); err != nil {
		t.Fatalf("UpdateIssue: %v", err)
	}
	issMap = lastBody["issue"].(map[string]any)
	if issMap["subject"] != "新标题" || issMap["assigned_to_id"] != "" || issMap["estimated_hours"] != "" || len(issMap) != 3 {
		t.Fatalf("expected minimal diff payload, got %+v", issMap)
	}

	// 4. 并发冲突检测
	updated = "2026-12-18T02:25:00Z"
	err = c.UpdateIssue(t.Context(), 42, "2026-12-18T02:20:00Z", IssuePatch{Subject: &subj})
	var ce *ConflictError
	if !errors.As(err, &ce) || ce.ActualUpdated != updated {
		t.Fatalf("expected ConflictError, got %v", err)
	}

	// 5. 服务端 422 校验错误
	empty := "   "
	err = c.UpdateIssue(t.Context(), 42, "", IssuePatch{Subject: &empty})
	var ve *ValidationError
	if !errors.As(err, &ve) || !strings.Contains(ve.Error(), "主题不能为空") {
		t.Fatalf("expected ValidationError, got %v", err)
	}

	// 6. 新建子任务
	created, err := c.CreateIssue(t.Context(), CreateIssueRequest{ProjectID: 1, ParentID: 42, Subject: "new task", TrackerID: 2})
	if err != nil || created.ID != 100 {
		t.Fatalf("CreateIssue = %+v, %v", created, err)
	}

	// 7. 登记工时
	te, err := c.CreateTimeEntry(t.Context(), CreateTimeEntryRequest{IssueID: 42, Hours: 1.5, ActivityID: 1, Comments: "排查"})
	if err != nil || te.ID != 77 || te.IssueID != 42 {
		t.Fatalf("CreateTimeEntry = %+v, %v", te, err)
	}

	// 8. 无权限 403
	if err := c.AddComment(t.Context(), 99, "hi", false, nil); !errors.Is(err, Status(403)) {
		t.Fatalf("expected 403, got %v", err)
	}
}

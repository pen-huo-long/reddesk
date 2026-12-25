package redmine

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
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
	err = c.UpdateIssue(t.Context(), 42, updated, IssuePatch{Subject: &empty})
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

func TestMembersPaginationTrackerFieldsAndCustomFieldWrite(t *testing.T) {
	var putBody map[string]any
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case req.Method == http.MethodGet && req.URL.Path == "/demo/issues/42.json":
			_ = json.NewEncoder(w).Encode(map[string]any{"issue": map[string]any{"id": 42, "updated_on": "v1"}})
		case req.Method == http.MethodGet && req.URL.Path == "/demo/projects/1.json":
			_ = json.NewEncoder(w).Encode(map[string]any{"project": map[string]any{
				"trackers":            []map[string]any{{"id": 1, "name": "Bug"}, {"id": 2, "name": "Task"}},
				"issue_categories":    []map[string]any{},
				"issue_custom_fields": []map[string]any{{"id": 10, "name": "分支名称"}},
			}})
		case req.Method == http.MethodGet && req.URL.Path == "/demo/projects/1/memberships.json":
			if req.URL.Query().Get("offset") == "0" {
				items := make([]map[string]any, 0, 100)
				for i := 1; i <= 100; i++ {
					items = append(items, map[string]any{"user": map[string]any{"id": i, "name": "成员"}})
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"memberships": items, "total_count": 101})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"memberships": []map[string]any{{"user": map[string]any{"id": 1023, "name": "我本人"}}},
				"total_count": 101,
			})
		case req.Method == http.MethodGet && req.URL.Path == "/demo/issues.json":
			_ = json.NewEncoder(w).Encode(map[string]any{"issues": []map[string]any{
				{"id": 7, "custom_fields": []map[string]any{{"id": 10, "name": "分支名称", "value": "x"}, {"id": 11, "name": "测试任务类型", "value": "回归"}}},
			}})
		case req.Method == http.MethodPut && req.URL.Path == "/demo/issues/42.json":
			_ = json.NewDecoder(req.Body).Decode(&putBody)
			w.WriteHeader(http.StatusNoContent)
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{})
		}
	}))
	defer srv.Close()

	c, err := New(srv.URL+"/demo", "secret-key")
	if err != nil {
		t.Fatal(err)
	}
	c.http = srv.Client()

	pc := c.ProjectOptions(t.Context(), 1)
	if len(pc.Members) != 101 || pc.Members[100].ID != 1023 || pc.Members[100].Name != "我本人" {
		t.Fatalf("members pagination failed: count=%d last=%+v", len(pc.Members), pc.Members[len(pc.Members)-1])
	}
	if len(pc.Trackers) != 2 {
		t.Fatalf("expected 2 project trackers, got %+v", pc.Trackers)
	}

	tf := c.TrackerCustomFields(t.Context(), 1, 1)
	if len(tf) != 2 || tf[1].Name != "测试任务类型" || tf[1].Value != nil {
		t.Fatalf("unexpected tracker custom fields: %+v", tf)
	}

	parentID := 167209
	if err := c.UpdateIssue(t.Context(), 42, "v1", IssuePatch{
		ParentID:     &parentID,
		CustomFields: map[int]any{10: "hotfix/test"},
	}); err != nil {
		t.Fatalf("UpdateIssue custom fields: %v", err)
	}
	iss := putBody["issue"].(map[string]any)
	if int(iss["parent_issue_id"].(float64)) != 167209 || len(iss["custom_fields"].([]any)) != 1 {
		t.Fatalf("unexpected update payload: %+v", iss)
	}
}

func TestToggleChecklistAndCreateRelation(t *testing.T) {
	var checklistFallbackHit, formHit, relationHit bool
	serverDone := false
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch {
		case req.Method == http.MethodPut && req.URL.Path == "/prefix/checklists/9.json":
			w.WriteHeader(http.StatusNotFound)
		case req.Method == http.MethodPut && req.URL.Path == "/prefix/checklists/done/9":
			formHit = true
			if req.URL.Query().Get("is_done") == "true" {
				serverDone = true
			}
			w.WriteHeader(http.StatusOK)
		case req.Method == http.MethodGet && req.URL.Path == "/prefix/issues/42/checklists.json":
			_, _ = w.Write([]byte(`{"checklists":[{"id":9,"subject":"item","is_done":` + map[bool]string{true: "true", false: "false"}[serverDone] + `}]}`))
		case req.Method == http.MethodPut && req.URL.Path == "/prefix/issues/42.json":
			checklistFallbackHit = true
			serverDone = true
			w.WriteHeader(http.StatusNoContent)
		case req.Method == http.MethodPost && req.URL.Path == "/prefix/issues/42/relations.json":
			relationHit = true
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"relation":{"issue_id":42,"issue_to_id":99,"relation_type":"blocks"}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	base, err := url.Parse(srv.URL + "/prefix")
	if err != nil {
		t.Fatal(err)
	}
	c := &Client{base: base, key: "k", http: srv.Client()}
	if err := c.ToggleChecklistItem(t.Context(), 42, 9, "item", true); err != nil {
		t.Fatalf("ToggleChecklistItem form fallback failed: %v", err)
	}
	if !formHit || !serverDone {
		t.Fatalf("expected checklists/done/{id} hit and updated state, formHit=%v serverDone=%v", formHit, serverDone)
	}
	// 场景 2：前三个端点返回 200 但服务端静默未更新，回读发现不一致后应继续回退 PUT issues/{id}.json
	serverDone = false
	silentSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch {
		case req.Method == http.MethodPut && req.URL.Path == "/prefix/checklists/9.json":
			w.WriteHeader(http.StatusOK) // 静默未落库
		case req.Method == http.MethodPut && (req.URL.Path == "/prefix/checklists/done/9" || req.URL.Path == "/prefix/checklists/9/done"):
			w.WriteHeader(http.StatusOK) // 静默未落库
		case req.Method == http.MethodPut && req.URL.Path == "/prefix/issues/42.json":
			checklistFallbackHit = true
			serverDone = true
			w.WriteHeader(http.StatusNoContent)
		case req.Method == http.MethodGet && req.URL.Path == "/prefix/issues/42/checklists.json":
			_, _ = w.Write([]byte(`{"checklists":[{"id":9,"subject":"item","is_done":` + map[bool]string{true: "true", false: "false"}[serverDone] + `}]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer silentSrv.Close()
	sBase, _ := url.Parse(silentSrv.URL + "/prefix")
	sc := &Client{base: sBase, key: "k", http: silentSrv.Client()}
	if err := sc.ToggleChecklistItem(t.Context(), 42, 9, "item", true); err != nil {
		t.Fatalf("ToggleChecklistItem silent-ignore fallback failed: %v", err)
	}
	if !checklistFallbackHit || !serverDone {
		t.Fatal("expected fallback to PUT issues/{id}.json after silent mismatch")
	}
	// 场景 3：所有端点都返回 200 但回读仍未变化，必须报错而非假成功
	noopSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet && req.URL.Path == "/prefix/issues/42/checklists.json" {
			_, _ = w.Write([]byte(`{"checklists":[{"id":9,"subject":"item","is_done":false}]}`))
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer noopSrv.Close()
	nBase, _ := url.Parse(noopSrv.URL + "/prefix")
	nc := &Client{base: nBase, key: "k", http: noopSrv.Client()}
	if err := nc.ToggleChecklistItem(t.Context(), 42, 9, "item", true); err == nil {
		t.Fatal("expected error when server ignores all checklist update attempts")
	}
	rel, err := c.CreateRelation(t.Context(), 42, 99, "blocks")
	if err != nil {
		t.Fatalf("CreateRelation failed: %v", err)
	}
	if !relationHit || rel.To != 99 || rel.Kind != "blocks" {
		t.Fatalf("unexpected created relation: %+v", rel)
	}
	if _, err := c.CreateRelation(t.Context(), 42, 42, "relates"); err == nil {
		t.Fatal("expected self-relation error")
	}
}

func TestUpdateWikiAndConflict(t *testing.T) {
	var gotText string
	var gotVer float64
	conflict := false
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodPut && req.URL.Path == "/prefix/projects/demo/wiki/Guide.json" {
			if conflict {
				w.WriteHeader(http.StatusConflict)
				return
			}
			var body map[string]any
			_ = json.NewDecoder(req.Body).Decode(&body)
			wp := body["wiki_page"].(map[string]any)
			gotText = wp["text"].(string)
			gotVer = wp["version"].(float64)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	base, err := url.Parse(srv.URL + "/prefix")
	if err != nil {
		t.Fatal(err)
	}
	c := &Client{base: base, key: "k", http: srv.Client()}
	if err := c.UpdateWiki(t.Context(), UpdateWikiRequest{Project: "demo", Title: "Guide", Text: "h1. 新正文", Version: 3, Comments: "更新"}); err != nil {
		t.Fatalf("UpdateWiki failed: %v", err)
	}
	if gotText != "h1. 新正文" || int(gotVer) != 3 {
		t.Fatalf("unexpected wiki payload: text=%q ver=%v", gotText, gotVer)
	}
	conflict = true
	if err := c.UpdateWiki(t.Context(), UpdateWikiRequest{Project: "demo", Title: "Guide", Text: "x", Version: 2}); err == nil || !strings.Contains(err.Error(), "其他人修改") {
		t.Fatalf("expected conflict message, got %v", err)
	}
}

func TestUpdateTimeEntry(t *testing.T) {
	var gotMethod, gotPath string
	var gotPayload map[string]any
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		gotMethod = req.Method
		gotPath = req.URL.Path
		if req.Method == http.MethodPut && req.URL.Path == "/prefix/time_entries/101.json" {
			_ = json.NewDecoder(req.Body).Decode(&gotPayload)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if req.Method == http.MethodDelete && req.URL.Path == "/prefix/time_entries/101.json" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	base, err := url.Parse(srv.URL + "/prefix")
	if err != nil {
		t.Fatal(err)
	}
	c := &Client{base: base, key: "k", http: srv.Client()}
	if err := c.UpdateTimeEntry(t.Context(), UpdateTimeEntryRequest{
		ID:         101,
		IssueID:    8042,
		ProjectID:  2,
		SpentOn:    "2026-12-22",
		Hours:      2.5,
		ActivityID: 3,
		Comments:   "",
	}); err != nil {
		t.Fatalf("UpdateTimeEntry failed: %v", err)
	}
	if gotMethod != http.MethodPut || gotPath != "/prefix/time_entries/101.json" {
		t.Fatalf("unexpected request: %s %s", gotMethod, gotPath)
	}
	entry, ok := gotPayload["time_entry"].(map[string]any)
	if !ok || entry["hours"] != float64(2.5) || int(entry["activity_id"].(float64)) != 3 || entry["spent_on"] != "2026-12-22" ||
		int(entry["issue_id"].(float64)) != 8042 || int(entry["project_id"].(float64)) != 2 {
		t.Fatalf("unexpected time_entry payload: %+v", gotPayload)
	}
	if _, hasComments := entry["comments"]; !hasComments || entry["comments"] != "" {
		t.Fatalf("expected empty comments field preserved for clearing, got %+v", entry)
	}
	if err := c.DeleteTimeEntry(t.Context(), 101); err != nil {
		t.Fatalf("DeleteTimeEntry failed: %v", err)
	}
	if gotMethod != http.MethodDelete || gotPath != "/prefix/time_entries/101.json" {
		t.Fatalf("unexpected delete request: %s %s", gotMethod, gotPath)
	}
	if err := c.DeleteTimeEntry(t.Context(), 0); err == nil {
		t.Fatal("expected invalid delete ID error")
	}
	if err := c.UpdateTimeEntry(t.Context(), UpdateTimeEntryRequest{ID: 0, Hours: 1, ActivityID: 1}); err == nil {
		t.Fatal("expected invalid ID error")
	}
	if err := c.UpdateTimeEntry(t.Context(), UpdateTimeEntryRequest{ID: 101, Hours: 0, ActivityID: 1}); err == nil {
		t.Fatal("expected invalid hours error")
	}
	if err := c.UpdateTimeEntry(t.Context(), UpdateTimeEntryRequest{ID: 101, Hours: 1, ActivityID: 0}); err == nil {
		t.Fatal("expected invalid activity error")
	}
}

func TestUpdateRequiresVerifiedVersion(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet || req.URL.RawQuery != "" {
			t.Errorf("unexpected request %s %s", req.Method, req.URL)
		}
		_, _ = io.WriteString(w, `{"issue":{"id":42}}`)
	}))
	defer srv.Close()
	c, err := New(srv.URL, "test")
	if err != nil {
		t.Fatal(err)
	}
	c.http = srv.Client()
	for _, v := range []string{"", "v1"} {
		if c.UpdateIssue(t.Context(), 42, v, IssuePatch{}) == nil {
			t.Fatal("accepted unverified version")
		}
	}
}

func TestJournalConflictPreventsWrite(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != "GET" || req.URL.Path != "/issues/42.json" || req.URL.Query().Get("include") != "journals" {
			t.Errorf("unexpected request %s %s", req.Method, req.URL)
		}
		_, _ = io.WriteString(w, `{"issue":{"id":42,"updated_on":"v2","journals":[{"id":71,"user":{"id":3},"notes":"original","updated_on":"j2"}]}}`)
	}))
	defer srv.Close()
	c, err := New(srv.URL, "test")
	if err != nil {
		t.Fatal(err)
	}
	c.http = srv.Client()
	for _, rev := range []JournalRevision{
		{42, 71, 3, "v1", "j2", "original", false},
		{42, 71, 3, "v2", "j1", "original", false},
		{42, 71, 3, "v2", "j2", "changed", false},
		{42, 71, 4, "v2", "j2", "original", false},
		{42, 72, 3, "v2", "j2", "original", false},
	} {
		if err := c.UpdateJournal(t.Context(), rev, ""); err == nil || !strings.Contains(err.Error(), "已变更") {
			t.Fatalf("revision %+v: %v", rev, err)
		}
	}
}

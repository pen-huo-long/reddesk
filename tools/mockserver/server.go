//go:build dev && mock

// Package mockserver runs a writable synthetic Redmine fixture on a random loopback port.
package mockserver

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"reddesk/internal/gitlab"
	"reddesk/internal/redmine"
)

type Server struct {
	*httptest.Server
	Client       *redmine.Client
	GitLab       *gitlab.Client
	GitLabConfig gitlab.Config
	state        *mockState
}

func Start() *Server {
	st := newMockState()
	s := httptest.NewTLSServer(http.HandlerFunc(st.serve))
	glClient, glCfg := gitlab.Fixture(s)
	return &Server{Server: s, Client: redmine.Fixture(s), GitLab: glClient, GitLabConfig: glCfg, state: st}
}

type object = map[string]any

type mockUpload struct {
	token    string
	filename string
	data     []byte
}

type mockIssue struct {
	id, project, tracker, status, priority, owner, version, category, progress, parentID int
	title, description, start, due, created, updated                                     string
	estimate, spent                                                                      float64
	hasEstimate                                                                          bool
	private                                                                              bool
	children                                                                             []object
	relations                                                                            []object
	attachments                                                                          []object
	journals                                                                             []object
	customFields                                                                         []object
	checklists                                                                           []object
}

type mockState struct {
	mu            sync.Mutex
	issues        []*mockIssue
	nextIssueID   int
	nextAttachID  int
	nextJournalID int
	nextTimeID    int
	nextUploadSeq int
	updateSeq     int
	uploads       map[string]mockUpload
	attachments   map[int][]byte
	timeEntries   []object
	wikiText      string
	wikiVersion   int
}

var projects = []string{"示例项目", "基础设施", "备份引擎", "监控面板"}
var projectIDs = []string{"demo", "infra", "backup-engine", "monitor-panel"}
var projectParents = []int{0, 0, 1, 1}
var trackers = []string{"Bug", "Task"}
var states = []string{"处理中", "新建", "已关闭"}
var priorities = []string{"普通", "高", "紧急", "低"}
var people = []string{"林舟", "周宁"}
var versions = []string{"v2.1", "v2.2"}
var categories = []string{"网络", "存储"}
var activities = []string{"开发", "测试", "沟通"}

const wikiTitle = "恢复排障手册"
const wikiBody = "h1. 恢复排障手册\n\n{{>toc}}\n\nh2. 检查步骤\n\n> 检查网络重连后收到的任务事件序号，详见 #8042。\n\n+下划线提示+ 与 _*粗斜体*_。\n\n*<notextile>@</notextile>行内代码<notextile>@</notextile>* 示例[1]。\n\n{{collapse(查看排障细节)\n* 步骤一：检查心跳\n* 步骤二：验证游标\n}}\n\n|_. 阶段 |_. 状态 |\n| 重连检测 |={background:green;color:white}. 通过 |\n|\\2. 跨两列汇总 |\n\nfn1. 脚注补充说明。"

func ref(id int, name string) object { return object{"id": id, "name": name} }
func refs(names ...string) []object {
	a := make([]object, 0, len(names))
	for i, n := range names {
		a = append(a, ref(i+1, n))
	}
	return a
}

func safeName(list []string, id int) string {
	if id >= 1 && id <= len(list) {
		return list[id-1]
	}
	return ""
}

func newMockState() *mockState {
	now := time.Now()
	weekday := (int(now.Weekday()) + 6) % 7
	monday := now.AddDate(0, 0, -weekday)
	monStr := monday.Format("2006-01-02")
	todayStr := now.Format("2006-01-02")

	iss8042 := &mockIssue{
		id: 8042, project: 1, tracker: 1, status: 1, priority: 2, owner: 1, version: 1, category: 1, progress: 60,
		title: "网络重连后进度未更新",
		description: "h2. 复现步骤\n断线重连后进度仍停留在 68%，刷新后恢复。请 @linzhou 协助复核（\"MR !1024\":https://example.org/demo/-/merge_requests/1024）。\n\n" +
			"源分支: feature/demo-8042\n\n" +
			"涉及接口 @resource_capabilities()@、@prepare_inventory()@、@do_refresh()@ 以及路径 @src/demo_test/inventory_test.cpp@。\n\n" +
			"*%{color:red}重要提示：%* 请在复测前确认版本一致，详见 #8042#note-8。" +
			"\n\n!{width: 80%}progress.png(进度)!\n\n!{width: 334px}.clipboard-202612021115-udogd.png!\n\n<pre><code class=\"shell\">\necho \"hello reddesk\"\n</code></pre>\n\n" +
			"|_. 阶段 |_. 状态 |_. 耗时 |\n" +
			"| 重连检测 |=. 通过 |>. 120ms |\n" +
			"| 游标同步 |=. 待验证 |>. 45ms |\n\n" +
			"参考 [[恢复排障手册|查看排障手册]] 与关联工单 #8031、##8029、#7994。",
		created: "2026-12-15T01:30:00Z", updated: "2026-12-18T02:20:00Z",
		estimate: 5, hasEstimate: true, spent: 3,
		parentID:  8029,
		children:  []object{{"id": 8031, "subject": "验证快照清理逻辑（并行备份与恢复场景中跨多个节点处理异常退出、任务取消和资源回收后的重试与状态刷新）"}},
		relations: []object{{"issue_id": 8042, "issue_to_id": 8026, "relation_type": "relates"}},
		customFields: []object{
			{"id": 10, "name": "分支名称", "value": "feature/demo-8042"},
			{"id": 11, "name": "测试任务类型", "value": "功能测试"},
			{"id": 14, "name": "兼容性测试", "value": "是"},
			{"id": 13, "name": "指派给(多人)", "multiple": true, "value": []any{"1", "2", "3"}},
		},
		checklists: []object{
			{"id": 1, "subject": "验证断线重连游标同步", "is_done": true, "position": 1},
			{"id": 2, "subject": "回归多节点并发恢复场景", "is_done": false, "position": 2},
		},
		attachments: []object{
			{"id": 17, "filename": "progress.png"},
			{"id": 18, "filename": "clipboard-202612021115-udogd.png"},
			{"filename": "example.log", "filesize": 64, "author": ref(1, people[0])},
		},
		journals: []object{
			{"id": 1, "user": ref(2, people[1]), "notes": "", "created_on": "2026-12-17T08:10:00Z",
				"details": []object{
					{"property": "attr", "name": "status_id", "old_value": "2", "new_value": "1"},
					{"property": "attr", "name": "due_date", "old_value": nil, "new_value": "2026-12-30"},
					{"property": "attr", "name": "tag_list", "old_value": nil, "new_value": "demo_plan"},
				}},
			{"id": 2, "user": ref(1, people[0]), "notes": "已定位是重连后事件游标未同步导致，正在补充校验逻辑。", "created_on": "2026-12-17T10:15:00Z"},
			{"id": 3, "user": ref(2, people[1]), "notes": "补充测试日志与现场截图供复核。", "created_on": "2026-12-17T14:20:00Z"},
			{"id": 4, "user": ref(1, people[0]), "notes": "压测环境已连续运行 4 小时，断点续传恢复正常，待合并后提交验证。", "created_on": "2026-12-18T01:05:00Z"},
			{"id": 5, "user": ref(2, people[1]), "notes": "请顺便核对多节点并发断开时的资源释放状态，确认无残留句柄。", "created_on": "2026-12-18T01:40:00Z"},
			{"id": 6, "user": ref(1, people[0]), "notes": "已核对连接池与后台定时器回收情况，重连 20 次后句柄数保持稳定。", "created_on": "2026-12-18T01:55:00Z"},
			{"id": 7, "user": ref(2, people[1]), "notes": "已确认缓存清理逻辑在窗口关闭与账号切换时均会触发，无遗留状态。", "created_on": "2026-12-18T02:05:00Z"},
			{"id": 8, "user": ref(2, people[1]), "notes": "请在演示环境验证。\n\n!{width: 334px}.clipboard-202612021115-udogd.png!", "created_on": "2026-12-18T02:20:00Z"},
		},
	}

	makeSimple := func(id, proj, tracker, status, prio, owner, progress int, title, desc string) *mockIssue {
		cf := []object{
			{"id": 10, "name": "分支名称", "value": fmt.Sprintf("feature/demo-%d", id)},
		}
		if tracker == 1 {
			cf = append(cf, object{"id": 11, "name": "测试任务类型", "value": "功能测试"})
		} else {
			cf = append(cf, object{"id": 12, "name": "实际完成日期", "value": "2026-12-18"})
		}
		return &mockIssue{
			id: id, project: proj, tracker: tracker, status: status, priority: prio, owner: owner, version: 1, category: 1, progress: progress,
			title: title, description: desc,
			created: "2026-12-15T01:30:00Z", updated: "2026-12-18T02:20:00Z",
			estimate: 5, hasEstimate: true, spent: 3,
			customFields: cf,
			journals: []object{
				{"id": 1, "user": ref(2, people[1]), "notes": "", "created_on": "2026-12-17T08:10:00Z",
					"details": []object{{"property": "attr", "name": "status_id", "old_value": "2", "new_value": "1"}}},
				{"id": 2, "user": ref(2, people[1]), "notes": "请在演示环境验证。", "created_on": "2026-12-18T02:20:00Z"},
			},
		}
	}

	return &mockState{
		issues: []*mockIssue{
			iss8042,
			makeSimple(8031, 1, 2, 2, 1, 1, 20, "验证快照清理逻辑（并行备份与恢复场景中跨多个节点处理异常退出、任务取消和资源回收后的重试与状态刷新）", "检查快照清理后的任务状态。"),
			makeSimple(8029, 1, 2, 1, 4, 1, 80, "增加备份一致性检查", "验证增量备份的校验和。"),
			makeSimple(8026, 2, 1, 2, 3, 2, 0, "资源池筛选异常", "切换项目后清空旧条件。"),
			makeSimple(7994, 1, 1, 3, 1, 1, 100, "恢复任务事件重复", "重连时去重。"),
		},
		nextIssueID:   8100,
		nextAttachID:  100,
		nextJournalID: 20,
		nextTimeID:    200,
		uploads:       make(map[string]mockUpload),
		attachments:   make(map[int][]byte),
		timeEntries: []object{
			{"id": 101, "project": ref(1, projects[0]), "issue": object{"id": 8042}, "user": ref(1, people[0]), "activity": ref(1, "开发"), "hours": 3.5, "comments": "排查重连进度同步", "spent_on": monStr},
			{"id": 102, "project": ref(1, projects[0]), "issue": object{"id": 8029}, "user": ref(1, people[0]), "activity": ref(2, "测试"), "hours": 2.0, "comments": "补充校验用例", "spent_on": todayStr},
			{"id": 103, "project": ref(2, projects[1]), "user": ref(1, people[0]), "activity": ref(3, "沟通"), "hours": 1.5, "comments": "版本同步评审", "spent_on": todayStr},
		},
		wikiText:    wikiBody,
		wikiVersion: 3,
	}
}

func (x *mockIssue) json() object {
	d := object{
		"id": x.id, "subject": x.title, "description": x.description,
		"project":          ref(x.project, safeName(projects, x.project)),
		"tracker":          ref(x.tracker, safeName(trackers, x.tracker)),
		"status":           object{"id": x.status, "name": safeName(states, x.status), "is_closed": x.status == 3},
		"priority":         ref(x.priority, safeName(priorities, x.priority)),
		"author":           ref(2, people[1]),
		"created_on":       x.created,
		"updated_on":       x.updated,
		"done_ratio":       x.progress,
		"spent_hours":      x.spent,
		"is_private":       x.private,
		"allowed_statuses": refs(states...),
		"custom_fields":    x.customFields,
		"journals":         x.journals,
	}
	if x.owner > 0 {
		d["assigned_to"] = ref(x.owner, safeName(people, x.owner))
	}
	if x.version > 0 {
		d["fixed_version"] = ref(x.version, safeName(versions, x.version))
	}
	if x.category > 0 {
		d["category"] = ref(x.category, safeName(categories, x.category))
	}
	if x.hasEstimate {
		d["estimated_hours"] = x.estimate
	}
	if x.start != "" {
		d["start_date"] = x.start
	}
	if x.due != "" {
		d["due_date"] = x.due
	}
	if x.parentID > 0 {
		d["parent"] = object{"id": x.parentID}
	}
	if len(x.children) > 0 {
		d["children"] = x.children
	}
	if len(x.relations) > 0 {
		d["relations"] = x.relations
	}
	if len(x.attachments) > 0 {
		d["attachments"] = x.attachments
	}
	if len(x.checklists) > 0 {
		d["checklists"] = x.checklists
	}
	return d
}

func (st *mockState) nextTimestamp() string {
	st.updateSeq++
	base := time.Date(2026, 12, 18, 3, 0, 0, 0, time.UTC)
	return base.Add(time.Duration(st.updateSeq) * time.Second).Format(time.RFC3339)
}

func (st *mockState) findIssue(id int) *mockIssue {
	for _, x := range st.issues {
		if x.id == id {
			return x
		}
	}
	return nil
}

func containsIntOrMe(vals []string, id int, isMe bool) bool {
	if len(vals) == 0 {
		return true
	}
	for _, v := range vals {
		if v == "me" && isMe {
			return true
		}
		if v == strconv.Itoa(id) {
			return true
		}
	}
	return false
}

func (x *mockIssue) matches(q url.Values) bool {
	if s := q.Get("issue_id"); s != "" && !strings.Contains(","+s+",", fmt.Sprintf(",%d,", x.id)) {
		return false
	}
	if q.Get("set_filter") == "1" {
		if vals := q["v[project_id][]"]; len(vals) > 0 && !containsIntOrMe(vals, x.project, false) {
			return false
		}
		if vals := q["v[tracker_id][]"]; len(vals) > 0 && !containsIntOrMe(vals, x.tracker, false) {
			return false
		}
		if vals := q["v[priority_id][]"]; len(vals) > 0 && !containsIntOrMe(vals, x.priority, false) {
			return false
		}
		if vals := q["v[assigned_to_id][]"]; len(vals) > 0 && !containsIntOrMe(vals, x.owner, x.owner == 1) {
			return false
		}
		if vals := q["v[author_id][]"]; len(vals) > 0 && !containsIntOrMe(vals, 2, false) {
			return false
		}
		if vals := q["v[issue_id][]"]; len(vals) > 0 {
			var allowed []string
			for _, raw := range vals {
				for _, part := range strings.Split(raw, ",") {
					if p := strings.TrimSpace(part); p != "" {
						allowed = append(allowed, p)
					}
				}
			}
			hit := slices.Contains(allowed, strconv.Itoa(x.id))
			switch q.Get("op[issue_id]") {
			case "!":
				if hit {
					return false
				}
			default:
				if len(allowed) > 0 && !hit {
					return false
				}
			}
		}
		if op := q.Get("op[subject]"); op != "" {
			val := ""
			if vals := q["v[subject][]"]; len(vals) > 0 {
				val = strings.ToLower(strings.TrimSpace(vals[0]))
			}
			title := strings.ToLower(x.title)
			switch op {
			case "~":
				if val != "" && !strings.Contains(title, val) {
					return false
				}
			case "!~":
				if val != "" && strings.Contains(title, val) {
					return false
				}
			case "=":
				if title != val {
					return false
				}
			case "!":
				if title == val {
					return false
				}
			}
		}
		for _, cfField := range []string{"cf_10", "cf_11"} {
			op := q.Get("op[" + cfField + "]")
			if op == "" {
				continue
			}
			cid, _ := strconv.Atoi(strings.TrimPrefix(cfField, "cf_"))
			cfVal := ""
			for _, cf := range x.customFields {
				if id, _ := asInt(cf["id"]); id == cid {
					cfVal = strings.ToLower(strings.TrimSpace(fmt.Sprint(cf["value"])))
					break
				}
			}
			target := ""
			if vals := q["v["+cfField+"][]"]; len(vals) > 0 {
				target = strings.ToLower(strings.TrimSpace(vals[0]))
			}
			switch op {
			case "*":
				if cfVal == "" {
					return false
				}
			case "!*":
				if cfVal != "" {
					return false
				}
			case "~":
				if target != "" && !strings.Contains(cfVal, target) {
					return false
				}
			case "!~":
				if target != "" && strings.Contains(cfVal, target) {
					return false
				}
			case "=":
				if cfVal != target {
					return false
				}
			case "!":
				if cfVal == target {
					return false
				}
			}
		}
		switch q.Get("op[status_id]") {
		case "o":
			if x.status == 3 {
				return false
			}
		case "c":
			if x.status != 3 {
				return false
			}
		case "=":
			if vals := q["v[status_id][]"]; len(vals) > 0 && !containsIntOrMe(vals, x.status, false) {
				return false
			}
		case "!":
			if vals := q["v[status_id][]"]; len(vals) > 0 && containsIntOrMe(vals, x.status, false) {
				return false
			}
		case "*":
		}
		return true
	}
	if p := q.Get("project_id"); p != "" && p != strconv.Itoa(x.project) {
		return false
	}
	if a := q.Get("assigned_to_id"); a != "" && !containsIntOrMe([]string{a}, x.owner, x.owner == 1) {
		return false
	}
	if a := q.Get("author_id"); a != "" && !containsIntOrMe([]string{a}, 2, false) {
		return false
	}
	if t := q.Get("tracker_id"); t != "" && t != strconv.Itoa(x.tracker) {
		return false
	}
	if pr := q.Get("priority_id"); pr != "" && pr != strconv.Itoa(x.priority) {
		return false
	}
	switch s := q.Get("status_id"); s {
	case "", "*":
		return true
	case "closed":
		return x.status == 3
	case "open":
		return x.status != 3
	default:
		return s == strconv.Itoa(x.status)
	}
}

func asInt(v any) (int, bool) {
	switch n := v.(type) {
	case float64:
		return int(n), true
	case int:
		return n, true
	case string:
		if strings.TrimSpace(n) == "" {
			return 0, true
		}
		i, err := strconv.Atoi(strings.TrimSpace(n))
		return i, err == nil
	default:
		return 0, false
	}
}

func asFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case string:
		if strings.TrimSpace(n) == "" {
			return 0, false
		}
		f, err := strconv.ParseFloat(strings.TrimSpace(n), 64)
		return f, err == nil
	default:
		return 0, false
	}
}

func applyCustomFields(dst *[]object, raw any) {
	list, ok := raw.([]any)
	if !ok {
		return
	}
	for _, el := range list {
		m, ok := el.(map[string]any)
		if !ok {
			continue
		}
		id, okID := asInt(m["id"])
		if !okID || id <= 0 {
			continue
		}
		val := m["value"]
		found := false
		for i := range *dst {
			if cid, _ := asInt((*dst)[i]["id"]); cid == id {
				(*dst)[i]["value"] = val
				found = true
				break
			}
		}
		if !found {
			name := fmt.Sprintf("字段 %d", id)
			switch id {
			case 10:
				name = "分支名称"
			case 11:
				name = "测试任务类型"
			case 12:
				name = "实际完成日期"
			}
			*dst = append(*dst, object{"id": id, "name": name, "value": val})
		}
	}
}

func (st *mockState) attachUploadsLocked(issue *mockIssue, raw any) {
	list, ok := raw.([]any)
	if !ok {
		return
	}
	for _, el := range list {
		m, ok := el.(map[string]any)
		if !ok {
			continue
		}
		tok, _ := m["token"].(string)
		up, found := st.uploads[tok]
		if !found {
			continue
		}
		fname, _ := m["filename"].(string)
		if strings.TrimSpace(fname) == "" {
			fname = up.filename
		}
		st.nextAttachID++
		aid := st.nextAttachID
		st.attachments[aid] = up.data
		issue.attachments = append(issue.attachments, object{
			"id":         aid,
			"filename":   fname,
			"filesize":   len(up.data),
			"author":     ref(1, people[0]),
			"created_on": st.nextTimestamp(),
		})
		delete(st.uploads, tok)
	}
}

func (st *mockState) serve(w http.ResponseWriter, req *http.Request) {
	if strings.HasPrefix(req.URL.Path, "/gitlab/") {
		st.serveGitLab(w, req)
		return
	}
	if req.Header.Get("X-Redmine-API-Key") != "synthetic" {
		w.WriteHeader(401)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	q := req.URL.Query()
	write := func(d object) { _ = json.NewEncoder(w).Encode(d) }
	path := strings.TrimPrefix(req.URL.Path, "/demo/")

	st.mu.Lock()
	defer st.mu.Unlock()

	switch req.Method {
	case http.MethodPost:
		if strings.HasPrefix(path, "issues/") && strings.HasSuffix(path, "/relations.json") {
			idStr := strings.TrimSuffix(strings.TrimPrefix(path, "issues/"), "/relations.json")
			issueID, err := strconv.Atoi(idStr)
			if err != nil || issueID <= 0 {
				w.WriteHeader(404)
				return
			}
			x := st.findIssue(issueID)
			if x == nil {
				w.WriteHeader(404)
				return
			}
			var body struct {
				Relation struct {
					TargetID int    `json:"issue_to_id"`
					Kind     string `json:"relation_type"`
				} `json:"relation"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil || body.Relation.TargetID <= 0 || body.Relation.TargetID == issueID {
				w.WriteHeader(422)
				write(object{"errors": []string{"关联工单无效"}})
				return
			}
			kind := strings.TrimSpace(body.Relation.Kind)
			if kind == "" {
				kind = "relates"
			}
			rel := object{"issue_id": issueID, "issue_to_id": body.Relation.TargetID, "relation_type": kind}
			x.relations = append(x.relations, rel)
			x.updated = st.nextTimestamp()
			w.WriteHeader(http.StatusCreated)
			write(object{"relation": rel})
			return
		}
		switch path {
		case "uploads.json":
			data, err := io.ReadAll(io.LimitReader(req.Body, redmine.MaxUploadBytes+1))
			if err != nil || len(data) > redmine.MaxUploadBytes {
				w.WriteHeader(422)
				write(object{"errors": []string{"附件大小超出限制"}})
				return
			}
			st.nextUploadSeq++
			tok := fmt.Sprintf("tok-%d", st.nextUploadSeq)
			fname := q.Get("filename")
			if strings.TrimSpace(fname) == "" {
				fname = "upload.bin"
			}
			st.uploads[tok] = mockUpload{token: tok, filename: fname, data: data}
			w.WriteHeader(http.StatusCreated)
			write(object{"upload": object{"token": tok}})
		case "issues.json":
			var body struct {
				Issue map[string]any `json:"issue"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil || body.Issue == nil {
				w.WriteHeader(422)
				write(object{"errors": []string{"请求体无效"}})
				return
			}
			projID, _ := asInt(body.Issue["project_id"])
			subj, _ := body.Issue["subject"].(string)
			subj = strings.TrimSpace(subj)
			var errs []string
			if projID <= 0 || projID > len(projects) {
				errs = append(errs, "项目不能为空")
			}
			if subj == "" {
				errs = append(errs, "主题不能为空")
			}
			if len(errs) > 0 {
				w.WriteHeader(422)
				write(object{"errors": errs})
				return
			}
			trackerID, _ := asInt(body.Issue["tracker_id"])
			if trackerID <= 0 {
				trackerID = 1
			}
			statusID, _ := asInt(body.Issue["status_id"])
			if statusID <= 0 {
				statusID = 2
			}
			prioID, _ := asInt(body.Issue["priority_id"])
			if prioID <= 0 {
				prioID = 1
			}
			ownerID, _ := asInt(body.Issue["assigned_to_id"])
			verID, _ := asInt(body.Issue["fixed_version_id"])
			catID, _ := asInt(body.Issue["category_id"])
			parentID, _ := asInt(body.Issue["parent_issue_id"])
			prog, _ := asInt(body.Issue["done_ratio"])
			desc, _ := body.Issue["description"].(string)
			start, _ := body.Issue["start_date"].(string)
			due, _ := body.Issue["due_date"].(string)
			priv, _ := body.Issue["is_private"].(bool)
			est, hasEst := asFloat(body.Issue["estimated_hours"])
			ts := st.nextTimestamp()
			st.nextIssueID++
			ni := &mockIssue{
				id: st.nextIssueID, project: projID, tracker: trackerID, status: statusID, priority: prioID,
				owner: ownerID, version: verID, category: catID, parentID: parentID, progress: prog,
				title: subj, description: desc, start: start, due: due, created: ts, updated: ts,
				estimate: est, hasEstimate: hasEst, private: priv,
			}
			st.attachUploadsLocked(ni, body.Issue["uploads"])
			applyCustomFields(&ni.customFields, body.Issue["custom_fields"])
			st.issues = append([]*mockIssue{ni}, st.issues...)
			if parentID > 0 {
				if p := st.findIssue(parentID); p != nil {
					p.children = append(p.children, object{"id": ni.id, "subject": ni.title})
					p.updated = ts
				}
			}
			w.WriteHeader(http.StatusCreated)
			write(object{"issue": ni.json()})
		case "time_entries.json":
			var body struct {
				Entry map[string]any `json:"time_entry"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil || body.Entry == nil {
				w.WriteHeader(422)
				write(object{"errors": []string{"请求体无效"}})
				return
			}
			hrs, okHrs := asFloat(body.Entry["hours"])
			actID, _ := asInt(body.Entry["activity_id"])
			issueID, _ := asInt(body.Entry["issue_id"])
			projID, _ := asInt(body.Entry["project_id"])
			if !okHrs || hrs <= 0 || actID <= 0 || (issueID <= 0 && projID <= 0) {
				w.WriteHeader(422)
				write(object{"errors": []string{"工时、活动与目标不能为空"}})
				return
			}
			if issueID > 0 {
				if x := st.findIssue(issueID); x != nil {
					projID = x.project
					x.spent += hrs
					x.updated = st.nextTimestamp()
				}
			}
			if projID <= 0 {
				projID = 1
			}
			spentOn, _ := body.Entry["spent_on"].(string)
			if strings.TrimSpace(spentOn) == "" {
				spentOn = time.Now().Format("2006-01-02")
			}
			comments, _ := body.Entry["comments"].(string)
			st.nextTimeID++
			entry := object{
				"id":         st.nextTimeID,
				"project":    ref(projID, safeName(projects, projID)),
				"user":       ref(1, people[0]),
				"activity":   ref(actID, safeName(activities, actID)),
				"hours":      hrs,
				"comments":   comments,
				"spent_on":   spentOn,
				"created_on": st.nextTimestamp(),
			}
			if issueID > 0 {
				entry["issue"] = object{"id": issueID}
			}
			st.timeEntries = append(st.timeEntries, entry)
			w.WriteHeader(http.StatusCreated)
			write(object{"time_entry": entry})
		default:
			w.WriteHeader(405)
		}
		return

	case http.MethodPut:
		if strings.HasPrefix(path, "journals/") {
			var body struct {
				Journal struct {
					Notes *string `json:"notes"`
				} `json:"journal"`
			}
			if json.NewDecoder(req.Body).Decode(&body) != nil || body.Journal.Notes == nil {
				w.WriteHeader(422)
				return
			}
			for _, x := range st.issues {
				for i, j := range x.journals {
					if path != fmt.Sprintf("journals/%v.json", j["id"]) {
						continue
					}
					if j["user"].(object)["id"] != 1 {
						w.WriteHeader(403)
						return
					}
					x.updated = st.nextTimestamp()
					j["notes"] = *body.Journal.Notes
					j["updated_on"] = x.updated
					if *body.Journal.Notes == "" && j["details"] == nil {
						x.journals = append(x.journals[:i], x.journals[i+1:]...)
					}
					w.WriteHeader(204)
					return
				}
			}
			w.WriteHeader(404)
			return
		}
		if (strings.HasPrefix(path, "projects/1/wiki/") || strings.HasPrefix(path, "projects/demo/wiki/")) && strings.HasSuffix(path, ".json") {
			var body struct {
				WikiPage struct {
					Text     string `json:"text"`
					Comments string `json:"comments"`
					Version  int    `json:"version"`
				} `json:"wiki_page"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				w.WriteHeader(422)
				write(object{"errors": []string{"请求体无效"}})
				return
			}
			if body.WikiPage.Version > 0 && body.WikiPage.Version != st.wikiVersion {
				w.WriteHeader(http.StatusConflict)
				return
			}
			st.wikiText = body.WikiPage.Text
			st.wikiVersion++
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if strings.HasPrefix(path, "time_entries/") && strings.HasSuffix(path, ".json") {
			idStr := strings.TrimSuffix(strings.TrimPrefix(path, "time_entries/"), ".json")
			entryID, err := strconv.Atoi(idStr)
			if err != nil || entryID <= 0 {
				w.WriteHeader(404)
				return
			}
			var body struct {
				Entry map[string]any `json:"time_entry"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil || body.Entry == nil {
				w.WriteHeader(422)
				write(object{"errors": []string{"请求体无效"}})
				return
			}
			hrs, okHrs := asFloat(body.Entry["hours"])
			actID, _ := asInt(body.Entry["activity_id"])
			if !okHrs || hrs <= 0 || actID <= 0 {
				w.WriteHeader(422)
				write(object{"errors": []string{"工时与活动不能为空"}})
				return
			}
			for i := range st.timeEntries {
				eid, _ := asInt(st.timeEntries[i]["id"])
				if eid != entryID {
					continue
				}
				oldHrs, _ := asFloat(st.timeEntries[i]["hours"])
				oldIssueID := 0
				if issObj, ok := st.timeEntries[i]["issue"].(object); ok {
					oldIssueID, _ = asInt(issObj["id"])
				}
				newIssueID := oldIssueID
				hasIssueField := false
				if rawIssue, ok := body.Entry["issue_id"]; ok {
					hasIssueField = true
					newIssueID, _ = asInt(rawIssue)
				}
				if hasIssueField && newIssueID > 0 {
					target := st.findIssue(newIssueID)
					if target == nil {
						w.WriteHeader(422)
						write(object{"errors": []string{"关联工单不存在"}})
						return
					}
					st.timeEntries[i]["issue"] = object{"id": newIssueID}
					st.timeEntries[i]["project"] = ref(target.project, safeName(projects, target.project))
					if oldIssueID > 0 && oldIssueID != newIssueID {
						if ox := st.findIssue(oldIssueID); ox != nil {
							ox.spent = max(0, ox.spent-oldHrs)
							ox.updated = st.nextTimestamp()
						}
						target.spent += hrs
					} else {
						target.spent += hrs - oldHrs
					}
					target.updated = st.nextTimestamp()
				} else {
					if projID, ok := asInt(body.Entry["project_id"]); ok && projID > 0 {
						st.timeEntries[i]["project"] = ref(projID, safeName(projects, projID))
					}
					if oldIssueID > 0 {
						if x := st.findIssue(oldIssueID); x != nil {
							x.spent += hrs - oldHrs
							x.updated = st.nextTimestamp()
						}
					}
				}
				st.timeEntries[i]["hours"] = hrs
				st.timeEntries[i]["activity"] = ref(actID, safeName(activities, actID))
				if spentOn, ok := body.Entry["spent_on"].(string); ok && strings.TrimSpace(spentOn) != "" {
					st.timeEntries[i]["spent_on"] = strings.TrimSpace(spentOn)
				}
				if comments, ok := body.Entry["comments"].(string); ok {
					st.timeEntries[i]["comments"] = comments
				}
				w.WriteHeader(http.StatusNoContent)
				return
			}
			w.WriteHeader(404)
			return
		}
		if strings.HasPrefix(path, "checklists/") && strings.HasSuffix(path, ".json") {
			idStr := strings.TrimSuffix(strings.TrimPrefix(path, "checklists/"), ".json")
			itemID, err := strconv.Atoi(idStr)
			if err != nil || itemID <= 0 {
				w.WriteHeader(404)
				return
			}
			var body struct {
				Checklist struct {
					Done bool `json:"is_done"`
				} `json:"checklist"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				w.WriteHeader(422)
				return
			}
			for _, x := range st.issues {
				for i := range x.checklists {
					if cid, _ := asInt(x.checklists[i]["id"]); cid == itemID {
						x.checklists[i]["is_done"] = body.Checklist.Done
						x.updated = st.nextTimestamp()
						w.WriteHeader(http.StatusOK)
						write(object{"checklist": x.checklists[i]})
						return
					}
				}
			}
			w.WriteHeader(404)
			return
		}
		for _, x := range st.issues {
			if path == fmt.Sprintf("issues/%d.json", x.id) {
				var body struct {
					Issue map[string]any `json:"issue"`
				}
				if err := json.NewDecoder(req.Body).Decode(&body); err != nil || body.Issue == nil {
					w.WriteHeader(422)
					write(object{"errors": []string{"请求体无效"}})
					return
				}
				iss := body.Issue
				if rawSubj, ok := iss["subject"]; ok {
					s, _ := rawSubj.(string)
					if strings.TrimSpace(s) == "" {
						w.WriteHeader(422)
						write(object{"errors": []string{"主题不能为空"}})
						return
					}
					x.title = strings.TrimSpace(s)
				}
				if rawDesc, ok := iss["description"]; ok {
					x.description, _ = rawDesc.(string)
				}
				if raw, ok := iss["status_id"]; ok {
					if id, ok := asInt(raw); ok && id > 0 {
						x.status = id
					}
				}
				if raw, ok := iss["priority_id"]; ok {
					if id, ok := asInt(raw); ok && id > 0 {
						x.priority = id
					}
				}
				if raw, ok := iss["tracker_id"]; ok {
					if id, ok := asInt(raw); ok && id > 0 {
						x.tracker = id
					}
				}
				if raw, ok := iss["assigned_to_id"]; ok {
					if id, ok := asInt(raw); ok {
						x.owner = id
					}
				}
				if raw, ok := iss["fixed_version_id"]; ok {
					if id, ok := asInt(raw); ok {
						x.version = id
					}
				}
				if raw, ok := iss["category_id"]; ok {
					if id, ok := asInt(raw); ok {
						x.category = id
					}
				}
				if raw, ok := iss["parent_issue_id"]; ok {
					if id, ok := asInt(raw); ok {
						x.parentID = id
					}
				}
				applyCustomFields(&x.customFields, iss["custom_fields"])
				if raw, ok := iss["done_ratio"]; ok {
					if p, ok := asInt(raw); ok {
						x.progress = min(max(p, 0), 100)
					}
				}
				if raw, ok := iss["start_date"]; ok {
					x.start, _ = raw.(string)
				}
				if raw, ok := iss["due_date"]; ok {
					x.due, _ = raw.(string)
				}
				if raw, ok := iss["estimated_hours"]; ok {
					if s, isStr := raw.(string); isStr && strings.TrimSpace(s) == "" {
						x.estimate = 0
						x.hasEstimate = false
					} else if f, ok := asFloat(raw); ok {
						x.estimate = f
						x.hasEstimate = true
					}
				}
				ts := st.nextTimestamp()
				if rawNotes, ok := iss["notes"]; ok {
					notes, _ := rawNotes.(string)
					if strings.TrimSpace(notes) != "" {
						priv, _ := iss["private_notes"].(bool)
						st.nextJournalID++
						x.journals = append(x.journals, object{
							"id":            st.nextJournalID,
							"user":          ref(1, people[0]),
							"notes":         notes,
							"private_notes": priv,
							"created_on":    ts,
						})
					}
				}
				st.attachUploadsLocked(x, iss["uploads"])
				x.updated = ts
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		w.WriteHeader(404)
		return

	case http.MethodDelete:
		if strings.HasPrefix(path, "time_entries/") && strings.HasSuffix(path, ".json") {
			idStr := strings.TrimSuffix(strings.TrimPrefix(path, "time_entries/"), ".json")
			entryID, err := strconv.Atoi(idStr)
			if err != nil || entryID <= 0 {
				w.WriteHeader(404)
				return
			}
			for i := range st.timeEntries {
				eid, _ := asInt(st.timeEntries[i]["id"])
				if eid != entryID {
					continue
				}
				oldHrs, _ := asFloat(st.timeEntries[i]["hours"])
				if issObj, ok := st.timeEntries[i]["issue"].(object); ok {
					if issID, _ := asInt(issObj["id"]); issID > 0 {
						if x := st.findIssue(issID); x != nil {
							x.spent = max(0, x.spent-oldHrs)
							x.updated = st.nextTimestamp()
						}
					}
				}
				st.timeEntries = append(st.timeEntries[:i], st.timeEntries[i+1:]...)
				w.WriteHeader(http.StatusNoContent)
				return
			}
			w.WriteHeader(404)
			return
		}
		w.WriteHeader(404)
		return

	case http.MethodGet:
	default:
		w.WriteHeader(405)
		return
	}

	switch path {
	case "attachments/download/17":
		w.Header().Set("Content-Type", "image/png")
		pic := image.NewRGBA(image.Rect(0, 0, 280, 12))
		draw.Draw(pic, pic.Bounds(), image.NewUniform(color.RGBA{224, 230, 250, 255}), image.Point{}, draw.Src)
		draw.Draw(pic, image.Rect(0, 0, 190, 12), image.NewUniform(color.RGBA{66, 84, 196, 255}), image.Point{}, draw.Src)
		_ = png.Encode(w, pic)
	case "attachments/download/18":
		w.Header().Set("Content-Type", "image/png")
		pic := image.NewRGBA(image.Rect(0, 0, 160, 20))
		draw.Draw(pic, pic.Bounds(), image.NewUniform(color.RGBA{235, 245, 235, 255}), image.Point{}, draw.Src)
		draw.Draw(pic, image.Rect(10, 4, 150, 16), image.NewUniform(color.RGBA{56, 142, 60, 255}), image.Point{}, draw.Src)
		_ = png.Encode(w, pic)
	case "users/current.json":
		write(object{"user": object{"id": 1, "login": "linzhou", "lastname": "TEAM-A ", "firstname": "林舟"}})
	case "users/1.json":
		write(object{"user": object{"id": 1, "login": "linzhou", "lastname": "TEAM-A ", "firstname": "林舟"}})
	case "users/2.json":
		write(object{"user": object{"id": 2, "login": "zhouning", "lastname": "TEAM-B ", "firstname": "周宁"}})
	case "users/3.json":
		write(object{"user": object{"id": 3, "login": "chenmo", "lastname": "陈", "firstname": "墨"}})
	case "projects.json":
		projs := make([]object, 0, len(projects))
		for i, n := range projects {
			item := object{"id": i + 1, "name": n, "identifier": projectIDs[i]}
			if projectParents[i] > 0 {
				pidx := projectParents[i] - 1
				item["parent"] = ref(projectParents[i], projects[pidx])
			}
			projs = append(projs, item)
		}
		write(object{"projects": projs, "total_count": len(projs)})
	case "trackers.json":
		write(object{"trackers": refs(trackers...)})
	case "issue_statuses.json":
		write(object{"issue_statuses": refs(states...)})
	case "enumerations/issue_priorities.json":
		write(object{"issue_priorities": refs(priorities...)})
	case "enumerations/time_entry_activities.json":
		write(object{"time_entry_activities": refs(activities...)})
	case "projects/1.json":
		write(object{"project": object{
			"id":                  1,
			"name":                projects[0],
			"identifier":          projectIDs[0],
			"trackers":            refs(trackers...),
			"issue_categories":    refs(categories...),
			"issue_custom_fields": []object{{"id": 10, "name": "分支名称"}, {"id": 11, "name": "测试任务类型"}, {"id": 12, "name": "实际完成日期"}},
		}})
	case "projects/2.json":
		write(object{"project": object{
			"id":                  2,
			"name":                projects[1],
			"identifier":          projectIDs[1],
			"trackers":            refs(trackers...),
			"issue_categories":    []object{},
			"issue_custom_fields": []object{{"id": 10, "name": "分支名称"}},
		}})
	case "projects/1/versions.json":
		write(object{"versions": []object{
			{"id": 9, "name": "v1.0-closed", "status": "closed", "due_date": "2025-01-01"},
			{"id": 3, "name": "v2.0-locked", "status": "locked", "due_date": "2026-06-01"},
			{"id": 5, "name": "v2.3-tbd", "status": "open"},
			{"id": 2, "name": "v2.2", "status": "open", "due_date": "2027-06-30"},
			{"id": 1, "name": "v2.1", "status": "open", "due_date": "2027-01-15"},
		}})
	case "projects/1/issue_categories.json":
		write(object{"issue_categories": refs(categories...)})
	case "projects/2/issue_categories.json":
		write(object{"issue_categories": []object{}})
	case "projects/1/memberships.json", "projects/2/memberships.json":
		allMembers := []object{{"user": ref(1, people[0])}, {"user": ref(2, people[1])}, {"user": ref(3, "陈墨")}}
		off, _ := strconv.Atoi(q.Get("offset"))
		lim, _ := strconv.Atoi(q.Get("limit"))
		if lim <= 0 {
			lim = 100
		}
		off = min(max(0, off), len(allMembers))
		end := min(off+lim, len(allMembers))
		write(object{"memberships": allMembers[off:end], "total_count": len(allMembers), "offset": off, "limit": lim})
	case "time_entries.json":
		from, to := q.Get("from"), q.Get("to")
		var matched []object
		for _, item := range st.timeEntries {
			d, _ := item["spent_on"].(string)
			if (from == "" || d >= from) && (to == "" || d <= to) {
				matched = append(matched, item)
			}
		}
		write(object{"time_entries": matched, "total_count": len(matched), "offset": 0, "limit": 100})
	case "projects/3.json", "projects/4.json":
		idx := 2
		if path == "projects/4.json" {
			idx = 3
		}
		write(object{"project": object{
			"id":                  idx + 1,
			"name":                projects[idx],
			"identifier":          projectIDs[idx],
			"trackers":            refs(trackers...),
			"issue_categories":    refs(categories...),
			"issue_custom_fields": []object{{"id": 10, "name": "分支名称"}},
		}})
	case "projects/3/versions.json", "projects/4/versions.json":
		write(object{"versions": []object{
			{"id": 1, "name": "v2.1", "status": "open", "due_date": "2027-01-15"},
		}})
	case "projects/3/issue_categories.json", "projects/4/issue_categories.json":
		write(object{"issue_categories": refs(categories...)})
	case "projects/3/memberships.json", "projects/4/memberships.json":
		allMembers := []object{{"user": ref(1, people[0])}, {"user": ref(2, people[1])}}
		write(object{"memberships": allMembers, "total_count": len(allMembers), "offset": 0, "limit": 100})
	case "projects/1/wiki/index.json", "projects/demo/wiki/index.json":
		write(object{"wiki_pages": []object{
			{"title": "Wiki"},
			{"title": "运维指南", "parent": object{"title": "Wiki"}},
			{"title": wikiTitle, "parent": object{"title": "运维指南"}},
		}})
	case "projects/1/wiki/Wiki.json", "projects/demo/wiki/Wiki.json":
		write(object{"wiki_page": object{"title": "Wiki", "text": "h1. 项目文档首页", "version": 1, "author": ref(1, people[0])}})
	case "projects/1/wiki/运维指南.json", "projects/demo/wiki/运维指南.json":
		write(object{"wiki_page": object{"title": "运维指南", "text": "h1. 运维指南\n\n请查看 [[" + wikiTitle + "]]。", "version": 1, "author": ref(1, people[0]), "parent": object{"title": "Wiki"}}})
	case "projects/1/wiki/" + wikiTitle + ".json", "projects/demo/wiki/" + wikiTitle + ".json":
		write(object{"wiki_page": object{"title": wikiTitle, "text": st.wikiText, "version": st.wikiVersion, "author": ref(1, people[0]), "parent": object{"title": "运维指南"}}})
	case "queries.json":
		write(object{"queries": []object{
			{"id": 1, "name": "关键问题清单", "is_public": true, "project_id": 0},
			{"id": 2, "name": "待复核 Bug", "is_public": true, "project_id": 1},
		}})
	case "queries/filter":
		w.Header().Set("Content-Type", "application/json")
		if q.Get("name") == "watcher_id" {
			_ = json.NewEncoder(w).Encode([][]string{{"<< me >>", "me"}, {people[0], "1"}, {people[1], "2"}})
			return
		}
		_ = json.NewEncoder(w).Encode([][]string{})
	case "issues.json", "search.json", "projects/1/search.json":
		rows := []object{}
		key := "issues"
		if path == "issues.json" {
			var matched []*mockIssue
			for _, x := range st.issues {
				if x.matches(q) {
					matched = append(matched, x)
				}
			}
			sortParam := strings.ToLower(strings.TrimSpace(q.Get("sort")))
			statusRank := func(statusID int) int {
				switch statusID {
				case 2: // 新建
					return 0
				case 1: // 处理中
					return 1
				default: // 已关闭
					return 2
				}
			}
			slices.SortStableFunc(matched, func(a, b *mockIssue) int {
				switch {
				case strings.HasPrefix(sortParam, "status:asc"):
					if d := statusRank(a.status) - statusRank(b.status); d != 0 {
						return d
					}
				case strings.HasPrefix(sortParam, "created_on:asc"):
					if a.created != b.created {
						return strings.Compare(a.created, b.created)
					}
				case strings.HasPrefix(sortParam, "created_on:desc"):
					if a.created != b.created {
						return strings.Compare(b.created, a.created)
					}
				case strings.HasPrefix(sortParam, "done_ratio:desc"):
					if a.progress != b.progress {
						return b.progress - a.progress
					}
				case strings.HasPrefix(sortParam, "done_ratio:asc"):
					if a.progress != b.progress {
						return a.progress - b.progress
					}
				}
				return b.id - a.id
			})
			for _, x := range matched {
				rows = append(rows, x.json())
			}
		} else {
			key = "results"
			add := func(title, desc, link string) {
				text := title
				if q.Get("titles_only") == "" {
					text += " " + desc
				}
				for _, word := range strings.Fields(strings.ToLower(q.Get("q"))) {
					if !strings.Contains(strings.ToLower(text), word) {
						return
					}
				}
				rows = append(rows, object{"title": title, "url": "/demo/" + link})
			}
			if q.Get("wiki_pages") == "1" {
				add(wikiTitle, wikiBody, "projects/1/wiki/"+wikiTitle)
			} else {
				for _, x := range st.issues {
					add(x.title, x.description, fmt.Sprintf("issues/%d", x.id))
				}
			}
		}
		off, _ := strconv.Atoi(q.Get("offset"))
		off = min(max(0, off), len(rows))
		limit := 2
		if path == "issues.json" && q.Get("issue_id") != "" {
			if l, err := strconv.Atoi(q.Get("limit")); err == nil && l > 0 {
				limit = l
			}
		} else if path == "issues.json" && q.Get("sort") != "" {
			if l, err := strconv.Atoi(q.Get("limit")); err == nil && l > 0 {
				limit = l
			}
		}
		write(object{key: rows[off:min(off+limit, len(rows))], "offset": off, "total_count": len(rows), "limit": limit})
	default:
		// 问题列表 HTML 元数据页面（/issues 与 /projects/<slug>/issues）
		if path == "issues" || (strings.HasPrefix(path, "projects/") && strings.HasSuffix(path, "/issues")) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			var stOpts, trOpts, prOpts, pjOpts strings.Builder
			for i, n := range states {
				if i > 0 {
					stOpts.WriteByte(',')
				}
				fmt.Fprintf(&stOpts, `["%s","%d"]`, n, i+1)
			}
			for i, n := range trackers {
				if i > 0 {
					trOpts.WriteByte(',')
				}
				fmt.Fprintf(&trOpts, `["%s","%d"]`, n, i+1)
			}
			for i, n := range priorities {
				if i > 0 {
					prOpts.WriteByte(',')
				}
				fmt.Fprintf(&prOpts, `["%s","%d"]`, n, i+1)
			}
			for i, n := range projects {
				if i > 0 {
					pjOpts.WriteByte(',')
				}
				fmt.Fprintf(&pjOpts, `["%s","%d"]`, n, i+1)
			}
			fmt.Fprintf(w, `<!doctype html><html><head><script>
var operatorLabels = {"o":"未关闭","c":"已关闭","=":"等于","!":"不等于","~":"包含","!~":"不包含","*":"全部","!*":"为空"};
var operatorByType = {"list":["=","!"],"list_status":["o","=","!","c","*"],"list_optional":["=","!","!*","*"],"string":["~","=","!~","!","^","$","!*","*"],"integer":["=",">=","<=","><","!*","*"],"date_past":["=",">=","<=","><",">t-","<t-","t","ld","w","lw","m","lm","y","!*","*"]};
var availableFilters = {"status_id":{"type":"list_status","name":"状态","values":[%s]},"issue_id":{"type":"integer","name":"问题"},"project_id":{"type":"list","name":"项目","values":[%s]},"tracker_id":{"type":"list","name":"跟踪","values":[%s]},"priority_id":{"type":"list","name":"优先级","values":[%s]},"assigned_to_id":{"type":"list_optional","name":"指派给","values":[["<< 我 >>","me"],["%s","1"],["%s","2"]]},"watcher_id":{"type":"list","name":"跟踪者","remote":true},"subject":{"type":"string","name":"主题"},"updated_on":{"type":"date_past","name":"更新于"},"cf_10":{"type":"string","name":"分支名称"}};
</script></head><body><select id="add_filter_select"><option value=""></option><option value="issue_id">问题</option><option value="project_id">项目</option><option value="tracker_id">跟踪</option><option value="priority_id">优先级</option><option value="assigned_to_id">指派给</option><option value="watcher_id">跟踪者</option><option value="subject">主题</option><optgroup label="日期"><option value="updated_on">更新于</option></optgroup><optgroup label="自定义字段"><option value="cf_10">分支名称</option></optgroup></select></body></html>`,
				stOpts.String(), pjOpts.String(), trOpts.String(), prOpts.String(), people[0], people[1])
			return
		}
		if strings.HasPrefix(path, "projects/") && strings.HasSuffix(path, "/issues.json") {
			slug := strings.TrimSuffix(strings.TrimPrefix(path, "projects/"), "/issues.json")
			pid := 0
			for i, id := range projectIDs {
				if id == slug || strconv.Itoa(i+1) == slug {
					pid = i + 1
					break
				}
			}
			var matched []*mockIssue
			for _, x := range st.issues {
				if pid > 0 && x.project != pid {
					continue
				}
				if x.matches(q) {
					matched = append(matched, x)
				}
			}
			slices.SortStableFunc(matched, func(a, b *mockIssue) int { return b.id - a.id })
			rows := make([]object, 0, len(matched))
			for _, x := range matched {
				rows = append(rows, x.json())
			}
			off, _ := strconv.Atoi(q.Get("offset"))
			off = min(max(0, off), len(rows))
			limit := 50
			if l, err := strconv.Atoi(q.Get("limit")); err == nil && l > 0 {
				limit = l
			}
			write(object{"issues": rows[off:min(off+limit, len(rows))], "offset": off, "total_count": len(rows), "limit": limit})
			return
		}
		if strings.HasPrefix(path, "attachments/download/") {
			idStr := strings.TrimPrefix(path, "attachments/download/")
			if idx := strings.IndexByte(idStr, '/'); idx >= 0 {
				idStr = idStr[:idx]
			}
			if id, err := strconv.Atoi(idStr); err == nil {
				if data, ok := st.attachments[id]; ok {
					w.Header().Set("Content-Type", "application/octet-stream")
					_, _ = w.Write(data)
					return
				}
			}
		}
		for _, x := range st.issues {
			if path == fmt.Sprintf("issues/%d/checklists.json", x.id) {
				write(object{"checklists": x.checklists})
				return
			}
			if path == fmt.Sprintf("issues/%d.json", x.id) {
				write(object{"issue": x.json()})
				return
			}
			if path == fmt.Sprintf("issues/%d", x.id) {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				var cfHTML strings.Builder
				cfHTML.WriteString(`<p><label for="issue_custom_field_values_10">分支名称 <span class="required">*</span></label><input id="issue_custom_field_values_10" class="string_cf" type="text"></p>`)
				if x.tracker == 1 {
					cfHTML.WriteString(`<p><label for="issue_custom_field_values_11">测试任务类型 <span class="required">*</span></label><select id="issue_custom_field_values_11" class="list_cf"><option value="">&nbsp;</option><option value="功能测试">功能测试</option><option value="回归测试">回归测试</option><option value="性能测试">性能测试</option></select></p>`)
					cfHTML.WriteString(`<p><label for="issue_custom_field_values_14">兼容性测试</label><select id="issue_custom_field_values_14" class="list_cf"><option value="">&nbsp;</option><option value="是">是</option><option value="否">否</option></select></p>`)
				} else {
					cfHTML.WriteString(`<p><label for="issue_custom_field_values_12">实际完成日期</label><input id="issue_custom_field_values_12" class="date_cf" type="date"></p>`)
				}
				cfHTML.WriteString(`<p><label>指派给(多人)</label><input type="checkbox" name="issue[custom_field_values][13][]" value="1"><input type="checkbox" name="issue[custom_field_values][13][]" value="2"><input type="checkbox" name="issue[custom_field_values][13][]" value="3"></p>`)
				var stOpts strings.Builder
				for i, sn := range states {
					sel := ""
					if i+1 == x.status {
						sel = " selected"
					}
					fmt.Fprintf(&stOpts, `<option value="%d"%s>%s</option>`, i+1, sel, sn)
				}
				var trOpts strings.Builder
				for i, tn := range trackers {
					sel := ""
					if i+1 == x.tracker {
						sel = " selected"
					}
					fmt.Fprintf(&trOpts, `<option value="%d"%s>%s</option>`, i+1, sel, tn)
				}
				fmt.Fprintf(w, `<html><body><form id="issue-form">`+
					`<p><label for="issue_project_id">项目 <span class="required">*</span></label><select id="issue_project_id"><option value="%d" selected>%s</option></select></p>`+
					`<p><label for="issue_tracker_id">跟踪 <span class="required">*</span></label><select id="issue_tracker_id">%s</select></p>`+
					`<p><label for="issue_status_id">状态 <span class="required">*</span></label><select id="issue_status_id">%s</select></p>`+
					`<p><label for="issue_subject">主题 <span class="required">*</span></label><input id="issue_subject" type="text"></p>`+
					`<p><label for="issue_description">描述</label><textarea id="issue_description"></textarea></p>`+
					`<p><label for="issue_assigned_to_id">指派给</label><select id="issue_assigned_to_id"></select></p>`+
					`<p><label for="issue_fixed_version_id">目标版本</label><select id="issue_fixed_version_id"></select></p>`+
					`<p><label for="issue_parent_issue_id">父任务</label><input id="issue_parent_issue_id" type="text"></p>`+
					`<p><label for="issue_start_date">开始日期</label><input id="issue_start_date" type="date"></p>`+
					`<p><label for="issue_due_date">计划完成日期</label><input id="issue_due_date" type="date"></p>`+
					`<p><label for="issue_estimated_hours">预期时间</label><input id="issue_estimated_hours" type="text"></p>`+
					`<p><label for="issue_done_ratio">%% 完成</label><select id="issue_done_ratio"></select></p>`+
					`<p><label for="issue_category_id">类别</label><select id="issue_category_id"></select></p>`+
					`%s</form><a class="user" href="/demo/users/1">@linzhou</a></body></html>`,
					x.project, safeName(projects, x.project), trOpts.String(), stOpts.String(), cfHTML.String())
				return
			}
		}
		w.WriteHeader(404)
	}
}

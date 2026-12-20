//go:build dev && mock

// Package mockserver runs a read-only Redmine fixture on a random loopback port.
package mockserver

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"time"

	"reddesk/internal/redmine"
)

type Server struct {
	*httptest.Server
	Client *redmine.Client
}

func Start() *Server {
	s := httptest.NewTLSServer(http.HandlerFunc(serve))
	return &Server{s, redmine.Fixture(s)}
}

type object = map[string]any
type record struct {
	id, project, tracker, status, priority, owner, progress int
	title, description                                      string
}

var issues = []record{
	{8042, 1, 1, 1, 2, 1, 60, "网络重连后进度未更新", "断线重连后进度仍停留在 68%，刷新后恢复。"},
	{8031, 1, 2, 2, 1, 1, 20, "验证快照清理逻辑（并行备份与恢复场景中跨多个节点处理异常退出、任务取消和资源回收后的重试与状态刷新）", "检查快照清理后的任务状态。"},
	{8029, 1, 2, 1, 4, 1, 80, "增加备份一致性检查", "验证增量备份的校验和。"},
	{8026, 2, 1, 2, 3, 2, 0, "资源池筛选异常", "切换项目后清空旧条件。"},
	{7994, 1, 1, 3, 1, 1, 100, "恢复任务事件重复", "重连时去重。"},
}
var projects = []string{"示例项目", "基础设施"}
var projectIDs = []string{"demo", "infra"}
var trackers = []string{"Bug", "Task"}
var states = []string{"处理中", "新建", "已关闭"}
var priorities = []string{"普通", "高", "紧急", "低"}
var people = []string{"林舟", "周宁"}

const wikiTitle = "恢复排障手册"
const wikiBody = "检查网络重连后收到的任务事件序号，详见 #8042。"

func ref(id int, name string) object { return object{"id": id, "name": name} }
func refs(names ...string) []object {
	a := make([]object, 0, len(names))
	for i, n := range names {
		a = append(a, ref(i+1, n))
	}
	return a
}
func (x record) json() object {
	d := object{"id": x.id, "subject": x.title, "description": x.description,
		"project": ref(x.project, projects[x.project-1]), "tracker": ref(x.tracker, trackers[x.tracker-1]),
		"status": ref(x.status, states[x.status-1]), "priority": ref(x.priority, priorities[x.priority-1]),
		"author": ref(2, people[1]), "assigned_to": ref(x.owner, people[x.owner-1]),
		"fixed_version": ref(1, "v2.1"), "category": ref(1, "网络"),
		"created_on": "2026-12-15T01:30:00Z", "updated_on": "2026-12-18T02:20:00Z",
		"done_ratio": x.progress, "estimated_hours": 5, "spent_hours": 3,
		"custom_fields": []object{{"name": "分支名称", "value": fmt.Sprintf("feature/demo-%d", x.id)}},
		"journals": []object{
			{"id": 1, "user": ref(2, people[1]), "notes": "", "created_on": "2026-12-17T08:10:00Z",
				"details": []object{{"property": "attr", "name": "status_id", "old_value": "2", "new_value": "1"}}},
			{"id": 2, "user": ref(2, people[1]), "notes": "请在演示环境验证。", "created_on": "2026-12-18T02:20:00Z"},
		}}
	if x.id == 8042 {
		d["description"] = "h2. 复现步骤\n" + x.description +
			"\n\n!{width: 80%}progress.png(进度)!\n\n!{width: 334px}.clipboard-202612021115-udogd.png!\n\n<pre><code class=\"shell\">\necho \"hello reddesk\"\n</code></pre>\n\n" +
			"|_. 阶段 |_. 状态 |_. 耗时 |\n" +
			"| 重连检测 |=. 通过 |>. 120ms |\n" +
			"| 游标同步 |=. 待验证 |>. 45ms |\n\n" +
			"参考 [[恢复排障手册|查看排障手册]] 与关联工单 #8031。"
		d["parent"] = object{"id": 8029}
		d["children"] = []object{{"id": 8031, "subject": issues[1].title}}
		d["relations"] = []object{{"issue_id": 8042, "issue_to_id": 8026, "relation_type": "relates"}}
		d["attachments"] = []object{
			{"id": 17, "filename": "progress.png"},
			{"id": 18, "filename": "clipboard-202612021115-udogd.png"},
			{"filename": "example.log", "filesize": 64, "author": ref(1, people[0])},
		}
		d["journals"] = []object{
			{"id": 1, "user": ref(2, people[1]), "notes": "", "created_on": "2026-12-17T08:10:00Z",
				"details": []object{{"property": "attr", "name": "status_id", "old_value": "2", "new_value": "1"}}},
			{"id": 2, "user": ref(1, people[0]), "notes": "已定位是重连后事件游标未同步导致，正在补充校验逻辑。", "created_on": "2026-12-17T10:15:00Z"},
			{"id": 3, "user": ref(2, people[1]), "notes": "补充测试日志与现场截图供复核。", "created_on": "2026-12-17T14:20:00Z"},
			{"id": 4, "user": ref(1, people[0]), "notes": "压测环境已连续运行 4 小时，断点续传恢复正常，待合并后提交验证。", "created_on": "2026-12-18T01:05:00Z"},
			{"id": 5, "user": ref(2, people[1]), "notes": "请顺便核对多节点并发断开时的资源释放状态，确认无残留句柄。", "created_on": "2026-12-18T01:40:00Z"},
			{"id": 6, "user": ref(1, people[0]), "notes": "已核对连接池与后台定时器回收情况，重连 20 次后句柄数保持稳定。", "created_on": "2026-12-18T01:55:00Z"},
			{"id": 7, "user": ref(2, people[1]), "notes": "已确认缓存清理逻辑在窗口关闭与账号切换时均会触发，无遗留状态。", "created_on": "2026-12-18T02:05:00Z"},
			{"id": 8, "user": ref(2, people[1]), "notes": "请在演示环境验证。\n\n!{width: 334px}.clipboard-202612021115-udogd.png!", "created_on": "2026-12-18T02:20:00Z"},
		}
	}
	return d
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

func (x record) matches(q url.Values) bool {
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
func serve(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodGet {
		w.WriteHeader(405)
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
		write(object{"user": object{"id": 1, "login": people[0]}})
	case "projects.json":
		projs := make([]object, 0, len(projects))
		for i, n := range projects {
			projs = append(projs, object{"id": i + 1, "name": n, "identifier": projectIDs[i]})
		}
		write(object{"projects": projs, "total_count": len(projs)})
	case "trackers.json":
		write(object{"trackers": refs(trackers...)})
	case "issue_statuses.json":
		write(object{"issue_statuses": refs(states...)})
	case "enumerations/issue_priorities.json":
		write(object{"issue_priorities": refs(priorities...)})
	case "projects/1/versions.json":
		write(object{"versions": refs("v2.1", "v2.2")})
	case "projects/1/issue_categories.json":
		write(object{"issue_categories": refs("网络", "存储")})
	case "projects/1/memberships.json":
		write(object{"memberships": []object{{"user": ref(1, people[0])}, {"user": ref(2, people[1])}}})
	case "time_entries.json":
		now := time.Now()
		weekday := (int(now.Weekday()) + 6) % 7
		monday := now.AddDate(0, 0, -weekday)
		monStr := monday.Format("2006-01-02")
		todayStr := now.Format("2006-01-02")
		from, to := q.Get("from"), q.Get("to")
		all := []object{
			{"id": 101, "project": ref(1, projects[0]), "issue": object{"id": 8042}, "user": ref(1, people[0]), "activity": ref(1, "开发"), "hours": 3.5, "comments": "排查重连进度同步", "spent_on": monStr},
			{"id": 102, "project": ref(1, projects[0]), "issue": object{"id": 8029}, "user": ref(1, people[0]), "activity": ref(2, "测试"), "hours": 2.0, "comments": "补充校验用例", "spent_on": todayStr},
			{"id": 103, "project": ref(2, projects[1]), "user": ref(1, people[0]), "activity": ref(3, "沟通"), "hours": 1.5, "comments": "版本同步评审", "spent_on": todayStr},
		}
		var matched []object
		for _, item := range all {
			d, _ := item["spent_on"].(string)
			if (from == "" || d >= from) && (to == "" || d <= to) {
				matched = append(matched, item)
			}
		}
		write(object{"time_entries": matched, "total_count": len(matched), "offset": 0, "limit": 100})
	case "projects/1/wiki/index.json", "projects/demo/wiki/index.json":
		write(object{"wiki_pages": []object{{"title": wikiTitle}}})
	case "projects/1/wiki/" + wikiTitle + ".json", "projects/demo/wiki/" + wikiTitle + ".json":
		write(object{"wiki_page": object{"title": wikiTitle, "text": wikiBody, "version": 3, "author": ref(1, people[0])}})
	case "issues.json", "search.json", "projects/1/search.json":
		rows := []object{}
		key := "issues"
		if path == "issues.json" {
			for _, x := range issues {
				if x.matches(q) {
					rows = append(rows, x.json())
				}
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
				for _, x := range issues {
					add(x.title, x.description, fmt.Sprintf("issues/%d", x.id))
				}
			}
		}
		off, _ := strconv.Atoi(q.Get("offset"))
		off = min(max(0, off), len(rows))
		write(object{key: rows[off:min(off+2, len(rows))], "offset": off, "total_count": len(rows), "limit": 2})
	default:
		for _, x := range issues {
			if path == fmt.Sprintf("issues/%d.json", x.id) {
				write(object{"issue": x.json()})
				return
			}
		}
		w.WriteHeader(404)
	}
}

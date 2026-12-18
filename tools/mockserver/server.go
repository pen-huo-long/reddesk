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
	id, tracker, status, owner int
	title, description         string
}

var issues = []record{
	{8042, 1, 1, 1, "网络重连后进度未更新", "断线重连后进度仍停留在 68%，刷新后恢复。"},
	{8031, 2, 2, 1, "验证快照清理逻辑（并行备份与恢复场景中跨多个节点处理异常退出、任务取消和资源回收后的重试与状态刷新）", "检查快照清理后的任务状态。"},
	{8029, 2, 1, 1, "增加备份一致性检查", "验证增量备份的校验和。"},
	{8026, 1, 2, 2, "资源池筛选异常", "切换项目后清空旧条件。"},
	{7994, 1, 3, 1, "恢复任务事件重复", "重连时去重。"},
}
var trackers = []string{"Bug", "Task"}
var states = []string{"处理中", "新建", "已关闭"}
var people = []string{"林舟", "周宁"}

const wikiTitle = "恢复排障手册"
const wikiBody = "检查网络重连后收到的任务事件序号。"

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
		"project": ref(1, "示例项目"), "tracker": ref(x.tracker, trackers[x.tracker-1]),
		"status": ref(x.status, states[x.status-1]), "priority": ref(1, "普通"),
		"author": ref(2, people[1]), "assigned_to": ref(x.owner, people[x.owner-1]),
		"created_on": "2026-12-15T01:30:00Z", "updated_on": "2026-12-18T02:20:00Z",
		"done_ratio": 60, "estimated_hours": 5, "spent_hours": 3,
		"custom_fields": []object{{"name": "分支名称", "value": fmt.Sprintf("feature/demo-%d", x.id)}},
		"journals":      []object{{"user": ref(2, people[1]), "notes": "请在演示环境验证。", "created_on": "2026-12-18T02:20:00Z"}}}
	if x.id == 8042 {
		d["description"] = "h2. 复现步骤\n" + x.description + "\n\n!{width: 80%}progress.png(进度)!"
		d["children"] = []object{{"id": 8031, "subject": issues[1].title}}
		d["attachments"] = []object{{"id": 17, "filename": "progress.png"}, {"filename": "example.log", "filesize": 64, "author": ref(1, people[0])}}
	}
	return d
}
func (x record) matches(q url.Values) bool {
	if s := q.Get("issue_id"); s != "" && !strings.Contains(","+s+",", fmt.Sprintf(",%d,", x.id)) {
		return false
	}
	if q.Get("assigned_to_id") == "me" && x.owner != 1 {
		return false
	}
	if t := q.Get("tracker_id"); t != "" && t != strconv.Itoa(x.tracker) {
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
	case "users/current.json":
		write(object{"user": object{"id": 1, "login": people[0]}})
	case "projects.json":
		write(object{"projects": refs("示例项目"), "total_count": 1})
	case "trackers.json":
		write(object{"trackers": refs(trackers...)})
	case "issue_statuses.json":
		write(object{"issue_statuses": refs(states...)})
	case "enumerations/issue_priorities.json":
		write(object{"issue_priorities": refs("普通")})
	case "projects/1/wiki/index.json":
		write(object{"wiki_pages": []object{{"title": wikiTitle}}})
	case "projects/1/wiki/" + wikiTitle + ".json":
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

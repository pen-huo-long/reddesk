package ui

import (
	"fmt"
	"slices"
	"strings"

	v "github.com/vivaui/viva/ui"

	r "reddesk/internal/redmine"
	"reddesk/internal/ui/components"
)

func refName(a []r.Ref, id int) string {
	switch id {
	case 0:
		return "不限"
	case -1:
		return "未关闭"
	case -2:
		return "已关闭"
	}
	for _, x := range a {
		if x.ID == id {
			return x.Name
		}
	}
	return fmt.Sprintf("#%d", id)
}

func pick(label string, value *int, refs []r.Ref) {
	ids := []int{0}
	if label == "状态" {
		ids = append(ids, -1, -2)
	}
	for _, x := range refs {
		ids = append(ids, x.ID)
	}
	if !slices.Contains(ids, *value) {
		ids = append(ids, *value)
	}
	components.Row(func() {
		v.Text(label).Width(62)
		v.Select(value, ids, func(i int) string { return refName(refs, i) }).Grow(1)
	})
}

func (m *model) summary(q r.Query) string {
	a := []string{}
	if q.Text != "" {
		a = append(a, "“"+q.Text+"”")
	}
	if q.Project != 0 {
		a = append(a, refName(m.Catalog.Projects, q.Project))
	}
	if q.Wiki {
		a = append(a, "Wiki")
	} else {
		if q.Mine {
			a = append(a, "指派给我")
		}
		if q.Status != 0 {
			a = append(a, refName(m.Catalog.Statuses, q.Status))
		}
		if q.Tracker != 0 {
			a = append(a, refName(m.Catalog.Trackers, q.Tracker))
		}
		if q.Priority != 0 {
			a = append(a, refName(m.Catalog.Priorities, q.Priority))
		}
	}
	if q.Titles {
		a = append(a, "仅标题")
	}
	if len(a) == 0 {
		return "全部可见工单"
	}
	return strings.Join(a, "  ·  ")
}

func (m *model) filters() {
	q := &m.Query
	components.Title("筛选条件")
	if q.Wiki {
		components.Small("选项目后留空关键词，可浏览 Wiki 目录")
	}
	if !m.CatalogDone {
		components.Small("正在载入项目及字段…")
	} else if m.Catalog.Partial {
		components.Small("部分筛选项不可用")
	}
	pick("项目", &q.Project, m.Catalog.Projects)
	if !q.Wiki {
		pick("状态", &q.Status, m.Catalog.Statuses)
		pick("类型", &q.Tracker, m.Catalog.Trackers)
		pick("优先级", &q.Priority, m.Catalog.Priorities)
		v.Checkbox(&q.Mine, "仅指派给我")
	}
	v.Checkbox(&q.Titles, "仅在标题中搜索")
	components.Small("精确编号和链接直接打开，忽略其他条件")
	components.Row(func() {
		if v.Button("应用筛选").Clicked() {
			m.narrowed = true
			m.panel = ""
			m.Run(false)
		}
		if components.Secondary("重置") {
			*q = r.Query{Wiki: q.Wiki}
		}
		if components.Secondary("保存预设") {
			m.panel = "预设"
		}
	})
}

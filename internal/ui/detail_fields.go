package ui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	v "github.com/vivaui/viva/ui"

	r "reddesk/internal/redmine"
)

func date(s string) string {
	if t, e := time.Parse(time.RFC3339, s); e == nil {
		return t.Local().Format("2006-01-02 15:04")
	}
	return s
}

func value(x any) string {
	if x == nil {
		return "—"
	}
	if a, ok := x.([]any); ok {
		var parts []string
		for _, el := range a {
			parts = append(parts, value(el))
		}
		return value(strings.Join(parts, "、"))
	}
	if s := fmt.Sprint(x); s != "" {
		return s
	}
	return "—"
}

func hours(x *float64) string {
	if x == nil {
		return "—"
	}
	return fmt.Sprintf("%g h", *x)
}

func attrRow(k string, render func()) {
	v.Row().FillWidth().Items(v.Center).Gap(10).Children(func() {
		v.Wrap(k).Width(118).Shrink(0).FontSize(13).Muted()
		v.Row().Basis(0).Grow(1).Items(v.Center).Children(render)
	})
}

func pairRow(k string, left func(), l string, right func()) {
	v.Row().FillWidth().Items(v.Center).Gap(12).Children(func() {
		v.Column().Basis(0).Grow(1).Children(func() { attrRow(k, left) })
		v.Column().Basis(0).Grow(1).Children(func() { attrRow(l, right) })
	})
}

func attr(k string, x any) {
	v.Row().FillWidth().Gap(10).Children(func() {
		v.Wrap(k).Width(118).Shrink(0).FontSize(13).Muted()
		v.Wrap(value(x)).Basis(0).Grow(1)
	})
}

func pair(k string, x any, l string, y any) {
	v.Row().FillWidth().Gap(12).Children(func() {
		v.Column().Basis(0).Grow(1).Children(func() { attr(k, x) })
		v.Column().Basis(0).Grow(1).Children(func() { attr(l, y) })
	})
}

func names(refs []r.Ref) string {
	var list []string
	for _, x := range refs {
		list = append(list, x.Name)
	}
	return strings.Join(list, "、")
}

func body(s string) { v.Wrap(value(s)).FillWidth() }

func nonempty(ss ...string) []string {
	return slices.DeleteFunc(ss, func(s string) bool { return s == "" })
}

func isBranchFieldName(name string) bool {
	return strings.TrimSpace(name) == "分支名称"
}

func isMultiAssigneeFieldName(name string) bool {
	s := strings.TrimSpace(name)
	return s == "指派给(多人)" || s == "指派给（多人）"
}

func (m *model) formatMultiAssigneeValue(x *r.Issue, raw any) string {
	var items []string
	switch v := raw.(type) {
	case nil:
		return ""
	case []any:
		for _, el := range v {
			if s := strings.TrimSpace(fmt.Sprint(el)); s != "" {
				items = append(items, s)
			}
		}
	case []string:
		for _, s := range v {
			if t := strings.TrimSpace(s); t != "" {
				items = append(items, t)
			}
		}
	default:
		if s := strings.TrimSpace(fmt.Sprint(v)); s != "" {
			for _, part := range strings.Split(strings.NewReplacer("、", ",", "，", ",").Replace(s), ",") {
				if t := strings.TrimSpace(part); t != "" {
					items = append(items, t)
				}
			}
		}
	}
	if len(items) == 0 {
		return ""
	}
	known := make(map[int]string)
	if x != nil {
		if x.Assignee.ID > 0 && x.Assignee.Name != "" {
			known[x.Assignee.ID] = x.Assignee.Name
		}
		if x.Author.ID > 0 && x.Author.Name != "" {
			known[x.Author.ID] = x.Author.Name
		}
		for _, w := range x.Watchers {
			if w.ID > 0 && w.Name != "" {
				known[w.ID] = w.Name
			}
		}
		for _, j := range x.Journals {
			if j.User.ID > 0 && j.User.Name != "" {
				known[j.User.ID] = j.User.Name
			}
		}
	}
	resolved := make([]string, 0, len(items))
	for _, it := range items {
		if id, err := strconv.Atoi(it); err == nil && id > 0 {
			name := m.resolveAssigneeName(id, known[id])
			if name != "" && name != fmt.Sprintf("#%d", id) {
				resolved = append(resolved, name)
				continue
			}
		}
		resolved = append(resolved, it)
	}
	return strings.Join(resolved, "、")
}

func formatSpentText(spent, total *float64) string {
	base := hours(spent)
	if total != nil && (spent == nil || *total != *spent) {
		return fmt.Sprintf("%s（合计 %s）", base, hours(total))
	}
	return base
}

func (m *model) formatCustomFieldDisplay(x *r.Issue, f r.Ref) any {
	if isMultiAssigneeFieldName(f.Name) {
		if mv := m.formatMultiAssigneeValue(x, f.Value); mv != "" {
			return mv
		}
	}
	raw := value(f.Value)
	if raw == "—" {
		return raw
	}
	if def, ok := m.Catalog.CustomFields[f.ID]; ok {
		for _, opt := range def.Options {
			if opt.Value == raw && strings.TrimSpace(opt.Label) != "" {
				return opt.Label
			}
		}
		if def.Format == "bool" {
			switch raw {
			case "1":
				return "是"
			case "0":
				return "否"
			}
		}
	}
	return f.Value
}

func lookupRefName(refs []r.Ref, id int) string {
	for _, item := range refs {
		if item.ID == id && strings.TrimSpace(item.Name) != "" {
			return item.Name
		}
	}
	return ""
}

func (m *model) formatDetailValue(x *r.Issue, prop, name string, raw any) string {
	if raw == nil {
		return "—"
	}
	s := strings.TrimSpace(value(raw))
	if s == "" || s == "—" {
		return "—"
	}
	if prop == "cf" {
		if id, err := strconv.Atoi(name); err == nil && id > 0 {
			fieldName := ""
			for _, f := range x.Fields {
				if f.ID == id {
					fieldName = f.Name
					break
				}
			}
			def, hasDef := m.Catalog.CustomFields[id]
			if fieldName == "" && hasDef {
				fieldName = def.Name
			}
			if isMultiAssigneeFieldName(fieldName) || (hasDef && def.Format == "user" && def.Multiple) {
				if mv := m.formatMultiAssigneeValue(x, raw); mv != "" {
					return mv
				}
			}
			if hasDef {
				for _, opt := range def.Options {
					if opt.Value == s && strings.TrimSpace(opt.Label) != "" {
						return opt.Label
					}
				}
				if def.Format == "bool" {
					switch s {
					case "1":
						return "是"
					case "0":
						return "否"
					}
				}
			}
		}
		return s
	}
	if prop != "attr" {
		return s
	}
	id, err := strconv.Atoi(s)
	switch name {
	case "status_id":
		if err == nil && id > 0 {
			if n := lookupRefName(m.Catalog.Statuses, id); n != "" {
				return n
			}
			if n := lookupRefName(x.Allowed, id); n != "" {
				return n
			}
		}
	case "priority_id":
		if err == nil && id > 0 {
			if n := lookupRefName(m.Catalog.Priorities, id); n != "" {
				return n
			}
		}
	case "tracker_id":
		if err == nil && id > 0 {
			if n := lookupRefName(m.Catalog.Trackers, id); n != "" {
				return n
			}
		}
	case "assigned_to_id":
		if err == nil && id > 0 {
			return m.resolveAssigneeName(id, "")
		}
	case "fixed_version_id":
		if err == nil && id > 0 {
			if vm := m.ProjectAllVersions[x.Project.ID]; vm != nil && vm[id] != "" {
				return vm[id]
			}
			if m.ProjectCatalogID == x.Project.ID {
				if n := lookupRefName(m.ProjectCatalog.AllVersions, id); n != "" {
					return n
				}
			}
			if x.Version.ID == id && x.Version.Name != "" {
				return x.Version.Name
			}
		}
	case "category_id":
		if err == nil && id > 0 {
			if cm := m.ProjectCategories[x.Project.ID]; cm != nil && cm[id] != "" {
				return cm[id]
			}
			if m.ProjectCatalogID == x.Project.ID {
				if n := lookupRefName(m.ProjectCatalog.Categories, id); n != "" {
					return n
				}
			}
			if x.Category.ID == id && x.Category.Name != "" {
				return x.Category.Name
			}
		}
	case "project_id":
		if err == nil && id > 0 {
			if n := lookupRefName(m.Catalog.Projects, id); n != "" {
				return n
			}
		}
	case "parent_id":
		if err == nil && id > 0 {
			return fmt.Sprintf("#%d", id)
		}
	case "done_ratio":
		if err == nil {
			return fmt.Sprintf("%d%%", id)
		}
	case "estimated_hours":
		if f, ferr := strconv.ParseFloat(s, 64); ferr == nil {
			return fmt.Sprintf("%g h", f)
		}
	case "is_private":
		switch s {
		case "1", "true":
			return "是"
		case "0", "false":
			return "否"
		}
	}
	return s
}

func journalFieldLabel(x *r.Issue, prop, name string, cfDefs map[int]r.CustomFieldDef) string {
	switch prop {
	case "cf":
		for _, field := range x.Fields {
			if strconv.Itoa(field.ID) == name && strings.TrimSpace(field.Name) != "" {
				return field.Name
			}
		}
		if id, err := strconv.Atoi(name); err == nil {
			if def, ok := cfDefs[id]; ok && strings.TrimSpace(def.Name) != "" {
				return def.Name
			}
		}
		return "自定义字段 #" + name
	case "attachment":
		return "附件"
	case "relation":
		return "关联问题"
	case "checklist":
		return "检查列表"
	case "attr":
		switch name {
		case "subject":
			return "主题"
		case "description":
			return "描述"
		case "status_id":
			return "状态"
		case "priority_id":
			return "优先级"
		case "tracker_id":
			return "跟踪"
		case "assigned_to_id":
			return "指派给"
		case "fixed_version_id":
			return "目标版本"
		case "category_id":
			return "类别"
		case "project_id":
			return "项目"
		case "parent_id":
			return "父任务"
		case "start_date":
			return "开始日期"
		case "due_date":
			return "计划完成日期"
		case "estimated_hours":
			return "预期时间"
		case "done_ratio":
			return "% 完成"
		case "is_private":
			return "私有"
		case "tag_list":
			return "标签"
		}
	}
	return name
}

func formatWikiDisplayTitle(title string) string {
	return strings.ReplaceAll(strings.TrimSpace(title), "_", " ")
}

func (m *model) formatJournalDetail(x *r.Issue, prop, name string, oldVal, newVal any) string {
	label := journalFieldLabel(x, prop, name, m.Catalog.CustomFields)
	if prop == "attr" && name == "description" {
		return label + "   已更新"
	}
	oldStr := m.formatDetailValue(x, prop, name, oldVal)
	newStr := m.formatDetailValue(x, prop, name, newVal)
	return label + "   " + oldStr + " → " + newStr
}

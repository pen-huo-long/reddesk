package ui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/vivaui/viva/gfx"
	v "github.com/vivaui/viva/ui"

	"reddesk/internal/gitlab"
	r "reddesk/internal/redmine"
	"reddesk/internal/ui/components"
	"reddesk/internal/ui/theme"
	"reddesk/internal/workbench"
)

var (
	detailRefreshIcon = gfx.Icon{ViewBox: 24, Stroke: 2.1, Cap: gfx.CapButt, Join: gfx.JoinBevel, Commands: []gfx.PathCommand{
		gfx.MoveTo(20, 12), gfx.LineTo(17.7, 6.3), gfx.LineTo(12, 4), gfx.LineTo(6.8, 5.8), gfx.LineTo(4.4, 9.2),
		gfx.MoveTo(4, 12), gfx.LineTo(6.3, 17.7), gfx.LineTo(12, 20), gfx.LineTo(17.2, 18.2), gfx.LineTo(19.6, 14.8),
		gfx.MoveTo(4.4, 5), gfx.LineTo(4.4, 9.2), gfx.LineTo(8.5, 9.2),
		gfx.MoveTo(19.6, 19), gfx.LineTo(19.6, 14.8), gfx.LineTo(15.5, 14.8),
	}}
	detailExternalIcon = gfx.Icon{ViewBox: 24, Stroke: 2.1, Cap: gfx.CapButt, Join: gfx.JoinMiter, Commands: []gfx.PathCommand{
		gfx.MoveTo(14, 4), gfx.LineTo(20, 4), gfx.LineTo(20, 10),
		gfx.MoveTo(20, 4), gfx.LineTo(10, 14),
		gfx.MoveTo(17, 13), gfx.LineTo(17, 19.5), gfx.LineTo(4.5, 19.5), gfx.LineTo(4.5, 7), gfx.LineTo(11, 7),
	}}
	detailEditIcon = gfx.Icon{ViewBox: 24, Stroke: 2, Cap: gfx.CapButt, Join: gfx.JoinMiter, Commands: []gfx.PathCommand{
		gfx.MoveTo(4, 20), gfx.LineTo(5, 15.5), gfx.LineTo(16.2, 4.3), gfx.LineTo(19.7, 7.8), gfx.LineTo(8.5, 19), gfx.ClosePath(),
		gfx.MoveTo(14, 6.5), gfx.LineTo(17.5, 10),
	}}
	detailClockIcon = gfx.Icon{ViewBox: 24, Stroke: 2, Cap: gfx.CapButt, Join: gfx.JoinBevel, Commands: []gfx.PathCommand{
		gfx.MoveTo(12, 3.5), gfx.LineTo(18, 6), gfx.LineTo(20.5, 12), gfx.LineTo(18, 18),
		gfx.LineTo(12, 20.5), gfx.LineTo(6, 18), gfx.LineTo(3.5, 12), gfx.LineTo(6, 6), gfx.ClosePath(),
		gfx.MoveTo(12, 7.5), gfx.LineTo(12, 12), gfx.LineTo(15.5, 14),
	}}
	detailCommentIcon = gfx.Icon{ViewBox: 24, Stroke: 2, Cap: gfx.CapButt, Join: gfx.JoinMiter, Commands: []gfx.PathCommand{
		gfx.MoveTo(4, 4.5), gfx.LineTo(20, 4.5), gfx.LineTo(20, 16.5), gfx.LineTo(9, 16.5),
		gfx.LineTo(4.5, 20), gfx.LineTo(4.5, 16.5), gfx.LineTo(4, 16.5), gfx.ClosePath(),
	}}
	detailTopIcon = gfx.Icon{ViewBox: 24, Stroke: 2.2, Cap: gfx.CapButt, Join: gfx.JoinMiter, Commands: []gfx.PathCommand{
		gfx.MoveTo(12, 19), gfx.LineTo(12, 5),
		gfx.MoveTo(5, 12), gfx.LineTo(12, 5), gfx.LineTo(19, 12),
	}}
)

func detailIconAction(icon gfx.Icon, label string, disabled bool) v.Box {
	return detailIconActionTip(icon, label, label, disabled)
}

func detailIconActionTip(icon gfx.Icon, label, tip string, disabled bool) v.Box {
	color := theme.InkMuted
	if disabled {
		color = theme.Border
	}
	return components.IconButton(components.IconButtonSpec{
		Label:     label,
		Icon:      icon,
		Size:      30,
		IconSize:  16,
		Radius:    6,
		Bg:        theme.White,
		HoverBg:   theme.Hover,
		PressBg:   theme.Press,
		Ink:       color,
		Tooltip:   tip,
		Disabled:  disabled,
		SkipFocus: true,
	})
}

func detailIconTextAction(icon gfx.Icon, text, label string, primary bool) v.Box {
	bg := theme.White
	border := theme.Border
	fg := theme.InkMuted
	hoverBg := theme.Hover
	pressBg := theme.Press
	if primary {
		bg = theme.Accent
		border = theme.Accent
		fg = theme.White
		hoverBg = theme.Accent
		pressBg = theme.Accent
	}
	b := v.ButtonBase(label).Height(30).PadX(10).Radius(6).Background(bg).Border(1, border)
	return components.Hoverable(b, hoverBg, pressBg).Children(func() {
		v.Row().FillHeight().Items(v.Center).Gap(5).Children(func() {
			v.Icon(icon).Size(14, 14).Color(fg)
			v.Text(text).FontSize(13).Color(fg)
		})
	})
}

func clearHeadingHighlight(state *tabViewState) {
	if state == nil {
		return
	}
	state.highlightHeadingIdx = -1
	state.pinHeading = false
	state.pinHeadingHasApplied = false
}

func clearNoteHighlight(state *tabViewState) {
	if state == nil {
		return
	}
	state.highlightNote = 0
	state.pinNote = false
	state.pinNoteHasApplied = false
	clearHeadingHighlight(state)
}

func (m *model) renderBackToTopButton(scroll v.Box, state *tabViewState, scrollKey string) {
	pst := scroll.ScrollState()
	if pst == nil || pst.Offset <= 120 {
		return
	}
	v.Row().Fill().Items(v.End).Justify(v.End).PadRight(24).PadBottom(16).Children(func() {
		btn := components.Hoverable(
			v.ButtonBase("回到顶部").Size(36, 36).Radius(18).Background(theme.White).Border(1, theme.Border).Tooltip("回到顶部"),
			theme.Blue, theme.BlueHover,
		).Children(func() {
			v.Row().Fill().Items(v.Center).Justify(v.Center).Children(func() {
				v.Icon(detailTopIcon).Size(16, 16).Color(theme.Accent)
			})
		})
		if btn.Clicked() {
			clearNoteHighlight(state)
			state.jumpToNote = 0
			state.jumpToComments = 0
			state.scrollToBottom = 0
			state.jumpToHeadingFrames = 0
			state.jumpToHeadingIdx = -1
			state.hasPending = false
			pst.ScrollTo(0)
			state.scrollOffset[scrollKey] = 0
			if scrollKey == "Wiki" {
				state.lastWikiScroll = 0
			} else {
				state.lastUnifiedScroll = 0
			}
		}
	})
}

func (m *model) attachmentsSection(state *tabViewState, attachments []r.Attachment) {
	if len(attachments) == 0 {
		return
	}
	v.Divider()
	components.Row(func() {
		toggleText := fmt.Sprintf("▸ 附件 (%d)", len(attachments))
		toggleLabel := "展开附件"
		if state.showAttachments {
			toggleText = fmt.Sprintf("▾ 附件 (%d)", len(attachments))
			toggleLabel = "收起附件"
		}
		if components.Hand(components.LabelButton(toggleText, toggleLabel).Ghost().Height(28).PadX(6)).Clicked() {
			state.showAttachments = !state.showAttachments
		}
	})
	if state.showAttachments {
		v.Column().FillWidth().Gap(6).Children(func() {
			for idx, a := range attachments {
				v.Key(fmt.Sprintf("att-row-%d-%d", a.ID, idx))
				m.attachmentRow(state, a)
			}
		})
	}
}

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

var relationTypeOrder = []string{
	"relates",
	"duplicates",
	"duplicated",
	"blocks",
	"blocked",
	"precedes",
	"follows",
	"copied_to",
	"copied_from",
}

func relationLabel(kind string) string {
	switch kind {
	case "relates":
		return "关联到"
	case "duplicates":
		return "重复"
	case "duplicated":
		return "与其重复"
	case "blocks":
		return "阻挡"
	case "blocked":
		return "被阻挡"
	case "precedes":
		return "优先于"
	case "follows":
		return "跟随于"
	case "copied_to":
		return "复制到"
	case "copied_from":
		return "复制于"
	default:
		if kind == "" {
			return "关联到"
		}
		return kind
	}
}

func inverseRelationKind(kind string) string {
	switch kind {
	case "duplicates":
		return "duplicated"
	case "duplicated":
		return "duplicates"
	case "blocks":
		return "blocked"
	case "blocked":
		return "blocks"
	case "precedes":
		return "follows"
	case "follows":
		return "precedes"
	case "copied_to":
		return "copied_from"
	case "copied_from":
		return "copied_to"
	default:
		return kind
	}
}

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

func (m *model) richContextFor(tab *workbench.Tab) richContext {
	baseURL := m.Base
	if c := m.MediaClient(); c != nil {
		baseURL = c.Base()
	}
	proj := ""
	if tab != nil {
		if tab.Wiki.Title != "" || tab.Kind == workbench.TabWiki {
			proj = tab.Row.Project
		} else if tab.Issue.Project.ID > 0 {
			for _, p := range m.Catalog.Projects {
				if p.ID == tab.Issue.Project.ID && p.Identifier != "" {
					proj = p.Identifier
					break
				}
			}
			if proj == "" {
				proj = strconv.Itoa(tab.Issue.Project.ID)
			}
		}
	}
	return richContext{
		baseURL:       baseURL,
		project:       proj,
		allowMarkdown: enableMarkdownSyntax,
		issueRefs:     m.IssueRefs,
		issueRefVer:   m.IssueRefVer,
		userLogins:    m.UserLogins,
		userVer:       m.UserVer,
		branchMRs: func() map[string]gitlab.MergeRequest {
			if tab != nil {
				return tab.GitLabPrimaryMR
			}
			return nil
		}(),
		branchMRVer: func() int {
			if tab != nil {
				return tab.GitLabVer
			}
			return 0
		}(),
		dark: theme.Dark,
	}
}

func (m *model) bindTabScroll(area v.Box, state *tabViewState, key string, loaded bool) {
	if state.scrollOffset == nil {
		state.scrollOffset = make(map[string]float32)
	}
	pending := map[string]float32{}
	if state.hasPending && state.pendingSubTab == key {
		pending[key] = state.pendingScroll
	}
	bindScrollOffset(area, state.scrollOffset, pending, key, loaded)
	if state.hasPending && state.pendingSubTab == key {
		if _, stillPending := pending[key]; !stillPending {
			state.hasPending = false
			state.pendingSubTab = ""
			state.pendingScroll = 0
		}
	}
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

func (m *model) contentView(tab *workbench.Tab) {
	if tab == nil {
		return
	}
	state := m.viewState(tab.Key)
	if state.read.ctx != tab.DetailContext || state.read.docs == nil || state.read.previews == nil || state.read.slots == nil {
		state.read = reading{ctx: tab.DetailContext, docs: make(map[string]*richDocument), previews: make(map[int]*preview), slots: make(chan struct{}, 2)}
		state.headingOffsets = make(map[int]float32)
		state.headingAnchorIndex = make(map[string]int)
		state.jumpToHeadingIdx = -1
		state.highlightHeadingIdx = -1
		state.jumpToHeadingFrames = 0
		state.pinHeading = false
		state.pinHeadingHasApplied = false
	}
	if m.lastContentKey != tab.Key {
		if prev := m.views[m.lastContentKey]; prev != nil {
			clearNoteHighlight(prev)
			for _, p := range prev.read.previews {
				if p != nil {
					p.video = nil
				}
			}
		}
		m.lastContentKey = tab.Key
		state.enterGen++
		m.touchWarmReadTab(tab.Key)
		scrollKey := "统一"
		if tab.Kind == workbench.TabWiki {
			scrollKey = "Wiki"
		}
		if !state.hasPending && state.jumpToNote == 0 && state.jumpToComments == 0 && state.scrollToBottom == 0 && tab.PendingNote == 0 {
			if saved := state.scrollOffset[scrollKey]; saved > 0 {
				state.hasPending = true
				state.pendingSubTab = scrollKey
				state.pendingScroll = saved
			}
		}
	}
	v.Column().Fill().PadX(28).PadY(16).Gap(12).Children(func() {
		components.Row(func() {
			breadcrumb := "Redmine"
			if x := tab.Issue; x.ID != 0 {
				breadcrumb = fmt.Sprintf("%s    /    %s    #%d", x.Project.Name, x.Tracker.Name, x.ID)
				if x.Private {
					breadcrumb += "    私有"
				}
			} else if tab.Kind == workbench.TabIssue && tab.Row.ID > 0 {
				breadcrumb = fmt.Sprintf("#%d", tab.Row.ID)
			}
			if tab.Wiki.Title != "" {
				breadcrumb = "Wiki    /    " + tab.Row.Project + " / " + tab.Wiki.Title
			} else if tab.Kind == workbench.TabWiki {
				breadcrumb = "Wiki    /    " + tab.Row.Project + " / " + tab.Row.Wiki
			}
			v.TextSelectionArea(&state.breadcrumbSelection).Basis(0).Grow(1).Children(func() {
				v.Text(breadcrumb).Color(theme.Accent).Bold().Ellipsis()
			})
			refreshTip := "刷新"
			if !tab.LastSyncedAt.IsZero() {
				refreshTip = "刷新（上次同步 " + tab.LastSyncedAt.Local().Format("15:04") + "）"
			}
			if detailIconActionTip(detailRefreshIcon, "刷新", refreshTip, tab.Loading).Clicked() {
				clearNoteHighlight(state)
				m.ReloadTab(tab.Key)
			}
			if target := m.TabWebURL(tab); target != "" {
				if detailIconAction(detailExternalIcon, "浏览器打开", false).Clicked() {
					clearNoteHighlight(state)
					m.openExternal(target)
				}
			}
			if tab.Wiki.Title != "" {
				wikiEditOpen := m.WikiDraft(tab.Key).Open
				if detailIconTextAction(detailEditIcon, "编辑", "编辑 Wiki", wikiEditOpen).Clicked() {
					clearNoteHighlight(state)
					if wikiEditOpen {
						m.requestCancelWikiEdit(tab.Key)
					} else {
						m.OpenWikiEdit(tab)
					}
				}
			}
			if tab.Issue.ID > 0 {
				editOpen := m.EditDraft(tab.Issue.ID).Open
				if detailIconTextAction(detailEditIcon, "编辑", "编辑工单", editOpen).Clicked() {
					clearNoteHighlight(state)
					if editOpen {
						m.requestCancelIssueEdit(tab.Issue.ID)
					} else {
						m.CloseTimeEntry(tab.Issue.ID)
						m.OpenIssueEdit(tab.Issue)
					}
				}
				timeOpen := m.TimeDraft(tab.Issue.ID).Open
				if detailIconTextAction(detailClockIcon, "登记工时", "登记工时", timeOpen).Clicked() {
					clearNoteHighlight(state)
					if timeOpen {
						m.CloseTimeEntry(tab.Issue.ID)
					} else {
						// 在编辑界面点击登记工时：保留编辑草稿并立即切出工时面板
						m.HideIssueEdit(tab.Issue.ID)
						m.OpenTimeEntry(tab.Issue)
					}
				}
				if detailIconTextAction(detailMRIcon, "关联 MR", "关联 MR", m.GitLabLister != nil && m.GitLabLister.Open && m.GitLabLister.IssueID == tab.Issue.ID).Clicked() {
					clearNoteHighlight(state)
					m.OpenGitLabLister(tab.Issue, false)
				}
				if detailIconTextAction(detailCommentIcon, "评论", "写评论", false).Clicked() {
					clearNoteHighlight(state)
					// 在编辑界面点击写评论：保留编辑草稿并跳到页面底部展开评论输入区
					m.HideIssueEdit(tab.Issue.ID)
					m.CloseTimeEntry(tab.Issue.ID)
					state.commentComposerOpen = true
					state.scrollToBottom = 3
				}
			}
			v.Checkbox(&state.raw, "原文")
		})
		if m.Message != "" {
			components.Row(func() {
				v.Wrap(m.Message).Grow(1).Color(theme.Accent)
				if components.Hand(v.Button("×").Ghost()).Clicked() {
					m.Message = ""
				}
			})
		}
		if tab.Loading {
			components.Small("正在读取详情…")
			return
		}
		if tab.Err != "" {
			v.Wrap(tab.Err).FillWidth().Color(theme.Warn)
			if components.Secondary("重新加载") {
				m.ReloadTab(tab.Key)
			}
			return
		}
		x := &tab.Issue
		if x.ID == 0 && tab.Wiki.Title == "" {
			components.Small("未能载入详情")
			return
		}
		rctx := m.richContextFor(tab)
		if w := tab.Wiki; w.Title != "" {
			if m.WikiDraft(tab.Key).Open {
				m.wikiEditPanel(tab)
				return
			}
			v.TextSelectionArea(&state.headerSelection).FillWidth().Gap(6).Children(func() {
				if len(w.Ancestors) > 0 {
					v.Flow().FillWidth().Items(v.Center).Gap(4).Children(func() {
						for _, anc := range w.Ancestors {
							display := formatWikiDisplayTitle(anc)
							target := anc
							btn := components.Hand(
								components.LabelButton(display, "上级 Wiki "+target).Ghost().Height(22).PadX(4),
							)
							if btn.Clicked() {
								m.navigateToRow(r.Row{Kind: "Wiki", Project: tab.Row.Project, Wiki: target, Title: display}, true)
							}
							v.Text("»").FontSize(13).Muted()
						}
					})
				}
				v.Wrap(w.Title).FontSize(23).Bold().FillWidth()
				components.Small(fmt.Sprintf("版本 %d    ·    %s    ·    %s", w.Version, w.Author.Name, date(w.Updated)))
			})
			v.Divider()
			v.Key(tab.Key)
			var wikiScroll v.Box
			var wikiHeadingBoxes []headingBoxRef
			v.Stack().Basis(0).Grow(1).FillWidth().Children(func() {
				wikiScroll = v.Scroll().Fill().AlwaysScrollbars().PadRight(12)
				m.bindTabScroll(wikiScroll, state, "Wiki", !tab.Loading)
				if pst := wikiScroll.ScrollState(); pst != nil {
					state.activeScrollOffset = pst.Offset
					if pst.Offset != state.lastWikiScroll {
						diff := pst.Offset - state.lastWikiScroll
						if diff < 0 {
							diff = -diff
						}
						if diff > 0.5 {
							for _, doc := range state.read.docs {
								doc.hoveringLink = false
								doc.hoverLinkID = 0
								doc.hoverTarget = gfx.ID{}
							}
						}
						if state.jumpToHeadingFrames == 0 && (state.highlightHeadingIdx >= 0 || state.pinHeading) {
							refOff := state.lastWikiScroll
							if state.pinHeadingHasApplied {
								refOff = state.pinHeadingApplied
							}
							pd := pst.Offset - refOff
							if pd < 0 {
								pd = -pd
							}
							if pd > 12 {
								clearHeadingHighlight(state)
							}
						}
						state.lastWikiScroll = pst.Offset
					}
					if state.jumpToHeadingFrames > 0 && state.jumpToHeadingIdx >= 0 {
						if off, ok := state.headingOffsets[state.jumpToHeadingIdx]; ok && pst.Max() > 0 {
							target := min(max(off-12, 0), pst.Max())
							pst.ScrollTo(target)
							state.activeScrollOffset = target
							state.scrollOffset["Wiki"] = target
							state.lastWikiScroll = target
							state.pinHeadingApplied = target
							state.pinHeadingHasApplied = true
							state.jumpToHeadingFrames--
						} else if state.jumpToHeadingFrames > 1 {
							state.jumpToHeadingFrames--
						} else {
							state.jumpToHeadingFrames = 0
						}
					}
				}
				wikiScroll.Draw(func(d *v.DrawContext) {
					state.scrollTopY = d.Rect.Y
					state.activeScrollTopY = d.Rect.Y
					if d.Rect.Width > 0 {
						state.contentWidth = d.Rect.Width - 12
					}
					curOff := state.activeScrollOffset
					if cur := wikiScroll.ScrollState(); cur != nil {
						curOff = cur.Offset
						state.activeScrollOffset = curOff
					}
					if len(wikiHeadingBoxes) > 0 {
						if state.headingOffsets == nil {
							state.headingOffsets = make(map[int]float32)
						}
						if state.headingAnchorIndex == nil {
							state.headingAnchorIndex = make(map[string]int)
						}
						for _, hb := range wikiHeadingBoxes {
							state.headingOffsets[hb.idx] = curOff + (hb.box.Rect().Y - d.Rect.Y)
							if hb.anchor != "" {
								if _, exists := state.headingAnchorIndex[hb.anchor]; !exists {
									state.headingAnchorIndex[hb.anchor] = hb.idx
								}
							}
						}
					}
					if state.jumpToHeadingFrames > 0 {
						d.Frame.RequestRelayout()
					}
				})
				wikiScroll.Children(func() {
					v.TextSelectionArea(&state.selection).FillWidth().Gap(10).Children(func() {
						m.richWithHeadings(state, "Wiki", w.Text, rctx, w.Attachments, func(hb headingBoxRef) {
							wikiHeadingBoxes = append(wikiHeadingBoxes, hb)
						})
						m.attachmentsSection(state, w.Attachments)
						v.Row().Height(68).Shrink(0)
					})
				})
				m.renderBackToTopButton(wikiScroll, state, "Wiki")
			})
			return
		}
		if m.EditDraft(x.ID).Open {
			m.issueEditPanel(x)
			return
		}
		v.TextSelectionArea(&state.headerSelection).FillWidth().PadRight(12).Gap(6).Children(func() {
			if x.Parent.ID > 0 {
				parentText := fmt.Sprintf("父任务 #%d", x.Parent.ID)
				if strings.TrimSpace(x.Parent.Subject) != "" {
					parentText += "：" + x.Parent.Subject
				}
				if components.Hand(components.LabelButton(parentText, fmt.Sprintf("父任务 #%d", x.Parent.ID)).Ghost()).Clicked() {
					m.navigateToRow(r.Row{ID: x.Parent.ID, Title: x.Parent.Subject}, true)
				}
			}
			v.Paragraph(x.Subject, 3).FontSize(22).Bold().FillWidth()
			components.Small(fmt.Sprintf("由 %s 创建于 %s    ·    更新于 %s", x.Author.Name, date(x.Created), date(x.Updated)))
		})

		if m.TimeDraft(x.ID).Open {
			m.timeEntryPanel(x)
		}

		commentCount := 0
		for _, j := range x.Journals {
			if strings.TrimSpace(j.Notes) != "" {
				commentCount++
			}
		}
		activityCount := commentCount
		if state.showActivity {
			activityCount = len(x.Journals)
		}
		if tab.PendingNote > 0 {
			state.targetNote = tab.PendingNote
			state.highlightNote = tab.PendingNote
			state.jumpToNote = 6
			state.pinNote = true
			state.pinNoteHasApplied = false
			state.jumpToComments = 0
			state.scrollToBottom = 0
			state.noteTopY = 0
			state.noteOffset = 0
			// 若目标 note 为纯字段变更动态，自动展开动态确保可定位到
			if tab.PendingNote >= 1 && tab.PendingNote <= len(x.Journals) {
				if strings.TrimSpace(x.Journals[tab.PendingNote-1].Notes) == "" {
					state.showActivity = true
				}
			}
			tab.PendingNote = 0
		}
		// 统一单页布局：顶部提供「详情」「评论」快捷跳转按钮
		components.Row(func() {
			detailBtn := components.LabelButton("详情", "跳转详情").Ghost().Height(28).PadX(10)
			if components.Hand(detailBtn).Clicked() {
				clearNoteHighlight(state)
				state.jumpToComments = 0
				state.jumpToNote = 0
				state.scrollToBottom = 0
				state.hasPending = true
				state.pendingSubTab = "统一"
				state.pendingScroll = 0
			}
			cLabel := "评论"
			if activityCount > 0 {
				cLabel = fmt.Sprintf("评论  %d", activityCount)
			}
			if components.Hand(components.LabelButton(cLabel, "跳转评论").Ghost().Height(28).PadX(10)).Clicked() {
				clearNoteHighlight(state)
				state.jumpToNote = 0
				state.jumpToComments = 3
			}
			v.Spacer()
		})
		v.Divider()
		v.Key(tab.Key + "/unified")
		var scroll v.Box
		var issueHeadingBoxes []headingBoxRef
		v.Stack().Basis(0).Grow(1).FillWidth().Children(func() {
			scroll = v.Scroll().Fill().AlwaysScrollbars().PadRight(12)
			m.bindTabScroll(scroll, state, "统一", !tab.Loading)
			if pst := scroll.ScrollState(); pst != nil {
				state.activeScrollOffset = pst.Offset
				if pst.Offset != state.lastUnifiedScroll {
					diff := pst.Offset - state.lastUnifiedScroll
					if diff < 0 {
						diff = -diff
					}
					if diff > 0.5 {
						for _, doc := range state.read.docs {
							doc.hoveringLink = false
							doc.hoverLinkID = 0
							doc.hoverTarget = gfx.ID{}
						}
					}
					// 非自动定位期间，用户滚动页面超过阈值即取消 note/heading 高亮与锚定
					if state.jumpToNote == 0 && state.scrollToBottom == 0 && state.jumpToComments == 0 && state.jumpToHeadingFrames == 0 {
						if state.highlightNote > 0 || state.pinNote {
							refOff := state.lastUnifiedScroll
							if state.pinNoteHasApplied {
								refOff = state.pinNoteApplied
							}
							pd := pst.Offset - refOff
							if pd < 0 {
								pd = -pd
							}
							if pd > 12 {
								clearNoteHighlight(state)
							}
						}
						if state.highlightHeadingIdx >= 0 || state.pinHeading {
							refOff := state.lastUnifiedScroll
							if state.pinHeadingHasApplied {
								refOff = state.pinHeadingApplied
							}
							pd := pst.Offset - refOff
							if pd < 0 {
								pd = -pd
							}
							if pd > 12 {
								clearHeadingHighlight(state)
							}
						}
					}
					state.lastUnifiedScroll = pst.Offset
				}
				if state.scrollToBottom > 0 {
					if pst.Max() > 0 {
						target := pst.Max()
						pst.ScrollTo(target)
						state.scrollOffset["统一"] = target
						state.lastUnifiedScroll = target
					}
					state.scrollToBottom--
				} else if state.jumpToNote > 0 {
					if state.noteOffset >= 0 && state.noteTopY > 0 {
						target := min(max(state.noteOffset-12, 0), pst.Max())
						pst.ScrollTo(target)
						state.scrollOffset["统一"] = target
						state.lastUnifiedScroll = target
						state.pinNoteApplied = target
						state.pinNoteHasApplied = true
					}
					state.jumpToNote--
				} else if state.jumpToHeadingFrames > 0 && state.jumpToHeadingIdx >= 0 {
					if off, ok := state.headingOffsets[state.jumpToHeadingIdx]; ok && pst.Max() > 0 {
						target := min(max(off-12, 0), pst.Max())
						pst.ScrollTo(target)
						state.activeScrollOffset = target
						state.scrollOffset["统一"] = target
						state.lastUnifiedScroll = target
						state.pinHeadingApplied = target
						state.pinHeadingHasApplied = true
						state.jumpToHeadingFrames--
					} else if state.jumpToHeadingFrames > 1 {
						state.jumpToHeadingFrames--
					} else {
						state.jumpToHeadingFrames = 0
					}
				} else if state.jumpToComments > 0 {
					if state.commentsOffset >= 0 && state.commentsTopY > 0 {
						target := min(max(state.commentsOffset-8, 0), pst.Max())
						pst.ScrollTo(target)
						state.scrollOffset["统一"] = target
						state.lastUnifiedScroll = target
					}
					state.jumpToComments--
				}
			}
			scroll.Draw(func(d *v.DrawContext) {
				state.scrollTopY = d.Rect.Y
				state.activeScrollTopY = d.Rect.Y
				if d.Rect.Width > 0 {
					state.contentWidth = d.Rect.Width - 12
				}
				curOff := state.activeScrollOffset
				if cur := scroll.ScrollState(); cur != nil {
					curOff = cur.Offset
					state.activeScrollOffset = curOff
				}
				if len(issueHeadingBoxes) > 0 {
					if state.headingOffsets == nil {
						state.headingOffsets = make(map[int]float32)
					}
					if state.headingAnchorIndex == nil {
						state.headingAnchorIndex = make(map[string]int)
					}
					for _, hb := range issueHeadingBoxes {
						state.headingOffsets[hb.idx] = curOff + (hb.box.Rect().Y - d.Rect.Y)
						if hb.anchor != "" {
							if _, exists := state.headingAnchorIndex[hb.anchor]; !exists {
								state.headingAnchorIndex[hb.anchor] = hb.idx
							}
						}
					}
				}
				if state.scrollToBottom > 0 || state.jumpToComments > 0 || state.jumpToNote > 0 || state.jumpToHeadingFrames > 0 {
					d.Frame.RequestRelayout()
				}
			})
			scroll.Children(func() {
				v.TextSelectionArea(&state.selection).FillWidth().Gap(12).Children(func() {
					// 1. 统一属性卡片：默认展示关键字段（复用工作台状态/优先级/完成度视觉），其余收纳至「详细属性」
					type attrItem struct {
						k string
						v any
					}
					var branchField *r.Ref
					var multiField *r.Ref
					var detailFields []r.Ref
					for i := range x.Fields {
						f := x.Fields[i]
						switch {
						case branchField == nil && isBranchFieldName(f.Name):
							cp := f
							branchField = &cp
						case multiField == nil && isMultiAssigneeFieldName(f.Name):
							cp := f
							multiField = &cp
						default:
							detailFields = append(detailFields, f)
						}
					}
					var primaryExtra []attrItem
					if branchField != nil {
						primaryExtra = append(primaryExtra, attrItem{branchField.Name, branchField.Value})
					}
					if multiField != nil {
						if mv := m.formatMultiAssigneeValue(x, multiField.Value); mv != "" {
							primaryExtra = append(primaryExtra, attrItem{multiField.Name, mv})
						} else {
							detailFields = append(detailFields, *multiField)
						}
					}

					var extraAttrs []attrItem
					extraAttrs = append(extraAttrs, attrItem{"开始日期", x.Start})
					if x.Category.Name != "" {
						extraAttrs = append(extraAttrs, attrItem{"类别", x.Category.Name})
					}
					if x.Closed != "" {
						extraAttrs = append(extraAttrs, attrItem{"关闭于", date(x.Closed)})
					}
					extraAttrs = append(extraAttrs,
						attrItem{"项目", x.Project.Name},
						attrItem{"跟踪", x.Tracker.Name},
						attrItem{"作者", x.Author.Name},
						attrItem{"创建于", date(x.Created)},
						attrItem{"更新于", date(x.Updated)},
					)
					if len(x.Watchers) > 0 {
						extraAttrs = append(extraAttrs, attrItem{"关注者", names(x.Watchers)})
					}
					extraCount := len(extraAttrs) + len(detailFields)

					v.Column().FillWidth().Background(theme.Faint).Radius(9).Pad(14).Gap(9).Children(func() {
						pairRow("状态", func() {
							if strings.TrimSpace(x.Status.Name) != "" {
								renderStatusBadge(x.Status.Name, false)
							} else {
								v.Text("—")
							}
						}, "优先级", func() {
							if strings.TrimSpace(x.Priority.Name) != "" {
								renderPriorityText(x.Priority.Name)
							} else {
								v.Text("—")
							}
						})
						pair("指派给", x.Assignee.Name, "目标版本", x.Version.Name)
						pairRow("% 完成", func() {
							renderProgressBar(x.Progress)
						}, "计划完成日期", func() {
							v.Wrap(value(x.Due))
						})
						pair("耗时", formatSpentText(x.Spent, x.TotalSpent), "预期时间", hours(x.Estimate))
						for i := 0; i < len(primaryExtra); i += 2 {
							renderExtra := func(it attrItem) func() {
								if isBranchFieldName(it.k) {
									return func() { m.renderBranchFieldValue(tab, it.v) }
								}
								return func() { v.Wrap(value(it.v)) }
							}
							if i+1 < len(primaryExtra) {
								pairRow(primaryExtra[i].k, renderExtra(primaryExtra[i]), primaryExtra[i+1].k, renderExtra(primaryExtra[i+1]))
							} else {
								attrRow(primaryExtra[i].k, renderExtra(primaryExtra[i]))
							}
						}

						if extraCount > 0 {
							components.Row(func() {
								toggleText := fmt.Sprintf("▸ 详细属性 (%d)", extraCount)
								toggleLabel := "展开详细属性"
								if state.showDetailAttrs {
									toggleText = "▾ 详细属性"
									toggleLabel = "收起详细属性"
								}
								if components.Hand(components.LabelButton(toggleText, toggleLabel).Ghost().Height(26).PadX(6)).Clicked() {
									state.showDetailAttrs = !state.showDetailAttrs
								}
							})
						}

						if state.showDetailAttrs {
							v.Divider()
							for i := 0; i < len(extraAttrs); i += 2 {
								if i+1 < len(extraAttrs) {
									pair(extraAttrs[i].k, extraAttrs[i].v, extraAttrs[i+1].k, extraAttrs[i+1].v)
								} else {
									attr(extraAttrs[i].k, extraAttrs[i].v)
								}
							}
							if len(detailFields) > 0 {
								v.Divider()
								for i := 0; i < len(detailFields); i += 2 {
									if i+1 < len(detailFields) {
										pair(detailFields[i].Name, m.formatCustomFieldDisplay(x, detailFields[i]), detailFields[i+1].Name, m.formatCustomFieldDisplay(x, detailFields[i+1]))
									} else {
										attr(detailFields[i].Name, m.formatCustomFieldDisplay(x, detailFields[i]))
									}
								}
							}
						}
					})

					// 2. 描述区（含引用按钮）
					v.Divider()
					components.Row(func() {
						components.Title("描述")
						v.Spacer()
						if strings.TrimSpace(x.Description) != "" {
							if components.Hand(components.LabelButton("引用", "引用描述").Ghost()).Clicked() {
								m.QuoteJournal(x.ID, x.Author.Name, x.Description)
								state.commentComposerOpen = true
								state.scrollToBottom = 3
							}
						}
					})
					m.richWithHeadings(state, "描述", x.Description, rctx, x.Attachments, func(hb headingBoxRef) {
						issueHeadingBoxes = append(issueHeadingBoxes, hb)
					})

					// 2.5 检查列表（Redmine Checklists 插件数据，支持勾选与默认折叠）
					if len(x.Checklists) > 0 {
						v.Divider()
						m.checklistsSection(state, x)
					}

					// 3. 附件区（默认收起，点击展开/收起单行条目列表；图片悬停预览）
					m.attachmentsSection(state, x.Attachments)

					// 4. 子任务与相关的问题（单行紧凑列表，支持折叠且 0 条或 >5 条默认收起）
					v.Divider()
					m.relationsSection(state, x)

					// 4.5 关联的 GitLab MR 与测试/流水线
					m.gitlabMRsSection(state, tab)
					m.gitlabTestsSection(state, tab)

					// 5. 评论与动态区（直接接在详情下方）
					v.Divider()
					v.Row().FillWidth().Items(v.Center).Gap(10).Draw(func(d *v.DrawContext) {
						state.commentsTopY = d.Rect.Y
						if cur := scroll.ScrollState(); cur != nil && state.scrollTopY > 0 {
							state.commentsOffset = cur.Offset + (d.Rect.Y - state.scrollTopY)
						}
					}).Children(func() {
						titleText := "评论"
						if activityCount > 0 {
							titleText = fmt.Sprintf("评论 (%d)", activityCount)
						}
						components.Title(titleText)
						v.Spacer()
						v.TextField(&state.notes, "查找评论", "查找评论/作者/动态").Width(220)
						v.Checkbox(&state.showActivity, fmt.Sprintf("展开动态 (%d)", len(x.Journals)))
					})
					m.historyList(scroll, state, x, rctx)

					// 6. 页面最底部评论输入区（默认折叠为入口条，点击展开编辑框）
					draft := m.CommentDraft(x.ID)
					hasDraft := strings.TrimSpace(draft.Notes) != "" || len(draft.Attachments) > 0 || draft.Err != "" || draft.Submitting
					if state.commentComposerOpen || hasDraft {
						m.commentComposer(state, x, rctx)
					} else {
						v.Row().FillWidth().Background(theme.Faint).Radius(8).PadX(12).PadY(10).Items(v.Center).Gap(10).Children(func() {
							components.Small("点击右侧按钮展开评论输入区")
							v.Spacer()
							if detailIconTextAction(detailCommentIcon, "评论", "展开写评论", false).Clicked() {
								state.commentComposerOpen = true
								state.scrollToBottom = 3
							}
						})
					}
					v.Row().Height(68).Shrink(0)
				})
			})
			m.renderBackToTopButton(scroll, state, "统一")
		})
	})
}

func (m *model) attachmentRow(state *tabViewState, a r.Attachment) {
	if state.openAttachments == nil {
		state.openAttachments = make(map[int]bool)
	}
	isPreviewable := a.ID > 0 && (a.Kind() == "image" || a.Kind() == "video")
	meta := strings.Join(nonempty(
		formatDraftBytes(int64(a.Filesize)),
		a.Author.Name,
		date(a.Created),
	), " · ")
	if !isPreviewable {
		v.Column().FillWidth().Background(theme.Faint).Radius(7).PadX(10).PadY(7).Gap(6).Children(func() {
			v.Row().FillWidth().Items(v.Center).Gap(10).Children(func() {
				v.Text(a.Filename).Bold().Ellipsis().Basis(0).Grow(1)
				if meta != "" {
					components.Small(meta)
				}
			})
			if a.Description != "" {
				components.Small(a.Description)
			}
		})
		return
	}
	expanded := state.openAttachments[a.ID]
	arrow := "▸"
	if expanded {
		arrow = "▾"
	}
	v.Column().FillWidth().Background(theme.Faint).Radius(7).Gap(6).Children(func() {
		btn := components.Hoverable(
			v.ButtonBase("附件 "+a.Filename).FillWidth().Background(theme.Faint).Radius(7).PadX(10).PadY(7),
			theme.Blue, theme.BlueHover,
		).Children(func() {
			v.Row().FillWidth().Items(v.Center).Gap(8).Children(func() {
				v.Text(arrow).FontSize(12).Color(theme.InkMuted).Shrink(0)
				v.Text(a.Filename).Bold().Ellipsis().Basis(0).Grow(1)
				if meta != "" {
					components.Small(meta)
				}
			})
		})
		if btn.Clicked() {
			state.openAttachments[a.ID] = !expanded
		}
		if a.Description != "" {
			v.Row().PadX(10).Children(func() {
				components.Small(a.Description)
			})
		}
		if expanded {
			v.Column().FillWidth().PadX(10).PadBottom(8).Gap(6).Children(func() {
				m.media(state, a)
			})
		}
	})
}

type compactRelItem struct {
	relKind  string
	tracker  string
	id       int
	subject  string
	status   string
	assignee string
	progress int
}

func (m *model) buildCompactRelItem(relKind, tracker string, id int, subject, status, assignee string, progress int) compactRelItem {
	item := compactRelItem{
		relKind:  relKind,
		tracker:  strings.TrimSpace(tracker),
		id:       id,
		subject:  strings.TrimSpace(subject),
		status:   strings.TrimSpace(status),
		assignee: strings.TrimSpace(assignee),
		progress: progress,
	}
	if b, ok := m.IssueRefs[id]; ok {
		if item.tracker == "" {
			item.tracker = b.Tracker
		}
		if item.subject == "" {
			item.subject = b.Subject
		}
		if item.status == "" {
			item.status = b.Status
		}
		if item.assignee == "" {
			item.assignee = b.Assignee
		}
		if item.progress == 0 && b.Progress != 0 {
			item.progress = b.Progress
		}
	}
	if item.subject == "" {
		item.subject = fmt.Sprintf("工单 #%d", id)
	}
	return item
}

type compactRelLayout struct {
	relW, kindW, idW, stateW, ownerW float32
}

func measureCompactRelLayout(items []compactRelItem) compactRelLayout {
	return measureCompactRelLayoutWithCanvas(items, v.Canvas())
}

func measureCompactRelLayoutWithCanvas(items []compactRelItem, canvas *gfx.Canvas) compactRelLayout {
	var maxRel, maxKind, maxID, maxState, maxOwner float32
	for _, it := range items {
		if it.relKind != "" && it.relKind != "子任务" {
			if w := measureStyledWidth(canvas, relationLabel(it.relKind), 11, true); w > maxRel {
				maxRel = w
			}
		}
		if it.tracker != "" {
			if w := measureStyledWidth(canvas, it.tracker, 12, true); w > maxKind {
				maxKind = w
			}
		}
		if it.id > 0 {
			if w := measureStyledWidth(canvas, fmt.Sprintf("#%d", it.id), 13, true); w > maxID {
				maxID = w
			}
		}
		if it.status != "" {
			if w := measureStyledWidth(canvas, it.status, 11, true); w > maxState {
				maxState = w
			}
		}
		if it.assignee != "" {
			if w := measureStyledWidth(canvas, it.assignee, 12, false); w > maxOwner {
				maxOwner = w
			}
		}
	}
	var l compactRelLayout
	if maxRel > 0 {
		l.relW = min(max(maxRel+12, 44), 76)
	}
	if maxKind > 0 {
		l.kindW = min(max(maxKind+6, 28), 84)
	}
	if maxID > 0 {
		l.idW = min(max(maxID+6, 40), 76)
	}
	if maxState > 0 {
		l.stateW = min(max(maxState+14, 48), 92)
	}
	if maxOwner > 0 {
		l.ownerW = min(max(maxOwner+10, 44), 220)
	}
	return l
}

func (m *model) checklistsSection(state *tabViewState, x *r.Issue) {
	total, done := 0, 0
	for _, it := range x.Checklists {
		if it.Section {
			continue
		}
		total++
		if it.Done {
			done++
		}
	}
	if state.relInitIssueID != x.ID {
		state.checklistsOpen = defaultSectionOpen(total)
	}
	v.Column().FillWidth().Background(theme.Faint).Radius(9).Pad(12).Gap(6).Children(func() {
		components.Row(func() {
			arrow := "▸"
			if state.checklistsOpen {
				arrow = "▾"
			}
			title := fmt.Sprintf("%s 检查列表", arrow)
			if total > 0 {
				title = fmt.Sprintf("%s 检查列表 (%d/%d)", arrow, done, total)
			}
			if components.Hand(components.LabelButton(title, "切换检查列表").Ghost().Height(28).PadX(4)).Clicked() {
				state.checklistsOpen = !state.checklistsOpen
			}
			v.Spacer()
		})
		if !state.checklistsOpen {
			return
		}
		for idx, it := range x.Checklists {
			if it.Section {
				v.Text(it.Subject).FontSize(12).Bold().Color(theme.InkMuted).PadTop(4)
				continue
			}
			v.Key(fmt.Sprintf("cl-%d-%d", it.ID, idx))
			item := it
			btn := components.Hoverable(
				v.ButtonBase(fmt.Sprintf("检查项 %s", item.Subject)).FillWidth().Radius(6).PadX(6).PadY(4),
				theme.Hover, theme.Press,
			).Children(func() {
				v.Row().FillWidth().Items(v.Center).Gap(8).Children(func() {
					if item.Done {
						v.Text("☑").FontSize(15).Color(theme.Success).Shrink(0)
						v.Wrap(item.Subject).Basis(0).Grow(1).Muted()
					} else {
						v.Text("☐").FontSize(15).Color(theme.InkMuted).Shrink(0)
						v.Wrap(item.Subject).Basis(0).Grow(1)
					}
				})
			})
			if btn.Clicked() && item.ID > 0 {
				clearNoteHighlight(state)
				m.ToggleChecklist(x.ID, item.ID, !item.Done)
			}
		}
	})
}

func defaultSectionOpen(count int) bool {
	return count > 0 && count <= 5
}

func (m *model) relationsSection(state *tabViewState, x *r.Issue) {
	if state.relInitIssueID != x.ID {
		state.relInitIssueID = x.ID
		state.childrenOpen = defaultSectionOpen(len(x.Children))
		state.relationsOpen = defaultSectionOpen(len(x.Relations))
		clTotal := 0
		for _, it := range x.Checklists {
			if !it.Section {
				clTotal++
			}
		}
		state.checklistsOpen = defaultSectionOpen(clTotal)
	}
	var children []compactRelItem
	var rels []compactRelItem
	var layout compactRelLayout
	childCount := len(x.Children)
	relCount := len(x.Relations)
	if state.childrenOpen || state.relationsOpen {
		rk := relCacheKey{
			issueID:     x.ID,
			updated:     x.Updated,
			issueRefVer: m.IssueRefVer,
			childrenLen: childCount,
			relsLen:     relCount,
			hasCanvas:   v.Canvas() != nil,
			valid:       true,
		}
		if state.relKey != rk {
			children = make([]compactRelItem, 0, childCount)
			for _, ch := range x.Children {
				children = append(children, m.buildCompactRelItem("子任务", ch.Tracker.Name, ch.ID, ch.Subject, ch.Status, ch.Assignee, ch.Progress))
			}
			rels = make([]compactRelItem, 0, relCount)
			for _, rel := range x.Relations {
				other := rel.To
				relKind := rel.Kind
				if other == x.ID {
					other = rel.From
					relKind = inverseRelationKind(rel.Kind)
				}
				rels = append(rels, m.buildCompactRelItem(relKind, rel.Tracker, other, rel.Subject, rel.Status, rel.Assignee, rel.Progress))
			}
			all := make([]compactRelItem, 0, len(children)+len(rels))
			all = append(all, children...)
			all = append(all, rels...)
			layout = measureCompactRelLayout(all)
			state.relKey = rk
			state.relChildren = children
			state.relItems = rels
			state.relLayout = layout
		} else {
			children = state.relChildren
			rels = state.relItems
			layout = state.relLayout
		}
	}
	relDraft := m.RelationDraft(x.ID)

	v.Column().FillWidth().Background(theme.Faint).Radius(9).Pad(12).Gap(6).Children(func() {
		components.Row(func() {
			arrow := "▸"
			if state.childrenOpen {
				arrow = "▾"
			}
			if components.Hand(components.LabelButton(fmt.Sprintf("%s 子任务 (%d)", arrow, childCount), "切换子任务").Ghost().Height(28).PadX(4)).Clicked() {
				state.childrenOpen = !state.childrenOpen
			}
			v.Spacer()
			if detailIconTextAction(titlePlusIcon, "新增", "添加子任务", false).Clicked() {
				m.OpenNewIssue(x)
			}
		})
		if state.childrenOpen {
			if len(children) == 0 {
				components.Small("无子任务")
			} else {
				for _, it := range children {
					m.compactRelatedRow(it, layout, fmt.Sprintf("子任务 #%d", it.id), false)
				}
			}
		}
	})

	v.Column().FillWidth().Background(theme.Faint).Radius(9).Pad(12).Gap(6).Children(func() {
		components.Row(func() {
			arrow := "▸"
			if state.relationsOpen {
				arrow = "▾"
			}
			if components.Hand(components.LabelButton(fmt.Sprintf("%s 相关的问题 (%d)", arrow, relCount), "切换相关的问题").Ghost().Height(28).PadX(4)).Clicked() {
				state.relationsOpen = !state.relationsOpen
			}
			v.Spacer()
			if detailIconTextAction(titlePlusIcon, "新增", "添加相关问题", relDraft.Open).Clicked() {
				relDraft.Open = !relDraft.Open
				relDraft.Err = ""
				if relDraft.Open {
					state.relationsOpen = true
				}
			}
		})
		if relDraft.Open {
			v.Column().FillWidth().Background(theme.White).Border(1, theme.Border).Radius(7).Pad(10).Gap(6).Children(func() {
				v.Row().FillWidth().Items(v.Center).Gap(8).Children(func() {
					v.Select(&relDraft.RelationType, relationTypeOrder, relationLabel).Label("关联类型").Width(120)
					v.Text("问题 #").FontSize(13).Muted()
					tf := v.TextField(&relDraft.TargetText, "关联问题编号", "输入工单号，如 8026").Width(180)
					if tf.Submitted() {
						m.SubmitRelation(x.ID)
					}
					addLabel := "新增"
					if relDraft.Submitting {
						addLabel = "提交中…"
					}
					if components.Hand(components.LabelButton(addLabel, "确认添加关联").Primary().Disabled(relDraft.Submitting)).Clicked() {
						m.SubmitRelation(x.ID)
					}
					if components.Hand(components.LabelButton("取消", "取消添加关联").Ghost().Disabled(relDraft.Submitting)).Clicked() {
						relDraft.Open = false
						relDraft.Err = ""
						relDraft.TargetText = ""
					}
				})
				if relDraft.Err != "" {
					v.Text(relDraft.Err).FontSize(12).Color(theme.Warn)
				}
			})
		}
		if state.relationsOpen {
			if len(rels) == 0 {
				components.Small("无相关任务")
			} else {
				for _, it := range rels {
					m.compactRelatedRow(it, layout, fmt.Sprintf("%s #%d", relationLabel(it.relKind), it.id), true)
				}
			}
		}
	})

	if len(x.Changesets) > 0 {
		v.Column().FillWidth().Background(theme.Faint).Radius(9).Pad(12).Gap(8).Children(func() {
			components.Title(fmt.Sprintf("关联提交 (%d)", len(x.Changesets)))
			for _, change := range x.Changesets {
				body(change.Revision + "   " + change.Comments)
			}
		})
	}
}

func (m *model) compactRelatedRow(it compactRelItem, layout compactRelLayout, hitLabel string, showRelKind bool) {
	base := v.ButtonBase(hitLabel).FillWidth().Background(theme.White).Radius(6).PadX(10).PadY(6)
	btn := components.HoverCard(base).Children(func() {
		v.Row().FillWidth().Items(v.Center).Gap(8).Children(func() {
			if showRelKind && layout.relW > 0 {
				v.Row().Width(layout.relW).Shrink(0).Items(v.Center).Justify(v.Center).Background(theme.Blue).Radius(4).PadX(4).PadY(1).Children(func() {
					v.Text(relationLabel(it.relKind)).FontSize(11).Bold().Color(theme.Accent).Ellipsis()
				})
			}
			if layout.kindW > 0 {
				v.Row().Width(layout.kindW).Shrink(0).Items(v.Center).Children(func() {
					if it.tracker != "" {
						_, kfg := trackerBadgeStyle(it.tracker)
						v.Text(it.tracker).FontSize(12).Bold().Color(kfg).Ellipsis()
					}
				})
			}
			if layout.idW > 0 {
				v.Row().Width(layout.idW).Shrink(0).Items(v.Center).Children(func() {
					if it.id > 0 {
						v.Text(fmt.Sprintf("#%d", it.id)).FontSize(13).Bold().Color(theme.Accent)
					}
				})
			}
			v.Text(it.subject).FontSize(13).Bold().Ellipsis().Basis(0).Grow(1)
			if layout.stateW > 0 {
				v.Row().Width(layout.stateW).Shrink(0).Items(v.Center).Justify(v.Center).Children(func() {
					renderStatusBadge(it.status, true)
				})
			}
			if layout.ownerW > 0 {
				v.Row().Width(layout.ownerW).Shrink(0).Items(v.Center).Children(func() {
					if it.assignee != "" {
						v.Text(it.assignee).FontSize(12).Muted().Ellipsis()
					}
				})
			}
			renderProgressBar(it.progress)
		})
	})
	if btn.Clicked() {
		m.navigateToRow(r.Row{ID: it.id, Title: it.subject}, true)
	}
}

func (m *model) historyList(scroll v.Box, state *tabViewState, x *r.Issue, rctx richContext) {
	key := historyCacheKey{
		issueID:      x.ID,
		journalCount: len(x.Journals),
		updated:      x.Updated,
		showActivity: state.showActivity,
		notes:        state.notes,
		userVer:      m.UserVer,
		valid:        true,
	}
	if state.historyKey != key {
		needle := strings.ToLower(state.notes)
		rows := make([]cachedJournalRow, 0, len(x.Journals))
		for i := 0; i < len(x.Journals); i++ {
			noteNum := i + 1
			j := x.Journals[i]
			hasNote := strings.TrimSpace(j.Notes) != ""
			if !state.showActivity && !hasNote {
				continue
			}
			var changes []string
			if state.showActivity && len(j.Details) > 0 {
				changes = make([]string, 0, len(j.Details))
				for _, d := range j.Details {
					changes = append(changes, m.formatJournalDetail(x, d.Property, d.Name, d.Old, d.New))
				}
			}
			text := strings.Join(changes, "\n")
			if needle != "" {
				haystack := j.User.Name + " " + j.Notes
				if state.showActivity {
					haystack += " " + text
				}
				if !strings.Contains(strings.ToLower(haystack), needle) {
					continue
				}
			}
			label := fmt.Sprintf("#note-%d  ·  %s   ·   %s", noteNum, j.User.Name, date(j.Created))
			if j.Private {
				label += "   ·   私有备注"
			}
			rows = append(rows, cachedJournalRow{
				index:   i,
				noteNum: noteNum,
				id:      j.ID,
				hasNote: hasNote,
				user:    j.User.Name,
				notes:   j.Notes,
				label:   label,
				text:    text,
			})
		}
		state.historyKey = key
		state.historyRows = rows
	}
	rows := state.historyRows
	for _, row := range rows {
		card := v.Column().FillWidth().Gap(6)
		if state.highlightNote == row.noteNum {
			card = card.Background(theme.Blue).Border(1, theme.Accent).Radius(7).PadX(10).PadY(8)
		} else {
			card = card.PadY(2)
		}
		if state.targetNote == row.noteNum {
			card.Draw(func(d *v.DrawContext) {
				state.noteTopY = d.Rect.Y
				if cur := scroll.ScrollState(); cur != nil && state.scrollTopY > 0 {
					state.noteOffset = cur.Offset + (d.Rect.Y - state.scrollTopY)
				}
			})
		}
		card.Children(func() {
			components.Row(func() {
				v.Wrap(row.label).Bold().Color(theme.Accent).Basis(0).Grow(1)
				if row.hasNote {
					if components.Hand(components.LabelButton("引用", fmt.Sprintf("引用评论 %d", row.id)).Ghost()).Clicked() {
						clearNoteHighlight(state)
						m.QuoteJournal(x.ID, row.user, row.notes)
						state.commentComposerOpen = true
						state.scrollToBottom = 3
					}
				}
			})
			if state.showActivity && row.text != "" {
				v.Wrap(row.text).Muted().FillWidth()
			}
			if row.notes != "" {
				m.rich(state, fmt.Sprintf("评论 %d", row.index), row.notes, rctx, x.Attachments)
			}
		})
		v.Divider()
	}
	if len(rows) == 0 {
		if state.showActivity {
			components.Small("没有匹配的动态记录")
		} else {
			components.Small("暂无评论（可勾选“展开动态”查看变更记录）")
		}
	}
}

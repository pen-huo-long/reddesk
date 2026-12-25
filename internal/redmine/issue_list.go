package redmine

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// IssueListFilter 表示 Redmine 问题列表中的一个过滤条件行。
type IssueListFilter struct {
	Field   string   `json:"field"`
	Op      string   `json:"op"`
	Values  []string `json:"values,omitempty"`
	Enabled bool     `json:"enabled"`
}

// IssueListSpec 描述一个可独立打开、编辑与还原的 Redmine 问题列表查询。
type IssueListSpec struct {
	ProjectSlug string              `json:"project_slug,omitempty"`
	QueryID     int                 `json:"query_id,omitempty"`
	Sort        string              `json:"sort,omitempty"`
	Filters     []IssueListFilter   `json:"filters,omitempty"`
	ExtraParams map[string][]string `json:"extra_params,omitempty"`
	HasWebCols  bool                `json:"has_web_cols,omitempty"`
}

// DefaultIssueListSpec 返回默认的问题列表条件（未关闭状态）。
func DefaultIssueListSpec(projectSlug string) IssueListSpec {
	return IssueListSpec{
		ProjectSlug: strings.TrimSpace(projectSlug),
		Filters: []IssueListFilter{
			{Field: "status_id", Op: "o", Enabled: true},
		},
	}
}

// Clone 深拷贝 IssueListSpec。
func (s IssueListSpec) Clone() IssueListSpec {
	out := IssueListSpec{
		ProjectSlug: s.ProjectSlug,
		QueryID:     s.QueryID,
		Sort:        s.Sort,
		HasWebCols:  s.HasWebCols,
	}
	if len(s.Filters) > 0 {
		out.Filters = make([]IssueListFilter, len(s.Filters))
		for i, f := range s.Filters {
			out.Filters[i] = IssueListFilter{
				Field:   f.Field,
				Op:      f.Op,
				Values:  slices.Clone(f.Values),
				Enabled: f.Enabled,
			}
		}
	}
	if len(s.ExtraParams) > 0 {
		out.ExtraParams = make(map[string][]string, len(s.ExtraParams))
		for k, vals := range s.ExtraParams {
			out.ExtraParams[k] = slices.Clone(vals)
		}
	}
	return out
}

// Equal 比较两个 IssueListSpec 的查询语义是否一致（忽略 HasWebCols）。
func (s IssueListSpec) Equal(other IssueListSpec) bool {
	if s.ProjectSlug != other.ProjectSlug || s.QueryID != other.QueryID || s.Sort != other.Sort {
		return false
	}
	if len(s.Filters) != len(other.Filters) {
		return false
	}
	for i := range s.Filters {
		a, b := s.Filters[i], other.Filters[i]
		if a.Field != b.Field || a.Op != b.Op || a.Enabled != b.Enabled || !slices.Equal(a.Values, b.Values) {
			return false
		}
	}
	if len(s.ExtraParams) != len(other.ExtraParams) {
		return false
	}
	for k, va := range s.ExtraParams {
		vb, ok := other.ExtraParams[k]
		if !ok || !slices.Equal(va, vb) {
			return false
		}
	}
	return true
}

// OperatorNeedsValues 返回操作符需要的值槽位数：0 无需值，1 单值/多选，2 区间双值。
func OperatorNeedsValues(op string) int {
	switch strings.TrimSpace(op) {
	case "o", "c", "*", "!*", "t", "ld", "w", "lw", "l2w", "m", "lm", "y", "nd", "nw", "*o", "!o":
		return 0
	case "><", "><t+", "><t-":
		return 2
	default:
		return 1
	}
}

// APIPath 返回对应的 Redmine JSON 列表接口相对路径。
func (s IssueListSpec) APIPath() string {
	slug := strings.TrimSpace(s.ProjectSlug)
	if slug != "" {
		return "projects/" + url.PathEscape(slug) + "/issues.json"
	}
	return "issues.json"
}

func (s IssueListSpec) writeFilterParams(v url.Values) {
	if s.QueryID > 0 {
		v.Set("query_id", strconv.Itoa(s.QueryID))
	}
	hasEnabled := false
	for _, f := range s.Filters {
		field := strings.TrimSpace(f.Field)
		if !f.Enabled || field == "" {
			continue
		}
		hasEnabled = true
		op := strings.TrimSpace(f.Op)
		if op == "" {
			op = "="
		}
		v.Add("f[]", field)
		v.Set("op["+field+"]", op)
		slots := OperatorNeedsValues(op)
		if slots == 0 {
			continue
		}
		if slots == 2 {
			v0, v1 := "", ""
			if len(f.Values) > 0 {
				v0 = strings.TrimSpace(f.Values[0])
			}
			if len(f.Values) > 1 {
				v1 = strings.TrimSpace(f.Values[1])
			}
			if v0 != "" || v1 != "" {
				v.Add("v["+field+"][]", v0)
				v.Add("v["+field+"][]", v1)
			}
			continue
		}
		for _, val := range f.Values {
			trimmed := strings.TrimSpace(val)
			if trimmed != "" {
				v.Add("v["+field+"][]", trimmed)
			}
		}
	}
	if hasEnabled {
		v.Set("set_filter", "1")
	} else if s.QueryID == 0 {
		v.Set("set_filter", "1")
		v.Set("status_id", "*")
	}
	for k, vals := range s.ExtraParams {
		if k == "" || v.Has(k) {
			continue
		}
		for _, val := range vals {
			v.Add(k, val)
		}
	}
}

// APIParams 构造用于请求 issues.json 的查询参数。
func (s IssueListSpec) APIParams(offset, limit int) url.Values {
	if limit <= 0 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	v := url.Values{
		"offset": {strconv.Itoa(offset)},
		"limit":  {strconv.Itoa(limit)},
	}
	sortSpec := strings.TrimSpace(s.Sort)
	if sortSpec == "" && s.QueryID == 0 {
		sortSpec = "updated_on:desc,id:desc"
	}
	if sortSpec != "" {
		v.Set("sort", sortSpec)
	}
	s.writeFilterParams(v)
	return v
}

// WebURL 反向生成同源浏览器可打开的问题列表 URL。
func (s IssueListSpec) WebURL(base string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(base), "/")
	if trimmed == "" {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return ""
	}
	slug := strings.TrimSpace(s.ProjectSlug)
	if slug != "" {
		u = u.JoinPath("projects", slug, "issues")
	} else {
		u = u.JoinPath("issues")
	}
	v := url.Values{}
	if sortSpec := strings.TrimSpace(s.Sort); sortSpec != "" {
		v.Set("sort", sortSpec)
	}
	s.writeFilterParams(v)
	u.RawQuery = v.Encode()
	return u.String()
}

var shorthandFilterKeys = map[string]bool{
	"status_id":        true,
	"project_id":       true,
	"tracker_id":       true,
	"priority_id":      true,
	"assigned_to_id":   true,
	"author_id":        true,
	"fixed_version_id": true,
	"category_id":      true,
	"issue_id":         true,
	"watcher_id":       true,
	"updated_on":       true,
	"created_on":       true,
	"subject":          true,
	"parent_id":        true,
}

func isShorthandFilterKey(key string) bool {
	return shorthandFilterKeys[key] || strings.HasPrefix(key, "cf_")
}

var ignoredIssueListKeys = map[string]bool{
	"utf8":               true,
	"page":               true,
	"per_page":           true,
	"offset":             true,
	"limit":              true,
	"authenticity_token": true,
	"commit":             true,
	"set_filter":         true,
	"sort":               true,
	"query_id":           true,
	"c[]":                true,
	"group_by":           true,
	"t[]":                true,
	"format":             true,
	"f[]":                true,
}

func parseShorthandFilter(field string, vals []string) (IssueListFilter, bool) {
	if len(vals) == 0 {
		return IssueListFilter{}, false
	}
	first := strings.TrimSpace(vals[0])
	if first == "" {
		return IssueListFilter{}, false
	}
	if field == "status_id" && len(vals) == 1 {
		switch first {
		case "open", "o":
			return IssueListFilter{Field: field, Op: "o", Enabled: true}, true
		case "closed", "c":
			return IssueListFilter{Field: field, Op: "c", Enabled: true}, true
		case "*":
			return IssueListFilter{Field: field, Op: "*", Enabled: true}, true
		}
	}
	if len(vals) == 1 {
		for _, prefix := range []string{">=", "<=", "><", "!~", "!"} {
			if strings.HasPrefix(first, prefix) {
				rest := strings.TrimSpace(strings.TrimPrefix(first, prefix))
				if prefix == "><" {
					parts := strings.SplitN(rest, "|", 2)
					if len(parts) == 2 {
						return IssueListFilter{Field: field, Op: "><", Values: []string{strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])}, Enabled: true}, true
					}
					return IssueListFilter{Field: field, Op: "><", Values: []string{rest, ""}, Enabled: true}, true
				}
				return IssueListFilter{Field: field, Op: prefix, Values: []string{rest}, Enabled: true}, true
			}
		}
		if strings.HasPrefix(first, "~") {
			return IssueListFilter{Field: field, Op: "~", Values: []string{strings.TrimSpace(strings.TrimPrefix(first, "~"))}, Enabled: true}, true
		}
	}
	clean := make([]string, 0, len(vals))
	for _, val := range vals {
		if t := strings.TrimSpace(val); t != "" {
			clean = append(clean, t)
		}
	}
	if len(clean) == 0 {
		return IssueListFilter{}, false
	}
	return IssueListFilter{Field: field, Op: "=", Values: clean, Enabled: true}, true
}

// ParseIssueListLink 校验并解析同源 Redmine 问题列表链接（/issues?... 或 /projects/<slug>/issues?...）。
func (c *Client) ParseIssueListLink(raw string) (IssueListSpec, bool) {
	if c == nil || c.base == nil {
		return IssueListSpec{}, false
	}
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsAny(raw, "\r\n\x00") {
		return IssueListSpec{}, false
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Host != "" && !strings.EqualFold(u.Host, c.base.Host) {
		return IssueListSpec{}, false
	}
	if u.Scheme != "" && u.Scheme != "https" && !(u.Scheme == "http" && strings.EqualFold(u.Host, c.base.Host)) {
		return IssueListSpec{}, false
	}
	prefix := c.base.Path + "/"
	if !strings.HasPrefix(u.Path, prefix) {
		return IssueListSpec{}, false
	}
	rel := strings.TrimPrefix(u.Path, prefix)
	// 兼容部分反向代理重复拼接安装子路径
	if c.base.Path != "" && !strings.HasPrefix(rel, "projects/") && rel != "issues" && !strings.HasPrefix(rel, "issues/") {
		rel = strings.TrimPrefix(rel, strings.TrimPrefix(prefix, "/"))
	}
	rel = strings.TrimSuffix(rel, "/")
	parts := strings.Split(rel, "/")

	spec := IssueListSpec{}
	switch {
	case len(parts) == 1 && parts[0] == "issues":
	case len(parts) == 3 && parts[0] == "projects" && parts[1] != "" && parts[1] != "." && parts[1] != ".." && parts[2] == "issues":
		spec.ProjectSlug = parts[1]
	default:
		return IssueListSpec{}, false
	}

	q := u.Query()
	if f := strings.TrimSpace(q.Get("format")); f != "" && !strings.EqualFold(f, "html") {
		return IssueListSpec{}, false
	}

	spec.Sort = strings.TrimSpace(q.Get("sort"))
	if qidStr := strings.TrimSpace(q.Get("query_id")); qidStr != "" {
		if qid, convErr := strconv.Atoi(qidStr); convErr == nil && qid > 0 {
			spec.QueryID = qid
		}
	}
	if len(q["c[]"]) > 0 || strings.TrimSpace(q.Get("group_by")) != "" || len(q["t[]"]) > 0 {
		spec.HasWebCols = true
	}

	seenFields := make(map[string]bool)
	for _, rawField := range q["f[]"] {
		field := strings.TrimSpace(rawField)
		if field == "" || seenFields[field] {
			continue
		}
		seenFields[field] = true
		op := strings.TrimSpace(q.Get("op[" + field + "]"))
		if op == "" {
			if field == "status_id" {
				if sh, ok := parseShorthandFilter("status_id", q["status_id"]); ok {
					op = sh.Op
				}
			}
			if op == "" {
				op = "="
			}
		}
		var vals []string
		if OperatorNeedsValues(op) > 0 {
			rawVals := q["v["+field+"][]"]
			for _, rv := range rawVals {
				vals = append(vals, rv)
			}
			// 若只有单个空字符串且非区间操作符，视为未填写
			if OperatorNeedsValues(op) == 1 && len(vals) == 1 && strings.TrimSpace(vals[0]) == "" {
				vals = nil
			}
		}
		spec.Filters = append(spec.Filters, IssueListFilter{
			Field:   field,
			Op:      op,
			Values:  vals,
			Enabled: true,
		})
	}

	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	slices.Sort(keys)

	for _, k := range keys {
		if ignoredIssueListKeys[k] || strings.HasPrefix(k, "op[") || strings.HasPrefix(k, "v[") {
			continue
		}
		if isShorthandFilterKey(k) {
			if seenFields[k] {
				continue
			}
			if flt, ok := parseShorthandFilter(k, q[k]); ok {
				seenFields[k] = true
				spec.Filters = append(spec.Filters, flt)
			}
			continue
		}
		if spec.ExtraParams == nil {
			spec.ExtraParams = make(map[string][]string)
		}
		spec.ExtraParams[k] = slices.Clone(q[k])
	}

	if len(spec.Filters) == 0 && spec.QueryID == 0 && len(spec.ExtraParams) == 0 {
		spec.Filters = DefaultIssueListSpec(spec.ProjectSlug).Filters
	}
	return spec, true
}

// IssueList 按 IssueListSpec 分页查询 Redmine 问题列表。
func (c *Client) IssueList(ctx context.Context, spec IssueListSpec, offset, limit int) (Page, error) {
	if limit <= 0 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	var d struct {
		pageMeta
		Issues []Issue
	}
	if err := c.get(ctx, spec.APIPath(), spec.APIParams(offset, limit), &d); err != nil {
		return Page{}, err
	}
	if d.Issues == nil {
		return Page{}, errors.New("缺少工单列表字段")
	}
	p, err := d.page(offset, len(d.Issues))
	if err != nil {
		return Page{}, err
	}
	for _, x := range d.Issues {
		p.Rows = append(p.Rows, summary(x))
	}
	return p, nil
}

// FilterOption 表示过滤器枚举可选值。
type FilterOption struct {
	Label string `json:"label"`
	Value string `json:"value"`
	Group string `json:"group,omitempty"`
}

// FilterDef 描述单个 Redmine 过滤器的元信息。
type FilterDef struct {
	Field     string         `json:"field"`
	Name      string         `json:"name"`
	Type      string         `json:"type"`
	Values    []FilterOption `json:"values,omitempty"`
	Remote    bool           `json:"remote,omitempty"`
	GroupName string         `json:"group_name,omitempty"`
}

// SavedQuery 表示 Redmine 服务器保存的自定义查询。
type SavedQuery struct {
	ID        int    `json:"id"`
	Name      string `json:"name"`
	IsPublic  bool   `json:"is_public,omitempty"`
	ProjectID int    `json:"project_id,omitempty"`
}

// IssueListMeta 汇总某项目（或全局）问题列表页可用的过滤器种类、类型、操作符与自定义查询。
type IssueListMeta struct {
	ProjectSlug    string
	FilterOrder    []string
	Filters        map[string]FilterDef
	OperatorByType map[string][]string
	OperatorLabels map[string]string
	Queries        []SavedQuery
	FromHTML       bool
}

// StandardOperatorLabels 返回 Redmine 常用过滤器操作符的中文显示名。
func StandardOperatorLabels() map[string]string {
	return map[string]string{
		"o":    "未关闭",
		"c":    "已关闭",
		"=":    "等于",
		"!":    "不等于",
		"!*":   "为空",
		"*":    "全部",
		">=":   ">=",
		"<=":   "<=",
		"><":   "介于",
		"<t+":  "未来几天内",
		">t+":  "超过几天后",
		"><t+": "未来区间(天)",
		"t+":   "几天后",
		"nd":   "明天",
		"t":    "今天",
		"ld":   "昨天",
		"nw":   "下周",
		"w":    "本周",
		"lw":   "上周",
		"l2w":  "最近两周",
		"m":    "本月",
		"lm":   "上月",
		"y":    "今年",
		">t-":  "过去几天内",
		"<t-":  "超过几天前",
		"><t-": "过去区间(天)",
		"t-":   "几天前",
		"~":    "包含",
		"!~":   "不包含",
		"^":    "开头是",
		"$":    "结尾是",
		"=p":   "任意项目",
		"=!p":  "不含项目",
		"!p":   "无项目",
		"*o":   "任意未关闭",
		"!o":   "无未关闭",
	}
}

// StandardOperatorByType 返回标准 Redmine 各过滤器类型对应的合法操作符列表。
func StandardOperatorByType() map[string][]string {
	return map[string][]string{
		"list":                       {"=", "!"},
		"list_status":                {"o", "=", "!", "c", "*"},
		"list_optional":              {"=", "!", "!*", "*"},
		"list_subprojects":           {"*", "!*", "=", "!"},
		"list_with_history":          {"=", "!"},
		"date":                       {"=", ">=", "<=", "><", "<t+", ">t+", "><t+", "t+", "nd", "t", "ld", "nw", "w", "lw", "l2w", "m", "lm", "y", ">t-", "<t-", "><t-", "t-", "!*", "*"},
		"date_past":                  {"=", ">=", "<=", "><", ">t-", "<t-", "><t-", "t-", "t", "ld", "w", "lw", "l2w", "m", "lm", "y", "!*", "*"},
		"string":                     {"~", "=", "!~", "!", "^", "$", "!*", "*"},
		"text":                       {"~", "!~", "!*", "*"},
		"integer":                    {"=", ">=", "<=", "><", "!*", "*"},
		"float":                      {"=", ">=", "<=", "><", "!*", "*"},
		"relation":                   {"=", "=p", "=!p", "!p", "*o", "!o", "!*", "*"},
		"tree":                       {"=", "~", "!*", "*"},
		"attachment":                 {"*", "!*", "~", "!~"},
		"list_optional_with_history": {"=", "!", "!*", "*"},
	}
}

// DefaultOperatorForType 返回某过滤器类型的默认操作符。
func DefaultOperatorForType(typ string) string {
	switch strings.TrimSpace(typ) {
	case "list_status":
		return "o"
	case "string", "text":
		return "~"
	default:
		return "="
	}
}

// OperatorsForType 返回某过滤器类型支持的操作符列表（优先取元数据定义，其次标准表，兜底 =/!）。
func (m IssueListMeta) OperatorsForType(typ string) []string {
	if ops := m.OperatorByType[typ]; len(ops) > 0 {
		return ops
	}
	if ops := StandardOperatorByType()[typ]; len(ops) > 0 {
		return ops
	}
	return []string{"=", "!"}
}

// OperatorLabel 返回操作符中文显示名。
func (m IssueListMeta) OperatorLabel(op string) string {
	if lbl := strings.TrimSpace(m.OperatorLabels[op]); lbl != "" {
		return lbl
	}
	if lbl := strings.TrimSpace(StandardOperatorLabels()[op]); lbl != "" {
		return lbl
	}
	return op
}

func extractBalancedBraceObject(src, varName string) (string, bool) {
	re := regexp.MustCompile(`(?m)(?:^|[;\s])(?:var\s+|let\s+|const\s+)?` + regexp.QuoteMeta(varName) + `\s*=\s*\{`)
	loc := re.FindStringIndex(src)
	if loc == nil {
		return "", false
	}
	start := strings.IndexByte(src[loc[0]:loc[1]], '{')
	if start < 0 {
		return "", false
	}
	start += loc[0]
	depth := 0
	inStr := byte(0)
	escaped := false
	for i := start; i < len(src); i++ {
		ch := src[i]
		if inStr != 0 {
			if escaped {
				escaped = false
				continue
			}
			if ch == '\\' {
				escaped = true
				continue
			}
			if ch == inStr {
				inStr = 0
			}
			continue
		}
		if ch == '"' || ch == '\'' {
			inStr = ch
			continue
		}
		if ch == '{' {
			depth++
		} else if ch == '}' {
			depth--
			if depth == 0 {
				return src[start : i+1], true
			}
		}
	}
	return "", false
}

func parseFilterOptionValue(raw any) (FilterOption, bool) {
	switch x := raw.(type) {
	case []any:
		if len(x) == 0 {
			return FilterOption{}, false
		}
		label := strings.TrimSpace(fmt.Sprint(x[0]))
		val := label
		group := ""
		if len(x) >= 2 {
			val = strings.TrimSpace(fmt.Sprint(x[1]))
		}
		if len(x) >= 3 {
			group = strings.TrimSpace(fmt.Sprint(x[2]))
		}
		if label == "" {
			label = val
		}
		if val == "" && label == "" {
			return FilterOption{}, false
		}
		return FilterOption{Label: label, Value: val, Group: group}, true
	case string:
		s := strings.TrimSpace(x)
		if s == "" {
			return FilterOption{}, false
		}
		return FilterOption{Label: s, Value: s}, true
	case float64:
		s := strconv.FormatFloat(x, 'f', -1, 64)
		return FilterOption{Label: s, Value: s}, true
	default:
		return FilterOption{}, false
	}
}

func parseFilterOptionsJSON(raw json.RawMessage) []FilterOption {
	if len(raw) == 0 {
		return nil
	}
	var arr []any
	if err := json.Unmarshal(raw, &arr); err != nil {
		return nil
	}
	out := make([]FilterOption, 0, len(arr))
	for _, item := range arr {
		if opt, ok := parseFilterOptionValue(item); ok {
			out = append(out, opt)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

var (
	addFilterSelectRe = regexp.MustCompile(`(?is)<select[^>]*\bid=["']add_filter_select["'][^>]*>(.*?)</select>`)
	optgroupRe        = regexp.MustCompile(`(?is)<optgroup\s+[^>]*\blabel=["']([^"']*)["'][^>]*>(.*?)</optgroup>`)
	optionValRe       = regexp.MustCompile(`(?is)<option\b([^>]*)>(.*?)</option>`)
	attrValueRe       = regexp.MustCompile(`(?is)\bvalue\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
)

func parseAddFilterSelect(htmlText string) (order []string, groups map[string]string, labels map[string]string) {
	m := addFilterSelectRe.FindStringSubmatch(htmlText)
	if m == nil {
		return nil, nil, nil
	}
	inner := m[1]
	groups = make(map[string]string)
	labels = make(map[string]string)
	seen := make(map[string]bool)

	parseOptions := func(fragment, groupName string) {
		for _, om := range optionValRe.FindAllStringSubmatch(fragment, -1) {
			attrs, body := om[1], om[2]
			vm := attrValueRe.FindStringSubmatch(attrs)
			if vm == nil {
				continue
			}
			val := vm[1]
			if val == "" {
				val = vm[2]
			}
			if val == "" {
				val = vm[3]
			}
			val = strings.TrimSpace(html.UnescapeString(val))
			if val == "" || seen[val] {
				continue
			}
			seen[val] = true
			order = append(order, val)
			if groupName != "" {
				groups[val] = groupName
			}
			txt := strings.TrimSpace(html.UnescapeString(body))
			if txt != "" {
				labels[val] = txt
			}
		}
	}

	last := 0
	for _, gm := range optgroupRe.FindAllStringSubmatchIndex(inner, -1) {
		if gm[0] > last {
			parseOptions(inner[last:gm[0]], "")
		}
		gLabel := strings.TrimSpace(html.UnescapeString(inner[gm[2]:gm[3]]))
		parseOptions(inner[gm[4]:gm[5]], gLabel)
		last = gm[1]
	}
	if last < len(inner) {
		parseOptions(inner[last:], "")
	}
	return order, groups, labels
}

func parseIssueListMetaHTML(htmlText string) IssueListMeta {
	meta := IssueListMeta{
		Filters:        make(map[string]FilterDef),
		OperatorByType: make(map[string][]string),
		OperatorLabels: make(map[string]string),
	}

	if rawObj, ok := extractBalancedBraceObject(htmlText, "availableFilters"); ok {
		var parsed map[string]struct {
			Type   string          `json:"type"`
			Name   string          `json:"name"`
			Values json.RawMessage `json:"values"`
			Remote bool            `json:"remote"`
		}
		if err := json.Unmarshal([]byte(rawObj), &parsed); err == nil && len(parsed) > 0 {
			meta.FromHTML = true
			for field, def := range parsed {
				field = strings.TrimSpace(field)
				if field == "" {
					continue
				}
				meta.Filters[field] = FilterDef{
					Field:  field,
					Name:   strings.TrimSpace(def.Name),
					Type:   strings.TrimSpace(def.Type),
					Values: parseFilterOptionsJSON(def.Values),
					Remote: def.Remote,
				}
			}
		}
	}

	if rawObj, ok := extractBalancedBraceObject(htmlText, "operatorByType"); ok {
		var parsed map[string][]string
		if err := json.Unmarshal([]byte(rawObj), &parsed); err == nil && len(parsed) > 0 {
			maps.Copy(meta.OperatorByType, parsed)
		}
	}

	if rawObj, ok := extractBalancedBraceObject(htmlText, "operatorLabels"); ok {
		var parsed map[string]string
		if err := json.Unmarshal([]byte(rawObj), &parsed); err == nil && len(parsed) > 0 {
			maps.Copy(meta.OperatorLabels, parsed)
		}
	}

	order, groups, optLabels := parseAddFilterSelect(htmlText)
	seen := make(map[string]bool)
	for _, f := range order {
		def, exists := meta.Filters[f]
		if !exists {
			continue
		}
		if g := groups[f]; g != "" {
			def.GroupName = g
		}
		if def.Name == "" && optLabels[f] != "" {
			def.Name = optLabels[f]
		}
		meta.Filters[f] = def
		meta.FilterOrder = append(meta.FilterOrder, f)
		seen[f] = true
	}

	// 将未出现在 add_filter_select 但存在于 availableFilters 的字段（如 status_id）补入顺序
	var extra []string
	for f := range meta.Filters {
		if !seen[f] {
			extra = append(extra, f)
		}
	}
	slices.Sort(extra)
	if idx := slices.Index(extra, "status_id"); idx >= 0 {
		extra = slices.Delete(extra, idx, idx+1)
		meta.FilterOrder = append([]string{"status_id"}, meta.FilterOrder...)
	}
	meta.FilterOrder = append(meta.FilterOrder, extra...)
	return meta
}

func (c *Client) fetchSavedQueries(ctx context.Context, projectSlug string) []SavedQuery {
	var d struct {
		Queries []struct {
			ID        int    `json:"id"`
			Name      string `json:"name"`
			IsPublic  bool   `json:"is_public"`
			ProjectID int    `json:"project_id"`
		} `json:"queries"`
	}
	params := url.Values{"limit": {"100"}}
	if err := c.get(ctx, "queries.json", params, &d); err != nil {
		return nil
	}
	var out []SavedQuery
	for _, q := range d.Queries {
		if q.ID <= 0 || strings.TrimSpace(q.Name) == "" {
			continue
		}
		out = append(out, SavedQuery{
			ID:        q.ID,
			Name:      strings.TrimSpace(q.Name),
			IsPublic:  q.IsPublic,
			ProjectID: q.ProjectID,
		})
	}
	_ = projectSlug
	return out
}

// FetchIssueListMeta 从同源 /issues 或 /projects/<slug>/issues HTML 只读提取过滤器种类、类型与操作符，
// 并顺带尝试拉取 /queries.json 自定义查询列表。失败时返回空元数据（不阻断浏览）。
func (c *Client) FetchIssueListMeta(ctx context.Context, projectSlug string) (IssueListMeta, error) {
	meta := IssueListMeta{
		ProjectSlug:    strings.TrimSpace(projectSlug),
		Filters:        make(map[string]FilterDef),
		OperatorByType: StandardOperatorByType(),
		OperatorLabels: StandardOperatorLabels(),
	}
	if c == nil || c.base == nil {
		return meta, nil
	}
	var u *url.URL
	if meta.ProjectSlug != "" {
		u = c.base.JoinPath("projects", meta.ProjectSlug, "issues")
	} else {
		u = c.base.JoinPath("issues")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return meta, nil
	}
	req.Header.Set("X-Redmine-API-Key", c.key)
	req.Header.Set("Accept", "text/html")
	res, err := c.http.Do(req)
	if err == nil {
		defer res.Body.Close()
		if res.StatusCode == http.StatusOK && strings.Contains(strings.ToLower(res.Header.Get("Content-Type")), "html") {
			const maxHTML = 4 << 20
			if b, rerr := io.ReadAll(io.LimitReader(res.Body, maxHTML)); rerr == nil && len(b) > 0 {
				text := string(b)
				isLogin := strings.Contains(text, `name="password"`) && !strings.Contains(text, "availableFilters")
				if !isLogin {
					parsed := parseIssueListMetaHTML(text)
					parsed.ProjectSlug = meta.ProjectSlug
					// 合并标准中文操作符标签与缺省类型映射（HTML 中若已有则保留，中文名优先友好）
					if parsed.OperatorByType == nil {
						parsed.OperatorByType = make(map[string][]string)
					}
					for k, v := range StandardOperatorByType() {
						if len(parsed.OperatorByType[k]) == 0 {
							parsed.OperatorByType[k] = v
						}
					}
					stdLabels := StandardOperatorLabels()
					if parsed.OperatorLabels == nil {
						parsed.OperatorLabels = make(map[string]string)
					}
					for k, v := range stdLabels {
						if strings.TrimSpace(parsed.OperatorLabels[k]) == "" {
							parsed.OperatorLabels[k] = v
						}
					}
					meta = parsed
				}
			}
		} else {
			_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
		}
	}
	meta.Queries = c.fetchSavedQueries(ctx, meta.ProjectSlug)
	return meta, nil
}

// FetchFilterValues 按字段名从 /queries/filter 获取远程过滤器枚举值。
func (c *Client) FetchFilterValues(ctx context.Context, projectSlug, field string) ([]FilterOption, error) {
	if c == nil || c.base == nil {
		return nil, nil
	}
	field = strings.TrimSpace(field)
	if field == "" {
		return nil, nil
	}
	q := url.Values{"name": {field}}
	if slug := strings.TrimSpace(projectSlug); slug != "" {
		q.Set("project_id", slug)
	}
	u := c.base.JoinPath("queries", "filter")
	u.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Redmine-API-Key", c.key)
	req.Header.Set("Accept", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, Status(res.StatusCode)
	}
	const limit = 2 << 20
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || len(b) > limit {
		return nil, errors.New("过滤器选项响应异常")
	}
	return parseFilterOptionsJSON(b), nil
}

func refsToFilterOptions(refs []Ref, extra ...FilterOption) []FilterOption {
	out := make([]FilterOption, 0, len(extra)+len(refs))
	out = append(out, extra...)
	for _, r := range refs {
		if r.ID > 0 && strings.TrimSpace(r.Name) != "" {
			out = append(out, FilterOption{Label: r.Name, Value: strconv.Itoa(r.ID)})
		}
	}
	return out
}

func customFieldFormatToFilterType(format string) string {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "list", "enumeration", "bool", "user", "version":
		return "list_optional"
	case "int":
		return "integer"
	case "float":
		return "float"
	case "date":
		return "date"
	case "text":
		return "text"
	default:
		return "string"
	}
}

// FallbackIssueListMeta 基于 REST Catalog 与标准 Redmine 过滤器字典生成降级元数据。
func FallbackIssueListMeta(projectSlug string, cat Catalog, projCat ProjectCatalog) IssueListMeta {
	meta := IssueListMeta{
		ProjectSlug:    strings.TrimSpace(projectSlug),
		Filters:        make(map[string]FilterDef),
		OperatorByType: StandardOperatorByType(),
		OperatorLabels: StandardOperatorLabels(),
	}
	add := func(def FilterDef) {
		meta.Filters[def.Field] = def
		meta.FilterOrder = append(meta.FilterOrder, def.Field)
	}
	meOpt := FilterOption{Label: "<< 我 >>", Value: "me"}
	memberOpts := refsToFilterOptions(projCat.Members, meOpt)
	add(FilterDef{Field: "status_id", Name: "状态", Type: "list_status", Values: refsToFilterOptions(cat.Statuses)})
	add(FilterDef{Field: "issue_id", Name: "问题", Type: "integer"})
	add(FilterDef{Field: "project_id", Name: "项目", Type: "list", Values: refsToFilterOptions(cat.Projects)})
	add(FilterDef{Field: "tracker_id", Name: "跟踪", Type: "list", Values: refsToFilterOptions(cat.Trackers)})
	add(FilterDef{Field: "priority_id", Name: "优先级", Type: "list", Values: refsToFilterOptions(cat.Priorities)})
	add(FilterDef{Field: "subject", Name: "主题", Type: "string"})
	add(FilterDef{Field: "description", Name: "描述", Type: "text"})
	add(FilterDef{Field: "assigned_to_id", Name: "指派给", Type: "list_optional", Values: memberOpts})
	add(FilterDef{Field: "author_id", Name: "作者", Type: "list_optional", Values: memberOpts})
	add(FilterDef{Field: "watcher_id", Name: "跟踪者", Type: "list", Values: []FilterOption{meOpt}})
	add(FilterDef{Field: "fixed_version_id", Name: "目标版本", Type: "list_optional", Values: refsToFilterOptions(projCat.AllVersions)})
	add(FilterDef{Field: "category_id", Name: "问题类别", Type: "list_optional", Values: refsToFilterOptions(projCat.Categories)})
	add(FilterDef{Field: "parent_id", Name: "父任务", Type: "tree"})
	add(FilterDef{Field: "created_on", Name: "创建于", Type: "date_past", GroupName: "日期"})
	add(FilterDef{Field: "updated_on", Name: "更新于", Type: "date_past", GroupName: "日期"})
	add(FilterDef{Field: "start_date", Name: "开始日期", Type: "date", GroupName: "日期"})
	add(FilterDef{Field: "due_date", Name: "计划完成日期", Type: "date", GroupName: "日期"})
	add(FilterDef{Field: "done_ratio", Name: "完成度", Type: "integer"})
	add(FilterDef{Field: "estimated_hours", Name: "预期时间", Type: "float"})

	if len(cat.CustomFields) > 0 {
		ids := make([]int, 0, len(cat.CustomFields))
		for id := range cat.CustomFields {
			ids = append(ids, id)
		}
		slices.Sort(ids)
		for _, id := range ids {
			cf := cat.CustomFields[id]
			if cf.ID <= 0 || strings.TrimSpace(cf.Name) == "" {
				continue
			}
			var opts []FilterOption
			for _, pv := range cf.PossibleValues {
				opts = append(opts, FilterOption{Label: pv, Value: pv})
			}
			add(FilterDef{
				Field:     fmt.Sprintf("cf_%d", cf.ID),
				Name:      cf.Name,
				Type:      customFieldFormatToFilterType(cf.Format),
				Values:    opts,
				GroupName: "自定义字段",
			})
		}
	}
	return meta
}

// MergeIssueListMeta 将 HTML 提取的元数据与 REST 降级元数据合并（HTML 优先）。
func MergeIssueListMeta(primary, fallback IssueListMeta) IssueListMeta {
	if !primary.FromHTML && len(primary.Filters) == 0 {
		out := fallback
		if len(primary.Queries) > 0 {
			out.Queries = slices.Clone(primary.Queries)
		}
		return out
	}
	out := IssueListMeta{
		ProjectSlug:    cmp.Or(primary.ProjectSlug, fallback.ProjectSlug),
		Filters:        make(map[string]FilterDef, len(fallback.Filters)+len(primary.Filters)),
		OperatorByType: make(map[string][]string),
		OperatorLabels: make(map[string]string),
		Queries:        slices.Clone(primary.Queries),
		FromHTML:       primary.FromHTML,
	}
	maps.Copy(out.OperatorByType, fallback.OperatorByType)
	maps.Copy(out.OperatorByType, primary.OperatorByType)
	maps.Copy(out.OperatorLabels, fallback.OperatorLabels)
	maps.Copy(out.OperatorLabels, primary.OperatorLabels)
	maps.Copy(out.Filters, fallback.Filters)

	for k, pDef := range primary.Filters {
		if fDef, ok := out.Filters[k]; ok {
			if pDef.Name == "" {
				pDef.Name = fDef.Name
			}
			if pDef.Type == "" {
				pDef.Type = fDef.Type
			}
			if len(pDef.Values) == 0 && len(fDef.Values) > 0 {
				pDef.Values = fDef.Values
			}
			if pDef.GroupName == "" {
				pDef.GroupName = fDef.GroupName
			}
		}
		out.Filters[k] = pDef
	}

	seen := make(map[string]bool, len(primary.FilterOrder)+len(fallback.FilterOrder))
	for _, f := range primary.FilterOrder {
		if !seen[f] {
			seen[f] = true
			out.FilterOrder = append(out.FilterOrder, f)
		}
	}
	for _, f := range fallback.FilterOrder {
		if !seen[f] {
			seen[f] = true
			out.FilterOrder = append(out.FilterOrder, f)
		}
	}
	return out
}

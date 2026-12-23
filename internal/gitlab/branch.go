package gitlab

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ProjectAlias maps a short branch prefix alias (e.g. "demo-core") to a GitLab project ID or path.
type ProjectAlias struct {
	Name    string `json:"name"`
	Project string `json:"project"`
}

// Config stores non-secret GitLab integration settings. Tokens live in the OS keyring.
type Config struct {
	URL                      string         `json:"url,omitempty"`
	DefaultProject           string         `json:"default_project,omitempty"`
	ProjectAliases           []ProjectAlias `json:"project_aliases,omitempty"`
	BranchPrefixes           []string       `json:"branch_prefixes,omitempty"`
	CustomMRURL              string         `json:"custom_mr_url,omitempty"`
	CustomTestURL            string         `json:"custom_test_url,omitempty"`
	CustomTestPipelinePrefix string         `json:"custom_test_pipeline_prefix,omitempty"`
	CustomTestBranchVar      string         `json:"custom_test_branch_var,omitempty"`
	CustomTestProjectFilter  string         `json:"custom_test_project_filter,omitempty"`
}

// DefaultConfig returns sensible defaults with no hardcoded internal hostnames or project IDs.
func DefaultConfig() Config {
	return Config{
		BranchPrefixes:      []string{"hotfix", "feature"},
		CustomTestBranchVar: "BRANCH",
	}
}

// NormalizedPrefixes returns cleaned, deduplicated branch prefixes, defaulting to hotfix/feature.
func (c Config) NormalizedPrefixes() []string {
	var out []string
	seen := make(map[string]bool)
	for _, p := range c.BranchPrefixes {
		t := strings.TrimSpace(strings.ToLower(p))
		t = strings.Trim(t, "/")
		if t == "" || seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
	}
	if len(out) == 0 {
		return []string{"hotfix", "feature"}
	}
	return out
}

// BranchVar returns the query variable key used when calling CustomTestURL.
func (c Config) BranchVar() string {
	if v := strings.TrimSpace(c.CustomTestBranchVar); v != "" {
		return v
	}
	return "BRANCH"
}

// Enabled reports whether enough configuration exists to query merge requests.
func (c Config) Enabled() bool {
	return strings.TrimSpace(c.URL) != "" || strings.TrimSpace(c.CustomMRURL) != ""
}

// ParsedBranch represents a branch reference extracted from a field or note.
type ParsedBranch struct {
	Raw          string
	ProjectAlias string
	ProjectID    string
	BranchName   string
	BranchType   string
}

func lookupAliasProject(alias string, aliases []ProjectAlias) string {
	key := strings.TrimSpace(alias)
	if key == "" {
		return ""
	}
	for _, a := range aliases {
		if strings.TrimSpace(a.Name) == key {
			return strings.TrimSpace(a.Project)
		}
	}
	return ""
}

// ParseBranch splits an optional "alias:type/name" branch token and resolves its project ID/path.
func ParseBranch(raw string, aliases []ProjectAlias) ParsedBranch {
	raw = strings.TrimSpace(raw)
	p := ParsedBranch{Raw: raw, BranchName: raw}
	if idx := strings.IndexByte(raw, ':'); idx > 0 {
		p.ProjectAlias = strings.TrimSpace(raw[:idx])
		p.BranchName = strings.TrimSpace(raw[idx+1:])
		p.ProjectID = lookupAliasProject(p.ProjectAlias, aliases)
	}
	if slash := strings.IndexByte(p.BranchName, '/'); slash > 0 {
		p.BranchType = strings.ToLower(p.BranchName[:slash])
	}
	return p
}

var (
	htmlPreBlockRe  = regexp.MustCompile(`(?is)<pre(?:\s[^>]*)?>.*?</pre>`)
	htmlCodeBlockRe = regexp.MustCompile(`(?is)<code(?:\s[^>]*)?>.*?</code>`)
	mdFenceBlockRe  = regexp.MustCompile("(?s)```.*?```")
	mdInlineCodeRe  = regexp.MustCompile("`[^`\n]*`")
	textileCodeRe   = regexp.MustCompile(`@[^@\n]+@`)
	bareURLRe       = regexp.MustCompile(`https?://[^\s<>"'()（）]+`)
)

func stripCodeAndURLs(text string) string {
	s := htmlPreBlockRe.ReplaceAllString(text, " ")
	s = htmlCodeBlockRe.ReplaceAllString(s, " ")
	s = mdFenceBlockRe.ReplaceAllString(s, " ")
	s = mdInlineCodeRe.ReplaceAllString(s, " ")
	s = textileCodeRe.ReplaceAllString(s, " ")
	s = bareURLRe.ReplaceAllString(s, " ")
	return s
}

func buildBranchRegex(prefixes []string) *regexp.Regexp {
	var parts []string
	for _, p := range prefixes {
		t := strings.Trim(strings.TrimSpace(strings.ToLower(p)), "/")
		if t != "" {
			parts = append(parts, regexp.QuoteMeta(t))
		}
	}
	if len(parts) == 0 {
		parts = []string{"hotfix", "feature"}
	}
	pat := `(?i)(?:^|[^A-Za-z0-9_./:-])((?:[A-Za-z0-9_.-]+:)?(?:` + strings.Join(parts, "|") + `)/[A-Za-z0-9_.-]+)(?:$|[^A-Za-z0-9_./-])`
	return regexp.MustCompile(pat)
}

// ExtractBranches scans prose text for branch names while skipping code blocks, inline code, and URLs.
func ExtractBranches(text string, prefixes []string) []string {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	cleaned := stripCodeAndURLs(text)
	re := buildBranchRegex(prefixes)
	matches := re.FindAllStringSubmatch(cleaned, -1)
	if len(matches) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(matches))
	var out []string
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		br := strings.TrimSpace(m[1])
		br = strings.TrimRight(br, ".,;:!?")
		if br == "" || seen[br] {
			continue
		}
		seen[br] = true
		out = append(out, br)
	}
	return out
}

// ExtractBranchesFromField parses a dedicated branch custom field (comma/space/newline separated).
func ExtractBranchesFromField(raw string, prefixes []string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	allowed := make(map[string]bool)
	for _, p := range prefixes {
		t := strings.Trim(strings.TrimSpace(strings.ToLower(p)), "/")
		if t != "" {
			allowed[t] = true
		}
	}
	if len(allowed) == 0 {
		allowed["hotfix"] = true
		allowed["feature"] = true
	}
	sep := strings.NewReplacer(",", " ", "，", " ", ";", " ", "；", " ", "\n", " ", "\r", " ", "\t", " ")
	tokens := strings.Fields(sep.Replace(raw))
	seen := make(map[string]bool, len(tokens))
	var out []string
	for _, tok := range tokens {
		tok = strings.TrimSpace(tok)
		if tok == "" || seen[tok] {
			continue
		}
		parsed := ParseBranch(tok, nil)
		if parsed.BranchType == "" || !allowed[parsed.BranchType] {
			continue
		}
		if parsed.BranchName == parsed.BranchType+"/" {
			continue
		}
		seen[tok] = true
		out = append(out, tok)
	}
	return out
}

// SelectPrimaryMR picks the first opened MR when present, otherwise the first MR in the slice.
func SelectPrimaryMR(mrs []MergeRequest) (MergeRequest, bool) {
	if len(mrs) == 0 {
		return MergeRequest{}, false
	}
	for _, mr := range mrs {
		if mr.State == "opened" {
			return mr, true
		}
	}
	return mrs[0], true
}

// MatchIssueInBranch checks whether issueID appears as a whole numeric token in sourceBranch.
func MatchIssueInBranch(sourceBranch string, issueID int) bool {
	if issueID <= 0 || sourceBranch == "" {
		return false
	}
	idStr := strconv.Itoa(issueID)
	re := regexp.MustCompile(`(^|[^0-9])` + regexp.QuoteMeta(idStr) + `([^0-9]|$)`)
	return re.MatchString(sourceBranch)
}

// FormatMergeDuration returns a compact Chinese duration string between createdAt and mergedAt.
func FormatMergeDuration(createdAt, mergedAt string) string {
	c, err1 := time.Parse(time.RFC3339, createdAt)
	m, err2 := time.Parse(time.RFC3339, mergedAt)
	if err1 != nil || err2 != nil {
		return ""
	}
	sec := int64(m.Sub(c).Seconds())
	if sec < 0 {
		return ""
	}
	days := sec / 86400
	hours := (sec % 86400) / 3600
	minutes := (sec % 3600) / 60
	var parts []string
	if days > 0 {
		parts = append(parts, fmt.Sprintf("%d天", days))
	}
	if hours > 0 {
		parts = append(parts, fmt.Sprintf("%d小时", hours))
	}
	if minutes > 0 {
		parts = append(parts, fmt.Sprintf("%d分钟", minutes))
	}
	if len(parts) == 0 {
		return "0分钟"
	}
	return strings.Join(parts, "")
}

// FormatRelativeTime renders an RFC3339 timestamp relative to now in Simplified Chinese.
func FormatRelativeTime(ts string, now time.Time) string {
	t, err := time.Parse(time.RFC3339, ts)
	if err != nil {
		return ts
	}
	sec := int64(now.Sub(t).Seconds())
	if sec < 0 {
		sec = 0
	}
	if v := sec / 31536000; v > 1 {
		return fmt.Sprintf("%d 年前", v)
	}
	if v := sec / 2592000; v > 1 {
		return fmt.Sprintf("%d 个月前", v)
	}
	if v := sec / 86400; v > 1 {
		return fmt.Sprintf("%d 天前", v)
	}
	if v := sec / 3600; v > 1 {
		return fmt.Sprintf("%d 小时前", v)
	}
	if v := sec / 60; v > 1 {
		return fmt.Sprintf("%d 分钟前", v)
	}
	return fmt.Sprintf("%d 秒前", sec)
}

// FormatDateTime renders an RFC3339 timestamp as local "YYYY-MM-DD HH:mm".
func FormatDateTime(ts string) string {
	if t, err := time.Parse(time.RFC3339, ts); err == nil {
		return t.Local().Format("2006-01-02 15:04")
	}
	return ts
}

// IsMergeable matches redmine-mr-lister.js: opened, assigned, non-draft, and blocking discussions resolved.
func IsMergeable(mr MergeRequest) bool {
	return mr.State == "opened" && (mr.Assignee != nil || len(mr.Assignees) > 0) && !mr.Draft && mr.BlockingDiscussionsResolved
}

// IsUnresolved matches opened MRs with unresolved blocking discussions.
func IsUnresolved(mr MergeRequest) bool {
	return mr.State == "opened" && !mr.BlockingDiscussionsResolved
}

// FormatMergeableExport groups mergeable MR URLs by assignee name (preserving first-seen order).
func FormatMergeableExport(mrs []MergeRequest) string {
	var order []string
	grouped := make(map[string][]string)
	for _, mr := range mrs {
		if !IsMergeable(mr) {
			continue
		}
		name := mr.PrimaryAssigneeName()
		if name == "" {
			continue
		}
		if _, ok := grouped[name]; !ok {
			order = append(order, name)
		}
		grouped[name] = append(grouped[name], mr.WebURL)
	}
	if len(order) == 0 {
		return ""
	}
	var b strings.Builder
	for i, name := range order {
		if i > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString(name)
		b.WriteString(":\n")
		b.WriteString(strings.Join(grouped[name], "\n"))
	}
	return b.String()
}

// FormatUnresolvedExport groups opened MRs with unresolved discussions by author name.
func FormatUnresolvedExport(mrs []MergeRequest) string {
	var order []string
	grouped := make(map[string][]string)
	for _, mr := range mrs {
		if !IsUnresolved(mr) {
			continue
		}
		name := strings.TrimSpace(mr.Author.Name)
		if name == "" {
			name = strings.TrimSpace(mr.Author.Username)
		}
		if name == "" {
			continue
		}
		if _, ok := grouped[name]; !ok {
			order = append(order, name)
		}
		grouped[name] = append(grouped[name], mr.WebURL)
	}
	if len(order) == 0 {
		return ""
	}
	var b strings.Builder
	for i, name := range order {
		if i > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString(name)
		b.WriteString("\n")
		b.WriteString(strings.Join(grouped[name], "\n"))
	}
	return b.String()
}

// SortMRsByTime sorts MRs in place by created_at or updated_at.
func SortMRsByTime(mrs []MergeRequest, key string, asc bool) {
	sort.SliceStable(mrs, func(i, j int) bool {
		ti := parseMRTime(mrs[i], key)
		tj := parseMRTime(mrs[j], key)
		if asc {
			return ti.Before(tj)
		}
		return ti.After(tj)
	})
}

func parseMRTime(mr MergeRequest, key string) time.Time {
	raw := mr.UpdatedAt
	if key == "created_at" {
		raw = mr.CreatedAt
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t
	}
	return time.Time{}
}

// MRStateText maps GitLab MR states to concise display badges.
func MRStateText(state string) string {
	switch state {
	case "opened":
		return "Open"
	case "merged":
		return "Merged"
	case "closed":
		return "Closed"
	case "locked":
		return "Locked"
	default:
		return state
	}
}

// PipelineStatusDisplay formats a GitLab pipeline status with a compact indicator symbol.
func PipelineStatusDisplay(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "success":
		return "✓ passed"
	case "running":
		return "▶ running"
	case "failed":
		return "✕ failed"
	case "pending":
		return "◷ pending"
	case "canceled":
		return "⊘ canceled"
	default:
		return status
	}
}

// TitleSegment represents either plain title text or an inline #ID issue reference.
type TitleSegment struct {
	Text    string
	IssueID int
}

func isASCIIIdentByte(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_'
}

// SplitTitleIssueRefs splits an MR title into plain segments and #ID references (1..8 digits).
func SplitTitleIssueRefs(title string) []TitleSegment {
	if title == "" || !strings.Contains(title, "#") {
		if title == "" {
			return nil
		}
		return []TitleSegment{{Text: title}}
	}
	var segs []TitleSegment
	n := len(title)
	plainStart := 0
	for i := 0; i < n; {
		if title[i] != '#' {
			i++
			continue
		}
		// Skip if preceded by identifier char or another '#'
		if i > 0 && (isASCIIIdentByte(title[i-1]) || title[i-1] == '#') {
			i++
			continue
		}
		j := i + 1
		if j >= n || title[j] < '1' || title[j] > '9' {
			i++
			continue
		}
		for j < n && title[j] >= '0' && title[j] <= '9' && j-(i+1) < 8 {
			j++
		}
		// Reject if followed immediately by another digit (e.g. >8 digits)
		if j < n && title[j] >= '0' && title[j] <= '9' {
			i = j
			continue
		}
		id, err := strconv.Atoi(title[i+1 : j])
		if err != nil || id <= 0 {
			i = j
			continue
		}
		if i > plainStart {
			segs = append(segs, TitleSegment{Text: title[plainStart:i]})
		}
		segs = append(segs, TitleSegment{Text: title[i:j], IssueID: id})
		plainStart = j
		i = j
	}
	if plainStart < n {
		segs = append(segs, TitleSegment{Text: title[plainStart:]})
	}
	if len(segs) == 0 {
		return []TitleSegment{{Text: title}}
	}
	return segs
}

// ExtractTitleIssueIDs collects deduplicated #ID references found across MR titles.
func ExtractTitleIssueIDs(mrs []MergeRequest) []int {
	var out []int
	seen := make(map[int]bool)
	for _, mr := range mrs {
		for _, seg := range SplitTitleIssueRefs(mr.Title) {
			if seg.IssueID > 0 && !seen[seg.IssueID] {
				seen[seg.IssueID] = true
				out = append(out, seg.IssueID)
			}
		}
	}
	return out
}

// DedupeStrings preserves first-seen order while removing empty and duplicate strings.
func DedupeStrings(items []string) []string {
	var out []string
	for _, s := range items {
		t := strings.TrimSpace(s)
		if t == "" || slices.Contains(out, t) {
			continue
		}
		out = append(out, t)
	}
	return out
}

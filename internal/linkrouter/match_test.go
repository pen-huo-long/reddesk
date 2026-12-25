package linkrouter

import (
	"slices"
	"testing"
)

func TestParseTargetURL(t *testing.T) {
	base := "https://example.org/redmine"
	cases := []struct {
		name string
		raw  string
		want string
		ok   bool
	}{
		{"issue https", "https://example.org/redmine/issues/12345", "https://example.org/redmine/issues/12345", true},
		{"issue http upgrade", "http://EXAMPLE.ORG/redmine/issues/12345#note-9", "https://example.org/redmine/issues/12345#note-9", true},
		{"issue trailing slash", "https://example.org/redmine/issues/42/", "https://example.org/redmine/issues/42", true},
		{"issue duplicated prefix", "https://example.org/redmine/redmine/issues/77#NOTE-3", "https://example.org/redmine/issues/77#note-3", true},
		{"wiki heading", "https://example.org/redmine/projects/demo/wiki/Guide#Setup-2", "https://example.org/redmine/projects/demo/wiki/Guide#Setup-2", true},
		{"issue heading", "https://example.org/redmine/issues/42#Foo_bar", "https://example.org/redmine/issues/42#Foo_bar", true},
		{"wiki page", "https://example.org/redmine/projects/demo/wiki/Guide", "https://example.org/redmine/projects/demo/wiki/Guide", true},
		{"issue list bare", "https://example.org/redmine/issues", "https://example.org/redmine/issues", true},
		{"issue list filtered", "https://example.org/redmine/issues?set_filter=1&f%5B%5D=issue_id&op%5Bissue_id%5D=%3D&v%5Bissue_id%5D%5B%5D=1001%2C1002", "https://example.org/redmine/issues?set_filter=1&f%5B%5D=issue_id&op%5Bissue_id%5D=%3D&v%5Bissue_id%5D%5B%5D=1001%2C1002", true},
		{"project issue list", "https://example.org/redmine/projects/demo/issues?query_id=5", "https://example.org/redmine/projects/demo/issues?query_id=5", true},
		{"reddesk open issue", "reddesk://open?url=https%3A%2F%2Fexample.org%2Fredmine%2Fissues%2F88%23note-2", "https://example.org/redmine/issues/88#note-2", true},
		{"reddesk open issue list", "reddesk://open?url=https%3A%2F%2Fexample.org%2Fredmine%2Fissues%3Fstatus_id%3Dopen", "https://example.org/redmine/issues?status_id=open", true},
		{"reddesk issue shorthand", "reddesk://issues/99#note-4", "https://example.org/redmine/issues/99#note-4", true},
		{"reddesk singular issue", "reddesk://issue/100", "https://example.org/redmine/issues/100", true},
		{"issue list csv rejected", "https://example.org/redmine/issues?format=csv", "", false},
		{"issue gantt rejected", "https://example.org/redmine/issues/gantt", "", false},
		{"project calendar rejected", "https://example.org/redmine/projects/demo/issues/calendar", "", false},
		{"wiki edit rejected", "https://example.org/redmine/projects/demo/wiki/Guide/edit", "", false},
		{"new issue rejected", "https://example.org/redmine/issues/new", "", false},
		{"login rejected", "https://example.org/redmine/login", "", false},
		{"admin rejected", "https://example.org/redmine/admin", "", false},
		{"other host rejected", "https://other.example.org/redmine/issues/12345", "", false},
		{"userinfo rejected", "https://user:pass@example.org/redmine/issues/12345", "", false},
		{"reddesk nested rejected", "reddesk://open?url=reddesk%3A%2F%2Fissues%2F1", "", false},
		{"reddesk other host rejected", "reddesk://open?url=https%3A%2F%2Fother.example.org%2Fredmine%2Fissues%2F1", "", false},
		{"javascript rejected", "javascript:alert(1)", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := ParseTargetURL(tc.raw, base)
			if ok != tc.ok || got != tc.want {
				t.Fatalf("ParseTargetURL(%q) = (%q, %v), want (%q, %v)", tc.raw, got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestSplitDesktopExec(t *testing.T) {
	cases := []struct {
		name   string
		exec   string
		target string
		want   []string
		ok     bool
	}{
		{"firefox %u", "/usr/bin/firefox %u", "https://example.org", []string{"/usr/bin/firefox", "https://example.org"}, true},
		{"quoted path and dropped codes", `"/opt/My Browser/bin" --new-tab %i %U`, "https://example.org/a?b=1", []string{"/opt/My Browser/bin", "--new-tab", "https://example.org/a?b=1"}, true},
		{"append when no placeholder", "/usr/bin/chromium --incognito", "https://example.org", []string{"/usr/bin/chromium", "--incognito", "https://example.org"}, true},
		{"escaped percent", "/usr/bin/browser --fmt=100%% %u", "https://example.org", []string{"/usr/bin/browser", "--fmt=100%", "https://example.org"}, true},
		{"unclosed quote", `"/usr/bin/browser`, "https://example.org", nil, false},
		{"empty", "", "https://example.org", nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := SplitDesktopExec(tc.exec, tc.target)
			if ok != tc.ok || !slices.Equal(got, tc.want) {
				t.Fatalf("SplitDesktopExec(%q) = (%#v, %v), want (%#v, %v)", tc.exec, got, ok, tc.want, tc.ok)
			}
		})
	}
}

package redmine

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func server(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != "GET" || req.Header.Get("X-Redmine-API-Key") != "test-key" || strings.Contains(req.RequestURI, "test-key") || !strings.HasPrefix(req.URL.Path, "/prefix/") {
			t.Error("unexpected request")
			w.WriteHeader(400)
			return
		}
		h(w, req)
	}))
	t.Cleanup(s.Close)
	c, err := New(s.URL+"/prefix/", "test-key")
	if err != nil {
		t.Fatal(err)
	}
	c.http.Transport = s.Client().Transport
	return c
}

func TestValidate(t *testing.T) {
	for _, base := range []string{"http://demo.invalid", "https://u:p@example.org", "https://example.org/?key=value", "https://example.org/#frag", "https:///path"} {
		if _, err := New(base, "x"); err == nil {
			t.Fatal(base)
		}
	}
}

func TestAuthentication(t *testing.T) {
	for _, code := range []int{302, 401, 403, 404, 429} {
		c := server(t, func(w http.ResponseWriter, req *http.Request) {
			if req.URL.Path != "/prefix/users/current.json" {
				t.Error("followed redirect")
			}
			w.Header().Set("Location", "/prefix/bad")
			w.WriteHeader(code)
		})
		if _, err := c.Me(t.Context()); !errors.Is(err, Status(code)) {
			t.Errorf("status %d: %v", code, err)
		}
	}
	c := server(t, func(w http.ResponseWriter, req *http.Request) { fmt.Fprint(w, "<html>login</html>") })
	if _, err := c.Me(t.Context()); err == nil {
		t.Fatal("accepted sign in page")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.Me(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestSearchAndDetails(t *testing.T) {
	c := server(t, func(w http.ResponseWriter, req *http.Request) {
		q := req.URL.Query()
		switch req.URL.Path {
		case "/prefix/projects/3/search.json":
			if q.Get("q") != "备份 测试" || q.Get("titles_only") != "1" || q.Get("issues") != "1" {
				t.Error(q)
			}
			fmt.Fprint(w, `{"offset":0,"total_count":10,"results":[{"url":"/prefix/prefix/issues/42","type":"_doc"},{"url":"/prefix/issues/43"}]}`)
		case "/prefix/issues.json":
			for k, v := range map[string]string{"issue_id": "42,43", "assigned_to_id": "me", "status_id": "open", "tracker_id": "4", "priority_id": "8", "project_id": "3"} {
				if q.Get(k) != v {
					t.Errorf("wrong %s", k)
				}
			}
			fmt.Fprint(w, `{"issues":[{"id":43,"subject":"标题"}],"offset":0,"total_count":1}`)
		case "/prefix/issues/43.json":
			fmt.Fprint(w, `{"issue":{"id":43,"journals":[{"notes":"说明","details":[{"old_value":"1","new_value":"2"}]}],"custom_fields":[{"value":["A","B"]}],"spent_hours":0}}`)
		default:
			t.Error(req.URL.Path)
			w.WriteHeader(404)
		}
	})
	p, e := c.Search(t.Context(), Query{Project: 3, Text: "备份 测试", Titles: true, Mine: true, Tracker: 4, Status: -1, Priority: 8}, 0)
	if e != nil || len(p.Rows) != 1 || p.Rows[0].ID != 43 || p.Next != 2 || !p.More {
		t.Fatal(p, e)
	}
	d, e := c.Issue(t.Context(), 43)
	if e != nil || d.Estimate != nil || d.Spent == nil || d.Journals[0].Notes != "说明" || len(d.Fields) != 1 {
		t.Fatal(d, e)
	}
	for _, term := range []string{"43", "#43", c.Base() + "/issues/43#note-1"} {
		p, e = c.Search(t.Context(), Query{Text: term}, 0)
		if e != nil || p.Rows[0].ID != 43 {
			t.Fatal(term, e)
		}
	}
}

func TestWiki(t *testing.T) {
	c := server(t, func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/prefix/search.json":
			fmt.Fprint(w, `{"total_count":1,"results":[{"type":"_doc","url":"/prefix/prefix/projects/a/wiki/备份"}]}`)
		case "/prefix/projects/a/wiki/备份.json":
			fmt.Fprint(w, `{"wiki_page":{"title":"备份","text":"正文"}}`)
		default:
			t.Error(req.URL.Path)
		}
	})
	p, e := c.Search(t.Context(), Query{Text: "备份", Wiki: true}, 0)
	if e != nil || len(p.Rows) != 1 {
		t.Fatal(p, e)
	}
	w, e := c.Wiki(t.Context(), p.Rows[0])
	if e != nil || w.Text != "正文" {
		t.Fatal(w, e)
	}
	if _, e = c.Search(t.Context(), Query{Text: "https://external.invalid/prefix/issues/43"}, 0); e == nil {
		t.Fatal("accepted external link")
	}
}

func TestPaginationGuard(t *testing.T) {
	c := server(t, func(w http.ResponseWriter, req *http.Request) {
		fmt.Fprint(w, `{"total_count":10,"offset":0,"issues":[]}`)
	})
	for _, offset := range []int{0, 5} {
		if _, e := c.Search(t.Context(), Query{}, offset); e == nil {
			t.Fatal("no progress")
		}
	}
}

func TestDirectory(t *testing.T) {
	c := server(t, func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path != "/prefix/projects/12/wiki/index.json" {
			t.Error(req.URL.Path)
		}
		fmt.Fprint(w, `{"wiki_pages":[{"title":"示例","version":1}]}`)
	})
	p, e := c.Search(t.Context(), Query{Project: 12, Wiki: true}, 0)
	if e != nil || len(p.Rows) != 1 || p.Rows[0].Key() != "12/示例" {
		t.Fatal(e, p)
	}
}

func TestMedia(t *testing.T) {
	c := server(t, func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/prefix/attachments/download/7":
			fmt.Fprint(w, "bytes")
		case "/prefix/attachments/download/8":
			http.Redirect(w, req, "/prefix/attachments/download/7", 302)
		default:
			t.Errorf("unexpected request %s", req.URL.Path)
		}
	})
	a := Attachment{ID: 7, Filename: "screenshot.PNG"}
	if b, e := c.Media(t.Context(), a); e != nil || string(b) != "bytes" {
		t.Fatal(e)
	}
	a.ID = 8
	if _, e := c.Media(t.Context(), a); !errors.Is(e, Status(302)) {
		t.Fatal(e)
	}
	a.Filesize = 17 << 20
	if _, e := c.Media(t.Context(), a); e == nil {
		t.Fatal("oversized image accepted")
	}
}

package store

import (
	"os"
	"reddesk/internal/redmine"
	"slices"
	"testing"
)

func TestIsolation(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a, _ := Account("https://a.invalid/path", 1)
	b, _ := Account("https://a.invalid/path", 2)
	c, _ := Account("https://b.invalid/path", 1)
	if a == b || a == c {
		t.Fatal("account collision")
	}
	wanted := []Preset{{"我的任务", redmine.Query{Text: "测试", Mine: true, Statuses: []int{-1}}}}
	if err := a.Save(wanted); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(string(a))
	if err != nil || st.Mode().Perm() != 0600 {
		t.Fatal("permissions", err)
	}
	got, err := a.Load()
	if err != nil || !slices.EqualFunc(got, wanted, func(x, y Preset) bool { return x.Name == y.Name && x.Query.Equal(y.Query) }) {
		t.Fatal(got, err)
	}
	if got, err = b.Load(); err != nil || len(got) > 0 {
		t.Fatal(got, err)
	}
	if err = a.Save(nil); err != nil {
		t.Fatal(err)
	}
	if got, err = a.Load(); err != nil || len(got) > 0 {
		t.Fatal(got, err)
	}
}

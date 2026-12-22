package store

import (
	"os"
	"strings"
	"testing"

	"reddesk/internal/gitlab"
)

func TestGitLabFileSaveAndLoad(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	f, err := GitLabAccount("https://redmine.example.org", 42)
	if err != nil {
		t.Fatal(err)
	}
	// Missing file returns defaults
	def, err := f.Load()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(def.BranchPrefixes, ",") != "hotfix,feature" {
		t.Fatalf("unexpected default prefixes: %v", def.BranchPrefixes)
	}
	if def.CustomTestBranchVar != "BRANCH" {
		t.Fatalf("unexpected default branch var: %q", def.CustomTestBranchVar)
	}

	want := gitlab.Config{
		URL:            "https://gitlab.example.org",
		DefaultProject: "7",
		ProjectAliases: []gitlab.ProjectAlias{{Name: "demo-core", Project: "7"}},
		BranchPrefixes: []string{"hotfix", "feature", "bugfix"},
	}
	if err := f.Save(want); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(string(f))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("expected 0600 perm, got %o", info.Mode().Perm())
	}
	got, err := f.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.URL != want.URL || got.DefaultProject != want.DefaultProject || len(got.ProjectAliases) != 1 || got.ProjectAliases[0].Name != "demo-core" {
		t.Fatalf("roundtrip mismatch: got %+v, want %+v", got, want)
	}
}

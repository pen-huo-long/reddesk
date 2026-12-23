//go:build dev && mock

package main

import (
	"os"

	"reddesk/internal/ui"
	"reddesk/tools/mockserver"
)

func run(string) error {
	os.Unsetenv("REDMINE_API_KEY")
	os.Unsetenv("REDMINE_BASE_URL")
	s := mockserver.Start()
	defer s.Close()
	return ui.Run("", "", s.Client, ui.GitLabFixture{Client: s.GitLab, Config: s.GitLabConfig})
}

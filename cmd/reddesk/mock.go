//go:build dev && mock

package main

import (
	"os"

	"reddesk/internal/ui"
	"reddesk/tools/mockserver"
)

func run() error {
	os.Unsetenv("REDMINE_API_KEY")
	os.Unsetenv("REDMINE_BASE_URL")
	s := mockserver.Start()
	defer s.Close()
	return ui.Run("", "", s.Client)
}

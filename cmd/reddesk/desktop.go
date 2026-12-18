//go:build !mock

package main

import (
	"os"

	"reddesk/internal/ui"
)

func run() error {
	base, key := os.Getenv("REDMINE_BASE_URL"), os.Getenv("REDMINE_API_KEY")
	os.Unsetenv("REDMINE_API_KEY")
	if base == "" {
		key = ""
	}
	return ui.Run(base, key, nil)
}

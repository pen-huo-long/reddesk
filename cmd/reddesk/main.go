package main

import (
	"fmt"
	"os"
	"reddesk/internal/ui"
)

func main() {
	base, key := os.Getenv("REDMINE_BASE_URL"), os.Getenv("REDMINE_API_KEY")
	os.Unsetenv("REDMINE_API_KEY")
	if base == "" {
		key = ""
	}
	if err := ui.Run(base, key); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

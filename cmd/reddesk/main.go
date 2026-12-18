package main

import (
	"flag"
	"fmt"
	"os"

	"reddesk/internal/buildinfo"
)

func main() {
	version := flag.Bool("version", false, "print build profile and version")
	flag.Parse()
	if *version {
		fmt.Println(buildinfo.Title, buildinfo.Version)
		return
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

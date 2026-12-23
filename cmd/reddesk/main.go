package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"reddesk/internal/buildinfo"
	"reddesk/internal/linkrouter"
)

func main() {
	version := flag.Bool("version", false, "print build profile and version")
	route := flag.String("route", "", "route an external URL to RedDesk or the fallback browser")
	flag.Parse()
	if *version {
		fmt.Println(buildinfo.Title, buildinfo.Version)
		return
	}
	var initialURL string
	if raw := strings.TrimSpace(*route); raw != "" {
		handled, target, err := linkrouter.RouteCLI(raw)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if handled {
			return
		}
		initialURL = target
	} else if arg := strings.TrimSpace(flag.Arg(0)); arg != "" {
		if linkrouter.SendToRunning(arg, 400*time.Millisecond) {
			return
		}
		initialURL = arg
	}
	if err := run(initialURL); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

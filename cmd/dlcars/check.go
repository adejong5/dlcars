package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/adejong5/dlcars/internal/config"
	"github.com/adejong5/dlcars/internal/ha"
	"github.com/adejong5/dlcars/internal/site"
)

// check validates a site file and, when Home Assistant is reachable, warns
// about entities it doesn't have. Exit status: 0 = loads (warnings allowed,
// unless -strict), 1 = problems, 2 = could not run.
func check(cfg config.Config, args []string) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	offline := fs.Bool("offline", false, "check the file only, without contacting Home Assistant")
	strict := fs.Bool("strict", false, "treat warnings as problems (exit status 1)")
	hook := fs.Bool("hook", false, "read a Claude Code PostToolUse event on stdin and check the file it wrote, if it is a site file")
	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), "usage: dlcars check [-offline] [-strict] [file]\n\n"+
			"Checks a site file (default: SITE, %s) and, when HA_HOST and HA_TOKEN\n"+
			"are set, warns about entities Home Assistant doesn't have.\n\n", cfg.SitePath)
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *hook {
		return checkHook(cfg, os.Stdin, os.Stdout)
	}
	path := cfg.SitePath
	if fs.NArg() > 0 {
		path = fs.Arg(0)
	}

	st, err := site.LoadFile(path)
	var errs *site.Errors
	switch {
	case errors.As(err, &errs):
		for _, line := range site.Format(path, "", errs.Problems) {
			fmt.Println(line)
		}
		fmt.Fprintf(os.Stderr, "%s: %d problem(s)\n", path, len(errs.Problems))
		return 1
	case err != nil:
		fmt.Fprintf(os.Stderr, "dlcars check: %v\n", err)
		return 2
	}

	summary := fmt.Sprintf("%s: ok (%d pages, %d controls)", path, len(st.Pages), len(st.Controls))
	if *offline || !haConfigured(cfg) {
		if !*offline {
			summary += "; entities not checked (set HA_HOST and HA_TOKEN to check them)"
		}
		fmt.Fprintln(os.Stderr, summary)
		return 0
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	snap, err := ha.Fetch(ctx, haURL(cfg), cfg.HAToken, false)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s; entities not checked: %v\n", summary, err)
		return 2
	}
	states := map[string]string{}
	for _, s := range snap.States {
		states[s.EntityID] = s.State
	}
	warnings := site.CheckEntities(st, states)
	for _, line := range site.Format(path, "warning: ", warnings) {
		fmt.Println(line)
	}
	fmt.Fprintf(os.Stderr, "%s; %d warning(s) against %d Home Assistant entities\n", summary, len(warnings), len(states))
	if *strict && len(warnings) > 0 {
		return 1
	}
	return 0
}

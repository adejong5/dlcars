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
// about entities it doesn't have and pictures' images in its www folder it
// doesn't serve. Exit status: 0 = loads (warnings allowed,
// unless -strict), 1 = problems, 2 = could not run.
func check(cfg config.Config, args []string) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	offline := fs.Bool("offline", false, "check the file only, without contacting Home Assistant")
	strict := fs.Bool("strict", false, "treat warnings as problems (exit status 1)")
	hook := fs.Bool("hook", false, "read a Claude Code PostToolUse event on stdin and check the file it wrote, if it is a site file")
	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), "usage: dlcars check [-offline] [-strict] [file or folder]\n\n"+
			"Checks a site file, or each in a folder (default: SITE, %s), and, when\n"+
			"HA_HOST and HA_TOKEN are set, warns about entities Home Assistant\n"+
			"doesn't have, and images in its www folder (/local/...) it doesn't serve.\n\n", cfg.SitePath)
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
	if !site.IsFolder(path) {
		return checkFile(cfg, path, *offline, *strict)
	}
	files, err := site.Files(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "dlcars check: %v\n", err)
		return 2
	}
	if len(files) == 0 {
		fmt.Fprintf(os.Stderr, "%s: no site files (*%s)\n", path, site.Ext)
		return 1
	}
	status := 0
	for _, f := range files {
		code := 0
		if _, err := site.Name(f); err != nil {
			fmt.Println(err)
			code = 1
		}
		code = max(code, checkFile(cfg, f, *offline, *strict))
		status = max(status, code)
	}
	return status
}

// checkFile checks one site file.
func checkFile(cfg config.Config, path string, offline, strict bool) int {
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

	if x := st.Structure; x != nil {
		// The site is built from its structural templates' results, which
		// only the server has: the rest is checked when it builds it.
		var ps []site.Problem
		for _, t := range x.Templates {
			ps = append(ps, site.Problem{Line: t.Line, Msg: "a structural template: the site is built from its result"})
		}
		for _, line := range site.Format(path, "note: ", ps) {
			fmt.Println(line)
		}
		fmt.Fprintf(os.Stderr, "%s: ok so far; the rest is checked when the server builds the site from its %d structural template(s)' results, and shown in the Core\n", path, len(x.Templates))
		return 0
	}
	summary := fmt.Sprintf("%s: ok (%d pages, %d controls)", path, len(st.Pages), len(st.Controls))
	for _, line := range site.Format(path, "warning: ", st.Warnings) {
		fmt.Println(line)
	}
	if n := len(st.Warnings); n > 0 {
		summary += fmt.Sprintf("; %d warning(s) in the file", n)
	}
	if offline || !haConfigured(cfg) {
		if !offline {
			summary += "; entities not checked (set HA_HOST and HA_TOKEN to check them)"
		}
		fmt.Fprintln(os.Stderr, summary)
		if strict && len(st.Warnings) > 0 {
			return 1
		}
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
	options := map[string][]string{} // selects' options
	for _, s := range snap.States {
		states[s.EntityID] = s.State
		if opts, ok := s.Attributes["options"].([]any); ok {
			for _, o := range opts {
				options[s.EntityID] = append(options[s.EntityID], fmt.Sprint(o))
			}
		}
	}
	warnings := site.CheckEntities(st, states)
	warnings = append(warnings, site.CheckThemes(st, states, options)...)
	warnings = append(warnings, site.CheckLocalImages(st, func(p string) ([]byte, error) {
		f, err := ha.FetchFile(ctx, haWebURL(cfg), p, "", site.MaxImage)
		return f.Data, err
	})...)
	for _, line := range site.Format(path, "warning: ", warnings) {
		fmt.Println(line)
	}
	fmt.Fprintf(os.Stderr, "%s; %d warning(s) against %d Home Assistant entities\n", summary, len(warnings), len(states))
	if strict && len(warnings)+len(st.Warnings) > 0 {
		return 1
	}
	return 0
}

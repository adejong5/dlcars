package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/adejong5/dlcars/internal/config"
	"github.com/adejong5/dlcars/internal/ha"
	"github.com/adejong5/dlcars/internal/site"
)

// siteFileRe recognizes a site file: the schema line, or top-level pages with
// columns.
var siteFileRe = regexp.MustCompile(`(?m)(site\.schema\.json|^pages:[\s\S]*\bcolumns:)`)

// hookResult is a Claude Code PostToolUse hook reply.
type hookResult struct {
	Decision string           `json:"decision,omitempty"`
	Reason   string           `json:"reason,omitempty"`
	Specific *hookSpecificOut `json:"hookSpecificOutput,omitempty"`
}

type hookSpecificOut struct {
	HookEventName     string `json:"hookEventName"`
	AdditionalContext string `json:"additionalContext"`
}

// checkHook reads a Claude Code PostToolUse event (Write/Edit) from in and,
// when the file written is a site file, checks it: problems block (the agent
// must fix them), warnings come back as context. Anything else, or a check that
// can't run, is a silent no-op, so the hook never gets in the way.
func checkHook(cfg config.Config, in io.Reader, out io.Writer) int {
	var ev struct {
		ToolInput struct {
			FilePath string `json:"file_path"`
		} `json:"tool_input"`
	}
	if json.NewDecoder(in).Decode(&ev) != nil {
		return 0
	}
	path := ev.ToolInput.FilePath
	if !strings.HasSuffix(path, ".yaml") && !strings.HasSuffix(path, ".yml") {
		return 0
	}
	data, err := os.ReadFile(path)
	if err != nil || !siteFileRe.Match(data) {
		return 0
	}

	reply := func(r hookResult) int {
		json.NewEncoder(out).Encode(r)
		return 0
	}
	// A file in the folder of sites is a site named after it.
	if inFolder(path, cfg.SitePath) {
		if _, err := site.Name(path); err != nil {
			return reply(hookResult{Decision: "block", Reason: "dlcars check: " + err.Error() + ". The server doesn't load it until it is renamed."})
		}
	}
	st, err := site.Parse(path, data)
	var errs *site.Errors
	if errors.As(err, &errs) {
		return reply(hookResult{Decision: "block", Reason: fmt.Sprintf(
			"dlcars check on %s:\n%s\nFix every problem; the server keeps serving the last good version until the file loads.",
			path, strings.Join(site.Format(path, "", errs.Problems), "\n"))})
	}
	if err != nil {
		return 0
	}
	warnings := append([]site.Problem(nil), st.Warnings...)
	if haConfigured(cfg) {
		warnings = append(warnings, entityWarnings(cfg, st)...)
	}
	if len(warnings) == 0 {
		return 0
	}
	return reply(hookResult{Specific: &hookSpecificOut{
		HookEventName: "PostToolUse",
		AdditionalContext: fmt.Sprintf("dlcars check on %s (loads, with warnings):\n%s\nA missing entity shows ----: use the suggested id, or ask the user.",
			path, strings.Join(site.Format(path, "warning: ", warnings), "\n")),
	}})
}

// entityWarnings checks a site's entities against Home Assistant's, if it
// answers in time.
func entityWarnings(cfg config.Config, st *site.Site) []site.Problem {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	snap, err := ha.Fetch(ctx, haURL(cfg), cfg.HAToken, false)
	if err != nil {
		return nil
	}
	states := map[string]string{}
	for _, s := range snap.States {
		states[s.EntityID] = s.State
	}
	return site.CheckEntities(st, states)
}

// inFolder reports whether file is directly in the folder of site files
// sites names.
func inFolder(file, sites string) bool {
	if !site.IsFolder(sites) {
		return false
	}
	f, err1 := filepath.Abs(filepath.Dir(file))
	d, err2 := filepath.Abs(sites)
	return err1 == nil && err2 == nil && f == d
}

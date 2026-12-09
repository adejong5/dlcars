package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/adejong5/dlcars/internal/config"
	"github.com/adejong5/dlcars/internal/ha"
	"github.com/adejong5/dlcars/internal/site"
)

// siteFileRe recognises a site file: the schema line, or top-level pages with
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
	st, err := site.Parse(path, data)
	var errs *site.Errors
	if errors.As(err, &errs) {
		return reply(hookResult{Decision: "block", Reason: fmt.Sprintf(
			"dlcars check on %s:\n%s\nFix every problem; the server keeps serving the last good version until the file loads.",
			path, strings.Join(site.Format(path, "", errs.Problems), "\n"))})
	}
	if err != nil || !haConfigured(cfg) {
		return 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	snap, err := ha.Fetch(ctx, haURL(cfg), cfg.HAToken, false)
	if err != nil {
		return 0
	}
	states := map[string]string{}
	for _, s := range snap.States {
		states[s.EntityID] = s.State
	}
	warnings := site.CheckEntities(st, states)
	if len(warnings) == 0 {
		return 0
	}
	return reply(hookResult{Specific: &hookSpecificOut{
		HookEventName: "PostToolUse",
		AdditionalContext: fmt.Sprintf("dlcars check on %s (loads; warnings against Home Assistant):\n%s\nA missing entity shows ----: use the suggested id, or ask the user.",
			path, strings.Join(site.Format(path, "warning: ", warnings), "\n")),
	}})
}

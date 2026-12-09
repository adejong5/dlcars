// Command cssgen validates that the served stylesheets stay old-browser
// compatible. Both lcars.compat.css (the look) and
// components.compat.css (the component layer) are maintained sources, hand-
// written in ~2017-approved CSS; this tool exits non-zero if a modern feature
// slips in.
//
// See decisions/0007 for why the compat stylesheets are the source.
//
// Baseline: ~2017 (CSS-grid era), reaching toward ~2015 (decisions/0001).
//
//	go run ./tools/cssgen
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// checked are the served stylesheets: every rule must satisfy the old-browser
// baseline.
const checked = "internal/render/static/*.css"

func main() {
	sheets, err := filepath.Glob(checked)
	if err != nil || len(sheets) == 0 {
		fmt.Fprintln(os.Stderr, "no stylesheets match", checked, err)
		os.Exit(1)
	}
	bad := false
	for _, src := range sheets {
		raw, err := os.ReadFile(src)
		if err != nil {
			fmt.Fprintln(os.Stderr, "read:", err)
			os.Exit(1)
		}
		if leftover := modernLeftovers(string(raw)); len(leftover) > 0 {
			fmt.Fprintf(os.Stderr, "%s: modern CSS not in the old-browser baseline: %s\n",
				src, strings.Join(leftover, ", "))
			bad = true
			continue
		}
		fmt.Println(src, " ok")
	}
	if bad {
		fmt.Fprintln(os.Stderr, "\nrewrite for ~2017 browsers: clamp/min/max -> @media breakpoints;")
		fmt.Fprintln(os.Stderr, ":has() -> restructure or class from the server; logical props ->")
		fmt.Fprintln(os.Stderr, "physical; flex gap -> child margins; grid gap -> grid-gap; text-box -> padding bias;")
		fmt.Fprintln(os.Stderr, "align-content on a block -> a flex column with justify-content;")
		fmt.Fprintln(os.Stderr, "rotate/scale/translate -> transform; aspect-ratio -> padding; fit-content ->")
		fmt.Fprintln(os.Stderr, "-moz-fit-content then fit-content; #rrggbbaa -> rgba(); :is/:where -> each selector")
		os.Exit(1)
	}
}

var (
	cssComment = regexp.MustCompile(`/\*[\s\S]*?\*/`)
	minMaxFn   = regexp.MustCompile(`(^|[^-A-Za-z])(min|max)\(`)
	insetProp  = regexp.MustCompile(`\binset[ \t]*:`)
	// gap/row-gap/column-gap: flex containers need margin fallbacks and grid
	// containers the grid-gap spelling on old engines. The prefix class
	// excludes grid-gap / grid-row-gap / grid-column-gap.
	gapProp = regexp.MustCompile(`(^|[;{\s])(gap|row-gap|column-gap)[ \t]*:`)
	// A rule's selector and declarations, innermost blocks only.
	ruleBlock = regexp.MustCompile(`([^{}]*)\{([^{}]*)\}`)
	// align-content applies to block containers only since 2024: an old
	// browser ignores it unless the same rule makes a flex or grid container.
	alignContent = regexp.MustCompile(`(^|[;{\s])align-content[ \t]*:`)
	flexOrGrid   = regexp.MustCompile(`display[ \t]*:[ \t]*(inline-)?(flex|grid)\b`)
	// The single transform properties (Chrome 104, Safari 14.1) and
	// aspect-ratio (Chrome 88, Safari 15): transform and padding do the same.
	newProp = regexp.MustCompile(`(^|[;{\s])(rotate|scale|translate|aspect-ratio)[ \t]*:`)
	// fit-content needs its -moz- spelling before it for Firefox before 94.
	fitContent    = regexp.MustCompile(`:[ \t]*fit-content\b`)
	mozFitContent = regexp.MustCompile(`:[ \t]*-moz-fit-content\b`)
	// #rgba and #rrggbbaa colours (Chrome 62): rgba() says the same.
	hexAlpha = regexp.MustCompile(`#([0-9a-fA-F]{8}|[0-9a-fA-F]{4})\b`)
)

// modernLeftovers scans comment-stripped CSS for features newer than the
// ~2017 baseline and returns what it found.
func modernLeftovers(css string) []string {
	bare := cssComment.ReplaceAllString(css, "")
	var found []string
	for _, probe := range []string{"text-box:", ":has(", "clamp(",
		"margin-block", "margin-inline", "padding-block", "padding-inline",
		"border-block", "border-inline", "block-size", "inline-size",
		":is(", ":where(", ":focus-visible", "@container", "@layer"} {
		if strings.Contains(bare, probe) {
			found = append(found, probe)
		}
	}
	if m := minMaxFn.FindStringSubmatch(bare); m != nil {
		found = append(found, m[2]+"(")
	}
	if insetProp.MatchString(bare) {
		found = append(found, "inset:")
	}
	if m := gapProp.FindStringSubmatch(bare); m != nil {
		found = append(found, m[2]+":")
	}
	if m := newProp.FindStringSubmatch(bare); m != nil {
		found = append(found, m[2]+":")
	}
	var aligned, fitted, alpha bool
	for _, m := range ruleBlock.FindAllStringSubmatch(bare, -1) {
		sel := strings.TrimSpace(m[1])
		if !aligned && alignContent.MatchString(m[2]) && !flexOrGrid.MatchString(m[2]) {
			found = append(found, "align-content without display: flex or grid in "+sel)
			aligned = true
		}
		if !fitted && fitContent.MatchString(m[2]) && !mozFitContent.MatchString(m[2]) {
			found = append(found, "fit-content without -moz-fit-content in "+sel)
			fitted = true
		}
		if !alpha && hexAlpha.MatchString(m[2]) {
			found = append(found, "colour with alpha in hex in "+sel)
			alpha = true
		}
	}
	return found
}

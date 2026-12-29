package spec

import (
	"bytes"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Docs are the pages with generated regions about the spec, from the
// repository root. Each region is
//
//	<!-- generated: spec-site -->
//	…
//	<!-- end generated -->
//
// as in the site file reference's pages.
var Docs = []string{"docs/design/spec-check.md", "docs/design/lcars.md"}

// checkPage is where the generated tables are, for the statement's links.
const checkPage = "docs/design/spec-check.md"

// warningsDoc documents dlcars check's design warnings.
const warningsDoc = "docs/site-file/README.md#design-warnings"

// issueURL is where an issue number in conformance.yaml points.
const issueURL = "https://github.com/adejong5/dlcars/issues/"

// A Generator writes the spec's regions from the vendored index and
// checklist and the mapping, reading the docs it links to for their titles.
type Generator struct {
	Repo    string
	Index   *Index
	Checks  []Check
	Mapping Mapping
}

// NewGenerator loads what the regions are made from, under repo.
func NewGenerator(repo string) (*Generator, error) {
	x, err := LoadIndex(repo)
	if err != nil {
		return nil, err
	}
	checks, err := LoadConformance(repo)
	if err != nil {
		return nil, err
	}
	m, err := LoadMapping()
	if err != nil {
		return nil, err
	}
	if ps := m.Check(x); len(ps) > 0 {
		return nil, fmt.Errorf("conformance.yaml:\n  %s", strings.Join(ps, "\n  "))
	}
	return &Generator{Repo: repo, Index: x, Checks: checks, Mapping: m}, nil
}

// WriteDocs regenerates the regions in Docs, calling write for each file
// whose content differs, and returns those paths. With a write that only
// records, it reports what is stale.
func WriteDocs(repo string, write func(path string, data []byte) error) ([]string, error) {
	g, err := NewGenerator(repo)
	if err != nil {
		return nil, err
	}
	var changed []string
	for _, p := range Docs {
		full := filepath.Join(repo, p)
		old, err := os.ReadFile(full)
		if err != nil {
			return changed, err
		}
		doc, err := g.Update(p, string(old))
		if err != nil {
			return changed, fmt.Errorf("%s: %w", p, err)
		}
		if bytes.Equal(old, []byte(doc)) {
			continue
		}
		if err := write(full, []byte(doc)); err != nil {
			return changed, err
		}
		changed = append(changed, p)
	}
	return changed, nil
}

// Update replaces each generated region's body in doc, the file at file.
func (g *Generator) Update(file, doc string) (string, error) {
	const open, end = "<!-- generated: ", "<!-- end generated -->"
	var out strings.Builder
	rest := doc
	for {
		i := strings.Index(rest, open)
		if i < 0 {
			out.WriteString(rest)
			return out.String(), nil
		}
		nl := strings.IndexByte(rest[i:], '\n')
		if nl < 0 {
			return "", fmt.Errorf("unterminated generated marker")
		}
		header := rest[i : i+nl+1]
		name := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(header), open)), "-->"))
		body, err := g.region(file, name)
		if err != nil {
			return "", err
		}
		j := strings.Index(rest[i+nl+1:], end)
		if j < 0 {
			return "", fmt.Errorf("generated region %q has no %q", name, end)
		}
		out.WriteString(rest[:i])
		out.WriteString(header)
		out.WriteString(body)
		rest = rest[i+nl+1+j:]
	}
}

func (g *Generator) region(file, name string) (string, error) {
	switch name {
	case "spec-statement":
		return g.statement(file), nil
	case "spec-site":
		return g.siteTables(file)
	case "spec-server":
		return g.serverTable(file)
	case "spec-breaks":
		return g.breaksTables(file)
	case "spec-pages":
		return g.pages()
	}
	return "", fmt.Errorf("unknown generated region %q", name)
}

// Statement is the conformance statement, in the spec's "Saying so" form,
// as plain text.
func (g *Generator) Statement() string {
	s := fmt.Sprintf("Duotronic LCARS follows lcars-spec, Console level, as of %s (%s). Classic look, in each of its themes.",
		longDate(g.Index.Date), g.Index.ShortCommit())
	if ex := g.Mapping.Excepted(g.Index); len(ex) > 0 {
		s += " Except " + andList(ex) + "."
	}
	return s
}

func (g *Generator) statement(file string) string {
	x := g.Index
	ex := g.Mapping.Excepted(x)
	var b strings.Builder
	fmt.Fprintf(&b, "> **Duotronic LCARS follows [lcars-spec](%s), Console level, as of %s ([`%s`](%s)). Classic look, in each of its themes.",
		x.Source, longDate(x.Date), x.ShortCommit(), x.Source+"/tree/"+x.Commit)
	if len(ex) > 0 {
		fmt.Fprintf(&b, " Except %s.", andList(ex))
	}
	b.WriteString("**\n>\n")
	fmt.Fprintf(&b, "> [What it doesn't meet](%s) says why; [what the site file decides](%s) is up to each dashboard.\n",
		relLink(file, checkPage+"#what-it-doesnt-meet"), relLink(file, checkPage+"#what-the-site-file-decides"))
	return b.String()
}

// specPages are the spec's chapters on the design language, for
// docs/design/lcars.md.
var specPages = []struct{ page, title, what string }{
	{"spec/principles.md", "Principles", "what makes a screen LCARS: the black background, the elbows, flat color, condensed capitals"},
	{"spec/color.md", "Color", "the roles a theme fills, states, levels, contrast and the five alerts"},
	{"spec/typography.md", "Typography", "the typeface, text sizes, numbers and long labels"},
	{"spec/motion.md", "Motion", "blink, strobe and pulse, flashing limits, presses and the calmer form"},
	{"spec/layouts/README.md", "Layouts", "regions, the sidebar and the layouts a screen starts from"},
	{"spec/components/README.md", "Components", "the parts of a screen, and the rules for every control"},
	{"spec/conformance.md", "Conformance", "the checklist of musts, and how a design says it follows the spec"},
}

// pages lists specPages, each of which the pin must still have: a page of
// its rules, or the checklist.
func (g *Generator) pages() (string, error) {
	have := map[string]bool{"spec/conformance.md": true}
	for _, r := range g.Index.Rules {
		have[r.Page] = true
	}
	var b strings.Builder
	b.WriteString("\n")
	for _, p := range specPages {
		if !have[p.page] {
			return "", fmt.Errorf("the pinned spec has no rules in %s", p.page)
		}
		fmt.Fprintf(&b, "- [%s](%s): %s.\n", p.title, g.Index.PageURL(p.page), p.what)
	}
	b.WriteString("\n")
	return b.String(), nil
}

func (g *Generator) siteTables(file string) (string, error) {
	checkText := map[string][]string{}
	for _, c := range g.Checks {
		for _, id := range c.Rules {
			checkText[id] = append(checkText[id], c.Text)
		}
	}
	var b strings.Builder
	for _, strength := range []string{"must", "should", "may"} {
		var rows []string
		for _, r := range g.Index.Rules {
			e := g.Mapping[r.ID]
			// A rule the server breaks may still have a site file's part.
			siteSide := e.Kept == Site || e.Kept == Both || e.Kept == Breaks && len(e.Settings) > 0
			if r.Strength != strength || !siteSide {
				continue
			}
			cell, err := g.siteCell(file, r.ID, e)
			if err != nil {
				return "", err
			}
			if strength == "must" {
				rows = append(rows, fmt.Sprintf("| %s | %s | %s |", esc(strings.Join(checkText[r.ID], "; ")), g.ruleLink(r, false), cell))
			} else {
				rows = append(rows, fmt.Sprintf("| %s | %s |", g.ruleLink(r, true), cell))
			}
		}
		if len(rows) == 0 {
			continue
		}
		switch strength {
		case "must":
			b.WriteString("\n### Must\n\nThe spec's own check, from its [conformance checklist](" + g.Index.PageURL("spec/conformance.md") + "), for each *must* a site file decides.\n\n")
			b.WriteString("| Check | Rule | In the site file |\n|---|---|---|\n")
		case "should":
			b.WriteString("\n### Should\n\nMiss one only for a reason.\n\n| Rule | In the site file |\n|---|---|\n")
		default:
			b.WriteString("\n### May\n\n| Rule | In the site file |\n|---|---|\n")
		}
		b.WriteString(strings.Join(rows, "\n") + "\n")
	}
	b.WriteString("\n")
	return b.String(), nil
}

func (g *Generator) siteCell(file, id string, e Entry) (string, error) {
	parts := []string{esc(e.How)}
	if e.Partly != "" && e.Kept == Both {
		parts = append(parts, "*Not met:* "+esc(e.Partly))
	}
	if e.Unsure != "" {
		parts = append(parts, "*Not verified:* "+esc(e.Unsure))
	}
	if len(e.Settings) > 0 {
		s := make([]string, len(e.Settings))
		for i, x := range e.Settings {
			s[i] = "`" + x + "`"
		}
		parts = append(parts, "Settings: "+strings.Join(s, ", ")+".")
	}
	var links []string
	for _, d := range e.Docs {
		title, err := g.docTitle(d)
		if err != nil {
			return "", fmt.Errorf("%s: %w", id, err)
		}
		links = append(links, "["+title+"]("+relLink(file, d)+")")
	}
	if e.Warns {
		if _, err := g.docTitle(warningsDoc); err != nil {
			return "", err
		}
		links = append(links, "[`dlcars check` warns]("+relLink(file, warningsDoc)+")")
	}
	if len(links) > 0 {
		parts = append(parts, strings.Join(links, " · "))
	}
	return strings.Join(parts, " "), nil
}

func (g *Generator) serverTable(file string) (string, error) {
	var b strings.Builder
	b.WriteString("\n| Rule | | How | Proof |\n|---|---|---|---|\n")
	for _, r := range g.Index.Rules {
		e := g.Mapping[r.ID]
		if e.Kept != Server {
			continue
		}
		how := esc(e.How)
		if e.Partly != "" {
			how += " *Not met:* " + esc(e.Partly)
		}
		proof := "no test"
		if pkg, name, ok := strings.Cut(e.Test, ":"); ok {
			proof = "`" + name + "` (`" + pkg + "`)"
		}
		if e.Unsure != "" {
			proof += "; *not verified:* " + esc(e.Unsure)
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", g.ruleLink(r, true), r.Strength, how, proof)
	}
	b.WriteString("\n")
	return b.String(), nil
}

func (g *Generator) breaksTables(file string) (string, error) {
	var b, na strings.Builder
	b.WriteString("\n| Rule | | Why |\n|---|---|---|\n")
	for _, r := range g.Index.Rules {
		e := g.Mapping[r.ID]
		why := ""
		switch {
		case e.Kept == Breaks:
			why = esc(e.How)
		case e.Partly != "":
			why = "In part: " + esc(e.Partly)
		case e.Kept == NA:
			why = esc(e.How)
			if e.Unsure != "" {
				why += " *Not verified:* " + esc(e.Unsure)
			}
			fmt.Fprintf(&na, "| %s | %s |\n", g.ruleLink(r, true), why)
			continue
		default:
			continue
		}
		if e.Unsure != "" {
			why += " *Not verified:* " + esc(e.Unsure)
		}
		if e.Issue != 0 {
			why += fmt.Sprintf(" ([#%d](%s%d))", e.Issue, issueURL, e.Issue)
		}
		fmt.Fprintf(&b, "| %s | %s | %s |\n", g.ruleLink(r, true), r.Strength, why)
	}
	if na.Len() > 0 {
		b.WriteString("\nThese don't apply to a dashboard Duotronic LCARS draws:\n\n| Rule | Why |\n|---|---|\n")
		b.WriteString(na.String())
	}
	b.WriteString("\n")
	return b.String(), nil
}

// ruleLink is a rule's id, linked to it at the pinned commit, and with
// title its title.
func (g *Generator) ruleLink(r Rule, title bool) string {
	s := "[**" + r.ID + "**](" + g.Index.URL(r) + ")"
	if title {
		s += " " + esc(r.Title)
	}
	return s
}

var h1Re = regexp.MustCompile(`(?m)^# (.+?)\s*$`)

// docTitle is the title a docs link shows: the heading its anchor names,
// or the page's title. It fails for a page or an anchor that doesn't exist.
func (g *Generator) docTitle(target string) (string, error) {
	file, frag, _ := strings.Cut(target, "#")
	data, err := os.ReadFile(filepath.Join(g.Repo, filepath.FromSlash(file)))
	if err != nil {
		return "", fmt.Errorf("docs link %s: %w", target, err)
	}
	if frag == "" {
		if m := h1Re.FindSubmatch(data); m != nil {
			return string(m[1]), nil
		}
		return strings.TrimSuffix(path.Base(file), ".md"), nil
	}
	seen := map[string]int{}
	fence := false
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fence = !fence
			continue
		}
		if fence {
			continue
		}
		if m := headingRe.FindStringSubmatch(line); m != nil {
			text := strings.TrimSpace(strings.Trim(m[2], "#"))
			if uniqueSlug(seen, text) == frag {
				return mdLinkStrip.ReplaceAllString(text, "$1"), nil
			}
		}
	}
	return "", fmt.Errorf("docs link %s: no heading has that anchor", target)
}

func esc(s string) string { return strings.ReplaceAll(strings.TrimSpace(s), "|", `\|`) }

func longDate(d string) string {
	t, err := time.Parse("2006-01-02", d)
	if err != nil {
		return d
	}
	return t.Format("2 January 2006")
}

func andList(ss []string) string {
	switch len(ss) {
	case 0:
		return ""
	case 1:
		return ss[0]
	}
	return strings.Join(ss[:len(ss)-1], ", ") + " and " + ss[len(ss)-1]
}

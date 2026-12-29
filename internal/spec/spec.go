// Package spec is Duotronic LCARS's side of the LCARS specification
// (https://github.com/adejong5/lcars-spec): the rules index and the
// conformance checklist vendored from a pinned commit of the spec, in
// third_party/lcars-spec/, and the mapping of every rule to how Duotronic
// LCARS meets it (conformance.yaml). The rules' words stay the spec's: this
// package reads them, and never restates them.
//
// tools/specsync moves the pin and rewrites the vendored files; tools/sitedocs
// generates the conformance pages from them. Neither the server nor the tests
// read the spec from the network.
package spec

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// Vendored is where the spec's files are vendored, from the repository root.
const Vendored = "third_party/lcars-spec"

// Repo is the spec's repository, for links and for tools/specsync.
const Repo = "https://github.com/adejong5/lcars-spec"

// A Rule is one numbered rule of the spec, as the rules index lists it.
type Rule struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// Page is the rule's file in the spec (spec/color.md).
	Page string `json:"page"`
	// Anchor is GitHub's heading anchor for the rule: its own heading's,
	// or for a rule written as a paragraph, the section's it is in.
	Anchor string `json:"anchor,omitempty"`
	// Strength is must, should or may.
	Strength string `json:"strength"`
	// Level is the conformance level whose checklist cites a must: look
	// or console; empty for a should or a may.
	Level string `json:"level,omitempty"`
	// Standing is the spec's standing for the rule (Adopted).
	Standing string `json:"standing,omitempty"`
}

// An Index is the spec's rules at one commit.
type Index struct {
	Source string `json:"source"`
	Commit string `json:"commit"`
	// Date is the commit's date, YYYY-MM-DD (UTC).
	Date  string `json:"date"`
	Rules []Rule `json:"rules"`
}

// Rule returns the rule with the id, if the index has it.
func (x *Index) Rule(id string) (Rule, bool) {
	for _, r := range x.Rules {
		if r.ID == id {
			return r, true
		}
	}
	return Rule{}, false
}

// URL is the rule's address in the spec at the pinned commit, which never
// changes, so a link to it never breaks and shows the words that were
// mapped.
func (x *Index) URL(r Rule) string {
	u := x.Source + "/blob/" + x.Commit + "/" + r.Page
	if r.Anchor != "" {
		u += "#" + r.Anchor
	}
	return u
}

// PageURL is a file of the spec's address at the pinned commit.
func (x *Index) PageURL(page string) string {
	return x.Source + "/blob/" + x.Commit + "/" + page
}

// ShortCommit is the commit's first seven characters.
func (x *Index) ShortCommit() string {
	if len(x.Commit) > 7 {
		return x.Commit[:7]
	}
	return x.Commit
}

// LoadIndex reads the vendored rules index under repo.
func LoadIndex(repo string) (*Index, error) {
	data, err := os.ReadFile(filepath.Join(repo, Vendored, "rules.json"))
	if err != nil {
		return nil, err
	}
	var x Index
	if err := json.Unmarshal(data, &x); err != nil {
		return nil, fmt.Errorf("rules.json: %w", err)
	}
	return &x, nil
}

// LoadConformance reads and parses the vendored conformance checklist.
func LoadConformance(repo string) ([]Check, error) {
	data, err := os.ReadFile(filepath.Join(repo, Vendored, "conformance.md"))
	if err != nil {
		return nil, err
	}
	return ParseConformance(string(data))
}

// JSON is the index as vendored: indented, ending in a newline.
func (x *Index) JSON() []byte {
	data, err := json.MarshalIndent(x, "", "  ")
	if err != nil {
		panic(err)
	}
	return append(data, '\n')
}

// A Check is one line of the conformance checklist.
type Check struct {
	Level string // look or console
	Group string // the heading it is under (Shape, Pressing)
	Text  string // the check, as the spec words it
	Rules []string
}

var (
	checkRowRe = regexp.MustCompile(`^\|\s*☐\s*\|\s*(.+?)\s*\|\s*(.+?)\s*\|\s*$`)
	idLinkRe   = regexp.MustCompile(`\[([A-Z]+[0-9]+)\]\(([^)]*)\)`)
)

// ParseConformance reads the checklist of conformance.md: the rows of the
// tables under its "Look" and "Console" headings, each a check and the
// rules it cites. Those rules are the spec's musts; the "After the checks"
// list, which names shoulds, is not part of it.
func ParseConformance(text string) ([]Check, error) {
	var checks []Check
	level, group := "", ""
	for _, line := range strings.Split(text, "\n") {
		switch {
		case strings.HasPrefix(line, "## "):
			level, group = "", ""
			switch strings.TrimSpace(line[3:]) {
			case "Look":
				level = "look"
			case "Console":
				level = "console"
			}
		case strings.HasPrefix(line, "### "):
			group = strings.TrimSpace(line[4:])
		case level != "":
			m := checkRowRe.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			c := Check{Level: level, Group: group, Text: m[1]}
			for _, l := range idLinkRe.FindAllStringSubmatch(m[2], -1) {
				c.Rules = append(c.Rules, l[1])
			}
			if len(c.Rules) == 0 {
				return nil, fmt.Errorf("conformance.md: check %q cites no rule", c.Text)
			}
			checks = append(checks, c)
		}
	}
	if len(checks) == 0 {
		return nil, fmt.Errorf("conformance.md: no checks under Look or Console")
	}
	return checks, nil
}

var (
	headRuleRe  = regexp.MustCompile(`^(#{2,6}) ([A-Z]+[0-9]+)\. (.+?)\s*$`)
	paraRuleRe  = regexp.MustCompile(`^\*\*([A-Z]+[0-9]+)\.\*\* (.*)$`)
	headingRe   = regexp.MustCompile(`^(#{1,6}) (.+?)\s*$`)
	fieldRe     = regexp.MustCompile(`^- \*\*[A-Z][a-z]*( [a-z]+)*:\*\*`)
	standingRe  = regexp.MustCompile(`^- \*\*Standing:\*\* ([A-Za-z]+)`)
	modalRe     = regexp.MustCompile(`\b(must|should|may)\b`)
	idRe        = regexp.MustCompile(`^([A-Z]+)([0-9]+)$`)
	mdLinkStrip = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
)

// Extract builds the rules index from a checkout of the spec at dir. A rule
// is a heading "### N2. Title", or a paragraph that starts "**B5.**" (its
// title is then the heading of the section it is in). Its strength is must
// when the conformance checklist cites it; otherwise the strongest of must,
// should and may in the rule's statement, the text before its "Why"; a rule
// whose statement has none of them (a table, a definition) is a should.
// The notes say where the checklist and a statement's words disagree: a
// rule the checklist cites whose statement has no must (a "no reading may"
// forbids, so this is worth a look, not an error), or one whose statement
// says must that the checklist doesn't cite.
func Extract(dir, commit, date string) (x *Index, notes []string, err error) {
	text, err := os.ReadFile(filepath.Join(dir, "spec", "conformance.md"))
	if err != nil {
		return nil, nil, err
	}
	checks, err := ParseConformance(string(text))
	if err != nil {
		return nil, nil, err
	}
	cited := map[string]string{} // id → level
	for _, c := range checks {
		for _, id := range c.Rules {
			if _, ok := cited[id]; !ok {
				cited[id] = c.Level
			}
		}
	}
	var pages []string
	err = filepath.WalkDir(filepath.Join(dir, "spec"), func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(p, ".md") {
			rel, _ := filepath.Rel(dir, p)
			pages = append(pages, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	sort.Strings(pages)
	x = &Index{Source: Repo, Commit: commit, Date: date}
	seen := map[string]string{}
	for _, page := range pages {
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(page)))
		if err != nil {
			return nil, nil, err
		}
		rules, statements := parsePage(page, string(data))
		for i, r := range rules {
			if other, dup := seen[r.ID]; dup {
				return nil, nil, fmt.Errorf("rule %s is in both %s and %s", r.ID, other, page)
			}
			seen[r.ID] = page
			says := strongest(statements[i])
			if level, ok := cited[r.ID]; ok {
				r.Strength, r.Level = "must", level
				if says != "must" {
					notes = append(notes, fmt.Sprintf("%s is in the conformance checklist, but its statement's strongest word is %q", r.ID, or(says, "none")))
				}
			} else {
				r.Strength = or(says, "should")
				switch says {
				case "must":
					notes = append(notes, fmt.Sprintf("%s says must, but the conformance checklist doesn't cite it", r.ID))
				case "":
					notes = append(notes, fmt.Sprintf("%s says none of must, should or may: taken as a should", r.ID))
				}
			}
			x.Rules = append(x.Rules, r)
		}
	}
	for id := range cited {
		if _, ok := seen[id]; !ok {
			return nil, nil, fmt.Errorf("the conformance checklist cites %s, which no page has", id)
		}
	}
	sort.Strings(notes)
	SortRules(x.Rules)
	return x, notes, nil
}

func or(s, dflt string) string {
	if s == "" {
		return dflt
	}
	return s
}

// parsePage finds a page's rules and each one's statement: its text up to
// its first "- **" line (Why, From, Standing) or the next heading.
func parsePage(page, text string) ([]Rule, []string) {
	var rules []Rule
	var statements []string
	section := "" // the heading a paragraph rule is under
	slugs := map[string]int{}
	cur, reading := -1, false
	for _, line := range strings.Split(text, "\n") {
		if m := headRuleRe.FindStringSubmatch(line); m != nil {
			rules = append(rules, Rule{ID: m[2], Title: m[3], Page: page, Anchor: uniqueSlug(slugs, m[2]+". "+m[3])})
			statements = append(statements, "")
			cur, reading = len(rules)-1, true
			continue
		}
		if m := headingRe.FindStringSubmatch(line); m != nil {
			section = m[2]
			uniqueSlug(slugs, section)
			cur, reading = -1, false
			continue
		}
		if m := paraRuleRe.FindStringSubmatch(line); m != nil {
			anchor := ""
			if section != "" {
				anchor = Slug(section)
				if n := slugs[anchor]; n > 1 {
					anchor += "-" + strconv.Itoa(n-1)
				}
			}
			rules = append(rules, Rule{ID: m[1], Title: section, Page: page, Anchor: anchor})
			statements = append(statements, m[2]+"\n")
			cur, reading = len(rules)-1, true
			continue
		}
		if cur < 0 {
			continue
		}
		if m := standingRe.FindStringSubmatch(line); m != nil {
			rules[cur].Standing = m[1]
		}
		if fieldRe.MatchString(line) {
			reading = false
		}
		if reading {
			statements[cur] += line + "\n"
		}
	}
	return rules, statements
}

// strongest is the strongest of must, should and may in a rule's
// statement, its links' targets left out; empty if it has none.
func strongest(stmt string) string {
	stmt = mdLinkStrip.ReplaceAllString(stmt, "$1")
	best := ""
	for _, m := range modalRe.FindAllString(stmt, -1) {
		switch {
		case m == "must":
			return "must"
		case m == "should":
			best = "should"
		case best == "":
			best = "may"
		}
	}
	return best
}

// SortRules sorts rules by their id's letters, then its number.
func SortRules(rs []Rule) {
	sort.Slice(rs, func(i, j int) bool { return Less(rs[i].ID, rs[j].ID) })
}

// Less orders rule ids by their letters, then their number (C2 before C10).
func Less(a, b string) bool {
	ma, mb := idRe.FindStringSubmatch(a), idRe.FindStringSubmatch(b)
	if ma == nil || mb == nil {
		return a < b
	}
	if ma[1] != mb[1] {
		return ma[1] < mb[1]
	}
	na, _ := strconv.Atoi(ma[2])
	nb, _ := strconv.Atoi(mb[2])
	return na < nb
}

// Slug is GitHub's anchor for a heading: lower case, with everything but
// letters, digits, spaces, hyphens and underscores dropped, and spaces made
// hyphens.
func Slug(heading string) string {
	heading = mdLinkStrip.ReplaceAllString(heading, "$1")
	var b strings.Builder
	for _, r := range strings.ToLower(heading) {
		switch {
		case r == ' ':
			b.WriteByte('-')
		case r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		}
	}
	return b.String()
}

// uniqueSlug is a heading's anchor on a page whose earlier headings'
// anchors are counted in seen: a repeated one gets -1, -2 and so on.
func uniqueSlug(seen map[string]int, heading string) string {
	s := Slug(heading)
	n := seen[s]
	seen[s] = n + 1
	if n > 0 {
		return s + "-" + strconv.Itoa(n)
	}
	return s
}

// Anchors lists a Markdown file's heading anchors, as GitHub makes them.
func Anchors(markdown string) map[string]bool {
	seen := map[string]int{}
	out := map[string]bool{}
	fence := false
	for _, line := range strings.Split(markdown, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fence = !fence
			continue
		}
		if fence {
			continue
		}
		if m := headingRe.FindStringSubmatch(line); m != nil {
			out[uniqueSlug(seen, strings.TrimSpace(strings.Trim(m[2], "#")))] = true
		}
	}
	return out
}

// relLink is target (a path from the repository root, maybe with an
// anchor) as a link from the file from.
func relLink(from, target string) string {
	file, frag, _ := strings.Cut(target, "#")
	f := strings.Split(path.Dir(from), "/")
	t := strings.Split(file, "/")
	i := 0
	for i < len(f) && i < len(t)-1 && f[i] == t[i] {
		i++
	}
	rel := strings.Repeat("../", len(f)-i) + strings.Join(t[i:], "/")
	if frag != "" {
		rel += "#" + frag
	}
	return rel
}

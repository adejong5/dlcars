package spec

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const repo = "../.."

// Every rule of the pinned spec is mapped, and nothing else: after moving
// the pin (tools/specsync), each new rule is a decision to write down in
// conformance.yaml.
func TestMappingComplete(t *testing.T) {
	x, err := LoadIndex(repo)
	if err != nil {
		t.Fatal(err)
	}
	m, err := LoadMapping()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range m.Check(x) {
		t.Error(p)
	}
}

// Each test the mapping names as proof exists in its package.
func TestMappingTestsExist(t *testing.T) {
	m, err := LoadMapping()
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range m.IDs() {
		e := m[id]
		if e.Test == "" || e.Test == "none" {
			continue
		}
		pkg, name, ok := strings.Cut(e.Test, ":")
		if !ok {
			t.Errorf("%s: test %q isn't package:TestName", id, e.Test)
			continue
		}
		files, _ := filepath.Glob(filepath.Join(repo, filepath.FromSlash(pkg), "*_test.go"))
		re := regexp.MustCompile(`(?m)^func ` + regexp.QuoteMeta(name) + `\(t \*testing\.T\)`)
		found := false
		for _, f := range files {
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			found = found || re.Match(data)
		}
		if !found {
			t.Errorf("%s: no %s in %s", id, name, pkg)
		}
	}
}

// The generated regions are current: run go run ./tools/sitedocs. Making
// them also fails for a docs link whose page or heading doesn't exist.
func TestDocsCurrent(t *testing.T) {
	stale, err := WriteDocs(repo, func(string, []byte) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if len(stale) > 0 {
		t.Fatalf("out of date: %s\nrun: go run ./tools/sitedocs", strings.Join(stale, ", "))
	}
}

// The vendored index and checklist agree: every check's rules are musts of
// the index, at the level the checklist puts them.
func TestVendoredAgree(t *testing.T) {
	x, err := LoadIndex(repo)
	if err != nil {
		t.Fatal(err)
	}
	checks, err := LoadConformance(repo)
	if err != nil {
		t.Fatal(err)
	}
	cited := map[string]bool{}
	for _, c := range checks {
		for _, id := range c.Rules {
			cited[id] = true
			r, ok := x.Rule(id)
			if !ok || r.Strength != "must" {
				t.Errorf("checklist cites %s: %+v", id, r)
			}
		}
	}
	for _, r := range x.Rules {
		if r.Strength == "must" && !cited[r.ID] {
			t.Errorf("%s is a must the checklist doesn't cite", r.ID)
		}
	}
	if len(x.Commit) != 40 || x.Date == "" {
		t.Errorf("pin: commit %q, date %q", x.Commit, x.Date)
	}
}

func TestExtract(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("spec/conformance.md", `# Conformance

## Look

### Color

| | Check | Rule |
|---|---|---|
| ☐ | Colors are flat | [Q1](q.md#q1-colors-are-flat), [Q4](q.md#size) |

## Console

| | Check | Rule |
|---|---|---|
| ☐ | It moves calmly | [Q3](q.md#q3-calm) |

## After the checks

- Few accents ([Q2](q.md#q2-few-accents-46)).
`)
	write("spec/q.md", `# Q

### Q1. Colors are flat

A part must be flat, and may be round.

- **From cool to hot,** a list in the statement.
- **Why:** it reads.
- **Standing:** Adopted.

### Q2. Few accents, 4.6

A screen should have few. It may have more.

- **Why:** x. It must not.
- **Standing:** Proposed.

### Q3. Calm

No reading may move alone.

## Rules

### Size

**Q4.** A part must be large. See [Q2](#q2), which should be read.

- **Standing:** Adopted.

### Q5. A table

| a | b |
`)
	x, notes, err := Extract(dir, strings.Repeat("a", 40), "2026-12-29")
	if err != nil {
		t.Fatal(err)
	}
	want := []Rule{
		{ID: "Q1", Title: "Colors are flat", Page: "spec/q.md", Anchor: "q1-colors-are-flat", Strength: "must", Level: "look", Standing: "Adopted"},
		{ID: "Q2", Title: "Few accents, 4.6", Page: "spec/q.md", Anchor: "q2-few-accents-46", Strength: "should", Standing: "Proposed"},
		{ID: "Q3", Title: "Calm", Page: "spec/q.md", Anchor: "q3-calm", Strength: "must", Level: "console"},
		{ID: "Q4", Title: "Size", Page: "spec/q.md", Anchor: "size", Strength: "must", Level: "look", Standing: "Adopted"},
		{ID: "Q5", Title: "A table", Page: "spec/q.md", Anchor: "q5-a-table", Strength: "should"},
	}
	if len(x.Rules) != len(want) {
		t.Fatalf("rules: %+v", x.Rules)
	}
	for i, r := range x.Rules {
		if r != want[i] {
			t.Errorf("rule %d: %+v, want %+v", i, r, want[i])
		}
	}
	if strings.Join(notes, "\n") != `Q3 is in the conformance checklist, but its statement's strongest word is "may"`+"\n"+
		`Q5 says none of must, should or may: taken as a should` {
		t.Errorf("notes: %q", notes)
	}
}

func TestSlug(t *testing.T) {
	for in, want := range map[string]string{
		"C8. Usable controls have a contrast of at least 4.5 to 1": "c8-usable-controls-have-a-contrast-of-at-least-45-to-1",
		"What it doesn't meet":                        "what-it-doesnt-meet",
		"Free ends are round, joined ends are square": "free-ends-are-round-joined-ends-are-square",
		"`dlcars check` warns":                        "dlcars-check-warns",
	} {
		if got := Slug(in); got != want {
			t.Errorf("Slug(%q) = %q, want %q", in, got, want)
		}
	}
}

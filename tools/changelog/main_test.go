package main

import (
	"strings"
	"testing"
)

// TestCurrent fails when the apps' changelogs are stale: run
// go run ./tools/changelog.
func TestCurrent(t *testing.T) {
	stale, err := sync("../..", func(string, []byte) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if len(stale) > 0 {
		t.Fatalf("out of date: %s\nrun: go run ./tools/changelog", strings.Join(stale, ", "))
	}
}

const sample = `# Changelog

Intro.

## Unreleased

### Fixed
- C

## 1.1.0

_2027-02-01_

### What's new
- B

## 1.0.0

_2027-01-01_

- A

---

Older releases: elsewhere.
`

func TestApp(t *testing.T) {
	c, err := parse(sample)
	if err != nil {
		t.Fatal(err)
	}
	stable := "# Changelog\n\n## 1.1.0\n\n_2027-02-01_\n\n### What's new\n- B\n\n## 1.0.0\n\n_2027-01-01_\n\n- A\n\nOlder releases: elsewhere.\n"
	if got := c.app(""); got != stable {
		t.Errorf("stable app:\n%s", got)
	}
	if got := c.app("1.1.0"); got != stable {
		t.Errorf("beta app on a release:\n%s", got)
	}
	want := "# Changelog\n\n## 1.2.0-beta.1\n\n### Fixed\n- C\n\n## 1.1.0" + strings.TrimPrefix(stable, "# Changelog\n\n## 1.1.0")
	if got := c.app("1.2.0-beta.1"); got != want {
		t.Errorf("beta app on a beta:\n%s", got)
	}
}

func TestParseRefuses(t *testing.T) {
	for name, src := range map[string]string{
		"v prefix":           "## v1.0.0\n\n_2027-01-01_\n",
		"brackets":           "## [1.0.0]\n\n_2027-01-01_\n",
		"date in heading":    "## 1.0.0 (2027-01-01)\n\n_2027-01-01_\n",
		"a beta":             "## 1.0.0-beta.1\n\n_2027-01-01_\n",
		"no date":            "## 1.0.0\n\n- A\n",
		"unreleased not top": "## 1.0.0\n\n_2027-01-01_\n\n## Unreleased\n",
	} {
		if _, err := parse("# Changelog\n\n" + src); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

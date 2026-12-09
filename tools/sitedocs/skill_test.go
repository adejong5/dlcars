package main

import (
	"strings"
	"testing"
)

// TestSkillCurrent fails when the skill's copy of the docs is stale: run
// go run ./tools/sitedocs.
func TestSkillCurrent(t *testing.T) {
	stale, err := syncSkill("../..", func(string, []byte) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if len(stale) > 0 {
		t.Fatalf("out of date: %s\nrun: go run ./tools/sitedocs", strings.Join(stale, ", "))
	}
}

func TestCopyForLinks(t *testing.T) {
	got := string(copyFor("docs/site-file/README.md", []byte(
		"[a](pages.md) [b](../design/lcars.md#colour-palette) [c](../../examples/site.yaml) "+
			"[d](../img/x.png) [e](../../decisions/README.md) [f](#top) [g](https://x.org/)")))
	for _, want := range []string{
		"[a](pages.md)", "[b](../design/lcars.md#colour-palette)", "[c](../examples/site.yaml)",
		"[d](https://github.com/adejong5/dlcars/blob/main/docs/img/x.png)",
		"[e](https://github.com/adejong5/dlcars/blob/main/decisions/README.md)",
		"[f](#top)", "[g](https://x.org/)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in %s", want, got)
		}
	}
}

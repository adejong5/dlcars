package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/adejong5/dlcars/internal/config"
)

// check's exit status: 0 = loads, 1 = problems, 2 = could not run.
func TestCheckExitStatus(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.yaml")
	bad := filepath.Join(dir, "bad.yaml")
	os.WriteFile(good, []byte("title: X\npages:\n  - path: a\n    title: A\n    columns: [[{type: cells, items: [{entity: sensor.a}]}]]\n"), 0o600)
	os.WriteFile(bad, []byte("title: X\npagez: []\n"), 0o600)

	cfg := config.Config{SitePath: good} // no HA settings: entities are skipped
	for _, tc := range []struct {
		args []string
		want int
	}{
		{nil, 0},
		{[]string{"-offline", good}, 0},
		{[]string{bad}, 1},
		{[]string{filepath.Join(dir, "missing.yaml")}, 2},
		{[]string{"-nope"}, 2},
	} {
		if got := check(cfg, tc.args); got != tc.want {
			t.Errorf("check %v = %d, want %d", tc.args, got, tc.want)
		}
	}
}

func TestEntitiesNeedsHA(t *testing.T) {
	if got := entities(config.Config{}, nil); got != 2 {
		t.Fatalf("entities without HA settings = %d, want 2", got)
	}
}

func TestCheckHook(t *testing.T) {
	dir := t.TempDir()
	write := func(name, src string) string {
		p := filepath.Join(dir, name)
		os.WriteFile(p, []byte(src), 0o600)
		return p
	}
	run := func(path string) string {
		var out strings.Builder
		ev, _ := json.Marshal(map[string]any{"tool_input": map[string]string{"file_path": path}})
		if code := checkHook(config.Config{}, strings.NewReader(string(ev)), &out); code != 0 {
			t.Fatalf("exit %d", code)
		}
		return out.String()
	}
	bad := write("bad.yaml", "pages:\n  - path: a\n    title: A\n    columns: [[{type: bars, items: [{entity: sensor.a}]}]]\n")
	if got := run(bad); !strings.Contains(got, `"decision":"block"`) || !strings.Contains(got, "bad.yaml:4: a bars item needs max") {
		t.Fatalf("bad site file: %s", got)
	}
	good := write("good.yaml", "pages:\n  - path: a\n    title: A\n    columns: [[{type: cells, items: [{entity: sensor.a}]}]]\n")
	other := write("compose.yaml", "services:\n  web: { image: x }\n")
	for _, p := range []string{good, other, filepath.Join(dir, "notes.md"), filepath.Join(dir, "missing.yaml")} {
		if got := run(p); got != "" {
			t.Fatalf("%s: want silence, got %s", p, got)
		}
	}
}

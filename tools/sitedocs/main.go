// Command sitedocs regenerates the site file reference: the JSON Schema, the
// generated tables in docs/site-file/, the LCARS specification's tables and
// conformance statement in docs/design/ (from third_party/lcars-spec/ and
// internal/spec/conformance.yaml), and the agent skill's copy of the docs
// (plugins/dlcars/skills/dlcars/references/). Run it from the repository
// root after changing a setting, the mapping or a copied doc:
//
//	go run ./tools/sitedocs
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/adejong5/dlcars/internal/site"
	"github.com/adejong5/dlcars/internal/spec"
)

func main() {
	write := func(path string, data []byte) error {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		return os.WriteFile(path, data, 0o644)
	}
	changed, err := site.WriteReference(".", write)
	if err == nil {
		var more []string
		more, err = spec.WriteDocs(".", write)
		changed = append(changed, more...)
	}
	if err == nil {
		var more []string
		more, err = syncSkill(".", write)
		changed = append(changed, more...)
	}
	for _, p := range changed {
		fmt.Println("updated", filepath.ToSlash(p))
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "sitedocs:", err)
		os.Exit(1)
	}
}

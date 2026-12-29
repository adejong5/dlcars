// Command specsync moves the pin on the LCARS specification: it clones the
// spec at a commit (by default the tip of its main branch) and rewrites what
// Duotronic LCARS vendors from it, in third_party/lcars-spec/: the license,
// the conformance checklist and the rules index (rules.json, which records
// the commit and its date). Run it from the repository root:
//
//	go run ./tools/specsync [commit]
//
// Then run go run ./tools/sitedocs, and go test ./internal/spec, which fails
// for each rule the pin added that internal/spec/conformance.yaml doesn't map
// yet (decisions/0030-lcars-spec-is-the-design-authority.md). Only this tool
// uses the network; sitedocs and the tests read the vendored files.
package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/adejong5/dlcars/internal/spec"
)

func main() {
	ref := "origin/main"
	if len(os.Args) > 1 {
		ref = os.Args[1]
	}
	if err := run(ref); err != nil {
		fmt.Fprintln(os.Stderr, "specsync:", err)
		os.Exit(1)
	}
}

func run(ref string) error {
	tmp, err := os.MkdirTemp("", "lcars-spec-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	if _, err := git("", "clone", "--quiet", spec.Repo, tmp); err != nil {
		return err
	}
	if _, err := git(tmp, "checkout", "--quiet", "--detach", ref); err != nil {
		return err
	}
	out, err := git(tmp, "log", "-1", "--format=%H %ct")
	if err != nil {
		return err
	}
	var commit string
	var secs int64
	if _, err := fmt.Sscanf(out, "%s %d", &commit, &secs); err != nil {
		return fmt.Errorf("git log: %q: %w", out, err)
	}
	date := time.Unix(secs, 0).UTC().Format("2006-01-02")
	x, notes, err := spec.Extract(tmp, commit, date)
	if err != nil {
		return err
	}
	for _, n := range notes {
		fmt.Println("note:", n)
	}
	files := map[string][]byte{"rules.json": x.JSON()}
	for dst, src := range map[string]string{"LICENSE": "LICENSE", "conformance.md": "spec/conformance.md"} {
		data, err := os.ReadFile(filepath.Join(tmp, src))
		if err != nil {
			return err
		}
		files[dst] = data
	}
	for name, data := range files {
		p := filepath.Join(spec.Vendored, name)
		if old, err := os.ReadFile(p); err == nil && bytes.Equal(old, data) {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			return err
		}
		fmt.Println("updated", filepath.ToSlash(p))
	}
	fmt.Printf("lcars-spec at %s (%s): %d rules\n", commit[:7], date, len(x.Rules))
	return nil
}

func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(string(out)), nil
}

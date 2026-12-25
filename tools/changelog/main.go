// Command changelog writes the Home Assistant apps' changelogs from the
// repository's CHANGELOG.md. Run it from the repository root after editing
// CHANGELOG.md or changing the beta app's version:
//
//	go run ./tools/changelog
//
// addon/CHANGELOG.md gets the releases. addon-beta/CHANGELOG.md gets the
// same, and, while the beta app's version is a pre-release, the Unreleased
// section under that version's heading. Home Assistant's update dialog
// shows the part of the file from the new version's heading down to the
// installed version's, so a heading must be the bare version: "## 1.2.3".
package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

func main() {
	changed, err := sync(".", func(path string, data []byte) error {
		return os.WriteFile(path, data, 0o644)
	})
	for _, p := range changed {
		fmt.Println("wrote", p)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "changelog:", err)
		os.Exit(1)
	}
}

// sync generates both apps' changelogs under root and calls write for each
// one that differs from the file on disk, returning their paths.
func sync(root string, write func(string, []byte) error) ([]string, error) {
	src, err := os.ReadFile(filepath.Join(root, "CHANGELOG.md"))
	if err != nil {
		return nil, err
	}
	log, err := parse(string(src))
	if err != nil {
		return nil, err
	}
	beta, err := appVersion(filepath.Join(root, "addon-beta", "config.yaml"))
	if err != nil {
		return nil, err
	}
	var changed []string
	for _, f := range []struct{ path, text string }{
		{"addon/CHANGELOG.md", log.app("")},
		{"addon-beta/CHANGELOG.md", log.app(beta)},
	} {
		p := filepath.Join(root, f.path)
		old, err := os.ReadFile(p)
		if err != nil && !os.IsNotExist(err) {
			return changed, err
		}
		if bytes.Equal(old, []byte(f.text)) {
			continue
		}
		if err := write(p, []byte(f.text)); err != nil {
			return changed, err
		}
		changed = append(changed, f.path)
	}
	return changed, nil
}

type changelog struct {
	unreleased string   // the Unreleased section's body
	releases   []string // each release's section, heading included
	footer     string   // the text after the sections' list, if any
}

var (
	release = regexp.MustCompile(`^## (\d+\.\d+\.\d+)$`)
	date    = regexp.MustCompile(`^_\d{4}-\d{2}-\d{2}_$`)
	version = regexp.MustCompile(`(?m)^version: "([^"]+)"$`)
)

// parse splits CHANGELOG.md into its sections. Its "## " headings are
// "## Unreleased", first if present, then "## X.Y.Z", newest first, each
// followed by a blank line and its date, "_YYYY-MM-DD_". A "---" line ends
// the list; what follows it goes at the end of the apps' files.
func parse(src string) (changelog, error) {
	var c changelog
	body, footer, _ := strings.Cut(src, "\n---\n")
	c.footer = strings.TrimSpace(footer)
	parts := strings.Split("\n"+body, "\n## ")
	for i, part := range parts[1:] {
		head, rest, _ := strings.Cut(part, "\n")
		heading := "## " + head
		if head == "Unreleased" {
			if i != 0 {
				return c, fmt.Errorf("%q isn't the first section", heading)
			}
			c.unreleased = strings.TrimSpace(rest)
			continue
		}
		m := release.FindStringSubmatch(heading)
		if m == nil {
			return c, fmt.Errorf("%q: a release's heading is its version alone, \"## 1.2.3\" (Home Assistant finds it by that)", heading)
		}
		if first, _, _ := strings.Cut(strings.TrimLeft(rest, "\n"), "\n"); !date.MatchString(first) {
			return c, fmt.Errorf("%q: the line under it is the release date, \"_YYYY-MM-DD_\"", heading)
		}
		c.releases = append(c.releases, heading+"\n\n"+strings.TrimSpace(rest))
	}
	return c, nil
}

// app returns an app's CHANGELOG.md. A pre-release version beta puts the
// Unreleased section first under its heading.
func (c changelog) app(beta string) string {
	var b strings.Builder
	b.WriteString("# Changelog\n")
	if strings.Contains(beta, "-") && c.unreleased != "" {
		fmt.Fprintf(&b, "\n## %s\n\n%s\n", beta, c.unreleased)
	}
	for _, r := range c.releases {
		fmt.Fprintf(&b, "\n%s\n", r)
	}
	if c.footer != "" {
		fmt.Fprintf(&b, "\n%s\n", c.footer)
	}
	return b.String()
}

// appVersion reads the version from an app's config.yaml.
func appVersion(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	m := version.FindSubmatch(b)
	if m == nil {
		return "", fmt.Errorf("%s: no version", path)
	}
	return string(m[1]), nil
}

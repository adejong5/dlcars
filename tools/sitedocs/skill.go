package main

import (
	"bytes"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// skillRefs is where the skill's copy of the docs lives. A plugin installs
// only its own folder, so the skill carries the docs it needs.
const skillRefs = "plugins/dlcars/skills/dlcars/references"

// repoURL is where links to files outside the copy point, and siteURL
// where links to pages of docs/ outside it do: the documentation website.
const (
	repoURL = "https://github.com/adejong5/dlcars/blob/main/"
	siteURL = "https://lcars.duotronic.dev/"
)

// skillFiles maps each copied repository file to its path under skillRefs.
var skillFiles = map[string]string{
	"docs/site-file/README.md":           "site-file/README.md",
	"docs/site-file/pages.md":            "site-file/pages.md",
	"docs/site-file/sections.md":         "site-file/sections.md",
	"docs/site-file/items.md":            "site-file/items.md",
	"docs/site-file/controls.md":         "site-file/controls.md",
	"docs/site-file/presets.md":          "site-file/presets.md",
	"docs/site-file/templates.md":        "site-file/templates.md",
	"docs/site-file/colors.md":           "site-file/colors.md",
	"docs/site-file/alerts.md":           "site-file/alerts.md",
	"docs/site-file/converting.md":       "site-file/converting.md",
	"docs/site-file/charts.md":           "site-file/charts.md",
	"docs/site-file/sliders.md":          "site-file/sliders.md",
	"docs/site-file/pictures.md":         "site-file/pictures.md",
	"docs/site-file/weather.md":          "site-file/weather.md",
	"docs/site-file/site.schema.json":    "site-file/site.schema.json",
	"docs/design/dashboards.md":          "design/dashboards.md",
	"docs/design/components.md":          "design/components.md",
	"docs/design/lcars.md":               "design/lcars.md",
	"docs/design/spec-check.md":          "design/spec-check.md",
	"docs/getting-started/first-site.md": "getting-started/first-site.md",
	"docs/getting-started/source.md":     "getting-started/source.md",
	"docs/getting-started/settings.md":   "getting-started/settings.md",
	"examples/site.yaml":                 "examples/site.yaml",
}

var mdLinkRe = regexp.MustCompile(`\]\(([^)\s]+)\)`)

// syncSkill writes the skill's copy of each file in skillFiles, calling write
// for each one that differs, and removes nothing (a stale extra file shows up
// in review). It returns the paths written.
func syncSkill(repo string, write func(string, []byte) error) ([]string, error) {
	srcs := make([]string, 0, len(skillFiles))
	for src := range skillFiles {
		srcs = append(srcs, src)
	}
	sort.Strings(srcs)
	var changed []string
	for _, src := range srcs {
		data, err := os.ReadFile(filepath.Join(repo, src))
		if err != nil {
			return changed, err
		}
		dst := path.Join(skillRefs, skillFiles[src])
		want := copyFor(src, data)
		if old, err := os.ReadFile(filepath.Join(repo, dst)); err == nil && bytes.Equal(old, want) {
			continue
		}
		if err := write(filepath.Join(repo, dst), want); err != nil {
			return changed, err
		}
		changed = append(changed, dst)
	}
	return changed, nil
}

// copyFor adapts a file for its place in the skill: Markdown links to other
// copied files are re-rooted, links to other pages of docs/ point at the
// website, links to anything else at GitHub, and a note says where the
// source is.
func copyFor(src string, data []byte) []byte {
	dst := skillFiles[src]
	switch {
	case strings.HasSuffix(src, ".md"):
		text := mdLinkRe.ReplaceAllStringFunc(string(data), func(m string) string {
			link := m[2 : len(m)-1]
			if strings.Contains(link, "://") || strings.HasPrefix(link, "#") || strings.HasPrefix(link, "mailto:") {
				return m
			}
			target, frag, _ := strings.Cut(link, "#")
			if frag != "" {
				frag = "#" + frag
			}
			repoPath := path.Clean(path.Join(path.Dir(src), target))
			if copied, ok := skillFiles[repoPath]; ok {
				rel := relPath(path.Dir(dst), copied)
				return "](" + rel + frag + ")"
			}
			if page, ok := sitePage(repoPath); ok {
				return "](" + siteURL + page + frag + ")"
			}
			return "](" + repoURL + repoPath + frag + ")"
		})
		return []byte(fmt.Sprintf("<!-- Copied from %s by tools/sitedocs; edit that file, not this one. -->\n\n%s", src, text))
	case src == "examples/site.yaml":
		return bytes.Replace(data, []byte("$schema=../docs/site-file/site.schema.json"), []byte("$schema=../site-file/site.schema.json"), 1)
	}
	return data
}

// sitePage is a page of docs/'s address on the website, as VitePress
// serves it (docs/.vitepress/config.mts: a README.md is its folder's index,
// and addresses have no .md); false for a file that isn't a page.
func sitePage(repoPath string) (string, bool) {
	page, ok := strings.CutPrefix(repoPath, "docs/")
	if !ok || !strings.HasSuffix(page, ".md") || strings.Contains(page, "node_modules/") {
		return "", false
	}
	if page == "README.md" || strings.HasSuffix(page, "/README.md") {
		return strings.TrimSuffix(page, "README.md"), true
	}
	return strings.TrimSuffix(page, ".md"), true
}

// relPath is the relative path from directory from to file to (both slash
// paths under the same root).
func relPath(from, to string) string {
	f := strings.Split(from, "/")
	t := strings.Split(to, "/")
	if from == "." || from == "" {
		f = nil
	}
	i := 0
	for i < len(f) && i < len(t)-1 && f[i] == t[i] {
		i++
	}
	return strings.Repeat("../", len(f)-i) + strings.Join(t[i:], "/")
}

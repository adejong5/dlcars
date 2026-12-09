// Command halcars writes the HA-LCARS themes: one static/theme-<name>.css per
// theme in HA-LCARS's themes/lcars.yaml, declaring that theme's colour tokens
// (dark mode). HA-LCARS's own themes are named ha-lcars-*, and its accent
// themes for LCARdS ("LCARS Picard [LCARdS Red Accent]") lcards-*. The shared static/ha-lcars.css maps the tokens onto the
// components; decisions/0011 explains the split.
//
//	git clone https://github.com/th3jesta/ha-lcars /tmp/ha-lcars
//	go run ./tools/halcars -source "th3jesta/ha-lcars@$(git -C /tmp/ha-lcars rev-parse --short HEAD)" /tmp/ha-lcars/themes/lcars.yaml
//
// The alert variants ("LCARS 25C (Red Alert)" and the like) are alert states
// of another theme, not themes to choose, and are left out.
package main

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const outDir = "internal/render/static"

// tokens are the HA-LCARS role tokens a theme file declares, each fill with
// its text colour.
var tokens = []struct{ fill, text string }{
	{"lcars-ui-primary", "lcars-ui-primary-text"},
	{"lcars-ui-secondary", "lcars-ui-secondary-text"},
	{"lcars-ui-tertiary", "lcars-ui-tertiary-text"},
	{"lcars-ui-quaternary", "lcars-ui-quaternary-text"},
	{"lcars-card-top-color", "lcars-card-top-text"},
	{"lcars-card-mid-color", "lcars-card-mid-text"},
	{"lcars-card-button-color", "lcars-card-button-text"},
	{"lcars-card-bottom-color", "lcars-card-bottom-text"},
	{"lcars-ui-text-heading", ""},
}

func main() {
	source := flag.String("source", "th3jesta/ha-lcars", "where the theme file came from, for the generated headers")
	flag.Parse()
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: go run ./tools/halcars [-source repo@commit] path/to/ha-lcars/themes/lcars.yaml")
		os.Exit(2)
	}
	raw, err := os.ReadFile(flag.Arg(0))
	if err != nil {
		fail(err)
	}
	palette, themes := parse(string(raw))

	var old []string
	for _, glob := range []string{"theme-ha-lcars-*.css", "theme-lcards-*.css"} {
		files, _ := filepath.Glob(filepath.Join(outDir, glob))
		old = append(old, files...)
	}
	for _, f := range old {
		if err := os.Remove(f); err != nil {
			fail(err)
		}
	}
	names := make([]string, 0, len(themes))
	for name := range themes {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if strings.Contains(name, "Alert)") {
			continue
		}
		css, err := themeCSS(name, *source, palette, themes[name])
		if err != nil {
			fail(fmt.Errorf("%s: %w", name, err))
		}
		file := filepath.Join(outDir, "theme-"+Slug(name)+".css")
		if err := os.WriteFile(file, []byte(css), 0o644); err != nil {
			fail(err)
		}
		fmt.Println("wrote", file)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "halcars:", err)
	os.Exit(1)
}

// theme is one theme's own settings; dark holds its modes.dark overrides.
type theme struct{ base, dark map[string]string }

var (
	themeHead = regexp.MustCompile(`^(LCARS [^:]+):\s*$`)
	setting   = regexp.MustCompile(`^( +)([a-z0-9-]+):\s*("[^"]*"|'[^']*'|[^#]*?)\s*(#.*)?$`)
)

// parse reads the palette (the &lcars-variables block) and every theme's
// top-level and modes.dark settings. The file leans on YAML merge keys that
// repeat within a mapping, which strict YAML decoders refuse, so it is read
// line by line; only plain "key: value" settings matter here.
func parse(src string) (palette map[string]string, themes map[string]theme) {
	palette, themes = map[string]string{}, map[string]theme{}
	var cur *theme
	inPalette, inDark := false, false
	for _, line := range strings.Split(strings.ReplaceAll(src, "\r", ""), "\n") {
		if line != "" && line[0] != ' ' && line[0] != '#' {
			cur, inDark = nil, false
			inPalette = strings.Contains(line, "&lcars-variables")
			if m := themeHead.FindStringSubmatch(line); m != nil {
				t := theme{map[string]string{}, map[string]string{}}
				themes[m[1]] = t
				cur = &t
			}
			continue
		}
		m := setting.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		indent, key, val := len(m[1]), m[2], strings.Trim(m[3], `"'`)
		switch {
		case inPalette && indent == 2:
			palette[key] = val
		case cur == nil:
		case indent == 2:
			inDark = false
			if key != "modes" {
				cur.base[key] = val
			}
		case indent == 4:
			inDark = key == "dark"
		case indent == 6 && inDark:
			cur.dark[key] = val
		}
	}
	return palette, themes
}

var varRef = regexp.MustCompile(`^var\(--([a-z0-9-]+)(?:,\s*(.+))?\)$`)

// resolve follows var() references through env to a colour.
func resolve(v string, env map[string]string) (string, error) {
	for i := 0; i < 32; i++ {
		m := varRef.FindStringSubmatch(strings.TrimSpace(v))
		if m == nil {
			return hex(v)
		}
		next, ok := env[m[1]]
		switch {
		case ok:
			v = next
		case m[2] != "":
			v = m[2]
		default:
			return "", fmt.Errorf("--%s is not defined", m[1])
		}
	}
	return "", fmt.Errorf("%s: var() references go round in a loop", v)
}

var hexColour = regexp.MustCompile(`^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$`)

// hex normalises a colour to lowercase #rrggbb: old browsers don't read the
// 8-digit form, and HA-LCARS only writes it with an opaque alpha.
func hex(v string) (string, error) {
	switch strings.ToLower(v) {
	case "black":
		return "#000000", nil
	case "white":
		return "#ffffff", nil
	}
	m := hexColour.FindStringSubmatch(v)
	if m == nil {
		return "", fmt.Errorf("%q is not a colour this tool reads", v)
	}
	h := strings.ToLower(m[1])
	switch len(h) {
	case 3:
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	case 8:
		if !strings.HasSuffix(h, "ff") {
			return "", fmt.Errorf("%q is translucent", v)
		}
		h = h[:6]
	}
	return "#" + h, nil
}

// themeCSS renders one theme's token file.
func themeCSS(name, source string, palette map[string]string, t theme) (string, error) {
	env := map[string]string{}
	for _, m := range []map[string]string{palette, t.base, t.dark} {
		for k, v := range m {
			env[k] = v
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "/* Duotronic LCARS theme %s: the colour tokens of the HA-LCARS\n", Slug(name))
	fmt.Fprintf(&b, "   theme %q (dark mode), from %s.\n", name, source)
	b.WriteString("   HA-LCARS: MIT, Copyright (c) 2024 Jesse Wisener; see LICENSE.md.\n")
	b.WriteString("   static/ha-lcars.css maps the tokens onto the components.\n")
	b.WriteString("   Generated by go run ./tools/halcars: don't edit. */\n\n:root {\n")
	for _, tk := range tokens {
		fill, err := resolve("var(--"+tk.fill+")", env)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "\t--%s: %s;\n", tk.fill, fill)
		if tk.text == "" {
			continue
		}
		text, err := resolve("var(--"+tk.text+")", env)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "\t--%s: %s;\n", tk.text, TextOn(fill, text))
	}
	b.WriteString("}\n")
	return b.String(), nil
}

// TextOn keeps the theme's text colour for a fill when it reads (WCAG 4.5:1),
// and otherwise takes black or white, whichever contrasts more.
func TextOn(fill, text string) string {
	if Contrast(fill, text) >= 4.5 {
		return text
	}
	if Contrast(fill, "#000000") >= Contrast(fill, "#ffffff") {
		return "#000000"
	}
	return "#ffffff"
}

// Contrast is the WCAG contrast ratio of two #rrggbb colours.
func Contrast(a, b string) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func luminance(c string) float64 {
	var r, g, b int
	fmt.Sscanf(c, "#%02x%02x%02x", &r, &g, &b)
	lin := func(v int) float64 {
		s := float64(v) / 255
		if s <= 0.03928 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(b)
}

var (
	lcardsAccent = regexp.MustCompile(`^(.*?)\s*\[LCARdS (.+)\]$`)
	nonSlug      = regexp.MustCompile(`[^a-z0-9]+`)
)

// Slug turns an HA-LCARS theme name into its Duotronic LCARS theme name:
// "LCARS Lower Decks I" → ha-lcars-lower-decks-i,
// "LCARS Picard [LCARdS Red Accent]" → lcards-picard-red-accent.
func Slug(name string) string {
	s, prefix := strings.TrimPrefix(name, "LCARS "), "ha-lcars-"
	if m := lcardsAccent.FindStringSubmatch(s); m != nil {
		s, prefix = m[1]+" "+m[2], "lcards-"
	}
	s = nonSlug.ReplaceAllString(strings.ToLower(s), "-")
	return prefix + strings.Trim(s, "-")
}

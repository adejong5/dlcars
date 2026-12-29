package render

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// families is a font stack's family names, unquoted.
func families(stack string) []string {
	var names []string
	for _, f := range strings.Split(stack, ",") {
		names = append(names, strings.Trim(strings.TrimSpace(f), `"'`))
	}
	return names
}

// Text is set in a condensed face whatever loads (lcars-spec T2): every
// font stack in the stylesheets, SVG pictures and Go-drawn SVG is
// FontFamily, a condensed face of each console platform before the
// generic sans serif, whose condensed face font-stretch asks for. Only
// code (monospace) and inherit are exempt. Antonio's faces are hidden
// while they load (font-display: block), so no wide face shows meanwhile.
func TestFontStacksAreCondensed(t *testing.T) {
	want := strings.Join(families(FontFamily), "|")
	if !strings.HasPrefix(want, "Antonio|") || !strings.HasSuffix(want, "|sans-serif") {
		t.Fatalf("FontFamily = %q, want Antonio first and sans-serif last", FontFamily)
	}
	check := func(where, stack string) {
		switch strings.TrimSpace(stack) {
		case "inherit", "monospace":
			return
		}
		if got := strings.Join(families(stack), "|"); got != want {
			t.Errorf("%s: font-family %s, want render.FontFamily's stack", where, stack)
		}
	}

	cssDecl := regexp.MustCompile(`font-family:\s*([^;}]+)`)
	fontFace := regexp.MustCompile(`@font-face\s*{[^}]*}`)
	attr := regexp.MustCompile(`font-family="([^"]+)"`)
	stretch := regexp.MustCompile(`(?s)\nbody\s*{[^}]*font-stretch:\s*condensed;`)

	css, _ := filepath.Glob("static/*.css")
	if len(css) == 0 {
		t.Fatal("no stylesheets in static/")
	}
	faces := 0
	for _, p := range css {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		s := string(b)
		for _, face := range fontFace.FindAllString(s, -1) {
			faces++
			if !strings.Contains(face, "font-display: block;") {
				t.Errorf("%s: an @font-face without font-display: block:\n%s", p, face)
			}
		}
		for _, m := range cssDecl.FindAllStringSubmatch(fontFace.ReplaceAllString(s, ""), -1) {
			check(p, m[1])
		}
		if filepath.Base(p) == "lcars.compat.css" {
			if !stretch.MatchString(s) {
				t.Errorf("%s: body has no font-stretch: condensed", p)
			}
			if m := regexp.MustCompile(`--font-stack:\s*([^;]+);`).FindStringSubmatch(s); m == nil {
				t.Errorf("%s: no --font-stack for %s", p, ChartFont)
			} else {
				check(p+" --font-stack", m[1])
			}
		}
	}
	if faces == 0 {
		t.Error("no @font-face in the stylesheets")
	}

	// SVG pictures and SVG drawn in Go, across internal/.
	err := filepath.WalkDir("..", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		switch filepath.Ext(p) {
		case ".svg", ".html":
		case ".go":
			if strings.HasSuffix(p, "_test.go") {
				return nil
			}
		default:
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for _, m := range attr.FindAllStringSubmatch(string(b), -1) {
			check(p, m[1])
			if !strings.Contains(string(b), `font-stretch="condensed"`) {
				t.Errorf("%s: font-family without font-stretch=\"condensed\"", p)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

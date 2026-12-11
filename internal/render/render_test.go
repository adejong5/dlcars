package render

import (
	"io/fs"
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestThemesHaveTheirSheets(t *testing.T) {
	themes := Themes()
	for _, want := range []string{"classic", "lower-decks", "nemesis-blue", "ha-lcars-nemesis-blue", "lcards-picard-red-accent"} {
		if !KnownTheme(want) {
			t.Errorf("theme %q missing from %v", want, themes)
		}
	}
	if KnownTheme("no-such-theme") {
		t.Error("KnownTheme accepted an unknown theme")
	}
	for _, name := range themes {
		for _, sheet := range ThemeSheets(name) {
			if _, err := fs.Stat(staticFS, "static/"+sheet); err != nil {
				t.Errorf("theme %s: %v", name, err)
			}
		}
	}
	if got := ThemeSheets("ha-lcars-tng"); len(got) != 2 || got[0] != "ha-lcars.css" {
		t.Errorf("an HA-LCARS theme loads %v, want the mapping first", got)
	}
	if got := ThemeSheets("lcards-picard-red-accent"); len(got) != 2 || got[0] != "ha-lcars.css" {
		t.Errorf("an HA-LCARS accent theme loads %v, want the mapping first", got)
	}
	if ThemeSheets("") != nil || ThemeSheets(BaseTheme) != nil {
		t.Error("the base theme loads no overlay")
	}
}

// The app's theme option lists exactly the themes the server accepts.
func TestAddonOffersEveryTheme(t *testing.T) {
	raw, err := os.ReadFile("../../addon/config.yaml")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`theme: list\(([^)]*)\)`).FindSubmatch(raw)
	if m == nil {
		t.Fatal("addon/config.yaml has no theme list")
	}
	if got, want := string(m[1]), strings.Join(Themes(), "|"); got != want {
		t.Errorf("addon/config.yaml theme list:\n got %s\nwant %s", got, want)
	}
}

// Every HA-LCARS theme declares every token the shared mapping reads.
func TestHALCARSThemesDeclareTheMappedTokens(t *testing.T) {
	mapping, err := fs.ReadFile(staticFS, "static/ha-lcars.css")
	if err != nil {
		t.Fatal(err)
	}
	used := map[string]bool{}
	for _, m := range regexp.MustCompile(`var\(--(lcars-(?:ui|card)-[a-z-]+)\)`).FindAllSubmatch(mapping, -1) {
		used[string(m[1])] = true
	}
	if len(used) < 10 {
		t.Fatalf("found only %d tokens in ha-lcars.css", len(used))
	}
	n := 0
	for _, name := range Themes() {
		if !HALCARSTheme(name) {
			continue
		}
		n++
		f := "static/theme-" + name + ".css"
		css, _ := fs.ReadFile(staticFS, f)
		for tok := range used {
			if !strings.Contains(string(css), "--"+tok+":") {
				t.Errorf("%s does not declare --%s", f, tok)
			}
		}
	}
	if n == 0 {
		t.Fatal("no HA-LCARS themes")
	}
}

// The themes page names every theme.
func TestThemesDocumented(t *testing.T) {
	doc, err := os.ReadFile("../../docs/design/themes.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range Themes() {
		if !strings.Contains(string(doc), "`"+name+"`") {
			t.Errorf("docs/design/themes.md does not name the theme %s", name)
		}
	}
}

// The pages run no inline script: every <script> is a file of the
// server's, and no element has an event handler or a javascript: URL, so
// the Content-Security-Policy's script-src 'self' blocks nothing of ours
// (decisions/0024).
func TestNoInlineScripts(t *testing.T) {
	script := regexp.MustCompile(`(?i)<script\b[^>]*>`)
	handler := regexp.MustCompile(`(?i)<[a-z][^>]*\son[a-z]+\s*=`)
	for _, dir := range []string{"templates", "templates/pages"} {
		files, err := tmplFS.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if f.IsDir() {
				continue
			}
			data, err := tmplFS.ReadFile(dir + "/" + f.Name())
			if err != nil {
				t.Fatal(err)
			}
			s := string(data)
			for _, tag := range script.FindAllString(s, -1) {
				if !strings.Contains(tag, ` src="{{staticdir}}`) {
					t.Errorf("%s: inline script %s", f.Name(), tag)
				}
			}
			if m := handler.FindString(s); m != "" {
				t.Errorf("%s: event handler %s", f.Name(), m)
			}
			if regexp.MustCompile(`(?i)(href|src|action)\s*=\s*["']?\s*javascript:`).MatchString(s) {
				t.Errorf("%s: a javascript: URL", f.Name())
			}
		}
	}
	if _, err := staticFS.ReadFile("static/page.js"); err != nil {
		t.Error(err)
	}
}

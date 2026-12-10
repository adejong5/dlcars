package render

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

func TestResolveCSS(t *testing.T) {
	src := `a { width: 2vw; }
/* @media (max-width: 1px) { in a comment } */
@media (max-width: 1300px) { b { height: 10vh; } }
@media (min-width: 1500px) { c { x: 1; } }
@media (max-height: 800px) { d { content: '}'; } }
@media (min-height: 801px) { e { y: 1; } }
f { margin: calc(.5vw / -2) -1vmin; border-radius: 100vmax; }
@font-face { src: url('Antonio.woff2'), url(data:font/woff;base64,AA), url("/abs.woff"); }
#vh1 { g: 1; }`
	got, err := ResolveCSS(src, 1280, 800)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"a { width: 25.6px; }",
		"/* @media (max-width: 1px) { in a comment } */",
		" b { height: 80px; } ",
		" d { content: '}'; } ",
		"margin: calc(6.4px / -2) -8px; border-radius: 1280px;",
		"url('../Antonio.woff2'), url(data:font/woff;base64,AA), url(\"/abs.woff\")",
		"#vh1 { g: 1; }",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	for _, gone := range []string{"c { x", "e { y", "@media (max-width: 1300px)"} {
		if strings.Contains(got, gone) {
			t.Errorf("%q should be gone:\n%s", gone, got)
		}
	}
	if _, err := ResolveCSS(`@media print { a { b: c; } }`, 800, 480); err == nil {
		t.Error("an unsupported media query should be an error")
	}
	if _, err := ResolveCSS(`@media (max-width: 9px) { a { b: c; }`, 800, 480); err == nil {
		t.Error("an unclosed block should be an error")
	}
}

// Every served stylesheet resolves: no media query the resolver can't decide.
func TestResolveServedSheets(t *testing.T) {
	sheets, _ := fs.Glob(staticFS, "static/*.css")
	if len(sheets) < 3 {
		t.Fatalf("found %d sheets", len(sheets))
	}
	for _, name := range sheets {
		raw, _ := fs.ReadFile(staticFS, name)
		for _, size := range [][2]int{{800, 480}, {1280, 800}, {1920, 1080}, {3840, 2160}} {
			got, err := ResolveCSS(string(raw), size[0], size[1])
			if err != nil {
				t.Errorf("%s at %v: %v", name, size, err)
				continue
			}
			if sizeQuery.MatchString(got) && !sizeQuery.MatchString(commentsOf(got)) {
				t.Errorf("%s at %v: a size @media is left", name, size)
			}
		}
	}
}

// commentsOf returns only the comments of css.
func commentsOf(css string) string {
	var b strings.Builder
	for {
		i := strings.Index(css, "/*")
		if i < 0 {
			return b.String()
		}
		j := strings.Index(css[i:], "*/")
		if j < 0 {
			return b.String()
		}
		b.WriteString(css[i : i+j+2])
		css = css[i+j+2:]
	}
}

func TestStaticSized(t *testing.T) {
	h := Static()
	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}
	rec := get("/_/static/1280x800/lcars.compat.css")
	if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/css") {
		t.Fatalf("sized sheet: %d %s", rec.Code, rec.Header().Get("Content-Type"))
	}
	if body := rec.Body.String(); strings.Contains(body, "font-size: 2vw") || !strings.Contains(body, "url('../Antonio-Bold.woff2')") {
		t.Error("sized sheet isn't resolved")
	}
	if rec := get("/_/static/lcars.compat.css"); rec.Code != 200 || !strings.Contains(rec.Body.String(), "font-size: 2vw") {
		t.Errorf("plain sheet: %d", rec.Code)
	}
	for _, bad := range []string{"/_/static/0x800/lcars.compat.css", "/_/static/1280x800/missing.css", "/_/static/99999x800/lcars.compat.css"} {
		if rec := get(bad); rec.Code != 404 {
			t.Errorf("%s: %d, want 404", bad, rec.Code)
		}
	}
}

// sizeQuery is a media query on the window's size, which a sized
// stylesheet decides.
var sizeQuery = regexp.MustCompile(`@media\s*\(\s*(min|max)-`)

func TestResolveKeepsDevicePrefs(t *testing.T) {
	css := "a { b: c; }\n@media (prefers-reduced-motion: reduce) {\n  .x { animation: none; }\n}\n@media (max-width: 900px) { .y { d: e; } }"
	got, err := ResolveCSS(css, 1920, 1080)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "@media (prefers-reduced-motion: reduce) {\n  .x { animation: none; }\n}") || strings.Contains(got, ".y") {
		t.Errorf("got %q", got)
	}
}

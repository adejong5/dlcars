package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/adejong5/dlcars/internal/site"
)

// pictureServer serves the example site as ex, and as pics a site of
// pictures, with its image files in a folder of their own.
func pictureServer(t *testing.T, svg string) (*Server, *site.Site) {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, site.ImageDir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, site.ImageDir, "deck.svg"), []byte(svg), 0o644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "pics.yaml")
	if err := os.WriteFile(path, []byte(`
pages:
  - path: plan
    title: Plan
    columns:
      - - type: picture
          image: deck.svg
        - heading: Deck one
          type: picture
          image: deck.svg
          alt_text: Deck one's plan
          frame: picture
        - heading: Deck two
          type: picture
          image: deck.svg
          frame: bracket
          height: 12rem
          fit_mode: cover
`), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := site.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	srv := exampleServer(t)
	srv.SetSite("pics", path, st)
	return srv, st
}

const deckSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><rect width="10" height="10" fill="orange"/></svg>`

// A picture is the image alone, or in the image frame (the heading its
// title, no text bar) or the bracket frame (under a text bar).
func TestPicturePage(t *testing.T) {
	srv, st := pictureServer(t, deckSVG)
	var name string
	for n := range st.Images {
		name = n
	}
	body := get(t, srv.Handler(), "/pics/plan", nil)
	mustContain(t, body,
		`<img class="picture-img" src="_/image/`+name+`" alt="">`,
		`<div class="pf-title"><div class="pf-label"><h4>Deck one</h4></div></div>`,
		`<div class="pf-body"><div class="pf-holder"><img class="picture-img" src="_/image/`+name+`" alt="Deck one&#39;s plan"></div></div>`,
		`<h4>Deck two</h4>`,
		`<div class="bracket-frame">`,
		`<div class="bf-body"><div class="picture-box fit-cover" aria-hidden="true" style="height:12rem;background-image:url(_/image/`+name+`)"></div></div>`)
	if strings.Count(body, `class="text-bar the-end"`) != 1 {
		t.Error("a text bar for each heading but the image frame's")
	}
}

// An image is served from its site with its type, kept for a year, and
// runs nothing when opened on its own; another site doesn't serve it.
func TestPictureImage(t *testing.T) {
	big := strings.Replace(deckSVG, "</svg>", "<!--"+strings.Repeat(" padding", 200)+" --></svg>", 1)
	srv, st := pictureServer(t, big)
	var name string
	for n := range st.Images {
		name = n
	}
	h := srv.Handler()

	req := httptest.NewRequest(http.MethodGet, "/pics/_/image/"+name, nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK || rr.Body.String() != big {
		t.Fatalf("image: %d %q", rr.Code, rr.Body.String())
	}
	for k, want := range map[string]string{
		"Content-Type":            "image/svg+xml",
		"Cache-Control":           "public, max-age=31536000, immutable",
		"Content-Security-Policy": imageCSP,
		"X-Content-Type-Options":  "nosniff",
	} {
		if got := rr.Header().Get(k); got != want {
			t.Errorf("%s: %q, want %q", k, got, want)
		}
	}

	req = httptest.NewRequest(http.MethodGet, "/pics/_/image/"+name, nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Header().Get("Content-Encoding") != "gzip" || rr.Body.Len() >= len(big) {
		t.Errorf("an SVG is gzipped: %q, %d bytes", rr.Header().Get("Content-Encoding"), rr.Body.Len())
	}

	for _, path := range []string{"/ex/_/image/" + name, "/pics/_/image/0123456789abcdef.svg"} {
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
		if rr.Code != http.StatusNotFound {
			t.Errorf("%s: %d", path, rr.Code)
		}
	}
}

// An inline picture is its rebuilt SVG in the page, sized and fitted as
// the picture says, and needs no image request.
func TestPictureInlinePage(t *testing.T) {
	dir := t.TempDir()
	os.Mkdir(filepath.Join(dir, site.ImageDir), 0o755)
	os.WriteFile(filepath.Join(dir, site.ImageDir, "deck.svg"), []byte(deckSVG), 0o644)
	path := filepath.Join(dir, "pics.yaml")
	os.WriteFile(path, []byte(`
pages:
  - path: plan
    title: Plan
    columns:
      - - type: picture
          image: deck.svg
          inline: true
          height: 4rem
          fit_mode: cover
          alt_text: Deck "one"
        - type: picture
          image: deck.svg
          inline: true
          frame: bracket
`), 0o644)
	st, err := site.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	srv := exampleServer(t)
	srv.SetSite("pics", path, st)
	var name string
	for n := range st.Images {
		name = n
	}
	p := "d" + name[:8] + "-"
	body := get(t, srv.Handler(), "/pics/plan", nil)
	mustContain(t, body,
		`<svg class="picture-svg `+p+`" viewBox="0 0 10 10" preserveAspectRatio="xMidYMid slice" role="img" aria-label="Deck &#34;one&#34;" style="height:4rem"><rect width="10" height="10" fill="orange"></rect></svg>`,
		`<div class="bf-body"><svg class="picture-svg `+p+`" viewBox="0 0 10 10" preserveAspectRatio="xMidYMid meet" aria-hidden="true"><rect`)
	if strings.Contains(body, "_/image/") {
		t.Error("an inline picture asks for its image")
	}
}

// TestInlineSVGClass: the drawing's classes are escaped as the page writes
// them, though the sanitizer keeps only plain names.
func TestInlineSVGClass(t *testing.T) {
	got := string(inlineSVG(&site.InlineSVG{Class: `d1- x"><b`, Attrs: ` viewBox="0 0 1 1"`}, &site.Picture{}))
	if !strings.HasPrefix(got, `<svg class="picture-svg d1- x&#34;&gt;&lt;b" viewBox="0 0 1 1"`) {
		t.Errorf("got %s", got)
	}
}

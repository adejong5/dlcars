package render

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func serve(t *testing.T, path string, header map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	Static().ServeHTTP(rec, req)
	return rec
}

// Under this release's directory a file may be kept for a year; without
// it, or under another release's, it is revalidated. Each has an ETag that
// answers 304.
func TestStaticCaching(t *testing.T) {
	for path, immutable := range map[string]bool{
		"/" + StaticDir() + "htmx.min.js":                   true,
		"/" + SizedDir(1280, 800) + "lcars.compat.css":      true,
		"/" + StaticDir() + "Antonio-Bold.woff2":            true,
		"/_/static/htmx.min.js":                             false,
		"/_/static/1280x800/lcars.compat.css":               false,
		"/_/static/v000000000000/htmx.min.js":               false,
		"/_/static/v000000000000/1280x800/lcars.compat.css": false,
	} {
		rec := serve(t, path, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d", path, rec.Code)
		}
		cc := rec.Header().Get("Cache-Control")
		if got := strings.Contains(cc, "immutable"); got != immutable {
			t.Errorf("%s: Cache-Control %q", path, cc)
		}
		if !immutable && cc != "no-cache" {
			t.Errorf("%s: Cache-Control %q, want no-cache", path, cc)
		}
		etag := rec.Header().Get("ETag")
		if etag == "" {
			t.Fatalf("%s: no ETag", path)
		}
		if again := serve(t, path, map[string]string{"If-None-Match": etag}); again.Code != http.StatusNotModified {
			t.Errorf("%s: revalidation got %d, want 304", path, again.Code)
		}
	}
}

// Text is gzipped for a browser that takes it, and the two have different
// ETags; fonts, already compressed, are not.
func TestStaticGzip(t *testing.T) {
	path := "/" + StaticDir() + "htmx.min.js"
	plain := serve(t, path, nil)
	zipped := serve(t, path, map[string]string{"Accept-Encoding": "gzip, deflate"})
	if zipped.Header().Get("Content-Encoding") != "gzip" || plain.Header().Get("Content-Encoding") != "" {
		t.Fatalf("Content-Encoding: gzip %q, plain %q", zipped.Header().Get("Content-Encoding"), plain.Header().Get("Content-Encoding"))
	}
	if !strings.Contains(zipped.Header().Get("Vary"), "Accept-Encoding") {
		t.Error("no Vary: Accept-Encoding")
	}
	if zipped.Header().Get("ETag") == plain.Header().Get("ETag") {
		t.Error("gzipped and plain share an ETag")
	}
	zr, err := gzip.NewReader(zipped.Body)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(zr)
	if !bytes.Equal(got, plain.Body.Bytes()) || zipped.Body.Len() >= plain.Body.Len() {
		t.Errorf("gzipped body: %d bytes unzipping to %d, plain %d", zipped.Body.Len(), len(got), plain.Body.Len())
	}
	if rec := serve(t, path, map[string]string{"Accept-Encoding": "gzip;q=0"}); rec.Header().Get("Content-Encoding") != "" {
		t.Error("gzip sent when refused with q=0")
	}
	if rec := serve(t, "/"+SizedDir(1280, 800)+"lcars.compat.css", map[string]string{"Accept-Encoding": "gzip"}); rec.Header().Get("Content-Encoding") != "gzip" {
		t.Error("sized sheet not gzipped")
	}
	font := serve(t, "/"+StaticDir()+"Antonio-Bold.woff2", map[string]string{"Accept-Encoding": "gzip"})
	if font.Header().Get("Content-Encoding") != "" || font.Header().Get("Content-Type") != "font/woff2" {
		t.Errorf("font: Content-Encoding %q, Content-Type %q", font.Header().Get("Content-Encoding"), font.Header().Get("Content-Type"))
	}
}

// A sized sheet's fonts, one directory up, are under the same release's
// directory, so they are kept too.
func TestSizedFontsVersioned(t *testing.T) {
	css := serve(t, "/"+SizedDir(1280, 800)+"lcars.compat.css", nil).Body.String()
	if !strings.Contains(css, "url('../Antonio-Bold.woff2')") {
		t.Fatal("sized sheet's font isn't one directory up")
	}
	if !strings.HasSuffix(SizedDir(1280, 800), "/1280x800/") || !strings.HasPrefix(SizedDir(1280, 800), StaticDir()) {
		t.Errorf("SizedDir %q isn't under StaticDir %q", SizedDir(1280, 800), StaticDir())
	}
	if rec := serve(t, "/_/static/nothing.js", nil); rec.Code != http.StatusNotFound {
		t.Errorf("missing file: %d", rec.Code)
	}
	if rec := serve(t, "/_/static/", nil); rec.Code != http.StatusNotFound {
		t.Errorf("directory listing: %d, want 404", rec.Code)
	}
}

package server

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func gunzip(t *testing.T, b []byte) []byte {
	t.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func fetch(h http.Handler, target string, gz bool) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, target, nil)
	if gz {
		r.Header.Set("Accept-Encoding", "gzip, deflate")
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// Pages and drawings are gzipped for a browser that takes gzip, to the same
// bytes it would get plain; small answers, and browsers that don't take
// gzip, get them plain.
func TestCompressResponses(t *testing.T) {
	h := exampleServer(t).Handler()
	for _, c := range []struct {
		target string
		gzip   bool
	}{
		{"/ex/ops", true},
		{"/ex/_/cells/history-chart1?w=800&h=300", true},
		{"/healthz", false}, // under gzipMin
	} {
		plain := fetch(h, c.target, false)
		if plain.Code != http.StatusOK || plain.Header().Get("Content-Encoding") != "" {
			t.Fatalf("%s plain: %d %q", c.target, plain.Code, plain.Header().Get("Content-Encoding"))
		}
		w := fetch(h, c.target, true)
		if w.Code != http.StatusOK {
			t.Fatalf("%s: status %d", c.target, w.Code)
		}
		if got := w.Header().Get("Content-Encoding") == "gzip"; got != c.gzip {
			t.Errorf("%s: gzipped %v, want %v", c.target, got, c.gzip)
			continue
		}
		if !c.gzip {
			continue
		}
		if !strings.Contains(w.Header().Get("Vary"), "Accept-Encoding") || !strings.Contains(plain.Header().Get("Vary"), "Accept-Encoding") {
			t.Errorf("%s: Vary %q and %q", c.target, w.Header().Get("Vary"), plain.Header().Get("Vary"))
		}
		if w.Header().Get("Content-Type") != plain.Header().Get("Content-Type") {
			t.Errorf("%s: Content-Type %q, plain %q", c.target, w.Header().Get("Content-Type"), plain.Header().Get("Content-Type"))
		}
		if body := gunzip(t, w.Body.Bytes()); !bytes.Equal(body, plain.Body.Bytes()) {
			t.Errorf("%s: %d bytes once gunzipped, %d plain", c.target, len(body), plain.Body.Len())
		}
		if w.Body.Len()*2 > plain.Body.Len() {
			t.Errorf("%s: %d bytes gzipped from %d", c.target, w.Body.Len(), plain.Body.Len())
		}
	}
}

// A static file keeps its own gzip and ETag, and a range of it is sent as
// it is: neither is gzipped again.
func TestCompressLeavesStaticFiles(t *testing.T) {
	h := exampleServer(t).Handler()
	plain := fetch(h, "/_/static/htmx.min.js", false)
	w := fetch(h, "/_/static/htmx.min.js", true)
	if w.Header().Get("Content-Encoding") != "gzip" || w.Header().Get("ETag") == "" {
		t.Fatalf("headers %v", w.Header())
	}
	if body := gunzip(t, w.Body.Bytes()); !bytes.Equal(body, plain.Body.Bytes()) {
		t.Errorf("gunzipped once: %d bytes, plain %d", len(body), plain.Body.Len())
	}
	r := httptest.NewRequest(http.MethodGet, "/_/static/htmx.min.js", nil)
	r.Header.Set("Range", "bytes=0-1999")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusPartialContent || w.Header().Get("Content-Encoding") != "" || w.Body.Len() != 2000 {
		t.Errorf("range: %d %q, %d bytes", w.Code, w.Header().Get("Content-Encoding"), w.Body.Len())
	}
}

// A response flushed part way is gzipped up to there, and the rest
// follows; an error page or a response flushed before gzipMin goes plain.
func TestGzipWriter(t *testing.T) {
	big := strings.Repeat("<div class=\"cell\">readout</div>\n", 100)
	for _, c := range []struct {
		name    string
		handler http.HandlerFunc
		gzip    bool
		body    string
	}{
		{"flushed", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			io.WriteString(w, big)
			http.NewResponseController(w).Flush()
			io.WriteString(w, "end")
		}, true, big + "end"},
		{"sniffed", func(w http.ResponseWriter, r *http.Request) {
			io.WriteString(w, "<!DOCTYPE html>"+big)
		}, true, "<!DOCTYPE html>" + big},
		{"not found", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
			io.WriteString(w, big)
		}, false, big},
		{"flushed early", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			io.WriteString(w, "<p>")
			http.NewResponseController(w).Flush()
			io.WriteString(w, big)
		}, false, "<p>" + big},
		{"stream", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			io.WriteString(w, big)
		}, false, big},
		{"sound", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "audio/mpeg")
			io.WriteString(w, big)
		}, false, big},
	} {
		w := fetch(compress(c.handler), "/", true)
		gz := w.Header().Get("Content-Encoding") == "gzip"
		if gz != c.gzip {
			t.Errorf("%s: gzipped %v, want %v", c.name, gz, c.gzip)
			continue
		}
		body := w.Body.Bytes()
		if gz {
			body = gunzip(t, body)
			if w.Header().Get("Content-Type") != "text/html; charset=utf-8" {
				t.Errorf("%s: Content-Type %q", c.name, w.Header().Get("Content-Type"))
			}
		}
		if string(body) != c.body {
			t.Errorf("%s: body of %d bytes, want %d", c.name, len(body), len(c.body))
		}
	}
}

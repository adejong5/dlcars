package server

import (
	"compress/gzip"
	"net/http"
	"strings"
	"sync"

	"github.com/adejong5/dlcars/internal/render"
)

// gzipMin is the smallest response worth gzipping: below it, the saving is
// a few hundred bytes at most, and the gzip header and the work cost more.
const gzipMin = 1024

// gzipWriters keeps gzip writers between responses: each holds most of a
// megabyte, too much to make for every request.
var gzipWriters = sync.Pool{New: func() any {
	w, _ := gzip.NewWriterLevel(nil, gzip.DefaultCompression)
	return w
}}

// compress gzips a response when the browser takes gzip and the response
// gains from it: a whole (200) answer of text, SVG, JSON or JavaScript of
// gzipMin bytes or more. Pages, fragments, chart and slider drawings and
// pictures' SVG files are; small fragments, sounds, other images and the
// event stream are not. Static files
// arrive already gzipped (render.Static) and pass through, as does
// anything with an ETag or a range, whose bytes are fixed.
//
// The event stream stays plain: a gzip writer held open for each stream
// would take most of a megabyte per console, more than its events save.
// Home Assistant's ingress takes Accept-Encoding off the requests it
// passes on and compresses at its own end (but never an event stream), so
// behind it nothing is gzipped here.
//
// The admin port (AdminHandler) doesn't gzip: its pages hold the Consoles
// page's codes, and gzip over HTTPS can let a watcher of the encrypted
// lengths guess at such secrets (BREACH). The admin's browser gains little.
func compress(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			next.ServeHTTP(w, r)
			return
		}
		cw := &gzipWriter{ResponseWriter: w, gzip: render.AcceptsGzip(r)}
		next.ServeHTTP(cw, r)
		cw.close()
	})
}

// gzipWriter holds a response's first gzipMin bytes, then chooses whether
// to gzip it: when the response ends or is flushed sooner, it goes plain.
type gzipWriter struct {
	http.ResponseWriter
	gzip    bool   // the browser takes gzip
	status  int    // 0 until WriteHeader or Write
	buf     []byte // written before the choice
	decided bool
	gz      *gzip.Writer // the body's writer once chosen; nil: plain
}

func (g *gzipWriter) WriteHeader(code int) {
	switch {
	case g.decided || code < 200:
		g.ResponseWriter.WriteHeader(code) // a 1xx, or the server's complaint
	case g.status == 0:
		g.status = code
	}
}

func (g *gzipWriter) Write(p []byte) (int, error) {
	if g.decided {
		return g.body(p)
	}
	if g.status == 0 {
		g.status = http.StatusOK
	}
	g.buf = append(g.buf, p...)
	if len(g.buf) < gzipMin {
		return len(p), nil
	}
	if err := g.decide(); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (g *gzipWriter) body(p []byte) (int, error) {
	if g.gz != nil {
		return g.gz.Write(p)
	}
	return g.ResponseWriter.Write(p)
}

// decide sends the header, gzipped or not, and what's held.
func (g *gzipWriter) decide() error {
	g.decided = true
	if g.status == 0 {
		g.status = http.StatusOK
	}
	h := g.Header()
	if h.Get("Content-Type") == "" && len(g.buf) > 0 {
		h.Set("Content-Type", http.DetectContentType(g.buf)) // as net/http would
	}
	if h.Get("Content-Encoding") == "" && h.Get("ETag") == "" && h.Get("Content-Range") == "" &&
		compressible(h.Get("Content-Type")) {
		if !strings.Contains(h.Get("Vary"), "Accept-Encoding") {
			h.Add("Vary", "Accept-Encoding")
		}
		if g.gzip && g.status == http.StatusOK && len(g.buf) >= gzipMin {
			h.Set("Content-Encoding", "gzip")
			h.Del("Content-Length")
			g.gz = gzipWriters.Get().(*gzip.Writer)
			g.gz.Reset(g.ResponseWriter)
		}
	}
	g.ResponseWriter.WriteHeader(g.status)
	buf := g.buf
	g.buf = nil
	if len(buf) == 0 {
		return nil
	}
	_, err := g.body(buf)
	return err
}

// FlushError sends what's written so far; http.ResponseController's Flush
// calls it.
func (g *gzipWriter) FlushError() error {
	if !g.decided {
		if err := g.decide(); err != nil {
			return err
		}
	}
	if g.gz != nil {
		if err := g.gz.Flush(); err != nil {
			return err
		}
	}
	return http.NewResponseController(g.ResponseWriter).Flush()
}

func (g *gzipWriter) Flush() { _ = g.FlushError() }

// Unwrap lets http.ResponseController reach the connection's deadlines.
func (g *gzipWriter) Unwrap() http.ResponseWriter { return g.ResponseWriter }

// close ends the response: what's still held goes plain.
func (g *gzipWriter) close() {
	if !g.decided && g.status != 0 {
		_ = g.decide()
	}
	if g.gz != nil {
		_ = g.gz.Close()
		g.gz.Reset(nil)
		gzipWriters.Put(g.gz)
		g.gz = nil
	}
}

// compressible reports whether a response of this type shrinks when
// gzipped: text, SVG, JSON and JavaScript; not the event stream, which a
// browser reads as it arrives (see compress).
func compressible(ctype string) bool {
	t, _, _ := strings.Cut(ctype, ";")
	t = strings.ToLower(strings.TrimSpace(t))
	switch {
	case t == "text/event-stream":
		return false
	case strings.HasPrefix(t, "text/"):
		return true
	}
	switch t {
	case "image/svg+xml", "application/json", "application/javascript", "application/manifest+json":
		return true
	}
	return false
}

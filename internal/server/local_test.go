package server

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/adejong5/dlcars/internal/config"
	"github.com/adejong5/dlcars/internal/ha"
	"github.com/adejong5/dlcars/internal/render"
	"github.com/adejong5/dlcars/internal/site"
)

// wwwSource is the mock with a www folder the test fills.
type wwwSource struct {
	*ha.MockSource
	mu    sync.Mutex
	files map[string]string // path → content
	asked []string
}

func (w *wwwSource) File(_ context.Context, ref, etag string, _ int64) (ha.File, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.asked = append(w.asked, ref+" "+etag)
	data, ok := w.files[ref]
	if !ok {
		return ha.File{}, errorString("Home Assistant answered 404 Not Found")
	}
	tag := `"` + data[len(data)-12:] + `"`
	if etag == tag {
		return ha.File{}, ha.ErrNotModified
	}
	return ha.File{Data: []byte(data), Type: "image/svg+xml", ETag: tag}, nil
}

func (w *wwwSource) set(p, data string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.files[p] = data
}

type errorString string

func (e errorString) Error() string { return string(e) }

// A /local/ image is fetched when its site loads and served from the
// server; until it arrives the picture is empty, and a change reloads the
// pages. A file Home Assistant doesn't serve is the site's warning.
func TestLocalPicture(t *testing.T) {
	src := &wwwSource{MockSource: ha.NewMock(), files: map[string]string{"/local/deck.svg": deckSVG}}
	rnd, err := render.New(false)
	if err != nil {
		t.Fatal(err)
	}
	srv := New(config.Config{Mock: true}, slog.New(slog.NewTextHandler(io.Discard, nil)), src, rnd)
	t.Cleanup(srv.Close)
	srv.local.started = true // the test refreshes, not the fetcher
	dir := t.TempDir()
	path := filepath.Join(dir, "pics.yaml")
	os.WriteFile(path, []byte(`
pages:
  - slug: plan
    title: Plan
    columns:
      - - type: picture
          image: /local/deck.svg
          height: 5rem
        - type: picture
          image: /local/gone.svg
`), 0o644)
	st, err := site.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	h := srv.Handler()
	page := func() string { return get(t, h, "/pics/plan", nil) }

	srv.SetSite("pics", path, st)
	srv.refreshLocals() // as the fetcher does on the kick
	body := page()
	img := srv.localImage("/local/deck.svg")
	if img == nil {
		t.Fatal("not fetched")
	}
	mustContain(t, body, `background-image:url(_/image/`+img.Name+`)`, `<div class="picture-none" aria-hidden="true"></div>`)
	if got := get(t, h, "/pics/_/image/"+img.Name, nil); got != deckSVG {
		t.Errorf("served %q", got)
	}
	warn := srv.siteList()[0].Warnings
	if len(warn) != 1 || !strings.HasSuffix(warn[0], `pics.yaml:9: image "/local/gone.svg": Home Assistant answered 404 Not Found`) {
		t.Errorf("warnings: %q", warn)
	}

	// The next check asks with the ETag, and a change reloads the pages.
	ch := make(chan string, 4)
	srv.mu.Lock()
	srv.streams[ch] = stream{site: "pics"}
	srv.mu.Unlock()
	srv.refreshLocals()
	select {
	case ev := <-ch:
		t.Fatalf("unchanged, yet %s", ev)
	default:
	}
	changed := strings.Replace(deckSVG, "orange", "violet", 1)
	src.set("/local/deck.svg", changed)
	src.set("/local/gone.svg", deckSVG)
	srv.refreshLocals()
	select {
	case ev := <-ch:
		if ev != evReload {
			t.Errorf("sent %s", ev)
		}
	case <-time.After(time.Second):
		t.Fatal("no reload")
	}
	if srv.localImage("/local/deck.svg").Name == img.Name || len(srv.siteList()[0].Warnings) != 0 {
		t.Error("not refreshed")
	}
	src.mu.Lock()
	asked := strings.Join(src.asked, "|")
	src.mu.Unlock()
	if !strings.Contains(asked, `/local/deck.svg "`+deckSVG[len(deckSVG)-12:]+`"`) {
		t.Errorf("asked %s", asked)
	}

	// Home Assistant failing keeps the last good copy, which another site
	// can't get.
	src.set("/local/deck.svg", "not an svg at all")
	srv.refreshLocals()
	name := srv.localImage("/local/deck.svg").Name
	if got := get(t, h, "/pics/_/image/"+name, nil); got != changed {
		t.Errorf("served %q", got)
	}
	ex, err := site.LoadFile("../../examples/site.yaml")
	if err != nil {
		t.Fatal(err)
	}
	srv.SetSite("ex", "site.yaml", ex)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/ex/_/image/"+name, nil))
	if rr.Code != http.StatusNotFound {
		t.Errorf("another site: %d", rr.Code)
	}
}

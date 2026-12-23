// Package clouds follows the whole Earth's clouds as seen from orbit, for
// weather sections' planets (internal/globe): Cloudy Marble's map of them,
// made again every 3 hours from weather satellites' pictures. The server
// fetches it, once for every page, only while a site has a weather
// section with live clouds, and at the width the sites' planets need
// (Widths).
package clouds

import (
	"bytes"
	"context"
	"fmt"
	"image/png"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/adejong5/dlcars/internal/globe"
)

// Widths are the widths, in pixels, the map is fetched at, smallest first;
// each map is half as tall. A map 4096 wide would decode to a 32 MB
// picture, too much for a small server beside Home Assistant (decisions/0001).
var Widths = []int{1024, 2048}

// How often the follower asks whether there's a new map (a request that
// gets one only when there is), and how long it waits after one fails.
const (
	every    = 30 * time.Minute
	retry    = 5 * time.Minute
	maxBytes = 8 << 20 // more than a 2048-wide map ever is
)

// Follower keeps the latest map, at the widest width a site wants.
type Follower struct {
	base   string
	client *http.Client
	log    *slog.Logger

	mu    sync.Mutex
	sites map[string]int // the width each site wants

	m      atomic.Pointer[globe.CloudMap]
	poke   chan struct{}
	cancel context.CancelFunc
	done   chan struct{}
}

// New starts a follower of the maps at base: <base>/<w>x<h>/clouds-alpha.png,
// gray and alpha, the alpha how much cloud hides the ground
// (config.CloudsBase). Close stops it.
func New(base string, log *slog.Logger) *Follower {
	ctx, cancel := context.WithCancel(context.Background())
	client := &http.Client{Timeout: 2 * time.Minute,
		// the map is where it's asked for, or isn't fetched: a redirect
		// could send the server's requests anywhere
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	f := &Follower{base: base, client: client, log: log,
		sites: map[string]int{}, poke: make(chan struct{}, 1), cancel: cancel, done: make(chan struct{})}
	go f.run(ctx)
	return f
}

// SetSite makes width the map's width a site wants, of Widths: 0 none,
// for a site without weather sections. A wider map than any site has
// wanted is fetched at once.
func (f *Follower) SetSite(name string, width int) {
	if f == nil {
		return
	}
	f.mu.Lock()
	if width == 0 {
		delete(f.sites, name)
	} else {
		f.sites[name] = width
	}
	f.mu.Unlock()
	select {
	case f.poke <- struct{}{}:
	default:
	}
}

// Map is the latest map, or nil before one has come or while no site
// wants one.
func (f *Follower) Map() *globe.CloudMap {
	if f == nil {
		return nil
	}
	return f.m.Load()
}

// Close stops the follower.
func (f *Follower) Close() {
	if f == nil {
		return
	}
	f.cancel()
	<-f.done
}

// want is the widest width a site wants; 0 none.
func (f *Follower) want() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	w := 0
	for _, sw := range f.sites {
		w = max(w, sw)
	}
	return w
}

func (f *Follower) run(ctx context.Context) {
	defer close(f.done)
	var etag string // the map's, to ask for it only when it has changed
	wait := time.NewTimer(every)
	defer wait.Stop()
	for {
		poked := false
		select {
		case <-ctx.Done():
			return
		case <-f.poke:
			poked = true
		case <-wait.C:
		}
		w, cur := f.want(), f.m.Load()
		if poked && (w == 0) == (cur == nil) && (cur == nil || cur.W == w) {
			continue // as it was: the timer goes on
		}
		next := every
		if w == 0 {
			f.m.Store(nil) // none to keep in memory
			etag = ""
		} else {
			if cur == nil || cur.W != w {
				etag = "" // another width: fetch it whole
			}
			m, tag, err := f.fetch(ctx, w, etag)
			switch {
			case err != nil:
				if ctx.Err() != nil {
					return
				}
				f.log.Warn("clouds: fetch the map", "width", w, "err", err)
				next = retry
			case m != nil:
				f.m.Store(m)
				etag = tag
				f.log.Debug("clouds: new map", "width", w, "seen", m.Time)
			}
		}
		if !wait.Stop() {
			select {
			case <-wait.C:
			default:
			}
		}
		wait.Reset(next)
	}
}

// fetch fetches the map w wide: nil when it is still the one etag names.
func (f *Follower) fetch(ctx context.Context, w int, etag string) (*globe.CloudMap, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/%dx%d/clouds-alpha.png", f.base, w, w/2), nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", "Duotronic-LCARS")
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	resp, err := f.client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNotModified:
		return nil, etag, nil
	case http.StatusOK:
	default:
		return nil, "", fmt.Errorf("%s", resp.Status)
	}
	if ct, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type")); ct != "image/png" {
		return nil, "", fmt.Errorf("the map is %q, not a PNG", ct)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, "", err
	}
	if len(b) > maxBytes {
		return nil, "", fmt.Errorf("the map is over %d bytes", maxBytes)
	}
	// The header says how big a picture decoding makes: only the size
	// asked for is decoded.
	cfg, err := png.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return nil, "", err
	}
	if cfg.Width != w || cfg.Height != w/2 {
		return nil, "", fmt.Errorf("the map is %dx%d, not %dx%d", cfg.Width, cfg.Height, w, w/2)
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, "", err
	}
	seen, err := http.ParseTime(resp.Header.Get("Last-Modified"))
	if err != nil {
		seen = time.Now()
	}
	m, err := globe.NewCloudMap(img, seen.UTC())
	if err != nil {
		return nil, "", err
	}
	return m, resp.Header.Get("ETag"), nil
}

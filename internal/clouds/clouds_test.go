package clouds

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"image"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// mapServer serves maps of each width, tagged with their version, and
// counts what it is asked for.
type mapServer struct {
	mu      sync.Mutex
	version int
	gets    []string // the paths, and "304" for each answered so
}

func (s *mapServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tag := fmt.Sprintf(`"v%d"`, s.version)
	if r.Header.Get("If-None-Match") == tag {
		s.gets = append(s.gets, "304")
		w.WriteHeader(http.StatusNotModified)
		return
	}
	var width int
	if _, err := fmt.Sscanf(r.URL.Path, "/%dx", &width); err != nil {
		http.NotFound(w, r)
		return
	}
	s.gets = append(s.gets, r.URL.Path)
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, width, width/2)))
	w.Header().Set("ETag", tag)
	w.Header().Set("Last-Modified", time.Date(2026, 12, 1, 3*s.version, 0, 0, 0, time.UTC).Format(http.TimeFormat))
	_, _ = w.Write(b.Bytes())
}

// eventually waits for cond, five seconds at most.
func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for range 1000 {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal(what)
}

func TestFollower(t *testing.T) {
	ms := &mapServer{}
	ts := httptest.NewServer(ms)
	defer ts.Close()
	f := New(ts.URL, slog.New(slog.NewTextHandler(io.Discard, nil)))
	defer f.Close()

	if f.Map() != nil {
		t.Fatal("a map before a site wants one")
	}
	f.SetSite("ship", 64)
	eventually(t, "no map", func() bool { return f.Map() != nil })
	if m := f.Map(); m.W != 64 || !m.Time.Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("map %dx%d seen %v", m.W, m.H, m.Time)
	}

	// The widest a site wants, at once; and the narrower again when it goes.
	f.SetSite("shuttle", 128)
	eventually(t, "not widened", func() bool { return f.Map().W == 128 })
	f.SetSite("shuttle", 0)
	eventually(t, "not narrowed", func() bool { return f.Map().W == 64 })
	f.SetSite("ship", 64) // as it was: nothing fetched
	f.SetSite("ship", 0)
	eventually(t, "kept with no site", func() bool { return f.Map() == nil })

	ms.mu.Lock()
	defer ms.mu.Unlock()
	want := []string{"/64x32/clouds-alpha.png", "/128x64/clouds-alpha.png", "/64x32/clouds-alpha.png"}
	if fmt.Sprint(ms.gets) != fmt.Sprint(want) {
		t.Errorf("fetched %q, want %q", ms.gets, want)
	}
}

// Asked again, a map that hasn't changed isn't fetched again.
func TestFetchUnchanged(t *testing.T) {
	ms := &mapServer{}
	ts := httptest.NewServer(ms)
	defer ts.Close()
	f := &Follower{base: ts.URL, client: ts.Client()}
	m, tag, err := f.fetch(t.Context(), 64, "")
	if err != nil || m == nil || tag != `"v0"` {
		t.Fatalf("first: %v %q %v", m, tag, err)
	}
	if m, tag, err = f.fetch(t.Context(), 64, tag); err != nil || m != nil || tag != `"v0"` {
		t.Errorf("unchanged: %v %q %v", m, tag, err)
	}
	ms.mu.Lock()
	ms.version = 1
	ms.mu.Unlock()
	if m, tag, err = f.fetch(t.Context(), 64, tag); err != nil || m == nil || tag != `"v1"` {
		t.Errorf("changed: %v %q %v", m, tag, err)
	}
	if _, _, err = f.fetch(t.Context(), 128, ""); err != nil {
		t.Error(err)
	}
	if _, _, err = (&Follower{base: ts.URL + "/nowhere", client: ts.Client()}).fetch(t.Context(), 64, ""); err == nil {
		t.Error("a 404 is a map")
	}
}

// A map that isn't the one asked for isn't decoded: its header says how
// big it is, which a map could lie about to make the server run out of
// memory; and the server goes nowhere else for it.
func TestFetchRefuses(t *testing.T) {
	var huge bytes.Buffer
	_ = png.Encode(&huge, image.NewNRGBA(image.Rect(0, 0, 64, 32)))
	b := huge.Bytes()
	b[16], b[17], b[18], b[19] = 0, 1, 0, 0 // the header's width: 65536
	binary.BigEndian.PutUint32(b[29:33], crc32.ChecksumIEEE(b[12:29]))
	other := httptest.NewServer(&mapServer{})
	defer other.Close()
	mux := http.NewServeMux()
	mux.HandleFunc("/big/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(b)
	})
	mux.HandleFunc("/html/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<p>maintenance</p>"))
	})
	mux.HandleFunc("/moved/", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/64x32/clouds-alpha.png", http.StatusFound)
	})
	ts := httptest.NewServer(mux)
	defer ts.Close()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	for _, c := range []struct{ base, want string }{
		{"/big", "is 65536x32, not 64x32"},
		{"/html", "not a PNG"},
		{"/moved", "302"},
	} {
		f := New(ts.URL+c.base, log)
		_, _, err := f.fetch(t.Context(), 64, "")
		f.Close()
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", c.base, err, c.want)
		}
	}
}

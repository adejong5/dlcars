package ha

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// File sends the path escaped and the query as it is, asks with the ETag
// it has, and refuses what isn't a path or is too large.
func TestFileFetch(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.URL.EscapedPath()+"?"+r.URL.RawQuery+" "+r.Header.Get("If-None-Match"))
		if r.Header.Get("Authorization") != "" {
			t.Errorf("%s: sent credentials", r.URL)
		}
		switch {
		case r.URL.Path == "/local/moved.svg":
			http.Redirect(w, r, "/local/deck.svg", http.StatusFound)
		case r.URL.Path == "/local/gone.svg":
			http.NotFound(w, r)
		case r.Header.Get("If-None-Match") == `"v1"`:
			w.WriteHeader(http.StatusNotModified)
		default:
			w.Header().Set("ETag", `"v1"`)
			w.Header().Set("Content-Type", "image/svg+xml")
			w.Write([]byte("<svg/>"))
		}
	}))
	defer srv.Close()
	c := testClient()
	c.HTTPBase = srv.URL
	ctx := context.Background()

	f, err := c.File(ctx, "/local/deck one.svg", "", 100)
	if err != nil || string(f.Data) != "<svg/>" || f.ETag != `"v1"` || f.Type != "image/svg+xml" {
		t.Fatalf("%+v %v", f, err)
	}
	if _, err := c.File(ctx, "/api/image_proxy/image.door?token=abc", `"v1"`, 100); !errors.Is(err, ErrNotModified) {
		t.Errorf("with a current ETag: %v", err)
	}
	if _, err := c.File(ctx, "/local/moved.svg", "", 100); err == nil || !strings.Contains(err.Error(), "302") {
		t.Errorf("a redirect is followed: %v", err)
	}
	if _, err := c.File(ctx, "/local/gone.svg", "", 100); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("a file not there: %v", err)
	}
	if _, err := c.File(ctx, "/local/deck.svg", "", 3); err == nil {
		t.Error("a file larger than max")
	}
	for _, ref := range []string{"local/deck.svg", "//elsewhere.example/deck.svg", "https://elsewhere.example/deck.svg"} {
		if _, err := c.File(ctx, ref, "", 100); err == nil {
			t.Errorf("%s: fetched", ref)
		}
	}
	want := []string{"/local/deck%20one.svg? ", `/api/image_proxy/image.door?token=abc "v1"`, "/local/moved.svg? ", "/local/gone.svg? ", "/local/deck.svg? "}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("sent %q", got)
	}
}

// The mock makes up a picture of the type a www file's extension names,
// answers not modified to its own ETag, and has nothing else.
func TestMockFile(t *testing.T) {
	m := NewMock()
	ctx := context.Background()
	for ext, ctype := range map[string]string{".svg": "image/svg+xml", ".png": "image/png", ".jpg": "image/jpeg", ".gif": "image/gif"} {
		f, err := m.File(ctx, "/local/deck"+ext, "", 1<<20)
		if err != nil || f.Type != ctype || f.ETag == "" {
			t.Fatalf("%s: %+v %v", ext, f.Type, err)
		}
		if ext != ".svg" && http.DetectContentType(f.Data) != ctype {
			t.Errorf("%s: sniffs as %s", ext, http.DetectContentType(f.Data))
		}
		if _, err := m.File(ctx, "/local/deck"+ext, f.ETag, 1<<20); !errors.Is(err, ErrNotModified) {
			t.Errorf("%s: %v", ext, err)
		}
	}
	if f, err := m.File(ctx, "/api/image_proxy/image.door?token=1", "", 1<<20); err != nil || f.Type != "image/png" {
		t.Errorf("an entity's picture: %v", err)
	}
	for _, ref := range []string{"/local/deck.bmp", "/api/states", "/api/camera_proxy/camera.drive", "/api/image_proxy/image.door?width=1"} {
		if _, err := m.File(ctx, ref, "", 1<<20); err == nil {
			t.Errorf("%s: made up", ref)
		}
	}
}

// TestFileFetchErrorToken: a request that fails names the path it asked
// for, not its query, which may carry an entity's token.
func TestFileFetchErrorToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	base := srv.URL
	srv.Close() // nothing listens there now
	_, err := FetchFile(context.Background(), base, "/api/camera_proxy/camera.door?token=s3cret&width=1", "", 1<<20)
	if err == nil || strings.Contains(err.Error(), "s3cret") || !strings.Contains(err.Error(), "/api/camera_proxy/camera.door") {
		t.Errorf("connection refused: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = FetchFile(ctx, "http://192.0.2.1", "/api/image_proxy/image.door?token=s3cret", "", 1<<20)
	if err == nil || strings.Contains(err.Error(), "s3cret") || !errors.Is(err, context.Canceled) {
		t.Errorf("canceled: %v", err)
	}
	_, err = FetchFile(context.Background(), base, "api/camera_proxy/camera.door?token=s3cret", "", 1<<20)
	if err == nil || strings.Contains(err.Error(), "s3cret") {
		t.Errorf("not a path: %v", err)
	}
}

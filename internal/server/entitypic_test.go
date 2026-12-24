package server

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/adejong5/dlcars/internal/ha"
	"github.com/adejong5/dlcars/internal/render"
	"github.com/adejong5/dlcars/internal/site"
)

const entityPicSite = `
pages:
  - path: door
    title: Front door
    columns:
      - - type: picture
          image_entity: camera.drive
          height: 8rem
          fit_mode: cover
          tap_action: { action: navigate, navigation_path: /crew }
        - type: picture
          heading: Crew
          image_entity: person.ada
          alt_text: Ada
          frame: picture
        - type: picture
          image_entity: image.door
  - path: crew
    title: Crew
    columns:
      - - type: cells
          items:
            - { entity: sensor.demo_temperature }
`

// An entity's picture is in a slot of its own on the page, at an address
// the server fetches from Home Assistant; a press opens the page its
// tap_action names.
func TestEntityPicture(t *testing.T) {
	st, err := site.Parse("pics.yaml", []byte(entityPicSite))
	if err != nil {
		t.Fatal(err)
	}
	srv := exampleServer(t)
	srv.SetSite("pics", "pics.yaml", st)
	h := srv.Handler()
	body := get(t, h, "/pics/door", nil)
	mustContain(t, body,
		`<a class="picture-link" href="crew" aria-label="Crew"><div class="picture-slot" id="door-pic0" sse-swap="door-pic0"><div class="picture-box fit-cover" aria-hidden="true" data-src="_/picture/camera.drive?v=`,
		`" style="height:8rem"></div></div></a>`,
		`<div class="pf-holder"><div class="picture-slot" id="door-pic1" sse-swap="door-pic1"><img class="picture-img" src="_/picture/person.ada?v=`)
	src := regexp.MustCompile(`_/picture/person\.ada\?v=[0-9a-f]{8}`).FindString(body)
	if src == "" {
		t.Fatal("no address for the person's picture")
	}

	for path, want := range map[string]string{
		"/pics/" + src:                       "image/svg+xml",
		"/pics/_/picture/camera.drive":       "image/png",
		"/pics/_/picture/camera.drive?w=640": "image/png",
		"/pics/_/picture/camera.other":       "",
		"/ex/_/picture/camera.drive":         "",
		"/pics/_/picture/light.bridge":       "",
	} {
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
		switch {
		case want == "" && rr.Code != http.StatusNotFound:
			t.Errorf("%s: %d, want 404", path, rr.Code)
		case want != "" && (rr.Code != http.StatusOK || rr.Header().Get("Content-Type") != want):
			t.Errorf("%s: %d %s, want %s", path, rr.Code, rr.Header().Get("Content-Type"), want)
		case want != "":
			if rr.Header().Get("Content-Security-Policy") != imageCSP {
				t.Errorf("%s: no CSP", path)
			}
			cache := "private, max-age=31536000"
			if strings.Contains(path, "camera.") {
				cache = "no-store" // a frame every 10 seconds isn't written to a console's disk
			}
			if got := rr.Header().Get("Cache-Control"); got != cache {
				t.Errorf("%s: Cache-Control %q, want %q", path, got, cache)
			}
			again := httptest.NewRequest(http.MethodGet, path, nil)
			again.Header.Set("If-None-Match", rr.Header().Get("ETag"))
			rr2 := httptest.NewRecorder()
			h.ServeHTTP(rr2, again)
			if rr2.Code != http.StatusNotModified {
				t.Errorf("%s again: %d, want 304", path, rr2.Code)
			}
		}
	}

	// A camera's frame is kept for each width asked for.
	for _, id := range []string{"camera.drive@640", "camera.drive@1280"} {
		if srv.pics.pics[id] == nil {
			t.Errorf("no frame kept for %s", id)
		}
	}

	// An image entity that changes gets a new address on the stream. A
	// person whose state changes keeps theirs, sent once at most.
	ts := httptest.NewServer(h)
	defer ts.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/pics/_/sse?boot="+render.BootID()+"&page=door", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	rd := bufio.NewReader(resp.Body)
	rd.ReadString('\n') // ": connected"
	next := func(want string) string {
		t.Helper()
		for {
			line, err := rd.ReadString('\n')
			if err != nil {
				t.Fatalf("%s never came: %v", want, err)
			}
			if ev, ok := strings.CutPrefix(strings.TrimSpace(line), "event: "); ok && strings.HasPrefix(ev, "door-pic") && ev != "door-pic0" { // door-pic0: the camera, every cameraEvery
				data, _ := rd.ReadString('\n')
				if ev != want {
					t.Fatalf("event %s before %s: %s", ev, want, data)
				}
				return data
			}
		}
	}
	set := func(id, state string) {
		srv.src.CallService(strings.Split(id, ".")[0], "set_value", map[string]any{"value": state}, map[string]any{"entity_id": id})
	}
	set("person.ada", "bridge")
	if data := next("door-pic1"); !strings.Contains(data, src) {
		t.Errorf("the person's address changed: %s (was %s)", data, src)
	}
	set("person.ada", "engineering")
	img := regexp.MustCompile(`_/picture/image\.door\?v=[0-9a-f]{8}`).FindString(body)
	set("image.door", "2026-12-11T10:00:00+00:00")
	if data := next("door-pic2"); !strings.Contains(data, `_/picture/image.door?v=`) || strings.Contains(data, img) {
		t.Errorf("the image entity's new address: %s (was %s)", data, img)
	}
}

// An entity's picture is fetched at its entity_picture, with the token
// for that entity in it, never the server's; a camera's at the width a
// console asks for. Its key leaves the token out, as the token changes and the
// picture doesn't.
func TestPictureRef(t *testing.T) {
	for _, c := range []struct {
		st       ha.State
		ref, key string
	}{
		{ha.State{EntityID: "camera.drive", Attributes: map[string]any{"entity_picture": "/api/camera_proxy/camera.drive?token=abc"}},
			"/api/camera_proxy/camera.drive?token=abc&width=1280&height=720", "/api/camera_proxy/camera.drive?height=720&width=1280"},
		{ha.State{EntityID: "camera.yard", Attributes: map[string]any{"entity_picture": "/local/yard.jpg"}},
			"/local/yard.jpg?width=1280&height=720", "/local/yard.jpg?height=720&width=1280"},
		{ha.State{EntityID: "image.door", Attributes: map[string]any{"entity_picture": "/api/image_proxy/image.door?token=abc"}},
			"/api/image_proxy/image.door?token=abc", "/api/image_proxy/image.door"},
		{ha.State{EntityID: "person.ada", Attributes: map[string]any{"entity_picture": "/api/image/serve/1a2b/512x512"}},
			"/api/image/serve/1a2b/512x512", "/api/image/serve/1a2b/512x512"},
		{ha.State{EntityID: "person.ada", Attributes: map[string]any{"entity_picture": "https://example.invalid/ada.png"}}, "", ""},
		{ha.State{EntityID: "person.ada", Attributes: map[string]any{"entity_picture": "//example.invalid/ada.png"}}, "", ""},
		{ha.State{EntityID: "camera.drive", Attributes: map[string]any{}}, "", ""},
	} {
		if ref, key := pictureRef(c.st, 1280); ref != c.ref || key != c.key {
			t.Errorf("%s %v: %q %q, want %q %q", c.st.EntityID, c.st.Attributes, ref, key, c.ref, c.key)
		}
	}
}

// A camera's frame is asked for at one of cameraWidths, at 16:9, and kept
// apart for each: consoles showing it at one size share a fetch.
func TestCameraWidth(t *testing.T) {
	for in, want := range map[string]int{"320": 320, "640": 640, "960": 960, "1280": 1280, "": 1280, "500": 1280, "4096": 1280, "x": 1280} {
		if got := cameraWidth(in); got != want {
			t.Errorf("w=%q: %d, want %d", in, got, want)
		}
	}
	st := ha.State{EntityID: "camera.drive", Attributes: map[string]any{"entity_picture": "/api/camera_proxy/camera.drive?token=abc"}}
	if ref, _ := pictureRef(st, 640); ref != "/api/camera_proxy/camera.drive?token=abc&width=640&height=360" {
		t.Errorf("at 640: %s", ref)
	}
}

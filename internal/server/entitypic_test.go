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

	"github.com/adejong5/dlcars/internal/render"
	"github.com/adejong5/dlcars/internal/site"
)

const entityPicSite = `
pages:
  - slug: door
    title: Front door
    columns:
      - - type: picture
          image_entity: camera.drive
          height: 8rem
          fit: cover
          tap_action: { action: navigate, navigation_path: /crew }
        - type: picture
          heading: Crew
          image_entity: person.ada
          alt_text: Ada
          frame: picture
  - slug: crew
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
		`<a class="picture-link" href="crew" aria-label="Crew"><div class="picture-slot" sse-swap="door-pic0"><div class="picture-box fit-cover" aria-hidden="true" style="height:8rem;background-image:url(_/picture/camera.drive?v=`,
		`<div class="pf-holder"><div class="picture-slot" sse-swap="door-pic1"><img class="picture-img" src="_/picture/person.ada?v=`)
	src := regexp.MustCompile(`_/picture/person\.ada\?v=[0-9a-f]{8}`).FindString(body)
	if src == "" {
		t.Fatal("no address for the person's picture")
	}

	for path, want := range map[string]string{
		"/pics/" + src:                 "image/svg+xml",
		"/pics/_/picture/camera.drive": "image/png",
		"/pics/_/picture/camera.other": "",
		"/ex/_/picture/camera.drive":   "",
		"/pics/_/picture/light.bridge": "",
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
			again := httptest.NewRequest(http.MethodGet, path, nil)
			again.Header.Set("If-None-Match", rr.Header().Get("ETag"))
			rr2 := httptest.NewRecorder()
			h.ServeHTTP(rr2, again)
			if rr2.Code != http.StatusNotModified {
				t.Errorf("%s again: %d, want 304", path, rr2.Code)
			}
		}
	}

	// A person who changes gets a new address, on the stream.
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
	srv.src.CallService("person", "turn_on", nil, map[string]any{"entity_id": "person.ada"})
	for {
		line, err := rd.ReadString('\n')
		if err != nil {
			t.Fatalf("the picture's new address never came: %v", err)
		}
		if strings.TrimSpace(line) == "event: door-pic1" {
			data, _ := rd.ReadString('\n')
			if !strings.Contains(data, `src="_/picture/person.ada?v=`) || strings.Contains(data, src) {
				t.Errorf("new address: %s (was %s)", data, src)
			}
			return
		}
	}
}

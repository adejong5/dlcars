package server

import (
	"bufio"
	"bytes"
	"context"
	"image/png"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/adejong5/dlcars/internal/render"
	"github.com/adejong5/dlcars/internal/site"
)

const weatherSite = `
pages:
  - slug: w
    title: W
    columns:
      - - heading: Atmosphere
          type: weather
          entity: weather.demo_home
          alert: { entity: input_boolean.demo_alert }
        - type: weather
          entity: weather.demo_home
          show: [temperature]
          latitude: -33.9
          longitude: 151.2
`

func weatherServer(t *testing.T) *Server {
	t.Helper()
	st, err := site.Parse("t.yaml", []byte(weatherSite))
	if err != nil {
		t.Fatal(err)
	}
	srv := exampleServer(t)
	srv.SetSite("t", "t.yaml", st)
	return srv
}

// A weather section shows its entity, today's range from the mock's
// forecast and its alert; the planet is a picture of its own.
func TestWeatherPage(t *testing.T) {
	srv := weatherServer(t)
	srv.src.CallService("input_boolean", "turn_on", nil, map[string]any{"entity_id": "input_boolean.demo_alert"})
	page := get(t, srv.Handler(), "/t/w", nil)
	mustContain(t, page, `id="w-wx0" sse-swap="w-wx0"`, `id="w-wx1"`, `class="wx-globe" src="_/globe/w-wx0.png?v=`,
		`<span class="ro-label">Temp</span>`, `<span class="ro-unit">°F</span>`, `class="wx-range"`, `wx-alert wx-lv2`, `moderate`)
	if strings.Contains(page, "wx-lo\">----") {
		t.Error("no low: the forecast isn't followed")
	}
	// the second shows the temperature alone
	second := page[strings.Index(page, `id="w-wx1"`):]
	if strings.Contains(second, "wx-range") || strings.Contains(second, "wx-word") || strings.Contains(second, "Humidity") {
		t.Errorf("parts it doesn't show: %s", second[:min(len(second), 2000)])
	}
	mustContain(t, get(t, srv.Handler(), "/t/_/cells/w-wx0", nil), `class="wx-scan"`, `wx-alert wx-lv2`)

	// The planet: a PNG, kept for good at its address.
	src := regexp.MustCompile(`_/globe/w-wx0\.png\?v=[a-z0-9]+`).FindString(page)
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/t/"+src, nil))
	if rr.Code != http.StatusOK || rr.Header().Get("Content-Type") != "image/png" || !strings.Contains(rr.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("planet: %d %v", rr.Code, rr.Header())
	}
	img, err := png.Decode(bytes.NewReader(rr.Body.Bytes()))
	if err != nil || img.Bounds().Dx() != globeSize {
		t.Fatalf("planet: %v %v", err, img)
	}
	// another place, another picture
	if other := regexp.MustCompile(`_/globe/w-wx1\.png\?v=([a-z0-9]+)`).FindStringSubmatch(page); other == nil || strings.HasSuffix(src, other[1]) {
		t.Errorf("the second planet: %v", other)
	}
	rr = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/t/_/globe/w-wx9.png", nil))
	if rr.Code != http.StatusNotFound {
		t.Errorf("no such section: %d", rr.Code)
	}
}

// A change of the alert draws the section again.
func TestWeatherStream(t *testing.T) {
	srv := weatherServer(t)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/t/_/sse?boot="+render.BootID()+"&page=w", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	rd := bufio.NewReader(resp.Body)
	rd.ReadString('\n') // ": connected"
	srv.src.CallService("input_boolean", "turn_on", nil, map[string]any{"entity_id": "input_boolean.demo_alert"})
	for {
		line, err := rd.ReadString('\n')
		if err != nil {
			t.Fatalf("stream ended: %v", err)
		}
		if strings.TrimSpace(line) == "event: w-wx0" {
			data, _ := rd.ReadString('\n')
			mustContain(t, data, "wx-alert wx-lv2")
			return
		}
	}
}

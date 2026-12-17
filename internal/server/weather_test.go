package server

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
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
  - slug: l
    title: L
    columns:
      - - type: weather
          layout: compact
          entity: weather.demo_home
          alert: { entity: input_boolean.demo_alert }
        - type: weather
          layout: profile
          entity: weather.demo_home
          alert: { entity: input_boolean.demo_alert }
        - type: weather
          layout: frame
          entity: weather.demo_home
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
	mustContain(t, page, `id="w-wx0" sse-swap="w-wx0"`, `id="w-wx1"`, `class="wx-globe" id="w-wx0-g`, `hx-preserve src="_/globe/w-wx0.jpg?v=`,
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

	// The planet: a JPEG, kept for good at its address.
	src := regexp.MustCompile(`_/globe/w-wx0\.jpg\?v=[a-f0-9]+`).FindString(page)
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/t/"+src, nil))
	if rr.Code != http.StatusOK || rr.Header().Get("Content-Type") != "image/jpeg" || !strings.Contains(rr.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("planet: %d %v", rr.Code, rr.Header())
	}
	img, err := jpeg.Decode(bytes.NewReader(rr.Body.Bytes()))
	if err != nil || img.Bounds().Dx() != globeSize {
		t.Fatalf("planet: %v %v", err, img)
	}
	// a swap keeps the picture's element while the picture is the same
	mustContain(t, page, `id="w-wx0-g`+src[strings.LastIndex(src, "=")+1:]+`" hx-preserve`)
	// asked again by a browser that has it
	req := httptest.NewRequest(http.MethodGet, "/t/"+src, nil)
	req.Header.Set("If-None-Match", rr.Header().Get("ETag"))
	rr2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr2, req)
	if rr2.Code != http.StatusNotModified || rr2.Body.Len() != 0 {
		t.Errorf("planet again: %d, %d bytes", rr2.Code, rr2.Body.Len())
	}
	// another place, another picture
	if other := regexp.MustCompile(`_/globe/w-wx1\.jpg\?v=([a-f0-9]+)`).FindStringSubmatch(page); other == nil || strings.HasSuffix(src, other[1]) {
		t.Errorf("the second planet: %v", other)
	}
	rr = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/t/_/globe/w-wx9.jpg", nil))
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

// Consoles asking for a planet at once wait for one drawing of it; the
// drawings of steps of the sun gone by are dropped.
func TestGlobeCache(t *testing.T) {
	var c globeCache
	var draws atomic.Int32
	release := make(chan struct{})
	draw := func() ([]byte, error) {
		draws.Add(1)
		<-release
		return []byte("planet"), nil
	}
	now := time.Date(2026, 6, 1, 15, 0, 0, 0, time.UTC)
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if b, err := c.get("a", now, draw); err != nil || string(b) != "planet" {
				t.Errorf("get: %q %v", b, err)
			}
		}()
	}
	time.Sleep(20 * time.Millisecond)
	close(release)
	wg.Wait()
	if n := draws.Load(); n != 1 {
		t.Errorf("%d drawings of one planet", n)
	}
	// the next step keeps this one; the one after drops it
	_, _ = c.get("b", now.Add(globeStep), draw)
	_, _ = c.get("c", now.Add(2*globeStep), draw)
	if _, ok := c.drawn["a"]; ok {
		t.Error("an old step's planet is kept")
	}
	if _, ok := c.drawn["b"]; !ok {
		t.Error("the last step's planet is dropped")
	}
	if _, err := c.get("x", now, func() ([]byte, error) { return nil, errors.New("no") }); err == nil {
		t.Error("a failed drawing: no error")
	}
	if _, ok := c.drawn["x"]; ok {
		t.Error("a failed drawing is kept")
	}
}

// The compact and profile layouts, and their planets' pictures.
func TestWeatherLayouts(t *testing.T) {
	srv := weatherServer(t)
	page := get(t, srv.Handler(), "/t/l", nil)
	mustContain(t, page, `class="wx-compact"`, `class="wx-pill wx-p-hum"`, `class="wx-pill wx-p-lo"`, `wx-alert wx-lv`,
		`class="wx-profile"`, `class="wx-limb"`, `wx-sky-alert wx-lv`, `class="wx-gauge wx-g-temp"`, `class="wx-segs"`,
		`class="wx-frame"`, `class="wxf-side wxf-left"`, `class="wxf-side wxf-right"`, `class="wxf-mark"`, `class="wxf-piece`, `class="wxf-tick`, `>100</b>`, `>000</b>`)
	if strings.Contains(page, `class="wx-scan"`) {
		t.Error("a scan on a page of compact and profile sections")
	}
	if n := strings.Count(page, `<span class="wx-lit">`) + strings.Count(page, "<span></span>"); n < humSegs {
		t.Errorf("%d humidity segments", n)
	}
	for id, size := range map[string][2]int{"l-wx0": {globeSmall, globeSmall}, "l-wx1": {limbView.W, limbView.H}} {
		src := regexp.MustCompile(`_/globe/` + id + `\.jpg\?v=[a-f0-9]+`).FindString(page)
		rr := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/t/"+src, nil))
		img, err := jpeg.Decode(bytes.NewReader(rr.Body.Bytes()))
		if err != nil || img.Bounds().Dx() != size[0] || img.Bounds().Dy() != size[1] {
			t.Errorf("%s: %v %v", id, err, img)
		}
	}
}

// A frame's meters: the humidity from 0 to 100, the temperature a step past
// today's range, its band the range and its numbers on it lit.
func TestFrameSides(t *testing.T) {
	v := weatherView{ShowTemp: true, ShowHumidity: true, ShowRange: true}
	v.Weather.Temp.Value, v.Weather.Humidity.Value, v.Weather.Low, v.Weather.High = "51", "75", "48", "54"
	l, r := frameSides(v)
	if l.Meter == nil || l.Meter.Mark != "25.00%" || l.Meter.Value != "75%" || l.Meter.BandTop != "25.00%" || l.Meter.BandH != "75.00%" {
		t.Errorf("humidity %+v", l.Meter)
	}
	if p := l.Meter.Pieces; len(p) != 3 || p[0].Height != "40.00%" || p[2].Top != "80.00%" || p[2].Height != "20.00%" || !p[1].Alt {
		t.Errorf("humidity's pieces %+v", p)
	}
	m := r.Meter
	if m == nil || m.Value != "51°" || m.Ticks[0].Label != "056" || m.Ticks[len(m.Ticks)-1].Label != "046" {
		t.Fatalf("temperature %+v", m)
	}
	if m.Mark != "50.00%" || m.BandTop != "20.00%" || m.BandH != "60.00%" {
		t.Errorf("temperature mark %s band %s+%s", m.Mark, m.BandTop, m.BandH)
	}
	for _, tk := range m.Ticks {
		if tk.Label == "" {
			continue
		}
		n, _ := strconv.Atoi(tk.Label)
		if want := n >= 48 && n <= 54; tk.In != want {
			t.Errorf("tick %s lit %v", tk.Label, tk.In)
		}
	}
	// below zero, and no range: centered on the temperature, nothing lit
	v.ShowRange, v.ShowHumidity = false, false
	v.Weather.Temp.Value = "-3"
	l, r = frameSides(v)
	if l.Meter != nil || r.Meter.Mark != "50.00%" || r.Meter.BandH != "0%" || r.Meter.Ticks[len(r.Meter.Ticks)-1].Label != "-06" {
		t.Errorf("no range: %+v %+v", l.Meter, r.Meter)
	}
}

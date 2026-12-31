package server

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/adejong5/dlcars/internal/globe"
	"github.com/adejong5/dlcars/internal/render"
	"github.com/adejong5/dlcars/internal/site"
	"github.com/adejong5/dlcars/internal/view"
)

const weatherSite = `
pages:
  - path: w
    title: W
    columns:
      - - heading: Atmosphere
          type: weather
          entity: weather.demo_home
          alert: { entity: input_boolean.demo_alert }
        - type: weather
          entity: weather.demo_home
          show: [temperature]
          animate: false
          latitude: -33.9
          longitude: 151.2
  - path: l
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
  - path: tall
    title: Tall
    columns:
      - - type: weather
          layout: profile
          entity: weather.demo_home
          height: 20rem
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

// A section's clouds move: two pictures of them, half the planet's size,
// over nothing; a still section has none. A storm flashes near the place.
func TestWeatherAnimation(t *testing.T) {
	srv := weatherServer(t)
	page := get(t, srv.Handler(), "/t/w", nil)
	mustContain(t, page, `<div class="wx-anim"`, `<img class="wx-cl" src="_/globe/w-wx0-c0.png?v=`, `<img class="wx-cl wx-cl1" src="_/globe/w-wx0-c1.png?v=`, `animation-delay:-`)
	if strings.Contains(page, "w-wx1-c0") {
		t.Error("animate: false, but clouds to move")
	}
	src := regexp.MustCompile(`_/globe/w-wx0-c1\.png\?v=[a-f0-9]+`).FindString(page)
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/t/"+src, nil))
	img, err := png.Decode(bytes.NewReader(rr.Body.Bytes()))
	if err != nil || rr.Header().Get("Content-Type") != "image/png" || img.Bounds().Dx() != globeSize/2 {
		t.Fatalf("clouds: %v %v", err, rr.Header())
	}
	if _, _, _, a := img.At(0, 0).RGBA(); a != 0 {
		t.Error("the clouds' picture isn't clear round the planet")
	}
	for _, path := range []string{"/t/_/globe/w-wx1-c0.png", "/t/_/globe/w-wx0-c2.png", "/t/_/globe/w-wx0.png"} {
		rr := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
		if rr.Code != http.StatusNotFound {
			t.Errorf("%s: %d", path, rr.Code)
		}
	}

	p := globe.Params{Lat: 40, Lon: -100, Size: globeSize}
	if b := bolts(p, "sun", 0); b != nil {
		t.Errorf("lightning when sunny: %v", b)
	}
	b := bolts(p, "storm", 0)
	if len(b) != 5 {
		t.Fatalf("storm: %v", b)
	}
	for _, f := range b {
		x, _ := strconv.ParseFloat(strings.TrimSuffix(f.X, "%"), 64)
		y, _ := strconv.ParseFloat(strings.TrimSuffix(f.Y, "%"), 64)
		if x < 30 || x > 70 || y < 30 || y > 70 {
			t.Errorf("a flash far from the place: %+v", f)
		}
	}
}

// The components page shows each layout, its planets at /_/globe/.
func TestDemoWeather(t *testing.T) {
	srv := exampleServer(t)
	page := get(t, srv.Handler(), "/_/components", nil)
	mustContain(t, page, `class="wx-scan"`, `class="wx-compact"`, `class="wx-profile"`, `class="wx-frame"`, `class="wx-bolt"`, `High Wind Warning`)
	for _, path := range []string{"/_/globe/demo-wx-frame.jpg", "/_/globe/demo-wx-profile-c1.png"} {
		rr := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
		if rr.Code != http.StatusOK {
			t.Errorf("%s: %d", path, rr.Code)
		}
	}
}

// Home Assistant's temperatures can't make a frame's scale without end.
func TestFrameScaleBounded(t *testing.T) {
	v := weatherView{ShowTemp: true, ShowRange: true}
	v.Weather.Temp.Value, v.Weather.Low, v.Weather.High = "100000000000000000000", "-1000000000", "1000000000"
	_, r := frameSides(v)
	if n := len(r.Meter.Ticks); n == 0 || n > 2*maxScaleSteps+2 {
		t.Errorf("%d ticks", n)
	}
}

// The planet without its clouds is the same picture whatever the weather.
func TestEarthKeyIgnoresSky(t *testing.T) {
	p := globe.Params{Lat: 1, Lon: 2, Size: globeSize, Layer: globe.LayerEarth, Sky: globe.Sky{Cover: 0.2}}
	q := p
	q.Sky = globe.Sky{Cover: 0.9, Dark: 0.7}
	if globeKey(p) != globeKey(q) {
		t.Error("the bare planet's key changes with the weather")
	}
	p.Layer, q.Layer = globe.LayerClouds, globe.LayerClouds
	if globeKey(p) == globeKey(q) {
		t.Error("the clouds' key doesn't change with the weather")
	}
}

// The map is as fine as the finest planet a page shows, up to 2048 wide: a
// profile's edge needs the finest, a scan's planet the coarsest, and
// moving clouds, drawn at half the size, half as fine.
func TestCloudWidth(t *testing.T) {
	for _, c := range []struct {
		shown []site.WeatherShown
		want  int
	}{
		{nil, 0},
		{[]site.WeatherShown{{Layout: "scan", Width: 286}, {Layout: "compact", Width: 154}}, 1024},
		{[]site.WeatherShown{{Layout: "frame", Width: 528}}, 1024}, // drawn 384px: no finer for a wider page
		{[]site.WeatherShown{{Layout: "profile", Width: 300}}, 2048},
		{[]site.WeatherShown{{Layout: "scan", Width: 286}, {Layout: "profile", Width: 900}}, 2048}, // no finer
		{[]site.WeatherShown{{Layout: "profile", Animate: true, Width: 900}}, 2048},
		{[]site.WeatherShown{{Layout: "profile", Animate: true, Width: 300}}, 1024},
	} {
		if got := cloudWidth(c.shown); got != c.want {
			t.Errorf("%v: %d, want %d", c.shown, got, c.want)
		}
	}
}

// On the equator the HUD is in the middle, as drawn for it; far north the
// reticle is above the middle, the condition's symbol with it.
func TestHud(t *testing.T) {
	p := globe.Params{Lat: 0, Lon: 10, Size: globeSize, Tropics: true}
	if h := hudOf(p); h != (wxHud{Y: "100", DY: "0", GlyphY: "40", Callout: "M106 94 L136 64 H146"}) {
		t.Errorf("equator %+v", h)
	}
	p.Lat = 60
	h := hudOf(p)
	// 36.56° past the tropic: 200 × 0.46 × sin 36.56° above the middle,
	// the symbol at the picture's top
	if h.Y != "45" || h.DY != "-55" || h.GlyphY != "2" || h.Callout != "M106 39 L119 26 H146" {
		t.Errorf("60°N %+v", h)
	}
	p.Lat = -60 // below the middle, the symbol above it
	if h := hudOf(p); h.Y != "155" || h.GlyphY != "95" || h.Callout != "M106 149 L136 119 H146" {
		t.Errorf("60°S %+v", h)
	}
}

// A new map is a new picture of the clouds, and of the whole planet, but
// not of the bare planet the clouds slide over.
func TestKeyFollowsCloudMap(t *testing.T) {
	m := &globe.CloudMap{W: 2, H: 1, A: make([]uint8, 2), Time: time.Unix(1000, 0)}
	p := globe.Params{Lat: 1, Lon: 2, Size: globeSize, Clouds: m}
	next := *m
	next.Time = time.Unix(2000, 0)
	q := p
	q.Clouds = &next
	if globeKey(p) == globeKey(q) {
		t.Error("the planet's key doesn't change with the map")
	}
	p.Layer, q.Layer = globe.LayerEarth, globe.LayerEarth
	if globeKey(p) != globeKey(q) {
		t.Error("the bare planet's key changes with the map")
	}
	q.Tropics = true
	if globeKey(p) == globeKey(q) {
		t.Error("the key doesn't change with the view")
	}
}

// A missing alert's dashes are drawn in the unavailable color, not the
// quiet gray of "No alerts".
func TestWeatherAlertMissing(t *testing.T) {
	srv := weatherServer(t)
	data := map[string]any{"Weather": view.RenderWeather(view.WeatherIn{HasAlert: true})}
	frag, err := srv.render.FragmentHTML("wx-alert", data)
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, frag, `class="wx-alert wx-lv0 wx-missing"`, `<span class="wx-alert-word">----</span>`)
	css := get(t, srv.Handler(), "/_/static/components.compat.css", nil)
	mustContain(t, css, `.wx-missing { --wx-level: var(--unavailable-color`,
		`.wx-missing .wx-alert-bar { color: var(--unavailable-text`)
}

// A profile with a height shows the top of a taller drawing of the planet,
// that tall; without one, the edge alone.
func TestWeatherProfileHeight(t *testing.T) {
	srv := weatherServer(t)
	tall := get(t, srv.Handler(), "/t/tall", nil)
	// 20rem (440px) in a picture about 1300px wide: 640×320 is enough
	mustContain(t, tall, `class="wx-profile wx-profile-tall"`, `class="wx-limb wx-limb-tall" style="height:20rem"`, `class="wx-limb-pic" style="padding-bottom:50%"`, `viewBox="0 0 640 320"`)
	mustContain(t, get(t, srv.Handler(), "/t/l", nil), `class="wx-limb"`, `viewBox="0 0 640 240"`)
	w := &site.Weather{Layout: "profile"}
	short := srv.globeParams(w, view.Weather{}, time.Now())
	w.Height = "20rem"
	long := srv.globeParams(w, view.Weather{}, time.Now())
	if short.View.H != limbView.H || long.View.H != limbTall || globeKey(short) == globeKey(long) {
		t.Errorf("drawings %d and %d tall, keys %s and %s", short.View.H, long.View.H, globeKey(short), globeKey(long))
	}
	for _, c := range []struct {
		aspect float64
		want   int
	}{{0, 640}, {0.1, 240}, {0.3, 240}, {0.34, 320}, {0.5, 400}, {0.8, 640}, {2, 640}} {
		if got := limbHeight(c.aspect); got != c.want {
			t.Errorf("limbHeight(%g) = %d, want %d", c.aspect, got, c.want)
		}
	}
}

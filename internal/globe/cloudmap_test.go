package globe

import (
	"image"
	"image/color"
	"math"
	"testing"
	"time"
)

// band is a cloud map with an opaque band of cloud from 10°S to 10°N and
// none elsewhere.
func band(w int) *CloudMap {
	img := image.NewNRGBA(image.Rect(0, 0, w, w/2))
	for y := range w / 2 {
		lat := 90 - (float64(y)+0.5)*180/float64(w/2)
		for x := range w {
			a := uint8(0)
			if math.Abs(lat) < 10 {
				a = 255
			}
			img.SetNRGBA(x, y, color.NRGBA{255, 255, 255, a})
		}
	}
	m, err := NewCloudMap(img, time.Unix(0, 0))
	if err != nil {
		panic(err)
	}
	return m
}

func TestCloudMap(t *testing.T) {
	m := band(64)
	if m.W != 64 || m.H != 32 {
		t.Fatalf("size %dx%d", m.W, m.H)
	}
	rad := math.Pi / 180
	for _, c := range []struct{ lat, lon, want float64 }{
		{0, 0, 1}, {0, 179.9, 1}, {0, -179.9, 1}, // across the date line too
		{45, 0, 0}, {-80, 90, 0},
	} {
		if got := m.at(c.lat*rad, c.lon*rad); math.Abs(got-c.want) > 0.01 {
			t.Errorf("at %g, %g: %.2f, want %g", c.lat, c.lon, got, c.want)
		}
	}
	if _, err := NewCloudMap(image.NewNRGBA(image.Rect(0, 0, 64, 64)), time.Time{}); err == nil {
		t.Error("a square map is taken")
	}
}

// A drawing samples the map no finer than 1.5 times its own detail: a
// half, a quarter, down to 256 wide.
func TestCloudMapLevels(t *testing.T) {
	m := band(2048)
	if len(m.halves) != 3 || m.halves[2].W != 256 || m.halves[2].H != 128 {
		t.Fatalf("halves %d", len(m.halves))
	}
	for _, c := range []struct {
		perDeg float64
		want   int
	}{{10, 2048}, {4, 2048}, {3, 1024}, {1, 512}, {0.5, 256}, {0.1, 256}} {
		if got := m.level(c.perDeg).W; got != c.want {
			t.Errorf("%g a degree: %d wide, want %d", c.perDeg, got, c.want)
		}
	}
	if a := m.halves[2].at(0, 0); a < 0.99 { // the band, averaged, still there
		t.Errorf("the quarter's band %.2f", a)
	}
}

// With a map, the planet's clouds are the map's: over the equator's band,
// clear north of it, whatever the weather says.
func TestRenderCloudMap(t *testing.T) {
	noon := time.Date(2026, 3, 20, 12, 0, 0, 0, time.UTC)
	p := Params{Lat: 0, Lon: 0, Size: 128, Time: noon, Sky: Sky{Cover: 1}, Clouds: band(256), Layer: LayerClouds}
	img := Render(p)
	if a := img.NRGBAAt(64, 64).A; a < 200 {
		t.Errorf("the band's clouds: alpha %d", a)
	}
	if a := img.NRGBAAt(64, 30).A; a > 10 {
		t.Errorf("clouds north of the band, overcast at the place: alpha %d", a)
	}
	// A storm at the place leaves the map's clouds as they are.
	p.Sky = Sky{Cover: 0.88, Dark: 0.8}
	if storm := Render(p); string(storm.Pix) != string(img.Pix) {
		t.Error("a storm changed the map's clouds")
	}
}

// Turned no further than the tropics, a place far north is above the
// middle, and still on the side facing the viewer.
func TestTropics(t *testing.T) {
	p := Params{Lat: 60, Lon: 10, Size: 200, Tropics: true}
	fx, fy, ok := Locate(p, p.Lat, p.Lon)
	want := 0.5 - Radius*math.Sin((60-Tropic)*math.Pi/180)
	if !ok || math.Abs(fx-0.5) > 1e-9 || math.Abs(fy-want) > 1e-9 {
		t.Errorf("at %.3f, %.3f (%v), want 0.5, %.3f", fx, fy, ok, want)
	}
	p.Lat = 15 // within them: the middle
	if _, fy, _ := Locate(p, p.Lat, p.Lon); math.Abs(fy-0.5) > 1e-9 {
		t.Errorf("a tropical place at %.3f", fy)
	}
}

func BenchmarkRenderCloudMap(b *testing.B) {
	load()
	t := time.Date(2026, 6, 1, 15, 0, 0, 0, time.UTC)
	m := band(2048)
	for b.Loop() {
		Render(Params{Lat: 40.7, Lon: -74, Size: 384, Time: t, Sky: Sky{Cover: 0.7, Dark: 0.3}, Clouds: m, Tropics: true})
	}
}

// The costliest drawing with a map: a profile's edge of the planet, still,
// from the finest map (2048 wide) at every pixel; and the same with
// made-up clouds.
func BenchmarkRenderLimb(b *testing.B) {
	load()
	t := time.Date(2026, 6, 1, 15, 0, 0, 0, time.UTC)
	v := &View{W: 640, H: 240, R: 520, CY: 580, Tilt: 50}
	for _, c := range []struct {
		name string
		m    *CloudMap
	}{{"map", band(2048)}, {"made-up", nil}} {
		b.Run(c.name, func(b *testing.B) {
			for b.Loop() {
				Render(Params{Lat: 40.7, Lon: -74, Time: t, View: v, Sky: Sky{Cover: 0.7, Dark: 0.3}, Clouds: c.m})
			}
		})
	}
}

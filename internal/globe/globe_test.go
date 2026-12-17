package globe

import (
	"math"
	"testing"
	"time"
)

func TestRender(t *testing.T) {
	noon := time.Date(2026, 3, 20, 12, 0, 0, 0, time.UTC)
	img := Render(Params{Lat: 0, Lon: 0, Size: 64, Time: noon, Sky: Sky{Cover: 0.5}})
	if b := img.Bounds(); b.Dx() != 64 || b.Dy() != 64 {
		t.Fatalf("bounds %v", b)
	}
	if a := img.NRGBAAt(0, 0).A; a != 0 {
		t.Errorf("a corner is drawn: alpha %d", a)
	}
	if c := img.NRGBAAt(32, 32); c.A != 255 || int(c.R)+int(c.G)+int(c.B) < 60 {
		t.Errorf("the middle at noon is dark or clear: %v", c)
	}
	midnight := Render(Params{Lat: 0, Lon: 180, Size: 64, Time: noon})
	day, night := img.NRGBAAt(32, 32), midnight.NRGBAAt(32, 32)
	if int(night.R)+int(night.G)+int(night.B) >= int(day.R)+int(day.G)+int(day.B) {
		t.Errorf("midnight %v is as bright as noon %v", night, day)
	}
}

// A View frames the planet's edge: sky above it, the planet below.
func TestRenderView(t *testing.T) {
	noon := time.Date(2026, 3, 20, 12, 0, 0, 0, time.UTC)
	img := Render(Params{Lat: 0, Lon: 0, Time: noon, View: &View{W: 160, H: 60, R: 130, CY: 145, Tilt: 50}})
	if b := img.Bounds(); b.Dx() != 160 || b.Dy() != 60 {
		t.Fatalf("bounds %v", b)
	}
	if a := img.NRGBAAt(0, 0).A; a != 0 {
		t.Errorf("the sky is drawn: alpha %d", a)
	}
	if c := img.NRGBAAt(80, 55); c.A != 255 {
		t.Errorf("the planet isn't: %v", c)
	}
}

// At an equinox's noon in Greenwich the sun is over 0°, 0°.
func TestSun(t *testing.T) {
	x, y, z := sunVector(time.Date(2026, 3, 20, 12, 7, 0, 0, time.UTC))
	if x < 0.99 || math.Abs(y) > 0.05 || math.Abs(z) > 0.05 {
		t.Errorf("sun at %.3f %.3f %.3f", x, y, z)
	}
	_, _, z = sunVector(time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC))
	if lat := math.Asin(z) * 180 / math.Pi; math.Abs(lat-23.44) > 0.5 {
		t.Errorf("June solstice: the sun over %.2f°", lat)
	}
}

// A weather section's planet: run on a server like the one it will serve
// from, to see how long a console waits for a new one.
func BenchmarkRender(b *testing.B) {
	load()
	t := time.Date(2026, 6, 1, 15, 0, 0, 0, time.UTC)
	for b.Loop() {
		Render(Params{Lat: 40.7, Lon: -74, Size: 384, Time: t, Sky: Sky{Cover: 0.7, Dark: 0.3}})
	}
}

func BenchmarkLoad(b *testing.B) {
	for b.Loop() {
		decode(dayJPG)
	}
}

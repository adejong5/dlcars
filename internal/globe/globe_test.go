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

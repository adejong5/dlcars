package globe

import (
	"errors"
	"image"
	"math"
	"time"
)

// CloudMap is a map of the whole Earth's clouds, equirectangular (west to
// east from 180°W, north to south): each pixel how much cloud hides the
// ground there, 0 none to 255 opaque. Where a drawing has one, its clouds
// are the map's, darkened and hazed near the place as its weather says.
type CloudMap struct {
	W, H int
	A    []uint8
	// Time is when the map's clouds were seen: a drawing's picture with
	// another map is another picture.
	Time time.Time
	// halves are the map at half the size, a quarter, and so on, each
	// pixel the mean of four: a drawing coarser than the map samples the
	// one as fine as it is, or its clouds would break up into speckles.
	halves []*CloudMap
}

// NewCloudMap takes a cloud map from an image whose alpha is the clouds'
// opacity (Cloudy Marble's clouds-alpha.png, gray and alpha), seen at t.
func NewCloudMap(img image.Image, t time.Time) (*CloudMap, error) {
	r := img.Bounds()
	if r.Dx() < 2 || r.Dy() < 2 || r.Dx() != 2*r.Dy() {
		return nil, errors.New("a cloud map is twice as wide as it is tall")
	}
	m := &CloudMap{W: r.Dx(), H: r.Dy(), A: make([]uint8, r.Dx()*r.Dy()), Time: t}
	i := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			switch img := img.(type) {
			case *image.NRGBA: // a gray-and-alpha PNG: no interface or allocation a pixel
				m.A[i] = img.Pix[img.PixOffset(x, y)+3]
			case *image.Alpha:
				m.A[i] = img.Pix[img.PixOffset(x, y)]
			default:
				_, _, _, a := img.At(x, y).RGBA()
				m.A[i] = uint8(a >> 8)
			}
			i++
		}
	}
	m.halve()
	return m, nil
}

// halve makes the map's halves, down to 256 pixels wide.
func (m *CloudMap) halve() {
	m.halves = nil
	for c := m; c.W >= 512 && c.H >= 2; {
		h := &CloudMap{W: c.W / 2, H: c.H / 2, A: make([]uint8, c.W/2*(c.H/2)), Time: m.Time}
		for y := range h.H {
			for x := range h.W {
				i := 2*y*c.W + 2*x
				h.A[y*h.W+x] = uint8((int(c.A[i]) + int(c.A[i+1]) + int(c.A[i+c.W]) + int(c.A[i+c.W+1]) + 2) / 4)
			}
		}
		m.halves = append(m.halves, h)
		c = h
	}
}

// level is the map, or the half of it, no more than 1.5 times as fine as
// a drawing that has perDeg pixels a degree.
func (m *CloudMap) level(perDeg float64) *CloudMap {
	c := m
	for _, h := range m.halves {
		if float64(c.W)/360 <= 1.5*perDeg {
			break
		}
		c = h
	}
	return c
}

// at is the map's cloud at a latitude and longitude, in radians,
// interpolated between its four nearest pixels; 0–1.
func (m *CloudMap) at(lat, lon float64) float64 {
	u := (lon/(2*math.Pi)+0.5)*float64(m.W) - 0.5
	v := math.Max(0, math.Min(float64(m.H)-1.001, (0.5-lat/math.Pi)*float64(m.H)-0.5))
	x0, y0 := int(math.Floor(u)), int(v)
	fx, fy := u-math.Floor(u), v-float64(y0)
	px := func(x, y int) float64 {
		x = ((x % m.W) + m.W) % m.W
		return float64(m.A[y*m.W+x])
	}
	return ((px(x0, y0)*(1-fx)+px(x0+1, y0)*fx)*(1-fy) + (px(x0, y0+1)*(1-fx)+px(x0+1, y0+1)*fx)*fy) / 255
}

// mapDrift is how far, in radians of longitude, a drawing's Drift moves a
// cloud map's clouds on: a picture of the clouds a step later lies a
// degree east of the one before.
const mapDrift = 0.25

// localSky is the place's weather over a map's clouds at a point of the
// sphere (x, y, z), near the cosine of its angle from the place: a fog's
// veil, the least the clouds are there (0–1), and how light they are (1
// white), darker in a storm.
func localSky(x, y, z, near float64, sky Sky) (veil, grey float64) {
	if sky.Dark == 0 && sky.Haze == 0 || near < 0.74 { // beyond the place's ragged ring
		return 0, 1
	}
	local := smooth(0.80, 0.96, near+0.10*(fbm(x*2.5+3, y*2.5, z*2.5, 3)-0.5))
	if local == 0 {
		return 0, 1
	}
	detail := fbm(x*14+1.1, y*14, z*14+4.4, 3)
	return sky.Haze * local * (0.55 + 0.25*detail), 1 - sky.Dark*local*(0.25+0.6*(1-detail))
}

// Tropic is the latitude, in degrees, a drawing with Tropics looks down
// from at most: the Tropic of Cancer's, or Capricorn's, so the poles, where
// a map is stretched, stay near the planet's edge.
const Tropic = 23.44

// center is the latitude the drawing looks down from: the place's, held
// within the tropics when it has Tropics.
func (p Params) center() float64 {
	if p.Tropics {
		return math.Max(-Tropic, math.Min(Tropic, p.Lat))
	}
	return p.Lat
}

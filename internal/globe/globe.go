// Package globe draws the Earth as seen from orbit over a place: NASA's
// Blue Marble by day and Earth at night by night, lit by the sun where it
// is at the time, with the clouds of a cloud map (CloudMap), or without
// one clouds as thick as the weather there says. A
// weather section shows it as its planet.
package globe

import (
	"bytes"
	_ "embed"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"sync"
	"time"
)

// The textures, equirectangular, 1024×512 (a third of a degree a pixel,
// finer than the planet's drawing shows): NASA Visible Earth's Blue Marble
// (land and sea) and Earth at Night (city lights), both in the public
// domain.
var (
	//go:embed day.jpg
	dayJPG []byte
	//go:embed night.jpg
	nightJPG []byte
)

type texture struct {
	w, h int
	rgb  []uint8
}

var (
	texOnce    sync.Once
	day, night texture
)

func load() {
	texOnce.Do(func() {
		day, night = decode(dayJPG), decode(nightJPG)
	})
}

func decode(b []byte) texture {
	img, err := jpeg.Decode(bytes.NewReader(b))
	if err != nil {
		panic("globe: " + err.Error()) // embedded
	}
	r := img.Bounds()
	t := texture{w: r.Dx(), h: r.Dy(), rgb: make([]uint8, 3*r.Dx()*r.Dy())}
	i := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			switch img := img.(type) {
			case *image.YCbCr: // the embedded JPEGs: no interface or allocation a pixel
				yi, ci := img.YOffset(x, y), img.COffset(x, y)
				t.rgb[i], t.rgb[i+1], t.rgb[i+2] = color.YCbCrToRGB(img.Y[yi], img.Cb[ci], img.Cr[ci])
			default:
				cr, cg, cb, _ := img.At(x, y).RGBA()
				t.rgb[i], t.rgb[i+1], t.rgb[i+2] = uint8(cr>>8), uint8(cg>>8), uint8(cb>>8)
			}
			i += 3
		}
	}
	return t
}

// sample is the texture's color at a latitude and longitude, in radians,
// interpolated between its four nearest pixels; 0–1 each.
func (t texture) sample(lat, lon float64) (r, g, b float64) {
	u := (lon/(2*math.Pi) + 0.5) * float64(t.w)
	v := (0.5 - lat/math.Pi) * float64(t.h)
	u -= 0.5
	v = math.Max(0, math.Min(float64(t.h)-1.001, v-0.5))
	x0, y0 := int(math.Floor(u)), int(v)
	fx, fy := u-math.Floor(u), v-float64(y0)
	px := func(x, y int) (float64, float64, float64) {
		x = ((x % t.w) + t.w) % t.w
		i := 3 * (y*t.w + x)
		return float64(t.rgb[i]), float64(t.rgb[i+1]), float64(t.rgb[i+2])
	}
	r00, g00, b00 := px(x0, y0)
	r10, g10, b10 := px(x0+1, y0)
	r01, g01, b01 := px(x0, y0+1)
	r11, g11, b11 := px(x0+1, y0+1)
	mix := func(a, b, c, d float64) float64 {
		return ((a*(1-fx)+b*fx)*(1-fy) + (c*(1-fx)+d*fx)*fy) / 255
	}
	return mix(r00, r10, r01, r11), mix(g00, g10, g01, g11), mix(b00, b10, b01, b11)
}

// Sky is the weather over the place: Cover how cloudy it is there, 0
// clear to 1 overcast; Dark how dark its clouds are, 0 white to 1 a storm's
// (drawn clouds only: a cloud map's keep their own); Haze a fog's veil over
// it.
type Sky struct {
	Cover, Dark, Haze float64
}

// Params are a drawing's: the place at its middle (degrees), its size in
// pixels, the time (where the sun is), and the weather there; View, when
// set, frames the planet otherwise.
type Params struct {
	Lat, Lon float64
	Size     int
	Time     time.Time
	Sky      Sky
	View     *View
	// Layer, when set, draws a part of the picture only: LayerEarth the
	// planet without its clouds, LayerClouds its clouds alone, over
	// nothing. Drift moves the clouds on from where Time has them.
	Layer int
	Drift float64
	// Clouds, when set, are the whole Earth's clouds as seen (CloudMap),
	// in place of clouds made up to look like the weather. Tropics looks
	// down from within the tropics (Tropic), however far north or south
	// the place is: the place is then above or below the middle (Locate).
	Clouds  *CloudMap
	Tropics bool
}

// The layers of a drawing, to animate the clouds over the planet.
const (
	LayerAll = iota
	LayerEarth
	LayerClouds
)

// Locate is where a point (degrees) is in a drawing, as fractions of its
// width and height, and whether it's on the side facing the viewer.
func Locate(p Params, lat, lon float64) (fx, fy float64, ok bool) {
	v := View{W: p.Size, H: p.Size, R: Radius * float64(p.Size), CY: float64(p.Size) / 2}
	if p.View != nil {
		v = *p.View
	}
	pr := newProjection(p.center()-v.Tilt, p.Lon, v)
	rad := math.Pi / 180
	phi, lam := lat*rad, lon*rad-pr.lam0
	cosC := pr.sinP0*math.Sin(phi) + pr.cosP0*math.Cos(phi)*math.Cos(lam)
	x := math.Cos(phi) * math.Sin(lam)
	y := pr.cosP0*math.Sin(phi) - pr.sinP0*math.Cos(phi)*math.Cos(lam)
	return (pr.cx + x*pr.r) / float64(v.W), (pr.cy - y*pr.r) / float64(v.H), cosC > 0
}

// View is a drawing's frame other than the whole planet in a Size square:
// the drawing W×H pixels, the planet R pixels in radius, its middle
// centered across and CY pixels from the top, and turned Tilt degrees
// south of the place, so the place sits above its middle, toward its edge.
type View struct {
	W, H  int
	R, CY float64
	Tilt  float64
}

// Radius is the planet's radius, a fraction of the drawing's size: the
// rest is its atmosphere's glow.
const Radius = 0.46

// Render draws the planet: an image Size square, or its View's,
// transparent outside the planet and its glow.
func Render(p Params) *image.NRGBA {
	load()
	v := View{W: p.Size, H: p.Size, R: Radius * float64(p.Size), CY: float64(p.Size) / 2}
	if p.View != nil {
		v = *p.View
	}
	w, n := v.W, v.H
	img := image.NewNRGBA(image.Rect(0, 0, w, n))
	pr := newProjection(p.center()-v.Tilt, p.Lon, v)
	sx, sy, sz := sunVector(p.Time)
	rad := math.Pi / 180
	cx, cy, cz := unit(p.Lat*rad, p.Lon*rad)            // the place
	seed := float64(p.Time.Unix()/3600)*0.013 + p.Drift // clouds drift by the hour

	// Made-up clouds are soft, and the costliest part: work them out every
	// other pixel and interpolate between. With a map, that's the place's
	// weather over it; the map's clouds are read at every pixel, from the
	// map as fine as the drawing.
	const step = 2
	var m *CloudMap
	if p.Clouds != nil {
		m = p.Clouds.level(pr.r * math.Pi / 180)
	}
	gn, gm := w/step+2, n/step+2
	cls, greys := make([]float32, gn*gm), make([]float32, gn*gm)
	for gy := range gm {
		if p.Layer == LayerEarth { // no clouds to work out
			break
		}
		for gx := range gn {
			x, y := pr.xy(step*gx, step*gy)
			rho := math.Hypot(x, y)
			if rho > 1+3/pr.r { // no pixel of the planet's this near
				continue
			}
			if rho > 1 { // past the limb: the limb's
				x, y = x/rho, y/rho
			}
			lat, lon, _ := pr.latLon(x, y)
			nx, ny, nz := unit(lat, lon)
			var cl, grey float64
			if m != nil {
				cl, grey = localSky(nx, ny, nz, nx*cx+ny*cy+nz*cz, p.Sky), 1
			} else {
				cl, grey = clouds(nx, ny, nz, nx*cx+ny*cy+nz*cz, seed, p.Sky)
			}
			cls[gy*gn+gx], greys[gy*gn+gx] = float32(cl), float32(grey)
		}
	}
	cloudAt := func(px, py int) (cl, grey float64) {
		gx, gy := px/step, py/step
		fx, fy := float32(px%step)/step, float32(py%step)/step
		at := func(v []float32) float64 {
			i := gy*gn + gx
			return float64((v[i]*(1-fx)+v[i+1]*fx)*(1-fy) + (v[i+gn]*(1-fx)+v[i+gn+1]*fx)*fy)
		}
		return at(cls), at(greys)
	}

	for py := range n {
		for px := range w {
			x, y := pr.xy(px, py)
			rho := math.Hypot(x, y)
			o := img.PixOffset(px, py)
			if rho > 1 && p.Layer == LayerClouds {
				continue
			}
			if rho > 1 {
				// the atmosphere's glow, fading out from the limb
				g := math.Max(0, 1-(rho-1)/0.07)
				if g > 0 {
					a := g * g * 0.55
					img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = 90, 150, 255, uint8(a*255)
				}
				continue
			}
			lat, lon, cosC := pr.latLon(x, y)
			nx, ny, nz := unit(lat, lon)
			sun := nx*sx + ny*sy + nz*sz
			lit := smooth(-0.12, 0.12, sun)

			dr, dg, db := day.sample(lat, lon)
			shade := 0.45 + 0.55*math.Sqrt(math.Max(0, sun))
			dr, dg, db = dr*shade, dg*shade, db*shade
			nr, ng, nb := night.sample(lat, lon)
			// city lights, and the day's colors faintly, as by moonlight
			nr, ng, nb = nr*1.1+dr*0.1, ng*1.1+dg*0.1, nb*1.1+db*0.13

			// clouds: scattered everywhere, as thick as the weather says
			// near the place
			cl, grey := cloudAt(px, py)
			if m != nil {
				cl = math.Max(cl, m.at(lat, lon-p.Drift*mapDrift))
			}
			if p.Layer == LayerEarth {
				cl = 0
			}
			if p.Layer == LayerClouds {
				// the clouds' color, by day and by night, and how much they hide
				r, g, b := mix(0.2*grey, grey*shade, lit), mix(0.22*grey, grey*shade, lit), mix(0.28*grey, grey*shade*1.02, lit)
				a := cl * mix(0.85, 1, lit) * math.Min(1, (1-rho)*pr.r)
				img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = to8(r), to8(g), to8(b), to8(a)
				continue
			}
			dr, dg, db = mix(dr, grey*shade, cl), mix(dg, grey*shade, cl), mix(db, grey*shade*1.02, cl)
			nr, ng, nb = mix(nr, 0.2*grey, cl*0.85), mix(ng, 0.22*grey, cl*0.85), mix(nb, 0.28*grey, cl*0.85)

			r, g, b := mix(nr, dr, lit), mix(ng, dg, lit), mix(nb, db, lit)
			// the atmosphere: bluer and hazier toward the limb, on the lit side
			h := math.Pow(1-cosC, 2.5) * (0.25 + 0.6*lit)
			r, g, b = mix(r, 0.45, h), mix(g, 0.65, h), mix(b, 1.0, h)
			// an edge a pixel wide, smoothed
			edge := math.Min(1, (1-rho)*pr.r)
			img.Pix[o], img.Pix[o+1], img.Pix[o+2] = to8(r), to8(g), to8(b)
			img.Pix[o+3] = uint8(255 * edge)
			if edge < 1 { // over the glow
				img.Pix[o+3] = uint8(255 * math.Max(edge, 0.55))
			}
		}
	}
	return img
}

// projection is the orthographic view of the Earth over a point (a
// latitude past a pole looks over it from the far side), in a View.
type projection struct {
	phi0, lam0, sinP0, cosP0 float64
	cx, cy, r                float64 // the planet's middle and radius, in pixels
}

func newProjection(lat, lon float64, v View) projection {
	rad := math.Pi / 180
	p := projection{phi0: lat * rad, lam0: lon * rad, cx: float64(v.W) / 2, cy: v.CY, r: v.R}
	p.sinP0, p.cosP0 = math.Sin(p.phi0), math.Cos(p.phi0)
	return p
}

// xy is a pixel's middle, in planet radii from the planet's middle, y up.
func (p projection) xy(px, py int) (x, y float64) {
	return (float64(px) + 0.5 - p.cx) / p.r, (p.cy - float64(py) - 0.5) / p.r
}

// latLon is the place on the planet (radians) at a point of the disc, and
// the cosine of its angle from the middle.
func (p projection) latLon(x, y float64) (lat, lon, cosC float64) {
	rho := math.Hypot(x, y)
	c := math.Asin(math.Min(1, rho))
	sinC, cosC := math.Sin(c), math.Cos(c)
	lat, lon = p.phi0, p.lam0
	if rho > 0 {
		lat = math.Asin(cosC*p.sinP0 + y*sinC*p.cosP0/rho)
		lon = p.lam0 + math.Atan2(x*sinC, rho*cosC*p.cosP0-y*sinC*p.sinP0)
	}
	return lat, math.Remainder(lon, 2*math.Pi), cosC
}

// clouds are the clouds at a point of the sphere, near the cosine of its
// angle from the place: how thick (0–1) and how light (1 white).
func clouds(x, y, z, near, seed float64, sky Sky) (cl, grey float64) {
	// warped noise, for clouds' swirls and streaks
	wx := fbm(x*2+seed, y*2+5.2, z*2+1.3, 4)
	wy := fbm(x*2+8.3, y*2-seed, z*2+2.8, 4)
	f := fbm(x*4+2.2*wx, y*4+2.2*wy, z*4-seed, 5)
	detail := fbm(x*14+1.1, y*14-seed, z*14+4.4, 3) // finer would be finer than the pixels
	// the place's weather reaches a ragged ring round it
	local := smooth(0.80, 0.96, near+0.10*(fbm(x*2.5+3, y*2.5, z*2.5, 3)-0.5))
	cover := 0.38 + (sky.Cover-0.38)*local
	cl = smooth(1-cover-0.15, 1-cover+0.2, f+0.25*(detail-0.5))
	cl *= 0.55 + 0.45*detail
	if sky.Haze > 0 {
		cl = math.Max(cl, sky.Haze*local*(0.55+0.25*detail))
	}
	grey = 1 - sky.Dark*local*(0.25+0.6*(1-detail))
	return math.Min(1, cl*1.1), grey
}

// sunVector is the direction of the sun at t, from the Earth's middle, in
// the frame unit uses: the subsolar point, from the sun's declination and
// the equation of time (good to a fraction of a degree).
func sunVector(t time.Time) (x, y, z float64) {
	t = t.UTC()
	day := float64(t.YearDay()-1) + (float64(t.Hour())+float64(t.Minute())/60)/24
	g := 2 * math.Pi / 365 * day
	decl := 0.006918 - 0.399912*math.Cos(g) + 0.070257*math.Sin(g) - 0.006758*math.Cos(2*g) +
		0.000907*math.Sin(2*g) - 0.002697*math.Cos(3*g) + 0.00148*math.Sin(3*g)
	eqt := 229.18 * (0.000075 + 0.001868*math.Cos(g) - 0.032077*math.Sin(g) - 0.014615*math.Cos(2*g) - 0.040849*math.Sin(2*g)) // minutes
	minutes := float64(t.Hour()*60+t.Minute()) + float64(t.Second())/60
	lon := -(minutes + eqt - 720) / 4 // degrees: noon where the sun is overhead
	return unit(decl, lon*math.Pi/180)
}

// unit is the point at a latitude and longitude (radians) on the unit
// sphere.
func unit(lat, lon float64) (x, y, z float64) {
	return math.Cos(lat) * math.Cos(lon), math.Cos(lat) * math.Sin(lon), math.Sin(lat)
}

func smooth(a, b, v float64) float64 {
	t := math.Max(0, math.Min(1, (v-a)/(b-a)))
	return t * t * (3 - 2*t)
}

func mix(a, b, t float64) float64 { return a + (b-a)*t }

func to8(v float64) uint8 { return uint8(math.Max(0, math.Min(255, v*255+0.5))) }

// fbm is fractal value noise at a point, 0–1, of so many octaves: clouds'
// shapes.
func fbm(x, y, z float64, octaves int) float64 {
	sum, amp, norm := 0.0, 0.5, 0.0
	for range octaves {
		sum += amp * vnoise(x, y, z)
		norm += amp
		x, y, z = x*2.03+1.7, y*2.03-0.9, z*2.03+3.1
		amp *= 0.5
	}
	return sum / norm
}

// vnoise is value noise: random values at the integer lattice, smoothly
// interpolated.
func vnoise(x, y, z float64) float64 {
	xi, yi, zi := math.Floor(x), math.Floor(y), math.Floor(z)
	fx, fy, fz := x-xi, y-yi, z-zi
	ux, uy, uz := fx*fx*(3-2*fx), fy*fy*(3-2*fy), fz*fz*(3-2*fz)
	ix, iy, iz := int64(xi), int64(yi), int64(zi)
	v := func(dx, dy, dz int64) float64 { return hash(ix+dx, iy+dy, iz+dz) }
	return mix(
		mix(mix(v(0, 0, 0), v(1, 0, 0), ux), mix(v(0, 1, 0), v(1, 1, 0), ux), uy),
		mix(mix(v(0, 0, 1), v(1, 0, 1), ux), mix(v(0, 1, 1), v(1, 1, 1), ux), uy), uz)
}

func hash(x, y, z int64) float64 {
	h := uint64(x)*0x9E3779B97F4A7C15 ^ uint64(y)*0xC2B2AE3D27D4EB4F ^ uint64(z)*0x165667B19E3779F9
	h ^= h >> 29
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 32
	return float64(h>>11) / float64(1<<53)
}

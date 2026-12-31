package server

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"math"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/adejong5/dlcars/internal/clouds"
	"github.com/adejong5/dlcars/internal/forecast"
	"github.com/adejong5/dlcars/internal/globe"
	"github.com/adejong5/dlcars/internal/ha"
	"github.com/adejong5/dlcars/internal/site"
	"github.com/adejong5/dlcars/internal/view"
)

// Weather sections: a weather entity over the Earth seen from orbit
// (internal/globe), centered on Home Assistant's home, with readouts. The
// section draws again whole when its entity, its forecast (a state of its
// own, forecast.<object_id>, internal/forecast) or its alert changes; the
// planet's picture has an address of its own for the place, the weather
// and the time to the globeStep, so a console fetches it again only when
// one of them changes.

// globeSize is the planet's picture's size in pixels: sharp at twice the
// size a column shows it; globeSmall a compact layout's.
const (
	globeSize  = 384
	globeSmall = 256
)

// limbView frames a profile layout's planet: its edge seen from low orbit,
// across a picture 640×240, the place 50° in from the edge. The limb's
// marks in the template's SVG (weather-profile) are drawn to it.
var limbView = globe.View{W: 640, H: 240, R: 520, CY: 580, Tilt: 50}

// limbTall is limbView's greatest height for a profile with a height of
// its own: the same edge with the planet below it, down to a square, of
// which the page shows the top, as tall as the section says. limbStep is
// the step its heights are drawn to, and limbSlack how much more than its
// page's layout asks for is drawn, for a console that shows the picture
// narrower than the page reckons.
const (
	limbTall  = 640
	limbStep  = 80
	limbSlack = 1.15
)

// limbHeight is the height of the drawing for a profile whose picture is
// aspect times as tall as it is wide (site.Weather.Aspect; 0: unknown):
// what the picture shows and limbSlack more, to a limbStep, from
// limbView's to limbTall.
func limbHeight(aspect float64) int {
	if aspect <= 0 {
		return limbTall
	}
	h := int(math.Ceil(aspect*limbSlack*float64(limbView.W)/limbStep)) * limbStep
	return max(limbView.H, min(limbTall, h))
}

// globeStep is how far the sun moves the day's edge before the planet is
// drawn again.
const globeStep = 10 * time.Minute

// weatherView is a weather section as the page draws it.
type weatherView struct {
	view.Weather
	ID string
	// the animation, when the section has one (wx-anim): two pictures of
	// the clouds, to slide over the planet, where each is in its slide by
	// the server's clock (a negative animation-delay), and a storm's
	// flashes
	Clouds [2]string
	Phases [2]string
	Bolts  []wxBolt
	// the parts it shows: the temperature, humidity, today's range, the
	// condition in words and on the planet, and the alert
	ShowTemp, ShowHumidity, ShowRange, ShowWord, ShowIcon, ShowAlert bool
	Layout                                                           string // of site.WeatherLayouts
	Readouts                                                         []view.Readout
	ValueW                                                           string // the readouts' value slot (readoutValueW)
	MarkPct                                                          string // where the temperature is between the low and high, as a CSS left
	HumSegs                                                          []bool // a profile's humidity meter's segments, top to bottom: lit
	FrameL, FrameR                                                   wxSide // a frame's sides: the humidity's meter and the temperature's
	LimbHeight                                                       string // a profile's picture's height, a CSS length; "": its own shape's
	LimbH                                                            int    // a profile's drawing's height: limbView's, or limbHeight's
	LimbPad                                                          string // with LimbHeight, that drawing's height over its width, as a CSS padding
	Hud                                                              wxHud  // where the place is on the planet, and what points to it
	Globe                                                            string // the planet's picture's address
	GlobeID                                                          string // its element's: a swap keeps the element, not drawing it again, while the picture is the same
}

// weatherReads are the states a weather section shows: its entity's, its
// forecast's and its alert's.
func weatherReads(w *site.Weather) []string {
	ids := []string{w.Entity, forecast.ID(w.Entity)}
	if w.Alert != nil {
		ids = append(ids, w.Alert.Entity)
	}
	return ids
}

// weatherIn gathers what a weather section shows.
func (s *Server) weatherIn(w *site.Weather) view.WeatherIn {
	in := view.WeatherIn{Now: time.Now().In(s.location())}
	if demo, ok := demoWeatherIn(w, in.Now); ok {
		return demo
	}
	if st, ok := s.src.State(w.Entity); ok {
		in.State, in.Known, in.Attrs = st.State, true, st.Attributes
	}
	if fc, ok := s.src.State(forecast.ID(w.Entity)); ok {
		in.ForecastKind = fc.State
		in.Forecast, _ = fc.Attributes["forecast"].([]any)
	}
	if a := w.Alert; a != nil {
		in.HasAlert, in.SeverityAttr, in.TitleAttr = true, a.Severity, a.TitleAttr
		if st, ok := s.src.State(a.Entity); ok {
			in.AlertState, in.AlertKnown, in.AlertAttrs = st.State, true, st.Attributes
		}
	}
	return in
}

// location is Home Assistant's time zone, or the server's.
func (s *Server) location() *time.Location {
	if h, ok := s.ha.(ha.Historian); ok {
		return h.Location()
	}
	return time.Local
}

// renderWeather builds a weather section's view; id is its slot's.
func (s *Server) renderWeather(id string, w *site.Weather) weatherView {
	v := weatherView{Weather: view.RenderWeather(s.weatherIn(w)), ID: id, Layout: w.Layout,
		ShowTemp: w.Shows("temperature"), ShowHumidity: w.Shows("humidity"), ShowRange: w.Shows("high_low"), ShowAlert: w.Shows("alert")}
	if w.Shows("condition") {
		v.ShowWord = w.Condition != "icon"
		v.ShowIcon = w.Condition != "word"
	}
	if v.ShowTemp {
		v.Readouts = append(v.Readouts, v.Weather.Temp)
	}
	if v.ShowHumidity {
		v.Readouts = append(v.Readouts, v.Weather.Humidity)
	}
	widest := 2.0
	for _, r := range v.Readouts {
		widest = max(widest, float64(len([]rune(r.Value))))
	}
	v.ValueW = readoutValueW(widest)
	v.MarkPct = strconv.FormatFloat(v.Mark*100, 'f', 1, 64) + "%"
	if w.Layout == "frame" {
		v.FrameL, v.FrameR = frameSides(v)
	}
	if w.Layout == "profile" && v.ShowHumidity {
		h, _ := strconv.Atoi(v.Weather.Humidity.Value) // 0 while unknown
		lit := (h*humSegs + 50) / 100
		for i := range humSegs {
			v.HumSegs = append(v.HumSegs, i >= humSegs-lit)
		}
	}
	p := s.globeParams(w, v.Weather, time.Now())
	if p.View != nil {
		v.LimbHeight, v.LimbH = w.Height, p.View.H
		v.LimbPad = strconv.FormatFloat(float64(p.View.H)/float64(p.View.W)*100, 'f', -1, 64) + "%"
	}
	v.Hud = hudOf(p)
	key := globeKey(p)
	v.Globe = "_/globe/" + id + ".jpg?v=" + key
	v.GlobeID = id + "-g" + key
	if w.Animate {
		// Every swap of the section starts its animations again; begun
		// where the clock has them, they carry on where they were.
		now := float64(time.Now().UnixMilli()) / 1000
		for i := range v.Clouds {
			v.Clouds[i] = "_/globe/" + id + "-c" + strconv.Itoa(i) + ".png?v=" + globeKey(cloudParams(p, i))
			v.Phases[i] = secs(-math.Mod(now+float64(i)*cloudSlide/2, cloudSlide))
		}
		if w.Shows("condition") && w.Condition != "word" {
			v.Bolts = bolts(p, v.Weather.Sky.Glyph, now)
		}
	}
	return v
}

// cloudSlide is how long a cloud picture takes to slide across the planet,
// in seconds: components.compat.css's wx-flow.
const cloudSlide = 20.0

// secs is a CSS time.
func secs(f float64) string { return strconv.FormatFloat(f, 'f', 1, 64) + "s" }

// cloudDrift is how far the second picture of the clouds has moved on
// from the first: the page slides each across in turn.
const cloudDrift = 0.08

// cloudParams are a section's cloud layer's, the first or second: half
// the planet's size (the clouds are soft), the second's clouds moved on.
func cloudParams(p globe.Params, i int) globe.Params {
	p.Layer, p.Drift = globe.LayerClouds, float64(i)*cloudDrift
	if p.View == nil {
		// the whole planet's, the clouds drawn 1.15 times as big, so
		// slid across it they still cover it (components.compat.css)
		n := p.Size / 2
		p.View = &globe.View{W: n, H: n, R: globe.Radius * float64(n) * 1.15, CY: float64(n) / 2}
		p.Size = 0
		return p
	}
	v := *p.View
	// a tenth wider than the picture, so the clouds slid across still
	// reach its sides
	v.W, v.H, v.R, v.CY = v.W*11/20, v.H/2, v.R/2, v.CY/2
	p.View = &v
	return p
}

// wxBolt is a lightning flash on the planet: where (percentages of the
// picture), how big, and its timing.
type wxBolt struct {
	X, Y, Size, Delay, Dur string
}

// bolts are a storm's lightning flashes, near the place, each on its own
// beat so they never fall into a rhythm.
func bolts(p globe.Params, glyph string, now float64) []wxBolt {
	if glyph != "bolt" && glyph != "storm" {
		return nil
	}
	offs := [][2]float64{{1.2, -2.5}, {-2.2, 1.8}, {3.4, 2.6}, {-0.8, -4.6}, {-3.6, -1.2}}
	durs := []float64{6.3, 8.9, 7.4, 10.7, 9.6}
	delays := []float64{0.4, 2.9, 5.1, 1.7, 7.2}
	size, spread := 14.0, 2.6 // the whole planet, smaller: further apart in degrees
	if p.View != nil {
		size, spread = 7, 1
	}
	var out []wxBolt
	for i, o := range offs {
		fx, fy, ok := globe.Locate(p, p.Lat+o[0]*spread, p.Lon+o[1]*spread)
		if !ok {
			continue
		}
		pct := func(f float64) string { return strconv.FormatFloat(f*100, 'f', 2, 64) + "%" }
		out = append(out, wxBolt{X: pct(fx), Y: pct(fy), Size: pct(size / 100), Delay: secs(-math.Mod(now+delays[i], durs[i])), Dur: secs(durs[i])})
	}
	return out
}

// wxSide is a frame layout's side: a bracket with a meter on it, or plain
// when Meter is nil.
type wxSide struct {
	Side  string // left or right
	Meter *wxMeter
}

// wxMeter is a meter on a frame's bracket: a scale up its side, a band
// lit on it, and a marker at the value. The positions are CSS tops, from
// the scale's top.
type wxMeter struct {
	Ticks          []wxTick
	Pieces         []wxPiece // the outer column's
	BandTop, BandH string
	Mark           string // "": no value
	Value          string // the value as the marker shows it
	Label          string // what it measures
}

// wxPiece is a piece of a meter's outer column, Alt the other color.
type wxPiece struct {
	Top, Height string
	Alt         bool
}

type wxTick struct {
	Top, Label string // Label "": a minor tick
	In         bool   // on the band
}

// frameSides are a frame layout's meters: the humidity on the left, 0 to
// 100% with the band up to it, and the temperature on the right, on a
// scale a step past today's low and high with the band between them, or
// round the temperature without a range.
func frameSides(v weatherView) (left, right wxSide) {
	left, right = wxSide{Side: "left"}, wxSide{Side: "right"}
	if v.ShowHumidity {
		h, err := strconv.Atoi(v.Weather.Humidity.Value)
		m := meterOn(0, 100, 20, 0, float64(h), float64(h), err == nil, "Humidity")
		if err == nil {
			m.Value = v.Weather.Humidity.Value + "%"
		}
		left.Meter = m
	}
	if v.ShowTemp {
		t, err := scaleTemp(v.Weather.Temp.Value)
		lo, e1 := scaleTemp(v.Weather.Low)
		hi, e2 := scaleTemp(v.Weather.High)
		ranged := v.ShowRange && e1 == nil && e2 == nil && hi >= lo
		if !ranged {
			if err != nil {
				t = 0
			}
			lo, hi = t, t
		}
		step := 1
		for _, st := range []int{1, 2, 5, 10, 20} {
			step = st
			if (hi-lo)/st <= 5 {
				break
			}
		}
		min := floorTo(lo, step) - step
		max := ceilTo(hi, step) + step
		if !ranged {
			min, max = floorTo(t, step)-3*step, ceilTo(t, step)+3*step
		}
		m := meterOn(float64(min), float64(max), float64(step), float64(lo), float64(hi), float64(t), err == nil, "Temp")
		if !ranged {
			m.BandTop, m.BandH = "0%", "0%"
			for i := range m.Ticks {
				m.Ticks[i].In = false
			}
		}
		if err == nil {
			m.Value = v.Weather.Temp.Value + "°"
		}
		right.Meter = m
	}
	return left, right
}

// meterOn is a meter from min (its foot) to max (its head), labelled
// every step with a minor tick between, its band from lo up to hi, and its
// value v marked when known. A band that ends at the value is empty while
// it isn't known.
func meterOn(min, max, step, lo, hi, v float64, known bool, label string) *wxMeter {
	at := func(x float64) float64 { return math.Max(0, math.Min(1, (max-x)/(max-min))) }
	m := &wxMeter{Label: label}
	steps := minInt(int(math.Round((max-min)/step)), maxScaleSteps)
	for i := 0; i <= steps; i++ {
		x := max - float64(i)*step
		m.Ticks = append(m.Ticks, wxTick{Top: pct(at(x)), Label: scaleLabel(x), In: known && x >= lo-step/4 && x <= hi+step/4})
		if x-step/2 > min-step/4 && step >= 2 {
			m.Ticks = append(m.Ticks, wxTick{Top: pct(at(x - step/2))})
		}
	}
	// the outer column in pieces of two steps, from the head; the last
	// may be shorter
	for i, alt := 0, false; i < steps; i, alt = i+2, !alt {
		x := max - float64(i)*step
		top, foot := at(x), at(math.Max(min, x-2*step))
		m.Pieces = append(m.Pieces, wxPiece{Top: pct(top), Height: pct(foot - top), Alt: alt})
	}
	m.BandTop, m.BandH = pct(at(hi)), pct(at(lo)-at(hi))
	if known {
		m.Mark = pct(at(v))
	}
	return m
}

// maxScaleSteps bounds a meter's scale, whatever Home Assistant says.
const maxScaleSteps = 40

// scaleTemp is a temperature for a frame's scale: a whole number, held
// to ±200, as no weather is hotter or colder and a bad value from Home
// Assistant mustn't make a scale without end.
func scaleTemp(s string) (int, error) {
	n, err := strconv.Atoi(s)
	return max(-200, min(200, n)), err
}

// minInt is the lesser: meterOn's min and max are its scale's.
func minInt(a, b int) int { return min(a, b) }

// scaleLabel is a scale's number, three digits as LCARS scales have them.
func scaleLabel(x float64) string {
	n := int(math.Round(x))
	if n < 0 {
		return fmt.Sprintf("-%02d", -n)
	}
	return fmt.Sprintf("%03d", n)
}

func pct(f float64) string { return strconv.FormatFloat(f*100, 'f', 2, 64) + "%" }

func floorTo(n, step int) int {
	if n >= 0 {
		return n / step * step
	}
	return -ceilTo(-n, step)
}

func ceilTo(n, step int) int {
	if n >= 0 {
		return (n + step - 1) / step * step
	}
	return -floorTo(-n, step)
}

// humSegs is how many segments a profile's humidity meter has.
const humSegs = 12

// globeParams are the planet's: the place, the time to the globeStep, the
// clouds of the weather there when the section shows the condition on the
// planet, and the layout's frame.
func (s *Server) globeParams(w *site.Weather, v view.Weather, now time.Time) globe.Params {
	p := globe.Params{Lat: w.Lat, Lon: w.Lon, Size: globeSize, Time: now.Truncate(globeStep).UTC()}
	switch w.Layout {
	case "compact":
		p.Size = globeSmall
	case "profile":
		lv := limbView
		if w.Height != "" {
			lv.H = limbHeight(w.Aspect)
		}
		p.Size, p.View = 0, &lv
	}
	if !w.Where {
		if h, ok := s.ha.(ha.Homer); ok {
			p.Lat, p.Lon, _ = h.Home()
		}
	}
	sky := view.SkyOf("")
	if w.Shows("condition") && w.Condition != "word" {
		sky = v.Sky
	}
	p.Sky = globe.Sky{Cover: sky.Cover, Dark: sky.Dark, Haze: sky.Haze}
	if w.Clouds == "live" {
		p.Clouds = s.clouds.Map()
	}
	p.Tropics = w.Layout != "profile" // a profile's place stays in its strip
	if w.Animate {
		p.Layer = globe.LayerEarth // its clouds come apart, to move
	}
	return p
}

// globeKey names a drawing of the planet: the same for the same picture.
// It's keyed with a secret of the process's, so the address doesn't give
// away the place, finer than the picture does, to anyone who has it.
func globeKey(p globe.Params) string {
	h := hmac.New(sha256.New, globeSecret[:])
	sky := p.Sky
	if p.Layer == globe.LayerEarth {
		sky = globe.Sky{} // drawn without it: the same for any weather
	}
	if m := p.Clouds; m != nil && p.Layer != globe.LayerEarth {
		sky.Cover, sky.Dark = 0, 0 // the map's clouds, not the weather's
		fmt.Fprintf(h, "map|%d|%d|", m.W, m.Time.Unix())
	}
	fmt.Fprintf(h, "%.3f|%.3f|%d|%d|%.2f|%.2f|%.2f|%d|%g|%t", p.Lat, p.Lon, p.Size, p.Time.Unix(), sky.Cover, sky.Dark, sky.Haze, p.Layer, p.Drift, p.Tropics)
	if v := p.View; v != nil {
		fmt.Fprintf(h, "|%d|%d|%g|%g|%g", v.W, v.H, v.R, v.CY, v.Tilt)
	}
	return hex.EncodeToString(h.Sum(nil)[:10])
}

var globeSecret = func() (k [32]byte) {
	_, _ = rand.Read(k[:]) // never fails (crypto/rand)
	return k
}()

// globeCache keeps the planets drawn, as JPEGs, by globeKey: those of this
// step of the sun and the last, up to globesKept. A planet asked for while
// it is being drawn is drawn once; no more than globeDraws are drawn at a
// time.
type globeCache struct {
	mu    sync.Mutex
	drawn map[string]*globeDrawing
	draws chan struct{}
}

type globeDrawing struct {
	at   time.Time // the step of the sun
	done chan struct{}
	b    []byte
	err  error
}

// globesKept bounds the planets kept: many places and weathers.
const globesKept = 64

// globeDraws is how many planets are drawn at a time: each takes a core.
var globeDraws = max(1, runtime.NumCPU()/2)

func (c *globeCache) get(key string, at time.Time, draw func() ([]byte, error)) ([]byte, error) {
	c.mu.Lock()
	if d, ok := c.drawn[key]; ok {
		c.mu.Unlock()
		<-d.done
		return d.b, d.err
	}
	if c.drawn == nil {
		c.drawn = map[string]*globeDrawing{}
		c.draws = make(chan struct{}, globeDraws)
	}
	c.prune(at)
	d := &globeDrawing{at: at, done: make(chan struct{})}
	c.drawn[key] = d
	c.mu.Unlock()

	c.draws <- struct{}{}
	d.b, d.err = draw()
	<-c.draws
	close(d.done)
	if d.err != nil {
		c.mu.Lock()
		delete(c.drawn, key)
		c.mu.Unlock()
	}
	return d.b, d.err
}

// prune drops the drawings of steps before the last, and the oldest past
// globesKept, making room for one more. c.mu is held.
func (c *globeCache) prune(now time.Time) {
	for k, d := range c.drawn {
		if d.at.Before(now.Add(-globeStep)) {
			delete(c.drawn, k)
		}
	}
	for len(c.drawn) >= globesKept {
		oldest := ""
		for k, d := range c.drawn {
			if oldest == "" || d.at.Before(c.drawn[oldest].at) {
				oldest = k
			}
		}
		delete(c.drawn, oldest)
	}
}

// globeJPEG is the planet over the page's black, as a JPEG: a tenth of a
// PNG's bytes for the console to fetch and decode.
func globeJPEG(p globe.Params) ([]byte, error) {
	img := globe.Render(p)
	rgb := image.NewRGBA(img.Bounds())
	draw.Draw(rgb, rgb.Bounds(), image.Black, image.Point{}, draw.Src)
	draw.Draw(rgb, rgb.Bounds(), img, image.Point{}, draw.Over)
	var buf bytes.Buffer
	err := jpeg.Encode(&buf, rgb, &jpeg.Options{Quality: 85})
	return buf.Bytes(), err
}

// globePNG is a cloud layer, over nothing.
func globePNG(p globe.Params) ([]byte, error) {
	var buf bytes.Buffer
	err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&buf, globe.Render(p))
	return buf.Bytes(), err
}

// handleGlobe serves a weather section's planet, /<site>/_/globe/<id>.jpg,
// and its clouds when they move, <id>-c0.png and <id>-c1.png, as they are
// now. Its address changes with the picture (renderWeather), so a
// browser keeps it.
func (s *Server) handleGlobe(w http.ResponseWriter, r *http.Request) {
	_, ix, ok := s.requestSite(w, r)
	if !ok {
		return
	}
	s.serveGlobe(w, r, func(id string) *site.Weather { return ix.weatherByID[id] })
}

// serveGlobe serves a planet or its clouds, the weather section's whose id
// the file names, of those find finds.
func (s *Server) serveGlobe(w http.ResponseWriter, r *http.Request, find func(id string) *site.Weather) {
	// <id>.jpg the planet, <id>-c0.png and <id>-c1.png its clouds
	file, layer := r.PathValue("file"), -1
	id, known := strings.CutSuffix(file, ".jpg")
	if c, isPNG := strings.CutSuffix(file, ".png"); isPNG {
		for i, sfx := range []string{"-c0", "-c1"} {
			if base, ok := strings.CutSuffix(c, sfx); ok {
				id, layer, known = base, i, true
			}
		}
	}
	var wx *site.Weather
	if known {
		wx = find(id)
	}
	if wx == nil || (layer >= 0 && !wx.Animate) {
		http.NotFound(w, r)
		return
	}
	p := s.globeParams(wx, view.RenderWeather(s.weatherIn(wx)), time.Now())
	encode := globeJPEG
	ctype := "image/jpeg"
	if layer >= 0 {
		p = cloudParams(p, layer)
		encode, ctype = globePNG, "image/png"
	}
	key := globeKey(p)
	if r.Header.Get("If-None-Match") == `"`+key+`"` { // the picture it has
		w.WriteHeader(http.StatusNotModified)
		return
	}
	b, err := s.globes.get(key, p.Time, func() ([]byte, error) { return encode(p) })
	if err != nil {
		s.log.Error("draw planet", "err", err)
		http.Error(w, "draw error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", ctype)
	if r.URL.Query().Get("v") == key {
		w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	w.Header().Set("ETag", `"`+key+`"`)
	_, _ = w.Write(b)
}

// wxHud is where the place is on a planet in a 200×200 square (the HUD's
// SVG), and what points to it: Y its height, DY how far that is below the
// middle, and the condition's symbol GlyphY from the top, with the line
// from the place to it.
type wxHud struct {
	Y, DY, GlyphY string
	Callout       string
}

// hudOf is the HUD of a planet drawn with p, its place where Locate has it:
// in the middle, or above or below it when the planet is turned no
// further than the tropics.
func hudOf(p globe.Params) wxHud {
	_, fy, _ := globe.Locate(p, p.Lat, p.Lon)
	y := math.Round(fy * 200)
	gy := max(2, min(150, y-60)) // the symbol's box, 48 square, up and right of the place
	gc := gy + 24
	sy := y - 6 // the line leaves the reticle toward the symbol
	if gc > y {
		sy = y + 6
	}
	ex := 106 + math.Abs(gc-sy) // at 45°, then across to the box
	callout := fmt.Sprintf("M106 %g L%g %g H146", sy, ex, gc)
	if ex > 146 {
		callout = fmt.Sprintf("M106 %g L146 %g", sy, gc)
	}
	f := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	return wxHud{Y: f(y), DY: f(y - 100), GlyphY: f(gy), Callout: callout}
}

// cloudWidth is the width of the cloud map (clouds.Widths) the planets of
// a site's weather sections need, as their pages show them: their clouds'
// detail where they're sharpest, the place's, but no finer than a page
// shows it, and half as fine for clouds that move (cloudParams draws them
// at half the size). 0 for a site without weather sections.
func cloudWidth(shown []site.WeatherShown) int {
	need := 0.0 // pixels a degree
	for _, ws := range shown {
		drawn, r := float64(globeSize), globe.Radius*globeSize
		switch ws.Layout {
		case "compact":
			drawn, r = globeSmall, globe.Radius*globeSmall
		case "profile":
			drawn, r = float64(limbView.W), limbView.R
		}
		perDeg := r * min(1, ws.Width/drawn) * math.Pi / 180
		if ws.Animate {
			perDeg /= 2
		}
		need = max(need, perDeg)
	}
	if len(shown) == 0 {
		return 0
	}
	for _, w := range clouds.Widths {
		if float64(w)/360 >= 0.9*need {
			return w
		}
	}
	return clouds.Widths[len(clouds.Widths)-1]
}

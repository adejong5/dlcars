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
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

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

// globeStep is how far the sun moves the day's edge before the planet is
// drawn again.
const globeStep = 10 * time.Minute

// weatherView is a weather section as the page draws it.
type weatherView struct {
	view.Weather
	ID string
	// the parts it shows: the temperature, humidity, today's range, the
	// condition in words and on the planet, and the alert
	ShowTemp, ShowHumidity, ShowRange, ShowWord, ShowIcon, ShowAlert bool
	Layout                                                           string // of site.WeatherLayouts
	Readouts                                                         []view.Readout
	ValueW                                                           string // the readouts' value slot (readoutValueW)
	MarkPct                                                          string // where the temperature is between the low and high, as a CSS left
	HumSegs                                                          []bool // a profile's humidity meter's segments, top to bottom: lit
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
	if w.Layout == "profile" && v.ShowHumidity {
		h, _ := strconv.Atoi(v.Weather.Humidity.Value) // 0 while unknown
		lit := (h*humSegs + 50) / 100
		for i := range humSegs {
			v.HumSegs = append(v.HumSegs, i >= humSegs-lit)
		}
	}
	p := s.globeParams(w, v.Weather, time.Now())
	key := globeKey(p)
	v.Globe = "_/globe/" + id + ".jpg?v=" + key
	v.GlobeID = id + "-g" + key
	return v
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
	return p
}

// globeKey names a drawing of the planet: the same for the same picture.
// It's keyed with a secret of the process's, so the address doesn't give
// away the place, finer than the picture does, to anyone who has it.
func globeKey(p globe.Params) string {
	h := hmac.New(sha256.New, globeSecret[:])
	fmt.Fprintf(h, "%.3f|%.3f|%d|%d|%.2f|%.2f|%.2f", p.Lat, p.Lon, p.Size, p.Time.Unix(), p.Sky.Cover, p.Sky.Dark, p.Sky.Haze)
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

// handleGlobe serves a weather section's planet, /<site>/_/globe/<id>.jpg,
// as it is now. Its address changes with the picture (renderWeather), so a
// browser keeps it.
func (s *Server) handleGlobe(w http.ResponseWriter, r *http.Request) {
	_, ix, ok := s.requestSite(w, r)
	if !ok {
		return
	}
	id, isJPEG := strings.CutSuffix(r.PathValue("file"), ".jpg")
	wx, found := ix.weatherByID[id]
	if !isJPEG || !found {
		http.NotFound(w, r)
		return
	}
	p := s.globeParams(wx, view.RenderWeather(s.weatherIn(wx)), time.Now())
	key := globeKey(p)
	if r.Header.Get("If-None-Match") == `"`+key+`"` { // the picture it has
		w.WriteHeader(http.StatusNotModified)
		return
	}
	b, err := s.globes.get(key, p.Time, func() ([]byte, error) { return globeJPEG(p) })
	if err != nil {
		s.log.Error("draw planet", "err", err)
		http.Error(w, "draw error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	if r.URL.Query().Get("v") == key {
		w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	w.Header().Set("ETag", `"`+key+`"`)
	_, _ = w.Write(b)
}

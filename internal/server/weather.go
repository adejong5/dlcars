package server

import (
	"bytes"
	"fmt"
	"hash/fnv"
	"image/png"
	"net/http"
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
// size a column shows it.
const globeSize = 384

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
	Readouts                                                         []view.Readout
	ValueW                                                           string // the readouts' value slot (readoutValueW)
	MarkPct                                                          string // where the temperature is between the low and high, as a CSS left
	Globe                                                            string // the planet's picture's address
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
	v := weatherView{Weather: view.RenderWeather(s.weatherIn(w)), ID: id,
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
	p := s.globeParams(w, v.Weather, time.Now())
	v.Globe = "_/globe/" + id + ".png?v=" + globeKey(p)
	return v
}

// globeParams are the planet's: the place, the time to the globeStep, and
// the clouds of the weather there when the section shows the condition on
// the planet.
func (s *Server) globeParams(w *site.Weather, v view.Weather, now time.Time) globe.Params {
	p := globe.Params{Lat: w.Lat, Lon: w.Lon, Size: globeSize, Time: now.Truncate(globeStep).UTC()}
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
func globeKey(p globe.Params) string {
	h := fnv.New64a()
	fmt.Fprintf(h, "%.3f|%.3f|%d|%d|%.2f|%.2f|%.2f", p.Lat, p.Lon, p.Size, p.Time.Unix(), p.Sky.Cover, p.Sky.Dark, p.Sky.Haze)
	return strconv.FormatUint(h.Sum64(), 36)
}

// globeCache keeps the planets drawn last, as PNGs, by globeKey.
type globeCache struct {
	mu    sync.Mutex
	pngs  map[string][]byte
	order []string
}

// globesKept is how many drawings of the planet the server keeps: a
// few places and weathers, across a step of the sun.
const globesKept = 8

func (c *globeCache) get(key string, draw func() ([]byte, error)) ([]byte, error) {
	c.mu.Lock()
	if b, ok := c.pngs[key]; ok {
		c.mu.Unlock()
		return b, nil
	}
	c.mu.Unlock()
	b, err := draw()
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pngs == nil {
		c.pngs = map[string][]byte{}
	}
	if _, ok := c.pngs[key]; !ok {
		c.pngs[key] = b
		c.order = append(c.order, key)
		if len(c.order) > globesKept {
			delete(c.pngs, c.order[0])
			c.order = c.order[1:]
		}
	}
	return b, nil
}

// handleGlobe serves a weather section's planet, /<site>/_/globe/<id>.png,
// as it is now. Its address changes with the picture (renderWeather), so a
// browser keeps it.
func (s *Server) handleGlobe(w http.ResponseWriter, r *http.Request) {
	_, ix, ok := s.requestSite(w, r)
	if !ok {
		return
	}
	id, isPNG := strings.CutSuffix(r.PathValue("file"), ".png")
	wx, found := ix.weatherByID[id]
	if !isPNG || !found {
		http.NotFound(w, r)
		return
	}
	p := s.globeParams(wx, view.RenderWeather(s.weatherIn(wx)), time.Now())
	key := globeKey(p)
	b, err := s.globes.get(key, func() ([]byte, error) {
		var buf bytes.Buffer
		err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, globe.Render(p))
		return buf.Bytes(), err
	})
	if err != nil {
		s.log.Error("draw planet", "err", err)
		http.Error(w, "draw error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	if r.URL.Query().Get("v") == key {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	w.Header().Set("ETag", `"`+key+`"`)
	_, _ = w.Write(b)
}

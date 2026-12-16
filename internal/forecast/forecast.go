// Package forecast follows the forecasts of the weather entities the sites
// show. Home Assistant keeps a forecast out of its entity's attributes
// (weather/subscribe_forecast sends it), so each is kept here as a state
// of its own, forecast.<object_id>, beside Home Assistant's: the pages
// follow it as they follow an entity.
package forecast

import (
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/adejong5/dlcars/internal/ha"
)

// Domain is the forecasts' states' domain.
const Domain = "forecast"

// ID is the state that holds a weather entity's forecast: its state is the
// forecast's kind (daily, twice_daily or hourly), and its forecast
// attribute the entries, as Home Assistant sends them; while there is none
// it is unknown, and while Home Assistant refuses every kind, unavailable,
// with why in its error attribute.
func ID(weather string) string {
	return Domain + "." + strings.TrimPrefix(weather, "weather.")
}

// IsID reports whether id is a forecast's state.
func IsID(id string) bool { return strings.HasPrefix(id, Domain+".") }

// Follower follows the weather entities' forecasts (Source).
type Follower struct {
	src   ha.Source
	sub   ha.ForecastSubscriber // nil: the source has no forecasts
	store *ha.Store
	log   *slog.Logger

	mu      sync.Mutex
	sites   map[string][]string // the weather entities each site shows
	follows map[string]*follow  // by weather entity
	closed  bool
}

// follow is one entity's forecast: the kind it tries (ForecastKinds'
// index) and its subscription's cancel.
type follow struct {
	kind   int
	cancel func()
}

// New returns a follower of forecasts from from, if it has them, for
// src's states (Source).
func New(src, from ha.Source, log *slog.Logger) *Follower {
	sub, _ := from.(ha.ForecastSubscriber)
	return &Follower{src: src, sub: sub, store: ha.NewStore(), log: log, sites: map[string][]string{}, follows: map[string]*follow{}}
}

// SetSite makes the weather entities a site shows weathers, in place of
// those it had: forecasts no site shows any more are dropped. nil drops
// them all.
func (f *Follower) SetSite(siteName string, weathers []string) {
	f.mu.Lock()
	if len(weathers) == 0 {
		delete(f.sites, siteName)
	} else {
		f.sites[siteName] = slices.Clone(weathers)
	}
	want := map[string]bool{}
	for _, ws := range f.sites {
		for _, w := range ws {
			want[w] = true
		}
	}
	var start []string
	for w, fl := range f.follows {
		if !want[w] {
			if fl.cancel != nil {
				go fl.cancel()
			}
			delete(f.follows, w)
			f.store.Delete(ID(w))
		}
	}
	for w := range want {
		if _, ok := f.follows[w]; !ok && !f.closed {
			f.follows[w] = &follow{}
			f.store.Set(ha.State{EntityID: ID(w), State: "unknown", Attributes: map[string]any{}, LastUpdated: time.Now().UTC()})
			start = append(start, w)
		}
	}
	f.mu.Unlock()
	for _, w := range start {
		f.subscribe(w)
	}
}

// subscribe follows w's forecast of the kind its follow tries.
func (f *Follower) subscribe(w string) {
	if f.sub == nil {
		return
	}
	f.mu.Lock()
	fl, ok := f.follows[w]
	if !ok || f.closed {
		f.mu.Unlock()
		return
	}
	kind := ha.ForecastKinds[fl.kind]
	f.mu.Unlock()
	// The mock reports before SubscribeForecast returns: no lock is held.
	cancel := f.sub.SubscribeForecast(w, kind, func(r ha.ForecastResult) { f.report(w, fl, r) })
	f.mu.Lock()
	if f.follows[w] == fl && !f.closed && fl.cancel == nil && ha.ForecastKinds[fl.kind] == kind {
		fl.cancel = cancel
		f.mu.Unlock()
		return
	}
	f.mu.Unlock()
	cancel() // dropped, or moved on to another kind, meanwhile
}

// report keeps a forecast Home Assistant sent for fl, w's follow; a refusal
// tries the next kind, and after the last says why.
func (f *Follower) report(w string, fl *follow, r ha.ForecastResult) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.follows[w] != fl || f.closed {
		return
	}
	id := ID(w)
	if r.Error == "" {
		entries := make([]any, len(r.Forecast))
		for i, e := range r.Forecast {
			entries[i] = e
		}
		f.store.Set(ha.State{EntityID: id, State: ha.ForecastKinds[fl.kind], Attributes: map[string]any{"forecast": entries}, LastUpdated: time.Now().UTC()})
		return
	}
	if fl.kind < len(ha.ForecastKinds)-1 {
		if fl.cancel != nil {
			go fl.cancel()
			fl.cancel = nil
		}
		fl.kind++
		go f.subscribe(w)
		return
	}
	f.log.Warn("forecast", "entity", w, "err", r.Error)
	f.store.Set(ha.State{EntityID: id, State: "unavailable", Attributes: map[string]any{"error": r.Error}, LastUpdated: time.Now().UTC()})
}

// Close ends every forecast's subscription.
func (f *Follower) Close() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = true
	for w, fl := range f.follows {
		if fl.cancel != nil {
			go fl.cancel()
		}
		delete(f.follows, w)
	}
}

// Source is src with the forecasts: forecast.<object_id> is a state like
// any other, and a subscription follows its changes too.
func (f *Follower) Source() ha.Source { return source{f.src, f} }

type source struct {
	ha.Source
	f *Follower
}

func (s source) State(id string) (ha.State, bool) {
	if IsID(id) {
		return s.f.store.Get(id)
	}
	return s.Source.State(id)
}

func (s source) Subscribe(want func(id string) bool) (*ha.Changes, func()) {
	c, cancel := s.Source.Subscribe(want)
	undo := s.f.store.Join(c)
	return c, func() { cancel(); undo() }
}

func (s source) Version() uint64 { return s.Source.Version() + s.f.store.Version() }

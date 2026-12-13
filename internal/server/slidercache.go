package server

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"time"

	"github.com/adejong5/dlcars/internal/site"
	"github.com/adejong5/dlcars/internal/slider"
)

// How long a slider's drawing is kept, and how many are kept at most.
const (
	sliderFresh = time.Minute
	slidersKept = 128
)

// keptSliderDraw is drawSlider for a site's slider's drawing as it stands (not a
// move): the drawing kept for the same request, the one being made, or a
// new one (drawings.go). A slider shown on several consoles, redrawn on
// each when its entity changes, is drawn once. The key is the whole
// request (the card's config, the entity's state and attributes, the size,
// the theme's colors and the page), so a change to any of them draws it
// again; a drawing is kept only for sliderFresh, in case a template
// ([[[ … ]]]) reads the time. Moves (handleSlider) are never kept: each
// works out a service call. The result is shared: don't change it.
func (s *Server) keptSliderDraw(ctx context.Context, siteName, id string, sl *site.Slider, req slider.Request) (*slider.Result, error) {
	b, err := json.Marshal(req)
	if err != nil {
		return s.drawSlider(ctx, siteName, id, sl, req)
	}
	return s.sliderDrawings.get(ctx, sha256.Sum256(b), "", func() (*slider.Result, time.Duration, error) {
		res, err := s.drawSlider(ctx, siteName, id, sl, req)
		return res, sliderFresh, err
	})
}

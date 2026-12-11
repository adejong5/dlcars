package server

import (
	"bytes"
	"net/http"
	"time"

	"github.com/adejong5/dlcars/internal/site"
)

// pictureView is a picture for the "picture" template: its image's address
// under the site, and how it is shown. Title is the picture frame's.
type pictureView struct {
	Title, Src, Alt string
	Frame           string // none, picture or bracket
	Height, Width   string // CSS lengths; "" for the image's own shape and the column's width
	Fit             string // contain, cover or fill (CSS's background-size), with a Height
}

// newPictureView is picture p showing img (nil: none yet).
func newPictureView(heading string, p *site.Picture, img *site.Image) pictureView {
	v := pictureView{Alt: p.Alt, Frame: p.Frame, Height: p.Height, Width: p.Width, Fit: p.Fit}
	if p.Frame == "picture" {
		v.Title = heading
	}
	if img != nil {
		v.Src = "_/image/" + img.Name
	}
	return v
}

// imageCSP is an image's own Content-Security-Policy: an SVG opened on its
// own, not in a page's <img>, runs no script and loads nothing.
const imageCSP = "default-src 'none'; style-src 'unsafe-inline'; img-src data:; font-src data:; sandbox"

// handleImage serves a picture's image, /<site>/_/image/<name>, from the
// site's images folder or Home Assistant's www folder. Its name is its
// content's hash, so a browser keeps it for a year: a changed file is
// a new name, on a page drawn again.
func (s *Server) handleImage(w http.ResponseWriter, r *http.Request) {
	_, ix, ok := s.requestSite(w, r)
	if !ok {
		return
	}
	img := s.siteImage(ix, r.PathValue("name"))
	if img == nil {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Type", img.Type)
	h.Set("Cache-Control", "public, max-age=31536000, immutable")
	h.Set("Content-Security-Policy", imageCSP)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(img.Data))
}

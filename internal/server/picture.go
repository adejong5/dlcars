package server

import (
	"bytes"
	"html"
	"html/template"
	"net/http"
	"strings"
	"time"

	"github.com/adejong5/dlcars/internal/site"
)

// pictureView is a picture for the "picture" template: its image's address
// under the site, and how it is shown. Title is the picture frame's.
// An entity's picture is in a slot of its own, ID, refreshed with the
// entity (picture-slot).
type pictureView struct {
	ID              string // an entity's picture's slot, which the stream refreshes
	Title, Src, Alt string
	Href, Link      string        // the page a press goes to, and its title
	LinkSlot        string        // the live slot of a link written as a template
	SVG             template.HTML // an inline picture's drawing, in place of Src
	Frame           string        // none, picture or bracket
	Height, Width   string        // CSS lengths; "" for the image's own shape and the column's width
	Fit             string        // contain, cover or fill (CSS's background-size), with a Height
	Sized           bool          // a camera's frame: page.js asks for Src at the size the picture is shown (data-src)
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
	if p.Inline && img != nil && img.Inline != nil {
		v.SVG = inlineSVG(img.Inline, p)
	}
	return v
}

// svgAspect is how an inline drawing fills a box of a set height, as fit
// says: CSS's background-size in SVG's words.
var svgAspect = map[string]string{"contain": "xMidYMid meet", "cover": "xMidYMid slice", "fill": "none"}

// inlineSVG is a picture's drawing as it goes in the page: the rebuilt SVG
// (site.InlineSVG, escaped already) with the picture's size and alt text.
func inlineSVG(svg *site.InlineSVG, p *site.Picture) template.HTML {
	var b strings.Builder
	b.WriteString(`<svg class="picture-svg ` + html.EscapeString(svg.Class) + `"` + svg.Attrs)
	aspect := "xMidYMid meet"
	if p.Height != "" {
		aspect = svgAspect[p.Fit]
	}
	b.WriteString(` preserveAspectRatio="` + aspect + `"`)
	if p.Alt != "" {
		b.WriteString(` role="img" aria-label="` + html.EscapeString(p.Alt) + `"`)
	} else {
		b.WriteString(` aria-hidden="true"`)
	}
	var style []string
	if p.Height != "" {
		style = append(style, "height:"+p.Height)
	}
	if p.Width != "" {
		style = append(style, "width:"+p.Width)
	}
	if len(style) > 0 {
		b.WriteString(` style="` + strings.Join(style, ";") + `"`)
	}
	b.WriteString(">" + svg.Body + "</svg>")
	return template.HTML(b.String())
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

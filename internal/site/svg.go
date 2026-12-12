package site

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// An inline picture's SVG goes in the page, where it takes the page's CSS:
// the theme's colors and an alert mode's. In the page, anything an SVG
// file can do runs as the page, so it is rebuilt from what an SVG drawing
// needs and nothing else: shapes, text, gradients, patterns, masks,
// filters, styles scoped to it, and references within it. Its ids take a
// prefix of their own, so two drawings on a page don't take each other's.

// maxInline is the largest SVG drawn in the page: it is sent with every
// page that shows it.
const maxInline = 256 << 10

// largeInline is the size from which check warns about an SVG drawn in
// the page: an old console parses it again on every load of every page
// that shows it.
const largeInline = 64 << 10

// InlineSVG is an SVG to draw in the page: its root's attributes and its
// content, each already escaped, and the class that scopes its styles.
type InlineSVG struct {
	Attrs string // the root svg's own attributes, with a viewBox, without width, height or preserveAspectRatio
	Body  string
	Class string
}

const (
	svgNS   = "http://www.w3.org/2000/svg"
	xlinkNS = "http://www.w3.org/1999/xlink"
	xmlNS   = "http://www.w3.org/XML/1998/namespace"
)

// svgElements are the elements an inline SVG keeps.
var svgElements = toSet([]string{
	"svg", "g", "defs", "symbol", "use", "path", "rect", "circle", "ellipse", "line", "polyline", "polygon",
	"text", "tspan", "textPath", "title", "desc", "linearGradient", "radialGradient", "stop", "clipPath",
	"mask", "pattern", "marker", "image", "style", "filter", "feGaussianBlur", "feOffset", "feBlend",
	"feColorMatrix", "feComposite", "feFlood", "feMerge", "feMergeNode", "feMorphology", "feDropShadow",
})

// svgQuiet are elements left out without a word: an editor's notes.
var svgQuiet = toSet([]string{"metadata"})

// svgAttrs are the attributes an inline SVG keeps (href apart).
var svgAttrs = toSet(strings.Fields(`id class style transform fill fill-opacity fill-rule stroke stroke-width
	stroke-opacity stroke-linecap stroke-linejoin stroke-miterlimit stroke-dasharray stroke-dashoffset opacity
	color display visibility clip-path clip-rule mask filter x y x1 y1 x2 y2 cx cy r rx ry fx fy fr width height
	d points pathLength viewBox preserveAspectRatio offset stop-color stop-opacity gradientUnits
	gradientTransform spreadMethod patternUnits patternContentUnits patternTransform clipPathUnits maskUnits
	maskContentUnits markerWidth markerHeight markerUnits refX refY orient marker-start marker-mid marker-end
	font-family font-size font-weight font-style font-variant text-anchor dominant-baseline
	alignment-baseline baseline-shift letter-spacing word-spacing text-decoration dx dy rotate textLength
	lengthAdjust startOffset writing-mode vector-effect shape-rendering text-rendering paint-order
	mix-blend-mode isolation overflow filterUnits primitiveUnits in in2 result stdDeviation mode type values
	operator k1 k2 k3 k4 radius flood-color flood-opacity edgeMode`))

// svgQuietAttrs are attributes left out without a word.
var svgQuietAttrs = toSet([]string{"version", "baseProfile", "enable-background", "xmlns"})

var (
	cssURL    = regexp.MustCompile(`(?i)url\(\s*(['"]?)([^'")]*)(['"]?)\s*\)`)
	dataURI   = regexp.MustCompile(`^data:image/(png|jpeg|gif|webp);base64,[A-Za-z0-9+/=\s]+$`)
	cssUnsafe = regexp.MustCompile(`(?i)expression\s*\(|javascript:|@import|behavior\s*:|-moz-binding`)
	viewBoxRe = regexp.MustCompile(`^\s*-?[\d.]+([\s,]+-?[\d.]+){3}\s*$`)
)

// sanitizeSVG rebuilds data, an SVG file, for the page: ids and class take
// the prefix p. left are the elements and attributes it left out that
// might matter (a script, an event handler, a link elsewhere), by name.
func sanitizeSVG(data []byte, p string) (svg *InlineSVG, left []string, err error) {
	if len(data) > maxInline {
		return nil, nil, fmt.Errorf("is %d KB, and a page holds an SVG of up to %d KB: leave inline out to show it as an image", len(data)>>10, maxInline>>10)
	}
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict = true
	d.Entity = xml.HTMLEntity // &nbsp; and the like: characters, nothing more
	var body strings.Builder
	leftSet := map[string]bool{}
	ids := func(v string) string { return rewriteRefs(v, p) }
	depth, skip := 0, 0 // skip: the depth of an element left out, with its content
	var root *InlineSVG
	var style *strings.Builder // a <style>'s text, scoped when it ends
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil, fmt.Errorf("isn't an SVG a page can hold: %v", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			if skip > 0 {
				continue
			}
			name := t.Name.Local
			if depth == 1 && name != "svg" {
				return nil, nil, errors.New("isn't an SVG: its root isn't svg")
			}
			switch {
			case t.Name.Space != svgNS && t.Name.Space != "":
				skip = depth // an editor's own elements
				continue
			case svgQuiet[name]:
				skip = depth
				continue
			case !svgElements[name]:
				leftSet["<"+name+">"] = true
				skip = depth
				continue
			}
			attrs, class, w, h, vb := svgAttrList(t, depth == 1, p, leftSet, ids)
			if name == "image" && !strings.Contains(attrs, "href=") {
				leftSet["<image> of a file elsewhere"] = true
				skip = depth
				continue
			}
			if depth == 1 {
				if vb == "" {
					wf, errW := strconv.ParseFloat(strings.TrimSuffix(w, "px"), 64)
					hf, errH := strconv.ParseFloat(strings.TrimSuffix(h, "px"), 64)
					if errW != nil || errH != nil || wf <= 0 || hf <= 0 {
						return nil, nil, errors.New("needs a viewBox, or a width and height in pixels, to be drawn at any size")
					}
					vb = fmt.Sprintf("0 0 %g %g", wf, hf)
				}
				root = &InlineSVG{Attrs: ` viewBox="` + html.EscapeString(vb) + `"` + attrs, Class: strings.TrimSpace(p + " " + class)}
				continue
			}
			if name == "style" {
				style = &strings.Builder{}
				continue
			}
			body.WriteString("<" + name + attrs + ">")
		case xml.EndElement:
			if skip > 0 {
				if depth == skip {
					skip = 0
				}
				depth--
				continue
			}
			switch {
			case style != nil:
				if css, ok := scopeCSS(style.String(), p); ok {
					body.WriteString("<style>" + html.EscapeString(css) + "</style>")
				} else {
					leftSet["a <style> that reaches outside the drawing"] = true
				}
				style = nil
			case depth > 1:
				body.WriteString("</" + t.Name.Local + ">")
			}
			depth--
		case xml.CharData:
			if skip > 0 || depth < 2 {
				continue
			}
			if style != nil {
				style.Write(t)
				continue
			}
			body.WriteString(html.EscapeString(string(t)))
		}
	}
	if root == nil {
		return nil, nil, errors.New("isn't an SVG: it has no svg element")
	}
	root.Body = body.String()
	for k := range leftSet {
		left = append(left, k)
	}
	sort.Strings(left)
	return root, left, nil
}

// svgAttrList is an element's attributes as kept, escaped, each with a
// leading space; and the root's classes, width, height and viewBox, which
// the page sets itself. The root's style is the page's: its size.
func svgAttrList(t xml.StartElement, isRoot bool, p string, left map[string]bool, ids func(string) string) (out, class, w, h, vb string) {
	var b strings.Builder
	for _, a := range t.Attr {
		name, v := a.Name.Local, a.Value
		switch {
		case a.Name.Space == "xmlns" || name == "xmlns" && a.Name.Space == "":
			continue
		case (a.Name.Space == xlinkNS || a.Name.Space == "") && name == "href":
			switch {
			case strings.HasPrefix(v, "#"):
				v = "#" + p + v[1:]
			case t.Name.Local == "image" && dataURI.MatchString(v):
			default:
				left["a link outside the drawing"] = true
				continue
			}
			b.WriteString(` xlink:href="` + html.EscapeString(v) + `"`)
			continue
		case a.Name.Space == xmlNS && name == "space":
			b.WriteString(` xml:space="` + html.EscapeString(v) + `"`)
			continue
		case a.Name.Space != "":
			continue // an editor's own
		case svgQuietAttrs[name] || strings.HasPrefix(name, "data-"):
			continue
		case !svgAttrs[name]:
			left[name] = true
			continue
		}
		if name == "class" && !plainNames(v) {
			left["a class that isn't a plain name"] = true
			continue
		}
		if isRoot && (name == "width" || name == "height" || name == "viewBox" || name == "preserveAspectRatio" || name == "class" || name == "style") {
			switch name {
			case "class":
				class = prefixClasses(v, p)
			case "width":
				w = v
			case "height":
				h = v
			case "viewBox":
				if viewBoxRe.MatchString(v) {
					vb = v
				}
			}
			continue
		}
		if !safeCSS(v) {
			left[name+" that reaches outside the drawing"] = true
			continue
		}
		switch name {
		case "id":
			v = p + v
		case "class":
			v = prefixClasses(v, p)
		default:
			v = ids(v)
		}
		b.WriteString(" " + name + `="` + html.EscapeString(v) + `"`)
	}
	return b.String(), class, w, h, vb
}

// cssFunc is a CSS function's name, as it opens.
var cssFunc = regexp.MustCompile(`([-_a-zA-Z0-9]+)\s*\(`)

// cssFuncs are the CSS functions a drawing's values may use: colors, sums,
// the theme's variables, transforms and references within the drawing
// (url(#…), localURLs). Any other might fetch something (image-set(),
// cross-fade(), a function a browser adds later).
var cssFuncs = toSet(strings.Fields(`var calc rgb rgba hsl hsla url matrix translate translatex translatey
	scale scalex scaley rotate skewx skewy`))

// safeCSS reports whether v, an attribute's value or a style's
// declarations, stays within the drawing: no escape or comment to hide a
// name in, only cssFuncs, and every url() a reference within it.
func safeCSS(v string) bool {
	if strings.Contains(v, `\`) || strings.Contains(v, "/*") || cssUnsafe.MatchString(v) || !localURLs(v) {
		return false
	}
	for _, m := range cssFunc.FindAllStringSubmatch(v, -1) {
		if !cssFuncs[strings.ToLower(m[1])] {
			return false
		}
	}
	return true
}

// localURLs reports whether every url() in v is a reference within the
// drawing. A url( without its ) is not: a browser ends it at the end of
// the value, whatever follows.
func localURLs(v string) bool {
	for _, m := range cssURL.FindAllStringSubmatch(v, -1) {
		if !strings.HasPrefix(m[2], "#") {
			return false
		}
	}
	return !strings.Contains(strings.ToLower(cssURL.ReplaceAllString(v, "")), "url(")
}

// rewriteRefs gives each url(#id) in v the prefix p.
func rewriteRefs(v, p string) string {
	return cssURL.ReplaceAllStringFunc(v, func(m string) string {
		id := cssURL.FindStringSubmatch(m)[2]
		return "url(#" + p + strings.TrimPrefix(id, "#") + ")"
	})
}

// plainName is a class name as scopeCSS's selectors find it (cssClass).
var plainName = regexp.MustCompile(`^-?[_a-zA-Z][_a-zA-Z0-9-]*$`)

// plainNames reports whether each class in v is a plain name: no quote,
// bracket or other character that could mean something in the page.
func plainNames(v string) bool {
	for _, c := range strings.Fields(v) {
		if !plainName.MatchString(c) {
			return false
		}
	}
	return true
}

// prefixClasses gives each class in v the prefix p, as scopeCSS's
// selectors expect.
func prefixClasses(v, p string) string {
	cs := strings.Fields(v)
	for i, c := range cs {
		cs[i] = p + c
	}
	return strings.Join(cs, " ")
}

var (
	cssClass = regexp.MustCompile(`\.(-?[_a-zA-Z][_a-zA-Z0-9-]*)`)
	cssID    = regexp.MustCompile(`#(-?[_a-zA-Z][_a-zA-Z0-9-]*)`)
)

// scopeCSS rewrites a <style>'s rules to apply only within the drawing:
// each selector under the drawing's class p, its classes and ids prefixed
// as the drawing's are. ok is false for a style with an @-rule, a rule
// left open, a declaration safeCSS refuses, or a selector that reaches past
// the drawing (one that starts with ~ or +, its siblings), which it leaves
// out.
func scopeCSS(css, p string) (string, bool) {
	if strings.Contains(css, "@") || strings.Contains(css, "/*") || strings.ContainsAny(css, `<\`) {
		return "", false
	}
	var b strings.Builder
	rules := strings.Split(css, "}")
	for i, rule := range rules {
		sel, decls, ok := strings.Cut(rule, "{")
		if ok && i == len(rules)-1 {
			return "", false // a rule left open: a browser closes it at the end
		}
		if !ok {
			if strings.TrimSpace(rule) != "" {
				return "", false
			}
			continue
		}
		if !safeCSS(decls) {
			return "", false
		}
		var scoped []string
		for _, s := range strings.Split(sel, ",") {
			s = strings.TrimSpace(s)
			if s == "" {
				continue
			}
			if strings.HasPrefix(s, "~") || strings.HasPrefix(s, "+") {
				return "", false
			}
			s = cssClass.ReplaceAllString(s, "."+p+"$1")
			s = cssID.ReplaceAllString(s, "#"+p+"$1")
			scoped = append(scoped, "."+p+" "+s)
		}
		if len(scoped) == 0 {
			continue
		}
		b.WriteString(strings.Join(scoped, ", ") + " {" + rewriteRefs(decls, p) + "}\n")
	}
	return b.String(), true
}

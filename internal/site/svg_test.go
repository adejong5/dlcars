package site

import (
	"strings"
	"testing"
)

func TestSanitizeSVG(t *testing.T) {
	in := `<?xml version="1.0"?>
<!DOCTYPE svg>
<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink"
     xmlns:inkscape="http://www.inkscape.org/namespaces/inkscape" xmlns:sodipodi="http://sodipodi.sourceforge.net/DTD/sodipodi-0.dtd"
     width="400" height="200" version="1.1" class="plan" inkscape:version="1.3" onload="alert(1)" style="position: fixed">
  <metadata><rdf>who drew it</rdf></metadata>
  <sodipodi:namedview id="nv"/>
  <style><![CDATA[.hull { stroke: var(--bracket-elbow); } #core, rect > .x { fill: url(#glow); }]]></style>
  <style>@import url(https://elsewhere.example/a.css);</style>
  <defs><radialGradient id="glow"><stop offset="0" stop-color="#ff9900"/></radialGradient></defs>
  <script>alert(1)</script>
  <foreignObject><div>hi</div></foreignObject>
  <g inkscape:label="Deck" data-name="deck">
    <path class="hull x" d="M0 0 L10 10" fill="currentColor" onclick="alert(1)" style="stroke: var(--orange); fill: url(https://elsewhere.example/p.svg#x)"/>
    <circle id="core" cx="5" cy="5" r="2" fill="url('#glow')"/>
    <use xlink:href="#core" x="10"/>
    <use href="https://elsewhere.example/sprite.svg#a"/>
    <a xlink:href="javascript:alert(1)"><rect width="1" height="1"/></a>
    <image xlink:href="data:image/png;base64,iVBORw0KGgo=" width="1" height="1"/>
    <image href="https://elsewhere.example/p.png" width="1" height="1"/>
    <text x="1" y="2" title='say "hi"'>A &lt; B &amp; C&nbsp;D</text>
  </g>
</svg>`
	svg, left, err := sanitizeSVG([]byte(in), "d1-")
	if err != nil {
		t.Fatal(err)
	}
	if svg.Attrs != ` viewBox="0 0 400 200"` || svg.Class != "d1- d1-plan" {
		t.Errorf("root: %q, class %q", svg.Attrs, svg.Class)
	}
	for _, want := range []string{
		`<style>.d1- .d1-hull {`, ` stroke: var(--bracket-elbow); }`, `.d1- #d1-core, .d1- rect &gt; .d1-x { fill: url(#d1-glow); }`,
		`<radialGradient id="d1-glow"><stop offset="0" stop-color="#ff9900"></stop></radialGradient>`,
		`<g>` + "\n    " + `<path class="d1-hull d1-x" d="M0 0 L10 10" fill="currentColor"></path>`,
		`<circle id="d1-core" cx="5" cy="5" r="2" fill="url(#d1-glow)"></circle>`,
		`<use xlink:href="#d1-core" x="10"></use>`,
		`<use></use>`,
		`<image xlink:href="data:image/png;base64,iVBORw0KGgo=" width="1" height="1"></image>`,
		`<text x="1" y="2">A &lt; B &amp; C` + "\u00a0" + `D</text>`,
	} {
		if !strings.Contains(svg.Body, want) {
			t.Errorf("missing %q in\n%s", want, svg.Body)
		}
	}
	for _, gone := range []string{"position", "script", "alert", "foreignObject", "elsewhere", "inkscape", "sodipodi", "who drew it", "onclick", "data-name", "@import", "<a"} {
		if strings.Contains(svg.Attrs+svg.Body, gone) {
			t.Errorf("kept %q:\n%s", gone, svg.Body)
		}
	}
	want := "<a>, <foreignObject>, <image> of a file elsewhere, <script>, a <style> that reaches outside the drawing, a link outside the drawing, onclick, onload, style that reaches outside the drawing, title"
	if got := strings.Join(left, ", "); got != want {
		t.Errorf("left out:\n%s\nwant\n%s", got, want)
	}
}

func TestSanitizeSVGRefused(t *testing.T) {
	for in, want := range map[string]string{
		`<svg xmlns="http://www.w3.org/2000/svg"><rect/></svg>`:                           "needs a viewBox",
		`<svg xmlns="http://www.w3.org/2000/svg" width="10em" height="5em"><rect/></svg>`: "needs a viewBox",
		`<html><svg viewBox="0 0 1 1"/></html>`:                                           "its root isn't svg",
		`<svg viewBox="0 0 1 1"><rect></svg>`:                                             "isn't an SVG a page can hold",
		`<svg viewBox="0 0 1 1">&custom;</svg>`:                                           "isn't an SVG a page can hold",
		`<svg viewBox="0 0 1 1"><!--` + strings.Repeat("x", maxInline) + `--></svg>`:      "a page holds an SVG of up to 256 KB",
	} {
		if _, _, err := sanitizeSVG([]byte(in), "d1-"); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%.60s: %v, want %q", in, err, want)
		}
	}
	svg, _, err := sanitizeSVG([]byte(`<svg width="40px" height="20" viewBox="nonsense"><rect/></svg>`), "d1-")
	if err != nil || svg.Attrs != ` viewBox="0 0 40 20"` {
		t.Errorf("from its size: %+v %v", svg, err)
	}
}

// inline draws an SVG from the images folder in the page; it refuses any
// other image, and says what the SVG's rebuilding left out.
func TestPictureInline(t *testing.T) {
	big := `<svg viewBox="0 0 1 1"><!--` + strings.Repeat("x", largeInline) + `--><rect/></svg>`
	images := map[string][]byte{"deck.svg": []byte(testSVG), "hull.png": pngOf(t, 2, 2), "big.svg": []byte(big),
		"busy.svg": []byte(`<svg viewBox="0 0 1 1"><script>x()</script><rect onclick="x()"/></svg>`)}
	s, err := LoadFile(pictureSite(t, images,
		`{ type: picture, image: deck.svg, inline: true }`, `{ type: picture, image: deck.svg }`,
		`{ type: picture, image: busy.svg, inline: true }`, `{ type: picture, image: big.svg, inline: true }`))
	if err != nil {
		t.Fatal(err)
	}
	secs := s.Pages[0].Cols[0]
	if p := secs[0].Picture; !p.Inline || p.Image.Inline == nil || !strings.Contains(p.Image.Inline.Body, `fill="orange"`) {
		t.Errorf("inline: %+v", p)
	}
	if secs[1].Picture.Inline {
		t.Error("not asked for")
	}
	if len(s.Warnings) != 2 || s.Warnings[0].Msg != `inline: image "busy.svg" has what a page doesn't run or show, left out: <script>, onclick` ||
		!strings.HasPrefix(s.Warnings[1].Msg, `inline: image "big.svg" is 64 KB, which every page that shows it carries`) {
		t.Errorf("warnings: %v", s.Warnings)
	}
	for section, want := range map[string]string{
		`{ type: picture, image: hull.png, inline: true }`:        "only an SVG is drawn in the page",
		`{ type: picture, image: /local/deck.svg, inline: true }`: "Home Assistant's www folder can change it unseen",
		`{ type: picture, image: deck.svg, inline: sometimes }`:   "sometimes",
	} {
		if _, err := LoadFile(pictureSite(t, images, section)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", section, err)
		}
	}
}

// A value names only the CSS functions a drawing needs, so nothing in it
// fetches from elsewhere however it is spelled, and a style rule can't
// reach the drawing's siblings.
func TestSanitizeSVGOutside(t *testing.T) {
	for _, in := range []string{
		`<rect style="mask-image:\75 rl(https://example.invalid/a.png)"/>`,
		`<rect style="mask-image:image-set('https://example.invalid/b.png' 1x)"/>`,
		`<rect style="mask-image:-webkit-image-set('https://example.invalid/b.png' 1x)"/>`,
		`<rect style="background:cross-fade(url(#a), url(#b), 50%)"/>`,
		`<rect style="fill:u/**/rl(https://example.invalid/c.png)"/>`,
		`<rect fill="paint(stripes)"/>`,
		`<style>.x { mask-image: -webkit-image-set("https://example.invalid/d.png" 1x); }</style>`,
		`<style>~ * { display: none; }</style>`,
		`<style>.x, + * { display: none; }</style>`,
		`<style>.x { fill: red; } /* note */</style>`,
		`<rect style="mask-image:url(https://example.invalid/e.png"/>`,
		`<rect fill="URL('https://example.invalid/f.png"/>`,
		`<rect style="fill:url(#a); mask-image:url( https://example.invalid/g.png"/>`,
		`<style>.x { mask-image: url(https://example.invalid/h.png</style>`,
		`<style>.x { fill: red } .y { fill: blue</style>`,
	} {
		svg, left, err := sanitizeSVG([]byte(`<svg viewBox="0 0 1 1">`+in+`</svg>`), "d1-")
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(svg.Body, "example.invalid") || strings.Contains(svg.Body, "style>") ||
			strings.Contains(svg.Body, "style=") || strings.Contains(svg.Body, "paint") || len(left) == 0 {
			t.Errorf("%s:\nkept %s, left %v", in, svg.Body, left)
		}
	}
	keep := `<g transform="translate(10 20) scale(2)"><rect fill="rgb(1, 2, 3)" style="fill: var(--orange); stroke: hsla(0, 0%, 50%, 0.5); stroke-width: calc(2px + 1px)"/></g>` +
		`<style>.x:not(.y) &gt; rect { fill: url(#g); transform: rotate(45deg) skewX(10deg); }</style>`
	svg, left, err := sanitizeSVG([]byte(`<svg viewBox="0 0 1 1">`+keep+`</svg>`), "d1-")
	if err != nil || len(left) > 0 || !strings.Contains(svg.Body, `transform="translate(10 20) scale(2)"`) ||
		!strings.Contains(svg.Body, `stroke-width: calc(2px + 1px)`) || !strings.Contains(svg.Body, `.d1- .d1-x:not(.d1-y) &gt; rect { fill: url(#d1-g);`) {
		t.Errorf("a drawing's own: %v %v\n%s", err, left, svg.Body)
	}
}

// TestSanitizeSVGClass: a class is kept only when each of its names is
// plain, on the root (which the page writes itself) as on any element.
func TestSanitizeSVGClass(t *testing.T) {
	for _, in := range []string{
		`<svg viewBox="0 0 1 1" class='x"&gt;&lt;iframe src=https://example.invalid&gt;'><rect/></svg>`,
		`<svg viewBox="0 0 1 1" class="a b&lt;c"><rect/></svg>`,
		`<svg viewBox="0 0 1 1"><rect class='x" onload="y'/></svg>`,
		`<svg viewBox="0 0 1 1"><rect class="a 1b"/></svg>`,
	} {
		svg, left, err := sanitizeSVG([]byte(in), "d1-")
		if err != nil {
			t.Fatal(err)
		}
		if svg.Class != "d1-" || strings.Contains(svg.Body, "class=") || len(left) != 1 || left[0] != "a class that isn't a plain name" {
			t.Errorf("%s:\nclass %q, body %s, left %v", in, svg.Class, svg.Body, left)
		}
	}
	svg, left, err := sanitizeSVG([]byte(`<svg viewBox="0 0 1 1" class="plan -deck_2"><rect class="hull a-b"/></svg>`), "d1-")
	if err != nil || len(left) > 0 || svg.Class != "d1- d1-plan d1--deck_2" || !strings.Contains(svg.Body, `class="d1-hull d1-a-b"`) {
		t.Errorf("plain classes: %v %v, class %q, body %s", err, left, svg.Class, svg.Body)
	}
}

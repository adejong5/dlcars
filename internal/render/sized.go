package render

// Sized stylesheets. A dashboard is laid out for a fixed screen size, shown in
// whatever window it's opened in. The theme picks its sizes from the window,
// with @media width and height queries and vw/vh units, so a dashboard's
// stylesheets are served resolved for its size: each query is decided and its
// block kept in place or dropped, each viewport unit becomes px. The browser
// then lays the page out exactly as it would in a window of that size, and
// the frame scales the result to the real window.

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

// SizedDir is the static directory, relative to the page's base, that serves
// the stylesheets resolved for a w×h screen, under this release's directory
// (StaticDir).
func SizedDir(w, h int) string { return fmt.Sprintf("%s%dx%d/", StaticDir(), w, h) }

// maxScreen bounds the sizes served; the site file sets the real limits.
const maxScreen = 10000

var sizeSeg = regexp.MustCompile(`^([1-9][0-9]{1,4})x([1-9][0-9]{1,4})$`)

// sizedCache holds resolved sheets by "WxH/name", gzipped too. Sizes come
// from the URL, so the cache stops growing at sizedCacheMax entries and
// later ones are resolved on every request.
var (
	sizedMu    sync.Mutex
	sizedCache = map[string]*asset{}
)

const sizedCacheMax = 64

// serveSized answers /_/static/WxH/name.css: a stylesheet resolved for that
// size. current says the request is under this release's directory.
func serveSized(w http.ResponseWriter, r *http.Request, size, name string, current bool) bool {
	m := sizeSeg.FindStringSubmatch(size)
	if m == nil || strings.Contains(name, "/") {
		return false
	}
	sw, _ := strconv.Atoi(m[1])
	sh, _ := strconv.Atoi(m[2])
	if sw > maxScreen || sh > maxScreen || !strings.HasSuffix(name, ".css") {
		return false
	}
	key := size + "/" + name
	sizedMu.Lock()
	a, ok := sizedCache[key]
	sizedMu.Unlock()
	if !ok {
		raw, found := assets[name]
		if !found {
			http.NotFound(w, r)
			return true
		}
		css, err := ResolveCSS(string(raw.data), sw, sh)
		if err != nil {
			http.Error(w, name+": "+err.Error(), http.StatusInternalServerError)
			return true
		}
		a = newAsset([]byte(css), raw.ctype)
		sizedMu.Lock()
		if len(sizedCache) < sizedCacheMax {
			sizedCache[key] = a
		}
		sizedMu.Unlock()
	}
	serveAsset(w, r, a, current)
	return true
}

// ResolveCSS returns css as a w×h window would apply it: every @media block
// kept (unwrapped, in place) or dropped, viewport units in px, and relative
// url()s pointing one directory up, where the plain files are.
func ResolveCSS(css string, w, h int) (string, error) {
	out, err := resolveMedia(css, w, h)
	if err != nil {
		return "", err
	}
	out = viewportUnit.ReplaceAllStringFunc(out, func(s string) string {
		m := viewportUnit.FindStringSubmatch(s)
		n, _ := strconv.ParseFloat(m[2], 64)
		var px float64
		switch m[3] {
		case "vw":
			px = n * float64(w) / 100
		case "vh":
			px = n * float64(h) / 100
		case "vmin":
			px = n * float64(min(w, h)) / 100
		case "vmax":
			px = n * float64(max(w, h)) / 100
		}
		return m[1] + strconv.FormatFloat(px, 'f', -1, 64) + "px"
	})
	out = relativeURL.ReplaceAllString(out, "url(${1}../${2}")
	return out, nil
}

var (
	viewportUnit = regexp.MustCompile(`(^|[^\w.#-])(-?(?:[0-9]+\.?[0-9]*|\.[0-9]+))(vw|vh|vmin|vmax)\b`)
	// relativeURL matches the start of a url() whose target is a bare file
	// name (no scheme, no leading slash).
	relativeURL = regexp.MustCompile(`url\(\s*(['"]?)([A-Za-z0-9_-][A-Za-z0-9_.-]*['")])`)
	// devicePref is a media condition on a setting of the device, such as
	// prefers-reduced-motion, which a sized stylesheet keeps as written.
	devicePref = regexp.MustCompile(`^\s*\(\s*prefers-[a-z-]+\s*:\s*[a-z-]+\s*\)\s*$`)
	mediaCond  = regexp.MustCompile(`^\s*\(\s*(min|max)-(width|height)\s*:\s*([0-9]+(?:\.[0-9]+)?)px\s*\)\s*$`)
)

// resolveMedia decides each top-level @media block for a w×h window.
func resolveMedia(css string, w, h int) (string, error) {
	var b strings.Builder
	for i := 0; i < len(css); {
		switch {
		case strings.HasPrefix(css[i:], "/*"), css[i] == '\'' || css[i] == '"':
			end, err := skipToken(css, i)
			if err != nil {
				return "", err
			}
			b.WriteString(css[i:end])
			i = end
		case strings.HasPrefix(css[i:], "@media"):
			open := strings.IndexByte(css[i:], '{')
			if open < 0 {
				return "", errors.New("@media without a block")
			}
			cond := css[i+len("@media") : i+open]
			if devicePref.MatchString(cond) {
				// the device's setting, not its size: the browser decides it
				end, err := blockEnd(css, i+open+1)
				if err != nil {
					return "", err
				}
				b.WriteString(css[i : end+1])
				i = end + 1
				continue
			}
			match, err := mediaMatches(cond, w, h)
			if err != nil {
				return "", err
			}
			start := i + open + 1
			end, err := blockEnd(css, start)
			if err != nil {
				return "", err
			}
			if match {
				inner, err := resolveMedia(css[start:end], w, h)
				if err != nil {
					return "", err
				}
				b.WriteString(inner)
			}
			i = end + 1
		default:
			b.WriteByte(css[i])
			i++
		}
	}
	return b.String(), nil
}

// mediaMatches decides a media condition. The stylesheets use only single
// min/max width/height conditions in px; anything else is an error, so a new
// form can't be silently misread.
func mediaMatches(cond string, w, h int) (bool, error) {
	m := mediaCond.FindStringSubmatch(cond)
	if m == nil {
		return false, fmt.Errorf("unsupported media query %q", strings.TrimSpace(cond))
	}
	n, _ := strconv.ParseFloat(m[3], 64)
	v := float64(w)
	if m[2] == "height" {
		v = float64(h)
	}
	if m[1] == "min" {
		return v >= n, nil
	}
	return v <= n, nil
}

// blockEnd returns the index of the brace closing the block that starts at
// start (just after its opening brace).
func blockEnd(css string, start int) (int, error) {
	depth := 1
	for i := start; i < len(css); {
		switch {
		case strings.HasPrefix(css[i:], "/*"), css[i] == '\'' || css[i] == '"':
			end, err := skipToken(css, i)
			if err != nil {
				return 0, err
			}
			i = end
			continue
		case css[i] == '{':
			depth++
		case css[i] == '}':
			depth--
			if depth == 0 {
				return i, nil
			}
		}
		i++
	}
	return 0, errors.New("unclosed @media block")
}

// skipToken returns the index just past the comment or string at i.
func skipToken(css string, i int) (int, error) {
	if strings.HasPrefix(css[i:], "/*") {
		end := strings.Index(css[i+2:], "*/")
		if end < 0 {
			return 0, errors.New("unclosed comment")
		}
		return i + 2 + end + 2, nil
	}
	q := css[i]
	for j := i + 1; j < len(css); j++ {
		switch css[j] {
		case '\\':
			j++
		case q:
			return j + 1, nil
		case '\n':
			return 0, errors.New("unclosed string")
		}
	}
	return 0, errors.New("unclosed string")
}

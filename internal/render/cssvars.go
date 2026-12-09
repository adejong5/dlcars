package render

import (
	"io/fs"
	"regexp"
	"strings"
	"sync"
)

// ThemeVars returns the CSS custom properties a page under theme has on its
// root element, each with its var() references worked out: what charts,
// which draw outside the page's stylesheets, use for the page's colours.
// Only :root declarations outside @-rules count.
func ThemeVars(theme string) map[string]string {
	themeVarsMu.Lock()
	defer themeVarsMu.Unlock()
	if v, ok := themeVars[theme]; ok {
		return v
	}
	raw := map[string]string{}
	for _, sheet := range append([]string{"lcars.compat.css", "components.compat.css"}, ThemeSheets(theme)...) {
		b, err := fs.ReadFile(staticFS, "static/"+sheet)
		if err != nil {
			continue
		}
		rootDecls(string(b), raw)
	}
	out := make(map[string]string, len(raw))
	for k, v := range raw {
		out[k] = resolveVars(v, raw, 0)
	}
	themeVars[theme] = out
	return out
}

var (
	themeVarsMu sync.Mutex
	themeVars   = map[string]map[string]string{}
	cssComment  = regexp.MustCompile(`(?s)/\*.*?\*/`)
	customProp  = regexp.MustCompile(`(--[A-Za-z0-9_-]+)\s*:\s*([^;]+)`)
	varRef      = regexp.MustCompile(`var\(\s*(--[A-Za-z0-9_-]+)\s*(?:,([^()]*(?:\([^()]*\))?[^()]*))?\)`)
)

// rootDecls adds the custom properties declared in a stylesheet's top-level
// :root rules to vars, later ones winning.
func rootDecls(css string, vars map[string]string) {
	css = cssComment.ReplaceAllString(css, "")
	depth, start := 0, 0
	var selector string
	for i := 0; i < len(css); i++ {
		switch css[i] {
		case '{':
			if depth == 0 {
				selector = css[start:i]
				if j := strings.LastIndexByte(selector, ';'); j >= 0 { // after an @import or @charset
					selector = selector[j+1:]
				}
				selector = strings.TrimSpace(selector)
				start = i + 1
			}
			depth++
		case '}':
			depth--
			if depth == 0 {
				if !strings.HasPrefix(selector, "@") && hasRoot(selector) {
					for _, m := range customProp.FindAllStringSubmatch(css[start:i], -1) {
						vars[m[1]] = strings.TrimSpace(m[2])
					}
				}
				start = i + 1
			}
		}
	}
}

func hasRoot(selector string) bool {
	for _, s := range strings.Split(selector, ",") {
		if strings.TrimSpace(s) == ":root" {
			return true
		}
	}
	return false
}

// resolveVars replaces var(--x, fallback) with x's value, or the fallback
// when x is unset.
func resolveVars(v string, vars map[string]string, depth int) string {
	if depth > 10 || !strings.Contains(v, "var(") {
		return v
	}
	return resolveVars(varRef.ReplaceAllStringFunc(v, func(ref string) string {
		m := varRef.FindStringSubmatch(ref)
		if val, ok := vars[m[1]]; ok {
			return val
		}
		return strings.TrimSpace(m[2])
	}), vars, depth+1)
}

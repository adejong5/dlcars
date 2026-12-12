package server

import (
	"net/http"
	"strings"
)

// adminPaths are the server's own pages for the admin: the Core, signing
// in, approving consoles, the pages' list, the component demo and the
// debug API. Only Home Assistant's sidebar, from the same origin, frames
// them; a site's pages may be framed anywhere (Home Assistant's iframe and
// webpage cards).
func adminPath(p string) bool {
	if p == "/" {
		return true
	}
	for _, a := range []string{"/_/consoles", "/_/login", "/_/logout", "/_/pages", "/_/components", "/_/api/"} {
		if p == a || strings.HasPrefix(p, a+"/") || (strings.HasSuffix(a, "/") && strings.HasPrefix(p, a)) {
			return true
		}
	}
	return false
}

// securityHeaders sets what every response carries: no type sniffing, no
// <base> or plugin content from elsewhere, scripts only from this server's
// own files (static/page.js and htmx: no page has an inline script or
// event handler, decisions/0024), images only from this server, data:
// URIs and the page's own blob: addresses (a picture's inline drawing
// loads nothing from elsewhere even if one slips past the sanitizer, and
// page.js shows a camera frame it fetched from its blob, decisions/0025),
// and on the admin's
// pages, and
// everything on the admin port, no framing by other origins
// (X-Frame-Options for browsers too old for frame-ancestors).
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		csp := "script-src 'self'; img-src 'self' data: blob:; base-uri 'self'; object-src 'none'"
		if adminPath(r.URL.Path) || onAdminPort(r) {
			csp += "; frame-ancestors 'self'"
			h.Set("X-Frame-Options", "SAMEORIGIN")
		}
		h.Set("Content-Security-Policy", csp)
		next.ServeHTTP(w, r)
	})
}

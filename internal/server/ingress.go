package server

import (
	"context"
	"net/http"
	"regexp"
	"strings"
)

// ingress support for running behind Home Assistant's authenticated reverse
// proxy. HA serves the app under a per-request path prefix and passes it in
// the X-Ingress-Path header. Templates render a <base href="{BasePath}/"> and
// use relative URLs throughout, so the same markup works whether the app is
// mounted under that prefix (app) or at / (standalone container).

type ctxKey int

const basePathKey ctxKey = iota

// ingressPath is the prefix Home Assistant's ingress proxy sends.
var ingressPath = regexp.MustCompile(`^/api/hassio_ingress/[A-Za-z0-9_-]+$`)

// ingress captures X-Ingress-Path into the request context, for the
// sidebar's port only (IngressHandler): there it comes from Home
// Assistant's proxy. Anything else in it is ignored, so no request can
// point the page's <base href> at another host.
func (s *Server) ingress(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bp := strings.TrimRight(r.Header.Get("X-Ingress-Path"), "/")
		if !ingressPath.MatchString(bp) {
			bp = ""
		}
		r = r.WithContext(context.WithValue(r.Context(), basePathKey, bp))
		next.ServeHTTP(w, r)
	})
}

// BasePath returns the ingress path prefix for this request, or "" when the app
// is reached directly (standalone container).
func BasePath(r *http.Request) string {
	if v, ok := r.Context().Value(basePathKey).(string); ok {
		return v
	}
	return ""
}

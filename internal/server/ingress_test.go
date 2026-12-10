package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIngressBasePath(t *testing.T) {
	s := &Server{}
	var seen string
	h := s.ingress(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = BasePath(r)
	}))
	for header, want := range map[string]string{
		"/api/hassio_ingress/abc123/": "/api/hassio_ingress/abc123", // the trailing slash is trimmed
		"":                            "",                           // reached directly
		"//evil.example":              "",                           // only the proxy's own prefix
		"/api/hassio_ingress/a/../x":  "",
		"https://evil.example/x":      "",
	} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("X-Ingress-Path", header)
		h.ServeHTTP(httptest.NewRecorder(), req)
		if seen != want {
			t.Errorf("X-Ingress-Path %q: base path %q, want %q", header, seen, want)
		}
	}
}

// Host names the local network gives this server pass, and so do those in
// ALLOWED_HOSTS; a name on the internet, which could be pointed at it from
// elsewhere (DNS rebinding), doesn't.
func TestHostAllowed(t *testing.T) {
	allowed := []string{"lcars.example.com"}
	for host, want := range map[string]bool{
		"192.168.1.100:8080": true, "192.168.1.100": true, "[2001:db8::1]:8080": true, "localhost:8080": true,
		"dlcars:8080": true, "dlcars.local": true, "dlcars.lan": true, "bridge.home.arpa": true, "dlcars.internal:8080": true,
		"LCARS.example.com:443": true, "lcars.example.com.": true,
		"evil.example": false, "192.168.1.100.evil.example": false, "local.evil.example": false, "": false,
	} {
		if got := hostAllowed(host, allowed); got != want {
			t.Errorf("%q: %v, want %v", host, got, want)
		}
	}
	if !hostAllowed("anything.example", []string{"*"}) {
		t.Error(`"*" allows any name`)
	}
}

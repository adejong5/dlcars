package server

import (
	"net"
	"net/http"
	"slices"
	"strings"
)

// localSuffixes are domains no one on the internet can register, so a page
// elsewhere can't point one at this server (DNS rebinding).
var localSuffixes = []string{".local", ".lan", ".home.arpa", ".internal", ".localhost"}

// hostAllowed reports whether a request's Host names this server as only
// the local network can: an IP address, localhost, a name without a dot, a
// local name, or one in allowed (ALLOWED_HOSTS).
func hostAllowed(host string, allowed []string) bool {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.TrimSuffix(strings.ToLower(strings.Trim(host, "[]")), ".")
	switch {
	case host == "":
		return false
	case net.ParseIP(host) != nil, host == "localhost", !strings.Contains(host, "."):
		return true
	case slices.Contains(allowed, host) || slices.Contains(allowed, "*"):
		return true
	}
	for _, s := range localSuffixes {
		if strings.HasSuffix(host, s) {
			return true
		}
	}
	return false
}

// localHosts serves next only to requests that name this server as the
// local network does: without pairing, a page on another site that points
// its own name at this server (DNS rebinding) would otherwise read the pages
// and press their buttons.
func (s *Server) localHosts(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !hostAllowed(r.Host, s.cfg.AllowedHosts) {
			s.log.Warn("refused a request for another host name: add it to ALLOWED_HOSTS if it is this server's", "host", r.Host)
			opt := "ALLOWED_HOSTS"
			if s.cfg.Addon {
				opt = "the app's Allowed host names option"
			}
			http.Error(w, "This server answers to IP addresses and local names only: add "+r.Host+" to "+opt+".", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

package server

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// A reverse proxy in front of the consoles' port (TRUSTED_PROXIES) is where
// every request comes from, and it may take HTTPS that reaches the server
// as plain HTTP. From a trusted proxy's address, and only from one, the
// server takes X-Forwarded-For as the browser's address and
// X-Forwarded-Proto as whether the browser used HTTPS: anyone else could
// send those headers too.

type httpsKey struct{}

// secure reports whether the browser reached the server over HTTPS: its own
// TLS, or a trusted proxy's.
func secure(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	on, _ := r.Context().Value(httpsKey{}).(bool)
	return on
}

// fromProxies serves next with a trusted proxy's requests as the browser
// made them: its address in RemoteAddr, and HTTPS noted for secure.
func fromProxies(proxies []netip.Prefix, next http.Handler) http.Handler {
	if len(proxies) == 0 {
		return next
	}
	trusted := func(a netip.Addr) bool {
		a = a.Unmap()
		for _, p := range proxies {
			if p.Contains(a) {
				return true
			}
		}
		return false
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		peer, err := netip.ParseAddr(clientAddr(r))
		if err != nil || !trusted(peer) {
			next.ServeHTTP(w, r)
			return
		}
		ctx := r.Context()
		if strings.EqualFold(lastValue(r.Header.Get("X-Forwarded-Proto")), "https") {
			ctx = context.WithValue(ctx, httpsKey{}, true)
		}
		r = r.WithContext(ctx) // a copy: RemoteAddr can change
		if a, ok := forwardedFor(r.Header.Values("X-Forwarded-For"), trusted); ok {
			r.RemoteAddr = net.JoinHostPort(a.String(), "0")
		}
		next.ServeHTTP(w, r)
	})
}

// forwardedFor is the browser's address in X-Forwarded-For: the last one
// that isn't a trusted proxy's, as each proxy adds the address it heard
// from to the end. Addresses before it are the browser's say, not a proxy's.
func forwardedFor(values []string, trusted func(netip.Addr) bool) (netip.Addr, bool) {
	var all []string
	for _, v := range values {
		all = append(all, strings.Split(v, ",")...)
	}
	var last netip.Addr
	for i := len(all) - 1; i >= 0; i-- {
		a, err := parseForwarded(all[i])
		if err != nil {
			break
		}
		last = a.Unmap()
		if !trusted(last) {
			return last, true
		}
	}
	return last, last.IsValid()
}

// lastValue is a header's last comma-separated value: what the trusted
// proxy nearest the server set, if it adds to the header rather than
// replacing it.
func lastValue(v string) string {
	return strings.TrimSpace(v[strings.LastIndexByte(v, ',')+1:])
}

// parseForwarded reads one X-Forwarded-For entry: an address, possibly
// with a port.
func parseForwarded(s string) (netip.Addr, error) {
	s = strings.TrimSpace(s)
	if h, _, err := net.SplitHostPort(s); err == nil {
		s = h
	}
	return netip.ParseAddr(strings.Trim(s, "[]"))
}

package server

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"github.com/adejong5/dlcars/internal/devices"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Standalone with pairing, the Core is on an admin port of its own, which
// serves only HTTPS (decisions/0023): whoever signs in there at /_/login
// with ADMIN_KEY gets a cookie that makes the admin port theirs until it
// expires or they sign out. The consoles' port has no admin side. In the
// app, the admin is the sidebar, behind Home Assistant's login, and there
// is no sign-in.

const (
	adminCookie    = "dlcars_admin"
	adminCookieAge = 30 * 24 * time.Hour
)

type adminPortKey struct{}

// onAdminPort reports whether a request came to the admin port.
func onAdminPort(r *http.Request) bool {
	on, _ := r.Context().Value(adminPortKey{}).(bool)
	return on
}

// AdminHandler serves the admin port: the Core, the consoles' approval and
// the sites' pages, to whoever signed in with ADMIN_KEY. cmd/dlcars serves
// it over HTTPS only, so the key and the session never cross the network
// readable.
func (s *Server) AdminHandler() http.Handler {
	route := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		switch {
		case strings.HasPrefix(p, "/_/static/"), p == "/_/login", p == "/_/logout":
			s.mux.ServeHTTP(w, r)
		case p == "/healthz":
			writeJSON(w, http.StatusOK, map[string]any{"status": "ok"}) // no details before signing in
		case s.signedIn(r):
			s.mux.ServeHTTP(w, r.WithContext(withRole(r.Context(), roleAdmin)))
		default:
			s.signIn(w, r)
		}
	})
	mark := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), adminPortKey{}, true)))
		})
	}
	return s.logRequests(http.NewCrossOriginProtection().Handler(mark(securityHeaders(route))))
}

// signInDelay slows guessing the admin key.
var signInDelay = time.Second

// The wrong admin keys allowed a minute, from one device (an address, or
// an IPv6 /64) and from all of them: past either, sign-in is refused
// without the key being checked. Someone signs in a few times a month, so
// only a guesser, or a typist wrong three times in a minute, meets them.
const (
	wrongKeysPerDevice = 3
	wrongKeysOverall   = 6
)

// signInLimit counts wrong admin keys over the last minute.
type signInLimit struct {
	mu     sync.Mutex
	wrong  []time.Time            // every wrong key's time
	byNet  map[string][]time.Time // by devices.AddrNet
	warned time.Time              // when a refusal was last logged
}

// allow reports whether net may try a key now, forgetting tries over a
// minute old.
func (l *signInLimit) allow(net string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	recent := func(ts []time.Time) []time.Time {
		i := 0
		for i < len(ts) && now.Sub(ts[i]) >= time.Minute {
			i++
		}
		return ts[i:]
	}
	l.wrong = recent(l.wrong)
	for k, ts := range l.byNet {
		if ts = recent(ts); len(ts) == 0 {
			delete(l.byNet, k)
		} else {
			l.byNet[k] = ts
		}
	}
	return len(l.wrong) < wrongKeysOverall && len(l.byNet[net]) < wrongKeysPerDevice
}

// fail counts a wrong key from net.
func (l *signInLimit) fail(net string, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.byNet == nil {
		l.byNet = map[string][]time.Time{}
	}
	l.wrong = append(l.wrong, now)
	l.byNet[net] = append(l.byNet[net], now)
}

// warn reports whether a refusal should be logged: at most once a minute.
func (l *signInLimit) warn(now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Sub(l.warned) < time.Minute {
		return false
	}
	l.warned = now
	return true
}

// adminToken is the sign-in cookie's value for a session that ends at exp:
// exp and an HMAC of it keyed by ADMIN_KEY. The server keeps no sessions,
// and a new ADMIN_KEY signs everyone out.
func (s *Server) adminToken(exp time.Time) string {
	e := strconv.FormatInt(exp.Unix(), 10)
	return e + "." + s.adminMAC(e)
}

func (s *Server) adminMAC(e string) string {
	m := hmac.New(sha256.New, []byte(s.cfg.AdminKey))
	m.Write([]byte("dlcars admin session " + e))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

// signedIn reports whether a request carries an admin session that holds.
func (s *Server) signedIn(r *http.Request) bool {
	if s.cfg.AdminKey == "" || !onAdminPort(r) {
		return false
	}
	c, err := r.Cookie(adminCookie)
	if err != nil {
		return false
	}
	e, mac, ok := strings.Cut(c.Value, ".")
	if !ok {
		return false
	}
	exp, err := strconv.ParseInt(e, 10, 64)
	if err != nil || time.Now().Unix() >= exp {
		return false
	}
	return hmac.Equal([]byte(mac), []byte(s.adminMAC(e)))
}

// signIn answers an admin page asked for without a session: the sign-in
// page, then back. Without ADMIN_KEY the admin pages aren't on this port.
func (s *Server) signIn(w http.ResponseWriter, r *http.Request) {
	if s.cfg.AdminKey == "" {
		http.NotFound(w, r)
		return
	}
	to := "/_/login?next=" + url.QueryEscape(r.URL.RequestURI())
	if r.Method == http.MethodGet && r.Header.Get("HX-Request") == "" {
		http.Redirect(w, r, to, http.StatusSeeOther)
		return
	}
	w.Header().Set("HX-Redirect", "/_/login?next=%2F_%2Fconsoles") // a part of the page: sign in to the page
	http.Error(w, "sign in first", http.StatusUnauthorized)
}

type loginData struct {
	frameData
	Next    string
	Problem string
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if s.cfg.AdminKey == "" || !onAdminPort(r) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	d := loginData{frameData: s.coreFrame(r, "", "Sign in", "SIGN IN"), Next: localPath(r.FormValue("next"))}
	d.Blocks, d.Home = fillerBlocks(), false
	status := http.StatusOK
	if r.Method == http.MethodPost {
		now, net := time.Now(), devices.AddrNet(clientAddr(r))
		if !s.signIns.allow(net, now) {
			if s.signIns.warn(now) {
				s.log.Warn("admin sign-in refused: too many wrong keys in the last minute", "addr", clientAddr(r))
			}
			d.Problem = "Too many wrong keys: wait a minute and try again."
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Retry-After", "60")
			w.WriteHeader(http.StatusTooManyRequests)
			if err := s.render.Page(w, "login", d); err != nil {
				s.log.Error("render login", "err", err)
			}
			return
		}
		if subtle.ConstantTimeCompare([]byte(r.PostFormValue("key")), []byte(s.cfg.AdminKey)) == 1 {
			setCookie(w, r, adminCookie, s.adminToken(time.Now().Add(adminCookieAge)), adminCookieAge)
			s.log.Info("admin signed in", "addr", clientAddr(r))
			http.Redirect(w, r, d.Next, http.StatusSeeOther)
			return
		}
		s.log.Warn("admin sign-in refused", "addr", clientAddr(r))
		s.signIns.fail(net, now)
		time.Sleep(signInDelay)
		d.Problem, status = "That isn't the admin key.", http.StatusUnauthorized
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := s.render.Page(w, "login", d); err != nil {
		s.log.Error("render login", "err", err)
	}
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	setCookie(w, r, adminCookie, "", -1)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// localPath is next if it's a path on this server, else "/": signing in
// never sends the browser elsewhere.
func localPath(next string) string {
	u, err := url.Parse(next)
	if err != nil || u.Scheme != "" || u.Host != "" || !strings.HasPrefix(next, "/") ||
		strings.HasPrefix(next, "//") || strings.HasPrefix(next, `/\`) {
		return "/"
	}
	return next
}

// fillerBlocks is a sidebar of unlabeled blocks, for a page shown before
// signing in.
func fillerBlocks() []blockLink {
	var ps []blockLink
	for n := 3; n <= 9; n++ {
		ps = append(ps, blockLink{N: n, Color: n, Code: fmt.Sprintf("%02d", n)})
	}
	return ps
}

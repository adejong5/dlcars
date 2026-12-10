package server

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"github.com/adejong5/dlcars/internal/devices"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Standalone with pairing, the Core is the admin's: whoever signs in at
// /_/login with ADMIN_KEY gets a cookie that makes the consoles' port treat
// them as the admin until it expires or they sign out. In the app, the
// admin is the sidebar, behind Home Assistant's login, and there is no
// sign-in.

const (
	adminCookie    = "dlcars_admin"
	adminCookieAge = 30 * 24 * time.Hour
	// adminPlainAge is a session's length over plain HTTP, where its cookie
	// can be read off the network: the cookie lasts until the browser
	// closes, and the session at most this long.
	adminPlainAge = 12 * time.Hour
)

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

// plainRefused reports whether the admin may not sign in over this
// request: it came over plain HTTP, from another machine, and
// ALLOW_PLAIN_ADMIN isn't set. The key, and the session after it, would
// cross the network readable by anyone on it. A browser on the server's
// own machine (loopback) is allowed: its traffic never leaves it. In a
// container, the host's browser comes from the container network's
// gateway, not loopback, and is refused like any other.
func (s *Server) plainRefused(r *http.Request) bool {
	return !secure(r) && !s.cfg.AllowPlainAdmin && !loopback(r)
}

// loopback reports whether a request came from the server's own machine.
func loopback(r *http.Request) bool {
	a, err := netip.ParseAddr(clientAddr(r))
	return err == nil && a.Unmap().IsLoopback()
}

// signedIn reports whether a request carries an admin session that holds.
func (s *Server) signedIn(r *http.Request) bool {
	if s.cfg.AdminKey == "" || s.plainRefused(r) {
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
	Plain   bool // the page came over plain HTTP
	Exposed bool // and from another machine: the key crosses the network
	Refused bool // and sign-in isn't allowed over it (plainRefused)
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if s.cfg.AdminKey == "" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	d := loginData{frameData: s.coreFrame(r, "", "Sign in", "SIGN IN"), Next: localPath(r.FormValue("next")),
		Plain: !secure(r), Refused: s.plainRefused(r)}
	d.Exposed = d.Plain && !loopback(r)
	d.Blocks, d.Home = fillerBlocks(), false
	status := http.StatusOK
	if d.Refused {
		// A key sent this way isn't checked: it is on the network already,
		// and the answer would tell a listener whether it was right.
		status = http.StatusForbidden
		if r.Method == http.MethodPost && s.signIns.warn(time.Now()) {
			s.log.Warn("admin sign-in refused over plain HTTP: set up HTTPS, or ALLOW_PLAIN_ADMIN=true", "addr", clientAddr(r))
		}
	} else if r.Method == http.MethodPost {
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
			if d.Plain {
				setCookie(w, r, adminCookie, s.adminToken(time.Now().Add(adminPlainAge)), 0)
			} else {
				setCookie(w, r, adminCookie, s.adminToken(time.Now().Add(adminCookieAge)), adminCookieAge)
			}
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
		ps = append(ps, blockLink{N: n, Code: fmt.Sprintf("%02d", n)})
	}
	return ps
}

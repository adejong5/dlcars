package server

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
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
	if s.cfg.AdminKey == "" {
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
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if s.cfg.AdminKey == "" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	d := loginData{frameData: s.coreFrame(r, "", "Sign in", "SIGN IN"), Next: localPath(r.FormValue("next")), Plain: r.TLS == nil}
	d.Blocks, d.Home = fillerBlocks(), false
	status := http.StatusOK
	if r.Method == http.MethodPost {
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

package server

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/adejong5/dlcars/internal/devices"
	"github.com/adejong5/dlcars/internal/ha"
)

// Pairing (decisions/0014): with it on, the consoles' port serves a page only
// to a console that holds a device token, in a cookie. A console without one
// is shown a code to approve on the admin page, which is in Home Assistant's
// sidebar (the app's ingress), or on the consoles' port for whoever signs
// in with ADMIN_KEY (admin.go).

const (
	deviceCookie = "dlcars_device"
	pairCookie   = "dlcars_pair"
	// The device cookie's lifetime; browsers that cap it (Chrome: 400 days)
	// get it again each day the console is used (devices.Store.Reissue).
	deviceCookieAge = 10 * 365 * 24 * time.Hour
	devicePlainAge  = 30 * 24 * time.Hour // over plain HTTP (deviceAge)
	// pairRefresh is how often a waiting console asks whether it's approved.
	pairRefresh = 3
	// ingressProxy is the address of the Supervisor's ingress proxy, the
	// only client of the app's ingress port.
	ingressProxy = "172.30.32.2"
)

type roleKeyT struct{}

var roleKey roleKeyT

type role int

const (
	roleAdmin  role = iota // the sidebar, ADMIN_KEY, or one port without pairing: may manage consoles
	roleDevice             // a console: paired, or on the app's consoles' port without pairing
)

func withRole(ctx context.Context, r role) context.Context {
	return context.WithValue(ctx, roleKey, r)
}

type deviceKeyT struct{}

var deviceKey deviceKeyT

// pairedDevice is the paired console making a request, if it is one.
func pairedDevice(r *http.Request) (devices.Device, bool) {
	d, ok := r.Context().Value(deviceKey).(devices.Device)
	return d, ok
}

// isAdmin reports whether a request may manage consoles.
func isAdmin(r *http.Request) bool {
	ro, ok := r.Context().Value(roleKey).(role)
	return !ok || ro == roleAdmin
}

// SetDevices turns pairing on for the consoles' port (ConsoleHandler), with
// the paired consoles kept in st.
//
// With a source that reaches LCARdS's integration, LCARdS's actions can
// then aim alerts at consoles (targets.go): set it before the source runs.
func (s *Server) SetDevices(st *devices.Store) {
	s.devices = st
	if l, ok := s.lcards(); ok {
		l.OnLCARdSEvent(s.lcardsEvent)
	}
}

// ConsoleHandler serves the consoles' port: with pairing on, only paired
// consoles see pages. Without it, the app's consoles see the pages but
// not the admin side, which is in the sidebar; standalone, the one port is
// everything, as Handler is. Without pairing it answers only the local
// network's names for it (localHosts). It never takes an ingress prefix:
// only the sidebar's port is behind the proxy.
//
// Requests from TRUSTED_PROXIES are taken as the browser made them
// (proxy.go).
func (s *Server) ConsoleHandler() http.Handler {
	proxies, _ := s.cfg.Proxies() // checked when the server starts
	return fromProxies(proxies, s.consoleHandler())
}

func (s *Server) consoleHandler() http.Handler {
	switch {
	case s.devices != nil:
		return s.logRequests(http.NewCrossOriginProtection().Handler(securityHeaders(s.guard(s.mux))))
	case s.cfg.Addon:
		inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			s.mux.ServeHTTP(w, r.WithContext(withRole(r.Context(), roleDevice)))
		})
		return s.localHosts(s.logRequests(http.NewCrossOriginProtection().Handler(securityHeaders(inner))))
	}
	return s.localHosts(s.Handler()) // without pairing: everything, to the local network's names
}

// IngressHandler serves the app's sidebar port: everything, as Handler
// does, to Home Assistant's ingress proxy, whose login stands in front; to
// anything else, nothing.
func (s *Server) IngressHandler() http.Handler {
	h := s.sidebarHandler()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if host, _, err := net.SplitHostPort(r.RemoteAddr); err != nil || host != ingressProxy {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		h.ServeHTTP(w, r)
	})
}

// guard lets a paired console through, and pairs any other.
func (s *Server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		// The live stream is a GET the cross-origin check passes: refuse
		// it to other sites' pages here.
		if serverPath(p) == "/_/sse" && crossSite(r) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		switch {
		case strings.HasPrefix(p, "/_/static/"):
			next.ServeHTTP(w, r) // stylesheets and scripts, for the pairing page too
			return
		case p == "/healthz":
			writeJSON(w, http.StatusOK, map[string]any{"status": "ok"}) // no details
			return
		case p == "/_/login" || p == "/_/logout":
			next.ServeHTTP(w, r)
			return
		case s.signedIn(r):
			// The admin's browser can be a paired console too: its pages
			// are then the console's, followed and moved like any other's.
			if r.Method == http.MethodGet && r.Header.Get("HX-Request") == "" && s.collect(w, r) {
				return
			}
			ctx := withRole(r.Context(), roleAdmin)
			if d, ok := s.cookieDevice(w, r); ok {
				var done func()
				ctx, done = s.devices.Track(ctx, d.Hash)
				defer done()
				ctx = context.WithValue(ctx, deviceKey, d)
			}
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		case p == "/_/consoles" || strings.HasPrefix(p, "/_/consoles/"):
			s.signIn(w, r)
			return
		}
		if d, ok := s.cookieDevice(w, r); ok {
			ctx, done := s.devices.Track(r.Context(), d.Hash)
			defer done()
			ctx = context.WithValue(withRole(ctx, roleDevice), deviceKey, d)
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}
		s.pair(w, r)
	})
}

// cookieDevice is the paired console a request's cookie names, noted as
// seen, with its cookie renewed when due.
func (s *Server) cookieDevice(w http.ResponseWriter, r *http.Request) (devices.Device, bool) {
	c, err := r.Cookie(deviceCookie)
	if err != nil {
		return devices.Device{}, false
	}
	d, ok := s.devices.Device(c.Value)
	if !ok {
		if name, ok := s.devices.Replaced(c.Value); ok && s.copyWarned.allow(time.Now()) {
			s.log.Warn("a console's old cookie was used after it was swapped for a new one: it may have been copied off the network; revoke the console if it now shows a code",
				"console", name, "addr", clientAddr(r))
		}
		return devices.Device{}, false
	}
	s.devices.Saw(d.Hash, clientAddr(r), r.UserAgent())
	if s.devices.Reissue(d.Hash) {
		token := c.Value
		if !secure(r) {
			// Over plain HTTP, a new token each day (devices.Swap).
			if t, err := s.devices.Swap(d.Hash); err != nil {
				s.log.Error("swap a console's token", "console", d.Name, "err", err)
			} else {
				token = t
			}
		}
		setCookie(w, r, deviceCookie, token, deviceAge(r))
	}
	return d, true
}

// deviceAge is the device cookie's lifetime: over plain HTTP, where its
// token is swapped each day the console is used, a month, so a copy of an
// unused console's cookie doesn't outlive the console's use.
func deviceAge(r *http.Request) time.Duration {
	if secure(r) {
		return deviceCookieAge
	}
	return devicePlainAge
}

// crossSite reports whether a request comes from another site's page: its
// Origin names another host, or the browser says so (Sec-Fetch-Site).
func crossSite(r *http.Request) bool {
	if sf := r.Header.Get("Sec-Fetch-Site"); sf == "cross-site" || sf == "same-site" {
		return true
	}
	if o := r.Header.Get("Origin"); o != "" {
		u, err := url.Parse(o)
		return err != nil || !strings.EqualFold(u.Host, r.Host)
	}
	return false
}

// serverPath is a path as the server's own: /_/… itself, or a site's
// /<site>/_/… without its site, so one check covers both. Other paths are
// returned as they are.
func serverPath(p string) string {
	if strings.HasPrefix(p, "/_/") {
		return p
	}
	if i := strings.Index(p[min(1, len(p)):], "/"); i >= 0 && strings.HasPrefix(p[i+1:], "/_/") {
		return p[i+1:]
	}
	return p
}

// pageLoad reports whether a browser is loading a page, or a frame (Home
// Assistant's iframe card): only that shows a pairing code. Another site's
// image, script or fetch() then can't start codes; a browser too old to
// say (no Sec-Fetch-Dest) is taken at its word.
func pageLoad(r *http.Request) bool {
	switch r.Header.Get("Sec-Fetch-Dest") {
	case "", "document", "iframe", "frame":
		return true
	}
	return false
}

// pair answers a console that isn't paired: with its token if its code was
// approved, else with the page showing its code.
func (s *Server) pair(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	sp := serverPath(r.URL.Path)
	page := r.Method == http.MethodGet && r.Header.Get("HX-Request") == "" && !strings.HasPrefix(sp, "/_/cells/") &&
		sp != "/_/sse" && sp != "/_/reload" && pageLoad(r)
	if !page {
		// A page whose console was revoked loads itself again, and pairs.
		w.Header().Set("HX-Refresh", "true")
		http.Error(w, "pair this console first", http.StatusUnauthorized)
		return
	}
	if s.collect(w, r) {
		return
	}
	var id string
	if c, err := r.Cookie(pairCookie); err == nil {
		id = c.Value
	}
	newID, req, err := s.devices.Ask(id, clientAddr(r), r.UserAgent())
	if err != nil {
		s.warnFull()
	} else if newID != id {
		setCookie(w, r, pairCookie, newID, devices.RequestTTL)
	}
	d := pairData{
		frameData: frameData{Title: "Pairing", Banner: "PAIR THIS CONSOLE", Theme: s.cfg.Theme, Refresh: pairRefresh},
		Code:      req.Code,
		Full:      err != nil,
		Addon:     s.cfg.Addon,
		AdminKey:  s.cfg.AdminKey != "",
	}
	if err := s.render.Page(w, "pair", d); err != nil {
		s.log.Error("render pairing", "err", err)
	}
}

// collect gives a browser whose code was approved its token, and sends it
// back to the address it asked for: false if its code wasn't approved.
func (s *Server) collect(w http.ResponseWriter, r *http.Request) bool {
	c, err := r.Cookie(pairCookie)
	if err != nil {
		return false
	}
	token, name, ok := s.devices.Collect(c.Value)
	if !ok {
		return false
	}
	s.devices.Reissue(devices.Hash(token))
	setCookie(w, r, deviceCookie, token, deviceAge(r))
	setCookie(w, r, pairCookie, "", -1)
	s.log.Info("console paired", "name", name, "addr", clientAddr(r))
	http.Redirect(w, r, r.URL.RequestURI(), http.StatusSeeOther)
	return true
}

type pairData struct {
	frameData
	Code     string
	Full     bool // every place for a waiting code is taken: no code yet
	Addon    bool // approve in Home Assistant's sidebar
	AdminKey bool // approve at /_/consoles on this port
}

// onceAMinute lets something through at most once a minute: a warning
// that could otherwise fill the log.
type onceAMinute struct{ last atomic.Int64 }

func (o *onceAMinute) allow(now time.Time) bool {
	n, l := now.Unix(), o.last.Load()
	return n-l >= 60 && o.last.CompareAndSwap(l, n)
}

// warnFull logs, at most once a minute, that a console was turned away
// because the codes waiting fill the list, with the address waiting most.
func (s *Server) warnFull() {
	now := time.Now().Unix()
	last := s.fullWarned.Load()
	if now-last < 60 || !s.fullWarned.CompareAndSwap(last, now) {
		return
	}
	count := map[string]int{}
	top := ""
	for _, q := range s.devices.Requests() {
		n := devices.AddrNet(q.Addr)
		if count[n]++; top == "" || count[n] > count[top] {
			top = n
		}
	}
	s.log.Warn("pairing: a console was turned away, because the codes waiting fill the list; the Consoles tab lists them",
		"waiting", devices.MaxRequests, "most from", top, "codes", count[top])
}

// setCookie sets one of the pairing cookies for age, until the browser
// closes with age 0, or clears it with a negative age: kept from scripts and from other sites' requests, and sent only
// over HTTPS when the page came over it.
func setCookie(w http.ResponseWriter, r *http.Request, name, value string, age time.Duration) {
	c := &http.Cookie{Name: name, Value: value, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: secure(r)}
	switch {
	case age == 0: // until the browser closes
	case age < 0:
		c.MaxAge = -1
		c.Expires = time.Unix(1, 0)
	default:
		c.MaxAge = int(age.Seconds())
		c.Expires = time.Now().Add(age) // for browsers without Max-Age
	}
	http.SetCookie(w, c)
}

func clientAddr(r *http.Request) string {
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

// The admin page: the consoles waiting with their codes, the paired ones,
// and approving and revoking.

type consolesData struct {
	frameData
	Pairing bool
	Waiting []waitingView
	Devices []deviceView
	Message string   // the last action's result
	Problem string   // or what went wrong
	Sites   []string // the sites a console can be paired for, by name
	// LCARdS: Home Assistant's users, whom a console can stand for so that
	// LCARdS's actions aimed at a user reach it (targets.go); UsersErr when
	// they can't be listed.
	LCARdS   bool
	Users    []ha.User
	UsersErr string

	// The setup, on the full page only.
	Addon       bool
	ConsoleBase string // where consoles open pages; "" = no console port yet
	HTTPS       bool
	Cert        *certView
	SignedIn    bool // with the admin key: offer to sign out
}

type certView struct {
	Names, Issuer, Expires string
	Soon, Expired          bool // within 14 days; past
}

func newCertView(c *x509.Certificate, now time.Time) *certView {
	if c == nil {
		return nil
	}
	v := &certView{Names: strings.Join(c.DNSNames, ", "), Issuer: c.Issuer.CommonName,
		Expires: c.NotAfter.Local().Format("2 Jan 2006"), Expired: now.After(c.NotAfter),
		Soon: now.Add(14 * 24 * time.Hour).After(c.NotAfter)}
	if len(c.Issuer.Organization) > 0 {
		v.Issuer = c.Issuer.Organization[0]
	}
	if v.Names == "" {
		v.Names = c.Subject.CommonName
	}
	return v
}

type waitingView struct {
	Code, Addr, Agent, Age string
}

type deviceView struct {
	Name, Hash, Created, Seen, Addr string
	User, UserName                  string      // the Home Assistant user it stands for; "": none
	UserGone                        bool        // not among Home Assistant's users
	Places                          []placeView // the pages it can be moved to
	Lost                            bool        // its site or page is gone
	// Alert is the alert mode the console shows (its site following
	// LCARdS's), as a label; "" when normal. Aimed: aimed at it alone.
	Alert string
	Aimed bool
	// Sound is a problem the console reported playing the last alert
	// sound: blocked (it waits for a tap) or unsupported; "" for none.
	Sound string
}

// placeView is one page a console can show, as <site>/<page>.
type placeView struct {
	Value, Label string
	Here         bool // the page it shows
}

// places are the pages console d can be moved to: every site's, since the
// admin may move it to another site. The one it shows is marked; a console
// with no page yet shows its site's first.
func places(sites []namedIndex, d devices.Device) []placeView {
	var out []placeView
	for _, si := range sites {
		for i, p := range si.ix.site.Pages {
			here := si.name == d.Site && (p.Slug == d.Page || (i == 0 && si.ix.pageBySlug[d.Page].Slug == ""))
			out = append(out, placeView{Value: si.name + "/" + p.Slug, Label: si.name + " · " + p.Title, Here: here})
		}
	}
	return out
}

func (s *Server) consolesView(r *http.Request) consolesData {
	d := consolesData{
		frameData: s.coreFrame(r, tabConsoles, "Consoles", "CONSOLES"),
		Pairing:   s.devices != nil,
	}
	if s.devices == nil {
		return d
	}
	sites := s.sitePages()
	for _, si := range sites {
		d.Sites = append(d.Sites, si.name)
	}
	if _, ok := s.lcards(); ok {
		d.LCARdS = true
		users, err := s.haUsers()
		d.Users = users
		if err != nil {
			d.UsersErr = "Home Assistant's users can't be listed (" + err.Error() + "): it takes an administrator's token."
		}
	}
	now := time.Now()
	for _, q := range s.devices.Requests() {
		if q.Approved() {
			continue
		}
		d.Waiting = append(d.Waiting, waitingView{Code: q.Code, Addr: q.Addr, Agent: shortAgent(q.Agent), Age: ago(now.Sub(q.Created))})
	}
	devs, seen := s.devices.Devices()
	for _, x := range devs {
		v := deviceView{Name: x.Name, Hash: x.Hash, Created: x.Created.Local().Format("2 Jan 2006"), Places: places(sites, x),
			User: x.User, UserName: x.UserName}
		if x.User != "" && d.UsersErr == "" {
			v.UserGone = true
			for _, u := range d.Users {
				if u.ID == x.User {
					v.UserGone, v.UserName = false, u.Name
				}
			}
		}
		v.Lost = true
		for _, p := range v.Places {
			v.Lost = v.Lost && !p.Here
		}
		if sn, ok := seen[x.Hash]; ok {
			v.Seen, v.Addr = ago(now.Sub(sn.At)), sn.Addr
		}
		if mode, aimed := s.consoleAlert(x); mode != alertGreen {
			v.Alert, v.Aimed = alertLabel(mode), aimed
		}
		if st, _ := s.soundState(x.Hash); st == "blocked" || st == "unsupported" {
			v.Sound = st
		}
		d.Devices = append(d.Devices, v)
	}
	return d
}

func (s *Server) handleConsoles(w http.ResponseWriter, r *http.Request) {
	if !isAdmin(r) {
		http.NotFound(w, r)
		return
	}
	d := s.consolesView(r)
	d.Addon, d.HTTPS, d.SignedIn = s.cfg.Addon, s.consolesSecure(r), s.signedIn(r)
	d.ConsoleBase = s.consoleBase(r, s.addon(r))
	if s.cfg.TLS() {
		d.Cert = newCertView(s.leaf(), time.Now())
	}
	if err := s.render.Page(w, "consoles", d); err != nil {
		s.log.Error("render consoles", "err", err)
	}
}

// handleConsolesWaiting is the list of waiting codes, which the admin page
// polls.
func (s *Server) handleConsolesWaiting(w http.ResponseWriter, r *http.Request) {
	if !isAdmin(r) {
		http.NotFound(w, r)
		return
	}
	if err := s.render.Fragment(w, "consoles-waiting", s.consolesView(r)); err != nil {
		s.log.Error("render consoles", "err", err)
	}
}

func (s *Server) handleConsolesApprove(w http.ResponseWriter, r *http.Request) {
	s.consolesAction(w, r, func(d *consolesData) error {
		name := devices.CleanName(r.FormValue("name"))
		site := r.FormValue("site")
		if _, ok := s.siteIndex(site); !ok {
			sites := s.siteList()
			if len(sites) != 1 {
				return errors.New("choose the site it shows")
			}
			site = sites[0].Name
		}
		user, userName, err := s.chosenUser(r.FormValue("user"))
		if err != nil {
			return err
		}
		if err := s.devices.Approve(r.FormValue("code"), name, site, user, userName); err != nil {
			return err
		}
		s.log.Info("console approved", "name", name, "site", site)
		devs, seen := s.devices.Devices()
		for _, x := range devs {
			if x.Name == name {
				go s.registerConsole(x, seen[x.Hash])
			}
		}
		d.Message = name + " is paired: it shows " + site + " in a few seconds."
		return nil
	})
}

// chosenUser is the Home Assistant user a form chose by id ("": none), and
// the user's name.
func (s *Server) chosenUser(id string) (string, string, error) {
	if id == "" {
		return "", "", nil
	}
	users, err := s.haUsers()
	if err != nil {
		return "", "", err
	}
	for _, u := range users {
		if u.ID == id {
			return u.ID, u.Name, nil
		}
	}
	return "", "", errors.New("there is no such Home Assistant user")
}

// handleConsolesUser sets the Home Assistant user a console stands for.
func (s *Server) handleConsolesUser(w http.ResponseWriter, r *http.Request) {
	s.consolesAction(w, r, func(d *consolesData) error {
		dev, ok := s.devices.Lookup(r.FormValue("hash"))
		if !ok {
			return errors.New("no such console")
		}
		user, userName, err := s.chosenUser(r.FormValue("user"))
		if err != nil {
			return err
		}
		if err := s.devices.SetUser(dev.Hash, user, userName); err != nil {
			return err
		}
		s.log.Info("console user", "name", dev.Name, "user", userName)
		if user == "" {
			d.Message = dev.Name + " stands for no Home Assistant user."
		} else {
			d.Message = dev.Name + " stands for " + userName + ": LCARdS's actions aimed at " + userName + " reach it."
		}
		return nil
	})
}

// handleConsolesClear clears the alert on one console, as LCARdS's
// clear_alert aimed at it does: it shows normal colors until the alert
// mode next changes; the other consoles and the helper stay as they are.
func (s *Server) handleConsolesClear(w http.ResponseWriter, r *http.Request) {
	s.consolesAction(w, r, func(d *consolesData) error {
		dev, ok := s.devices.Lookup(r.FormValue("hash"))
		if !ok {
			return errors.New("no such console")
		}
		if mode, _ := s.consoleAlert(dev); mode == alertGreen {
			d.Message = dev.Name + " shows no alert."
			return nil
		}
		s.setConsoleMode(dev.Hash, alertGreen)
		s.log.Info("alert cleared on console", "name", dev.Name)
		d.Message = dev.Name + " is clear: it shows normal colors until the alert mode next changes."
		return nil
	})
}

// handleConsolesPlace moves a console to a page, given as <site>/<page>:
// its open pages go there at once.
func (s *Server) handleConsolesPlace(w http.ResponseWriter, r *http.Request) {
	s.consolesAction(w, r, func(d *consolesData) error {
		hash := r.FormValue("hash")
		dev, ok := s.devices.Lookup(hash)
		if !ok {
			return errors.New("no such console")
		}
		siteName, page, _ := strings.Cut(r.FormValue("place"), "/")
		ix, ok := s.siteIndex(siteName)
		if !ok {
			return fmt.Errorf("there is no site %q", siteName)
		}
		p, ok := ix.pageBySlug[page]
		if !ok {
			return fmt.Errorf("site %s has no page %q", siteName, page)
		}
		if err := s.place(hash, siteName, page); err != nil {
			return err
		}
		s.log.Info("console moved", "name", dev.Name, "site", siteName, "page", page)
		d.Message = dev.Name + " shows " + siteName + " · " + p.Title + "."
		return nil
	})
}

func (s *Server) handleConsolesRevoke(w http.ResponseWriter, r *http.Request) {
	s.consolesAction(w, r, func(d *consolesData) error {
		hash := r.FormValue("hash")
		name := ""
		devs, _ := s.devices.Devices()
		for _, x := range devs {
			if x.Hash == hash {
				name = x.Name
			}
		}
		dev, known := s.devices.Lookup(hash)
		if err := s.devices.Revoke(hash); err != nil {
			return err
		}
		if known {
			s.forgetConsole(dev)
		}
		s.log.Info("console revoked", "name", name)
		d.Message = name + " is unpaired: it shows a new code to pair again."
		return nil
	})
}

// consolesAction runs an admin action posted by the page's htmx (as
// control actions are: other sites can't send the header), and answers with
// the page's lists and the result.
func (s *Server) consolesAction(w http.ResponseWriter, r *http.Request, act func(*consolesData) error) {
	if !isAdmin(r) || s.devices == nil {
		http.NotFound(w, r)
		return
	}
	if r.Header.Get("HX-Request") != "true" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	var d consolesData
	err := act(&d)
	v := s.consolesView(r)
	v.Message = d.Message
	if err != nil {
		v.Problem = err.Error()
		if errors.Is(err, devices.ErrNoCode) {
			v.Problem = "No console is showing that code. Check it on the console: codes change after 15 minutes."
		}
	}
	if err := s.render.Fragment(w, "consoles-body", v); err != nil {
		s.log.Error("render consoles", "err", err)
	}
}

// shortAgent names a browser by its user agent's last word ("Chrome/49.0"),
// enough to tell consoles apart.
func shortAgent(ua string) string {
	f := strings.Fields(ua)
	if len(f) == 0 {
		return ""
	}
	last := f[len(f)-1]
	if strings.HasPrefix(last, "Safari/") && len(f) > 1 && !strings.Contains(ua, "Chrome/") {
		for _, x := range f {
			if strings.HasPrefix(x, "Version/") {
				return "Safari " + strings.TrimPrefix(x, "Version/")
			}
		}
	}
	if strings.HasPrefix(last, "Safari/") && len(f) > 1 {
		last = f[len(f)-2]
	}
	return strings.Replace(last, "/", " ", 1)
}

// ago is a duration as "just now", "5 min ago", "3 h ago", "2 days ago".
func ago(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return strconv.Itoa(int(d/time.Minute)) + " min ago"
	case d < 48*time.Hour:
		return strconv.Itoa(int(d/time.Hour)) + " h ago"
	}
	return strconv.Itoa(int(d/(24*time.Hour))) + " days ago"
}

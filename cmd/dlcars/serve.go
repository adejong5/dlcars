package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"

	"github.com/adejong5/dlcars/internal/config"
	"github.com/adejong5/dlcars/internal/devices"
	"github.com/adejong5/dlcars/internal/ha"
	"github.com/adejong5/dlcars/internal/render"
	"github.com/adejong5/dlcars/internal/server"
	"github.com/adejong5/dlcars/internal/site"
)

// serve runs the HTTP server until SIGINT/SIGTERM.
func serve(cfg config.Config) {
	level := slog.LevelInfo
	if cfg.Dev {
		level = slog.LevelDebug
	}
	log := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: level}))

	// DEVICES, a file in the folder DATA names, is refused: ignored, it
	// would leave the paired consoles behind.
	if cfg.OldDevices != "" {
		log.Error("DEVICES is now DATA, the folder its file is in: set DATA=" + filepath.Dir(cfg.OldDevices) + " and remove DEVICES")
		os.Exit(1)
	}

	// Pairing and HTTPS on the consoles' port (decisions/0014).
	if cfg.AdminKey != "" && weakAdminKey(cfg.AdminKey) {
		log.Warn("ADMIN_KEY looks easy to guess: it needn't be remembered, so make a random one with: openssl rand -hex 16")
	}
	if err := ensureAdminKey(&cfg, log); err != nil {
		log.Error(err.Error())
		os.Exit(1)
	}
	if err := checkConsoleSecurity(cfg); err != nil {
		log.Error(err.Error())
		os.Exit(1)
	}

	// Data source: mock fabricated data, or a live HA WebSocket connection.
	// Both satisfy ha.Source, so the HTTP layer is identical either way.
	var src ha.Source
	var live *ha.LiveClient // nil in mock mode
	var startSource func(context.Context)
	if cfg.Mock {
		mock := ha.NewMock()
		mock.SoundDir = cfg.MockSounds
		src = mock
		startSource = func(ctx context.Context) {
			if !cfg.Frozen {
				mock.Run(ctx, time.Second)
			}
		}
	} else {
		if cfg.HAToken == "" || (!cfg.Addon && cfg.HAHost == "") {
			log.Error("MOCK=false requires HA_TOKEN (and HA_HOST unless ADDON=true)")
			os.Exit(1)
		}
		live = ha.NewLive(haURL(cfg), cfg.HAToken, log)
		live.HTTPBase = haWebURL(cfg)
		src = live
		startSource = func(ctx context.Context) { live.Run(ctx) }
	}

	if cfg.Theme != "" && !render.KnownTheme(cfg.Theme) {
		log.Error("unknown THEME", "theme", cfg.Theme, "themes", strings.Join(render.Themes(), ", "))
		os.Exit(1)
	}

	rnd, err := render.New(cfg.Dev)
	if err != nil {
		log.Error("parse templates", "err", err)
		os.Exit(1)
	}

	// Serve until SIGINT/SIGTERM, then shut down gracefully.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	srv := server.New(cfg, log, src, rnd)

	// Report each site's warnings: the file's own (Home Assistant layout
	// settings it ignores) on each load, and with live data its entities
	// compared with Home Assistant's whenever either changes (a site load,
	// or a (re)connect filling the store).
	var currentMu sync.Mutex
	current := map[string]loadedSite{} // by site name
	logged := map[string][]string{}    // the warnings last logged, by site name and kind
	// checkEntities checks site name's entities; rebuilt, a site built from
	// its structural templates logs its warnings only when they change: a
	// site built again every 30 seconds doesn't fill the log.
	checkEntities := func(name string, loaded, rebuilt bool) {
		currentMu.Lock()
		ls, ok := current[name]
		currentMu.Unlock()
		if !ok {
			return
		}
		var entities []site.Problem
		if live != nil && live.Seeded() {
			states := map[string]string{}
			for _, s := range live.All() {
				states[s.EntityID] = s.State
			}
			entities = site.CheckEntities(ls.site, states)
		} else if !loaded {
			return
		}
		logNew := func(kind string, lines []string) {
			currentMu.Lock()
			same := slices.Equal(lines, logged[kind+" "+name])
			logged[kind+" "+name] = lines
			currentMu.Unlock()
			if !rebuilt || !same {
				for _, w := range lines {
					log.Warn(kind, "at", w)
				}
			}
		}
		if loaded {
			logNew("site file", site.Format(ls.file, "", ls.site.Warnings))
		}
		logNew("site entity", site.Format(ls.file, "", entities))
		srv.SetSiteWarnings(name, site.Format(ls.file, "", append(append([]site.Problem(nil), ls.site.Warnings...), entities...)))
	}
	srv.OnBuild = func(name, file string, st *site.Site) {
		currentMu.Lock()
		_, built := current[name]
		current[name] = loadedSite{file: file, site: st}
		currentMu.Unlock()
		checkEntities(name, true, built)
	}
	if live != nil {
		live.OnSeed = func() {
			currentMu.Lock()
			var names []string
			for n := range current {
				names = append(names, n)
			}
			currentMu.Unlock()
			for _, n := range names {
				checkEntities(n, false, false)
			}
			srv.SyncLCARdS() // (re)register the consoles with LCARdS
		}
	}

	// In the app, ready the folder of sites on first start (moving the site
	// file from before there was one into it) and let the Core ask the
	// Supervisor where the config folder is and which port consoles use.
	if cfg.Addon {
		if site.IsFolder(cfg.SitePath) {
			if wrote, moved, err := site.Seed(cfg.SitePath, config.AddonOldSite); err != nil {
				log.Warn("could not ready the folder of sites", "sites", cfg.SitePath, "err", err)
			} else if moved {
				log.Info("moved the site file into the folder of sites", "from", config.AddonOldSite, "to", filepath.Join(cfg.SitePath, site.StarterName))
			} else if wrote {
				log.Info("wrote a starter site", "site", filepath.Join(cfg.SitePath, site.StarterName))
			}
		}
		srv.SetAddonInfo(cachedAddonInfo(cfg.SupervisorToken, cfg.Port()))
	}

	if !cfg.Pairing && !cfg.Mock {
		log.Warn("pairing is off: anyone who reaches the console port sees the pages and presses their buttons; it answers only IP addresses, local names and ALLOWED_HOSTS")
		if cfg.DebugAPI {
			log.Warn("pairing is off and DEBUG_API is on: anyone who reaches the console port can read every state and call any Home Assistant service")
		}
	}
	if cfg.Pairing {
		store, err := devices.Open(cfg.DevicesPath)
		if err != nil {
			log.Error("read the paired consoles", "devices", cfg.DevicesPath, "err", err)
			os.Exit(1)
		}
		srv.SetDevices(store)
		if live == nil {
			srv.SyncLCARdS() // the mock's LCARdS
		}
		switch {
		case cfg.TLS():
		case len(cfg.TrustedProxies) > 0:
			log.Info("consoles are taken to come through the reverse proxies in TRUSTED_PROXIES; a console that reaches the port directly is on plain HTTP")
		default:
			log.Warn("consoles pair over plain HTTP: anyone on the network can read a console's cookie, which works until its token is swapped the next day; set up HTTPS")
		}
	}
	var certs *certFiles
	if cfg.TLS() {
		if certs, err = loadCertFiles(cfg.TLSCert, cfg.TLSKey, log); err != nil {
			log.Error("HTTPS", "err", err)
			os.Exit(1)
		}
		srv.SetCertificate(certs.leaf)
	}
	// Standalone with pairing, the admin port: always HTTPS, with
	// TLS_CERT's certificate, or else the server's own.
	var adminTLS *tls.Config
	if cfg.Pairing && cfg.AdminAddr != "" {
		adminTLS = &tls.Config{MinVersion: tls.VersionTLS12}
		if certs != nil {
			adminTLS.GetCertificate = certs.get
		} else {
			dir := filepath.Dir(cfg.DevicesPath)
			c, made, err := adminCert(dir, time.Now())
			if err != nil {
				log.Error("the admin port's certificate", "err", err)
				os.Exit(1)
			}
			adminTLS.Certificates = []tls.Certificate{c}
			msg := "admin port: a certificate of the server's own, which browsers warn about; check the fingerprint the browser shows against this one"
			if made {
				msg = "admin port: made a certificate of the server's own, which browsers warn about; check the fingerprint the browser shows against this one"
			}
			log.Info(msg, "sha256", fingerprint(c.Certificate[0]), "file", filepath.Join(dir, adminCertName))
		}
	}

	// Load the site files, then keep watching them (decisions/0020): a
	// change that loads swaps in the new site and refreshes its open pages;
	// one that doesn't is logged and the site's last good version keeps
	// serving. A site file added or removed adds or removes its site. Wait
	// for the first load of each before serving.
	loaded := make(chan struct{})
	go site.WatchAll(ctx, cfg.SitePath, 2*time.Second, func(ev site.Event) {
		switch {
		case ev.Gone:
			log.Info("site file gone", "site", ev.Name, "file", ev.File)
			srv.RemoveSite(ev.Name)
			currentMu.Lock()
			delete(current, ev.Name)
			currentMu.Unlock()
		case ev.Err != nil:
			log.Error("site file not loaded; its last good version keeps serving", "site", ev.Name, "file", ev.File)
			for _, line := range strings.Split(ev.Err.Error(), "\n") {
				log.Error("site problem", "at", line)
			}
			srv.SetSiteError(ev.Name, ev.File, ev.Err)
		case ev.Site.Structure != nil:
			log.Info("site loaded; it is built from its structural templates' results", "site", ev.Name, "file", ev.File, "templates", len(ev.Site.Structure.Templates))
			currentMu.Lock()
			delete(current, ev.Name) // until it is built
			currentMu.Unlock()
			srv.SetSite(ev.Name, ev.File, ev.Site)
		default:
			log.Info("site loaded", "site", ev.Name, "file", ev.File, "pages", len(ev.Site.Pages), "controls", len(ev.Site.Controls))
			srv.SetSite(ev.Name, ev.File, ev.Site)
			currentMu.Lock()
			current[ev.Name] = loadedSite{file: ev.File, site: ev.Site}
			currentMu.Unlock()
			checkEntities(ev.Name, true, false)
		}
	}, func() { close(loaded) })
	<-loaded
	if len(srv.Sites()) == 0 {
		log.Info("no site files; the Core at / says where to create one", "sites", cfg.SitePath)
	}

	newServer := func(addr string, h http.Handler) *http.Server {
		return &http.Server{
			Addr:              addr,
			Handler:           h,
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       15 * time.Second,
			WriteTimeout:      15 * time.Second,
			IdleTimeout:       60 * time.Second,
			ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelDebug), // TLS handshake noise
		}
	}
	// The consoles' port, and in the app the sidebar's (ingress) port.
	// Standalone, the one port is both.
	console := newServer(cfg.Addr, srv.ConsoleHandler())
	if certs != nil {
		console.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12, GetCertificate: certs.get}
	}
	servers := []*http.Server{console}
	if cfg.IngressAddr != "" {
		servers = append(servers, newServer(cfg.IngressAddr, srv.IngressHandler()))
	}
	if adminTLS != nil {
		admin := newServer(cfg.AdminAddr, srv.AdminHandler())
		admin.TLSConfig = adminTLS
		servers = append(servers, admin)
	}

	// Start the data source: the mock drift loop, or the live HA connection.
	go startSource(ctx)

	for _, hs := range servers {
		go func() {
			var err error
			if hs.TLSConfig != nil {
				log.Info("listening", "addr", hs.Addr, "https", true, "pairing", cfg.Pairing && hs == console, "admin", hs.TLSConfig == adminTLS, "mock", cfg.Mock)
				err = hs.ListenAndServeTLS("", "")
			} else {
				log.Info("listening", "addr", hs.Addr, "pairing", cfg.Pairing && hs == console, "mock", cfg.Mock)
				err = hs.ListenAndServe()
			}
			if err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Error("server failed", "addr", hs.Addr, "err", err)
				stop()
			}
		}()
	}

	<-ctx.Done()
	log.Info("shutting down")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	failed := false
	for _, hs := range servers {
		if err := hs.Shutdown(shutdownCtx); err != nil {
			log.Error("graceful shutdown failed", "addr", hs.Addr, "err", err)
			failed = true
		}
	}
	srv.Close()
	if failed {
		os.Exit(1)
	}
}

// loadedSite is a site as it last loaded, and its file.
type loadedSite struct {
	file string
	site *site.Site
}

// minAdminKey is the shortest ADMIN_KEY accepted: it guards the page that
// pairs consoles.
const minAdminKey = 16

// weakAdminKey reports a key that looks chosen to be remembered: letters
// only, or fewer than 10 different characters. A random key, such as
// openssl rand -hex 16 makes, is neither.
func weakAdminKey(key string) bool {
	letters, distinct := true, map[rune]bool{}
	for _, r := range key {
		distinct[r] = true
		letters = letters && unicode.IsLetter(r)
	}
	return letters || len(distinct) < 10
}

// checkConsoleSecurity reports settings for pairing and HTTPS that can't
// work together.
func checkConsoleSecurity(cfg config.Config) error {
	switch {
	case (cfg.TLSCert == "") != (cfg.TLSKey == ""):
		return errors.New("HTTPS needs both TLS_CERT and TLS_KEY")
	case cfg.AdminKey != "" && len(cfg.AdminKey) < minAdminKey:
		return fmt.Errorf("ADMIN_KEY must be at least %d characters; make one with: openssl rand -hex 16", minAdminKey)
	case cfg.Pairing && cfg.IngressAddr == "" && cfg.AdminKey == "":
		return errors.New("PAIRING needs ADMIN_KEY: the admin key, to sign in on the admin port and approve consoles")
	}
	_, err := cfg.Proxies()
	return err
}

// cachedAddonInfo asks the Supervisor about the app at most every 30
// seconds (the console port only changes with a restart, but the Core may
// be reloaded often).
func cachedAddonInfo(token string, port int) func(context.Context) (ha.AddonInfo, error) {
	var mu sync.Mutex
	var info ha.AddonInfo
	var at time.Time
	return func(ctx context.Context) (ha.AddonInfo, error) {
		mu.Lock()
		defer mu.Unlock()
		if !at.IsZero() && time.Since(at) < 30*time.Second {
			return info, nil
		}
		got, err := ha.SelfInfo(ctx, ha.SupervisorURL, token, port)
		if err != nil {
			return info, err
		}
		info, at = got, time.Now()
		return info, nil
	}
}

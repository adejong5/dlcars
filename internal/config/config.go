// Package config loads runtime configuration from the environment, with an
// optional .env file for local development. Real environment variables always
// take precedence over .env entries.
package config

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Config holds all runtime settings.
type Config struct {
	Addr    string // TCP listen address, e.g. ":8080": the consoles' port
	HAHost  string // Home Assistant host[:port], e.g. "192.168.1.100:8123"
	HAToken string // long-lived access token (or Supervisor token in an app)

	// SupervisorToken is the app's token for the Supervisor's API (and
	// for Home Assistant through the Supervisor, unless HAToken is a user's).
	SupervisorToken string
	// IngressAddr is the app's sidebar listener, which only Home
	// Assistant's ingress proxy may use; "" standalone.
	IngressAddr string
	// AdminAddr is the admin port, standalone with pairing: the Core,
	// sign-in and approving consoles, always over HTTPS; "" in the app,
	// whose sidebar is the admin's.
	AdminAddr string

	// Pairing makes consoles pair before they see a page (internal/devices).
	Pairing     bool
	DataDir     string // the server's own files: paired consoles, the admin key, its certificate
	DevicesPath string // where paired consoles are kept, in DataDir
	OldDevices  string // DEVICES, a file in DataDir, which the server refuses
	// AdminKey signs in to the Core on the consoles' port; "" = the key
	// the server makes (cmd/dlcars/adminkey.go), or only the sidebar's.
	AdminKey string
	// AllowedHosts are host names, besides IP addresses and local names,
	// that the consoles' port answers to without pairing; "*" any.
	AllowedHosts []string
	// TLSCert and TLSKey are PEM files: the consoles' port serves HTTPS
	// with them, reading them again when they change.
	TLSCert, TLSKey string
	// TrustedProxies are the addresses (IPs or CIDR ranges) of reverse
	// proxies in front of the consoles' port: a request from one is taken
	// to come from its X-Forwarded-For, over its X-Forwarded-Proto.
	TrustedProxies []string

	HASSL  bool // connect with wss:// instead of ws://
	Addon  bool // running as a HA app: reach HA via the Supervisor proxy
	Mock   bool // serve fabricated data instead of connecting to HA
	Frozen bool // with Mock: fabricated values never drift
	// MockSounds, with Mock, is a folder of LCARdS's sound files (its
	// src/assets/sounds) the mock serves as Home Assistant would.
	MockSounds string
	Dev        bool   // development mode (verbose logging)
	DebugAPI   bool   // expose the JSON debug API (/_/api/*), the admin's; off unless DEBUG_API is set
	Theme      string // the default theme, for pages whose site chooses none: static/theme-<name>.css ("" = the classic base)
	SitePath   string // the site files: a folder of them, or one file; each reloaded when it changes
	// CloudsBase is where weather sections' live clouds come from
	// (internal/clouds): CLOUDS_URL, by default Cloudy Marble's maps behind
	// Cloudflare's cache; "" (CLOUDS_URL=off) fetches none.
	CloudsBase string
}

// OptionsPath is where the Supervisor writes an app's options.
const OptionsPath = "/data/options.json"

// Load reads .env (best effort) then the environment and returns the Config.
func Load() Config {
	loadDotEnv(".env")
	return load(OptionsPath)
}

// addonOptions are the settings on the app's Configuration tab.
type addonOptions struct {
	Theme    string `json:"theme"`
	Pairing  *bool  `json:"pairing"`
	SSL      bool   `json:"ssl"`
	Certfile string `json:"certfile"`
	Keyfile  string `json:"keyfile"`
	HAToken  string `json:"ha_token"`
	Hosts    string `json:"allowed_hosts"`
	Proxies  string `json:"trusted_proxies"`
	Clouds   string `json:"clouds_url"`
}

// SSLDir is where an app that maps the ssl folder finds certificates.
const SSLDir = "/ssl"

// AddonHAHost is Home Assistant Core as apps reach it directly, for a
// user's token (the Supervisor's proxy takes only its own).
const AddonHAHost = "homeassistant:8123"

// hostList splits ALLOWED_HOSTS and TRUSTED_PROXIES: entries separated by commas or spaces,
// lowercased.
func hostList(s string) []string {
	var hosts []string
	for _, h := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return r == ',' || r == ' ' }) {
		hosts = append(hosts, strings.TrimSuffix(h, "."))
	}
	return hosts
}

func load(optionsPath string) Config {
	// App mode is explicit (ADDON) or inferred from the Supervisor token the
	// HA Supervisor injects into app containers. In that mode the token comes
	// from SUPERVISOR_TOKEN and HA is reached at ws://supervisor/core/websocket.
	addon := getbool("ADDON", os.Getenv("SUPERVISOR_TOKEN") != "")

	// In the app, the Configuration tab's options apply wherever the
	// environment doesn't set the same thing.
	var opts addonOptions
	if addon {
		if data, err := os.ReadFile(optionsPath); err == nil {
			_ = json.Unmarshal(data, &opts)
		}
	}

	// A user's token (HA_TOKEN, or the app's ha_token) reaches Home
	// Assistant directly; without one the app goes through the
	// Supervisor with its own token.
	token := getenv("HA_TOKEN", strings.TrimSpace(opts.HAToken))
	host := os.Getenv("HA_HOST")
	if token != "" && addon && host == "" {
		host = AddonHAHost
	}
	if token == "" {
		token = os.Getenv("SUPERVISOR_TOKEN")
	}

	cert, key := os.Getenv("TLS_CERT"), os.Getenv("TLS_KEY")
	if addon && opts.SSL && cert == "" && key == "" {
		cert = filepath.Join(SSLDir, getstr(opts.Certfile, "fullchain.pem"))
		key = filepath.Join(SSLDir, getstr(opts.Keyfile, "privkey.pem"))
	}
	pairing := true // consoles pair unless told not to (decisions/0014)
	if opts.Pairing != nil {
		pairing = *opts.Pairing
	}
	dataDir := getenv("DATA", defaultData(addon))
	ingress, admin := "", ":"+getenv("ADMIN_PORT", "8443")
	if addon {
		ingress, admin = ":"+getenv("INGRESS_PORT", "8099"), ""
	}

	dev := getbool("DEV", false)
	return Config{
		Addr:    ":" + getenv("PORT", "8080"),
		HAHost:  host,
		HAToken: token,

		SupervisorToken: os.Getenv("SUPERVISOR_TOKEN"),
		IngressAddr:     ingress,
		AdminAddr:       admin,
		Pairing:         getbool("PAIRING", pairing),
		DataDir:         dataDir,
		DevicesPath:     filepath.Join(dataDir, "devices.json"),
		OldDevices:      os.Getenv("DEVICES"),
		AdminKey:        os.Getenv("ADMIN_KEY"),
		AllowedHosts:    hostList(getenv("ALLOWED_HOSTS", opts.Hosts)),
		TLSCert:         cert,
		TLSKey:          key,
		TrustedProxies:  hostList(getenv("TRUSTED_PROXIES", opts.Proxies)),

		HASSL: getbool("HA_SSL", false),
		Addon: addon,
		// Standalone defaults to mock (offline-friendly dev); an app has live
		// HA via the Supervisor, so it defaults to real data.
		Mock:       getbool("MOCK", !addon),
		Frozen:     getbool("MOCK_FROZEN", false),
		MockSounds: os.Getenv("MOCK_SOUNDS"),
		Dev:        dev,
		// The JSON debug API is a dev convenience, not used by the UI; default it
		// to dev mode so it's off on an exposed/production instance.
		DebugAPI:   getbool("DEBUG_API", false), // only when asked for by name: DEV is logging
		Theme:      theme(getenv("THEME", opts.Theme)),
		SitePath:   getenv("SITE", defaultSite(addon)),
		CloudsBase: cloudsBase(getenv("CLOUDS_URL", getstr(opts.Clouds, "https://clouds.duotronic.dev/images"))),
	}
}

// Port is the consoles' port from Addr (8080 if it can't be read).
func (c Config) Port() int { return port(c.Addr, 8080) }

// AdminPort is the admin port from AdminAddr (8443 if it can't be read).
func (c Config) AdminPort() int { return port(c.AdminAddr, 8443) }

func port(addr string, def int) int {
	if i := strings.LastIndexByte(addr, ':'); i >= 0 {
		if p, err := strconv.Atoi(addr[i+1:]); err == nil {
			return p
		}
	}
	return def
}

// defaultSite is where the site files are unless SITE says otherwise: the
// sites folder in the app's own config folder, or site/ under the working
// directory. Each .yaml file there is a site (decisions/0020).
func defaultSite(addon bool) string {
	if addon {
		return "/config/sites"
	}
	return "site"
}

// AddonOldSite is the app's one site file from before sites had a folder:
// on start, the app moves it into the folder.
const AddonOldSite = "/config/site.yaml"

// defaultData is the server's folder unless DATA says otherwise: the
// app's private data folder, or data/ under the working directory.
func defaultData(addon bool) string {
	if addon {
		return "/data"
	}
	return "data"
}

// Proxies parses TrustedProxies: each an IP address or a CIDR range.
func (c Config) Proxies() ([]netip.Prefix, error) {
	var ps []netip.Prefix
	for _, p := range c.TrustedProxies {
		if a, err := netip.ParseAddr(p); err == nil {
			a = a.Unmap()
			ps = append(ps, netip.PrefixFrom(a, a.BitLen()))
			continue
		}
		pf, err := netip.ParsePrefix(p)
		if err != nil {
			return nil, fmt.Errorf("TRUSTED_PROXIES: %q is neither an IP address nor a range such as 172.18.0.0/16", p)
		}
		ps = append(ps, pf.Masked())
	}
	return ps, nil
}

// TLS reports whether the consoles' port serves HTTPS.
func (c Config) TLS() bool { return c.TLSCert != "" || c.TLSKey != "" }

// ViaSupervisor reports whether Home Assistant is reached through the
// Supervisor's proxy, with its token.
func (c Config) ViaSupervisor() bool { return c.Addon && c.HAHost == "" }

func getstr(v, def string) string {
	if v = strings.TrimSpace(v); v != "" {
		return v
	}
	return def
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getbool(key string, def bool) bool {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return def
	}
	return b
}

// loadDotEnv parses simple KEY=VALUE lines from path and sets any variable not
// already present in the environment (so real env vars win). A missing file is
// not an error. Blank lines and lines beginning with # are ignored; surrounding
// single or double quotes on the value are stripped, and an unquoted value ends
// at " #" (an end-of-line comment).
func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		if q := val[:min(1, len(val))]; q == `"` || q == "'" {
			if end := strings.Index(val[1:], q); end >= 0 {
				val = val[1 : end+1]
			}
		} else if i := strings.Index(val, " #"); i >= 0 {
			val = strings.TrimSpace(val[:i])
		} else if i := strings.Index(val, "\t#"); i >= 0 {
			val = strings.TrimSpace(val[:i])
		}
		if _, exists := os.LookupEnv(key); !exists {
			_ = os.Setenv(key, val)
		}
	}
}

// theme normalizes a theme name: classic is the base stylesheet
// alone, "".
func theme(name string) string {
	if name == "classic" {
		return ""
	}
	return name
}

// cloudsBase is CLOUDS_URL's address of the cloud maps, without a trailing
// slash; "" for off.
func cloudsBase(v string) string {
	if v = strings.TrimSpace(v); strings.EqualFold(v, "off") {
		return ""
	}
	return strings.TrimRight(v, "/")
}

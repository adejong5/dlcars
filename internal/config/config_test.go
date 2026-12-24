package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestGetbool(t *testing.T) {
	os.Unsetenv("X_BOOL")
	if !getbool("X_BOOL", true) {
		t.Fatal("missing var should return the default")
	}
	t.Setenv("X_BOOL", "false")
	if getbool("X_BOOL", true) {
		t.Fatal("should parse false")
	}
	t.Setenv("X_BOOL", "garbage")
	if !getbool("X_BOOL", true) {
		t.Fatal("unparseable value should fall back to the default")
	}
}

func TestLoadDotEnvRealEnvWins(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, ".env")
	if err := os.WriteFile(p, []byte("FOO=fromfile\nBAR=barfile\n# comment\n\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("FOO", "fromenv") // already set → file must not override
	os.Unsetenv("BAR")         // unset → file value should load

	loadDotEnv(p)

	if got := os.Getenv("FOO"); got != "fromenv" {
		t.Fatalf("real env should win, got %q", got)
	}
	if got := os.Getenv("BAR"); got != "barfile" {
		t.Fatalf("missing var should load from file, got %q", got)
	}
	os.Unsetenv("BAR")
}

// TestLoadDotEnvComments: an unquoted value ends at an end-of-line comment;
// a quoted value keeps a # inside it.
func TestLoadDotEnvComments(t *testing.T) {
	p := filepath.Join(t.TempDir(), ".env")
	src := "HTC_MOCK=false   # use real data\nHTC_TAB=on\t# tab comment\nHTC_Q=\"a # b\"  # after\nHTC_HASH=pa#ss\n"
	if err := os.WriteFile(p, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"HTC_MOCK", "HTC_TAB", "HTC_Q", "HTC_HASH"} {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}
	loadDotEnv(p)
	want := map[string]string{"HTC_MOCK": "false", "HTC_TAB": "on", "HTC_Q": "a # b", "HTC_HASH": "pa#ss"}
	for k, v := range want {
		if got := os.Getenv(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
}

func TestAddonOptions(t *testing.T) {
	p := filepath.Join(t.TempDir(), "options.json")
	os.WriteFile(p, []byte(`{"theme":"nemesis-blue"}`), 0o600)
	t.Setenv("THEME", "")
	t.Setenv("SUPERVISOR_TOKEN", "")
	t.Setenv("ADDON", "true")
	if got := load(p).Theme; got != "nemesis-blue" {
		t.Fatalf("theme from options = %q", got)
	}
	t.Setenv("THEME", "lower-decks")
	if got := load(p).Theme; got != "lower-decks" {
		t.Fatalf("THEME should win, got %q", got)
	}
	t.Setenv("THEME", "classic")
	if got := load(p).Theme; got != "" {
		t.Fatalf("THEME=classic should be the base, got %q", got)
	}
	t.Setenv("THEME", "")
	os.WriteFile(p, []byte(`{"theme":"classic"}`), 0o600)
	if got := load(p).Theme; got != "" {
		t.Fatalf("classic = the base theme, got %q", got)
	}
	t.Setenv("ADDON", "false")
	os.WriteFile(p, []byte(`{"theme":"nemesis-blue"}`), 0o600)
	if got := load(p).Theme; got != "" {
		t.Fatalf("options apply only in the app, got %q", got)
	}
}

// The app pairs consoles by default, takes HTTPS from the ssl folder, and
// reaches Home Assistant directly with a user's token.
func TestAddonSecurityOptions(t *testing.T) {
	for _, k := range []string{"HA_TOKEN", "HA_HOST", "PAIRING", "TLS_CERT", "TLS_KEY", "DEVICES", "DATA", "INGRESS_PORT", "ADMIN_KEY", "TRUSTED_PROXIES", "ADMIN_PORT", "CLOUDS_URL"} {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}
	t.Setenv("SUPERVISOR_TOKEN", "sup")
	opts := filepath.Join(t.TempDir(), "options.json")

	write := func(s string) {
		if err := os.WriteFile(opts, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(`{"theme":"classic"}`)
	c := load(opts)
	if !c.Pairing || c.CloudsBase != "https://clouds.duotronic.dev/images" || c.TLS() || c.IngressAddr != ":8099" || c.DevicesPath != "/data/devices.json" ||
		!c.ViaSupervisor() || c.HAToken != "sup" || c.SupervisorToken != "sup" {
		t.Errorf("defaults %+v", c)
	}

	write(`{"pairing":false,"ssl":true,"ha_token":" user ","allowed_hosts":"LCARS.example.com, bridge.example.com."}`)
	c = load(opts)
	if !slices.Equal(c.AllowedHosts, []string{"lcars.example.com", "bridge.example.com"}) {
		t.Errorf("allowed_hosts %q", c.AllowedHosts)
	}
	if c.Pairing || c.TLSCert != "/ssl/fullchain.pem" || c.TLSKey != "/ssl/privkey.pem" ||
		c.ViaSupervisor() || c.HAHost != AddonHAHost || c.HAToken != "user" || c.SupervisorToken != "sup" {
		t.Errorf("options %+v", c)
	}
	write(`{"ssl":true,"certfile":"kiosk.crt","keyfile":"kiosk.key"}`)
	if c = load(opts); c.TLSCert != "/ssl/kiosk.crt" || c.TLSKey != "/ssl/kiosk.key" {
		t.Errorf("cert files %s %s", c.TLSCert, c.TLSKey)
	}
	write(`{"clouds_url":"off"}`)
	if c = load(opts); c.CloudsBase != "" {
		t.Errorf("clouds_url off: %q", c.CloudsBase)
	}
	write(`{"trusted_proxies":"172.30.33.5, 172.30.32.0/23"}`)
	if c = load(opts); !slices.Equal(c.TrustedProxies, []string{"172.30.33.5", "172.30.32.0/23"}) {
		t.Errorf("trusted_proxies %q", c.TrustedProxies)
	}

	// Standalone: consoles pair unless told not to, on one port, and
	// neither verbose logging nor the debug API is on.
	os.Unsetenv("SUPERVISOR_TOKEN")
	for _, k := range []string{"DEV", "DEBUG_API"} {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}
	if c = load(opts); !c.Pairing || c.IngressAddr != "" || c.DevicesPath != "data/devices.json" || c.TLS() || c.Dev || c.DebugAPI {
		t.Errorf("standalone %+v", c)
	}
	t.Setenv("DATA", "/srv/dlcars")
	t.Setenv("DEVICES", "/old/devices.json")
	if c = load(opts); c.DataDir != "/srv/dlcars" || c.DevicesPath != "/srv/dlcars/devices.json" || c.OldDevices != "/old/devices.json" {
		t.Errorf("DATA, and DEVICES kept to refuse: %+v", c)
	}
	os.Unsetenv("DATA")
	os.Unsetenv("DEVICES")
	t.Setenv("CLOUDS_URL", "OFF")
	if c = load(opts); c.CloudsBase != "" {
		t.Errorf("CLOUDS_URL=off: %q", c.CloudsBase)
	}
	t.Setenv("CLOUDS_URL", "https://mirror.example.com/images/")
	if c = load(opts); c.CloudsBase != "https://mirror.example.com/images" {
		t.Errorf("CLOUDS_URL: %q", c.CloudsBase)
	}
	t.Setenv("DEV", "true")
	if c = load(opts); !c.Dev || c.DebugAPI {
		t.Errorf("DEV turns on the debug API: %+v", c)
	}
	os.Unsetenv("DEV")
	t.Setenv("PAIRING", "false")
	if c = load(opts); c.Pairing {
		t.Errorf("PAIRING=false: %+v", c)
	}
	if c.AdminAddr != ":8443" || c.AdminPort() != 8443 {
		t.Errorf("admin port %q", c.AdminAddr)
	}
	t.Setenv("ADMIN_PORT", "9443")
	if c = load(opts); c.AdminPort() != 9443 {
		t.Errorf("ADMIN_PORT=9443: %q", c.AdminAddr)
	}
}

func TestProxies(t *testing.T) {
	c := Config{TrustedProxies: []string{"192.168.1.10", "172.18.0.0/16", "fd00::1", "10.1.2.3/8"}}
	ps, err := c.Proxies()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range ps {
		got = append(got, p.String())
	}
	if want := []string{"192.168.1.10/32", "172.18.0.0/16", "fd00::1/128", "10.0.0.0/8"}; !slices.Equal(got, want) {
		t.Errorf("proxies %q, want %q", got, want)
	}
	for _, bad := range []string{"proxy.lan", "192.168.1.300", "10.0.0.0/33"} {
		if _, err := (Config{TrustedProxies: []string{bad}}).Proxies(); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

// The beta app (addon-beta) is the app (addon) but for its name, version,
// stage and the like: the options, ports and folders are the same, and so
// are its translations and its documentation, after a warning and with its
// own config folder.
func TestBetaApp(t *testing.T) {
	read := func(p string) string {
		b, err := os.ReadFile(filepath.Join("../..", p))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	differs := []string{"name:", "version:", "slug:", "stage:", "description:", "panel_title:"}
	lines := func(s string) []string {
		var out []string
		for _, l := range strings.Split(s, "\n") {
			if strings.HasPrefix(l, "#") || slices.ContainsFunc(differs, func(p string) bool { return strings.HasPrefix(l, p) }) {
				continue
			}
			out = append(out, l)
		}
		return out
	}
	if a, b := lines(read("addon/config.yaml")), lines(read("addon-beta/config.yaml")); !slices.Equal(a, b) {
		t.Errorf("addon-beta/config.yaml differs from addon/config.yaml beyond %v", differs)
	}
	if read("addon/translations/en.yaml") != read("addon-beta/translations/en.yaml") {
		t.Error("addon-beta/translations/en.yaml differs from addon's")
	}
	docs, beta := read("addon/DOCS.md"), read("addon-beta/DOCS.md")
	_, rest, ok := strings.Cut(beta, "\n\n")
	if !ok || !strings.HasPrefix(beta, "> [!WARNING]") || rest != strings.ReplaceAll(docs, "_dlcars/", "_dlcars_beta/") {
		t.Error("addon-beta/DOCS.md isn't a warning followed by addon/DOCS.md, with its own config folder")
	}
	if !strings.Contains(read("addon-beta/config.yaml"), "\nslug: dlcars_beta\n") {
		t.Error("the beta app's slug isn't dlcars_beta")
	}
}

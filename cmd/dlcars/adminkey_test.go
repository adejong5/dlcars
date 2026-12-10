package main

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/adejong5/dlcars/internal/config"
)

// A server that pairs consoles with no ADMIN_KEY makes one, keeps it beside
// the paired consoles, and uses the same one on its next start. The log
// names the file, never the key.
func TestEnsureAdminKey(t *testing.T) {
	var logged strings.Builder
	log := slog.New(slog.NewTextHandler(&logged, nil))
	dir := filepath.Join(t.TempDir(), "data")
	cfg := config.Config{Pairing: true, DevicesPath: filepath.Join(dir, "devices.json")}
	if err := ensureAdminKey(&cfg, log); err != nil {
		t.Fatal(err)
	}
	if len(cfg.AdminKey) != 32 || checkConsoleSecurity(cfg) != nil {
		t.Fatalf("made %q", cfg.AdminKey)
	}
	if strings.Contains(logged.String(), cfg.AdminKey) || !strings.Contains(logged.String(), "admin-key") {
		t.Errorf("log: %s", logged.String())
	}
	if st, err := os.Stat(filepath.Join(dir, adminKeyName)); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("saved: %v %v", st, err)
	}
	again := config.Config{Pairing: true, DevicesPath: cfg.DevicesPath}
	if err := ensureAdminKey(&again, log); err != nil || again.AdminKey != cfg.AdminKey {
		t.Errorf("next start: %q %v", again.AdminKey, err)
	}

	// ADMIN_KEY, the app's sidebar, or no pairing: nothing is made.
	for _, c := range []config.Config{
		{Pairing: true, AdminKey: "0123456789abcdef", DevicesPath: filepath.Join(t.TempDir(), "d.json")},
		{Pairing: true, IngressAddr: ":8099", DevicesPath: filepath.Join(t.TempDir(), "d.json")},
		{DevicesPath: filepath.Join(t.TempDir(), "d.json")},
	} {
		before := c.AdminKey
		if err := ensureAdminKey(&c, log); err != nil || c.AdminKey != before {
			t.Errorf("%+v: %v", c, err)
		}
		if _, err := os.Stat(filepath.Join(filepath.Dir(c.DevicesPath), adminKeyName)); err == nil {
			t.Errorf("%+v: made a key file", c)
		}
	}

	// A folder it can't write to stops it, saying what to do.
	ro := t.TempDir()
	os.Chmod(ro, 0o500)
	defer os.Chmod(ro, 0o700)
	bad := config.Config{Pairing: true, DevicesPath: filepath.Join(ro, "devices.json")}
	if err := ensureAdminKey(&bad, log); err == nil && os.Geteuid() != 0 {
		t.Error("unwritable folder: no error")
	}
}

// A key chosen to be remembered is warned about; a random one isn't.
func TestWeakAdminKey(t *testing.T) {
	for key, weak := range map[string]bool{
		"passwordpassword": true, "CorrectHorseBatteryStaple": true, "aaaaaaaa11111111": true, "abab1212abab1212": true,
		"9f86d081884c7d659a2feaa0c55ad015": false, "correct horse battery staple": false, "Xq7-pL2z!mR4vT8w": false,
	} {
		if got := weakAdminKey(key); got != weak {
			t.Errorf("%q: weak %v, want %v", key, got, weak)
		}
	}
}

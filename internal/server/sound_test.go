package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/adejong5/dlcars/internal/devices"
	"github.com/adejong5/dlcars/internal/ha"
)

// soundOf is the sound an answer to _/alert has its page play, and how
// loud; "" for none.
func soundOf(t *testing.T, rr interface{ Header() http.Header }) (string, float64) {
	t.Helper()
	h := rr.Header().Get("HX-Trigger")
	if h == "dlcars-alert" {
		return "", 0
	}
	var trig struct {
		Sound struct {
			Src    string  `json:"src"`
			Volume float64 `json:"volume"`
		} `json:"dlcars-sound"`
	}
	if err := json.Unmarshal([]byte(h), &trig); err != nil {
		t.Fatalf("HX-Trigger %q: %v", h, err)
	}
	return trig.Sound.Src, trig.Sound.Volume
}

// A page that takes a new alert mode plays LCARdS's sound for it, as
// LCARdS's settings say: off unless its sounds are on, its scheme's file
// unless an override (global, the user's, the console's) names another.
func TestAlertSound(t *testing.T) {
	srv := exampleServer(t)
	mock := srv.src.(*ha.MockSource)
	store, _ := devices.Open(t.TempDir() + "/devices.json")
	srv.SetDevices(store)
	admin := &exchange{t: t, h: srv.Handler(), cookies: map[string]string{}}
	kiosk, d := pairConsole(t, srv, admin, "Bridge", "ex", "mock-user-captain")
	hx := map[string]string{"HX-Request": "true"}
	fresh := func() { // LCARdS's settings read again
		srv.sound.mu.Lock()
		srv.sound.storage = nil
		srv.sound.mu.Unlock()
	}
	// change moves the helper to mode and has the console's page take it,
	// from the mode it showed.
	change := func(mode string) (string, float64) {
		t.Helper()
		fresh()
		setAlertMode(t, srv, mode)
		return soundOf(t, kiosk.do("GET", "/ex/_/alert", nil, hx))
	}
	turn := func(id, svc string) {
		srv.src.CallService("input_boolean", svc, nil, map[string]any{"entity_id": id})
	}

	if src, _ := change("red_alert"); src != "" {
		t.Errorf("sounds off: played %q", src)
	}
	turn("input_boolean.lcards_sound_enabled", "turn_on")
	if src, vol := change("yellow_alert"); src != "_/sound/lcards/sounds/lcards_default/alert_yellow.mp3" || vol != 0.5 {
		t.Errorf("yellow: %q at %v", src, vol)
	}
	if src, _ := soundOf(t, kiosk.do("GET", "/ex/_/alert", nil, hx)); src != "" {
		t.Errorf("the mode it shows already: played %q", src)
	}
	if src, _ := change(alertGreen); src != "_/sound/lcards/sounds/lcards_default/alert_clear.mp3" {
		t.Errorf("cleared: %q", src)
	}

	// The global overrides, then the user's, then the console's own.
	mock.SetLCARdSStorage("sound_overrides", map[string]any{"alert_red": "tng_red_alert_1"})
	if src, _ := change("red_alert"); src != "_/sound/lcards/sounds/lcards_alerts/tng_red_alert_1.mp3" {
		t.Errorf("global override: %q", src)
	}
	mock.SetLCARdSStorage("_user_mock-user-captain", map[string]any{"sound_overrides": map[string]any{"alert_blue": "voy_blue_alert"}, "sound_volume": 0.8})
	if src, vol := change("blue_alert"); src != "_/sound/lcards/sounds/lcards_alerts/voy_blue_alert.mp3" || vol != 0.8 {
		t.Errorf("the user's: %q at %v", src, vol)
	}
	mock.RegisterDevice(context.Background(), d.LCARdSID, map[string]any{"sound_volume": 0.2, "sound_overrides": map[string]any{"alert_red": "/local/klaxon.mp3"}})
	if src, vol := change("red_alert"); src != "_/sound/local/klaxon.mp3" || vol != 0.2 {
		t.Errorf("the console's: %q at %v", src, vol)
	}
	mock.RegisterDevice(context.Background(), d.LCARdSID, map[string]any{"sound_enabled": false})
	if src, _ := change("gray_alert"); src != "" {
		t.Errorf("the console's sounds off: %q", src)
	}
	mock.RegisterDevice(context.Background(), d.LCARdSID, map[string]any{"sound_enabled": true})
	turn("input_boolean.lcards_sound_alerts", "turn_off")
	if src, _ := change("black_alert"); src != "" {
		t.Errorf("alert sounds off: %q", src)
	}
}

// The server passes on Home Assistant's sound files, and nothing else; a
// console that can't play one shows on the Consoles tab.
func TestSoundFiles(t *testing.T) {
	srv := exampleServer(t)
	mock := srv.src.(*ha.MockSource)
	mock.SoundDir = t.TempDir()
	os.MkdirAll(filepath.Join(mock.SoundDir, "lcards_default"), 0o755)
	os.WriteFile(filepath.Join(mock.SoundDir, "lcards_default", "alert_red.mp3"), []byte("ID3 red"), 0o644)
	h := srv.Handler()
	rr := getRR(t, h, "/ex/_/sound/lcards/sounds/lcards_default/alert_red.mp3")
	if rr.Code != http.StatusOK || rr.Body.String() != "ID3 red" || rr.Header().Get("Content-Type") != "audio/mpeg" {
		t.Errorf("sound: %d %q %q", rr.Code, rr.Body, rr.Header().Get("Content-Type"))
	}
	for _, p := range []string{"/ex/_/sound/lcards/sounds/lcards_default/missing.mp3", "/ex/_/sound/lcards/lcards.js",
		"/ex/_/sound/lcards/sounds/%2e%2e/secrets.mp3", "/ex/_/sound/api/states.mp3"} {
		if rr := getRR(t, h, p); rr.Code != http.StatusNotFound {
			t.Errorf("%s: %d", p, rr.Code)
		}
	}

	store, _ := devices.Open(t.TempDir() + "/devices.json")
	srv.SetDevices(store)
	admin := &exchange{t: t, h: srv.Handler(), cookies: map[string]string{}}
	kiosk, _ := pairConsole(t, srv, admin, "Bridge", "ex", "")
	setAlertMode(t, srv, "red_alert")
	kiosk.do("POST", "/ex/_/sound-status", url.Values{"status": {"blocked"}}, map[string]string{"HX-Request": "true"})
	mustContain(t, admin.do("GET", "/_/consoles", nil, nil).Body.String(), "sound blocked: its browser plays sound after a tap on the screen")
}

func getRR(t *testing.T, h http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
	return rr
}

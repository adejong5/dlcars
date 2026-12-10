package server

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/adejong5/dlcars/internal/devices"
	"github.com/adejong5/dlcars/internal/ha"
)

// pairConsole pairs a console named name for site, standing for user ("":
// none), and returns it with the admin's side.
func pairConsole(t *testing.T, srv *Server, admin *exchange, name, site, user string) (*exchange, devices.Device) {
	t.Helper()
	kiosk := &exchange{t: t, h: srv.ConsoleHandler(), cookies: map[string]string{}}
	code := codeRe.FindStringSubmatch(kiosk.do("GET", "/", nil, nil).Body.String())[1]
	form := url.Values{"code": {code}, "name": {name}, "site": {site}, "user": {user}}
	mustContain(t, admin.do("POST", "/_/consoles/approve", form, map[string]string{"HX-Request": "true"}).Body.String(), name+" is paired")
	kiosk.do("GET", "/", nil, nil) // collects its token
	devs, _ := srv.devices.Devices()
	for _, d := range devs {
		if d.Name == name {
			return kiosk, d
		}
	}
	t.Fatalf("%s isn't paired", name)
	return nil, devices.Device{}
}

// shows is the mode a console's page of site ex takes when its stream says
// the alert changed.
func shows(t *testing.T, kiosk *exchange) string {
	t.Helper()
	rr := kiosk.do("GET", "/ex/_/alert", nil, map[string]string{"HX-Request": "true"})
	if rr.Code != http.StatusOK {
		t.Fatalf("_/alert: %d", rr.Code)
	}
	return kiosk.cookies[alertCookie]
}

// lcardsRecord waits for a console's record in the mock's LCARdS storage.
func lcardsRecord(t *testing.T, mock *ha.MockSource, id string, want bool) map[string]any {
	t.Helper()
	for i := 0; i < 100; i++ {
		rec, ok := mock.LCARdSDevice(id)
		if ok == want {
			return rec
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("LCARdS record of %s: present %v", id, !want)
	return nil
}

// LCARdS's actions aimed at a console by its name, or at the user it
// stands for, alert it alone, until the helper next changes.
func TestAlertAimedAtConsole(t *testing.T) {
	srv := exampleServer(t)
	mock := srv.src.(*ha.MockSource)
	store, _ := devices.Open(t.TempDir() + "/devices.json")
	srv.SetDevices(store)
	admin := &exchange{t: t, h: srv.Handler(), cookies: map[string]string{}}

	consoles := admin.do("GET", "/_/consoles", nil, nil).Body.String()
	mustContain(t, consoles, `<label>User <select name="user">`, `<option value="mock-user-captain">Captain</option>`)
	bridge, bd := pairConsole(t, srv, admin, "Bridge", "ex", "mock-user-captain")
	galley, gd := pairConsole(t, srv, admin, "Galley", "ex", "")
	if bd.User != "mock-user-captain" || bd.UserName != "Captain" || len(bd.LCARdSID) != 36 {
		t.Errorf("bridge %+v", bd)
	}

	// Registered with LCARdS under its name, as a browser registers itself.
	if rec := lcardsRecord(t, mock, bd.LCARdSID, true); rec["display_name"] != "Bridge" || rec["last_seen"] == nil {
		t.Errorf("record %v", rec)
	}

	// Aimed at the bridge by name: its pages are told, and take it; the
	// galley and the helper stay as they were.
	events, cancel := srv.subscribe(stream{site: "ex", console: bd.Hash})
	defer cancel()
	call := func(service string, data map[string]any) error {
		return srv.src.CallService("lcards", service, data, nil)
	}
	if err := call("red_alert", map[string]any{"target_device_names": []any{"bridge"}}); err != nil {
		t.Fatal(err)
	}
	select {
	case ev := <-events:
		if ev != evAlert {
			t.Errorf("event %q", ev)
		}
	default:
		t.Error("the bridge's page wasn't told")
	}
	if m := shows(t, bridge); m != "red_alert" {
		t.Errorf("bridge shows %q", m)
	}
	if m := shows(t, galley); m != alertGreen {
		t.Errorf("galley shows %q", m)
	}
	if srv.helperAlert() != alertGreen {
		t.Error("an aimed alert set the helper")
	}

	// Aimed at the user it stands for.
	if err := call("set_alert_mode", map[string]any{"mode": "yellow_alert", "target_user_names": "captain"}); err != nil {
		t.Fatal(err)
	}
	if m := shows(t, bridge); m != "yellow_alert" {
		t.Errorf("by its user: bridge shows %q", m)
	}
	// An aim that matches no one is refused, as LCARdS refuses it.
	if err := call("red_alert", map[string]any{"target_device_names": []any{"brig"}}); err == nil {
		t.Error("an aim at no one was taken")
	}

	// The helper changing ends it: every console follows the helper.
	setAlertMode(t, srv, "blue_alert")
	if m := shows(t, bridge); m != "blue_alert" {
		t.Errorf("after the helper changed, bridge shows %q", m)
	}
	// and for good: the helper back to the mode the alert came over doesn't
	// bring it back.
	if err := call("red_alert", map[string]any{"target_device_names": []any{"Bridge"}}); err != nil {
		t.Fatal(err)
	}
	setAlertMode(t, srv, "yellow_alert")
	setAlertMode(t, srv, "blue_alert")
	if m := shows(t, bridge); m != "blue_alert" {
		t.Errorf("the helper back where it was: bridge shows %q", m)
	}

	// Its user changed from the Consoles page; unpaired, its record goes.
	mustContain(t, admin.do("POST", "/_/consoles/user", url.Values{"hash": {gd.Hash}, "user": {"mock-user-engineer"}}, map[string]string{"HX-Request": "true"}).Body.String(),
		"Galley stands for Engineer", `<option value="mock-user-engineer" selected>Engineer</option>`)
	admin.do("POST", "/_/consoles/revoke", url.Values{"hash": {bd.Hash}}, map[string]string{"HX-Request": "true"})
	lcardsRecord(t, mock, bd.LCARdSID, false)
}

// A reset dismiss of an alert aimed at a console clears it on that
// console alone.
func TestAimedAlertReset(t *testing.T) {
	srv := overlaySite(t, "  dismiss_mode: reset")
	store, _ := devices.Open(t.TempDir() + "/devices.json")
	srv.SetDevices(store)
	admin := &exchange{t: t, h: srv.Handler(), cookies: map[string]string{}}
	kiosk, d := pairConsole(t, srv, admin, "Bridge", "t", "")
	setAlertMode(t, srv, "yellow_alert")
	srv.src.CallService("lcards", "red_alert", map[string]any{"target_device_ids": []any{d.LCARdSID}}, nil)
	hx := map[string]string{"HX-Request": "true"}
	mustContain(t, kiosk.do("GET", "/t/_/alert", nil, hx).Body.String(), "alert-red_alert")
	kiosk.do("POST", "/t/_/alert/dismiss", url.Values{"mode": {"red_alert"}}, hx)
	if m := srv.consoleMode(d.Hash); m != alertGreen {
		t.Errorf("console mode %q after a reset", m)
	}
	if srv.helperAlert() != "yellow_alert" {
		t.Error("a reset of an aimed alert cleared the helper")
	}
}

// Two consoles, neither signed in as the admin, each standing for its own
// user: an alert aimed at a user reaches that user's console alone.
func TestAlertAimedAtUserReachesOnlyTheirConsole(t *testing.T) {
	srv := exampleServer(t)
	store, _ := devices.Open(t.TempDir() + "/devices.json")
	srv.SetDevices(store)
	admin := &exchange{t: t, h: srv.Handler(), cookies: map[string]string{}}
	captain, cd := pairConsole(t, srv, admin, "Ready Room", "ex", "mock-user-captain")
	engineer, ed := pairConsole(t, srv, admin, "Engineering", "ex", "mock-user-engineer")

	// Neither console is the admin: the Consoles tab isn't theirs.
	for name, k := range map[string]*exchange{"captain's": captain, "engineer's": engineer} {
		if rr := k.do("GET", "/_/consoles", nil, nil); rr.Code != http.StatusNotFound {
			t.Fatalf("the %s console opens the Consoles tab: %d", name, rr.Code)
		}
	}
	if cd.User != "mock-user-captain" || ed.User != "mock-user-engineer" {
		t.Fatalf("users %q and %q", cd.User, ed.User)
	}

	// Each console's pages listen; only the aimed-at user's are told.
	capEvents, cancelCap := srv.subscribe(stream{site: "ex", console: cd.Hash})
	defer cancelCap()
	engEvents, cancelEng := srv.subscribe(stream{site: "ex", console: ed.Hash})
	defer cancelEng()
	told := func(ch <-chan string) bool {
		select {
		case ev := <-ch:
			return ev == evAlert
		default:
			return false
		}
	}
	aim := func(mode, user string) {
		t.Helper()
		data := map[string]any{"mode": mode, "target_user_names": []any{user}}
		if err := srv.src.CallService("lcards", "set_alert_mode", data, nil); err != nil {
			t.Fatal(err)
		}
	}

	aim("red_alert", "Captain")
	if !told(capEvents) || told(engEvents) {
		t.Error("aimed at Captain: the wrong consoles were told")
	}
	if m := shows(t, captain); m != "red_alert" {
		t.Errorf("aimed at Captain: Captain's console shows %q", m)
	}
	if m := shows(t, engineer); m != alertGreen {
		t.Errorf("aimed at Captain: Engineer's console shows %q", m)
	}

	aim("yellow_alert", "engineer") // any case, as LCARdS matches names
	if !told(engEvents) || told(capEvents) {
		t.Error("aimed at Engineer: the wrong consoles were told")
	}
	if m := shows(t, engineer); m != "yellow_alert" {
		t.Errorf("aimed at Engineer: Engineer's console shows %q", m)
	}
	if m := shows(t, captain); m != "red_alert" {
		t.Errorf("aimed at Engineer: Captain's console shows %q, want its own red alert", m)
	}
	if srv.helperAlert() != alertGreen {
		t.Error("an aimed alert set the helper")
	}
}

// The Consoles tab shows each console's alert, and clears it on one
// console alone, as LCARdS's clear_alert aimed at it does.
func TestClearAlertOnConsole(t *testing.T) {
	srv := exampleServer(t)
	store, _ := devices.Open(t.TempDir() + "/devices.json")
	srv.SetDevices(store)
	admin := &exchange{t: t, h: srv.Handler(), cookies: map[string]string{}}
	hx := map[string]string{"HX-Request": "true"}
	bridge, bd := pairConsole(t, srv, admin, "Bridge", "ex", "")
	galley, _ := pairConsole(t, srv, admin, "Galley", "ex", "")

	mustContain(t, admin.do("GET", "/_/consoles", nil, nil).Body.String(), "<th>Alert</th>", "<td>normal</td>")
	setAlertMode(t, srv, "red_alert")
	page := admin.do("GET", "/_/consoles", nil, nil).Body.String()
	if n := strings.Count(page, `<span class="font-red">Red alert</span>`); n != 2 {
		t.Errorf("%d consoles show red alert, want 2", n)
	}

	events, cancel := srv.subscribe(stream{site: "ex", console: bd.Hash})
	defer cancel()
	body := admin.do("POST", "/_/consoles/clear", url.Values{"hash": {bd.Hash}}, hx).Body.String()
	mustContain(t, body, "Bridge is clear: it shows normal colors until the alert mode next changes.")
	if strings.Count(body, `<span class="font-red">Red alert</span>`) != 1 {
		t.Error("after the clear, not one console in red alert")
	}
	select {
	case ev := <-events:
		if ev != evAlert {
			t.Errorf("event %q", ev)
		}
	default:
		t.Error("the bridge's page wasn't told")
	}
	if m := shows(t, bridge); m != alertGreen {
		t.Errorf("bridge shows %q", m)
	}
	if m := shows(t, galley); m != "red_alert" {
		t.Errorf("galley shows %q", m)
	}
	if srv.helperAlert() != "red_alert" {
		t.Error("clearing one console cleared the helper")
	}
	mustContain(t, admin.do("POST", "/_/consoles/clear", url.Values{"hash": {bd.Hash}}, hx).Body.String(), "Bridge shows no alert.")

	// An alert aimed at the console is marked, and clears the same way.
	srv.src.CallService("lcards", "blue_alert", map[string]any{"target_device_names": []any{"Bridge"}}, nil)
	mustContain(t, admin.do("GET", "/_/consoles", nil, nil).Body.String(), `<span class="font-red">Blue alert</span> (this console)`)
	admin.do("POST", "/_/consoles/clear", url.Values{"hash": {bd.Hash}}, hx)
	if m := shows(t, bridge); m != alertGreen {
		t.Errorf("after clearing the aimed alert, bridge shows %q", m)
	}

	// The next alert for everyone reaches it again.
	setAlertMode(t, srv, "yellow_alert")
	if m := shows(t, bridge); m != "yellow_alert" {
		t.Errorf("the next alert: bridge shows %q", m)
	}
	// Only the admin clears.
	if rr := bridge.do("POST", "/_/consoles/clear", url.Values{"hash": {bd.Hash}}, hx); rr.Code != http.StatusNotFound && rr.Code != http.StatusForbidden {
		t.Errorf("a console cleared itself: %d", rr.Code)
	}
}

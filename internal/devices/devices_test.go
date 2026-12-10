package devices

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestPairing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "devices.json")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}

	// A console asks, and keeps its code while it waits.
	id, r := s.Ask("", "192.168.1.50", "Kiosk")
	if len(r.Code) != CodeLength || strings.Trim(r.Code, CodeAlphabet) != "" {
		t.Fatalf("code %q", r.Code)
	}
	if id2, r2 := s.Ask(id, "", ""); id2 != id || r2.Code != r.Code {
		t.Errorf("asked again: %s %s", id2, r2.Code)
	}
	if _, _, ok := s.Collect(id); ok {
		t.Error("collected before approval")
	}

	if err := s.Approve("ZZZZ", "Hall", "", "", ""); err != ErrNoCode {
		t.Errorf("unknown code: %v", err)
	}
	if err := s.Approve(r.Code, "  ", "", "", ""); err == nil {
		t.Error("approved without a name")
	}
	// Codes are typed loosely.
	typed := strings.ToLower(r.Code[:2]) + "-" + r.Code[2:]
	if err := s.Approve(typed, " Hall\x07 console ", "", "", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.Approve(r.Code, "Again", "", "", ""); err != ErrNoCode {
		t.Errorf("approved twice: %v", err)
	}
	token, name, ok := s.Collect(id)
	if !ok || name != "Hall console" || len(token) < 43 {
		t.Fatalf("collect: %q %q %v", token, name, ok)
	}
	if _, _, ok := s.Collect(id); ok {
		t.Error("collected twice")
	}

	// Only the hash is kept, and it survives a restart.
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), token) || !strings.Contains(string(data), Hash(token)) {
		t.Errorf("store file: %s", data)
	}
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	d, ok := s.Device(token)
	if !ok || d.Name != "Hall console" {
		t.Fatalf("device %+v %v", d, ok)
	}
	if _, ok := s.Device("not-a-token"); ok {
		t.Error("a wrong token is a device")
	}

	// A second console can't take the same name.
	id2, r2 := s.Ask("", "", "")
	if err := s.Approve(r2.Code, "hall CONSOLE", "", "", ""); err == nil {
		t.Error("two consoles with one name")
	}

	// Revoking ends the device's requests and its token.
	ctx, done := s.Track(context.Background(), d.Hash)
	defer done()
	if err := s.Revoke(d.Hash); err != nil {
		t.Fatal(err)
	}
	if ctx.Err() == nil {
		t.Error("revoking left a request open")
	}
	if _, ok := s.Device(token); ok {
		t.Error("revoked token still works")
	}
	if devs, _ := s.Devices(); len(devs) != 0 {
		t.Errorf("devices %+v", devs)
	}
	_ = id2
}

func TestRequestsExpireAndAreBounded(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "devices.json"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	first, _ := s.Ask("", "", "")
	for i := 0; i < MaxRequests; i++ {
		now = now.Add(time.Second)
		s.Ask("", "", "")
	}
	if n := len(s.Requests()); n != MaxRequests {
		t.Errorf("%d requests", n)
	}
	if id, _ := s.Ask(first, "", ""); id == first {
		t.Error("the oldest request wasn't dropped")
	}
	now = now.Add(RequestTTL + time.Second)
	if n := len(s.Requests()); n != 0 {
		t.Errorf("%d requests after they expired", n)
	}
}

func TestReissue(t *testing.T) {
	s, _ := Open(filepath.Join(t.TempDir(), "devices.json"))
	now := time.Now()
	s.now = func() time.Time { return now }
	if !s.Reissue("h") || s.Reissue("h") {
		t.Error("first use sets the cookie, the next doesn't")
	}
	now = now.Add(25 * time.Hour)
	if !s.Reissue("h") {
		t.Error("a day later sets it again")
	}
}

// A console's site and page are kept with it, across a restart.
func TestPlace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "devices.json")
	s, _ := Open(path)
	id, r := s.Ask("", "", "")
	if err := s.Approve(r.Code, "Hall", "bridge", "", ""); err != nil {
		t.Fatal(err)
	}
	token, _, _ := s.Collect(id)
	d, _ := s.Device(token)
	if d.Site != "bridge" || d.Page != "" {
		t.Fatalf("approved: %+v", d)
	}
	if changed, err := s.Place(d.Hash, "bridge", "ops"); !changed || err != nil {
		t.Fatalf("place: %v %v", changed, err)
	}
	if changed, _ := s.Place(d.Hash, "bridge", "ops"); changed {
		t.Error("the same place again changed it")
	}
	s, _ = Open(path)
	if d, _ := s.Lookup(d.Hash); d.Site != "bridge" || d.Page != "ops" {
		t.Fatalf("after a restart: %+v", d)
	}
	if _, err := s.Place("nobody", "a", "b"); err == nil {
		t.Error("placed a console that isn't paired")
	}
}

// Each console has an LCARdS device id, given to those paired without one
// when the store opens, and may stand for a Home Assistant user.
func TestLCARdSIDAndUser(t *testing.T) {
	path := t.TempDir() + "/devices.json"
	if err := os.WriteFile(path, []byte(`{"devices":[{"name":"Old","hash":"aa"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	d, _ := s.Lookup("aa")
	if !regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`).MatchString(d.LCARdSID) {
		t.Errorf("id %q", d.LCARdSID)
	}
	again, _ := Open(path)
	if d2, _ := again.Lookup("aa"); d2.LCARdSID != d.LCARdSID {
		t.Error("the id changed when the store opened again")
	}
	if err := s.SetUser("aa", "u1", "Captain"); err != nil {
		t.Fatal(err)
	}
	if d, _ := s.Lookup("aa"); d.User != "u1" || d.UserName != "Captain" {
		t.Errorf("%+v", d)
	}
	s.SetUser("aa", "", "x")
	if d, _ := s.Lookup("aa"); d.User != "" || d.UserName != "" {
		t.Errorf("cleared: %+v", d)
	}
}

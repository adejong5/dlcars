package devices

import (
	"path/filepath"
	"testing"
	"time"
)

// paired is a store with one console paired, and its token.
func paired(t *testing.T) (*Store, string, string, *time.Time) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "devices.json")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	id, r, _ := s.Ask("", "192.168.1.50", "Kiosk")
	if err := s.Approve(r.Code, "Hall", "", "", ""); err != nil {
		t.Fatal(err)
	}
	token, _, _ := s.Collect(id)
	return s, path, token, &now
}

// A swapped token keeps working until the console uses the new one, then
// for SwapGrace; after that it is refused, and named as replaced.
func TestSwap(t *testing.T) {
	s, path, old, now := paired(t)
	d, _ := s.Device(old)
	id := d.Hash

	next, err := s.Swap(id)
	if err != nil || next == old {
		t.Fatalf("swap: %v", err)
	}
	// Until the new token is used, both work: the answer carrying it may
	// never arrive.
	*now = now.Add(time.Hour)
	if d, ok := s.Device(old); !ok || d.Hash != id {
		t.Fatal("the old token stopped working before the new one was used")
	}
	// The sent token survives a restart.
	s2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if d, ok := s2.Device(next); !ok || d.Hash != id {
		t.Fatal("the sent token was lost in a restart")
	}

	// The console uses it: it is the token now, and the old one has its
	// grace, then is refused.
	if d, ok := s.Device(next); !ok || d.Hash != id {
		t.Fatal("the new token doesn't work")
	}
	if _, ok := s.Device(old); !ok {
		t.Error("the old token was refused within its grace")
	}
	if _, ok := s.Replaced(old); ok {
		t.Error("the old token named as replaced within its grace")
	}
	*now = now.Add(SwapGrace + time.Second)
	if _, ok := s.Device(old); ok {
		t.Error("the old token works after its grace")
	}
	if name, ok := s.Replaced(old); !ok || name != "Hall" {
		t.Errorf("replaced: %q %v", name, ok)
	}
	if _, ok := s.Device(next); !ok {
		t.Error("the new token stopped working")
	}
	if _, ok := s.Replaced("not a token"); ok {
		t.Error("an unknown token named as replaced")
	}

	// The id doesn't change, and the new token survives a restart.
	if d, ok := s.Lookup(id); !ok || d.Name != "Hall" {
		t.Error("the console's id changed")
	}
	s3, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := s3.Device(next); !ok {
		t.Error("the new token was lost in a restart")
	}
	if _, ok := s3.Device(old); ok {
		t.Error("the old token works after a restart")
	}
}

// A console that never used the token it was sent gets another; only the
// last one sent works.
func TestSwapAgain(t *testing.T) {
	s, _, old, _ := paired(t)
	d, _ := s.Device(old)
	first, _ := s.Swap(d.Hash)
	second, _ := s.Swap(d.Hash)
	if _, ok := s.Device(first); ok {
		t.Error("a token sent before the last one works")
	}
	if _, ok := s.Device(second); !ok {
		t.Error("the last token sent doesn't work")
	}
}

// Whoever uses the new token first holds the console: a copy of the
// cookie that swaps first locks the console's own token out, which then
// shows a code; revoking ends both.
func TestSwapRevoke(t *testing.T) {
	s, _, old, now := paired(t)
	d, _ := s.Device(old)
	next, _ := s.Swap(d.Hash)
	s.Device(next)
	*now = now.Add(SwapGrace + time.Second)
	if err := s.Revoke(d.Hash); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Device(next); ok {
		t.Error("a revoked console's token works")
	}
	if _, ok := s.Replaced(old); ok {
		t.Error("a revoked console's old token named as replaced")
	}
}

// Package devices keeps the consoles allowed to open Duotronic LCARS's pages when
// pairing is on: each holds a random token in a cookie, and the server keeps
// only the token's hash, with the name it was given.
//
// A console without a token asks to pair: it gets a short code to show, and
// waits. Someone with the admin page approves the code and names the
// console; the console's next request collects its token. Revoking a console
// forgets its hash and ends its open requests.
package devices

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Device is a paired console, as the store file keeps it: its site, the
// only one it may open, and the page of it it shows (decisions/0020).
type Device struct {
	Name    string    `json:"name"`
	Hash    string    `json:"hash"` // hex SHA-256 of its token
	Created time.Time `json:"created"`
	Site    string    `json:"site,omitempty"` // "": none chosen yet
	Page    string    `json:"page,omitempty"` // its page's slug; "": the site's first
	// LCARdSID is its device id in LCARdS (lcards_device_id): the console
	// is registered under it, as an LCARdS browser registers itself, so
	// LCARdS's actions can aim at it.
	LCARdSID string `json:"lcards_id,omitempty"`
	// User is the Home Assistant user the console stands for, if any: an
	// LCARdS action aimed at the user reaches it. UserName is the user's
	// name when it was chosen.
	User     string `json:"user,omitempty"`
	UserName string `json:"user_name,omitempty"`
	// Token is the hash of the console's token since it was swapped
	// (Swap); "" while it is the token it paired with, whose hash is Hash.
	// Hash stays the console's id. Next is the hash of the token it was
	// last sent, which replaces Token once the console uses it.
	Token string `json:"token,omitempty"`
	Next  string `json:"next,omitempty"`
}

// tokenHash is the hash of the token the device uses now.
func (d Device) tokenHash() string {
	if d.Token != "" {
		return d.Token
	}
	return d.Hash
}

// Seen is what the server last saw of a device, since it started.
type Seen struct {
	At    time.Time
	Addr  string
	Agent string
}

// Request is a console waiting to be approved.
type Request struct {
	Code    string
	Created time.Time
	Addr    string // the console's address
	Agent   string // its browser
	name    string // set on approval
	token   string // set on approval, until the console collects it
}

// Approved reports whether the request has been approved.
func (r Request) Approved() bool { return r.token != "" }

// The pairing settings.
const (
	// CodeAlphabet has no 0/O, 1/I/L or U/V lookalikes.
	CodeAlphabet = "23456789ABCDEFGHJKMNPQRSTWXYZ"
	CodeLength   = 4
	// RequestTTL is how long a code waits for approval (and an approved
	// code for its console to collect the token).
	RequestTTL = 15 * time.Minute
	// MaxRequests bounds the codes waiting at once. When they are all
	// taken, the oldest goes, unless it is younger than KeepRequest.
	MaxRequests = 20
	// MaxPerAddr bounds the codes waiting from one address (an IPv6 /64):
	// a fourth replaces that address's oldest, and takes its age, so a
	// client asking again and again churns only its own codes, which age
	// all the same.
	MaxPerAddr = 3
	// KeepRequest is how long a code is safe from other addresses' new
	// ones: long enough to walk to the console and approve it.
	KeepRequest = 5 * time.Minute
	maxName     = 40
)

// ErrNoCode is returned when a code matches no waiting console.
var ErrNoCode = errors.New("no console is showing that code")

// ErrFull is returned when every place for a waiting code is taken by one
// younger than KeepRequest.
var ErrFull = errors.New("too many consoles are waiting to pair")

// Store is the paired devices, kept in a file, and the requests waiting, kept
// in memory. It is safe for concurrent use.
type Store struct {
	path string
	now  func() time.Time

	mu       sync.Mutex
	devices  []Device
	byHash   map[string]int      // hash → index in devices
	byToken  map[string]int      // the hash of a token in use (Token, or Hash) or sent (Next) → index in devices
	replaced map[string]replaced // the hash of a token swapped out → the console it was
	requests map[string]*Request // request id (the waiting console's cookie) → request
	seen     map[string]Seen
	issued   map[string]time.Time // hash → when its cookie was last set
	live     map[string]map[*context.CancelFunc]struct{}
}

// Open loads the store at path; a missing file is an empty store.
func Open(path string) (*Store, error) {
	s := &Store{path: path, now: time.Now, byHash: map[string]int{}, byToken: map[string]int{},
		replaced: map[string]replaced{}, requests: map[string]*Request{},
		seen: map[string]Seen{}, issued: map[string]time.Time{}, live: map[string]map[*context.CancelFunc]struct{}{}}
	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return s, nil
	case err != nil:
		return nil, err
	}
	var f struct {
		Devices []Device `json:"devices"`
	}
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	s.devices = f.Devices
	s.index()
	// Consoles paired without an LCARdS device id get one.
	missing := false
	for i := range s.devices {
		if s.devices[i].LCARdSID == "" {
			s.devices[i].LCARdSID, missing = newUUID(), true
		}
	}
	if missing {
		if err := s.save(); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// newUUID is a random (version 4) UUID, the form LCARdS's device ids take.
func newUUID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand doesn't fail on supported platforms
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b)
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

func (s *Store) index() {
	s.byHash, s.byToken = map[string]int{}, map[string]int{}
	for i, d := range s.devices {
		s.byHash[d.Hash] = i
		s.byToken[d.tokenHash()] = i
		if d.Next != "" {
			s.byToken[d.Next] = i
		}
	}
}

// save writes the devices to the store file, replacing it whole. Called with
// s.mu held.
func (s *Store) save() error {
	data, err := json.MarshalIndent(struct {
		Devices []Device `json:"devices"`
	}{s.devices}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".devices-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), s.path)
}

// Hash is the hex SHA-256 of a token: what the store keeps. Tokens are 256
// random bits, so a fast hash is enough.
func Hash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func random(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand doesn't fail on supported platforms
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// Device returns the device a token belongs to.
func (s *Store) Device(token string) (Device, bool) {
	if token == "" {
		return Device{}, false
	}
	h := Hash(token)
	s.mu.Lock()
	defer s.mu.Unlock()
	i, ok := s.byToken[h]
	if !ok {
		if x, ok := s.replaced[h]; ok && s.now().Before(x.until) {
			if j, ok := s.byHash[x.hash]; ok {
				return s.devices[j], true // a request sent before the swap
			}
		}
		return Device{}, false
	}
	if d := s.devices[i]; h == d.Next {
		s.confirm(i)
	}
	return s.devices[i], true
}

// Saw records a device's request.
func (s *Store) Saw(hash, addr, agent string) {
	s.mu.Lock()
	s.seen[hash] = Seen{At: s.now(), Addr: addr, Agent: agent}
	s.mu.Unlock()
}

// Reissue reports whether a device's cookie is due to be set again: once a
// day, so a browser that caps cookie lifetimes (Chrome: 400 days) keeps it
// for as long as the console is in use.
func (s *Store) Reissue(hash string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if t, ok := s.issued[hash]; ok && s.now().Sub(t) < 24*time.Hour {
		return false
	}
	s.issued[hash] = s.now()
	return true
}

// Track ties a request's context to its device: revoking the device cancels
// it. The returned function releases it when the request ends.
func (s *Store) Track(ctx context.Context, hash string) (context.Context, func()) {
	ctx, cancel := context.WithCancel(ctx)
	key := &cancel
	s.mu.Lock()
	if s.live[hash] == nil {
		s.live[hash] = map[*context.CancelFunc]struct{}{}
	}
	s.live[hash][key] = struct{}{}
	s.mu.Unlock()
	return ctx, func() {
		s.mu.Lock()
		delete(s.live[hash], key)
		if len(s.live[hash]) == 0 {
			delete(s.live, hash)
		}
		s.mu.Unlock()
		cancel()
	}
}

// Ask returns the waiting request with the given id, or starts one (with a
// new id) when there is none. A console keeps its id in a cookie, so it keeps
// its code while it waits. A new request from an address with MaxPerAddr
// waiting replaces its oldest; when all MaxRequests are taken, the oldest
// goes if it is older than KeepRequest, and otherwise Ask returns ErrFull.
func (s *Store) Ask(id, addr, agent string) (string, Request, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expire()
	if r, ok := s.requests[id]; ok {
		return id, *r, nil
	}
	net := AddrNet(addr)
	mine, n := s.oldest(func(r *Request) bool { return AddrNet(r.Addr) == net })
	created := s.now()
	switch {
	case n >= MaxPerAddr:
		created = s.requests[mine].Created // the place keeps its age: asking again doesn't make it young
		delete(s.requests, mine)
	case len(s.requests) >= MaxRequests:
		oldest, _ := s.oldest(func(*Request) bool { return true })
		if s.now().Sub(s.requests[oldest].Created) < KeepRequest {
			return "", Request{}, ErrFull
		}
		delete(s.requests, oldest)
	}
	id = random(16)
	r := &Request{Code: s.newCode(), Created: created, Addr: addr, Agent: agent}
	s.requests[id] = r
	return id, *r, nil
}

// oldest is the id of the oldest request that match accepts, and how many
// it accepts. Called with s.mu held.
func (s *Store) oldest(match func(*Request) bool) (id string, n int) {
	for k, r := range s.requests {
		if !match(r) {
			continue
		}
		n++
		if id == "" || r.Created.Before(s.requests[id].Created) {
			id = k
		}
	}
	return id, n
}

// AddrNet is the network an address counts as for MaxPerAddr: an IPv4
// address itself, an IPv6 address's /64 (one device can take many of
// its addresses).
func AddrNet(addr string) string {
	ip, err := netip.ParseAddr(addr)
	if err != nil {
		return addr
	}
	ip = ip.Unmap()
	if ip.Is4() {
		return ip.String()
	}
	p, _ := ip.Prefix(64)
	return p.String()
}

// newCode is a code no waiting console shows. Called with s.mu held.
func (s *Store) newCode() string {
	for {
		b := make([]byte, CodeLength)
		if _, err := rand.Read(b); err != nil {
			panic(err)
		}
		for i := range b {
			b[i] = CodeAlphabet[int(b[i])%len(CodeAlphabet)]
		}
		code := string(b)
		taken := false
		for _, r := range s.requests {
			taken = taken || r.Code == code
		}
		if !taken {
			return code
		}
	}
}

// expire drops requests older than RequestTTL. Called with s.mu held.
func (s *Store) expire() {
	for id, r := range s.requests {
		if s.now().Sub(r.Created) > RequestTTL {
			delete(s.requests, id)
		}
	}
}

// Requests are the consoles waiting, newest first.
func (s *Store) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expire()
	var out []Request
	for _, r := range s.requests {
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Created.After(out[j].Created) })
	return out
}

// NormalCode is a code as typed: upper case, without spaces or dashes.
func NormalCode(code string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == ' ' || r == '-':
			return -1
		case r >= 'a' && r <= 'z':
			return r - 'a' + 'A'
		}
		return r
	}, code)
}

// CleanName is a device name as kept: trimmed, without control characters,
// at most 40 characters.
func CleanName(name string) string {
	name = strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f {
			return -1
		}
		return r
	}, strings.TrimSpace(name))
	if r := []rune(name); len(r) > maxName {
		name = string(r[:maxName])
	}
	return name
}

// Approve pairs the console showing code under name, for site, standing
// for the Home Assistant user user (named userName; "": none): it gets a
// new token, whose hash the store keeps, and collects the token with its
// next request.
func (s *Store) Approve(code, name, site, user, userName string) error {
	code, name = NormalCode(code), CleanName(name)
	if name == "" {
		return errors.New("give the console a name")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expire()
	var r *Request
	for _, x := range s.requests {
		if x.Code == code && !x.Approved() {
			r = x
		}
	}
	if r == nil {
		return ErrNoCode
	}
	for _, d := range s.devices {
		if strings.EqualFold(d.Name, name) {
			return fmt.Errorf("a console is already called %q", d.Name)
		}
	}
	token := random(32)
	s.devices = append(s.devices, Device{Name: name, Hash: Hash(token), Created: s.now().UTC(), Site: site,
		LCARdSID: newUUID(), User: user, UserName: userName})
	if err := s.save(); err != nil {
		s.devices = s.devices[:len(s.devices)-1]
		return fmt.Errorf("save the devices: %w", err)
	}
	s.index()
	r.name, r.token = name, token
	// Restart the wait, so the console has the whole time to collect it.
	r.Created = s.now()
	return nil
}

// Collect returns the token of an approved request, once, and forgets the
// request.
func (s *Store) Collect(id string) (token, name string, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expire()
	r, found := s.requests[id]
	if !found || !r.Approved() {
		return "", "", false
	}
	delete(s.requests, id)
	return r.token, r.name, true
}

// Devices are the paired consoles, by name, with when each was last seen.
func (s *Store) Devices() ([]Device, map[string]Seen) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := append([]Device(nil), s.devices...)
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	seen := map[string]Seen{}
	for _, d := range out {
		if x, ok := s.seen[d.Hash]; ok {
			seen[d.Hash] = x
		}
	}
	return out, seen
}

// Place records the site and page a device shows, if they changed. It
// reports whether they did.
func (s *Store) Place(hash, site, page string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i, ok := s.byHash[hash]
	if !ok {
		return false, errors.New("no such console")
	}
	d := s.devices[i]
	if d.Site == site && d.Page == page {
		return false, nil
	}
	old := d
	d.Site, d.Page = site, page
	s.devices[i] = d
	if err := s.save(); err != nil {
		s.devices[i] = old
		return false, fmt.Errorf("save the devices: %w", err)
	}
	return true, nil
}

// SetUser records the Home Assistant user a device stands for ("": none).
func (s *Store) SetUser(hash, user, userName string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i, ok := s.byHash[hash]
	if !ok {
		return errors.New("no such console")
	}
	old := s.devices[i]
	s.devices[i].User, s.devices[i].UserName = user, userName
	if user == "" {
		s.devices[i].UserName = ""
	}
	if err := s.save(); err != nil {
		s.devices[i] = old
		return fmt.Errorf("save the devices: %w", err)
	}
	return nil
}

// Lookup returns a device by its hash, as the store has it now.
func (s *Store) Lookup(hash string) (Device, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i, ok := s.byHash[hash]
	if !ok {
		return Device{}, false
	}
	return s.devices[i], true
}

// Revoke unpairs a device: its token stops working at once, and its open
// requests (the live update stream) end.
func (s *Store) Revoke(hash string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i, ok := s.byHash[hash]
	if !ok {
		return errors.New("no such console")
	}
	old := s.devices
	s.devices = append(old[:i:i], old[i+1:]...) // a copy: old stays whole
	if err := s.save(); err != nil {
		s.devices = old
		return fmt.Errorf("save the devices: %w", err)
	}
	s.index()
	for cancel := range s.live[hash] {
		(*cancel)()
	}
	delete(s.live, hash)
	delete(s.seen, hash)
	delete(s.issued, hash)
	for h, x := range s.replaced {
		if x.hash == hash {
			delete(s.replaced, h)
		}
	}
	return nil
}

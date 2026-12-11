package devices

import (
	"errors"
	"fmt"
	"time"
)

// Over plain HTTP anyone on the network can copy a console's cookie, and
// the token in it would let them in for as long as the console stays
// paired. So the server swaps the token for a new one each day the console
// is used (Swap). The old token keeps working until the console uses the
// new one, so a lost answer never locks it out, and for SwapGrace after,
// for requests already on their way. From then on it is refused: a copy
// made before the swap stops working, and whoever uses it is logged
// (Replaced). If the copier's request gets the new token first, the
// console's own token is the one refused, and it shows a code instead of
// its page: either way, someone notices.

// SwapGrace is how long a swapped-out token is still accepted once its
// console has used the new one.
const SwapGrace = 2 * time.Minute

// keepReplaced is how long the store remembers swapped-out tokens, to tell
// a copied cookie (Replaced) from an unknown one.
const keepReplaced = 30 * 24 * time.Hour

// replaced is a swapped-out token: its console, and until when it is still
// accepted.
type replaced struct {
	hash  string // the console's id (Device.Hash)
	until time.Time
}

// Swap gives a device a new token, to be sent in its cookie. The token it
// has keeps working until it uses the new one (Device). A device that
// hasn't used the last one it was sent gets another instead.
func (s *Store) Swap(hash string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i, ok := s.byHash[hash]
	if !ok {
		return "", errors.New("no such console")
	}
	token := random(32)
	old := s.devices[i]
	s.devices[i].Next = Hash(token)
	if err := s.save(); err != nil {
		s.devices[i] = old
		return "", fmt.Errorf("save the devices: %w", err)
	}
	s.index()
	return token, nil
}

// confirm makes device i's sent token its token, as it has just used it,
// and starts the old one's grace. Called with s.mu held.
func (s *Store) confirm(i int) {
	d := s.devices[i]
	now := s.now()
	for h, x := range s.replaced {
		if now.Sub(x.until) > keepReplaced {
			delete(s.replaced, h)
		}
	}
	s.replaced[d.tokenHash()] = replaced{hash: d.Hash, until: now.Add(SwapGrace)}
	s.devices[i].Token, s.devices[i].Next = d.Next, ""
	if err := s.save(); err != nil {
		// The file keeps Next, which still lets the console in after a
		// restart; the swap completes again then.
		s.devices[i] = d
		delete(s.replaced, d.tokenHash())
		return
	}
	s.index()
}

// Replaced reports whether token is one a console was swapped away from,
// past its grace: a copy of the console's cookie, or the console's own if a
// copy got the new token first. It names the console.
func (s *Store) Replaced(token string) (string, bool) {
	if token == "" {
		return "", false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	x, ok := s.replaced[Hash(token)]
	if !ok || s.now().Before(x.until) {
		return "", false
	}
	i, ok := s.byHash[x.hash]
	if !ok {
		return "", false
	}
	return s.devices[i].Name, true
}

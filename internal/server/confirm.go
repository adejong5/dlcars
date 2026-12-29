package server

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/adejong5/dlcars/internal/site"
)

// confirmView is the question a press of a control with a confirmation
// asks (the confirm fragment), over the page: Question, and two buttons,
// Answer, which posts the press again to URL with ?confirm= the key of
// the call it names (callKey) and puts the button it answers with in
// Target, the pressed button's slot, and Cancel.
type confirmView struct {
	Question, Answer string
	URL, Target      string
}

// newConfirm is the question pressing c, the look n of it, asks before it
// makes call. The texts are in normal case: the stylesheet draws them in
// capitals.
func newConfirm(r *http.Request, c site.Control, call site.Call, n int) *confirmView {
	answer := strings.TrimSpace(actionVerb(call.Service) + " " + c.Label)
	q := c.Confirm.Text
	if q == "" {
		q = answer + "?"
	}
	v := r.URL.Query()
	v.Set("confirm", callKey(call))
	prefix := "ctl-"
	switch v.Get("s") {
	case "pill":
		prefix = "pill-"
	case "side":
		prefix = "side-"
	}
	return &confirmView{
		Question: q,
		Answer:   answer,
		URL:      "_/action/" + c.ID + "?" + v.Encode(),
		Target:   fmt.Sprintf(`[sse-swap="%s%s-%d"]`, prefix, c.ID, n),
	}
}

// actionVerbs are the words for the services a press most often calls.
var actionVerbs = map[string]string{
	"turn_on": "Turn On", "turn_off": "Turn Off", "toggle": "Toggle",
	"lock": "Lock", "unlock": "Unlock", "press": "Press",
	"open_cover": "Open", "close_cover": "Close", "stop_cover": "Stop",
	"open_valve": "Open", "close_valve": "Close",
}

// actionVerb says what calling service does, for a confirmation's
// button: Unlock, Turn Off; another service is its name in words
// (set_temperature: Set Temperature).
func actionVerb(service string) string {
	if v, ok := actionVerbs[service]; ok {
		return v
	}
	words := strings.Fields(strings.ReplaceAll(service, "_", " "))
	for i, w := range words {
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	return strings.Join(words, " ")
}

// consoleUser is the Home Assistant user the paired console making r
// stands for; "" for none, or a browser that isn't a paired console.
func (s *Server) consoleUser(r *http.Request) string {
	d, ok := s.console(r)
	if !ok {
		return ""
	}
	return d.User
}

// callKey names a call, its domain, service, data and target, for a
// confirmation's answer: the press is made only while the call it would
// make has the key the question named, so a state or template that
// changed while the question was open (a door locked from elsewhere,
// which turns LOCK into UNLOCK) asks again instead of acting. It's keyed
// with a secret of the process's, so the address doesn't give away the
// call's data, such as a lock's code.
func callKey(c site.Call) string {
	b, _ := json.Marshal(struct {
		Domain, Service string
		Data, Target    map[string]any
	}{c.Domain, c.Service, c.Data, c.Target}) // maps marshal in key order
	h := hmac.New(sha256.New, callSecret[:])
	h.Write(b)
	return base64.RawURLEncoding.EncodeToString(h.Sum(nil)[:16])
}

var callSecret = func() (k [32]byte) {
	_, _ = rand.Read(k[:]) // never fails (crypto/rand)
	return k
}()

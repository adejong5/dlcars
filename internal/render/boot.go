package render

import (
	"crypto/rand"
	"encoding/hex"
)

// bootID names this run of the server: random, made at start.
var bootID = func() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand does not fail on supported systems
	}
	return hex.EncodeToString(b)
}()

// BootID names this run of the server. A page opens its live stream with
// it, so the stream can tell a page from another run (before an update or
// a restart), which must load again.
func BootID() string { return bootID }

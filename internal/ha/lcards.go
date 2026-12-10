package ha

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// LCARdS's integration, as the server uses it (ADR 0021): the lcards_event
// its actions fire when they are aimed at some devices or users, the
// device records its targeting resolves names with, and Home Assistant's
// users, whom an action can aim at.

// LCARdSEvent is an lcards_event: an action for the browsers it targets
// (all of them when both lists are empty). The integration has resolved
// device and user names to ids by the time it fires.
type LCARdSEvent struct {
	Action    string   `json:"action"`
	Mode      string   `json:"mode"`
	DeviceIDs []string `json:"target_device_ids"`
	UserIDs   []string `json:"target_user_ids"`
}

// Targets reports whether the event is for a browser that is device
// deviceID, signed in as user (""): either list matching, or neither
// given, as LCARdS's browsers decide.
func (e LCARdSEvent) Targets(deviceID, user string) bool {
	if len(e.DeviceIDs) == 0 && len(e.UserIDs) == 0 {
		return true
	}
	return (deviceID != "" && contains(e.DeviceIDs, deviceID)) || (user != "" && contains(e.UserIDs, user))
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// User is a Home Assistant user.
type User struct {
	ID   string
	Name string
}

// LCARdS is implemented by sources that reach LCARdS's integration.
type LCARdS interface {
	// OnLCARdSEvent has f called with each lcards_event; set it before Run.
	// f must not block.
	OnLCARdSEvent(f func(LCARdSEvent))
	// RegisterDevice writes data (display_name, last_seen, user_agent) to
	// device id's record in LCARdS's storage, as a browser running LCARdS
	// registers itself.
	RegisterDevice(ctx context.Context, id string, data map[string]any) error
	// ForgetDevice removes device id's record (it needs an admin token).
	ForgetDevice(ctx context.Context, id string) error
	// Users are Home Assistant's people: its active users that are not the
	// system's own, by name (it needs an admin token).
	Users(ctx context.Context) ([]User, error)
	// Storage is a key's value in LCARdS's storage (null when it has
	// none): a global setting such as sound_overrides, or a record,
	// _device_<id> or _user_<id> (the latter needs an admin token).
	Storage(ctx context.Context, key string) (json.RawMessage, error)
	// Sound is one of the sound files Home Assistant serves to browsers
	// (LCARdS's, /lcards/sounds/..., or the user's, /local/...): its bytes
	// and content type.
	Sound(ctx context.Context, path string) ([]byte, string, error)
}

// SoundPath reports whether path, decoded, is one a source fetches with
// Sound: a sound file of LCARdS's or under /local/, without a way out of
// it. A decoded path has no % left: one there was encoded twice, which
// could carry a way out past this check.
func SoundPath(path string) bool {
	if !strings.HasPrefix(path, "/lcards/sounds/") && !strings.HasPrefix(path, "/local/") {
		return false
	}
	if strings.Contains(path, "..") || strings.Contains(path, "//") || strings.ContainsAny(path, "?#\\%") {
		return false
	}
	switch strings.ToLower(path[strings.LastIndexByte(path, '.')+1:]) {
	case "mp3", "ogg", "wav", "m4a":
		return true
	}
	return false
}

// SoundURL reports whether a sound LCARdS's settings name, a URL path as a
// browser would request it (/local/red%20alert.mp3), is a SoundPath once
// decoded.
func SoundURL(u string) bool {
	path, err := url.PathUnescape(u)
	return err == nil && SoundPath(path)
}

// The live client: lcards_event is subscribed to on every connect.

func (c *LiveClient) OnLCARdSEvent(f func(LCARdSEvent)) { c.onLCARdS = f }

func (c *LiveClient) RegisterDevice(ctx context.Context, id string, data map[string]any) error {
	_, err := c.request(ctx, map[string]any{"type": "lcards/storage/device/set", "device_id": id, "data": data})
	return err
}

func (c *LiveClient) ForgetDevice(ctx context.Context, id string) error {
	_, err := c.request(ctx, map[string]any{"type": "lcards/storage/devices/clear", "device_id": id})
	return err
}

func (c *LiveClient) Storage(ctx context.Context, key string) (json.RawMessage, error) {
	raw, err := c.request(ctx, map[string]any{"type": "lcards/storage/get", "key": key})
	if err != nil {
		return nil, err
	}
	var res struct {
		Value json.RawMessage `json:"value"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, err
	}
	if len(res.Value) == 0 {
		return json.RawMessage("null"), nil
	}
	return res.Value, nil
}

// Sound fetches a file from Home Assistant's web server, at HTTPBase.
func (c *LiveClient) Sound(ctx context.Context, path string) ([]byte, string, error) {
	if !SoundPath(path) {
		return nil, "", fmt.Errorf("not a sound file: %s", path)
	}
	if c.HTTPBase == "" {
		return nil, "", errors.New("Home Assistant's web address isn't known")
	}
	u, err := url.Parse(c.HTTPBase)
	if err != nil {
		return nil, "", err
	}
	u.Path, u.RawPath = path, "" // escaped as it is sent: Home Assistant gets the path checked
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, "", err
	}
	resp, err := soundClient.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("%s: %s", path, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxSound+1))
	if err != nil {
		return nil, "", err
	}
	if len(data) > maxSound {
		return nil, "", fmt.Errorf("%s: larger than %d MiB", path, maxSound>>20)
	}
	return data, resp.Header.Get("Content-Type"), nil
}

// maxSound is the largest sound file passed on to consoles.
const maxSound = 4 << 20

// soundClient fetches sound files, verifying Home Assistant's certificate
// over HTTPS as the WebSocket connection does.
var soundClient = &http.Client{Timeout: 15 * time.Second}

func (c *LiveClient) Users(ctx context.Context) ([]User, error) {
	raw, err := c.request(ctx, map[string]any{"type": "config/auth/list"})
	if err != nil {
		return nil, err
	}
	return decodeUsers(raw)
}

// decodeUsers reads config/auth/list's answer.
func decodeUsers(raw json.RawMessage) ([]User, error) {
	var list []struct {
		ID              string `json:"id"`
		Name            string `json:"name"`
		IsActive        bool   `json:"is_active"`
		SystemGenerated bool   `json:"system_generated"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, err
	}
	var out []User
	for _, u := range list {
		if u.IsActive && !u.SystemGenerated && u.ID != "" {
			out = append(out, User{ID: u.ID, Name: u.Name})
		}
	}
	sortUsers(out)
	return out, nil
}

func sortUsers(us []User) {
	sort.Slice(us, func(i, j int) bool { return strings.ToLower(us[i].Name) < strings.ToLower(us[j].Name) })
}

package ha

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

// fakeHA answers the handshake and the four read commands like Home
// Assistant; registryOK=false makes the registry commands fail.
func fakeHA(t *testing.T, token string, registryOK bool) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close(websocket.StatusNormalClosure, "")
		ctx := r.Context()
		wsjson.Write(ctx, c, map[string]any{"type": "auth_required"})
		var auth map[string]any
		wsjson.Read(ctx, c, &auth)
		if auth["access_token"] != token {
			wsjson.Write(ctx, c, map[string]any{"type": "auth_invalid"})
			return
		}
		wsjson.Write(ctx, c, map[string]any{"type": "auth_ok"})
		results := map[string]string{
			"get_states":                  `[{"entity_id":"light.hall","state":"on","attributes":{"friendly_name":"Hall"}},{"entity_id":"sensor.temp","state":"21.5","attributes":{}}]`,
			"config/entity_registry/list": `[{"entity_id":"light.hall","area_id":"","device_id":"d1"},{"entity_id":"sensor.temp","area_id":"garage","device_id":""}]`,
			"config/device_registry/list": `[{"id":"d1","area_id":"hallway"}]`,
			"config/area_registry/list":   `[{"area_id":"hallway","name":"Hallway"},{"area_id":"garage","name":"Garage"}]`,
		}
		for {
			var cmd struct {
				ID   int    `json:"id"`
				Type string `json:"type"`
			}
			if wsjson.Read(ctx, c, &cmd) != nil {
				return
			}
			if !registryOK && strings.HasPrefix(cmd.Type, "config/") {
				wsjson.Write(ctx, c, map[string]any{"id": cmd.ID, "type": "result", "success": false, "error": map[string]string{"code": "unauthorized", "message": "Unauthorized"}})
				continue
			}
			wsjson.Write(ctx, c, map[string]any{"id": cmd.ID, "type": "result", "success": true, "result": json.RawMessage(results[cmd.Type])})
		}
	}))
	t.Cleanup(srv.Close)
	return "ws" + strings.TrimPrefix(srv.URL, "http")
}

func TestFetch(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	snap, err := Fetch(ctx, fakeHA(t, "tok", true), "tok", true)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.States) != 2 || snap.AreasErr != nil {
		t.Fatalf("snapshot: %+v", snap)
	}
	// area from the device (light) and from the entity itself (sensor)
	if snap.Areas["light.hall"] != "Hallway" || snap.Areas["sensor.temp"] != "Garage" {
		t.Fatalf("areas: %v", snap.Areas)
	}
}

func TestFetchWithoutRegistryAccess(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	snap, err := Fetch(ctx, fakeHA(t, "tok", false), "tok", true)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.States) != 2 || snap.AreasErr == nil || snap.Areas != nil {
		t.Fatalf("states should still load, areas reported missing: %+v", snap)
	}
}

func TestFetchBadToken(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := Fetch(ctx, fakeHA(t, "tok", true), "wrong", false); err != errAuthInvalid {
		t.Fatalf("err = %v, want auth_invalid", err)
	}
}

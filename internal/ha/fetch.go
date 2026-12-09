package ha

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

// Snapshot is a one-off read of Home Assistant: every state, and (when asked
// for and permitted) each entity's area name.
type Snapshot struct {
	States   []State
	Areas    map[string]string // entity_id → area name; nil if not fetched
	AreasErr error             // why areas are missing, if they are
}

// Fetch connects, authenticates, reads every state (and with areas, the
// entity, device and area registries) and disconnects. It is the read path for
// the command-line tools; the server keeps a LiveClient instead.
func Fetch(ctx context.Context, url, token string, areas bool) (*Snapshot, error) {
	conn, _, err := websocket.Dial(ctx, url, nil)
	if err != nil {
		return nil, fmt.Errorf("connect to %s: %w", url, err)
	}
	defer conn.Close(websocket.StatusNormalClosure, "")
	conn.SetReadLimit(64 << 20)
	if err := authenticate(ctx, conn, token); err != nil {
		return nil, err
	}

	cmds := map[int]string{1: "get_states"}
	if areas {
		cmds[2] = "config/entity_registry/list"
		cmds[3] = "config/device_registry/list"
		cmds[4] = "config/area_registry/list"
	}
	for id := 1; id <= len(cmds); id++ {
		if err := wsjson.Write(ctx, conn, cmdMsg{ID: id, Type: cmds[id]}); err != nil {
			return nil, err
		}
	}
	results := map[int]json.RawMessage{}
	var failed error
	for len(results) < len(cmds) {
		var m wsMsg
		if err := wsjson.Read(ctx, conn, &m); err != nil {
			return nil, err
		}
		if m.Type != "result" || cmds[m.ID] == "" {
			continue
		}
		if m.Success != nil && !*m.Success {
			if m.ID == 1 {
				return nil, fmt.Errorf("ha: get_states failed: %s", errText(m.Error))
			}
			failed = fmt.Errorf("ha: %s failed: %s", cmds[m.ID], errText(m.Error))
		}
		results[m.ID] = m.Result
	}

	snap := &Snapshot{}
	if err := json.Unmarshal(results[1], &snap.States); err != nil {
		return nil, fmt.Errorf("ha: decode states: %w", err)
	}
	if !areas {
		return snap, nil
	}
	if failed != nil {
		snap.AreasErr = failed
		return snap, nil
	}
	snap.Areas, snap.AreasErr = entityAreas(results[2], results[3], results[4])
	return snap, nil
}

// entityAreas resolves each entity's area: its own, else its device's.
func entityAreas(entReg, devReg, areaReg json.RawMessage) (map[string]string, error) {
	var ents []struct {
		EntityID string `json:"entity_id"`
		AreaID   string `json:"area_id"`
		DeviceID string `json:"device_id"`
	}
	var devs []struct {
		ID     string `json:"id"`
		AreaID string `json:"area_id"`
	}
	var areas []struct {
		AreaID string `json:"area_id"`
		Name   string `json:"name"`
	}
	for _, d := range []struct {
		raw json.RawMessage
		v   any
	}{{entReg, &ents}, {devReg, &devs}, {areaReg, &areas}} {
		if err := json.Unmarshal(d.raw, d.v); err != nil {
			return nil, fmt.Errorf("ha: decode registry: %w", err)
		}
	}
	areaName := map[string]string{}
	for _, a := range areas {
		areaName[a.AreaID] = a.Name
	}
	devArea := map[string]string{}
	for _, d := range devs {
		devArea[d.ID] = d.AreaID
	}
	out := map[string]string{}
	for _, e := range ents {
		id := e.AreaID
		if id == "" {
			id = devArea[e.DeviceID]
		}
		if name := areaName[id]; name != "" {
			out[e.EntityID] = name
		}
	}
	return out, nil
}

package ha

import "testing"

func TestMockCallServiceOnOffToggle(t *testing.T) {
	m := NewMock()
	tgt := map[string]any{"entity_id": "switch.test"}

	if err := m.CallService("switch", "turn_on", nil, tgt); err != nil {
		t.Fatal(err)
	}
	if st, _ := m.State("switch.test"); st.State != "on" {
		t.Fatalf("turn_on => %q, want on", st.State)
	}

	if err := m.CallService("switch", "turn_off", nil, tgt); err != nil {
		t.Fatal(err)
	}
	if st, _ := m.State("switch.test"); st.State != "off" {
		t.Fatalf("turn_off => %q, want off", st.State)
	}

	_ = m.CallService("switch", "toggle", nil, tgt)
	if st, _ := m.State("switch.test"); st.State != "on" {
		t.Fatalf("toggle => %q, want on", st.State)
	}
}

func TestTargetEntities(t *testing.T) {
	if got := targetEntities(map[string]any{"entity_id": "switch.a"}); len(got) != 1 || got[0] != "switch.a" {
		t.Fatalf("string target: %v", got)
	}
	if got := targetEntities(map[string]any{"entity_id": []any{"switch.a", "switch.b"}}); len(got) != 2 {
		t.Fatalf("list target: %v", got)
	}
	if got := targetEntities(nil); got != nil {
		t.Fatalf("nil target: %v", got)
	}
	if got := targetEntities(map[string]any{}); got != nil {
		t.Fatalf("missing entity_id: %v", got)
	}
}

// The services a slider sets a value with change the mock's attributes, or
// an input_number's state.
func TestMockCallServiceSetValue(t *testing.T) {
	m := NewMock()
	_ = m.CallService("light", "turn_on", map[string]any{"brightness": 51}, map[string]any{"entity_id": "light.bridge"})
	if st, _ := m.State("light.bridge"); st.State != "on" || st.Attributes["brightness"] != 51 {
		t.Errorf("brightness: %+v", st)
	}
	_ = m.CallService("light", "turn_off", nil, map[string]any{"entity_id": "light.bridge"})
	if st, _ := m.State("light.bridge"); st.State != "off" || st.Attributes["brightness"] != nil {
		t.Errorf("light off: %+v", st)
	}
	_ = m.CallService("light", "turn_on", nil, map[string]any{"entity_id": "light.bridge"})
	if st, _ := m.State("light.bridge"); st.State != "on" || st.Attributes["brightness"] != 255.0 {
		t.Errorf("light on: %+v", st)
	}
	_ = m.CallService("cover", "set_cover_position", map[string]any{"position": 30}, map[string]any{"entity_id": "cover.door"})
	if st, _ := m.State("cover.door"); st.Attributes["current_position"] != 30 || st.State != "open" {
		t.Errorf("position: %+v", st)
	}
	_ = m.CallService("valve", "set_valve_position", map[string]any{"position": 40}, map[string]any{"entity_id": "valve.main"})
	if st, _ := m.State("valve.main"); st.Attributes["current_valve_position"] != 40 {
		t.Errorf("valve: %+v", st)
	}
	_ = m.CallService("input_number", "set_value", map[string]any{"value": 7.5}, map[string]any{"entity_id": "input_number.warp"})
	if st, _ := m.State("input_number.warp"); st.State != "7.5" {
		t.Errorf("set_value: %+v", st)
	}
}

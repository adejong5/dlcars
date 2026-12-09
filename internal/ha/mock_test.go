package ha

import (
	"strconv"
	"testing"
)

func TestMockLazySeedNumeric(t *testing.T) {
	m := NewMock()
	st, ok := m.State("sensor.cpu")
	if !ok {
		t.Fatal("mock should fabricate unknown entity")
	}
	if st.EntityID != "sensor.cpu" {
		t.Fatalf("entity id %q", st.EntityID)
	}
	if _, err := strconv.ParseFloat(st.State, 64); err != nil {
		t.Fatalf("sensor seed %q not numeric", st.State)
	}
	if len(m.All()) != 1 {
		t.Fatalf("seeded entity should appear in All(); got %d", len(m.All()))
	}
	// a second read is stable (not reseeded)
	if st2, _ := m.State("sensor.cpu"); st2.State != st.State {
		t.Fatalf("entity was reseeded: %q != %q", st2.State, st.State)
	}
}

func TestMockBinarySeedIsOnOff(t *testing.T) {
	m := NewMock()
	for i := 0; i < 50; i++ {
		st, _ := m.State("binary_sensor.motion_" + strconv.Itoa(i))
		if st.State != "on" && st.State != "off" {
			t.Fatalf("binary seed %q not on/off", st.State)
		}
	}
}

func TestMockDriftValue(t *testing.T) {
	// numeric stays numeric and within a sane band of the base (+/-5% per step)
	for i := 0; i < 1000; i++ {
		got := mockDriftValue("sensor.x", "100", [2]float64{}, false)
		f, err := strconv.ParseFloat(got, 64)
		if err != nil {
			t.Fatalf("drift produced non-numeric %q", got)
		}
		if f < 90 || f > 110 {
			t.Fatalf("drift %v outside a plausible band of 100", f)
		}
	}
	// binary stays on/off
	for i := 0; i < 1000; i++ {
		if got := mockDriftValue("binary_sensor.x", "on", [2]float64{}, false); got != "on" && got != "off" {
			t.Fatalf("binary drift %q not on/off", got)
		}
	}
	// non-numeric, non-binary passes through unchanged
	if got := mockDriftValue("sensor.text", "idle", [2]float64{}, false); got != "idle" {
		t.Fatalf("non-numeric drift changed value: %q", got)
	}
}

// TestMockRange: a hinted entity seeds and drifts inside its range, and a
// value already outside is reseeded into it.
func TestMockRange(t *testing.T) {
	m := NewMock()
	st, _ := m.State("sensor.uplink") // seeded before the hint: 2..9999
	_ = st
	m.HintRange("sensor.uplink", 0, 500)
	for i := 0; i < 200; i++ {
		got, _ := m.State("sensor.uplink")
		f, err := strconv.ParseFloat(got.State, 64)
		if err != nil || f < 0 || f > 500 {
			t.Fatalf("value %q outside 0..500", got.State)
		}
		m.tick()
	}
	for i := 0; i < 1000; i++ {
		got := mockDriftValue("sensor.t", "89.9", [2]float64{50, 90}, true)
		if f, _ := strconv.ParseFloat(got, 64); f < 50 || f > 90 {
			t.Fatalf("ranged drift %q escaped 50..90", got)
		}
	}
}

func TestMockDomainStates(t *testing.T) {
	m := NewMock()
	if st, _ := m.State("lock.door"); st.State != "locked" && st.State != "unlocked" {
		t.Fatalf("lock seeded %q", st.State)
	}
	if st, _ := m.State("light.porch"); st.State != "on" && st.State != "off" {
		t.Fatalf("light seeded %q", st.State)
	}
}

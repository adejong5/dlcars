package server

import (
	"strconv"
	"testing"
	"time"

	"github.com/adejong5/dlcars/internal/echarts"
)

// A long history keeps each stretch's lowest and highest reading in order,
// and every reading that breaks the line; a short one is kept whole.
func TestThinRows(t *testing.T) {
	start := time.Unix(1_000_000, 0)
	end := start.Add(100 * time.Second)
	var rows []echarts.Row
	for i := 0; i < 100; i++ {
		v := strconv.Itoa(i % 10)
		switch i {
		case 15:
			v = "99" // a spike
		case 42:
			v = "unavailable"
		}
		rows = append(rows, echarts.Row{S: v, LU: float64(start.Unix() + int64(i))})
	}
	if got := thinRows(rows, start, end, 50); len(got) != 100 {
		t.Errorf("short history thinned to %d", len(got))
	}
	got := thinRows(rows, start, end, 10)
	want := []string{"0", "9", "0", "99", "0", "9", "0", "9", "0", "1", "unavailable", "3", "9", "0", "9", "0", "9", "0", "9", "0", "9", "0", "9"}
	var s []string
	for i, r := range got {
		s = append(s, r.S)
		if i > 0 && r.LU <= got[i-1].LU {
			t.Errorf("out of order at %d", i)
		}
	}
	if len(s) != len(want) {
		t.Fatalf("got %v\nwant %v", s, want)
	}
	for i := range s {
		if s[i] != want[i] {
			t.Fatalf("got %v\nwant %v", s, want)
		}
	}
}

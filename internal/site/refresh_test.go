package site

import (
	"strings"
	"testing"
	"time"
)

// A chart's or slider's refresh is a duration more than nothing, or a
// template read at each drawing.
func TestRefresh(t *testing.T) {
	st := mustParse(t, `
pages:
  - path: a
    title: A
    columns:
      - - { type: chart, refresh: 0.5s, sources: [{ entity: sensor.x }] }
        - { type: chart, refresh: "{states.input_text.r.state}", sources: [{ entity: sensor.x }] }
        - { type: slider, refresh: 2min, entity: light.bridge }
`)
	secs := st.Pages[0].Sections()[0]
	if secs[0].Refresh != 500*time.Millisecond || secs[2].Refresh != 2*time.Minute {
		t.Errorf("refresh %v, %v", secs[0].Refresh, secs[2].Refresh)
	}
	if _, ok := secs[1].Timing["refresh"]; !ok || secs[1].Refresh != 0 {
		t.Errorf("a template: %v, %v", secs[1].Timing, secs[1].Refresh)
	}
	if st.Structure != nil {
		t.Error("a refresh template is structural")
	}
	for _, bad := range []string{"0s", "soon", "-5s", "2d", "1mo"} {
		_, err := Parse("test.yaml", []byte(`
pages:
  - path: a
    title: A
    columns: [[{ type: chart, refresh: "`+bad+`", sources: [{ entity: sensor.x }] }]]
`))
		if err == nil || !strings.Contains(err.Error(), "test.yaml:5: refresh:") {
			t.Errorf("refresh %q: %v", bad, err)
		}
	}
	if Check(KindDuration, "30s") != nil || Check(KindDuration, "1d") != nil || Check(KindDuration, "0s") == nil || Check(KindDuration, "fast") == nil {
		t.Error("KindDuration's check")
	}
}

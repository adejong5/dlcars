package site

import (
	"slices"
	"strings"
	"testing"
)

// A tap_action's confirmation, as Home Assistant writes it: true, or a
// question and the users not asked; false, or none, acts at once.
func TestConfirmation(t *testing.T) {
	st, err := Parse("site.yaml", []byte(`
controls:
  door: { name: Front Door, entity: lock.front_door, tap_action: { action: toggle, confirmation: true } }
  garage:
    name: Garage
    entity: cover.garage_door
    tap_action:
      action: perform-action
      perform_action: cover.open_cover
      target: { entity_id: cover.garage_door }
      confirmation:
        text: Open the garage door?
        exemptions:
          - user: 0123456789abcdef0123456789abcdef
  off: { name: Off, entity: light.a, tap_action: { action: toggle, confirmation: false } }
  plain: { name: Plain, entity: light.a }
pages:
  - path: a
    title: A
    quick_actions: [door, garage, off, plain]
    columns:
      - - type: cells
          items: [{ entity: light.a }]
`))
	if err != nil {
		t.Fatal(err)
	}
	ctl := map[string]Control{}
	for _, c := range st.Controls {
		ctl[c.ID] = c
	}
	if c := ctl["door"].Confirm; c == nil || c.Text != "" || len(c.Exempt) != 0 {
		t.Errorf("door: %+v", c)
	}
	c := ctl["garage"].Confirm
	if c == nil || c.Text != "Open the garage door?" || !slices.Equal(c.Exempt, []string{"0123456789abcdef0123456789abcdef"}) {
		t.Fatalf("garage: %+v", c)
	}
	if !c.Exempts("0123456789abcdef0123456789abcdef") || c.Exempts("") || c.Exempts("someone") {
		t.Error("garage's exemptions")
	}
	if ctl["off"].Confirm != nil || ctl["plain"].Confirm != nil {
		t.Errorf("off or plain asks: %+v %+v", ctl["off"].Confirm, ctl["plain"].Confirm)
	}
}

// A page link asks nothing: a panel button's or a picture's tap_action
// takes no confirmation.
func TestConfirmationOnALink(t *testing.T) {
	for what, yaml := range map[string]string{
		"a panel button": `
panels:
  - buttons: [{ name: B, tap_action: { action: navigate, navigation_path: /a, confirmation: true } }]
pages:
  - path: a
    title: A
    columns: [[{ type: cells, items: [{ entity: light.a }] }]]
`,
		"a picture": `
pages:
  - path: a
    title: A
    columns: [[{ type: picture, image: /local/deck.png, tap_action: { action: navigate, navigation_path: /a, confirmation: true } }]]
`,
	} {
		_, err := Parse("site.yaml", []byte(yaml))
		if err == nil || !strings.Contains(err.Error(), "confirmation is for a control's action: "+what) {
			t.Errorf("%s: %v", what, err)
		}
	}
}

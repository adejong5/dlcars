package site

import (
	"strings"
	"testing"
)

// designWarns loads a site file and returns its warnings that cite rule.
func designWarns(t *testing.T, rule, src string) []string {
	t.Helper()
	st, err := Parse("t.yaml", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, w := range Format("t.yaml", "", st.Warnings) {
		if strings.HasSuffix(w, "(lcars-spec "+rule+")") {
			out = append(out, w)
		}
	}
	return out
}

func wantWarns(t *testing.T, got []string, want ...string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("warnings:\n  %s\nwant %d", strings.Join(got, "\n  "), len(want))
	}
	for i, w := range want {
		if !strings.Contains(got[i], w) {
			t.Errorf("warning %q, want it to contain %q", got[i], w)
		}
	}
}

const onePage = `
pages:
  - path: a
    title: A
    columns:
      - - type: cells
          items: [{ entity: light.a }]
`

// A press that is hard to undo or affects safety asks first: a lock, an
// alarm panel, a garage door or a gate; a light, a cover that is neither,
// or a control that asks, doesn't warn.
func TestWarnDangerousWithoutConfirmation(t *testing.T) {
	got := designWarns(t, "N2", `
controls:
  door: { name: Front Door, entity: lock.front_door }
  asks: { name: Back Door, entity: lock.back_door, tap_action: { action: toggle, confirmation: true } }
  alarm: { name: Alarm, entity: alarm_control_panel.house }
  disarm:
    name: Disarm
    entity: alarm_control_panel.house
    tap_action: { action: perform-action, perform_action: alarm_control_panel.alarm_disarm, target: { entity_id: alarm_control_panel.house } }
  arm:
    name: Arm
    entity: alarm_control_panel.house
    tap_action: { action: perform-action, perform_action: alarm_control_panel.alarm_arm_away, target: { entity_id: alarm_control_panel.house } }
  garage: { name: Garage, entity: cover.garage_door }
  gate:
    name: Gate
    entity: script.gate
    tap_action: { action: perform-action, perform_action: cover.open_cover, target: { entity_id: cover.front_gate } }
  blind: { name: Blind, entity: cover.gateway_blind }
  close:
    name: Close
    entity: cover.garage_door
    tap_action: { action: perform-action, perform_action: cover.close_cover, target: { entity_id: cover.garage_door } }
  lamp: { name: Lamp, entity: light.a }
  unlock:
    name: Unlock
    entity: lock.front_door
    tap_action: { action: perform-action, perform_action: lock.unlock, target: { entity_id: lock.front_door } }
`+onePage)
	wantWarns(t, got,
		`t.yaml:3: control "door" locks and unlocks lock.front_door without asking first: add confirmation: true to its tap_action (lcars-spec N2)`,
		`control "alarm" arms and disarms alarm_control_panel.house`,
		`control "disarm" calls alarm_control_panel.alarm_disarm`,
		`control "garage" opens and closes cover.garage_door`,
		`control "gate" calls cover.open_cover on cover.front_gate`,
		`control "unlock" calls lock.unlock`,
	)
}

// A control's own colors, each state's, have contrast of 4.5:1 when the
// site file fixes both; a theme's variable, or a color alone, isn't known.
func TestWarnControlContrast(t *testing.T) {
	got := designWarns(t, "C8", `
controls:
  dim: { name: Dim, entity: light.a, color: gray, text_color: black }
  fine: { name: Fine, entity: light.a, color: gold, text_color: black }
  states: { name: States, entity: light.a, color: { active: "#ffcc99", inactive: "#333" }, text_color: { active: black, inactive: "#444444" } }
  rgb: { name: Rgb, entity: light.a, color: "rgb(255, 255, 0)", text_color: white }
  theme: { name: Theme, entity: light.a, color: "var(--lcars-ui-primary)", text_color: black }
  alone: { name: Alone, entity: light.a, color: mars }
`+onePage)
	wantWarns(t, got,
		`control "dim": its text_color black on its color gray is 3.8:1 when on, and a control's text needs 4.5:1: white reads on it (lcars-spec C8)`,
		`control "states": its text_color #444444 on its color #333 is 1.2:1 when off`,
		`control "rgb": its text_color white on its color rgb(255, 255, 0) is 1.0:1 when on, and a control's text needs 4.5:1: black reads on it`,
	)
}

// A name written in capitals warns when it has a word of five letters or
// more; acronyms, codes and short names don't.
func TestWarnNamesInCapitals(t *testing.T) {
	got := designWarns(t, "X5", `
controls:
  clear: { name: ALL CLEAR, entity: light.a }
  hvac: { name: HVAC, entity: climate.a, short_name: ENGINEERING }
panels:
  - buttons:
      - { name: NCC-1701, tap_action: { action: navigate, navigation_path: /a } }
      - { name: STATUS }
pages:
  - path: a
    title: ENGINEERING
    columns:
      - - type: cells
          items:
            - { entity: sensor.wan, name: WAN 2 }
            - { entity: sensor.code, name: 47-0251 }
            - { entity: sensor.x, name: Reactor Core }
            - { entity: sensor.y, name: CORE TEMP }
            - { entity: sensor.z, name: WARP CORE }
`)
	wantWarns(t, got,
		`t.yaml:3: control "clear"'s name "ALL CLEAR" is written in capitals`,
		`the button name "STATUS"`,
		`the page title "ENGINEERING"`,
	)
}

// The site's title, a page's banner, a preset's name and states words, of
// an item, a preset, an entity button or a chart's source, warn as names
// do; codes and short words don't.
func TestWarnTitlesAndStatesInCapitals(t *testing.T) {
	got := designWarns(t, "X5", `
title: ENTERPRISE
presets:
  hatch: { name: HATCH STATUS, states: { "on": OPENED, "off": Shut } }
sidebar:
  - { entity: binary_sensor.door, states: { "on": OPEN, "off": SEALED } }
  - { entity: binary_sensor.hatch, states: { "on": Open, "off": Sealed } }
pages:
  - path: a
    title: Bridge
    banner: MAIN BRIDGE
    columns:
      - - type: cells
          items:
            - { entity: binary_sensor.hull, name: Hull, states: { "on": BREACH, "off": NOMINAL } }
            - { entity: binary_sensor.ok, name: Link, states: { "on": OK, "off": LOST } }
            - { entity: binary_sensor.code, name: Code, states: { "on": NCC-1701, "off": Nominal } }
        - type: chart
          chart_type: rangeBar
          sources:
            - { entity: binary_sensor.hull, states: { "on": ALERT, "off": Clear } }
`)
	wantWarns(t, got,
		`t.yaml:2: the site title "ENTERPRISE" is written in capitals`,
		`t.yaml:4: preset "hatch"'s name "HATCH STATUS"`,
		`t.yaml:4: the states word "OPENED"`,
		`t.yaml:6: the states word "SEALED"`,
		`t.yaml:11: the banner "MAIN BRIDGE"`,
		`t.yaml:15: the states word "NOMINAL"`,
		`t.yaml:15: the states word "BREACH"`,
		`t.yaml:21: the states word "ALERT"`,
	)
}

// mars, red or a level's variable on a section, a label or a page link
// warns; on a control or an item, which shows its state, or ice and gold,
// which are frame colors too, they don't.
func TestWarnStateColorAsDecoration(t *testing.T) {
	got := designWarns(t, "P3", `
controls:
  alarm: { name: Alarm, entity: switch.alarm, color: mars }
panels:
  - - { heading: Security, type: readouts, color: red, items: [{ entity: sensor.a, max: 10 }] }
sidebar:
  - { name: Bridge, color: mars, tap_action: { action: navigate, navigation_path: /a } }
  - { name: 47-0251, color: "var(--level-high)" }
  - { name: 12-0730, color: gold }
  - { control: alarm, color: red }
  - { entity: binary_sensor.door, color: { active: mars } }
pages:
  - path: a
    title: A
    columns:
      - - { heading: Systems, type: controls, color: mars, groups: [[alarm]] }
        - { heading: Lights, type: controls, color: gold, groups: [[alarm]] }
        - type: bars
          items: [{ entity: sensor.a, max: 10, color: mars }]
`)
	wantWarns(t, got,
		`t.yaml:5: section "Security" has color red, which tells a level or an alert, on what shows neither`,
		`t.yaml:7: a page link "Bridge" has color mars`,
		`t.yaml:8: a label "47-0251" has color var(--level-high)`,
		`t.yaml:16: section "Systems" has color mars`,
	)
}

// More than four quick actions warns.
func TestWarnManyQuickActions(t *testing.T) {
	ctls := `
controls:
  a: { name: A, entity: light.a }
  b: { name: B, entity: light.b }
  c: { name: C, entity: light.c }
  d: { name: D, entity: light.d }
  e: { name: E, entity: light.e }
`
	page := func(qa string) string {
		return ctls + `
pages:
  - path: p
    title: P
    quick_actions: ` + qa + `
    columns:
      - - type: cells
          items: [{ entity: light.a }]
`
	}
	wantWarns(t, designWarns(t, "I3", page("[a, b, c, d]")))
	wantWarns(t, designWarns(t, "I3", page("[a, b, c, d, e]")),
		`t.yaml:12: page "p" has 5 quick_actions: keep the one to four used most there, and the rest in a controls section (lcars-spec I3)`)
}

// In a sidebar or a sidebar panel, a page link beside a control warns; a
// label or an entity button between them, or two links, doesn't.
func TestWarnSidebarLinkBesideControl(t *testing.T) {
	got := designWarns(t, "Y4", `
controls:
  shields: { name: Shields, entity: switch.shields }
panels:
  - buttons:
      - { name: Bridge, tap_action: { action: navigate, navigation_path: /a } }
      - { name: Ops, tap_action: { action: navigate, navigation_path: /b } }
      - { control: shields }
      - { name: 47-0251 }
      - { name: Bridge, tap_action: { action: navigate, navigation_path: /a } }
sidebar:
  - { name: Bridge, tap_action: { action: navigate, navigation_path: /a } }
  - { name: 47-0251 }
  - { control: shields }
  - { entity: sensor.crew }
  - { name: Ops, tap_action: { action: navigate, navigation_path: /b } }
  - { control: shields }
pages:
  - path: a
    title: A
    columns:
      - - type: cells
          items: [{ entity: light.a }]
  - path: b
    title: B
    columns:
      - - type: cells
          items: [{ entity: light.a }]
`)
	wantWarns(t, got,
		`t.yaml:8: a page link and a control touch in the sidebar`,
		`t.yaml:17: a page link and a control touch in the sidebar`,
	)
}

package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/adejong5/dlcars/internal/config"
	"github.com/adejong5/dlcars/internal/ha"
)

// entityRow is one entity as entities prints it.
type entityRow struct {
	EntityID    string `json:"entity_id"`
	Name        string `json:"name,omitempty"`
	State       string `json:"state"`
	Unit        string `json:"unit,omitempty"`
	DeviceClass string `json:"device_class,omitempty"`
	Area        string `json:"area,omitempty"`
}

// entities lists Home Assistant's entities, optionally filtered, as a table or
// JSON. Exit status: 0 = listed, 2 = could not run.
func entities(cfg config.Config, args []string) int {
	fs := flag.NewFlagSet("entities", flag.ContinueOnError)
	asJSON := fs.Bool("json", false, "print JSON (one array of objects) instead of a table")
	domains := fs.String("domain", "", "only these domains, comma-separated (e.g. light,switch)")
	area := fs.String("area", "", "only entities in an area whose name contains this")
	fs.Usage = func() {
		fmt.Fprint(fs.Output(), "usage: dlcars entities [-json] [-domain d,…] [-area name] [search]\n\n"+
			"Lists Home Assistant's entities (needs HA_HOST and HA_TOKEN). search\n"+
			"matches any part of the entity id or name, ignoring case.\n\n")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if !haConfigured(cfg) {
		fmt.Fprintln(os.Stderr, "dlcars entities: set HA_HOST and HA_TOKEN (in .env or the environment)")
		return 2
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	snap, err := ha.Fetch(ctx, haURL(cfg), cfg.HAToken, true)
	if err != nil {
		fmt.Fprintf(os.Stderr, "dlcars entities: %v\n", err)
		return 2
	}
	if snap.AreasErr != nil {
		fmt.Fprintf(os.Stderr, "dlcars entities: areas not available: %v\n", snap.AreasErr)
	}

	want := map[string]bool{}
	for _, d := range strings.Split(*domains, ",") {
		if d = strings.TrimSpace(d); d != "" {
			want[d] = true
		}
	}
	search := strings.ToLower(strings.Join(fs.Args(), " "))
	var rows []entityRow
	for _, s := range snap.States {
		r := entityRow{
			EntityID:    s.EntityID,
			Name:        attr(s, "friendly_name"),
			State:       s.State,
			Unit:        attr(s, "unit_of_measurement"),
			DeviceClass: attr(s, "device_class"),
			Area:        snap.Areas[s.EntityID],
		}
		if len(want) > 0 && !want[s.EntityID[:strings.IndexByte(s.EntityID, '.')]] {
			continue
		}
		if *area != "" && !strings.Contains(strings.ToLower(r.Area), strings.ToLower(*area)) {
			continue
		}
		if search != "" && !strings.Contains(strings.ToLower(r.EntityID+" "+r.Name), search) {
			continue
		}
		rows = append(rows, r)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].EntityID < rows[j].EntityID })

	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if rows == nil {
			rows = []entityRow{}
		}
		enc.Encode(rows)
		return 0
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ENTITY\tSTATE\tNAME\tAREA")
	for _, r := range rows {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", r.EntityID, clip(r.State+suffix(r.Unit), 24), clip(r.Name, 40), r.Area)
	}
	tw.Flush()
	fmt.Fprintf(os.Stderr, "%d of %d entities\n", len(rows), len(snap.States))
	return 0
}

func attr(s ha.State, key string) string {
	if v, ok := s.Attributes[key].(string); ok {
		return v
	}
	return ""
}

func suffix(unit string) string {
	if unit == "" {
		return ""
	}
	return " " + unit
}

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

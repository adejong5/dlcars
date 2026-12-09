package site

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestName(t *testing.T) {
	for file, want := range map[string]string{"sites/bridge.yaml": "bridge", "/x/deck-2.yaml": "deck-2", "site.yaml": "site"} {
		if got, err := Name(file); got != want || err != nil {
			t.Errorf("Name(%q) = %q, %v", file, got, err)
		}
	}
	for _, file := range []string{"Bridge.yaml", "my_site.yaml", "healthz.yaml", "-a.yaml"} {
		if _, err := Name(file); err == nil {
			t.Errorf("Name(%q): no error", file)
		}
	}
}

func TestFiles(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"b.yaml", "a.yaml", "notes.txt", ".hidden.yaml"} {
		os.WriteFile(filepath.Join(dir, f), nil, 0o644)
	}
	os.Mkdir(filepath.Join(dir, "c.yaml"), 0o755)
	files, err := Files(dir)
	if err != nil || len(files) != 2 || filepath.Base(files[0]) != "a.yaml" || filepath.Base(files[1]) != "b.yaml" {
		t.Fatalf("Files = %v, %v", files, err)
	}
	if files, _ := Files(filepath.Join(dir, "a.yaml")); len(files) != 1 {
		t.Fatalf("one file: %v", files)
	}
	if files, err := Files(filepath.Join(dir, "none")); files != nil || err != nil {
		t.Fatalf("missing folder: %v %v", files, err)
	}
}

// WatchAll reports every site in a folder before ready, then sites added,
// changed and removed.
func TestWatchAll(t *testing.T) {
	dir := t.TempDir()
	page := "pages:\n  - { slug: a, title: A, columns: [[{ type: cells, items: [{ entity: sensor.x }] }]] }\n"
	os.WriteFile(filepath.Join(dir, "one.yaml"), []byte(page), 0o644)
	os.WriteFile(filepath.Join(dir, "Bad.yaml"), []byte(page), 0o644)

	var mu sync.Mutex
	var got []string
	readyCh := make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go WatchAll(ctx, dir, 20*time.Millisecond, func(ev Event) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case ev.Gone:
			got = append(got, "gone "+ev.Name)
		case ev.Err != nil:
			got = append(got, "error "+ev.Name)
		default:
			got = append(got, "loaded "+ev.Name)
		}
	}, func() { close(readyCh) })
	select {
	case <-readyCh:
	case <-time.After(2 * time.Second):
		t.Fatal("never ready")
	}
	events := func() string {
		mu.Lock()
		defer mu.Unlock()
		return strings.Join(got, ", ")
	}
	if e := events(); e != "error Bad, loaded one" && e != "loaded one, error Bad" {
		t.Fatalf("at the start: %s", e)
	}
	os.WriteFile(filepath.Join(dir, "two.yaml"), []byte(page), 0o644)
	os.Remove(filepath.Join(dir, "one.yaml"))
	deadline := time.Now().Add(2 * time.Second)
	for !strings.Contains(events(), "loaded two") || !strings.Contains(events(), "gone one") {
		if time.Now().After(deadline) {
			t.Fatalf("after adding two and removing one: %s", events())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

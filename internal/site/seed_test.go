package site

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStarterLoads(t *testing.T) {
	st, err := Parse("starter.yaml", Starter)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Pages) != 1 || st.Pages[0].Slug != "home" {
		t.Fatalf("starter: %+v", st.Pages)
	}
}

func TestSeed(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "sites")
	if wrote, moved, err := Seed(dir, filepath.Join(root, "site.yaml")); !wrote || moved || err != nil {
		t.Fatalf("first seed: %v %v %v", wrote, moved, err)
	}
	p := filepath.Join(dir, StarterName)
	if b, _ := os.ReadFile(p); string(b) != string(Starter) {
		t.Fatal("no starter written")
	}
	os.WriteFile(p, []byte("title: MINE\n"), 0o644)
	if wrote, moved, err := Seed(dir, ""); wrote || moved || err != nil {
		t.Fatalf("seed over a site: %v %v %v", wrote, moved, err)
	}
	if b, _ := os.ReadFile(p); string(b) != "title: MINE\n" {
		t.Fatal("existing site overwritten")
	}
	if wrote, _, err := Seed(filepath.Join(root, "missing", "sites"), ""); wrote || err != nil {
		t.Fatalf("seed into a missing folder: %v %v", wrote, err)
	}
}

// The one site file from before sites had a folder moves into it.
func TestSeedMovesTheSiteFile(t *testing.T) {
	root := t.TempDir()
	old := filepath.Join(root, "site.yaml")
	os.WriteFile(old, []byte("title: MINE\n"), 0o644)
	if wrote, moved, err := Seed(filepath.Join(root, "sites"), old); wrote || !moved || err != nil {
		t.Fatalf("seed: %v %v %v", wrote, moved, err)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "sites", StarterName)); string(b) != "title: MINE\n" {
		t.Fatal("site file not moved")
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("old site file still there")
	}
}

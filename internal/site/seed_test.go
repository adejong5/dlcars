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
	dir := t.TempDir()
	p := filepath.Join(dir, "site.yaml")
	if ok, err := Seed(p); !ok || err != nil {
		t.Fatalf("first seed: %v %v", ok, err)
	}
	os.WriteFile(p, []byte("site: MINE\n"), 0o644)
	if ok, err := Seed(p); ok || err != nil {
		t.Fatalf("seed over an existing file: %v %v", ok, err)
	}
	if b, _ := os.ReadFile(p); string(b) != "site: MINE\n" {
		t.Fatal("existing file overwritten")
	}
	if ok, err := Seed(filepath.Join(dir, "missing", "site.yaml")); ok || err != nil {
		t.Fatalf("seed into a missing folder: %v %v", ok, err)
	}
}

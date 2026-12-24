package site

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const testSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><rect width="10" height="10" fill="orange"/></svg>`

// pictureSite writes a site file of one page with the sections given (YAML
// flow mappings, one per line) and the image files, in a folder of its own,
// and returns the site file's path.
func pictureSite(t *testing.T, images map[string][]byte, sections ...string) string {
	t.Helper()
	dir := t.TempDir()
	for name, data := range images {
		p := filepath.Join(dir, ImageDir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var b strings.Builder
	b.WriteString("pages:\n  - path: plan\n    title: Plan\n    columns:\n      -\n")
	for _, s := range sections {
		b.WriteString("        - " + s + "\n")
	}
	path := filepath.Join(dir, "site.yaml")
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func pngOf(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestPicture(t *testing.T) {
	path := pictureSite(t, map[string][]byte{"deck.svg": []byte(testSVG), "plans/hull.png": pngOf(t, 4, 3)},
		`{ type: picture, image: deck.svg }`,
		`{ heading: Hull, type: picture, image: plans/hull.png, alt_text: The hull, frame: bracket, height: 240, width: 20rem, fit_mode: cover }`,
		`{ type: picture, image: deck.svg, frame: picture }`)
	s, err := LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	secs := s.Pages[0].Cols[0]
	bare, hull, again := secs[0].Picture, secs[1].Picture, secs[2].Picture
	if bare == nil || hull == nil || again == nil {
		t.Fatalf("pictures: %+v", secs)
	}
	if *bare != (Picture{Line: 6, Image: bare.Image, Frame: "none", Fit: "contain"}) {
		t.Errorf("defaults: %+v", bare)
	}
	if *hull != (Picture{Line: 7, Image: hull.Image, Alt: "The hull", Frame: "bracket", Height: "240px", Width: "20rem", Fit: "cover"}) {
		t.Errorf("settings: %+v", hull)
	}
	if bare.Image != again.Image {
		t.Error("one file read twice")
	}
	if len(s.Images) != 2 || s.Images[bare.Image.Name] != bare.Image || s.Images[hull.Image.Name] != hull.Image {
		t.Errorf("site's images: %v", s.Images)
	}
	if n := bare.Image.Name; len(n) != 20 || !strings.HasSuffix(n, ".svg") || bare.Image.Type != "image/svg+xml" || string(bare.Image.Data) != testSVG {
		t.Errorf("svg: %q %q", n, bare.Image.Type)
	}
	if n := hull.Image.Name; !strings.HasSuffix(n, ".png") || hull.Image.Type != "image/png" {
		t.Errorf("png: %q %q", n, hull.Image.Type)
	}
	if len(s.Warnings) != 0 {
		t.Errorf("warnings: %v", s.Warnings)
	}
}

func TestPictureProblems(t *testing.T) {
	images := map[string][]byte{"deck.svg": []byte(testSVG), "fake.svg": []byte("<html></html>"), "fake.png": []byte(testSVG),
		"big.svg": append([]byte("<svg>"), make([]byte, maxImage)...), "plans/x.svg": []byte(testSVG)}
	for _, c := range []struct{ section, want string }{
		{`{ type: picture }`, "needs an image (a file in the images folder beside the site file, like deck-plan.svg) or an image_entity"},
		{`{ type: picture, image: nope.svg }`, "no such file"},
		{`{ type: picture, image: /local/../deck.svg }`, "or in Home Assistant's www folder, like /local/deck-plan.svg"},
		{`{ type: picture, image: "/local/deck%20plan.svg" }`, "or in Home Assistant's www folder"},
		{`{ type: picture, image: /local/ }`, "or in Home Assistant's www folder"},
		{`{ type: picture, image: /local/deck.bmp }`, "use an SVG, PNG, JPEG, GIF or WebP file"},
		{`{ type: picture, image: "https://example.com/deck.svg" }`, "may not reach other sites"},
		{`{ type: picture, image: ../site.yaml }`, "name a file in the images folder"},
		{`{ type: picture, image: plans/../deck.svg }`, "name a file in the images folder"},
		{`{ type: picture, image: /etc/deck.svg }`, "name a file in the images folder"},
		{`{ type: picture, image: deck.bmp }`, "use an SVG, PNG, JPEG, GIF or WebP file"},
		{`{ type: picture, image: plans }`, "use an SVG"},
		{`{ type: picture, image: fake.svg }`, "isn't the SVG file its name says"},
		{`{ type: picture, image: fake.png }`, "isn't the PNG file its name says"},
		{`{ type: picture, image: big.svg }`, "up to 4 MB"},
		{`{ type: picture, image: deck.svg, frame: brackets }`, `frame "brackets": use one of none, picture, bracket (did you mean "bracket"?)`},
		{`{ type: picture, image: deck.svg, fit_mode: cover }`, "give it a height"},
		{`{ type: picture, image: deck.svg, height: 10, fit_mode: stretch }`, `fit_mode "stretch": use one of contain, cover, fill`},
		{`{ type: picture, image: deck.svg, height: tall }`, "height: write a number"},
		{`{ type: picture, image: deck.svg, width: wide }`, "width: write a number"},
		{`{ type: picture, image: deck.svg, color: gold }`, `"color" does not apply to a picture section`},
		{`{ type: picture, image: deck.svg, tap_action: { action: toggle } }`, "a picture's tap_action is navigate, to a page (or none)"},
		{`{ type: picture, image: deck.svg, tap_action: { action: navigate, navigation_path: /nowhere } }`, "picture: navigation_path /nowhere is not one of the pages"},
		{`{ type: picture, image: deck.svg, tap_action: { action: navigate, navigation_path: plan } }`, `navigation_path "plan": a page's slug after a /`},
		{`{ type: picture, image: deck.svg, tap_action: { action: navigate, navigation_path: /plan, perform_action: light.toggle } }`, "perform_action is for a control's perform-action"},
		{`{ type: picture, image: deck.svg, image_entity: image.door }`, "not both"},
		{`{ type: picture, image_entity: light.bridge }`, `image_entity "light.bridge": an image, camera or person entity`},
		{`{ type: picture, image_entity: camera.drive, inline: true }`, "an entity's picture is shown as an image"},
	} {
		_, err := LoadFile(pictureSite(t, images, c.section))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", c.section, err, c.want)
		}
	}
}

// An image in Home Assistant's www folder is the server's to fetch: the
// loader reads nothing, and needs no images folder.
func TestPictureLocal(t *testing.T) {
	s, err := LoadFile(pictureSite(t, nil, `{ type: picture, image: /local/plans/deck one.svg }`))
	if err != nil {
		t.Fatal(err)
	}
	p := s.Pages[0].Cols[0][0].Picture
	if p.Local != "/local/plans/deck one.svg" || p.Image != nil || s.Images != nil {
		t.Fatalf("%+v, %v", p, s.Images)
	}
}

func TestPictureNoFolder(t *testing.T) {
	_, err := LoadFile(pictureSite(t, nil, `{ type: picture, image: deck.svg }`))
	if err == nil || !strings.Contains(err.Error(), "there is no images folder beside the site file") {
		t.Fatalf("got %v", err)
	}
}

func TestPictureWarnings(t *testing.T) {
	webp := []byte("RIFF\x24\x00\x00\x00WEBPVP8 \x18\x00\x00\x00")
	path := pictureSite(t, map[string][]byte{"a.webp": webp, "wide.png": pngOf(t, largeImage+1, 2), "fine.png": pngOf(t, largeImage, 2)},
		`{ type: picture, image: a.webp }`, `{ type: picture, image: wide.png }`, `{ type: picture, image: fine.png }`)
	s, err := LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, w := range s.Warnings {
		got = append(got, w.Msg)
	}
	if len(got) != 2 || !strings.Contains(got[0], "WebP, which Safari before 14 doesn't show") || !strings.Contains(got[1], fmt.Sprintf("is %d×2 px", largeImage+1)) {
		t.Fatalf("warnings: %q", got)
	}
}

// A site reloads when an image it shows changes, and when an image it
// names but couldn't find arrives.
func TestWatchImages(t *testing.T) {
	path := pictureSite(t, map[string][]byte{"deck.svg": []byte(testSVG)},
		`{ type: picture, image: deck.svg }`, `{ type: picture, image: later.svg }`)
	images := filepath.Join(filepath.Dir(path), ImageDir)
	var mu sync.Mutex
	var got []string
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go Watch(ctx, path, 10*time.Millisecond, func(s *Site, err error) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case err != nil:
			got = append(got, "error")
		default:
			got = append(got, string(s.Pages[0].Cols[0][0].Picture.Image.Data))
		}
	})
	wait := func(want string) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for {
			mu.Lock()
			g := strings.Join(got, " | ")
			mu.Unlock()
			if g == want {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("got %q, want %q", g, want)
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	wait("error")
	if err := os.WriteFile(filepath.Join(images, "later.svg"), []byte(testSVG), 0o644); err != nil {
		t.Fatal(err)
	}
	wait("error | " + testSVG)
	changed := strings.Replace(testSVG, "orange", "darkviolet", 1) // another size, as well as another time
	if err := os.WriteFile(filepath.Join(images, "deck.svg"), []byte(changed), 0o644); err != nil {
		t.Fatal(err)
	}
	wait("error | " + testSVG + " | " + changed)
}

// check warns about each www folder image Home Assistant doesn't serve, or
// serves as something else, at every section that shows it.
func TestCheckLocalImages(t *testing.T) {
	s, err := LoadFile(pictureSite(t, nil,
		`{ type: picture, image: /local/deck.svg }`, `{ type: picture, image: /local/gone.svg }`,
		`{ type: picture, image: /local/fake.png }`, `{ type: picture, image: /local/gone.svg }`))
	if err != nil {
		t.Fatal(err)
	}
	got := CheckLocalImages(s, func(p string) ([]byte, error) {
		switch p {
		case "/local/deck.svg":
			return []byte(testSVG), nil
		case "/local/fake.png":
			return []byte(testSVG), nil
		}
		return nil, errors.New("Home Assistant answered 404 Not Found")
	})
	want := []Problem{
		{7, `image "/local/gone.svg": Home Assistant answered 404 Not Found`},
		{8, `image "/local/fake.png" isn't the PNG file its name says`},
		{9, `image "/local/gone.svg": Home Assistant answered 404 Not Found`},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v", got)
	}
}

// A picture shows an entity's picture instead of a file, and a press can
// open a page; check finds an entity Home Assistant doesn't have.
func TestPictureEntity(t *testing.T) {
	s, err := LoadFile(pictureSite(t, nil,
		`{ type: picture, image_entity: camera.drive, tap_action: { action: navigate, navigation_path: /plan } }`,
		`{ type: picture, image_entity: person.ada, tap_action: { action: none } }`))
	if err != nil {
		t.Fatal(err)
	}
	secs := s.Pages[0].Cols[0]
	if p := secs[0].Picture; p.Entity != "camera.drive" || p.Page != "plan" || p.Image != nil {
		t.Errorf("camera: %+v", p)
	}
	if p := secs[1].Picture; p.Entity != "person.ada" || p.Page != "" {
		t.Errorf("person: %+v", p)
	}
	ps := CheckEntities(s, map[string]string{"camera.drive": "idle"})
	if len(ps) != 1 || !strings.Contains(ps[0].Msg, "person.ada") || ps[0].Line != 7 {
		t.Errorf("check: %v", ps)
	}
}

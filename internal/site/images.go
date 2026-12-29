package site

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/gif" // image.DecodeConfig's formats
	_ "image/jpeg"
	_ "image/png"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// ImageDir is the folder beside the site files that pictures' images are
// in: sites/images/ for the sites in sites/. LocalPrefix starts the name of
// an image in Home Assistant's www folder instead, which the server fetches
// from Home Assistant.
const (
	ImageDir    = "images"
	LocalPrefix = "/local/"
)

const (
	maxImage   = 4 << 20 // the largest image file a picture may show
	largeImage = 1920    // px: wider or taller, check warns that it is more than a console's screen needs
)

// imageTypes are the image files a picture shows, by extension.
var imageTypes = map[string]string{
	".svg": "image/svg+xml", ".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg",
	".gif": "image/gif", ".webp": "image/webp",
}

// imageFiles reads the image files a site file's pictures name, from the
// images folder beside it, each once, and notes every file it looked for,
// so the watcher can load the site again when one of them changes.
type imageFiles struct {
	dir    string
	root   *os.Root // dir, opened on first use; nil if it can't be
	opened bool
	read   map[string]imageRead // by the name the site file gives
	byName map[string]*Image    // what was read, by Image.Name
	stamps map[string]fileStamp // every file looked for, by path
	// prior are an earlier build's reads, by name: one whose file hasn't
	// changed is taken as it is, not read again.
	prior map[string]keptRead
}

// keptRead is an image file's read, with the file's stamp when it was read.
type keptRead struct {
	r     imageRead
	stamp fileStamp
}

// kept are the reads, for a later build of the same site (prior).
func (f *imageFiles) kept() map[string]keptRead {
	out := make(map[string]keptRead, len(f.read))
	for name, r := range f.read {
		file := filepath.Join(f.dir, filepath.FromSlash(name))
		out[name] = keptRead{r, f.stamps[file]}
	}
	return out
}

type imageRead struct {
	img  *Image
	err  string
	warn string
}

// fileStamp is what the watcher compares to see a file change: whether it
// is there, its size and its time.
type fileStamp struct {
	there bool
	size  int64
	mod   time.Time
}

func stampOf(fi fs.FileInfo, err error) fileStamp {
	if err != nil {
		return fileStamp{}
	}
	return fileStamp{true, fi.Size(), fi.ModTime()}
}

// newImageFiles reads images for the site file at file.
func newImageFiles(file string) *imageFiles {
	return &imageFiles{dir: filepath.Join(filepath.Dir(file), ImageDir), read: map[string]imageRead{},
		byName: map[string]*Image{}, stamps: map[string]fileStamp{}}
}

func (f *imageFiles) close() {
	if f.root != nil {
		f.root.Close()
	}
}

// image is the picture's image file name: an error, or a warning about it,
// is reported at line. An image in Home Assistant's www folder is nil: the
// server fetches it.
func (b *builder) image(line int, name string) *Image {
	if msg := imageName(name); msg != "" {
		b.add(line, "%s", msg)
		return nil
	}
	if strings.HasPrefix(name, LocalPrefix) {
		return nil
	}
	r, ok := b.img.read[name]
	if !ok {
		r = b.img.load(name)
		b.img.read[name] = r
	}
	if r.err != "" {
		b.add(line, "%s", r.err)
	}
	if r.warn != "" {
		b.warn(line, "%s", r.warn)
	}
	return r.img
}

// imageName says what is wrong with an image's name, if anything: it names
// a file in the images folder, with an image type's extension.
func imageName(name string) string {
	base := path.Base(name)
	switch {
	case name == "":
		return "image: name a file in the " + ImageDir + " folder beside the site file, like deck-plan.svg"
	case strings.Contains(name, "://"):
		return fmt.Sprintf("image %q: a console may not reach other sites; save the file in the %s folder beside the site file and write its name, like %s", name, ImageDir, base)
	case strings.HasPrefix(name, "/") && !strings.HasPrefix(name, LocalPrefix) || strings.Contains(name, `\`) || path.Clean(name) != name ||
		name == ".." || strings.HasPrefix(name, "../") || strings.HasPrefix(name, LocalPrefix) && strings.ContainsAny(name, "?#%"):
		return fmt.Sprintf("image %q: name a file in the %s folder beside the site file, like deck-plan.svg or plans/deck.svg, or in Home Assistant's www folder, like /local/deck-plan.svg", name, ImageDir)
	case imageTypes[strings.ToLower(path.Ext(name))] == "":
		return fmt.Sprintf("image %q: use an SVG, PNG, JPEG, GIF or WebP file", name)
	}
	return ""
}

// load reads one image file and checks it is what its extension says.
func (f *imageFiles) load(name string) imageRead {
	file := filepath.Join(f.dir, filepath.FromSlash(name))
	if k, ok := f.prior[name]; ok && stampOf(os.Stat(file)) == k.stamp {
		f.stamps[file] = k.stamp
		if k.r.img != nil {
			if have, ok := f.byName[k.r.img.Name]; ok {
				k.r.img = have // the same file under two names
			}
			f.byName[k.r.img.Name] = k.r.img
		}
		return k.r
	}
	if !f.opened {
		f.opened = true
		root, err := os.OpenRoot(f.dir)
		if err == nil {
			f.root = root
		}
	}
	f.stamps[file] = fileStamp{}
	if f.root == nil {
		return imageRead{err: fmt.Sprintf("image %q: there is no %s folder beside the site file (%s)", name, ImageDir, f.dir)}
	}
	in, err := f.root.Open(filepath.FromSlash(name))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return imageRead{err: fmt.Sprintf("image %q: there is no such file in %s", name, f.dir)}
		}
		return imageRead{err: fmt.Sprintf("image %q: %v", name, err)}
	}
	defer in.Close()
	fi, err := in.Stat()
	f.stamps[file] = stampOf(fi, err)
	switch {
	case err != nil:
		return imageRead{err: fmt.Sprintf("image %q: %v", name, err)}
	case fi.IsDir():
		return imageRead{err: fmt.Sprintf("image %q is a folder: name a file in it", name)}
	case fi.Size() > maxImage:
		return imageRead{err: fmt.Sprintf("image %q is %.1f MB: a picture shows a file of up to %d MB, so make it smaller", name, float64(fi.Size())/(1<<20), maxImage>>20)}
	}
	data, err := io.ReadAll(io.LimitReader(in, maxImage+1))
	if err != nil {
		return imageRead{err: fmt.Sprintf("image %q: %v", name, err)}
	}
	img, warn, err := NewImage(name, data)
	if err != nil {
		return imageRead{err: err.Error()}
	}
	if have, ok := f.byName[img.Name]; ok {
		img = have // the same file under two names
	}
	f.byName[img.Name] = img
	return imageRead{img: img, warn: warn}
}

// NewImage checks data, an image file called name, is what its extension
// says and no larger than a picture shows, and names it for its content.
// warn is what an old console might make of it.
func NewImage(name string, data []byte) (img *Image, warn string, err error) {
	ext := strings.ToLower(path.Ext(name))
	ctype := imageTypes[ext]
	switch {
	case ctype == "":
		return nil, "", fmt.Errorf("image %q: use an SVG, PNG, JPEG, GIF or WebP file", name)
	case len(data) > maxImage:
		return nil, "", fmt.Errorf("image %q is %.1f MB: a picture shows a file of up to %d MB, so make it smaller", name, float64(len(data))/(1<<20), maxImage>>20)
	case !isImage(data, ctype):
		return nil, "", fmt.Errorf("image %q isn't the %s file its name says", name, strings.ToUpper(strings.TrimPrefix(ext, ".")))
	}
	if ext == ".jpeg" {
		ext = ".jpg"
	}
	sum := sha256.Sum256(data)
	img = &Image{Name: hex.EncodeToString(sum[:8]) + ext, Type: ctype, Data: data}
	switch {
	case ctype == "image/webp":
		warn = fmt.Sprintf("image %q is WebP, which Safari before 14 doesn't show (iPads before iOS 14): use PNG or JPEG for an older console", name)
	case ctype != "image/svg+xml":
		if c, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil && (c.Width > largeImage || c.Height > largeImage) {
			warn = fmt.Sprintf("image %q is %d×%d px, and a console holds it whole in %d MB of memory: scale it down to about the size it is shown at", name, c.Width, c.Height, c.Width*c.Height*4>>20)
		}
	}
	return img, warn, nil
}

// MaxImage is the largest image file a picture shows.
const MaxImage = maxImage

// isImage reports whether data is an image of type ctype: for SVG, XML with
// an svg element, and for the others, what a browser would sniff.
func isImage(data []byte, ctype string) bool {
	if ctype != "image/svg+xml" {
		return http.DetectContentType(data) == ctype
	}
	head := bytes.ToLower(data[:min(len(data), 4096)])
	return bytes.Contains(head, []byte("<svg"))
}

// changed reports whether any file the stamps were taken of has changed.
func changed(stamps map[string]fileStamp) bool {
	for file, was := range stamps {
		if now := stampOf(os.Stat(file)); now != was {
			return true
		}
	}
	return false
}

// picture builds a picture section.
func (b *builder) picture(sy sectionYAML, layout *Fields) *Picture {
	p := &Picture{Line: sy.line, Alt: sy.AltText, Frame: "none", Fit: "contain"}
	_, hasImage := sy.keys["image"]
	entLine, hasEnt := sy.keys["image_entity"]
	switch {
	case hasImage && hasEnt:
		b.add(entLine, "a picture shows an image or an image_entity's picture, not both")
	case hasImage:
		p.Image = b.image(sy.keys["image"], sy.Image)
		if strings.HasPrefix(sy.Image, LocalPrefix) && imageName(sy.Image) == "" {
			p.Local = sy.Image
		}
	case hasEnt:
		p.Entity = sy.ImageEnt
		if !entityRe.MatchString(sy.ImageEnt) || !contains(PictureDomains, domain(sy.ImageEnt)) {
			b.add(entLine, "image_entity %q: an image, camera or person entity, like image.front_door or camera.driveway", sy.ImageEnt)
		}
	default:
		b.add(sy.line, "a picture section needs an image (a file in the %s folder beside the site file, like deck-plan.svg) or an image_entity", ImageDir)
	}
	if a := sy.TapAction; a != nil {
		switch a.Action {
		case "navigate":
			p.Page = b.navigate(layout, a, "")
		case "none":
		case "":
			b.add(a.line, "tap_action needs an action: navigate, with navigation_path, to link the picture to a page")
		default:
			b.add(at(a.keys, "action", a.line), "a picture's tap_action is navigate, to a page (or none)")
		}
		for _, k := range []string{"perform_action", "data", "target"} {
			if l, ok := a.keys[k]; ok {
				b.add(l, "%s is for a control's perform-action: a picture links to a page", k)
			}
		}
		b.noConfirm(a, "a picture")
	}
	if line, ok := sy.keys["frame"]; ok {
		if contains(PictureFrames, sy.Frame) {
			p.Frame = sy.Frame
		} else {
			b.add(line, "frame %q: use one of %s%s", sy.Frame, strings.Join(PictureFrames, ", "), suggest(sy.Frame, toSet(PictureFrames)))
		}
	}
	p.Height, _ = b.length(layout, "height", sy.Height, "240 or 15rem")
	p.Width, _ = b.length(layout, "width", sy.Width, "320 or 20rem")
	if line, ok := sy.keys["inline"]; ok && sy.Inline {
		switch {
		case p.Entity != "":
			b.add(line, "inline: a page draws an SVG from the %s folder; an entity's picture is shown as an image", ImageDir)
		case p.Local != "":
			b.add(line, "inline: a page draws an SVG from the %s folder beside the site file, which check sees as the site loads; Home Assistant's www folder can change it unseen", ImageDir)
		case p.Image != nil && p.Image.Type != "image/svg+xml":
			b.add(line, "inline: only an SVG is drawn in the page; leave inline out for %s", sy.Image)
		case p.Image != nil:
			img := p.Image
			if img.Inline == nil && img.inlineErr == nil {
				img.Inline, img.inlineLeft, img.inlineErr = sanitizeSVG(img.Data, "d"+img.Name[:8]+"-")
			}
			if img.inlineErr != nil {
				b.add(line, "inline: image %q %v", sy.Image, img.inlineErr)
			} else if len(img.inlineLeft) > 0 {
				b.warn(line, "inline: image %q has what a page doesn't run or show, left out: %s", sy.Image, strings.Join(img.inlineLeft, ", "))
			}
			if img.inlineErr == nil && len(img.Data) > largeInline {
				b.warn(line, "inline: image %q is %d KB, which every page that shows it carries and a console parses on each load: make it smaller, or leave inline out unless it needs the theme's colors", sy.Image, len(img.Data)>>10)
			}
			p.Inline = true
		}
	}
	if line, ok := sy.keys["fit_mode"]; ok {
		switch {
		case !contains(PictureFits, sy.FitMode):
			b.add(line, "fit_mode %q: use one of %s%s", sy.FitMode, strings.Join(PictureFits, ", "), suggest(sy.FitMode, toSet(PictureFits)))
		case sy.Height == nil:
			b.add(line, "fit_mode: a picture without a height takes its image's own shape; give it a height to fit the image to")
		default:
			p.Fit = sy.FitMode
		}
	}
	return p
}

// pictures are the site's pictures, page by page (a panel's on each page).
func (s *Site) pictures() []*Picture {
	var out []*Picture
	for _, p := range s.Pages {
		for _, col := range p.Sections() {
			for _, sec := range col {
				if sec.Picture != nil {
					out = append(out, sec.Picture)
				}
			}
		}
	}
	return out
}

// LocalImages are the pictures' images in Home Assistant's www folder, each
// with the lines of the sections that show it.
func (s *Site) LocalImages() map[string][]int {
	out := map[string][]int{}
	for _, pc := range s.pictures() {
		if pc.Local != "" && !slices.Contains(out[pc.Local], pc.Line) {
			out[pc.Local] = append(out[pc.Local], pc.Line)
		}
	}
	return out
}

// CheckLocalImages fetches each of the site's images in Home Assistant's
// www folder and returns a warning for each that Home Assistant doesn't
// serve or that isn't a good image, and what an old console might make of
// those that are.
func CheckLocalImages(s *Site, fetch func(path string) ([]byte, error)) []Problem {
	var ps []Problem
	for p, lines := range s.LocalImages() {
		var msg string
		data, err := fetch(p)
		if err != nil {
			msg = fmt.Sprintf("image %q: %v", p, err)
		} else if _, msg, err = NewImage(p, data); err != nil {
			msg = err.Error()
		}
		if msg != "" {
			for _, line := range lines {
				ps = append(ps, Problem{line, msg})
			}
		}
	}
	sortProblems(ps)
	return ps
}

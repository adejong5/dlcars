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
	"strings"
	"time"
)

// ImageDir is the folder beside the site files that pictures' images are
// in: sites/images/ for the sites in sites/.
const ImageDir = "images"

const (
	maxImage   = 4 << 20 // the largest image file a picture may show
	largeImage = 2560    // px: wider or taller, check warns that it is more than any screen needs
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
// is reported at line.
func (b *builder) image(line int, name string) *Image {
	if msg := imageName(name); msg != "" {
		b.add(line, "%s", msg)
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
	case strings.HasPrefix(name, "/local/"):
		return fmt.Sprintf("image %q: Home Assistant's www folder isn't read; copy the file into the %s folder beside the site file and write its name, like %s", name, ImageDir, base)
	case strings.HasPrefix(name, "/") || strings.Contains(name, `\`) || path.Clean(name) != name || name == ".." || strings.HasPrefix(name, "../"):
		return fmt.Sprintf("image %q: name a file in the %s folder beside the site file, like deck-plan.svg or plans/deck.svg", name, ImageDir)
	case imageTypes[strings.ToLower(path.Ext(name))] == "":
		return fmt.Sprintf("image %q: use an SVG, PNG, JPEG, GIF or WebP file", name)
	}
	return ""
}

// load reads one image file and checks it is what its extension says.
func (f *imageFiles) load(name string) imageRead {
	file := filepath.Join(f.dir, filepath.FromSlash(name))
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
	ext := strings.ToLower(path.Ext(name))
	ctype := imageTypes[ext]
	if !isImage(data, ctype) {
		return imageRead{err: fmt.Sprintf("image %q isn't the %s file its name says", name, strings.ToUpper(strings.TrimPrefix(ext, ".")))}
	}
	if ext == ".jpeg" {
		ext = ".jpg"
	}
	sum := sha256.Sum256(data)
	img := &Image{Name: hex.EncodeToString(sum[:8]) + ext, Type: ctype, Data: data}
	if have, ok := f.byName[img.Name]; ok {
		img = have // the same file under two names
	}
	f.byName[img.Name] = img
	r := imageRead{img: img}
	switch {
	case ctype == "image/webp":
		r.warn = fmt.Sprintf("image %q is WebP, which Safari before 14 doesn't show (iPads before iOS 14): use PNG or JPEG for an older console", name)
	case ctype != "image/svg+xml":
		if c, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil && (c.Width > largeImage || c.Height > largeImage) {
			r.warn = fmt.Sprintf("image %q is %d×%d px, and a console holds it whole in %d MB of memory: scale it down to about the size it is shown at", name, c.Width, c.Height, c.Width*c.Height*4>>20)
		}
	}
	return r
}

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
func (b *builder) picture(sy sectionYAML) *Picture {
	p := &Picture{Alt: sy.AltText, Frame: "none", Fit: "contain"}
	if line, ok := sy.keys["image"]; ok {
		p.Image = b.image(line, sy.Image)
	} else {
		b.add(sy.line, "a picture section needs an image: a file in the %s folder beside the site file, like deck-plan.svg", ImageDir)
	}
	if line, ok := sy.keys["frame"]; ok {
		if contains(PictureFrames, sy.Frame) {
			p.Frame = sy.Frame
		} else {
			b.add(line, "frame %q: use one of %s%s", sy.Frame, strings.Join(PictureFrames, ", "), suggest(sy.Frame, toSet(PictureFrames)))
		}
	}
	if h := sy.Height; h != nil {
		if !h.ok {
			b.add(h.line, "height: write a number of pixels, or a length in px, rem, em or vh, like 240 or 15rem")
		}
		p.Height = h.css
	}
	if w := sy.Width; w != nil {
		if !w.ok {
			b.add(w.line, "width: write a number of pixels, or a length in px, rem, em or vh, like 320 or 20rem")
		}
		p.Width = w.css
	}
	if line, ok := sy.keys["fit"]; ok {
		switch {
		case !contains(PictureFits, sy.Fit):
			b.add(line, "fit %q: use one of %s%s", sy.Fit, strings.Join(PictureFits, ", "), suggest(sy.Fit, toSet(PictureFits)))
		case sy.Height == nil:
			b.add(line, "fit: a picture without a height takes its image's own shape; give it a height to fit the image to")
		default:
			p.Fit = sy.Fit
		}
	}
	return p
}

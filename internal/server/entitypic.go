package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/adejong5/dlcars/internal/ha"
	"github.com/adejong5/dlcars/internal/site"
)

// Pictures of entities (image_entity, ADR 0025): an image entity's
// picture, a camera's latest frame or a person's photo. A page names the
// picture at /<site>/_/picture/<entity>, with a version that changes with
// the entity (and, for a camera, every cameraEvery); the server fetches it
// from Home Assistant through ha.Files when a console asks, and keeps the
// last copy, so consoles asking together fetch it once. A console only
// reaches the pictures of the entities its site shows in a picture.

// cameraEvery is how often a camera picture shows a new frame: the stream
// sends its pages a new address that often, as Home Assistant's picture
// card does.
const cameraEvery = 10 * time.Second

// entityPics are the entity pictures fetched last, by entity id (and for
// a camera, the width asked for: "camera.drive@640").
type entityPics struct {
	mu   sync.Mutex
	pics map[string]*entityPic
}

// cameraWidths are the widths a camera's frame is asked for, at 16:9.
// page.js asks for the narrowest that covers the picture's box, so a
// console fetches and decodes no more than it shows every cameraEvery,
// and consoles showing a camera at the same size share one fetch. Home
// Assistant scales a larger JPEG down to no less than the size asked (by
// eighths).
var cameraWidths = []int{320, 640, 960, 1280}

// cameraWidth is the width a request for a camera's frame asks for (its
// w): one of cameraWidths, or else the widest.
func cameraWidth(w string) int {
	n, _ := strconv.Atoi(w)
	for _, c := range cameraWidths {
		if n == c {
			return c
		}
	}
	return cameraWidths[len(cameraWidths)-1]
}

// entityPic is an entity's picture as fetched last; its mu is held while
// one is fetched, so requests for it wait for that one.
type entityPic struct {
	mu   sync.Mutex
	key  string // the address it came from, without its token (pictureRef)
	img  *site.Image
	etag string
	at   time.Time
}

// pictureRef is where Home Assistant serves an entity's picture: its
// entity_picture, a path on Home Assistant. For an image entity or a
// camera that is its proxy with a token for that entity alone, which
// changes every few minutes, so the server's own token is never sent for
// a file; a camera's is asked for at width (one of cameraWidths) and 16:9.
// key is ref without its token: the same picture. "": it has none a
// console can be given (a person's photo from elsewhere).
func pictureRef(st ha.State, width int) (ref, key string) {
	ref, _ = st.Attributes["entity_picture"].(string)
	if !strings.HasPrefix(ref, "/") || strings.HasPrefix(ref, "//") {
		return "", ""
	}
	if entityDomain(st.EntityID) == "camera" {
		size := fmt.Sprintf("width=%d&height=%d", width, width*9/16)
		if strings.Contains(ref, "?") {
			ref += "&" + size
		} else {
			ref += "?" + size
		}
	}
	p, q, _ := strings.Cut(ref, "?")
	vals, _ := url.ParseQuery(q)
	vals.Del("token")
	key = p
	if len(vals) > 0 {
		key += "?" + vals.Encode()
	}
	return ref, key
}

// pictureSrc is the address a page gives an entity's picture: one that
// changes with the picture, so a browser asks again when it may have
// changed and keeps it until then. "": the entity has none to show.
func (s *Server) pictureSrc(entity string, now time.Time) string {
	st, ok := s.src.State(entity)
	if !ok || st.State == "unavailable" || st.State == "unknown" {
		return ""
	}
	_, key := pictureRef(st, cameraWidths[0])
	if key == "" {
		return ""
	}
	// What changes the picture: its address (a token's change doesn't);
	// an image entity's state, the time its image changed; and for a
	// camera, the time.
	switch entityDomain(entity) {
	case "image":
		key += "\x00" + st.State
	case "camera":
		key += "\x00" + strconv.FormatInt(cameraStep(now), 10)
	}
	sum := sha256.Sum256([]byte(key))
	return "_/picture/" + url.PathEscape(entity) + "?v=" + hex.EncodeToString(sum[:4])
}

// entityPicture fetches entity's picture from Home Assistant, a camera's
// at width, or gives the copy fetched last if it is fresh: a camera's
// younger than half of cameraEvery, any other's younger than cameraEvery.
// Home Assistant says whether a copy kept is still current (an ETag).
func (s *Server) entityPicture(ctx context.Context, entity string, width int) (*site.Image, error) {
	st, ok := s.src.State(entity)
	if !ok {
		return nil, errors.New("no such entity")
	}
	ref, key := pictureRef(st, width)
	if ref == "" {
		return nil, errors.New("its picture isn't on Home Assistant")
	}
	files, ok := s.src.(ha.Files)
	if !ok {
		return nil, errors.New("the data source fetches no files")
	}
	s.pics.mu.Lock()
	if s.pics.pics == nil {
		s.pics.pics = map[string]*entityPic{}
	}
	id := entity
	if entityDomain(entity) == "camera" {
		id += "@" + strconv.Itoa(width)
	}
	p := s.pics.pics[id]
	if p == nil {
		p = &entityPic{}
		s.pics.pics[id] = p
	}
	s.pics.mu.Unlock()

	p.mu.Lock()
	defer p.mu.Unlock()
	fresh := cameraEvery // others: a version changes with the entity, so ask whether it changed no more often
	if entityDomain(entity) == "camera" {
		fresh = cameraEvery / 2
	}
	if p.img != nil && p.key == key && time.Since(p.at) < fresh {
		return p.img, nil
	}
	etag := p.etag
	if p.key != key {
		etag = ""
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	got, err := files.File(ctx, ref, etag, site.MaxImage)
	switch {
	case errors.Is(err, ha.ErrNotModified):
		p.at = time.Now()
		return p.img, nil
	case err != nil:
		return nil, err
	}
	img, _, err := site.NewImage(entity+pictureExt(got), got.Data)
	if err != nil {
		return nil, err
	}
	p.key, p.img, p.etag, p.at = key, img, got.ETag, time.Now()
	return img, nil
}

// handleEntityPicture serves an entity's picture, /<site>/_/picture/<entity>,
// to the consoles of a site that shows it in a picture. Its address
// carries a version (pictureSrc); a browser asks again for the same one
// and gets "not modified". A camera's frame is at the width w asks for
// (cameraWidth).
func (s *Server) handleEntityPicture(w http.ResponseWriter, r *http.Request) {
	_, ix, ok := s.requestSite(w, r)
	if !ok {
		return
	}
	entity := r.PathValue("entity")
	if len(ix.picsByEnt[entity]) == 0 {
		http.NotFound(w, r)
		return
	}
	img, err := s.entityPicture(r.Context(), entity, cameraWidth(r.URL.Query().Get("w")))
	if err != nil {
		// The reason goes to the log, not to the console: it names Home
		// Assistant's address.
		s.log.Warn("picture", "entity", entity, "err", err)
		http.Error(w, "picture unavailable", http.StatusBadGateway)
		return
	}
	h := w.Header()
	h.Set("Content-Type", img.Type)
	// A camera's frame is never stored: a console left on all day would
	// otherwise write one to its disk cache every cameraEvery, and push out
	// what is worth keeping. The page swaps in the frame it has loaded
	// (page.js), which a browser doesn't fetch again within the page.
	if entityDomain(entity) == "camera" {
		h.Set("Cache-Control", "no-store")
	} else {
		h.Set("Cache-Control", "private, max-age=31536000")
	}
	h.Set("ETag", `"`+img.Name+`"`)
	h.Set("Content-Security-Policy", imageCSP)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(img.Data))
}

// untilCameraStep is how long until the next cameraEvery step begins, and
// a camera picture's address changes: a moment after, so the step has
// turned.
func untilCameraStep(now time.Time) time.Duration {
	return time.Unix(0, (cameraStep(now)+1)*int64(cameraEvery)).Sub(now) + 50*time.Millisecond
}

// cameraStep is the number of the cameraEvery step that now is in: a
// camera picture's address changes with it.
func cameraStep(now time.Time) int64 {
	return now.UnixNano() / int64(cameraEvery)
}

// entityDomain is an entity id's domain: camera for camera.driveway.
func entityDomain(id string) string {
	d, _, _ := strings.Cut(id, ".")
	return d
}

// emitPicture sends the picture in slot id its image's address as it is
// now, unless the stream sent it that one last (sent, by slot); false if
// the stream has gone.
func (s *Server) emitPicture(emit func(event, frag string) bool, ix *index, id string, sent map[string]string) bool {
	pc, ok := ix.picByID[id]
	if !ok {
		return true
	}
	v := newPictureView("", pc, nil)
	v.ID = id
	v.Src = s.pictureSrc(pc.Entity, time.Now())
	v.Sized = entityDomain(pc.Entity) == "camera"
	if last, ok := sent[id]; ok && last == v.Src {
		return true
	}
	sent[id] = v.Src
	frag, err := s.render.FragmentHTML("picture-image", v)
	if err != nil {
		s.log.Error("render picture", "err", err)
		return true
	}
	return emit(id, frag)
}

// pictureExt is the file extension of the type of picture Home Assistant
// sent: as its Content-Type says, or as its content looks.
func pictureExt(f ha.File) string {
	t, _, _ := strings.Cut(f.Type, ";")
	t = strings.TrimSpace(t)
	if !strings.HasPrefix(t, "image/") {
		t = http.DetectContentType(f.Data)
	}
	switch t {
	case "image/svg+xml":
		return ".svg"
	case "image/png":
		return ".png"
	case "image/jpeg":
		return ".jpg"
	case "image/gif":
		return ".gif"
	case "image/webp":
		return ".webp"
	}
	return ""
}

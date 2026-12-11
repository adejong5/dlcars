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

// entityPics are the entity pictures fetched last, by entity id.
type entityPics struct {
	mu   sync.Mutex
	pics map[string]*entityPic
}

// entityPic is an entity's picture as fetched last; its mu is held while
// one is fetched, so requests for it wait for that one.
type entityPic struct {
	mu   sync.Mutex
	ref  string // the address it came from
	img  *site.Image
	etag string
	at   time.Time
}

// pictureRef is where Home Assistant serves an entity's picture, from the
// server's own access: an image entity's or a camera's proxy, which takes
// the server's token (entity_picture carries one for a browser, which
// changes), or a person's entity_picture, a path on Home Assistant. "":
// it has none a console can be given (a person's photo from elsewhere).
func pictureRef(st ha.State) string {
	switch entityDomain(st.EntityID) {
	case "camera":
		return "/api/camera_proxy/" + st.EntityID
	case "image":
		return "/api/image_proxy/" + st.EntityID
	}
	ref, _ := st.Attributes["entity_picture"].(string)
	if !strings.HasPrefix(ref, "/") || strings.HasPrefix(ref, "//") {
		return ""
	}
	return ref
}

// pictureSrc is the address a page gives an entity's picture: one that
// changes with the picture, so a browser asks again when it may have
// changed and keeps it until then. "": the entity has none to show.
func (s *Server) pictureSrc(entity string, now time.Time) string {
	st, ok := s.src.State(entity)
	if !ok || st.State == "unavailable" || st.State == "unknown" {
		return ""
	}
	ref := pictureRef(st)
	if ref == "" {
		return ""
	}
	pic, _ := st.Attributes["entity_picture"].(string)
	key := ref + "\x00" + pic + "\x00" + st.State + "\x00" + st.LastUpdated.String()
	if entityDomain(entity) == "camera" {
		key += "\x00" + strconv.FormatInt(now.Unix()/int64(cameraEvery/time.Second), 10)
	}
	sum := sha256.Sum256([]byte(key))
	return "_/picture/" + url.PathEscape(entity) + "?v=" + hex.EncodeToString(sum[:4])
}

// entityPicture fetches entity's picture from Home Assistant, or gives the
// copy fetched last if it is fresh: a camera's younger than half of
// cameraEvery, any other's younger than cameraEvery. Home Assistant says
// whether a copy kept is still current (an ETag).
func (s *Server) entityPicture(ctx context.Context, entity string) (*site.Image, error) {
	st, ok := s.src.State(entity)
	if !ok {
		return nil, errors.New("no such entity")
	}
	ref := pictureRef(st)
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
	p := s.pics.pics[entity]
	if p == nil {
		p = &entityPic{}
		s.pics.pics[entity] = p
	}
	s.pics.mu.Unlock()

	p.mu.Lock()
	defer p.mu.Unlock()
	fresh := cameraEvery // others: a version changes with the entity, so ask whether it changed no more often
	if entityDomain(entity) == "camera" {
		fresh = cameraEvery / 2
	}
	if p.img != nil && p.ref == ref && time.Since(p.at) < fresh {
		return p.img, nil
	}
	etag := p.etag
	if p.ref != ref {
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
	p.ref, p.img, p.etag, p.at = ref, img, got.ETag, time.Now()
	return img, nil
}

// handleEntityPicture serves an entity's picture, /<site>/_/picture/<entity>,
// to the consoles of a site that shows it in a picture. Its address
// carries a version (pictureSrc); a browser asks again for the same one
// and gets "not modified".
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
	img, err := s.entityPicture(r.Context(), entity)
	if err != nil {
		s.log.Warn("picture", "entity", entity, "err", err)
		http.Error(w, fmt.Sprintf("picture of %s: %v", entity, err), http.StatusBadGateway)
		return
	}
	h := w.Header()
	h.Set("Content-Type", img.Type)
	h.Set("Cache-Control", "private, max-age=31536000")
	h.Set("ETag", `"`+img.Name+`"`)
	h.Set("Content-Security-Policy", imageCSP)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(img.Data))
}

// entityDomain is an entity id's domain: camera for camera.driveway.
func entityDomain(id string) string {
	d, _, _ := strings.Cut(id, ".")
	return d
}

// emitPicture sends the picture in slot id its image's address as it is
// now; false if the stream has gone.
func (s *Server) emitPicture(emit func(event, frag string) bool, ix *index, id string) bool {
	pc, ok := ix.picByID[id]
	if !ok {
		return true
	}
	v := newPictureView("", pc, nil)
	v.Src = s.pictureSrc(pc.Entity, time.Now())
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

package ha

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
)

// Files is a source that fetches files Home Assistant's web server serves to
// browsers: a file in its www folder (/local/...), or an entity's picture
// (its entity_picture, which carries its own access token).
type Files interface {
	// File fetches ref, a path with an optional query, from Home
	// Assistant's web server, up to max bytes. Given the ETag of the copy
	// the caller has, it returns ErrNotModified if that is still current.
	File(ctx context.Context, ref, etag string, max int64) (File, error)
}

// File is a file Home Assistant served: its bytes, content type and ETag
// ("" if it gave none).
type File struct {
	Data       []byte
	Type, ETag string
}

// ErrNotModified is File's answer when the caller's copy is current.
var ErrNotModified = errors.New("not modified")

// fileClient fetches files, verifying Home Assistant's certificate over
// HTTPS as the WebSocket connection does. It doesn't follow a redirect:
// a file is where Home Assistant serves it, and a request for one carries
// an entity's token in its address.
var fileClient = &http.Client{
	Timeout:       15 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// File fetches ref from Home Assistant's web server, at HTTPBase.
func (c *LiveClient) File(ctx context.Context, ref, etag string, max int64) (File, error) {
	if c.HTTPBase == "" {
		return File{}, errors.New("Home Assistant's web address isn't known")
	}
	return FetchFile(ctx, c.HTTPBase, ref, etag, max)
}

// FetchFile is File against Home Assistant's web server at base: a one-off
// fetch, as the check command makes. It sends no credentials: a file that
// needs them carries its own in ref, as an entity's picture does (its
// entity_picture's token), so its errors leave out ref's query.
func FetchFile(ctx context.Context, base, ref, etag string, max int64) (File, error) {
	if !strings.HasPrefix(ref, "/") || strings.HasPrefix(ref, "//") {
		return File{}, fmt.Errorf("%s: not a path on Home Assistant's web server", withoutQuery(ref))
	}
	u, err := url.Parse(base)
	if err != nil {
		return File{}, err
	}
	p, q, _ := strings.Cut(ref, "?")
	u.Path, u.RawPath, u.RawQuery = p, "", q // the path escaped as it is sent: Home Assistant gets it checked
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return File{}, fmt.Errorf("%s: %w", withoutQuery(ref), withoutURL(err))
	}
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	resp, err := fileClient.Do(req)
	if err != nil {
		return File{}, fmt.Errorf("asking Home Assistant for %s: %w", withoutQuery(ref), withoutURL(err))
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotModified && etag != "":
		return File{}, ErrNotModified
	case resp.StatusCode != http.StatusOK:
		return File{}, fmt.Errorf("Home Assistant answered %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, max+1))
	if err != nil {
		return File{}, err
	}
	if int64(len(data)) > max {
		return File{}, fmt.Errorf("larger than %d MB", max>>20)
	}
	return File{Data: data, Type: resp.Header.Get("Content-Type"), ETag: resp.Header.Get("ETag")}, nil
}

// File, in the mock, is a picture made up for ref: for a file in the www
// folder, one of the type its extension names (an SVG naming the file, or
// a raster of stripes), and for an entity's picture, a PNG whose stripes
// move each minute, so a refresh shows. Anything else isn't there.
func (m *MockSource) File(_ context.Context, ref, etag string, _ int64) (File, error) {
	p, _, _ := strings.Cut(ref, "?")
	var f File
	switch {
	case strings.HasPrefix(p, "/local/"):
		f = mockPicture(p, path.Ext(p), 0)
	case strings.HasPrefix(p, "/api/image_proxy/") || strings.HasPrefix(p, "/api/camera_proxy/"):
		// as Home Assistant's, only with the entity's token
		if q, _ := url.ParseQuery(strings.SplitN(ref+"?", "?", 2)[1]); q.Get("token") == "" {
			return File{}, errors.New("Home Assistant answered 401 Unauthorized")
		}
		f = mockPicture(p, ".png", int(time.Now().Unix()/60))
	default:
		return File{}, errors.New("Home Assistant answered 404 Not Found")
	}
	if f.Data == nil {
		return File{}, errors.New("Home Assistant answered 404 Not Found")
	}
	sum := sha256.Sum256(f.Data)
	f.ETag = fmt.Sprintf(`"%x"`, sum[:8])
	if etag == f.ETag {
		return File{}, ErrNotModified
	}
	return f, nil
}

// mockPicture is a placeholder picture for p, of the type ext names; shift
// moves its stripes.
func mockPicture(p, ext string, shift int) File {
	switch strings.ToLower(ext) {
	case ".svg":
		name := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(path.Base(p))
		svg := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 320 180">` +
			`<rect x="4" y="4" width="312" height="172" rx="16" fill="none" stroke="#99ccff" stroke-width="4"/>` +
			`<text x="160" y="98" fill="#ff9900" font-family="Antonio, 'Arial Narrow', 'Avenir Next Condensed', 'Roboto Condensed', sans-serif-condensed, 'Bahnschrift Condensed', 'Liberation Sans Narrow', 'Nimbus Sans Narrow', 'Piboto Condensed', 'Ubuntu Condensed', 'DejaVu Sans Condensed', sans-serif" font-stretch="condensed" font-size="20" text-anchor="middle">` + name + `</text></svg>`
		return File{Data: []byte(svg), Type: "image/svg+xml"}
	case ".png", ".jpg", ".jpeg", ".gif":
	default:
		return File{}
	}
	img := image.NewPaletted(image.Rect(0, 0, 320, 180), color.Palette{
		color.RGBA{0x99, 0xcc, 0xff, 0xff}, color.RGBA{0xff, 0x99, 0x00, 0xff}, color.RGBA{0xcc, 0x99, 0xff, 0xff}, color.Black})
	for y := 0; y < 180; y++ {
		for x := 0; x < 320; x++ {
			img.SetColorIndex(x, y, uint8(((x+y)/40+shift)%4))
		}
	}
	var buf bytes.Buffer
	var ctype string
	switch strings.ToLower(ext) {
	case ".png":
		png.Encode(&buf, img)
		ctype = "image/png"
	case ".gif":
		gif.Encode(&buf, img, nil)
		ctype = "image/gif"
	default:
		jpeg.Encode(&buf, img, nil)
		ctype = "image/jpeg"
	}
	return File{Data: buf.Bytes(), Type: ctype}
}

// withoutQuery is ref without its query, which may hold a token.
func withoutQuery(ref string) string {
	p, _, _ := strings.Cut(ref, "?")
	return p
}

// withoutURL is err without the address a *url.Error names, query and all.
func withoutURL(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}

package render

// Static files and their caching. The embedded files have no modification
// time, so each is given an ETag, its content's hash, instead. Pages link
// them under a directory named for the hash of every file together, and of
// the stylesheets as sized.go resolves them for a few screens (StaticDir,
// SizedDir), which a browser may keep for a year: a release that changes
// any file, or what the resolver makes of one, changes the directory. The same files without the
// directory, and under a directory of another release, are revalidated on
// each use. Text files are also kept gzipped, for browsers that accept it.

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"
)

// contentTypes are the static files' types, by extension. Go's own table
// has no fonts, and a server image has no mime.types to add them; the
// tests check every static file's extension is here.
var contentTypes = map[string]string{
	".css":   "text/css; charset=utf-8",
	".js":    "text/javascript; charset=utf-8",
	".svg":   "image/svg+xml",
	".png":   "image/png",
	".woff":  "font/woff",
	".woff2": "font/woff2",
	".txt":   "text/plain; charset=utf-8",
}

// contentType is a static file's type: by its extension, or else what its
// bytes look like.
func contentType(name string, data []byte) string {
	if t, ok := contentTypes[path.Ext(name)]; ok {
		return t
	}
	return http.DetectContentType(data)
}

// versionScreens are screens the stylesheets are resolved for in the
// version, among them one in each of the sheets' height steps and most of
// their width steps: a change to the resolver changes what it makes of one
// of them, and so the directory, though no file changed.
var versionScreens = [][2]int{
	{1920, 1080}, {1400, 1200}, {1366, 768}, {1280, 1024}, {1024, 600},
	{900, 1000}, {800, 480}, {700, 900}, {390, 844},
}

// asset is a static file ready to serve.
type asset struct {
	data  []byte
	gz    []byte // nil when gzip doesn't make it smaller
	etag  string // quoted
	ctype string
}

var (
	assets  = map[string]*asset{} // by name under static/
	version string                // the hash of every file, naming their directory
)

func init() {
	names, err := fs.Glob(staticFS, "static/*")
	if err != nil {
		panic(err) // embedded; cannot fail at runtime
	}
	sort.Strings(names)
	files := map[string][]byte{}
	for _, n := range names {
		data, err := fs.ReadFile(staticFS, n)
		if err != nil {
			panic(err)
		}
		name := strings.TrimPrefix(n, "static/")
		files[name] = data
		assets[name] = newAsset(data, contentType(name, data))
	}
	version = staticVersion(files, ResolveCSS)
}

// staticVersion is the hash of the files, by name, and of each stylesheet
// as resolve makes it for each of versionScreens.
func staticVersion(files map[string][]byte, resolve func(css string, w, h int) (string, error)) string {
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	all := sha256.New()
	for _, n := range names {
		all.Write([]byte(n))
		all.Write([]byte{0})
		all.Write(files[n])
		if path.Ext(n) != ".css" {
			continue
		}
		for _, sc := range versionScreens {
			css, err := resolve(string(files[n]), sc[0], sc[1])
			if err != nil {
				css = err.Error()
			}
			all.Write([]byte{0})
			all.Write([]byte(css))
		}
	}
	return hex.EncodeToString(all.Sum(nil))[:12]
}

// newAsset hashes data and, for text, gzips it.
func newAsset(data []byte, ctype string) *asset {
	sum := sha256.Sum256(data)
	a := &asset{data: data, etag: `"` + hex.EncodeToString(sum[:8]) + `"`, ctype: ctype}
	if compressible(ctype) {
		var b bytes.Buffer
		zw, _ := gzip.NewWriterLevel(&b, gzip.BestCompression)
		zw.Write(data)
		zw.Close()
		if b.Len() < len(data) {
			a.gz = b.Bytes()
		}
	}
	return a
}

func compressible(ctype string) bool {
	return strings.HasPrefix(ctype, "text/") || strings.HasPrefix(ctype, "image/svg") ||
		strings.Contains(ctype, "javascript")
}

// StaticDir is the static directory, relative to the page's base, that pages
// link: named for this release's files, so browsers keep what they fetch
// from it.
func StaticDir() string { return "_/static/v" + version + "/" }

// versionSeg is a release's directory under /_/static/.
var versionSeg = regexp.MustCompile(`^v[0-9a-f]{12}$`)

// serveAsset answers with a, gzipped if the browser takes it. A file under
// this release's directory may be kept for a year; any other is revalidated
// with its ETag.
func serveAsset(w http.ResponseWriter, r *http.Request, a *asset, current bool) {
	h := w.Header()
	if current {
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		h.Set("Cache-Control", "no-cache")
	}
	h.Set("Content-Type", a.ctype)
	body, etag := a.data, a.etag
	if a.gz != nil {
		h.Add("Vary", "Accept-Encoding")
		if AcceptsGzip(r) {
			body, etag = a.gz, strings.TrimSuffix(a.etag, `"`)+`-gz"`
			h.Set("Content-Encoding", "gzip")
		}
	}
	h.Set("ETag", etag)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(body))
}

// AcceptsGzip reports whether the request's Accept-Encoding names gzip
// (without refusing it with q=0).
func AcceptsGzip(r *http.Request) bool {
	for _, part := range strings.Split(r.Header.Get("Accept-Encoding"), ",") {
		coding, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		if strings.EqualFold(strings.TrimSpace(coding), "gzip") {
			q := strings.ReplaceAll(params, " ", "")
			return q != "q=0" && q != "q=0.0" && q != "q=0.00" && q != "q=0.000"
		}
	}
	return false
}

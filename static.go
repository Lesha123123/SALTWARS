package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"
)

// All static resources come from the embedded FS. Compute representations and
// tags once, before opening the server, not on every player's first GET.
type webAsset struct {
	data, zip                  []byte
	mime, identityTag, gzipTag string
	lazy                       *lazyAtlasAsset
}

// The browser only requests atlas media from the standalone encyclopedia.
// Keep paths and per-file tags, not decoded/copied poster bytes, in server RAM.
// Embedded FS is immutable; the first request hashes that one file.
type lazyAtlasAsset struct {
	source fs.FS
	name   string
	mime   string
	once   sync.Once
	tag    string
	err    error
}

func atlasPosterPath(name string) bool {
	// Atlas-only skin layers share the existing immutable lazy media path.
	// Other nested asset directories and non-WebP files are unchanged.
	dir := path.Dir(name)
	return (dir == "assets/atlas" || dir == "assets/atlas/ostov-v4" ||
		dir == "assets/atlas/research-art" || dir == "assets/atlas/object-icons" ||
		dir == "assets/atlas/race-scenes/forge" || dir == "assets/atlas/race-scenes/drift" || dir == "assets/atlas/race-scenes/prism" || dir == "assets/atlas/race-scenes/bastion") &&
		path.Ext(name) == ".webp" && fs.ValidPath(name)
}

// Catalog SVG marks are atlas-only and can use the same lazy immutable
// transport. No paths outside this directory or generic SVG behavior change.
func atlasCatalogIconPath(name string) bool {
	return fs.ValidPath(name) && ((path.Dir(name) == "assets/atlas/catalog-icons" && path.Ext(name) == ".svg") || (path.Dir(name) == "assets/research-icons" && path.Ext(name) == ".webp"))
}

func atlasLazyMediaType(name string) string {
	switch {
	case atlasPosterPath(name) || (atlasCatalogIconPath(name) && path.Ext(name) == ".webp"):
		return "image/webp"
	case atlasCatalogIconPath(name):
		return "image/svg+xml"
	default:
		return ""
	}
}

func (a *lazyAtlasAsset) serve(w http.ResponseWriter, r *http.Request) {
	f, err := a.source.Open(a.name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	reader, seekable := f.(io.ReadSeeker)
	if !seekable {
		// embed.FS files implement ReadSeeker; support alternate immutable test FS.
		body, e := io.ReadAll(f)
		if e != nil {
			http.NotFound(w, r)
			return
		}
		reader = bytes.NewReader(body)
	}
	a.once.Do(func() {
		h := sha256.New()
		_, a.err = io.Copy(h, reader)
		if a.err == nil {
			a.tag = `"` + hex.EncodeToString(h.Sum(nil)) + `"`
		}
	})
	if a.err != nil {
		http.NotFound(w, r)
		return
	}
	if _, err = reader.Seek(0, io.SeekStart); err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", a.mime)
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("ETag", a.tag)
	http.ServeContent(w, r, a.name, time.Time{}, reader)
}

// Both graphic variants are immutable paths. Keep the high assets lazy too:
// a host playing in Lite does not copy or hash Full textures at startup.
func gameVisualMediaType(name string) string {
	if !fs.ValidPath(name) {
		return ""
	}
	if path.Dir(name) == "assets/visual" {
		switch path.Ext(name) {
		case ".png":
			return "image/png"
		case ".webp":
			return "image/webp"
		}
	}
	switch name {
	case "assets/marten.webp", "assets/velt.webp", "assets/iris.webp", "assets/ostov.webp", "assets/menu-vortex.webp":
		return "image/webp"
	}
	return ""
}

// Existing checked Lite art is embedded once from its canonical source.
// The public names never overlap the Full originals or permit traversal.
func addLiteAssets(out map[string]webAsset, source fs.FS) {
	for _, spec := range []struct{ root, public string }{
		{"art/lite", "assets/lite/"},
		{"art/atlas-mobile", "assets/lite/atlas/"},
	} {
		_ = fs.WalkDir(source, spec.root, func(name string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || path.Ext(name) != ".webp" || !fs.ValidPath(name) {
				return nil
			}
			relative := strings.TrimPrefix(name, spec.root+"/")
			if !fs.ValidPath(relative) {
				return nil
			}
			public := spec.public + relative
			out[public] = webAsset{mime: "image/webp", lazy: &lazyAtlasAsset{source: source, name: name, mime: "image/webp"}}
			return nil
		})
	}
}

func tagFor(body []byte) string {
	h := sha256.Sum256(body)
	return "\"" + hex.EncodeToString(h[:]) + "\""
}
func precacheAssets(source fs.FS) map[string]webAsset {
	out := map[string]webAsset{}
	_ = fs.WalkDir(source, ".", func(name string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() {
			return nil
		}
		mime := atlasLazyMediaType(name)
		if mime == "" {
			mime = gameVisualMediaType(name)
		}
		if mime != "" {
			out[name] = webAsset{mime: mime, lazy: &lazyAtlasAsset{source: source, name: name, mime: mime}}
			return nil
		}
		body, e := fs.ReadFile(source, name)
		if e != nil {
			return nil
		}
		asset := webAsset{data: body, identityTag: tagFor(body)}
		var compressible bool
		switch strings.ToLower(path.Ext(name)) {
		case ".js", ".mjs":
			asset.mime = "text/javascript; charset=utf-8"
			compressible = true
		case ".html":
			asset.mime = "text/html; charset=utf-8"
			compressible = true
		case ".css":
			asset.mime = "text/css; charset=utf-8"
			compressible = true
		case ".png":
			asset.mime = "image/png"
		case ".svg":
			asset.mime = "image/svg+xml"
			compressible = true
		case ".txt":
			asset.mime = "text/plain; charset=utf-8"
			compressible = true
		case ".ttf":
			asset.mime = "font/ttf"
			compressible = true
		case ".woff2":
			asset.mime = "font/woff2"
		}
		if compressible {
			var zipper bytes.Buffer
			z, _ := gzip.NewWriterLevel(&zipper, gzip.BestCompression)
			_, err := z.Write(body)
			if e := z.Close(); err == nil && e == nil && zipper.Len()+32 < len(body) {
				asset.zip = zipper.Bytes()
				asset.gzipTag = tagFor(asset.zip)
			}
		}
		out[name] = asset
		return nil
	})
	return out
}

func (s *webServer) static(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" && r.Method != "HEAD" {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "Допустимы только GET и HEAD.", http.StatusMethodNotAllowed)
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/")
	switch name {
	case "":
		name = "index.html"
	case "encyclopedia":
		name = "encyclopedia.html"
	case "encyclopedia/":
		// Relative CSS, JS and atlas URLs also work when this same page is
		// exported to a project subdirectory by the static generator.
		target := "/encyclopedia"
		if r.URL.RawQuery != "" {
			target += "?" + r.URL.RawQuery
		}
		http.Redirect(w, r, target, http.StatusPermanentRedirect)
		return
	}
	a, ok := s.assets[name]
	if !ok {
		http.NotFound(w, r)
		return
	}
	if a.lazy != nil {
		a.lazy.serve(w, r)
		return
	}
	body, etag := a.data, a.identityTag
	if len(a.zip) > 0 {
		w.Header().Set("Vary", "Accept-Encoding")
		// Byte ranges apply to the identity resource. A stale If-Range validator
		// then falls back to a normal full response without mixing gzip offsets.
		if r.Header.Get("Range") == "" && acceptGzip(strings.Join(r.Header.Values("Accept-Encoding"), ",")) {
			body, etag = a.zip, a.gzipTag
			w.Header().Set("Content-Encoding", "gzip")
			// ServeContent skips calculating this header when Content-Encoding is
			// already set, so provide the exact encoded byte length for GET and HEAD.
			w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		}
	}
	if a.mime != "" {
		w.Header().Set("Content-Type", a.mime)
	}
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("ETag", etag)
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(body))
}

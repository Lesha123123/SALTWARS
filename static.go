package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"
)

// All static resources come from the embedded FS. Compute representations and
// tags once, before opening the server, not on every player's first GET.
type webAsset struct {
	data, zip                  []byte
	mime, identityTag, gzipTag string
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

package main

import (
	"bytes"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type countedAtlasFS struct {
	fs.FS
	atlasOpens int
}

func (f *countedAtlasFS) Open(name string) (fs.File, error) {
	if atlasPosterPath(name) {
		f.atlasOpens++
	}
	return f.FS.Open(name)
}

func TestAtlasMediaLazyStatic(t *testing.T) {
	source, err := fs.Sub(embedded, "web")
	if err != nil {
		t.Fatal(err)
	}
	traced := &countedAtlasFS{FS: source}
	assets := precacheAssets(traced)
	var count, total int64
	var first string
	for name, a := range assets {
		if !atlasPosterPath(name) {
			continue
		}
		count++
		st, e := fs.Stat(source, name)
		if e != nil {
			t.Fatal(e)
		}
		total += st.Size()
		if a.lazy == nil || a.data != nil || a.zip != nil || a.identityTag != "" || a.gzipTag != "" || a.lazy.tag != "" {
			t.Fatalf("eager asset %s", name)
		}
		if strings.Contains(name, "cinematic-drift-heavy") {
			first = name
		}
	}
	if count < 55 || first == "" || traced.atlasOpens != 0 {
		t.Fatalf("initial assets=%d opens=%d first=%s", count, traced.atlasOpens, first)
	}
	s := &webServer{assets: assets}
	req := func(method, path string, headers map[string]string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, nil)
		for k, v := range headers {
			r.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		s.static(w, r)
		return w
	}
	for _, path := range []string{"/", "/app.js", "/net.js", "/game.js", "/game-world.js", "/game.css", "/lobby.css"} {
		w := req("GET", path, nil)
		if w.Code != 200 || bytes.Contains(w.Body.Bytes(), []byte("assets/atlas/")) {
			t.Fatalf("root asset references atlas %s status=%d", path, w.Code)
		}
	}
	for _, path := range []string{"/encyclopedia", "/encyclopedia.js", "/encyclopedia.css", "/atlas-media.js"} {
		w := req("GET", path, nil)
		if w.Code != 200 {
			t.Fatal(path, w.Code)
		}
		if path == "/encyclopedia" && bytes.Contains(w.Body.Bytes(), []byte(`id="encyclopedia-data"`)) {
			t.Fatal("embedded catalog in live shell")
		}
	}
	if traced.atlasOpens != 0 {
		t.Fatal("media opened before targeted request", traced.atlasOpens)
	}
	expected, e := fs.ReadFile(source, first)
	if e != nil {
		t.Fatal(e)
	}
	tag := tagFor(expected)
	got := req("GET", "/"+first, nil)
	if got.Code != 200 || got.Header().Get("ETag") != tag || got.Header().Get("Content-Type") != "image/webp" || !bytes.Equal(got.Body.Bytes(), expected) {
		t.Fatal("poster GET bytes/type/tag")
	}
	if assets[first].lazy.tag != tag || assets[first].data != nil || assets[first].zip != nil {
		t.Fatal("media cache retained bytes or lost tag")
	}
	head := req("HEAD", "/"+first, nil)
	if head.Code != 200 || head.Body.Len() != 0 || head.Header().Get("ETag") != tag {
		t.Fatal("HEAD")
	}
	cache := req("GET", "/"+first, map[string]string{"If-None-Match": tag})
	if cache.Code != 304 || cache.Body.Len() != 0 {
		t.Fatal("If-None-Match")
	}
	part := req("GET", "/"+first, map[string]string{"Range": "bytes=0-15"})
	if part.Code != 206 || !bytes.Equal(part.Body.Bytes(), expected[:16]) {
		t.Fatal("range")
	}
	for _, path := range []string{"/assets/atlas/nonexistent.webp", "/assets/atlas/../mark.svg", "/assets/atlas/unlisted/abc.webp"} {
		if w := req("GET", path, nil); w.Code != 404 {
			t.Fatal(path, w.Code)
		}
	}
	if w := req(http.MethodPost, "/"+first, nil); w.Code != 405 {
		t.Fatal("POST", w.Code)
	}
	if traced.atlasOpens != 4 {
		t.Fatal("unexpected media opens", traced.atlasOpens)
	}
	for name, a := range assets {
		if a.lazy != nil && name != first && a.lazy.tag != "" {
			t.Fatal("unrequested asset hashed", name)
		}
	}
	t.Logf("%d lazy assets, %d bytes not read/copied/hashed at host start; one requested poster=%d B; normal root=0 atlas opens", count, total, len(expected))
}

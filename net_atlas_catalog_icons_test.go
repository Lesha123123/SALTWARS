package main

import (
	"bytes"
	"io/fs"
	"net/http/httptest"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

type countedCatalogIconFS struct {
	fs.FS
	iconOpens int
}

func (f *countedCatalogIconFS) Open(name string) (fs.File, error) {
	if atlasCatalogIconPath(name) {
		f.iconOpens++
	}
	return f.FS.Open(name)
}
func TestAtlasCatalogIconsLazyStatic(t *testing.T) {
	src, err := fs.Sub(embedded, "web")
	if err != nil {
		t.Fatal(err)
	}
	css, err := fs.ReadFile(src, "encyclopedia.css")
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, v := range regexp.MustCompile(`\./assets/(?:atlas/catalog-icons/logo-[a-z]+\.svg|research-icons/[a-z0-9_-]+\.webp)`).FindAll(css, -1) {
		names[string(v[2:])] = true
	}
	if len(names) != 21 {
		t.Fatal("4 logos+17 icons", len(names))
	}
	// Exact 4.4.0 lock: 14 prior research glyphs and 4 logos unchanged;
	// Hatch/Flesh/Ridge are the three expressly authorized adaptations:
	// every byte, every asset length, and the total size must match.
	lock, err := os.ReadFile("art/atlas-catalog-icons-SHA256SUMS.txt")
	if err != nil || tagFor(lock) != `"7f76e99a36693e375448f33c3f981cf0dda6b4621569ad5ab1a9c369cbc6dc01"` {
		t.Fatal("missing or changed approved SVG lock", err)
	}
	type lockedIcon struct {
		hash string
		size int
	}
	locked := map[string]lockedIcon{}
	for _, row := range strings.Split(strings.TrimSpace(string(lock)), "\n") {
		fields := strings.Fields(row)
		if len(fields) != 3 || len(fields[0]) != 64 || !names[fields[2]] || locked[fields[2]].size != 0 {
			t.Fatal("invalid SVG lock row", row)
		}
		size, e := strconv.Atoi(fields[1])
		if e != nil || size <= 0 {
			t.Fatal("invalid SVG size", row)
		}
		locked[fields[2]] = lockedIcon{fields[0], size}
	}
	if len(locked) != 21 {
		t.Fatal("approved icon count", len(locked))
	}
	tracked := &countedCatalogIconFS{FS: src}
	assets := precacheAssets(tracked)
	count, total := 0, 0
	for k, v := range assets {
		if !atlasCatalogIconPath(k) {
			continue
		}
		st, e := fs.Stat(src, k)
		if e != nil {
			t.Fatal(e)
		}
		if !names[k] || int(st.Size()) != locked[k].size || v.lazy == nil || v.lazy.mime != atlasLazyMediaType(k) || v.data != nil || v.zip != nil || v.lazy.tag != "" || v.identityTag != "" {
			t.Fatal("unreferenced or eagerly loaded icon", k)
		}
		count++
		total += int(st.Size())
	}
	if count != 21 || total != 218530 || tracked.iconOpens != 0 {
		t.Fatal("icon startup/budget", count, total, tracked.iconOpens)
	}
	s := &webServer{assets: assets}
	req := func(method, path string, etag string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, path, nil)
		if etag != "" {
			r.Header.Set("If-None-Match", etag)
		}
		s.static(w, r)
		return w
	}
	for _, p := range []string{"/", "/app.js", "/net.js", "/game.js", "/game-world.js", "/game.css", "/lobby.css"} {
		w := req("GET", p, "")
		if w.Code != 200 || bytes.Contains(w.Body.Bytes(), []byte("catalog-icons/")) {
			t.Fatal("game scope", p, w.Code)
		}
	}
	for _, p := range []string{"/encyclopedia", "/encyclopedia.css", "/encyclopedia.js"} {
		if w := req("GET", p, ""); w.Code != 200 {
			t.Fatal("atlas route", p, w.Code)
		}
	}
	if tracked.iconOpens != 0 {
		t.Fatal("catalog icon opened before a targeted request")
	}
	for name := range names {
		expected, e := fs.ReadFile(src, name)
		if e != nil {
			t.Fatal(e)
		}
		got := req("GET", "/"+name, "")
		tag := tagFor(expected)
		if tag != `"`+locked[name].hash+`"` || len(expected) != locked[name].size {
			t.Fatal("approved SVG bytes changed", name)
		}
		if got.Code != 200 || got.Header().Get("Content-Type") != atlasLazyMediaType(name) || got.Header().Get("ETag") != tag || !bytes.Equal(got.Body.Bytes(), expected) || assets[name].data != nil {
			t.Fatal("actual icon body/type/tag", name)
		}
		if w := req("HEAD", "/"+name, ""); w.Code != 200 || w.Body.Len() != 0 || w.Header().Get("ETag") != tag {
			t.Fatal("HEAD", name)
		}
		if w := req("GET", "/"+name, tag); w.Code != 304 || w.Body.Len() != 0 {
			t.Fatal("ETag", name)
		}
	}
	for _, path := range []string{"/assets/atlas/catalog-icons/not-listed.svg", "/assets/atlas/catalog-icons/not-listed.webp", "/assets/atlas/catalog-icons/subdir/not-listed.svg"} {
		if w := req("GET", path, ""); w.Code != 404 {
			t.Fatal("unlisted", path, w.Code)
		}
	}
	t.Logf("4 unchanged logos +14 unchanged glyphs +3 approved evolution adaptations, %d locked bytes, no eager media opens or root references, exact GET/HEAD/304", total)
}

package main

import (
	"bytes"
	"io/fs"
	"net/http/httptest"
	"path"
	"regexp"
	"testing"
)

// The V4 skin's reusable layers are standalone atlas media. They do not
// join the approved poster set or load into the game's root page/cache.
func TestOstovAtlasThemeLazyMedia(t *testing.T) {
	source, err := fs.Sub(embedded, "web")
	if err != nil {
		t.Fatal(err)
	}
	// The same V4 layers are now split between the base theme and the
	// composed scene stylesheet. Keep their full lazy/size/HTTP witness.
	styles := map[string][]byte{}
	named := map[string]bool{}
	pattern := regexp.MustCompile(`\./assets/atlas/ostov-v4/[a-z0-9-]+\.webp`)
	for _, file := range []string{"encyclopedia.css", "atlas-scene.css"} {
		css, err := fs.ReadFile(source, file)
		if err != nil {
			t.Fatal(err)
		}
		styles[file] = css
		for _, name := range pattern.FindAll(css, -1) {
			named[string(name[2:])] = true
		}
	}
	if len(named) < 4 {
		t.Fatal("missing actual organic layers", len(named))
	}
	traced := &countedAtlasFS{FS: source}
	assets := precacheAssets(traced)
	var count, total int
	for name, a := range assets {
		if path.Dir(name) != "assets/atlas/ostov-v4" {
			continue
		}
		if !named[name] || a.lazy == nil || a.data != nil || a.zip != nil || a.identityTag != "" || a.lazy.tag != "" {
			t.Fatal("unreferenced or preloaded V4 asset", name)
		}
		st, e := fs.Stat(source, name)
		if e != nil {
			t.Fatal(e)
		}
		count++
		total += int(st.Size())
	}
	if count != len(named) || total > 2*1024*1024 || traced.atlasOpens != 0 {
		t.Fatal("theme reference/size/lazy budget", count, len(named), total, traced.atlasOpens)
	}
	server := &webServer{assets: assets}
	req := func(route string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		server.static(w, httptest.NewRequest("GET", route, nil))
		return w
	}
	for _, route := range []string{"/", "/app.js", "/game.js", "/game-world.js", "/game.css", "/lobby.css"} {
		w := req(route)
		if w.Code != 200 || bytes.Contains(w.Body.Bytes(), []byte("/ostov-v4/")) {
			t.Fatal("game root references atlas theme", route, w.Code)
		}
	}
	for file, css := range styles {
		if w := req("/" + file); w.Code != 200 || !bytes.Equal(w.Body.Bytes(), css) {
			t.Fatal("current live stylesheet unavailable", file)
		}
	}
	if traced.atlasOpens != 0 {
		t.Fatal("theme read before a targeted image request")
	}
	for name := range named {
		expected, e := fs.ReadFile(source, name)
		if e != nil {
			t.Fatal(e)
		}
		got := req("/" + name)
		if got.Code != 200 || got.Header().Get("Content-Type") != "image/webp" || got.Header().Get("ETag") != tagFor(expected) || !bytes.Equal(got.Body.Bytes(), expected) || assets[name].data != nil {
			t.Fatal("actual layer bytes/type/tag/copy", name)
		}
	}
	if w := req("/assets/atlas/ostov-v4/not-a-file.webp"); w.Code != 404 {
		t.Fatal("unlisted V4 resource exposed", w.Code)
	}
	t.Logf("%d V4 baked layers, %d bytes; zero eager atlas opens, all actual WebP GETs exact, no game-root refs", count, total)
}

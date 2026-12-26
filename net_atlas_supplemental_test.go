package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"net/http/httptest"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

const atlasExtraLock = "328285eca36e8a80ddb6beda64c78898dcce9c3e69f1550dc308efe91d3e2f27"

// All native research images and object portraits are reachable through the
// real immutable asset transport, but cannot bloat game startup or reference
// a stale ID. A media byte lock is separate from the 192px game icon lock.
func TestAtlasSupplementalMedia(t *testing.T) {
	src, err := fs.Sub(embedded, "web")
	if err != nil {
		t.Fatal(err)
	}
	js, err := fs.ReadFile(src, "atlas-media.js")
	if err != nil {
		t.Fatal(err)
	}
	entries := map[string]string{}
	for _, e := range encyclopediaData().Entries {
		entries[e.ID] = e.Category
	}
	if len(entries) != 78 {
		t.Fatalf("canonical IDs: %d", len(entries))
	}
	extra := map[string]string{}
	maps := map[string]map[string]string{}
	for _, kind := range []string{"researchIndex", "objectIndex"} {
		match := regexp.MustCompile("(?m)^const " + kind + "=(.*);$").FindSubmatch(js)
		if len(match) != 2 {
			t.Fatalf("missing %s", kind)
		}
		mapping := map[string]string{}
		if e := json.Unmarshal(match[1], &mapping); e != nil {
			t.Fatal(e)
		}
		want, dir := 17, "research-art"
		if kind == "objectIndex" {
			want, dir = 9, "object-icons"
		}
		if len(mapping) != want {
			t.Fatalf("%s count: %d", kind, len(mapping))
		}
		for id, rel := range mapping {
			category, known := entries[id]
			expected := "./assets/atlas/" + dir + "/" + strings.ReplaceAll(id, ":", "-") + ".webp"
			if !known || (category == "research") != (kind == "researchIndex") || rel != expected {
				t.Fatalf("bad mapping %s (%s)", id, rel)
			}
			if _, dup := extra[rel[2:]]; dup {
				t.Fatal("duplicate resource", rel)
			}
			extra[rel[2:]] = id
		}
		maps[kind] = mapping
	}
	for id, category := range entries {
		if category == "research" && maps["researchIndex"][id] == "" {
			t.Fatal("missing native research", id)
		}
	}
	for _, id := range []string{"prism:siphon", "bastion:bastion_tumor", "bastion:bastion_carrier", "bastion:bastion_larva", "bastion:bastion_cocoon", "bastion:spider_pair", "bastion:yard", "neutral:ore", "neutral:relay"} {
		if maps["objectIndex"][id] == "" {
			t.Fatal("missing item portrait", id)
		}
	}
	var posters map[string]struct {
		Poster string `json:"poster"`
	}
	m := regexp.MustCompile(`(?m)^const index=(.*);$`).FindSubmatch(js)
	if len(m) != 2 || json.Unmarshal(m[1], &posters) != nil {
		t.Fatal("poster index")
	}
	if len(posters) != 71 {
		t.Fatal("poster count", len(posters))
	}
	paths := map[string]bool{}
	for id, v := range posters {
		if _, known := entries[id]; !known {
			t.Fatal("stale poster ID", id)
		}
		paths[v.Poster] = true
	}
	if len(paths) != 70 {
		t.Fatal("distinct poster count", len(paths))
	}
	for id := range entries {
		if posters[id].Poster == "" && maps["researchIndex"][id] == "" {
			t.Fatal("no full-size image", id)
		}
	}
	lock, err := os.ReadFile("art/atlas-440-extra-SHA256SUMS.txt")
	if err != nil || tagFor(lock) != `"`+atlasExtraLock+`"` {
		t.Fatal("invalid supplemental media lock", err)
	}
	tracked := &countedAtlasFS{FS: src}
	server := &webServer{assets: precacheAssets(tracked)}
	r := func(method, path, etag string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		if etag != "" {
			req.Header.Set("If-None-Match", etag)
		}
		w := httptest.NewRecorder()
		server.static(w, req)
		return w
	}
	for name := range extra {
		a, ok := server.assets[name]
		if !ok || a.lazy == nil || a.data != nil || a.zip != nil || a.lazy.tag != "" || a.identityTag != "" {
			t.Fatal("eager or missing", name)
		}
	}
	for _, p := range []string{"/", "/game.js", "/game-world.js", "/game.css", "/encyclopedia", "/atlas-media.js"} {
		w := r("GET", p, "")
		if w.Code != 200 {
			t.Fatal(p, w.Code)
		}
		if !strings.Contains(p, "encyclopedia") && p != "/atlas-media.js" && bytes.Contains(w.Body.Bytes(), []byte("assets/atlas/research-art/")) {
			t.Fatal("game references supplemental art", p)
		}
	}
	if tracked.atlasOpens != 0 {
		t.Fatal("supplemental art eagerly opened", tracked.atlasOpens)
	}
	seen := map[string]bool{}
	for _, row := range strings.Split(strings.TrimSpace(string(lock)), "\n") {
		f := strings.Fields(row)
		if len(f) != 3 || extra[f[2]] == "" || seen[f[2]] {
			t.Fatal("bad lock line", row)
		}
		seen[f[2]] = true
		size, e := strconv.Atoi(f[1])
		if e != nil || size < 1 {
			t.Fatal("bad length", row)
		}
		raw, e := fs.ReadFile(src, f[2])
		if e != nil || len(raw) != size || tagFor(raw) != `"`+f[0]+`"` {
			t.Fatal("resource changed", f[2])
		}
		p := "/" + f[2]
		tag := tagFor(raw)
		w := r("GET", p, "")
		if w.Code != 200 || w.Header().Get("Content-Type") != "image/webp" || w.Header().Get("ETag") != tag || !bytes.Equal(w.Body.Bytes(), raw) {
			t.Fatal("GET", p, w.Code)
		}
		w = r("HEAD", p, "")
		if w.Code != 200 || w.Body.Len() != 0 || w.Header().Get("ETag") != tag {
			t.Fatal("HEAD", p)
		}
		w = r("GET", p, tag)
		if w.Code != 304 || w.Body.Len() != 0 {
			t.Fatal("304", p)
		}
	}
	if len(seen) != len(extra) {
		t.Fatal("incomplete lock")
	}
	for _, p := range []string{"/assets/atlas/research-art/unknown.webp", "/assets/atlas/object-icons/unknown.webp"} {
		if w := r("GET", p, ""); w.Code != 404 {
			t.Fatal("unknown resource", p, w.Code)
		}
	}
	t.Logf("78 IDs full-size coverage, 71 posters/70 unique, 17 native research images + 9 compact object portraits; lazy GET/HEAD/304 verified")
}

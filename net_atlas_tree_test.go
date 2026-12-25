package main

import (
	"io/fs"
	"net/http/httptest"
	"strings"
	"testing"
)

// Atlas-only module and stylesheet are reachable in the live host. This does
// not require a browser or initialize the heavier decorative media.
func TestAtlasBranchTreeStatic(t *testing.T) {
	src, err := fs.Sub(embedded, "web")
	if err != nil {
		t.Fatal(err)
	}
	tracked := &countedAtlasFS{FS: src}
	server := &webServer{assets: precacheAssets(tracked)}
	for _, tc := range []struct{ path, text, mime string }{
		{"/encyclopedia", "./atlas-tree.css", "text/html"},
		{"/encyclopedia.js", "./atlas-tree.js", "javascript"},
		{"/atlas-tree.js", "export function mountBranchTree", "javascript"},
		{"/atlas-tree.css", ".atlas-branch-board", "text/css"},
	} {
		w := httptest.NewRecorder()
		server.static(w, httptest.NewRequest("GET", tc.path, nil))
		if w.Code != 200 || !strings.Contains(w.Body.String(), tc.text) || !strings.Contains(w.Header().Get("Content-Type"), tc.mime) {
			t.Fatalf("%s: status=%d mime=%q", tc.path, w.Code, w.Header().Get("Content-Type"))
		}
	}
	if tracked.atlasOpens != 0 {
		t.Fatal("tree module loaded posters at startup")
	}
	for _, path := range []string{"/", "/app.js", "/game.js", "/game-world.js"} {
		w := httptest.NewRecorder()
		server.static(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 || strings.Contains(w.Body.String(), "atlas-tree.js") {
			t.Fatalf("unexpected game tree dependency %s", path)
		}
	}
}

package main

import (
	"bytes"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAtlasRaceSceneLazyStatic(t *testing.T) {
	source, err := fs.Sub(embedded, "web")
	if err != nil {
		t.Fatal(err)
	}
	traced := &countedAtlasFS{FS: source}
	assets := precacheAssets(traced)
	if traced.atlasOpens != 0 {
		t.Fatal("atlas media opened at startup", traced.atlasOpens)
	}
	count := map[string]int{}
	srv := &webServer{assets: assets}
	for name, a := range assets {
		if !strings.HasPrefix(name, "assets/atlas/race-scenes/") {
			continue
		}
		parts := strings.Split(name, "/")
		if len(parts) != 5 || a.lazy == nil || a.data != nil || a.zip != nil || a.lazy.tag != "" {
			t.Fatal("unexpected or eager new scene", name)
		}
		count[parts[3]]++
		body, err := fs.ReadFile(source, name)
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		srv.static(w, httptest.NewRequest(http.MethodGet, "/"+name, nil))
		if w.Code != 200 || w.Header().Get("Content-Type") != "image/webp" || w.Header().Get("ETag") != tagFor(body) || !bytes.Equal(w.Body.Bytes(), body) {
			t.Fatal("scene bytes/MIME/ETag", name, w.Code)
		}
	}
	for _, f := range []string{"forge", "drift", "prism"} {
		if count[f] < 6 {
			t.Fatal("scene assets missing", f, count[f])
		}
	}
	if count["bastion"] != 1 || len(count) != 4 {
		t.Fatal("unknown scene faction", count)
	}
	t.Logf("All race scene layers exact lazy assets: %v", count)
}

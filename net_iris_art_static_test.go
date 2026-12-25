package main

import (
	"bytes"
	"io/fs"
	"net/http/httptest"
	"os"
	"testing"
)

// Exercises the same embedded asset handler used by the game and by the HUD.
func TestIrisModelAssetRoutes(t *testing.T) {
	web, err := fs.Sub(embedded, "web")
	if err != nil {
		t.Fatal(err)
	}
	handler := newWeb(newHub(), web, map[string]bool{"127.0.0.1": true})
	for _, p := range []string{"/assets/visual/prism.png", "/assets/visual/ultra-prism.png"} {
		want, e := os.ReadFile("web" + p)
		if e != nil {
			t.Fatal(e)
		}
		r := httptest.NewRequest("GET", "http://127.0.0.1"+p, nil)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != 200 || w.Header().Get("Content-Type") != "image/png" || !bytes.Equal(w.Body.Bytes(), want) {
			t.Fatalf("%v: %v %v", p, w.Code, w.Header())
		}
	}
}

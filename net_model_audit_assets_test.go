package main

import (
	"bytes"
	"io"
	"net/http"
	"strings"
	"testing"
)

// The actual embedded HTTP path used by a running Full match. The new shared
// transparent model sheet is served just like other visual assets, and the
// client's cache validator must recognize the exact bytes.
func TestModelAuditAssets(t *testing.T) {
	n := newNetTest(t, false)
	paths := map[string]string{
		"/assets/visual/special-actors.webp":          "web/assets/visual/special-actors.webp",
		"/assets/visual/articulated.webp":             "web/assets/visual/articulated.webp",
		"/assets/visual/ostov-walk.webp":              "web/assets/visual/ostov-walk.webp",
		"/assets/visual/evolution-organs.webp":        "web/assets/visual/evolution-organs.webp",
		"/assets/visual/reservoir-standard.webp":      "web/assets/visual/reservoir-standard.webp",
		"/assets/lite/visual/reservoir-standard.webp": "art/lite/visual/reservoir-standard.webp",
		"/assets/visual/bastion.png":                  "web/assets/visual/bastion.png",
		"/assets/visual/ultra-bastion.png":            "web/assets/visual/ultra-bastion.png",
		"/assets/visual/growth.png":                   "web/assets/visual/growth.png",
		"/assets/visual/sites.png":                    "web/assets/visual/sites.png",
		"/assets/lite/visual/growth.webp":             "art/lite/visual/growth.webp",
		"/assets/lite/visual/sites.webp":              "art/lite/visual/sites.webp",
	}
	for path, source := range paths {
		want, err := embedded.ReadFile(source)
		if err != nil {
			t.Fatal(err)
		}
		q := n.req("GET", path, "", "")
		resp, err := n.client.Do(q)
		if err != nil {
			t.Fatal(err)
		}
		actual, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusOK || !bytes.Equal(actual, want) || resp.Header.Get("ETag") == "" {
			t.Fatalf("locked model bytes not served: %s (%d)", path, resp.StatusCode)
		}
		if strings.HasSuffix(path, ".webp") && resp.Header.Get("Content-Type") != "image/webp" {
			t.Fatalf("unexpected special sprite MIME %q", resp.Header.Get("Content-Type"))
		}
		q = n.req("GET", path, "", "")
		q.Header.Set("If-None-Match", resp.Header.Get("ETag"))
		cached, err := n.client.Do(q)
		if err != nil {
			t.Fatal(err)
		}
		cached.Body.Close()
		if cached.StatusCode != http.StatusNotModified {
			t.Fatalf("cache validation failed: %s", path)
		}
	}
	t.Logf("%d exact shared, Full and Lite model assets served with independent validators", len(paths))
}

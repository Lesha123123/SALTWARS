package main

import (
	"bytes"
	"io"
	"net/http"
	"testing"
)

// The actual embedded HTTP path used by a running Full match. The new shared
// transparent model sheet is served just like other visual assets, and the
// client's cache validator must recognize the exact bytes.
func TestModelAuditAssets(t *testing.T) {
	n := newNetTest(t, false)
	edition, err := embedded.ReadFile("web/edition.js")
	if err != nil {
		t.Fatal(err)
	}
	paths := []string{"/assets/visual/special-actors.webp", "/assets/visual/bastion.png"}
	var omitted []string
	switch string(bytes.TrimSpace(edition)) {
	case "export const lite=false;":
		paths = append(paths, "/assets/visual/ultra-bastion.png", "/assets/visual/growth.png", "/assets/visual/sites.png")
	case "export const lite=true;":
		paths = append(paths, "/assets/visual/growth.webp", "/assets/visual/sites.webp")
		omitted = []string{"/assets/visual/ultra-bastion.png", "/assets/visual/growth.png", "/assets/visual/sites.png"}
	default:
		t.Fatalf("unrecognized edition %q", edition)
	}
	for _, path := range paths {
		want, err := embedded.ReadFile("web" + path)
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
		if (path == "/assets/visual/special-actors.webp" || path == "/assets/visual/growth.webp" || path == "/assets/visual/sites.webp") && resp.Header.Get("Content-Type") != "image/webp" {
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
	for _, path := range omitted {
		if _, e := embedded.ReadFile("web" + path); e == nil {
			t.Fatalf("Full-only asset remained in Lite: %s", path)
		}
		resp, e := n.client.Do(n.req("GET", path, "", ""))
		if e != nil {
			t.Fatal(e)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("Full-only path served in Lite: %s (%d)", path, resp.StatusCode)
		}
	}
	t.Logf("%s: %d actual model assets served exactly; %d Full-only paths absent", bytes.TrimSpace(edition), len(paths), len(omitted))
}

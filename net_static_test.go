package main

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"strconv"
	"testing"
)

func TestReleaseStaticNegotiation(t *testing.T) {
	n := newNetTest(t, false)
	request := func(method, path, enc string, headers map[string]string) (*http.Response, []byte) {
		t.Helper()
		r := n.req(method, path, "", "")
		r.Header.Set("Accept-Encoding", enc)
		for k, v := range headers {
			r.Header.Set(k, v)
		}
		resp, e := n.client.Do(r)
		if e != nil {
			t.Fatal(e)
		}
		raw, e := io.ReadAll(resp.Body)
		resp.Body.Close()
		if e != nil {
			t.Fatal(e)
		}
		return resp, raw
	}
	expect := []string{"/", "/app.js", "/net.js", "/lan-menu.js", "/game.js", "/game-world.js", "/game.css", "/lobby.css", "/assets/plateau.svg", "/assets/delta.svg", "/assets/quarry.svg", "/assets/dams.svg", "/assets/Manrope.ttf"}
	var coldRaw, coldPacked, cacheOpaque int
	for _, path := range expect {
		raw, identity := request("GET", path, "identity", nil)
		compress, packed := request("GET", path, "gzip", nil)
		entry := path
		if entry == "/" {
			entry = "/index.html"
		}
		embeddedBytes, e := embedded.ReadFile("web" + entry)
		if e != nil {
			t.Fatal(e)
		}
		if raw.StatusCode != 200 || raw.Header.Get("Content-Encoding") != "" || !bytes.Equal(identity, embeddedBytes) ||
			compress.StatusCode != 200 || compress.Header.Get("Content-Encoding") != "gzip" || compress.Header.Get("Vary") != "Accept-Encoding" {
			t.Fatalf("invalid variants at %s", path)
		}
		if len(packed) >= len(identity) {
			t.Fatalf("expected gzip to save bytes for %s", path)
		}
		reader, e := gzip.NewReader(bytes.NewReader(packed))
		if e != nil {
			t.Fatal(e)
		}
		inflated, e := io.ReadAll(reader)
		reader.Close()
		if e != nil || !bytes.Equal(inflated, embeddedBytes) {
			t.Fatalf("gzip changed actual bytes for %s", path)
		}
		coldRaw += len(identity)
		coldPacked += len(packed)
		zipETag, idETag := compress.Header.Get("ETag"), raw.Header.Get("ETag")
		if zipETag == "" || idETag == "" || zipETag == idETag || compress.ContentLength != int64(len(packed)) {
			t.Fatalf("invalid representation-specific metadata for %s", path)
		}
		cached, data := request("GET", path, "gzip", map[string]string{"If-None-Match": zipETag})
		if cached.StatusCode != http.StatusNotModified || len(data) != 0 || cached.Header.Get("Vary") != "Accept-Encoding" ||
			cached.Header.Get("ETag") != zipETag || cached.Header.Get("Cache-Control") != "no-cache" {
			t.Fatalf("gzip cache did not revalidate for %s", path)
		}
		cacheOpaque += len(data)
		cached, data = request("GET", path, "identity", map[string]string{"If-None-Match": idETag})
		if cached.StatusCode != http.StatusNotModified || len(data) != 0 {
			t.Fatalf("identity cache miss for %s", path)
		}
		wrong, data := request("GET", path, "identity", map[string]string{"If-None-Match": zipETag})
		if wrong.StatusCode != 200 || !bytes.Equal(data, identity) {
			t.Fatalf("cross-encoding tag reused at %s", path)
		}
		head, data := request("HEAD", path, "gzip", nil)
		if head.StatusCode != 200 || len(data) != 0 || head.ContentLength != int64(len(packed)) || head.Header.Get("ETag") != zipETag {
			t.Fatalf("gzip HEAD mismatch at %s", path)
		}
		part, data := request("GET", path, "gzip", map[string]string{"Range": "bytes=2-19", "If-Range": idETag})
		if part.StatusCode != 206 || part.Header.Get("Content-Encoding") != "" || part.Header.Get("Content-Range") != "bytes 2-19/"+strconv.Itoa(len(identity)) ||
			!bytes.Equal(data, identity[2:20]) {
			t.Fatalf("identity range mismatch at %s", path)
		}
		wrong, data = request("GET", path, "gzip", map[string]string{"Range": "bytes=2-19", "If-Range": zipETag})
		if wrong.StatusCode != 200 || !bytes.Equal(data, identity) {
			t.Fatalf("wrong full representation for stale range at %s", path)
		}
		forbidden, data := request("GET", path, "gzip;q=0, *;q=1", nil)
		if forbidden.Header.Get("Content-Encoding") != "" || !bytes.Equal(data, identity) {
			t.Fatalf("gzip exclusion ignored at %s", path)
		}
	}
	t.Logf("cold resource bodies (10 files): identity=%d B gzip=%d B gain=%.1f%%; matching ETag returned %d body bytes (not headers)", coldRaw, coldPacked, 100*(1-float64(coldPacked)/float64(coldRaw)), cacheOpaque)
}

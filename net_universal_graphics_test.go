package main

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"testing"
	"time"
)

// Both graphics variants are request paths, not a room flag. The same
// immutable static transport serves independently timed preferences.
func TestUniversalGraphicsAssets(t *testing.T) {
	n := newNetTest(t, false)
	request := func(p, method, tag string) (int, string, []byte) {
		t.Helper()
		q := n.req(method, p, "", "")
		if tag != "" {
			q.Header.Set("If-None-Match", tag)
		}
		res, e := n.client.Do(q)
		if e != nil {
			t.Fatal(e)
		}
		defer res.Body.Close()
		body, e := io.ReadAll(res.Body)
		if e != nil {
			t.Fatal(e)
		}
		if res.StatusCode == 200 && res.Header.Get("Content-Type") != "image/webp" && res.Header.Get("Content-Type") != "image/png" {
			t.Fatal(p, res.Header)
		}
		return res.StatusCode, res.Header.Get("ETag"), body
	}
	var checked, visual, poster int
	for _, spec := range []struct{ root, public, full string }{
		{"art/lite", "/assets/lite/", "/assets/"},
		{"art/atlas-mobile", "/assets/lite/atlas/", "/assets/atlas/"},
	} {
		err := fs.WalkDir(embedded, spec.root, func(name string, d fs.DirEntry, e error) error {
			if e != nil {
				return e
			}
			if d.IsDir() {
				return nil
			}
			rel := strings.TrimPrefix(name, spec.root+"/")
			litePath := spec.public + rel
			fullPath := spec.full + rel
			if rel == "visual/growth.webp" || rel == "visual/sites.webp" {
				fullPath = strings.TrimSuffix(fullPath, ".webp") + ".png"
			}
			la, lok := n.web.assets[strings.TrimPrefix(litePath, "/")]
			fa, fok := n.web.assets[strings.TrimPrefix(fullPath, "/")]
			if !lok || !fok || la.lazy == nil || fa.lazy == nil || la.lazy.tag != "" || fa.lazy.tag != "" || la.data != nil || fa.data != nil {
				t.Fatal("not distinct or eagerly loaded", litePath, fullPath)
			}
			lite, e := embedded.ReadFile(name)
			if e != nil {
				return e
			}
			full, e := embedded.ReadFile("web" + fullPath)
			if e != nil {
				return e
			}
			code, lt, b := request(litePath, http.MethodGet, "")
			if code != 200 || lt != tagFor(lite) || !bytes.Equal(b, lite) {
				t.Fatal(litePath, "incorrect bytes")
			}
			code, ft, b := request(fullPath, http.MethodGet, lt)
			if lt != tagFor(full) && (code != 200 || !bytes.Equal(b, full)) {
				t.Fatal(fullPath, "cross-edition validator reused")
			}
			if ft != tagFor(full) {
				t.Fatal(fullPath, "incorrect tag")
			}
			code, x, b := request(litePath, http.MethodHead, "")
			if code != 200 || x != lt || len(b) != 0 {
				t.Fatal(litePath, "HEAD")
			}
			code, x, b = request(litePath, http.MethodGet, lt)
			if code != 304 || x != lt || len(b) != 0 {
				t.Fatal(litePath, "304")
			}
			if lt != ft {
				code, x, b = request(litePath, http.MethodGet, ft)
				if code != 200 || x != lt || !bytes.Equal(b, lite) {
					t.Fatal(litePath, "Full validator leaked")
				}
			}
			checked++
			if spec.root == "art/lite" {
				visual++
			} else {
				poster++
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if visual != 33 || poster != 70 || checked != 103 {
		t.Fatalf("variant inventory %d %d %d", visual, poster, checked)
	}
	// Each newly authored landscape and its lobby preview has one canonical
	// Lite source and a distinct Full image, both served from lazy assets.
	for _, id := range []string{"aqueduct", "pinnacle-grove", "gorges"} {
		for _, suffix := range []string{".webp", "-mini.webp"} {
			rel := "visual/" + id + suffix
			lite, le := embedded.ReadFile("art/lite/" + rel)
			full, fe := embedded.ReadFile("web/assets/" + rel)
			if le != nil || fe != nil || bytes.Equal(lite, full) {
				t.Fatal("missing or duplicate authored landscape", rel, le, fe)
			}
			if _, err := embedded.ReadFile("web/assets/lite/" + rel); err == nil {
				t.Fatal("duplicated Lite source", rel)
			}
		}
	}
	// Delta's small seamless ground texture is shared, not a second Lite alias.
	ashPath := "/assets/materials/delta-ash.webp"
	ash, err := embedded.ReadFile("web" + ashPath)
	if err != nil {
		t.Fatal(err)
	}
	if code, tag, body := request(ashPath, http.MethodGet, ""); code != 200 || tag != tagFor(ash) || !bytes.Equal(ash, body) {
		t.Fatal("missing or stale shared ground texture")
	}
	for _, p := range []string{"/assets/lite/visual/ultra-forge.png", "/assets/lite/visual/unlisted-stone.webp", "/assets/lite/../visual/sites.png", "/assets/lite/atlas/unlisted.webp"} {
		if code, _, _ := request(p, http.MethodGet, ""); code != 404 {
			t.Fatal("unexpected alias", path.Clean(p), code)
		}
	}
	t.Logf("%d exact Lite variant paths: %d game visuals, %d approved smaller posters; Full paths remain distinct, lazy and cache-safe", checked, visual, poster)
}

// Real HTTP/SSE match for two seats. Interleave both editions' static
// requests while a paid production order remains active; no reconnect or
// graphics-specific command exists on the server.
func TestUniversalGraphicsSameLANMatch(t *testing.T) {
	n := newNetTest(t, false)
	a := n.enter("Full client", "")
	b := n.enter("Lite client", a.Snapshot.Code)
	for _, tok := range []string{a.Token, b.Token} {
		n.cmd(tok, `{"op":"self","faction":"forge"}`, 200)
	}
	n.cmd(a.Token, `{"op":"settings","map":"dams","mode":"teams","objective":"elimination"}`, 200)
	n.cmd(a.Token, `{"op":"start"}`, 200)
	fa, fb := n.readFeed(a.Token, false, false, true), n.readFeed(b.Token, false, false, true)
	defer fa.close()
	defer fb.close()
	var aa, bb receivedFrame
	firstA := fa.readDelta(&aa).snap
	firstB := fb.readDelta(&bb).snap
	for _, s := range []snapshot{firstA, firstB} {
		if s.Game == nil || s.Phase != "game" || s.Game.W != 154 {
			t.Fatal("expected current LAN map", s.Phase)
		}
	}
	hqa := ownUnit(firstA, firstA.You, "hq")
	hqb := ownUnit(firstB, firstB.You, "hq")
	for _, x := range []struct {
		tok string
		id  int
	}{{a.Token, hqa.ID}, {b.Token, hqb.ID}} {
		n.cmd(x.tok, fmt.Sprintf(`{"op":"train","kind":"worker","ids":[%d]}`, x.id), 200)
	}
	// No simulation commands are associated with asset switches.
	for _, p := range []string{"/assets/visual/sites.png", "/assets/lite/visual/sites.webp", "/assets/lite/visual/dams77.webp", "/assets/visual/dams77.webp", "/assets/lite/visual/growth.webp", "/assets/visual/growth.png"} {
		q := n.req(http.MethodGet, p, "", "")
		res, e := n.client.Do(q)
		if e != nil {
			t.Fatal(e)
		}
		_, e = io.Copy(io.Discard, res.Body)
		res.Body.Close()
		if e != nil || res.StatusCode != 200 {
			t.Fatal(p, res.StatusCode, e)
		}
	}
	for i := 1; i <= 3; i++ {
		n.h.advance(time.Now().Add(time.Duration(i) * 100 * time.Millisecond))
	}
	for _, x := range []struct {
		tok   string
		first snapshot
		hq    int
	}{{a.Token, firstA, hqa.ID}, {b.Token, firstB, hqb.ID}} {
		now := n.get(x.tok)
		if now.Code != x.first.Code || now.You != x.first.You || now.Round != x.first.Round || now.Game.Tick != 3 || now.Phase != "game" {
			t.Fatal("seat/round/tick changed", now.Phase)
		}
		hq := ownUnit(now, now.You, "hq")
		if hq.ID != x.hq || len(hq.Queue) == 0 {
			t.Fatal("paid production was lost during graphics requests", hq)
		}
	}
	// The already-open streams continue to carry the same match.
	endA, endB := fa.readDelta(&aa).snap, fb.readDelta(&bb).snap
	if endA.Round != firstA.Round || endB.Round != firstB.Round || endA.Game == nil || endB.Game == nil {
		t.Fatal("stream changed match")
	}
	t.Log("2 live HTTP/SSE seats; both paid queues and 3 simulation ticks preserved through interleaved Full/Lite assets")
}

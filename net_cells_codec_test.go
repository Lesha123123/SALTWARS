package main

import (
	"bufio"
	"context"
	"contour/sim"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

// Deliberately different decoder from the browser: find whole runs with a
// separate digit scan and write into a copy by validated coordinates.
func decodeTestPackedCells(old, encoded, allowed string) (string, error) {
	fail := func() (string, error) { return "", fmt.Errorf("invalid cell encoding") }
	if len(encoded) == 0 || len(encoded) > 2*len(old) {
		return fail()
	}
	out := []byte(old)
	end := 0
	var digits []int
	for i := 0; i < len(encoded); {
		digits = digits[:0]
		for i < len(encoded) && encoded[i] >= 'a' && encoded[i] <= 'p' {
			digits = append(digits, int(encoded[i]-'a'))
			i++
		}
		if i >= len(encoded) || encoded[i] < 'A' || encoded[i] > 'P' || len(digits) > 0 && encoded[i] == 'A' {
			return fail()
		}
		n := int(encoded[i] - 'A')
		i++
		for j := len(digits) - 1; j >= 0; j-- {
			if n > len(old)/16 {
				return fail()
			}
			n = n*16 + digits[j]
		}
		begin := i
		for i < len(encoded) && strings.IndexByte(allowed, encoded[i]) >= 0 {
			i++
		}
		size := i - begin
		if size == 0 || end > len(old)-size-n {
			return fail()
		}
		start := end + n
		copy(out[start:], encoded[begin:i])
		end = start + size
	}
	return string(out), nil
}

func TestPackedCellsExactLengthFloorAndClock(t *testing.T) {
	// A tiny useful packet must not be suppressed as clock-only.
	one, buf := packCellRuns(nil, [][2]any{{0, "2"}})
	if one != "A2" {
		t.Fatalf("base case %q", one)
	}
	d := deltaFrame{Base: 2, Seq: 3, Tick: 6, PackedFog: one}
	if d.canHoldClock(&sim.State{Tick: 5}) {
		t.Fatal("suppressed updates inside the same clock interval")
	}
	d.PackedFog = ""
	d.PackedTerrain = "A."
	if d.canHoldClock(&sim.State{Tick: 5}) {
		t.Fatal("suppressed terrain-only update")
	}
	for _, idx := range []int{0, 7, 10, 15, 16, 19, 255, 256, 257, 7920} {
		r := [][2]any{{idx, "2"}, {idx + 7, "01222"}}
		actual, _ := packCellRuns(buf, r)
		legacy, _ := json.Marshal(deltaFrame{Fog: r})
		compact, _ := json.Marshal(deltaFrame{PackedFog: actual})
		if actual == "" || len(compact) >= len(legacy) {
			t.Fatalf("unexpected fallback at %d: %s vs %s", idx, compact, legacy)
		}
		old := strings.Repeat("0", idx+15)
		got, err := decodeTestPackedCells(old, actual, "012")
		if err != nil || got != strings.Repeat("0", idx)+"200000001222000" {
			t.Fatalf("round trip at %d failed: %v", idx, err)
		}
	}
	for _, e := range []string{"", "aA1", "a", "A", "A#", "P2", "aaaaaaaB2", "A2X", "A20P0", "A012012012"} {
		if _, err := decodeTestPackedCells("012012", e, "012"); err == nil {
			t.Fatalf("accepted malformed %s", e)
		}
	}
}

func cellsFeed(t *testing.T, n netTest, token string, wantDelta, wantMotion, wantPacked bool, cells string) streamReader {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 22*time.Second)
	t.Cleanup(cancel)
	r := n.req("GET", "/api/events", token, "").WithContext(ctx)
	r.Header.Set("Accept-Encoding", "identity")
	r.Header.Set("X-Contour-Heartbeat", "1")
	if wantDelta {
		r.Header.Set("X-Contour-Delta", "1")
	}
	if wantMotion {
		r.Header.Set(motionHeader, "1")
	}
	if wantPacked {
		r.Header.Set(packedMotionHeader, "1")
	}
	if cells != "" {
		r.Header.Set(packedCellsHeader, cells)
	}
	res, err := n.client.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { res.Body.Close() })
	h := res.Header
	if res.StatusCode != 200 || (h.Get("X-Contour-Delta") == "1") != wantDelta ||
		(h.Get(motionHeader) == "1") != (wantDelta && wantMotion) ||
		(h.Get(packedMotionHeader) == "1") != (wantDelta && wantMotion && wantPacked) ||
		(h.Get(packedCellsHeader) == "1") != (wantDelta && cells == "1") ||
		!strings.Contains(h.Get("Vary"), packedCellsHeader) {
		t.Fatalf("wrong negotiation: %v", h)
	}
	return streamReader{t: t, reader: bufio.NewReader(res.Body), keepalives: new(int), motion: wantMotion && wantDelta,
		cells: wantDelta && cells == "1", lease: h.Get("X-Contour-Lease"), close: func() { cancel(); res.Body.Close() }}
}

func TestPackedCellsHTTPNegotiationMatrix(t *testing.T) {
	n, seats := lobby20(t, "teams", "control")
	seat := seats[0].Token
	for row := range 8 {
		for _, ver := range []string{"", "1", "2"} {
			f := cellsFeed(t, n, seat, row&1 != 0, row&2 != 0, row&4 != 0, ver)
			var received receivedFrame
			if !f.readDelta(&received).full || received.seq != 1 {
				t.Fatal("non-full initial snapshot")
			}
			f.close()
		}
	}
}

func TestPackedCellsHTTPCellOnlyAndReconnect(t *testing.T) {
	n, seats := lobby20(t, "teams", "control")
	key := seats[0].Token
	newer := cellsFeed(t, n, key, true, false, false, "1")
	older := cellsFeed(t, n, key, true, false, false, "")
	defer newer.close()
	defer older.close()
	var a, b receivedFrame
	newer.readDelta(&a)
	older.readDelta(&b)
	if a.snap.Game.Fog != b.snap.Game.Fog || a.snap.Game.Terrain != b.snap.Game.Terrain {
		t.Fatal("different private baselines")
	}
	// Supply two identical personal, otherwise unchanged state packets to
	// production handlers. This narrow fixture isolates a pure cell frame.
	n.h.mu.Lock()
	p := n.h.sessions[key]
	patch := a.snap
	g := *patch.Game
	patch.Game = &g
	fog, terrain := []byte(g.Fog), []byte(g.Terrain)
	i := strings.IndexByte(g.Fog, '0')
	if i < 0 {
		n.h.mu.Unlock()
		t.Fatal("no hidden cell in fixture")
	}
	fog[i], terrain[i] = '2', '.'
	g.Fog, g.Terrain, g.Tick = string(fog), string(terrain), g.Tick+1
	for f := range p.feeds {
		f.snapshots <- patch
	}
	n.h.mu.Unlock()
	var frames [2]receivedFrame
	frames[0] = newer.readDelta(&a)
	frames[1] = older.readDelta(&b)
	for _, f := range frames {
		if f.full || f.snap.Game.Tick != g.Tick || f.snap.Game.Fog != g.Fog || f.snap.Game.Terrain != g.Terrain {
			t.Fatal("a cell-only update was held or changed")
		}
	}
	newer.close()
	f := cellsFeed(t, n, key, true, false, false, "1")
	defer f.close()
	var fresh receivedFrame
	if !f.readDelta(&fresh).full || fresh.seq != 1 || fresh.snap.You != a.snap.You || fresh.snap.Round != a.snap.Round {
		t.Fatal("stale basis on reconnect")
	}
}

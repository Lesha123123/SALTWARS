package main

import (
	"bytes"
	"compress/gzip"
	"contour/sim"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"
)

func elevationGzipSize(t *testing.T, b []byte) int {
	t.Helper()
	var buf bytes.Buffer
	g := gzip.NewWriter(&buf)
	if _, err := g.Write(b); err != nil {
		t.Fatal(err)
	}
	if err := g.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Len()
}
func TestHeightPublicQuarryRoom(t *testing.T) {
	n := newNetTest(t, false)
	h := n.enter("HeightHost", "")
	a := n.enter("HeightOther", h.Snapshot.Code)
	for _, s := range []sessionReply{h, a} {
		n.cmd(s.Token, `{"op":"self","faction":"forge"}`, 200)
	}
	n.cmd(h.Token, `{"op":"settings","map":"quarry","mode":"teams","objective":"elimination"}`, 200)
	n.cmd(h.Token, `{"op":"start"}`, 200)
	baseline, other := n.get(h.Token), n.get(a.Token)
	if baseline.Game == nil || other.Game == nil || baseline.Game.W != 154 || len(baseline.Game.Elevation) != 154*154 || len(baseline.Game.BaseSites) != 16 || len(baseline.Game.Deposits) != 59 || !reflect.DeepEqual(baseline.Game.BaseSites, other.Game.BaseSites) || !reflect.DeepEqual(baseline.Game.Deposits, other.Game.Deposits) || baseline.Game.Elevation != other.Game.Elevation {
		t.Fatal("actual public static tags missing")
	}
	if baseline.Game.Fog == other.Game.Fog {
		t.Fatal("personal fog collapsed")
	}
	var worker, hq sim.Entity
	for _, e := range baseline.Game.Entities {
		if e.Owner == baseline.You && e.Kind == "worker" {
			n.cmd(h.Token, fmt.Sprintf(`{"op":"stop","ids":[%d]}`, e.ID), 200)
			if worker.ID == 0 {
				worker = e
			}
		}
		if e.Owner == baseline.You && e.Kind == "hq" {
			hq = e
		}
		if e.Owner != 0 && e.Owner != baseline.You {
			t.Fatal("enemy leaked")
		}
	}
	if worker.ID == 0 || hq.ID == 0 {
		t.Fatal("missing actual worker")
	}
	baseline = n.get(h.Token)
	// Native compressed full frame measurement, not a time gate.
	full, _ := json.Marshal(baseline)
	old := baseline
	g0 := *old.Game
	old.Game = &g0
	g0.Elevation = ""
	flat, _ := json.Marshal(old)
	t.Logf("real 154 full height payload +%d bytes raw / +%d gzip", len(full)-len(flat), elevationGzipSize(t, full)-elevationGzipSize(t, flat))
	// A genuine worker walks west/east (depending on actual start) into the
	// original gap, with no synthetic resources or units.
	m := float64(baseline.Game.W) / 2
	side := 1.
	if hq.X < m {
		side = -1
	}
	x, y := m+side*27.5, m+2.5
	if baseline.Game.Elevation[int(y)*baseline.Game.W+int(x)] != 'r' {
		t.Fatal("native side ramp tag")
	}
	n.cmd(h.Token, fmt.Sprintf(`{"op":"move","ids":[%d],"x":%g,"y":%g}`, worker.ID, x, y), 200)
	var v snapshot
	arrived := false
	for i := 0; i < 260; i++ {
		n.h.advance(time.Now())
		v = n.get(h.Token)
		for _, e := range v.Game.Entities {
			if e.ID == worker.ID && math.Hypot(e.X-x, e.Y-y) < .2 {
				arrived = true
			}
		}
		if arrived {
			break
		}
	}
	if !arrived {
		t.Fatal("native move to actual existing ramp failed")
	}
	before := n.get(h.Token)
	n.cmd(h.Token, fmt.Sprintf(`{"op":"build","kind":"depot","ids":[%d],"x":%g,"y":%g}`, worker.ID, x, y), 409)
	rejected := n.get(h.Token)
	if rejected.Game.Ore != before.Game.Ore {
		t.Fatal("ramp charged")
	}
	stream := n.readFeed(h.Token, false)
	defer stream.close()
	fullFeed := stream.find(func(s snapshot) bool { return s.Phase == "game" })
	if fullFeed.Game.Elevation != baseline.Game.Elevation || !reflect.DeepEqual(fullFeed.Game.BaseSites, baseline.Game.BaseSites) || !reflect.DeepEqual(fullFeed.Game.Deposits, baseline.Game.Deposits) || fullFeed.You != baseline.You || fullFeed.Game.Fog != rejected.Game.Fog {
		t.Fatal("SSE reconnection inconsistency")
	}
	var d deltaScratch
	patch, ok := d.build(baseline, rejected, 1)
	if !ok {
		t.Fatal("static height disabled delta")
	}
	encoded, _ := json.Marshal(patch)
	if bytes.Contains(encoded, []byte(`"elevation"`)) {
		t.Fatal("height resent every patch")
	}
	var wire wireDelta
	if err := json.Unmarshal(encoded, &wire); err != nil {
		t.Fatal(err)
	}
	decoded, err := wire.apply(baseline, 1)
	if err != nil || decoded.Game.Elevation != rejected.Game.Elevation || !reflect.DeepEqual(decoded.Game.BaseSites, rejected.Game.BaseSites) || !reflect.DeepEqual(decoded.Game.Deposits, rejected.Game.Deposits) || decoded.Game.Fog != rejected.Game.Fog || decoded.Game.Terrain != rejected.Game.Terrain {
		t.Fatal("personal height delta round trip", err)
	}
	changed := rejected
	g1 := *changed.Game
	changed.Game = &g1
	g1.Elevation = strings.Repeat("l", len(g1.Elevation))
	if _, ok := d.build(rejected, changed, 2); ok {
		t.Fatal("changed public map should force full frame")
	}
	t.Log("actual two-seat Quarry native command reaches ramp, no debit for foundation; SSE reconnect same personal view; ordinary delta preserves static elevation and personal terrain/fog, changed map requires full frame")
}
func TestHeightReplayStaticAndLegacy(t *testing.T) {
	for _, board := range []string{"quarry", "ring"} {
		t.Run(board, func(t *testing.T) {
			n := replayNetTest(t, standardReplayLimits)
			h := n.enter("HeightReplayHost", "")
			a := n.enter("HeightReplayOther", h.Snapshot.Code)
			n.cmd(h.Token, fmt.Sprintf(`{"op":"settings","map":%q,"mode":"teams","objective":"elimination"}`, board), 200)
			n.cmd(h.Token, `{"op":"start"}`, 200)
			at := time.Now()
			initial := n.get(h.Token)
			round := initial.Round
			if (initial.Game.Elevation != "") != (board == "quarry" || board == "ring") || len(initial.Game.BaseSites) != 16 {
				t.Fatal("height scope")
			}
			var expected []*sim.State
			expected = append(expected, initial.Game)
			driveReplay(n, &at, 8, func(i int) {
				if i%2 == 0 {
					v := n.get(h.Token)
					expected = append(expected, v.Game)
				}
			})
			n.cmd(a.Token, `{"op":"resign"}`, 200)
			final := n.get(h.Token)
			expected = append(expected, final.Game)
			archive := waitReplay(n, h.Token, round)
			frames := replayWhole(n, h.Token, archive)
			if len(frames) != len(expected) {
				t.Fatal("incomplete replay", len(frames), len(expected))
			}
			for i, frame := range frames {
				echoReplayProjection(t, *expected[i], *frame.Game)
				if frame.Game.Elevation != expected[i].Elevation || !reflect.DeepEqual(frame.Game.BaseSites, expected[i].BaseSites) {
					t.Fatal("static replay fields mismatch", i)
				}
			}
			t.Logf("%s %d actual personal replay frames; public field %d bytes; exact old fog/terrain/private projection", board, len(frames), len(initial.Game.Elevation))
		})
	}
}

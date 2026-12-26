package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
	"time"

	"contour/sim"
)

// One ordinary native room, not repeated long per-map expansion scenarios.
// All five catalogue entries share the same fixed-format contract.
func TestFiveMapsNativeMetadataAndPrivateRoom(t *testing.T) {
	n := newNetTest(t, false)
	var rules sim.Rules
	var guide sim.EncyclopediaDocument
	n.check(n.req("GET", "/api/rules", "", ""), 200, &rules)
	n.check(n.req("GET", "/api/encyclopedia", "", ""), 200, &guide)
	wantSize := map[string]int{"ring": 154, "dams": 154, "quarry": 154, "reservoir": 154, "delta": 178}
	wantPoints := map[string]int{"ring": 3, "dams": 2, "quarry": 3, "reservoir": 1, "delta": 3}
	formats := []sim.MapFormat{{Mode: "teams", Players: []int{2, 4, 6, 8}}, {Mode: "ffa", Players: []int{2, 3, 4, 5, 6, 7, 8}}}
	if len(rules.Maps) < 5 || len(guide.Maps) < 5 {
		t.Fatal("catalog length", len(rules.Maps), len(guide.Maps))
	}
	seen := map[string]bool{}
	for _, m := range rules.Maps {
		if _, legacy := wantSize[m.ID]; !legacy {
			continue
		}
		if seen[m.ID] || wantSize[m.ID] != m.Size || !reflect.DeepEqual(formats, m.Formats) {
			t.Fatal("rules maps", m)
		}
		seen[m.ID] = true
	}
	if len(seen) != 5 {
		t.Fatal("missing historic maps", seen)
	}
	seen = map[string]bool{}
	for _, m := range guide.Maps {
		if _, legacy := wantSize[m.ID]; !legacy {
			continue
		}
		if seen[m.ID] || m.Stats["size"] != float64(wantSize[m.ID]) || m.Stats["pointCount"] != float64(wantPoints[m.ID]) || !reflect.DeepEqual(formats, m.Formats) {
			t.Fatal("encyclopedia maps", m)
		}
		seen[m.ID] = true
	}
	if len(seen) != 5 {
		t.Fatal("missing historic guide maps", seen)
	}
	// The new five-map dispatch is exercised by an ordinary odd FFA room.
	h := n.enter("Ведущий", "")
	seats := []sessionReply{h}
	for i := 1; i < 3; i++ {
		seats = append(seats, n.enter(fmt.Sprintf("Пилот%d", i), h.Snapshot.Code))
	}
	n.cmd(h.Token, `{"op":"settings","map":"ring","mode":"teams","objective":"elimination"}`, 200)
	before := n.get(h.Token)
	n.cmd(h.Token, `{"op":"start"}`, 409)
	rejected := n.get(h.Token)
	if rejected.Config != before.Config || rejected.Round != before.Round || rejected.Phase != before.Phase || rejected.Game != nil || !reflect.DeepEqual(rejected.Players, before.Players) {
		t.Fatal("odd team refusal altered room")
	}
	n.cmd(h.Token, `{"op":"settings","map":"ring","mode":"ffa","objective":"elimination"}`, 200)
	before = n.get(h.Token)
	n.cmd(h.Token, `{"op":"start"}`, 200)
	baseline := n.get(h.Token)
	if baseline.Game == nil || baseline.Phase != "game" || baseline.Round != before.Round+1 || baseline.Config != before.Config || baseline.Game.W != 154 || baseline.Game.H != 154 || len(baseline.Game.BaseSites) != 16 || len(baseline.Game.Deposits) != 60 || len(baseline.Game.Stations) != 3 || baseline.Game.Goal != 0 || baseline.Game.EndTick != 0 {
		t.Fatal("ordinary Ring room geometry")
	}
	var starts = map[int]sim.Entity{}
	check := func(s snapshot) {
		if s.Game == nil || !reflect.DeepEqual(s.Game.BaseSites, baseline.Game.BaseSites) || !reflect.DeepEqual(s.Game.Deposits, baseline.Game.Deposits) || !newMapPrivateView(s) {
			t.Fatal("public marker or personalized fog mismatch", s.You)
		}
		for _, e := range s.Game.Entities {
			if e.Owner == s.You && e.Kind == "hq" {
				starts[s.You] = e
			}
			if e.Owner > 0 && e.Owner != s.You {
				t.Fatal("distant enemy actor visible at start", s.You, e.ID)
			}
		}
	}
	for _, p := range seats {
		check(n.get(p.Token))
	}
	if len(starts) != 3 {
		t.Fatal("own HQ missing")
	}
	f := fixedZipFeed(t, n, h.Token)
	var frame receivedFrame
	first := f.readDelta(&frame)
	if !first.full {
		t.Fatal("initial native SSE frame not full")
	}
	check(first.snap)
	for range 2 {
		n.h.advance(time.Now())
	}
	next := f.readDelta(&frame)
	if next.full || next.snap.Game.Tick != first.snap.Game.Tick+2 {
		t.Fatal("not ordinary delta update", next.snap.Game.Tick)
	}
	check(next.snap)
	full := n.get(h.Token)
	x, _ := json.Marshal(next.snap.Game)
	y, _ := json.Marshal(full.Game)
	if !bytes.Equal(x, y) {
		t.Fatal("native personalized compressed delta diverged from HTTP state")
	}
	f.close()
	reopened := fixedZipFeed(t, n, h.Token)
	defer reopened.close()
	var fresh receivedFrame
	last := reopened.readDelta(&fresh)
	if !last.full || last.snap.Round != baseline.Round || last.snap.You != baseline.You || last.snap.Game.Tick != next.snap.Game.Tick {
		t.Fatal("native re-open lost round")
	}
	check(last.snap)
	t.Log("five Rules/Encyclopedia formats and sizes; odd teams refused, same real FFA3 ordinary room; 16 neutral markers, hidden actors absent; exact private SSE delta and reopen")
}

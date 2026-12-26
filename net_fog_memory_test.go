package main

import (
	"contour/sim"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
	"time"
)

func TestFogMemoryDeltaExactAndLegacy(t *testing.T) {
	old := snapshot{You: 1, Host: 1, Round: 1, Phase: "game", Code: "ABCD", Game: &sim.State{W: 3, H: 3, Fog: "000000000", Terrain: "?????????", PublicTerrain: ".........", Deposits: []sim.Objective{{X: 1.5, Y: 1.5}}, OreMemory: []int{-1}, Entities: []sim.Entity{}, Events: []sim.Event{}, Scores: []sim.Score{}}}
	cur := old
	g := *old.Game
	cur.Game = &g
	g.Tick = 2
	g.OreMemory = []int{100}
	g.RememberedBuildings = []sim.RememberedBuilding{{X: .5, Y: 2.5, Kind: "depot", Owner: 2}}
	var sc deltaScratch
	for _, pair := range [][2]snapshot{{old, cur}, {cur, old}} {
		pair[1].Game.Tick = pair[0].Game.Tick + 2
		d, ok := sc.build(pair[0], pair[1], 1)
		if !ok || d.OreMemory == nil || d.RememberedBuildings == nil || d.clockOnly() {
			t.Fatal("missing real memory update")
		}
		raw, _ := json.Marshal(d)
		var w wireDelta
		if json.Unmarshal(raw, &w) != nil {
			t.Fatal("bad JSON")
		}
		actual, err := w.apply(pair[0], 1)
		if err != nil || !reflect.DeepEqual(actual, pair[1]) {
			t.Fatalf("memory delta didn't reconstruct: %v", err)
		}
	}
	changed := cur
	x := *cur.Game
	changed.Game = &x
	x.PublicTerrain = "...#....."
	if _, ok := sc.build(cur, changed, 2); ok {
		t.Fatal("mutating public map silently allowed as delta")
	}
	x.PublicTerrain = ""
	x.OreMemory = nil
	x.RememberedBuildings = nil
	if _, ok := sc.build(cur, changed, 2); ok {
		t.Fatal("legacy map must start a fresh baseline")
	}
}

// Two real authenticated LAN seats. One mines unseen own ore; the other
// receives its initial public marker but never receives the hidden stock or
// enemy actor. Delta reconstruction and F5/resume must equal the API view.
func TestFogMemoryNativeLANAndReplay(t *testing.T) {
	n := replayNetTest(t, standardReplayLimits)
	a := n.enter("Fog-1", "")
	b := n.enter("Fog-2", a.Snapshot.Code)
	n.cmd(a.Token, `{"op":"self","faction":"forge"}`, 200)
	n.cmd(b.Token, `{"op":"self","faction":"forge"}`, 200)
	n.cmd(a.Token, `{"op":"settings","map":"dams","mode":"ffa","objective":"elimination"}`, 200)
	n.cmd(a.Token, `{"op":"start"}`, 200)
	sa, sb := n.get(a.Token), n.get(b.Token)
	if len(sa.Game.PublicTerrain) != sa.Game.W*sa.Game.H || sa.Game.PublicTerrain != sb.Game.PublicTerrain {
		t.Fatal("public map differs")
	}
	var candidates []int
	for i, n := range sa.Game.OreMemory {
		if n == -1 && sb.Game.OreMemory[i] > 0 {
			candidates = append(candidates, i)
		}
	}
	if len(candidates) == 0 {
		t.Fatal("no concealed opponent veins")
	}
	near := damsOwn(sa, "worker", -1, 0, true)
	d := sa.Game.Deposits[candidates[0]]
	// Real click coordinates for the hidden public resource: accepted but no live ID.
	n.cmd(a.Token, fmt.Sprintf(`{"op":"mine","ids":[%d],"x":%g,"y":%g}`, near.ID, d.X, d.Y), 200)
	start := n.get(a.Token)
	for _, e := range start.Game.Entities {
		if e.ID == near.ID && (e.Target != 0 || e.Action != "mine-site") {
			t.Fatal("command exposed a target through fog", e)
		}
		if e.Owner == sb.You {
			t.Fatal("hidden enemy actor on initial map")
		}
	}
	af, bf := n.readFeed(a.Token, true, false, true), n.readFeed(b.Token, false, false, true)
	var va, vb receivedFrame
	if !af.readDelta(&va).full || !bf.readDelta(&vb).full {
		t.Fatal("missing full baseline")
	}
	at := time.Now()
	changed := false
	for i := 1; i <= 100; i++ {
		at = at.Add(100 * time.Millisecond)
		n.h.advance(at)
		if i%2 != 0 {
			continue
		}
		for _, p := range []struct {
			f     streamReader
			v     *receivedFrame
			token string
		}{{af, &va, a.Token}, {bf, &vb, b.Token}} {
			want := n.get(p.token)
			old := want
			g := *want.Game
			old.Game = &g
			g.Tick = p.v.snap.Game.Tick
			if reflect.DeepEqual(old, p.v.snap) && want.Game.Tick/10 == g.Tick/10 {
				continue
			}
			// Connecting the second stream or the preceding command can
			// publish an ordinary earlier same-round snapshot. Consume it
			// before comparing this completed native tick.
			f := p.f.readDelta(p.v)
			for f.snap.Game.Tick < i {
				f = p.f.readDelta(p.v)
			}
			if f.full || !reflect.DeepEqual(f.snap, want) {
				got, _ := json.Marshal(f.snap)
				expected, _ := json.Marshal(want)
				k := 0
				for k < len(got) && k < len(expected) && got[k] == expected[k] {
					k++
				}
				t.Fatalf("personal delta and current API differ tick %d full=%t gotTick=%d JSON first diff offset=%d got=%s expected=%s", i, f.full, f.snap.Game.Tick, k, got[max(0, k-60):min(len(got), k+140)], expected[max(0, k-60):min(len(expected), k+140)])
			}
		}
		for _, j := range candidates {
			if vb.snap.Game.OreMemory[j] != sb.Game.OreMemory[j] {
				changed = true
			}
			if va.snap.Game.OreMemory[j] != -1 {
				t.Fatal("hidden opponent depletion changed recipient memory")
			}
		}
	}
	if !changed {
		t.Fatal("opponent's real mining didn't produce a witness")
	}
	af.close()
	af = n.readFeed(a.Token, false, false, true)
	if f := af.readDelta(&va); !f.full || f.snap.You != sa.You || !reflect.DeepEqual(f.snap, n.get(a.Token)) {
		t.Fatal("F5/resume changed memory or seat")
	}
	n.cmd(b.Token, `{"op":"resign"}`, 200)
	af.close()
	bf.close()
	archive := waitReplay(n, a.Token, sa.Round)
	frames := replayWhole(n, a.Token, archive)
	for _, f := range frames {
		if f.Game.PublicTerrain != sa.Game.PublicTerrain {
			t.Fatal("replay lost static map")
		}
		for _, j := range candidates {
			if f.Game.OreMemory[j] != -1 {
				t.Fatal("replay disclosed opponent hidden stock")
			}
		}
	}
}

// Real authored Dams terrain and actual LAN admission. No injected actors,
// resources, sight or geometry. An unexplored expansion is a preliminary
// purchase; after the real worker comes into sight it becomes a foundation.
func TestFogBlindBuildNativeHTTPReservation(t *testing.T) {
	n := newNetTest(t, false)
	a := n.enter("Builder", "")
	b := n.enter("Other", a.Snapshot.Code)
	n.cmd(a.Token, `{"op":"self","faction":"forge"}`, 200)
	n.cmd(b.Token, `{"op":"self","faction":"forge"}`, 200)
	n.cmd(a.Token, `{"op":"settings","map":"dams","mode":"ffa","objective":"elimination"}`, 200)
	n.cmd(a.Token, `{"op":"start"}`, 200)
	s := n.get(a.Token)
	other := n.get(b.Token)
	_, q, _ := damsExpansion(s)
	index := int(q.X) + int(q.Y)*s.Game.W
	if q.X == 0 || s.Game.Fog[index] != '0' || s.Game.PublicTerrain[index] != '.' {
		t.Fatal("expected untouched authored expansion", q)
	}
	w := damsOwn(s, "worker", -1, 0, true)
	cost := sim.StandardRules().Sites["forge"]["depot"].Cost
	n.cmd(a.Token, fmt.Sprintf(`{"op":"build","kind":"depot","ids":[%d],"x":%g,"y":%g}`, w.ID, q.X, q.Y), 200)
	ack := n.get(a.Token)
	if ack.Game.Ore != s.Game.Ore-cost || ack.Game.Fog[index] != '0' || damsOwn(ack, "depot", q.X, q.Y, false).ID != 0 {
		t.Fatal("premature foundation or sight")
	}
	hasPlan := false
	for _, e := range ack.Game.Entities {
		if e.ID == w.ID && e.Plan != nil && e.Plan.X == q.X && e.Plan.Y == q.Y {
			hasPlan = true
		}
	}
	if !hasPlan || n.get(b.Token).Game.BuildBlocked != other.Game.BuildBlocked {
		t.Fatal("purchase not owner-only")
	}
	at := time.Now()
	for i := 0; i < 240; i++ {
		at = at.Add(100 * time.Millisecond)
		n.h.advance(at)
		if i%5 != 0 {
			continue
		}
		cur := n.get(a.Token)
		if e := damsOwn(cur, "depot", q.X, q.Y, false); e.ID != 0 {
			if cur.Game.Fog[index] != '2' {
				t.Fatal("foundation without completed sight")
			}
			for _, o := range n.get(b.Token).Game.Entities {
				if o.ID == e.ID {
					t.Fatal("hidden new foundation leaked to other seat")
				}
			}
			return
		}
	}
	t.Fatal("legitimate unknown site never became foundation")
}

package main

import (
	"bytes"
	"contour/sim"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestIrisBuildPowerNativePrivateStatus(t *testing.T) {
	n := newNetTest(t, false)
	a := n.enter("IrisBuilder", "")
	b := n.enter("OtherSeat", a.Snapshot.Code)
	n.cmd(a.Token, `{"op":"self","faction":"prism"}`, 200)
	n.cmd(b.Token, `{"op":"self","faction":"forge"}`, 200)
	n.cmd(a.Token, `{"op":"settings","map":"dams","mode":"teams","objective":"elimination"}`, 200)
	n.cmd(a.Token, `{"op":"start"}`, 200)
	start := n.get(a.Token)
	if got := start.Game.IrisConstruction; got == nil || *got != (sim.IrisConstructionState{Workers: 3, Sites: 0}) {
		t.Fatal("initial private status", got)
	}
	if raw, _ := json.Marshal(n.get(b.Token).Game); strings.Contains(string(raw), "irisConstruction") {
		t.Fatal("foreign private build status leaked")
	}
	var hq, worker sim.Entity
	for _, e := range start.Game.Entities {
		if e.Owner == start.You {
			if e.Kind == "hq" {
				hq = e
			}
			if e.Kind == "worker" {
				worker = e
			}
		}
	}
	if hq.ID == 0 || worker.ID == 0 {
		t.Fatal("no actual initial builder")
	}
	rules := sim.StandardRules()
	r := rules.Sites["prism"]["depot"].Radius + .18
	roomy := func(x, y float64) bool {
		for j := int(y) - 3; j <= int(y)+3; j++ {
			for i := int(x) - 3; i <= int(x)+3; i++ {
				if i < 1 || j < 1 || i >= start.Game.W-1 || j >= start.Game.H-1 || start.Game.Fog[i+j*start.Game.W] != '2' || start.Game.Terrain[i+j*start.Game.W] != '.' {
					return false
				}
			}
		}
		for _, e := range start.Game.Entities {
			if e.HP <= 0 {
				continue
			}
			rad := rules.Kinds[e.Kind].Radius
			if rad <= 0 {
				rad = 1.25
			}
			if math.Hypot(e.X-x, e.Y-y) < r+rad+.45 {
				return false
			}
		}
		return true
	}
	var q sim.Objective
	for dy := -6; dy <= 6 && q.X == 0; dy++ {
		for dx := -6; dx <= 6; dx++ {
			x := math.Floor(hq.X) + .5 + float64(dx)
			y := math.Floor(hq.Y) + .5 + float64(dy)
			if roomy(x, y) {
				q = sim.Objective{X: x, Y: y}
				break
			}
		}
	}
	if q.X == 0 {
		t.Fatal("no legal visible fixture site")
	}
	cmd := fmt.Sprintf(`{"op":"build","kind":"depot","ids":[%d],"x":%g,"y":%g}`, worker.ID, q.X, q.Y)
	n.cmd(a.Token, cmd, 200)
	reserved := n.get(a.Token)
	if reserved.Game.Ore != start.Game.Ore-80 || reserved.Game.IrisConstruction.Sites != 0 {
		t.Fatal("paid reserved site charged or counted incorrectly")
	}
	var scratch deltaScratch
	if d, ok := scratch.build(start, reserved, 1); !ok || d.IrisConstruction != nil {
		t.Fatal("unchanged status repeated with reservation", ok, d)
	}
	var placed snapshot
	for range 280 {
		n.h.advance(time.Now())
		placed = n.get(a.Token)
		if placed.Game.IrisConstruction.Sites == 1 {
			break
		}
	}
	if placed.Game == nil || placed.Game.IrisConstruction == nil || *placed.Game.IrisConstruction != (sim.IrisConstructionState{Workers: 3, Sites: 1}) {
		t.Fatal("actual ordinary foundation never entered demand")
	}
	d, ok := scratch.build(reserved, placed, 2)
	if !ok || d.IrisConstruction == nil || *d.IrisConstruction == nil || **d.IrisConstruction != *placed.Game.IrisConstruction || d.clockOnly() {
		t.Fatal("native count delta failed", d, ok)
	}
	raw, _ := json.Marshal(d)
	var wire wireDelta
	if err := json.Unmarshal(raw, &wire); err != nil {
		t.Fatal(err)
	}
	decoded, err := wire.apply(reserved, 2)
	if err != nil || !reflect.DeepEqual(decoded, placed) {
		t.Fatal("native private delta reconstruction differs", err)
	}
	if raw, _ := json.Marshal(n.get(b.Token).Game); strings.Contains(string(raw), "irisConstruction") {
		t.Fatal("opponent status leaked after build")
	}
	f := n.readFeed(a.Token, false, false, true)
	defer f.close()
	var base receivedFrame
	seen := f.readDelta(&base)
	if !seen.full || seen.snap.Round != placed.Round || seen.snap.Game.IrisConstruction == nil || *seen.snap.Game.IrisConstruction != *placed.Game.IrisConstruction {
		t.Fatal("native SSE reconnect lost own operational count")
	}
	t.Log("two native Dams seats, paid80 foundation reservation does not count, actual foundation changes private status 3/0→3/1; exact delta reconstructed, enemy absence, SSE full reconnect same status")
}

func TestIrisBuildPowerOldFrameAndDeltaStatus(t *testing.T) {
	base := snapshot{Code: "ABC789", Round: 1, ViewRev: 1, Phase: "game", You: 1, Players: []publicSeat{{Player: sim.Player{ID: 1, Faction: "prism"}}}, Game: &sim.State{Tick: 1, W: 2, H: 2, Fog: "2222", Terrain: "....", Objective: "elimination", Entities: []sim.Entity{}, Scores: []sim.Score{{ID: 1}}, Events: []sim.Event{}}}
	prior := base
	g := *prior.Game
	prior.Game = &g
	g.IrisConstruction = &sim.IrisConstructionState{Workers: 1, Sites: 3}
	var scratch deltaScratch
	check := func(old, next snapshot, seq uint64, field string) {
		t.Helper()
		d, ok := scratch.build(old, next, seq)
		if !ok || d.clockOnly() != (field == "") {
			t.Fatal("unexpected delta eligibility/clock-only", ok, d)
		}
		raw, err := json.Marshal(d)
		if err != nil {
			t.Fatal(err)
		}
		var wire wireDelta
		if err := json.Unmarshal(raw, &wire); err != nil {
			t.Fatal(err)
		}
		if string(wire.IrisConstruction) != field {
			t.Fatalf("wire ic=%q want %q", wire.IrisConstruction, field)
		}
		decoded, err := wire.apply(old, seq)
		if err != nil || !reflect.DeepEqual(decoded, next) {
			t.Fatal("private delta reconstruction", err)
		}
		if field == "" && bytes.Contains(raw, []byte(`"ic"`)) {
			t.Fatal("old absent status leaked")
		}
	}
	check(base, prior, 1, `{"workers":1,"sites":3}`)
	after := prior
	h := *after.Game
	after.Game = &h
	h.IrisConstruction = &sim.IrisConstructionState{Workers: 0, Sites: 3}
	check(prior, after, 2, `{"workers":0,"sites":3}`)
	check(after, base, 3, `null`)
	check(base, base, 4, "")
	check(prior, prior, 1, "")
	// Independent decoder rejects corrupt counts, a clear without a previous
	// field and non-owner or out-of-game introductions. Old absence itself
	// is still a valid delta and must never manufacture a zero count.
	invalid := func(old snapshot, field string) {
		t.Helper()
		var wire wireDelta
		if err := json.Unmarshal([]byte(`{"base":1,"seq":2,"t":1,"v":1,"ic":`+field+`}`), &wire); err != nil {
			t.Fatal(err)
		}
		if _, err := wire.apply(old, 1); err == nil {
			t.Fatal("accepted malformed/foreign ic", field)
		}
	}
	for _, field := range []string{`{"workers":-1,"sites":3}`, `{"workers":1.5,"sites":3}`, `{"workers":0,"sites":5}`, `{"workers":0}`, `true`} {
		invalid(prior, field)
	}
	invalid(base, `null`)
	foreign := base
	foreign.Players = []publicSeat{{Player: sim.Player{ID: 1, Faction: "forge"}}, {Player: sim.Player{ID: 2, Faction: "prism"}}}
	invalid(foreign, `{"workers":0,"sites":1}`)
	out := base
	i := *out.Game
	out.Game = &i
	i.Scores = []sim.Score{{ID: 1, Out: true}}
	invalid(out, `{"workers":0,"sites":1}`)
	spectator := base
	spectator.Disposition = "watching"
	invalid(spectator, `{"workers":0,"sites":1}`)
	t.Log("same-tick introduce/change/zero/null-clear reconstruct, unchanged and old no-field omitted, malformed/out/foreign counts rejected")
}

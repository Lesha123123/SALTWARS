package sim

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
	"time"
)

func TestPostmatchSupplyOrders(t *testing.T) {
	g, q := stage3Scene(t)
	for _, p := range g.players {
		id := p.ID
		used, before := g.used(id)
		if before != 12 {
			t.Fatalf("%s initial cap %d", p.Faction, before)
		}
		for i := 0; i < 12; i++ {
			g.createAt(id, "depot", q.add(vec{float64(i), float64(id * 2)}), true)
		}
		// Twelve normal warehouses would provide 108; clipped to exactly 100.
		if _, cap := g.used(id); cap != 100 {
			t.Fatal(p.Faction, cap)
		}
		for i := used; i < 99; i++ {
			g.createAt(id, "scout", p.home.add(vec{4, 3}), true)
		}
		p.ore = 1000
		cmd := Command{Op: "train", IDs: []int{p.hq}, Kind: "worker"}
		price := g.spec(p, "worker").Cost
		if err := g.Command(id, cmd); err != nil || p.ore != 1000-price {
			t.Fatal(p.Faction, "100th place", err, p.ore)
		}
		if u, c := g.used(id); u != 100 || c != 100 {
			t.Fatal(p.Faction, "reservation", u, c)
		}
		if err := g.Command(id, cmd); err == nil || p.ore != 1000-price {
			t.Fatal(p.Faction, "101st order not rejected without debit")
		}
		if view := g.View(id); view.Cap != 100 || view.Pop != 100 {
			t.Fatal(p.Faction, "HUD snapshot", view.Pop, view.Cap)
		}
	}
	for _, m := range guideModes() {
		if m.Stats["capacity"] != 100 {
			t.Fatal("atlas", m.ID, m.Stats)
		}
	}
	old := New(Config{Players: []Player{{ID: 1}, {ID: 2}}})
	for i := 0; i < 12; i++ {
		old.createAt(1, "depot", old.byPlayer[1].home.add(vec{4, 4}), true)
	}
	if u, c := old.used(1); c != 36 {
		t.Fatal("Classic admission", u, c)
	}
}
func TestPostmatchWholeArmyCommand(t *testing.T) {
	g, q := stage3Scene(t)
	p := g.byPlayer[1]
	var ids []int
	for _, a := range g.actors {
		if a.Owner == 1 && a.spec.Pop > 0 {
			a.HP = 0
		}
	}
	for i := 0; i < 11; i++ {
		g.createAt(1, "depot", q.add(vec{float64(i), -5}), true)
	}
	for i := 0; i < 100; i++ {
		a := g.createAt(1, "scout", q.add(vec{float64(i % 10), float64(i / 10)}), true)
		ids = append(ids, a.ID)
	}
	if u, c := g.used(p.ID); u != 100 || c != 100 {
		t.Fatal(u, c)
	}
	for _, cmd := range []Command{{Op: "move", X: q.x + 10, Y: q.y + 12}, {Op: "hold"}, {Op: "stop"}} {
		cmd.IDs = ids
		if err := g.Command(p.ID, cmd); err != nil {
			t.Fatal(cmd.Op, err)
		}
		want := cmd.Op
		if want == "stop" {
			want = ""
		}
		for _, id := range ids {
			if a := g.byID[id]; a.ord.kind != want {
				t.Fatal(cmd.Op, id, "missing order", a.ord.kind)
			}
		}
	}
}
func TestPostmatchBotBuildsFourthDepot(t *testing.T) {
	g, q := stage3Scene(t)
	p := g.byPlayer[1]
	fixtureOpenPatch(g, p.home, 8)
	g.createAt(1, "yard", q, true)
	for i := 0; i < 3; i++ {
		g.createAt(1, "depot", q.add(vec{float64(2*i + 2), 2}), true)
	}
	used, _ := g.used(1)
	for i := used; i < 33; i++ {
		g.createAt(1, "scout", q.add(vec{0, 3}), true)
	}
	g.tick = 230
	p.ore = 1500
	stage3Refresh(g)
	g.botStep(p)
	if !g.pendingBuild(1, "depot") {
		t.Fatal("bot did not buy fourth depot at 33/36")
	}
}
func TestPostmatchRidgeChoosesRowAndKeepsManualAim(t *testing.T) {
	g, q := stage3Scene(t)
	p := g.byPlayer[4]
	p.ore = 2000
	g.createAt(4, "lab", q.add(vec{0, 6}), true)
	ridge := g.createAt(4, "tower", q, true)
	fieldCmd(t, g, 4, Command{Op: "special", Kind: "ridge", IDs: []int{ridge.ID}})
	finishMorph(g, ridge)
	solo := g.createAt(1, "guard", q.add(vec{0, 1.5}), true)
	var row []*actor
	for i := 0; i < 4; i++ {
		a := g.createAt(1, "guard", q.add(vec{2 + float64(i), 0}), true)
		row = append(row, a)
	}
	building := g.createAt(1, "depot", q.add(vec{-3, 0}), true)
	ally := g.createAt(2, "guard", q.add(vec{3, -.25}), true)
	stage3Refresh(g)
	if !g.idleFire(ridge) || ridge.autoFocus != row[0].ID {
		t.Fatal("ignored dense row for nearer isolated contact")
	}
	if len(g.hits) != 4 {
		t.Fatal("hit count", len(g.hits))
	}
	for _, hit := range g.hits {
		if hit.target == solo || hit.target == ally || hit.target == building {
			t.Fatal("illegal splash", hit.target.Kind)
		}
	}
	g.applyHits()
	if solo.HP != solo.MaxHP || row[0].HP >= row[0].MaxHP || row[3].HP >= row[3].MaxHP {
		t.Fatal("row/isolated damage")
	}
	shots := 0
	for _, ev := range p.events {
		if ev.Kind == "shot" && ev.From == ridge.ID {
			shots++
			if ev.Target != row[3].ID || ev.X != row[3].X || ev.Y != row[3].Y {
				t.Fatal("wave endpoint", ev)
			}
		}
	}
	if shots != 1 {
		t.Fatal("expected one visual, not several ordinary shots", shots)
	}
	g.hits = nil
	g.fire(ridge, solo)
	if len(g.hits) != 1 || g.hits[0].target != solo {
		t.Fatal("ignored explicit target")
	}
	// A third party sees only one contact and not the shooter: only the point
	// of impact is sent, not the far end of someone else's visible line.
	observer := g.byPlayer[3]
	observer.Team = 3
	g.teamSight[3] = make([]byte, len(g.teamSight[p.Team]))
	g.teamSight[3][g.world.cell(pos(row[1]))] = 2
	observer.events = nil
	g.hits = nil
	g.fire(ridge, row[0])
	if len(observer.events) != 1 || observer.events[0].Kind != "shot" || observer.events[0].From != 0 || observer.events[0].Target != row[1].ID || observer.events[0].X != row[1].X || observer.events[0].Y != row[1].Y {
		t.Fatal("revealed hidden endpoint or origin", observer.events)
	}
}

func TestPostmatchRidgeBuildingCollateralOnly(t *testing.T) {
	g, q := stage3Scene(t)
	ridge := g.createAt(4, "tower", q, true)
	ridge.Mod = "ridge"
	building := g.createAt(1, "depot", q.add(vec{4, 0}), true)
	stage3Refresh(g)
	if g.idleFire(ridge) {
		t.Fatal("automatically besieged an unguarded building")
	}
	unit := g.createAt(1, "guard", q.add(vec{2, 0}), true)
	stage3Refresh(g)
	if !g.idleFire(ridge) || ridge.autoFocus != unit.ID || len(g.hits) != 2 || g.hits[0].target != building {
		t.Fatal("lost building on line behind enemy unit")
	}
}

// Opt-in single-process server test, not a client FPS or WAN benchmark.
func TestPostmatchEightArmies(t *testing.T) {
	if os.Getenv("SALTWARS_800") == "" {
		t.Skip("set SALTWARS_800 to run the bounded 8x100 server stress")
	}
	g := New(liveBoard("delta", 8))
	for _, p := range g.players {
		for _, e := range g.actors {
			if e.Owner == p.ID && e.spec.Pop > 0 {
				e.HP = 0
			}
		}
		// Populate legal, non-overlapping positions on the real terrain. Fixtures
		// skip construction time; the move order and every later tick are live code.
		for _, item := range []struct {
			k string
			n int
		}{{"depot", 11}, {"scout", 100}} {
			n := 0
			var ids []int
			for ring := 1; ring < 30 && n < item.n; ring++ {
				for y := -ring; y <= ring && n < item.n; y++ {
					for x := -ring; x <= ring && n < item.n; x++ {
						if absInt(x) != ring && absInt(y) != ring {
							continue
						}
						spot := p.home.add(vec{float64(x), float64(y)})
						if !g.clearAt(spot, g.spec(p, item.k).Radius, 0, true) {
							continue
						}
						a := g.createAt(p.ID, item.k, spot, true)
						ids = append(ids, a.ID)
						n++
					}
				}
			}
			if n != item.n {
				t.Fatal("not enough legal spots", p.ID, item.k, n)
			}
			if item.k == "scout" {
				goal := p.home.add(g.world.middle().sub(p.home).unit().scale(14))
				if err := g.Command(p.ID, Command{Op: "move", IDs: ids, X: goal.x, Y: goal.y}); err != nil {
					t.Fatal(err)
				}
			}
		}
		if u, c := g.used(p.ID); u != 100 || c != 100 {
			t.Fatal(p.ID, u, c)
		}
	}
	g.reveal()
	var step, view []time.Duration
	peak := 0
	for i := 0; i < 60; i++ {
		start := time.Now()
		g.Step()
		step = append(step, time.Since(start))
		start = time.Now()
		for _, p := range g.players {
			v := g.View(p.ID)
			peak = max(peak, len(v.Entities))
			if _, err := json.Marshal(v); err != nil {
				t.Fatal(err)
			}
		}
		view = append(view, time.Since(start))
		if g.pathPlans > pathPlansPerTick {
			t.Fatal("budget", g.pathPlans)
		}
	}
	slices.Sort(step)
	slices.Sort(view)
	t.Logf("delta/8x100, 60 ticks/480 personal views, 1 core, peak visible %d, Step p50/p95/max %s/%s/%s; eight views+JSON p50/p95/max %s/%s/%s", peak, step[29], step[56], step[59], view[29], view[56], view[59])
}

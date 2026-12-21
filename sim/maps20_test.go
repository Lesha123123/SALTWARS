package sim

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func previewPlayers(n int, mode string) []Player {
	out := make([]Player, n)
	for i := range out {
		team := i + 1
		if mode == "teams" {
			team = 1 + i%2
		}
		out[i] = Player{ID: i + 1, Team: team, Faction: [...]string{"forge", "drift", "prism"}[i%3]}
	}
	return out
}

func TestPreviewMapsWireAndSize(t *testing.T) {
	for _, name := range []string{"ring", "delta"} {
		for n := 2; n <= 8; n++ {
			t.Run(fmt.Sprintf("%s/%d", name, n), func(t *testing.T) {
				ps := previewPlayers(n, "ffa")
				for i := 1; i < n; i++ {
					ps[i].Bot = true
				}
				g := New(Config{Map: name, Mode: "ffa", Minutes: 0, Players: ps, Seed: 410001})
				w := worldSizeFor(n)
				view := g.View(1)
				if view.W != w || view.H != w || len(view.Fog) != w*w || len(view.Terrain) != w*w || view.EndTick != 900*Hz || view.Objective != "control" || view.Goal != relayGoal {
					t.Fatalf("bad dimensions/timer or objective: %d×%d/%d/%d end=%d %s %d", view.W, view.H, len(view.Fog), len(view.Terrain), view.EndTick, view.Objective, view.Goal)
				}
				if len(view.Stations) != 3 || len(view.Deposits) != (map[string]int{"ring": 28, "delta": 32})[name] {
					t.Fatalf("wrong markers: stations=%d deposits=%d", len(view.Stations), len(view.Deposits))
				}
				for i := 1; i <= n; i++ {
					q := g.View(i)
					for _, e := range q.Entities {
						if e.Owner == i && e.Kind == "scout" {
							t.Fatal("free scout")
						}
					}
					if q.Pop != 3 || q.Cap != 12 || q.Ore != startOre {
						t.Fatalf("bad start %+v", q.Scores)
					}
				}
				deposits := make(map[int]bool)
				for _, d := range view.Deposits {
					tile := g.world.cell(vec{d.X, d.Y})
					if !g.world.ground(tile) {
						t.Fatalf("ore on wall %+v", d)
					}
					if deposits[tile] {
						t.Fatalf("overlapping ore cells %+v", d)
					}
					deposits[tile] = true
				}
				for i := range g.world.starts {
					d := view.Deposits[16+i]
					if q := distance(vec{d.X, d.Y}, g.world.starts[i]); q < 11 || q > 14 {
						t.Fatalf("bad expansion distance %.2f at %d", q, i)
					}
					for _, st := range view.Stations {
						if q := distance(vec{d.X, d.Y}, vec{st.X, st.Y}); q < 2.1 {
							t.Fatalf("expansion obstructs station at %.2f", q)
						}
					}
				}
				raw, _ := json.Marshal(view.Deposits)
				if strings.Contains(string(raw), "hp") || strings.Contains(string(raw), "id") {
					t.Fatal("deposits leaked live stocks or IDs")
				}
				raw2, _ := json.Marshal(g.View(n).Deposits)
				if string(raw) != string(raw2) {
					t.Fatal("static information differs by recipient")
				}
			})
		}
	}
}

func TestPreviewGateUsesActualCaptureAndKeepsFogMemory(t *testing.T) {
	g := New(Config{Map: "ring", Minutes: 0, Players: previewPlayers(2, "ffa")})
	m := g.world.middle()
	// A traveller can use the south shutter only when the visible station
	// is actually captured. A distant observer remembers the previous tile.
	s := g.createAt(1, "scout", m.add(vec{0, 14}), true)
	n := g.createAt(2, "scout", m.add(vec{1.8, 0}), true)
	tag := g.world.cell(m.add(vec{0, 11}))
	if g.directFit(s, m) || g.world.ground(tag) || len(g.world.passCells) < 12 {
		t.Fatal("shortcut was already physically open")
	}
	g.reveal()
	if g.View(1).Terrain[tag] != '#' {
		t.Fatal("first observation of shutter")
	}
	s.X, s.Y = g.byPlayer[1].home.x, g.byPlayer[1].home.y
	g.reveal()
	fog := g.View(1)
	if fog.Fog[tag] != '1' {
		t.Fatalf("shutter not out of sight: %c", fog.Fog[tag])
	}
	for range captureTicks - 1 {
		g.Step()
	}
	fog = g.View(1)
	if g.world.passOpen || fog.Stations[0].Owner != 0 {
		t.Fatal("partial capture leaked as owner/opening")
	}
	for _, e := range fog.Entities {
		if e.Kind == "relay" && (e.X == m.x && e.Y == m.y) {
			t.Fatal("hidden center has a live entity")
		}
	}
	g.Step()
	fog = g.View(1)
	if !g.world.passOpen || !g.world.ground(tag) || fog.Stations[0].Owner != 2 || fog.Terrain[tag] != '#' || fog.Fog[tag] != '1' {
		t.Fatalf("actual capture or stale terrain wrong: opened=%v station=%+v memory=%c/%c", g.world.passOpen, fog.Stations[0], fog.Terrain[tag], fog.Fog[tag])
	}
	s.X, s.Y = m.x, m.y+14
	g.reveal()
	if !g.directFit(s, m.add(vec{0, 3})) || g.View(1).Terrain[tag] != '.' {
		t.Fatal("open passage did not change actual movement / discovery")
	}
	n.HP = 0
	g.Step()
	if !g.world.passOpen {
		t.Fatal("passage reclosed once the occupier left")
	}
}

func TestPreviewEliminationTeamAndClock(t *testing.T) {
	p := previewPlayers(4, "teams")
	g := New(Config{Map: "ring", Mode: "teams", Objective: "elimination", Minutes: 10, Players: p})
	g.byPlayer[1].score = relayGoal + 2
	m := g.world.middle()
	g.createAt(1, "guard", m.add(vec{2, 0}), true)
	for range 12 * Hz {
		g.Step()
	}
	v := g.View(1)
	if v.Over || v.Goal != 0 || v.EndTick != 0 || v.Objective != "elimination" || v.Stations[0].Owner != 1 || v.Scores[0].Score != relayGoal+2 {
		t.Fatalf("scores ended an elimination game or failed to capture: %+v", v.Scores)
	}
	g.tick = 600*Hz - 1 // walk past a deliberately mismatched classic timeout
	g.Step()
	if g.Ended() || g.View(1).EndTick != 0 {
		t.Fatal("elimination inherited the control timeout")
	}
	g.alive(g.byPlayer[2].hq).HP = 0
	g.Step()
	if g.Ended() {
		t.Fatal("a surviving ally should continue")
	}
	g.alive(g.byPlayer[4].hq).HP = 0
	g.Step()
	if v := g.View(1); !v.Over || v.Winner != 1 {
		t.Fatalf("wrong last living team: %v / %d", v.Over, v.Winner)
	}

}

func TestPreviewTechnologyLegalQueueAndUpgrade(t *testing.T) {
	g := New(Config{Map: "delta", Minutes: 10, Players: previewPlayers(3, "ffa")})
	for _, p := range g.players {
		t.Run(p.Faction, func(t *testing.T) {
			tch, _ := factionTech(p.Faction)
			p.ore = 700
			if g.Command(p.ID, Command{Op: "tech", Kind: tch.ID}) == nil {
				t.Fatal("researched without a finished yard")
			}
			workers := []int{}
			for _, e := range g.actors {
				if e.Owner == p.ID && e.Kind == "worker" {
					workers = append(workers, e.ID)
				}
			}
			g.botPlace(p, g.workersByID(workers), "yard", p.home, g.world.middle().sub(p.home).unit())
			var yard *actor
			for i := 0; i < 30*Hz && yard == nil; i++ {
				g.Step()
				for _, e := range g.actors {
					if e.Kind == "yard" && e.Owner == p.ID && e.Build >= 1 {
						yard = e
						break
					}
				}
			}
			if yard == nil {
				t.Fatal("ordinary construction failed")
			}
			unitOrder := Command{Op: "train", IDs: []int{yard.ID}, Kind: tch.Upgrade}
			if err := g.Command(p.ID, unitOrder); err != nil {
				t.Fatalf("early yard unit must not require research: %v", err)
			}
			steps(g, int(baseSpecs[tch.Upgrade].Seconds*Hz)+2)
			existing := firstActor(g, p.ID, tch.Upgrade)
			if existing == nil || p.research.complete {
				t.Fatal("pre-tech unit not produced")
			}
			beforeSpec := existing.spec
			before := p.ore
			if err := g.Command(p.ID, Command{Op: "tech", Kind: tch.ID}); err != nil {
				t.Fatal(err)
			}
			if p.ore != before-tch.Cost {
				t.Fatal("wrong technology payment")
			}
			for range tch.Seconds*Hz - 1 {
				g.Step()
			}
			if p.research.complete || existing.spec.Speed != beforeSpec.Speed || existing.spec.Sight != beforeSpec.Sight {
				t.Fatal("enabled improved stats a tick early")
			}
			if v := g.View(p.ID).Technologies[0]; v.State != "researching" || v.Progress <= 0 || v.Progress >= 1 {
				t.Fatalf("bad progress %+v", v)
			}
			g.Step()
			if !p.research.complete || !reflect.DeepEqual(existing.spec, g.spec(p, tch.Upgrade)) {
				t.Fatal("existing unit did not receive improvement")
			}
			if err := g.Command(p.ID, unitOrder); err != nil {
				t.Fatal(err)
			}
			if g.Command(p.ID, Command{Op: "tech", Kind: tch.ID}) == nil {
				t.Fatal("research can be purchased twice")
			}
			other := p.ID%3 + 1
			if v := g.View(other).Technologies[0]; v.ID == tch.ID {
				t.Fatalf("enemy research leaked %+v", v)
			}
			for range 14 * Hz {
				g.Step()
			}
			var unit *actor
			for _, e := range g.actors {
				if e.Kind == tch.Upgrade && e.Owner == p.ID && e.ID != existing.ID {
					unit = e
				}
			}
			if unit == nil {
				t.Fatal("paid unit not produced")
			}
			if tch.Upgrade == "repairer" {
				existing.ord.kind = "move" // measure one repairer; another may legitimately heal too
				yard.HP -= 30
				before := yard.HP
				unit.X, unit.Y = yard.X+1.5, yard.Y
				g.tick = g.tick / Hz * Hz
				g.stepRepairs()
				if yard.HP != before+7 {
					t.Fatalf("repair failed: %d->%d", before, yard.HP)
				}
				unit.ord.kind = "move"
				g.stepRepairs()
				if yard.HP != before+7 {
					t.Fatal("repair happened during a movement order")
				}
			}
			if tch.Upgrade == "observer" {
				if unit.spec.Damage != 0 || unit.still < 2*Hz {
					t.Fatal("stationary observer unable to settle or can fight")
				}
			}
			if tch.Upgrade == "interceptor" {
				if unit.spec.Speed <= baseSpecs["scout"].Speed || unit.spec.HP >= baseSpecs["scout"].HP {
					t.Fatal("flanker is not more mobile and fragile")
				}
			}
		})
	}
}

func (g *Game) workersByID(ids []int) (out []*actor) {
	for _, id := range ids {
		if e := g.alive(id); e != nil {
			out = append(out, e)
		}
	}
	return out
}

func TestPreviewRichOreIsActuallyFaster(t *testing.T) {
	ready := func(rich bool) (int, int) {
		g := New(Config{Map: "delta", Players: previewPlayers(2, "ffa")})
		h := g.byPlayer[1].home
		var worker *actor
		for _, e := range g.actors {
			if e.Owner == 1 && e.Kind == "worker" {
				worker = e
				break
			}
		}
		q := g.createAt(0, "ore", h.add(vec{0, 2.5}), true)
		q.rich = rich
		worker.X, worker.Y = q.X+1, q.Y
		g.reveal()
		if err := g.Command(1, Command{Op: "mine", IDs: []int{worker.ID}, Target: q.ID}); err != nil {
			t.Fatal(err)
		}
		for tick := 1; tick <= 40; tick++ {
			g.Step()
			if worker.cargo > 0 {
				return tick, worker.cargo
			}
		}
		return 0, 0
	}
	a, ac := ready(false)
	b, bc := ready(true)
	if a != 34 || b != 25 || ac != 6 || bc != 6 {
		t.Fatalf("model falsely advertised faster mining %d/%d ticks, %d/%d cargo", a, b, ac, bc)
	}
}

func TestPreviewFlankRetakeAfterRidge(t *testing.T) {
	for _, name := range []string{"ring", "delta"} {
		t.Run(name, func(t *testing.T) {
			g := New(Config{Map: name, Mode: "ffa", Objective: "elimination", Seed: 1025, Players: previewPlayers(8, "ffa")})
			left, right := 1, 5
			for _, id := range []int{left, right} {
				if err := g.Command(id, Command{Op: "train", IDs: []int{g.byPlayer[id].hq}, Kind: "scout"}); err != nil {
					t.Fatal(err)
				}
			}
			steps(g, int(baseSpecs["scout"].Seconds*Hz)+2)
			flank := g.stations[1]
			o := pos(flank)
			a, b := firstActor(g, left, "scout"), firstActor(g, right, "scout")
			if a == nil || b == nil {
				t.Fatal("must pay for both scouts")
			}
			move := func(e *actor, q vec) {
				if err := g.Command(e.Owner, Command{Op: "move", IDs: []int{e.ID}, X: q.x, Y: q.y}); err != nil {
					t.Fatal(err)
				}
			}
			move(a, o.add(g.byPlayer[left].home.sub(o).unit().scale(1.7)))
			until := g.tick + 65*Hz
			for flank.Owner != left && g.tick < until {
				g.Step()
			}
			if flank.Owner != left {
				t.Fatalf("first capture failed from %v", pos(a))
			}
			first := g.tick
			move(a, g.byPlayer[left].home)
			until = g.tick + 30*Hz
			for distance(pos(a), o) < 7 && g.tick < until {
				g.Step()
			}
			if distance(pos(a), o) < 7 {
				t.Fatalf("lifted scout still occupies the approach: %v", pos(a))
			}
			move(b, o.add(g.byPlayer[right].home.sub(o).unit().scale(1.7)))
			until = g.tick + 65*Hz
			for flank.Owner != right && g.tick < until {
				if v := g.View(2).Stations[1]; v.Owner != left {
					t.Fatalf("public state advanced before actual recapture: %+v", v)
				}
				g.Step()
			}
			if flank.Owner != right {
				t.Fatalf("paid recapture failed from %v", pos(b))
			}
			if g.world.passOpen || g.View(2).Stations[1].Owner != right {
				t.Fatal("wrong public recapture or flank incorrectly opened terrain")
			}
			t.Logf("%s first paid capture at %.1fs, opposite recapture %.1fs", name, float64(first)/Hz, float64(g.tick)/Hz)
		})
	}
}

func TestPreviewObserverAndInterceptorAreCounterChoices(t *testing.T) {
	t.Run("prism sees farther only while parked", func(t *testing.T) {
		g := New(Config{Map: "delta", Players: previewPlayers(3, "ffa")})
		q := g.world.middle()
		fixtureOpenPatch(g, q, 13)
		sc := g.createAt(3, "observer", q, true)
		spy := g.createAt(2, "worker", q.add(vec{10, 0}), true)
		viewSees := func() bool {
			for _, e := range g.View(3).Entities {
				if e.ID == spy.ID {
					return true
				}
			}
			return false
		}
		g.reveal()
		if viewSees() {
			t.Fatal("long sight available before standing still")
		}
		steps(g, 2*Hz-1)
		if viewSees() {
			t.Fatal("long sight charged early")
		}
		g.Step()
		if !viewSees() {
			t.Fatal("parked observer did not extend actual vision")
		}
		g.world.terrain[g.world.cell(q.add(vec{4, 0}))] = '#'
		clear(g.world.sightCache)
		g.reveal()
		if viewSees() {
			t.Fatal("extended vision sees through rock")
		}
		g.world.terrain[g.world.cell(q.add(vec{4, 0}))] = '.'
		clear(g.world.sightCache)
		if err := g.Command(3, Command{Op: "move", IDs: []int{sc.ID}, X: q.x - 3, Y: q.y}); err != nil {
			t.Fatal(err)
		}
		g.Step()
		if viewSees() || sc.still != 0 {
			t.Fatal("long sight did not reset with real movement")
		}
	})
	t.Run("flanker is checked by ranged infantry", func(t *testing.T) {
		for _, against := range []string{"scout", "guard"} {
			g := New(Config{Map: "delta", Players: previewPlayers(3, "ffa")})
			q := g.world.middle()
			fixtureOpenPatch(g, q, 8)
			a := g.createAt(2, "interceptor", q.add(vec{-1.1, 0}), true)
			b := g.createAt(3, against, q, true)
			g.reveal()
			if err := g.Command(2, Command{Op: "attack", IDs: []int{a.ID}, Target: b.ID}); err != nil {
				t.Fatal(err)
			}
			if err := g.Command(3, Command{Op: "attack", IDs: []int{b.ID}, Target: a.ID}); err != nil {
				t.Fatal(err)
			}
			steps(g, 10*Hz)
			if (a.HP > 0) != (against == "scout") || (b.HP > 0) == (against == "scout") {
				t.Fatalf("no useful tradeoff versus %s hp=%d/%d", against, a.HP, b.HP)
			}
		}
	})
}

func TestPreviewControlRewardsPresenceAtActualWeights(t *testing.T) {
	g := New(Config{Map: "ring", Objective: "control", Minutes: 10, Players: previewPlayers(2, "ffa")})
	var guards []*actor
	for _, r := range g.stations {
		q := pos(r).add(vec{0, 1.3})
		guards = append(guards, g.createAt(1, "guard", q, true))
	}
	steps(g, 6*Hz)
	p := g.byPlayer[1]
	if p.score != 7 {
		t.Fatalf("first two scoring seconds must be 3+4; got %d", p.score)
	}
	for _, e := range guards {
		e.X, e.Y = p.home.x, p.home.y
	}
	steps(g, 2*Hz)
	if p.score != 7 {
		t.Fatal("empty stations awarded points")
	}
	p.score = relayGoal - 2
	guards[0].X, guards[0].Y = g.stations[0].X, g.stations[0].Y+1.3
	steps(g, Hz)
	v := g.View(2)
	if !v.Over || v.Winner != 1 || v.Goal != relayGoal || v.Reason != "Победа по очкам ретрансляторов" {
		t.Fatalf("wrong control ending: over=%v winner=%d goal=%d reason=%q", v.Over, v.Winner, v.Goal, v.Reason)
	}
}

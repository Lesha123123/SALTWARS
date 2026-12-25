package sim

import "testing"

func siphonActivityView(g *Game, viewer, id int) Entity {
	for _, e := range g.View(viewer).Entities {
		if e.ID == id {
			return e
		}
	}
	return Entity{}
}

func TestIrisSiphonActivityActualCreditAndDepletion(t *testing.T) {
	for _, rich := range []bool{false, true} {
		g := irisMatch(t)
		p := g.byPlayer[1]
		s := irisStructures(g, 1, siphonKind)[0]
		vein := g.alive(s.siphonOre)
		vein.HP = 20
		vein.rich = rich
		period := workTicks
		if rich {
			period = richWorkTicks
		}
		check := func(active bool, last int) {
			t.Helper()
			e := siphonActivityView(g, 1, s.ID)
			if e.ID != s.ID || e.Extracting != active || e.Delivered != last || e.Cargo != 0 || e.Receiver != 0 {
				t.Fatal("owner activity", e, active, last)
			}
		}
		check(false, 0) // ready but not yet processed one tick
		g.Step()
		check(true, 0)
		for range period - 2 {
			g.Step()
		}
		if p.ore != 180 || vein.HP != 20 {
			t.Fatal("early credit")
		}
		check(true, 0)
		g.Step()
		if p.ore != 198 || p.mined != 18 || vein.HP != 2 {
			t.Fatal("first actual credit")
		}
		check(true, g.tick)
		for range period {
			g.Step()
		}
		last := g.tick
		if p.ore != 200 || p.mined != 20 || vein.HP != 0 {
			t.Fatal("terminal partial credit")
		}
		check(false, last) // last pulse genuine; no continuing work
		for range period {
			g.Step()
		}
		check(false, last)
		if p.ore != 200 || p.mined != 20 {
			t.Fatal("unexpected repeat credit")
		}
		if foe := siphonActivityView(g, 2, s.ID); foe.ID != 0 {
			t.Fatal("hidden siphon visible")
		}
		// Once legitimately visible, even the hostile client does not get
		// the owner's work flag, batch tick, resource or hidden source ID.
		w := firstActor(g, 2, "worker")
		w.X = s.X + 1.6
		w.Y = s.Y
		g.reveal()
		if foe := siphonActivityView(g, 2, s.ID); foe.ID != s.ID || foe.Extracting || foe.Delivered != 0 || foe.Receiver != 0 || foe.Cargo != 0 {
			t.Fatal("foreign private activity", foe)
		}
		s.HP = 0
		g.removeDead()
		if dead := siphonActivityView(g, 1, s.ID); dead.ID != 0 {
			t.Fatal("dead siphon advertised activity")
		}
	}
}

func TestIrisSiphonActivityPaidFoundationAndAllyPrivacy(t *testing.T) {
	g := New(Config{Seed: 17, Expanded: true, Map: "dams", Mode: "teams", Objective: "elimination", Players: []Player{{ID: 1, Team: 1, Faction: "prism"}, {ID: 2, Team: 1, Faction: "prism"}, {ID: 3, Team: 2, Faction: "forge"}, {ID: 4, Team: 2, Faction: "drift"}}})
	p := g.byPlayer[1]
	h := g.alive(p.hq)
	v := g.nearestSiphon(p, h, g.localCluster(h))
	if v == nil {
		t.Fatal("no free vein")
	}
	if err := g.Command(1, Command{Op: "train", IDs: []int{h.ID}, Kind: siphonKind, Target: v.ID}); err != nil {
		t.Fatal(err)
	}
	var s *actor
	for _, a := range irisStructures(g, 1, siphonKind) {
		if a.Build < 1 {
			s = a
		}
	}
	if s == nil || p.ore != 80 {
		t.Fatal("paid foundation")
	}
	check := func(active bool, last int) {
		t.Helper()
		e := siphonActivityView(g, 1, s.ID)
		if e.Extracting != active || e.Delivered != last {
			t.Fatal(e)
		}
	}
	check(false, 0)
	for i := 0; i < 200 && s.Build < 1; i++ {
		g.Step()
		if s.Build < 1 {
			check(false, 0)
		}
	}
	if s.Build != 1 {
		t.Fatal("paid foundation never finished")
	}
	check(false, 0)
	g.Step()
	check(true, 0)
	for i := 1; i < workTicks && s.delivered == 0; i++ {
		g.Step()
	}
	if s.delivered == 0 {
		t.Fatal("paid source never credited")
	}
	check(true, s.delivered)
	if ally := siphonActivityView(g, 2, s.ID); ally.ID != s.ID || ally.Extracting || ally.Delivered != 0 {
		t.Fatal("ally private siphon activity", ally)
	}
	// Simulate actual source loss while the stored work progress is nonzero.
	g.Step()
	if s.work == 0 {
		t.Fatal("fixture requires a live partial extraction")
	}
	check(true, s.delivered)
	v.HP = 0
	g.reveal()
	check(false, s.delivered)
}

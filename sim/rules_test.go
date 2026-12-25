package sim

import "testing"

func TestRulesContract(t *testing.T) {
	if Catalog().Goal != 1350 || reserveWait != 250 || Hz != 10 || startOre != 180 || classicCap != 36 ||
		captureTicks != 45 || stealTicks != 55 || hardQueue != 5 || mineTicks(3) != 34 || mineTicks(4) != 44 {
		t.Fatal("base rules changed")
	}
	for _, m := range []struct {
		id           string
		home, centre int
	}{{"ring", 1680, 2280}, {"delta", 1240, 3880}} {
		layout := mapOf(m.id)
		if layout.localOre+layout.spareOre != m.home || layout.coreOre*layout.coreCount != m.centre || len(layout.objectives) != 3 {
			t.Fatal("map rules changed", m.id)
		}
	}
	for _, q := range []struct {
		kind               string
		cost, pop, seconds int
	}{
		{"worker", 40, 1, 8}, {"scout", 55, 1, 10}, {"guard", 78, 2, 10}, {"heavy", 142, 3, 18},
		{"yard", 100, 0, 15}, {"depot", 75, 0, 11}, {"tower", 115, 0, 17},
	} {
		s := Catalog().Kinds[q.kind]
		if s.Cost != q.cost || s.Pop != q.pop || s.Seconds != float64(q.seconds) {
			t.Fatal(q.kind, s)
		}
		for _, f := range Catalog().Factions {
			spec := specFor(f.ID, q.kind)
			ticks := q.seconds * Hz
			if f.ID == "forge" {
				if q.pop == 0 {
					ticks = ticks * 8 / 10
				}
			}
			if spec.Cost != q.cost || spec.Pop != q.pop || int(spec.Seconds*Hz+.5) != ticks {
				t.Fatal("faction production", f.ID, q.kind)
			}
		}
		t.Logf("%s cost=%d pop=%d base=%.1fs forge=%.1fs", q.kind, s.Cost, s.Pop, s.Seconds, specFor("forge", q.kind).Seconds)
	}
}

func TestQueuedProductionCountsExactlyOnce(t *testing.T) {
	for _, f := range Catalog().Factions {
		g := New(Config{Players: []Player{{ID: 1, Faction: f.ID}, {ID: 8}}})
		p := g.byPlayer[1]
		p.ore = 1000
		hq := g.alive(p.hq)
		yard := g.createAt(1, "yard", p.home.add(vec{3, 0}), true)
		order := func(q *actor, kind string) error {
			return g.Command(1, Command{Op: "train", IDs: []int{q.ID}, Kind: kind})
		}
		check := func(expectedPop, budget, nh, ny int) {
			v := g.View(1)
			if v.Ore != budget || v.Pop != expectedPop || v.Cap != 12 || len(hq.queue) != nh || len(yard.queue) != ny {
				t.Fatal(f.ID, "wanted pop, stock, queues", expectedPop, budget, nh, ny, "got", v.Pop, v.Ore, len(hq.queue), len(yard.queue))
			}
			for _, e := range v.Entities {
				if e.ID == p.hq && len(e.Queue) != nh || e.ID == yard.ID && len(e.Queue) != ny {
					t.Fatal("view queue mismatch")
				}
			}
		}
		for i := 0; i < 5; i++ {
			if err := order(hq, "worker"); err != nil {
				t.Fatal(err)
			}
		}
		if order(hq, "scout") == nil {
			t.Fatal("sixth queue entry accepted")
		}
		check(8, 800, 5, 0)
		if err := order(yard, "heavy"); err != nil {
			t.Fatal(err)
		}
		if order(yard, "guard") == nil {
			t.Fatal("overbooked population")
		}
		check(11, 658, 5, 1)
		if err := g.Command(p.ID, Command{Op: "cancel", IDs: []int{hq.ID}}); err != nil {
			t.Fatal(err)
		}
		check(10, 698, 4, 1)
		for _, w := range mineWorkers(g, p.ID) {
			if err := g.Command(p.ID, Command{Op: "stop", IDs: []int{w}}); err != nil {
				t.Fatal(err)
			}
		}
		steps(g, 80)
		check(10, 698, 3, 1)
		if p.spent != 342 || p.refunded != 40 || p.made != 1 {
			t.Fatal("payment or production counted twice")
		}
	}
}

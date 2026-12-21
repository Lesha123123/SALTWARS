package sim

import "testing"

func TestMapGeographyAndOreBudget(t *testing.T) {
	centres := []vec{{32.5, 32.5}}
	for _, m := range RadialMaps() {
		g := New(Config{Map: m.ID, Players: []Player{{ID: 1}, {ID: 8}}})
		var core, local, weight, coreCount, rocks int
		for _, v := range g.world.terrain {
			if v == '#' {
				rocks++
			}
		}
		for _, e := range g.actors {
			if e.Kind != "ore" {
				continue
			}
			weight += e.HP
			if distance(pos(e), centres[0]) < 12 {
				core += e.HP
				coreCount++
			} else {
				local += e.HP
			}
			if !g.world.terrainFits(pos(e), e.spec.Radius) {
				t.Errorf("%s ore clipping at %v", m.ID, pos(e))
			}
		}
		layout := mapOf(m.ID)
		if coreCount != layout.coreCount || core != layout.coreCount*layout.coreOre || local != 8*(layout.localOre+layout.spareOre+map[string]int{"ring": 600, "delta": 560}[m.ID]) {
			t.Fatal("changed budget", m.ID, coreCount, core, local)
		}
		for i, h := range g.world.starts {
			n, near := 0, 0
			for _, e := range g.actors {
				if e.Kind != "ore" {
					continue
				}
				if distance(pos(e), h) <= 7.5 {
					n += e.HP
				}
				if distance(pos(e), centres[0]) < 12 && distance(pos(e), h) < 23 {
					near++
				}
			}
			if n != layout.localOre+layout.spareOre || near < 1 {
				t.Errorf("%s seat %d unequal access ore=%d near=%d", m.ID, i, n, near)
			}
		}
		t.Logf("%s blocked(incl. border)=%d/4225, total=%d, per base=%d contested=%d", m.ID, rocks, weight, local/8, core)
	}
}
func TestManeuverDoesNotReadConcealedRelayStatus(t *testing.T) {
	for _, style := range botProfiles {
		a, b := newDuels(0), newDuels(0)
		for _, g := range []*Game{a, b} {
			p := g.byPlayer[2]
			p.Bot = true
			p.bot.strategy = style
			fixtureScout(g, 2).X = 32.5
			fixtureScout(g, 2).Y = 7.5
			g.reveal()
		}
		for _, r := range b.actors {
			if r.Kind == "relay" {
				if b.canSee(b.byPlayer[2], r) {
					t.Fatal("unexpected visibility")
				}
				r.Owner = 7
				r.claim = 7
			}
		}
		steps(a, 28)
		steps(b, 28)
		x, y := fixtureScout(a, 2), fixtureScout(b, 2)
		if x.ord.goal != y.ord.goal || x.ord.kind != y.ord.kind || pos(x) != pos(y) {
			t.Fatalf("%s hidden relay changed opening", style)
		}
	}
}

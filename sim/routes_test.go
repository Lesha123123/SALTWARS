package sim

import "testing"

func TestAdjacentOpeningRoutes(t *testing.T) {
	for _, m := range RadialMaps() {
		var paired [2][8]int
		for k, direction := range []int{-1, 1} {
			var times [8]int
			for seat := range starts {
				roster := make([]Player, len(starts))
				for i := range roster {
					roster[i] = Player{ID: i + 1}
				}
				g := New(Config{Players: roster, Map: m.ID, Seed: int64(seat)})
				sc := fixtureScout(g, 1)
				next := g.world.starts[(seat+direction+8)%8]
				goal := next.add(g.world.middle().sub(next).unit().scale(3))
				if err := g.Command(1, Command{Op: "move", IDs: []int{sc.ID}, X: goal.x, Y: goal.y}); err != nil {
					t.Fatal(err)
				}
				target := g.alive(g.byPlayer[1+(direction+8)%8].hq)
				for g.tick < 500 && !g.canSee(g.byPlayer[1], target) {
					g.Step()
					if !g.world.terrainFits(pos(sc), sc.spec.Radius) {
						t.Fatal("clipped")
					}
				}
				times[seat] = g.tick
				if g.tick == 500 {
					t.Errorf("%s seat=%d dir=%d scout never saw HQ at %v stopped %v", m.ID, seat, direction, next, pos(sc))
				}
			}
			t.Logf("%s neighbour direction=%d enemy HQ first seen (ds): %v", m.ID, direction, times)
			paired[k] = times
		}
		// 180-degree equivalents within the same direction must not
		// reproduce the old compass-dependent reveal order.
		for k := range paired {
			for i := 0; i < 4; i++ {
				if absInt(paired[k][i]-paired[k][i+4]) > 14 {
					t.Errorf("opposite headings differ >1.4s on %s pair %d: %v", m.ID, i, paired[k])
				}
			}
		}
	}
}

func TestDualDepositThroughput(t *testing.T) {
	for _, m := range RadialMaps() {
		for _, f := range Catalog().Factions {
			var a, b [8]int
			for i := range starts {
				g := New(Config{Players: []Player{{ID: 1, Faction: f.ID}, {ID: 8}}, Map: m.ID, Seed: int64(i)})
				p := g.byPlayer[1]
				for n := 0; n < 3; n++ {
					if err := g.Command(1, Command{Op: "train", IDs: []int{p.hq}, Kind: "worker"}); err != nil {
						t.Fatal(err)
					}
				}
				steps(g, 600)
				a[i] = p.mined
				steps(g, 900)
				b[i] = p.mined
			}
			t.Logf("%s %s mined 60s %v 150s %v", m.ID, f.ID, a, b)
			for _, yield := range b {
				if absInt(yield-b[0]) > 24 {
					t.Fatal("six-worker yield differs by more than four deliveries", m.ID, f.ID, b)
				}
			}
		}
	}
}

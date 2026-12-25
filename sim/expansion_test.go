package sim

import "testing"

func liveBoard(id string, n int) Config {
	c := Config{Map: id, Mode: "teams", Objective: "control", Expanded: true}
	for i := 0; i < n; i++ {
		c.Players = append(c.Players, Player{ID: i + 1, Team: i%2 + 1, Faction: []string{"forge", "drift", "prism", "bastion"}[i%4]})
	}
	return c
}
func TestLiveBoards(t *testing.T) {
	for _, id := range []string{"ring", "delta", "dams", "quarry", "reservoir"} {
		for _, n := range []int{2, 4, 8} {
			c := liveBoard(id, n)
			g := New(c)
			if g == nil {
				if n == 8 && id == reservoirMap {
					continue
				}
				t.Fatal(id, n)
			}
			c.Expanded = false
			old := New(c)
			w := &g.world
			if id == damsMap || id == quarryMap {
				wantDeposits := 58
				if id == quarryMap {
					wantDeposits = 59
				}
				if w.width() != 154 || len(g.deposits) != wantDeposits || len(g.baseSites) != 16 {
					t.Fatal("static map geometry", id)
				}
				if n == 8 && old != nil {
					t.Fatal("Classic admitted 8")
				}
			} else if id == reservoirMap {
				if w.width() != 154 || len(g.deposits) != 60 || len(g.baseSites) != 16 {
					t.Fatal("static Reservoir geometry")
				}
				if n == 8 && old != nil {
					t.Fatal("Classic admitted 8")
				}
			} else if id == "delta" {
				if w.width() != 178 || len(g.deposits) != 56 || len(g.baseSites) != 16 || old == nil || old.world.width() != worldSizeFor(n) {
					t.Fatal("static Delta/Classic geometry")
				}
			} else if id == ringMap {
				if w.width() != 154 || len(g.deposits) != 60 || len(g.baseSites) != 16 {
					t.Fatal("static Ring geometry")
				}
				if old == nil || old.world.width() != worldSizeFor(n) || len(old.baseSites) != 0 {
					t.Fatal("Classic Ring changed")
				}
			} else if w.width() != 2*old.world.width() || len(g.deposits) != len(old.deposits)+len(w.publicStarts()) {
				t.Errorf("%s %d: size %d deposits %d vs %d", id, n, w.width(), len(g.deposits), len(old.deposits))
			}
			seen := make([]bool, len(w.terrain))
			q := []int{w.cell(g.players[0].home)}
			for len(q) > 0 {
				a := q[0]
				q = q[1:]
				if seen[a] {
					continue
				}
				seen[a] = true
				for _, j := range []int{a + 1, a - 1, a + w.width(), a - w.width()} {
					if w.ground(j) && !seen[j] {
						q = append(q, j)
					}
				}
			}
			for _, a := range g.actors {
				if !seen[w.cell(pos(a))] {
					t.Errorf("%s %d unreachable %s %v", id, n, a.Kind, pos(a))
				}
			}
			for i := 0; i < 200; i++ {
				g.Step()
				for _, a := range g.actors {
					if a.spec.Speed > 0 && !w.terrainFits(pos(a), a.spec.Radius) {
						t.Fatalf("%s %s in cliff", id, a.Kind)
					}
				}
			}
			for _, p := range g.players {
				if p.ore <= startOre {
					t.Errorf("%s %d player %d not mining", id, n, p.ID)
				}
			}
		}
	}
}
func TestBaseRevealAndDelivery(t *testing.T) {
	g := New(liveBoard("ring", 2))
	p := g.byPlayer[1]
	h := g.alive(p.hq)
	var worker *actor
	for _, e := range g.actors {
		if e.Kind == "worker" && e.Owner == 1 {
			worker = e
			break
		}
	}
	worker.cargo = 5
	if err := g.Command(1, Command{Op: "deliver", IDs: []int{worker.ID}, Target: h.ID}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 50 && worker.cargo > 0; i++ {
		g.Step()
	}
	if worker.cargo != 0 || p.ore < startOre+5 {
		t.Fatal("delivery failed")
	}
	b := g.createAt(1, "tower", pos(h), true)
	h.HP = 0
	g.Step()
	// The approved common durability changed the tower from 510 to 390.
	if p.out || b.spec.Range != 6.4 || b.HP != 390 {
		t.Fatal("premature loss or tower")
	}
	for i := 0; i < 60*Hz-1; i++ {
		g.Step()
	}
	if g.canSee(g.byPlayer[2], b) {
		t.Fatal("early reveal")
	}
	g.Step()
	if !g.canSee(g.byPlayer[2], b) || g.canSee(g.byPlayer[2], worker) {
		t.Fatal("incorrect exposure")
	}
	b.HP = 0
	g.Step()
	if !p.out || g.winner != 2 {
		t.Fatal("last building")
	}
}
func TestCornerStep(t *testing.T) {
	w := world{size: 3, terrain: []byte("....#....")}
	a, b := vec{.71, .9}, vec{.9, .71}
	if !w.terrainFits(a, .3) || !w.terrainFits(b, .3) || w.clearStep(a, b, .3) {
		t.Fatal("corner cut")
	}
}

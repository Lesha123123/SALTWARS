package sim

import "testing"

// Reproduces the player's 4.3.0 screenshot witness, reflected to all four
// physical shoulders. No fake art wall, no occupancy test on a sprite.
func TestReservoir154FourShoulderGapsClosed(t *testing.T) {
	g := reservoirMatch(4, "teams", 42, "forge")
	w := &g.world
	n := float64(w.width())
	if n != 154 {
		t.Fatal("wrong board")
	}
	for _, rx := range []bool{false, true} {
		for _, ry := range []bool{false, true} {
			mirror := func(x, y float64) vec {
				if rx {
					x = n - x
				}
				if ry {
					y = n - y
				}
				return vec{x, y}
			}
			for _, r := range []float64{.26, .47} {
				for _, x := range []float64{2.5, 3, 3.5, 4.5, 5.5} {
					a, b := mirror(x, 29.5), mirror(x, 43.5)
					if w.terrainFits(a, r) && w.terrainFits(b, r) && (w.clearStep(a, b, r) || w.clearStep(b, a, r)) {
						t.Fatal("old through-painted-rock path remains", rx, ry, x, r)
					}
				}
			}
			for _, kind := range []string{"worker", "heavy"} {
				for _, reverse := range []bool{false, true} {
					a, b := mirror(6.5, 30.5), mirror(3.5, 46.5)
					if reverse {
						a, b = b, a
					}
					r := g.spec(g.byPlayer[1], kind).Radius
					if !g.clearAt(a, r, 0, false) || !g.clearAt(b, r, 0, false) {
						t.Fatal("fixture endpoint illegal", rx, ry, kind, a, b)
					}
					u := g.createAt(1, kind, a, true)
					if g.directFit(u, b) {
						t.Fatal("actual direct move still crosses shoulder", rx, ry, kind, reverse)
					}
					g.reveal()
					if err := g.Command(1, Command{Op: "move", IDs: []int{u.ID}, X: b.x, Y: b.y}); err != nil {
						t.Fatal(err)
					}
					for i := 0; i < 100; i++ {
						before := pos(u)
						g.Step()
						q := pos(u)
						if !w.terrainFits(q, r) || !w.clearStep(before, q, r) {
							t.Fatal("actual actor entered or swept across rock", rx, ry, kind, reverse, before, q)
						}
						if distance(q, b) < .18 {
							break
						}
					}
					t.Logf("corner rx=%t ry=%t %s reverse=%t: real move from %v towards %v, actual reached %v without terrain penetration", rx, ry, kind, reverse, a, b, pos(u))
					u.HP = 0
					g.removeDead()
				}
			}
		}
	}
}

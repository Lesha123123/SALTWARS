package sim

import (
	"math"
	"testing"
)

func TestCornerJourney(t *testing.T) {
	for _, id := range []string{"ring", "delta", "quarry", "dams", "reservoir"} {
		for _, n := range []int{2, 4, 8} {
			{
				for _, rev := range []bool{false, true} {
					c := liveBoard(id, n)

					g := New(c)
					if g == nil {
						continue
					}
					size := float64(g.world.width())
					corner := func(f float64) vec {
						best := math.Inf(1)
						var out vec
						for i := range g.world.terrain {
							p := g.world.center(i)
							y := f
							if rev {
								y = size - f
							}
							d := distance(p, vec{f, y})
							if d < best && g.clearAt(p, .3, 0, false) {
								out = p
								best = d
							}
						}
						return out
					}
					from, to := corner(0), corner(size)
					u := firstActor(g, 1, "worker")
					u.X, u.Y = from.x, from.y
					if err := g.Command(1, Command{Op: "move", IDs: []int{u.ID}, X: to.x, Y: to.y}); err != nil {
						t.Fatal(err)
					}
					for i := 0; i < 1400 && u.ord.kind == "move"; i++ {
						g.Step()
					}
					t.Logf("%s %d %s %t %.1f %.1f", id, n, "forge", rev, float64(g.tick)/Hz, distance(pos(u), to))
					if distance(pos(u), to) > .2 || g.tick > 140*Hz || g.tick < 55*Hz {
						t.Errorf("journey out of bounds")
					}
				}
			}
		}
	}
}

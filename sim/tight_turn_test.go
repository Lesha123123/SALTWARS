package sim

import (
	"fmt"
	"testing"
)

// These poses are from two actual paid heavy units on opposite sides of
// separate rock corners. A clear route exists. Taking a direct step would
// clip the rock, and the old projected lateral step fell below 0.015.
func TestTightTurnHeavy(t *testing.T) {
	for i, c := range []struct{ start, waypoint, block vec }{
		{vec{23.55032, 45.19470}, vec{23.5, 44.5}, vec{24.5, 44.5}},
		{vec{53.44413, 26.16896}, vec{53.5, 25.5}, vec{52.5, 25.5}},
	} {
		for turn := 0; turn < 4; turn++ {
			rot := func(v vec) vec {
				m := vec{32.5, 32.5}
				return m.add(centeredQuarter(v.sub(m), turn))
			}
			start, target := rot(c.start), rot(c.waypoint)
			for _, op := range []string{"move", "assault"} {
				t.Run(fmt.Sprintf("%d/%d/%s", i, turn, op), func(t *testing.T) {
					g := stoppedRoster(t, "delta", 930201)
					fixtureOpenPatch(g, target, 4)
					g.world.terrain[g.world.cell(rot(c.block))] = '#'
					e := g.createAt(2, "heavy", start, true)
					g.reveal()
					fits := func(p vec) bool { return g.clearAt(p, e.spec.Radius, e.ID, false) }
					step := e.spec.Speed / Hz
					if !fits(start) || !fits(target) || g.directFit(e, target) || fits(start.add(target.sub(start).unit().scale(step))) {
						t.Fatal("test requires valid poses but an obstructed first direct step")
					}
					if err := g.Command(2, Command{Op: op, IDs: []int{e.ID}, X: target.x, Y: target.y}); err != nil {
						t.Fatal(err)
					}
					for j := 0; j < 2*Hz; j++ {
						p := pos(e)
						g.Step()
						q := pos(e)
						if distance(p, q) > step+1e-9 {
							t.Fatalf("excess movement %v -> %v in one tick", p, q)
						}
						for n := 1; n <= 8; n++ {
							if !fits(p.add(q.sub(p).scale(float64(n) / 8))) {
								t.Fatalf("crossed solid at tick %d, %v -> %v", j, p, q)
							}
						}
					}
					if d := distance(pos(e), target); d >= .13 || e.ord.kind != "" {
						t.Fatalf("failed to round the corner: start=%v, end=%v, left=%.4f, order=%s", start, pos(e), d, e.ord.kind)
					}
				})
			}
		}
	}
}

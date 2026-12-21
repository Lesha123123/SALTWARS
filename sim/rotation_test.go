package sim

import "testing"

func turn(p vec, n, size int) vec {
	for i := 0; i < n; i++ {
		p = vec{float64(size) - p.y, p.x}
	}
	return p
}

// A* tie order should not give the top-left part of the map an implicit
// priority. Compare the entire route under quarter turns, not just its cost.
func TestPathQuarterTurns(t *testing.T) {
	for _, m := range RadialMaps() {
		cases, failures := 0, 0
		for scene := 0; scene < 4; scene++ {
			base := scene % 2
			roster := make([]Player, 8)
			for i := range roster {
				roster[i] = Player{ID: i + 1}
			}
			var refs [][]vec
			for r := 0; r < 4; r++ {
				g := New(Config{Players: roster, Seed: int64(base + 2*r + (2*r&3)*512), Map: m.ID})
				e := fixtureScout(g, 1)
				if scene >= 2 {
					// Synthetic fully surveyed terrain; never exposed in a match.
					for i := range g.byPlayer[1].memory {
						g.byPlayer[1].memory[i] = g.world.terrain[i]
						g.teamSight[1][i] = 2
					}
				}
				var goals []vec
				for _, relay := range mapOf(m.ID, g.world.width(), 0).objectives {
					goals = append(goals, relay)
				}
				for _, q := range g.world.starts {
					goals = append(goals, q.add(g.world.middle().sub(q).unit().scale(3)))
				}
				for j, q := range goals {
					path := g.path(e, turn(q, r, g.world.width()))
					if r == 0 {
						refs = append(refs, path)
						continue
					}
					cases++
					if len(path) != len(refs[j]) {
						failures++
						continue
					}
					for n, p := range path {
						if distance(turn(refs[j][n], r, g.world.width()), p) > 1e-6 {
							failures++
							break
						}
					}
				}
			}
		}
		t.Logf("%s asymmetric initial paths %d/%d", m.ID, failures, cases)
		if failures != 0 {
			t.Error("route changed with rotation")
		}
	}
}

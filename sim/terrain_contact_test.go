package sim

import "testing"

func TestCliffFoundations(t *testing.T) {
	// Regression: a gallery scene used open ground instead of the real Delta mask.
	w := newWorld("delta", 65, 0)
	if w.terrainFits(vec{44.65, 37.02}, 1.25) {
		t.Fatal("cliff incorrectly treated as flat ground")
	}
	for _, id := range []string{"delta", "ring", "quarry", "dams", "reservoir"} {
		for _, n := range []int{2, 4} {
			for seed := 1; seed <= 8; seed++ {
				cfg := Config{Map: id, Mode: "teams", Seed: int64(seed), Objective: "control"}
				for i := 1; i <= n; i++ {
					cfg.Players = append(cfg.Players, Player{ID: i, Team: 1 + i%2, Faction: "bastion"})
				}
				g := New(cfg)
				for _, p := range g.players {
					e := g.byID[p.hq]
					if !g.world.terrainFits(pos(e), e.spec.Radius+.18) {
						t.Fatalf("%s seed %d: base too close to cliff at %v", id, seed, pos(e))
					}
				}
			}
		}
	}
}

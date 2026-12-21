package sim

import "testing"

func TestReservoirRoutes(t *testing.T) {
	for _, size := range []int{65, 77} {
		w := newReservoir(size)
		m := w.middle()
		for i, h := range w.publicStarts() {
			if !fixedConnected(w, h, m, .46, nil) {
				t.Fatal(size, i, "center")
			}
			horizontal := func(p vec) bool { return p.y < float64(size)*.21 }
			vertical := func(p vec) bool { return p.x < float64(size)*.21 }
			if i == 0 && !fixedConnected(w, h, w.starts[2], .46, horizontal) {
				t.Fatal(size, "north bridge")
			}
			if i == 0 && !fixedConnected(w, h, w.starts[1], .46, vertical) {
				t.Fatal(size, "west bridge")
			}
		}
		for i, c := range w.terrain {
			x, y := w.xy(i)
			if c != w.terrain[w.idx(size-1-x, y)] || c != w.terrain[w.idx(x, size-1-y)] {
				t.Fatal(size, i, "asymmetry")
			}
		}
	}
}
func TestReservoirPlayers(t *testing.T) {
	for n := 2; n <= 5; n++ {
		cfg := Config{Map: reservoirMap, Mode: "ffa"}
		for i := 1; i <= n; i++ {
			cfg.Players = append(cfg.Players, Player{ID: i, Team: i, Faction: "forge"})
		}
		for seed := 1; seed <= 4; seed++ {
			cfg.Seed = int64(seed)
			g := New(cfg)
			if n == 5 {
				if g != nil {
					t.Fatal("capacity")
				}
				continue
			}
			seen := map[vec]bool{}
			for _, p := range g.players {
				if seen[p.home] {
					t.Fatal("shared home")
				}
				seen[p.home] = true
			}
		}
	}
}

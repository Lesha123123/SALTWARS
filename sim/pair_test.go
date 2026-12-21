package sim

import "testing"

func TestPairedCoreAccess(t *testing.T) {
	for _, name := range []string{"ring", "delta"} {
		for _, n := range []int{2, 4, 8} {
			g := New(Config{Map: name, Players: previewPlayers(n, "ffa")})
			var distanceBySeat [8]float64
			for i, h := range g.world.starts {
				best := 100.
				for _, d := range g.deposits[24:] {
					best = min(best, distance(h, vec{d.X, d.Y}))
				}
				distanceBySeat[i] = best
			}
			for i := 0; i < 4; i++ {
				if d := distanceBySeat[i] - distanceBySeat[i+4]; d < -.05 || d > .05 {
					t.Fatalf("mirrored core access %s %d: %v", name, n, distanceBySeat)
				}
			}
		}
	}
}

package sim

import "math"

const reservoirMap = "reservoir"

// Trace one quadrant in artwork coordinates. Mirror the collision mask
// even where individual rock details differ between shores.
var shores = [][]vec{
	{{0, 0}, {350, 0}, {370, 25}, {195, 19}, {158, 24}, {76, 21}, {27, 43}, {10, 87}, {12, 144}, {0, 144}}, {{52, 205}, {92, 220}, {154, 219}, {207, 261}, {259, 308}, {244, 337}, {145, 359}, {97, 358}, {88, 298}, {53, 246}, {34, 214}},
	{{0, 248}, {39, 292}, {56, 356}, {49, 370}, {0, 370}},
	{{193, 56}, {243, 54}, {303, 62}, {337, 86}, {337, 128}, {355, 149}, {356, 194}, {252, 242}, {164, 151}, {206, 101}},
	{{351, 0}, {385, 0}, {385, 96}, {366, 96}},
}

func inShore(x, y float64, poly []vec) bool {
	a := poly[len(poly)-1]
	inside := false
	for _, b := range poly {
		if (a.y > y) != (b.y > y) && x < (b.x-a.x)*(y-a.y)/(b.y-a.y)+a.x {
			inside = !inside
		}
		a = b
	}
	return inside
}
func newReservoir(size int) world {
	w := world{size: size, terrain: make([]byte, size*size), sightCache: make(map[int][]uint16), fixedStarts: 4}
	n := float64(size)
	home := math.Floor(n*.136) + .5
	w.starts[0] = vec{home, home}
	w.starts[1] = vec{home, n - home}
	w.starts[2] = vec{n - home, home}
	w.starts[3] = vec{n - home, n - home}
	for i := range w.terrain {
		p := w.center(i)
		x, y := math.Min(p.x, n-p.x)*770/n, math.Min(p.y, n-p.y)*770/n
		w.terrain[i] = '.'
		if x < 770/n || y < 770/n {
			w.terrain[i] = '#'
			continue
		}
		for _, poly := range shores {
			if inShore(x, y, poly) {
				w.terrain[i] = '#'
				break
			}
		}
	}
	return w
}
func (g *Game) addReservoirSalt() {
	m := g.world.middle()
	for _, h := range g.world.publicStarts() {
		dx, dy := math.Copysign(1, m.x-h.x), math.Copysign(1, m.y-h.y)
		for i, d := range []vec{{-4, 2}, {-3, -3}, {2, -4}} {
			g.addDeposit(h.add(vec{dx * d.x, dy * d.y}), []int{560, 620, 560}[i], false)
		}
		for _, d := range []vec{{.145, .449}, {.446, .14}} {
			g.addDeposit(m.add(vec{-dx * d.x * 2 * m.x, -dy * d.y * 2 * m.y}), 420, false)
		}
		g.addDeposit(m.add(vec{-dx * 5, -dy * 2}), 840, false)
	}
}

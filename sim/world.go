package sim

import "math"

type vec struct{ x, y float64 }

func (a vec) add(b vec) vec       { return vec{a.x + b.x, a.y + b.y} }
func (a vec) sub(b vec) vec       { return vec{a.x - b.x, a.y - b.y} }
func (a vec) scale(s float64) vec { return vec{a.x * s, a.y * s} }
func (a vec) len2() float64       { return a.x*a.x + a.y*a.y }
func (a vec) unit() vec {
	if d := math.Sqrt(a.len2()); d > 1e-8 {
		return a.scale(1 / d)
	}
	return vec{}
}
func pos(e *actor) vec          { return vec{e.X, e.Y} }
func distance(a, b vec) float64 { return math.Sqrt(a.sub(b).len2()) }

var starts = [8]vec{
	{32.5, 7.5}, {50.5, 14.5}, {57.5, 32.5}, {50.5, 50.5},
	{32.5, 57.5}, {14.5, 50.5}, {7.5, 32.5}, {14.5, 14.5},
}

const maxWorldSize = 178

type world struct {
	playableRect              [4]int // optional source-map playable bounds, not terrain raster dimensions
	size                      int
	terrain                   []byte
	sightCache                map[int][]uint16
	elevation                 string // optional static, public height/ramp geometry
	elevLowOpen, elevHighOpen []bool
	starts                    [8]vec
	fixedStarts               int
	passCells                 []int
	passOpen                  bool
	contact                   *contactProfile
}

// These helpers keep the fixed 65-cell coordinates for legacy fixtures.
// Runtime coordinates always belong to a particular world.
func idx(x, y int) int    { return y*worldSize + x }
func xy(i int) (x, y int) { return i % worldSize, i / worldSize }
func center(i int) vec    { x, y := xy(i); return vec{float64(x) + .5, float64(y) + .5} }
func cell(v vec) int      { return (&world{size: worldSize}).cell(v) }

func (w *world) playableAt(q vec) bool {
	r := w.playableRect
	return r == [4]int{} || q.x >= float64(r[0]) && q.y >= float64(r[1]) && q.x < float64(r[2]) && q.y < float64(r[3])
}

func (w *world) width() int {
	if w.size == 0 {
		return worldSize
	}
	return w.size
}
func (w *world) idx(x, y int) int    { return y*w.width() + x }
func (w *world) xy(i int) (int, int) { n := w.width(); return i % n, i / n }
func (w *world) center(i int) vec    { x, y := w.xy(i); return vec{float64(x) + .5, float64(y) + .5} }
func (w *world) middle() vec         { m := float64(w.width()) / 2; return vec{m, m} }
func (w *world) cell(v vec) int {
	size := float64(w.width())
	if v.x < 0 || v.y < 0 || v.x >= size || v.y >= size || math.IsNaN(v.x) || math.IsNaN(v.y) {
		return -1
	}
	return w.idx(int(v.x), int(v.y))
}
func (w *world) ground(i int) bool { return i >= 0 && i < len(w.terrain) && w.terrain[i] == '.' }

type mapLayout struct {
	objectives                             []vec
	equalRelayPoints                       int
	localOre, spareOre, coreOre, coreCount int
	centerRadius, ridgeRadius              float64
}

func worldSizeFor(active int) int {
	switch {
	case active >= 6:
		return 89
	case active >= 4:
		return 77
	default:
		return 65
	}
}

// setup takes the actual size and an independent 45-degree station axis.
// Static markers use the same positions throughout the match.
func mapOf(id string, setup ...int) mapLayout {
	size, axis := worldSize, 0
	if len(setup) > 0 {
		size = setup[0]
	}
	if len(setup) > 1 {
		axis = setup[1] & 3
	}
	w := world{size: size}
	m := w.middle()
	if fixedBoard(id) {
		return fixedObjectives(id, m)
	}
	theta := float64(axis) * math.Pi / 4
	u := vec{math.Cos(theta), math.Sin(theta)}
	d := float64(size-65) / 12
	layout := mapLayout{localOre: 780, spareOre: 900, coreOre: 570, coreCount: 4, centerRadius: 7.5 + d, ridgeRadius: 10 + d}
	if id == "delta" {
		layout.localOre, layout.spareOre, layout.coreOre, layout.coreCount = 650, 590, 485, 8
		layout.centerRadius = 8.5 + d
	}
	outer := u.scale(15 + 3*d)
	layout.objectives = []vec{m, m.add(outer), m.sub(outer)}
	return layout
}

func homeOre(h vec, mapID string) [2]vec {
	return homeOreAt(h, (&world{size: worldSize}).middle(), mapID)
}

func homeOreAt(h, m vec, mapID string) [2]vec {
	out := h.sub(m).unit()
	side := vec{-out.y, out.x}
	if mapID != "delta" && h.x != m.x && h.y != m.y {
		side = side.scale(-1)
	}
	return [2]vec{
		h.add(out.scale(-3.9)).add(side.scale(3.2)),
		h.add(out.scale(-1.2)).add(side.scale(-6.3)),
	}
}

// A distinct stage between starting supply and the contested fast central
// deposits. It lies beyond the HQ's own sight and is geometrically public.
func midfieldOre(h, m vec, mapID string) vec {
	out := h.sub(m).unit()
	side := vec{-out.y, out.x}
	if mapID != "delta" && h.x != m.x && h.y != m.y {
		side = side.scale(-1)
	}
	return h.add(out.scale(-12)).add(side.scale(2.6))
}

func laneDistance2(p, start, end vec) float64 {
	v := end.sub(start)
	if v.len2() == 0 {
		return p.sub(start).len2()
	}
	u := max(0., min(1., ((p.x-start.x)*v.x+(p.y-start.y)*v.y)/v.len2()))
	return p.sub(start.add(v.scale(u))).len2()
}

func newWorld(mapID string, setup ...int) world {
	size := worldSize
	if len(setup) > 0 {
		size = setup[0]
	}
	if fixedBoard(mapID) {
		return newFixedWorld(mapID, size)
	}
	layout := mapOf(mapID, setup...)
	w := world{size: size, terrain: make([]byte, size*size), sightCache: make(map[int][]uint16)}
	m, d := w.middle(), float64(size-65)/12
	for i, old := range starts {
		out := old.sub((&world{size: worldSize}).middle()).unit()
		w.starts[i] = m.add(out.scale(25 + 5*d))
	}
	var local [8][2]vec
	var midfield [8]vec
	for i, h := range w.starts {
		local[i] = homeOreAt(h, m, mapID)
		midfield[i] = midfieldOre(h, m, mapID)
	}
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			i := w.idx(x, y)
			p := w.center(i)
			ax, ay := math.Abs(p.x-m.x), math.Abs(p.y-m.y)
			if ax > ay {
				ax, ay = ay, ax
			}
			// Rock formations use native cell widths even as approaches grow.
			a, b := (ax-(8+d))/3.1, (ay-(21+4*d))/5.0
			c, e := (ax-(12+1.4*d))/2.7, (ay-(17+2*d))/3.7
			rock := (a*a+b*b <= 1 || c*c+e*e <= 1) && ay-ax > 1
			ridge, shutter := false, false
			if mapID == "delta" {
				s, t := (ax-6.7)/1.9, (ay-(13+2*d))/7.4
				u, v := (ax-(13.2+1.2*d))/2.4, (ay-(20.2+3*d))/4.5
				rock = (s*s+t*t <= 1 || u*u+v*v <= 1) && ay-ax > 1
			} else {
				// Four ridges close the short approaches. Diagonal openings
				// are permanent; shutters are three cells wide and open once.
				ridge = math.Abs(math.Hypot(ax, ay)-layout.ridgeRadius) <= 1.4 && ax <= .54*layout.ridgeRadius
				shutter = ridge && ax <= 1
				rock = rock || ridge
			}
			if x == 0 || y == 0 || x == size-1 || y == size-1 {
				w.terrain[i] = '#'
				continue
			}
			for _, r := range layout.objectives {
				if !ridge && p.sub(r).len2() < 2.65*2.65 {
					rock = false
					break
				}
			}
			if rock && !ridge {
				for j, h := range w.starts {
					if p.sub(h).len2() < 6.7*6.7 || p.sub(local[j][0]).len2() < 1.6*1.6 || p.sub(local[j][1]).len2() < 1.6*1.6 || p.sub(midfield[j]).len2() < 1.55*1.55 {
						rock = false
						break
					}
				}
			}
			w.terrain[i] = '.'
			if rock {
				w.terrain[i] = '#'
			}
			if shutter {
				w.passCells = append(w.passCells, i)
			}
		}
	}
	return w
}

func (w *world) openPasses() bool {
	if w.passOpen || len(w.passCells) == 0 {
		return false
	}
	w.passOpen = true
	for _, i := range w.passCells {
		w.terrain[i] = '.'
	}
	if len(w.elevation) > 0 {
		w.setElevation(w.elevation)
	} else {
		clear(w.sightCache)
	}
	return true
}
func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
func sign(x int) int {
	if x > 0 {
		return 1
	}
	if x < 0 {
		return -1
	}
	return 0
}

// A ray can see its own wall tile but never pass through it or a blocked corner.
func (w *world) clearRay(a, b int) bool {
	return w.sightRay(a, b, w.ground)
}

func (w *world) sightRay(a, b int, ground func(int) bool) bool {
	if a < 0 || b < 0 {
		return false
	}
	x, y := w.xy(a)
	tx, ty := w.xy(b)
	dx, dy := absInt(tx-x), absInt(ty-y)
	sx, sy := sign(tx-x), sign(ty-y)
	// Compare the next vertical and horizontal boundary intersections
	// in integer half-cell units. A centre-line raster can choose a
	// different tile on the return trip, allowing one-way sight and fire.
	nextX, nextY := dy, dx
	for x != tx || y != ty {
		if nextX == nextY && !ground(w.idx(x+sx, y)) && !ground(w.idx(x, y+sy)) {
			return false
		}
		stepX, stepY := nextX <= nextY, nextY <= nextX
		if stepX {
			x += sx
			nextX += 2 * dy
		}
		if stepY {
			y += sy
			nextY += 2 * dx
		}
		if (x != tx || y != ty) && !ground(w.idx(x, y)) {
			return false
		}
	}
	return true
}
func (w *world) visibleFrom(from, r int) []uint16 {
	if from < 0 || r <= 0 {
		return nil
	}
	k := from + len(w.terrain)*r
	if c, ok := w.sightCache[k]; ok {
		return c
	}
	x, y := w.xy(from)
	cells := make([]uint16, 0, r*r*2)
	if len(w.elevation) > 0 {
		ray := w.sightFrom(from)
		for cy := max(0, y-r); cy <= min(w.width()-1, y+r); cy++ {
			for cx := max(0, x-r); cx <= min(w.width()-1, x+r); cx++ {
				dx, dy := cx-x, cy-y
				i := w.idx(cx, cy)
				if dx*dx+dy*dy <= r*r && ray(i) {
					cells = append(cells, uint16(i))
				}
			}
		}
	} else {
		// The old flat-map loop remains exact.
		for cy := max(0, y-r); cy <= min(w.width()-1, y+r); cy++ {
			for cx := max(0, x-r); cx <= min(w.width()-1, x+r); cx++ {
				dx, dy := cx-x, cy-y
				i := w.idx(cx, cy)
				if dx*dx+dy*dy <= r*r && w.clearRay(from, i) {
					cells = append(cells, uint16(i))
				}
			}
		}
	}
	w.sightCache[k] = cells
	return cells
}

// Airborne observers see over terrain. The small circle is written into
// existing team sight directly, without allocating per-origin ray caches.
func (w *world) revealAir(from, r int, sight []byte) {
	if from < 0 || r <= 0 {
		return
	}
	x, y := w.xy(from)
	for cy := max(0, y-r); cy <= min(w.width()-1, y+r); cy++ {
		for cx := max(0, x-r); cx <= min(w.width()-1, x+r); cx++ {
			dx, dy := cx-x, cy-y
			if dx*dx+dy*dy <= r*r {
				sight[w.idx(cx, cy)] = 2
			}
		}
	}
}

func (w *world) terrainFits(p vec, r float64) bool {
	if w.contact != nil {
		return w.contactFits(p, r, nil) && w.gateFits(p, r, nil)
	}
	return w.buildTerrainFits(p, r)
}

// Construction/fog keep the conservative closed-cell mask. Movement alone
// may fit into partially occupied cells when its real disk misses rock.
func (w *world) buildTerrainFits(p vec, r float64) bool {
	if w.cell(p) < 0 || p.x-r < 0 || p.y-r < 0 || p.x+r >= float64(w.width()) || p.y+r >= float64(w.width()) {
		return false
	}
	for y := int(p.y - r); y <= int(p.y+r); y++ {
		for x := int(p.x - r); x <= int(p.x+r); x++ {
			if w.ground(w.idx(x, y)) {
				continue
			}
			q := vec{math.Max(float64(x), math.Min(float64(x+1), p.x)), math.Max(float64(y), math.Min(float64(y+1), p.y))}
			if p.sub(q).len2() < r*r {
				return false
			}
		}
	}
	return true
}

func snapToGround(w *world, p vec, r float64) vec {
	if w.terrainFits(p, r) {
		return p
	}
	var best vec
	d := math.Inf(1)
	for i := range w.terrain {
		q := w.center(i)
		k := q.sub(p).len2()
		if k < d && w.terrainFits(q, r) {
			best = q
			d = k
		}
	}
	return best
}

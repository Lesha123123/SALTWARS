package sim

// A public immutable companion to the existing terrain mask. The cell that
// carries a cliff tag is ALREADY impassable in terrain; its tag affects optics
// only. A ramp is already an open ground cell, not a new navigation edge.
const (
	elevLow   = 'l'
	elevHigh  = 'h'
	elevRamp  = 'r'
	elevCliff = 'c'
)

// This first pilot deliberately retains the original Quarry geometry. The
// doubled cells derive from the same parent cell as newFixedWorld's ring,
// including its two existing gaps. No layout is changed by the tags.
func (w *world) quarryElevation() {
	if w.contact != nil {
		w.setElevation(w.quarryContactElevation())
		return
	}
	n := w.width() / 2
	tags := make([]byte, len(w.terrain))
	for i := range tags {
		x, y := w.xy(i)
		dx := float64(x/2) + .5 - float64(n)/2
		dy := float64(y/2) + .5 - float64(n)/2 - 1
		outer := dx*dx/(15*15) + dy*dy/(13*13)
		inner := dx*dx/(12*12) + dy*dy/(9*9)
		tags[i] = elevHigh
		if inner < 1 {
			tags[i] = elevLow
		} else if outer <= 1 {
			if w.ground(i) {
				tags[i] = elevRamp
			} else if dy < -2 || dy > 2 {
				tags[i] = elevCliff
			}
		}
	}
	w.setElevation(string(tags))
}

// The immutable optical masks use the existing rock grid. Ordinary rocks
// continue to occlude rays; only an authored cliff can be transparent to
// a source at the high level. Low views cannot look through the higher
// plateau (including looking back into a low basin beyond it).
func (w *world) setElevation(tags string) {
	w.elevation = tags
	w.elevLowOpen, w.elevHighOpen = nil, nil
	if len(tags) == len(w.terrain) {
		w.elevLowOpen = make([]bool, len(tags))
		w.elevHighOpen = make([]bool, len(tags))
		for i := range tags {
			w.elevLowOpen[i] = w.ground(i) && tags[i] != elevHigh
			w.elevHighOpen[i] = w.ground(i) || tags[i] == elevCliff
		}
	}
	clear(w.sightCache)
}

func (w *world) highCell(i int) bool {
	return i >= 0 && i < len(w.elevation) && w.elevation[i] == elevHigh
}

// Sight direction deliberately differs from the physical interaction ray.
// Bind a single static mask for each cold visibleFrom cache fill; no new
// test is introduced into each movement/route edge or the hot cache hits.
func (w *world) sightFrom(from int) func(int) bool {
	if len(w.elevation) == 0 {
		return func(to int) bool { return w.clearRay(from, to) }
	}
	high := w.highCell(from)
	mask := w.elevLowOpen
	if high {
		mask = w.elevHighOpen
	}
	open := func(i int) bool { return mask[i] }
	return func(to int) bool {
		return (high || !w.highCell(to)) && w.sightRay(from, to, open)
	}
}

// A target must already be visible according to the existing personalised
// team fog at the actual call sites. Given that permission, crossing one
// authored elevation edge doesn't make a shot stronger or longer, or forbid
// an ordinary shot uphill. Two low endpoints can't fire through a plateau.
func (w *world) fireRay(a, b int) bool {
	if len(w.elevation) == 0 {
		return w.clearRay(a, b)
	}
	mask := w.elevLowOpen
	if w.highCell(a) || w.highCell(b) {
		mask = w.elevHighOpen
	}
	return w.sightRay(a, b, func(i int) bool { return mask[i] })
}

// Only a fire-goal search (not plain movement) uses this counterpart. As
// before, unknown ordinary terrain is speculative; the special cliff tags
// and elevation geometry themselves are public facts. No hidden actor or
// actual unseen ordinary terrain is consulted here.
func (g *Game) knownFireRay(p *playerState, a, b int) bool {
	w := &g.world
	if len(w.elevation) == 0 {
		return g.knownRay(p, a, b)
	}
	high := w.highCell(a) || w.highCell(b)
	return w.sightRay(a, b, func(i int) bool {
		switch w.elevation[i] {
		case elevCliff:
			return high
		case elevHigh:
			if !high {
				return false
			}
		}
		return g.terrainKnown(p, i) != '#'
	})
}

// Ramps are walkable. Only building placement/settling uses this mask.
// Equal footprint law on client and server: exact circle/cell intersection,
// no rejection for a corner merely touching the circle. An ordinary flat
// upper or lower site still needs all prior legal checks.
func (w *world) flatFoundation(q vec, r float64) bool {
	if len(w.elevation) == 0 {
		return true
	}
	centre := w.cell(q)
	if centre < 0 || q.x-r < 0 || q.y-r < 0 || q.x+r >= float64(w.width()) || q.y+r >= float64(w.width()) {
		return false
	}
	level := w.elevation[centre]
	if level != elevLow && level != elevHigh {
		return false
	}
	for y := int(q.y - r); y <= int(q.y+r); y++ {
		for x := int(q.x - r); x <= int(q.x+r); x++ {
			if w.elevation[w.idx(x, y)] == level {
				continue
			}
			edge := vec{max(float64(x), min(float64(x+1), q.x)), max(float64(y), min(float64(y+1), q.y))}
			if q.sub(edge).len2() < r*r {
				return false
			}
		}
	}
	return true
}

package sim

// visitGateCells uses public immutable door locations, but a caller supplies
// knowledge of the gate's state. Actual collision may see actual terrain;
// a route knows only the player's remembered/visible state. Keeping this
// separate prevents a shared immutable nav table revealing a gate opening.
func (w *world) visitGateCells(a, b vec, r float64, visit func(int, vec, vec) bool) bool {
	c := w.contact
	if c == nil || len(c.gateMask) == 0 {
		return true
	}
	ax := max(c.gateMinX, int(min(a.x, b.x)-r))
	ay := max(c.gateMinY, int(min(a.y, b.y)-r))
	bx := min(c.gateMaxX, int(max(a.x, b.x)+r))
	by := min(c.gateMaxY, int(max(a.y, b.y)+r))
	for y := ay; y <= by; y++ {
		for x := ax; x <= bx; x++ {
			i := w.idx(x, y)
			if c.gateMask[i] {
				lo, hi := cellContactRect(x, y)
				if !visit(i, lo, hi) {
					return false
				}
			}
		}
	}
	return true
}
func (w *world) gateFits(q vec, r float64, closed func(int) bool) bool {
	if closed == nil && w.passOpen {
		return true
	}
	return w.visitGateCells(q, q, r, func(i int, lo, hi vec) bool {
		if closed != nil && !closed(i) {
			return true
		}
		return squareDistance2(q, lo, hi) >= r*r
	})
}
func (w *world) gateClearStep(a, b vec, r float64, closed func(int) bool) bool {
	if closed == nil && w.passOpen {
		return true
	}
	move := contactSegment{a, b}
	return w.visitGateCells(a, b, r, func(i int, lo, hi vec) bool {
		if closed != nil && !closed(i) {
			return true
		}
		if _, ok := clipContact(move, lo, hi); ok {
			return false
		}
		for _, e := range [4]contactSegment{{lo, vec{hi.x, lo.y}}, {vec{hi.x, lo.y}, hi}, {hi, vec{lo.x, hi.y}}, {vec{lo.x, hi.y}, lo}} {
			if segmentDistance2(move, e) < r*r {
				return false
			}
		}
		return true
	})
}

// Unlike physical terrainFits, a route may speculate about an unseen
// mutable door. Static contours are public, even if the terrain/fog wire
// has not yet revealed the ground. No hidden collider is consulted.
func (g *Game) knownGateClosed(p *playerState) func(int) bool {
	return func(i int) bool { return g.terrainKnown(p, i) == '#' }
}

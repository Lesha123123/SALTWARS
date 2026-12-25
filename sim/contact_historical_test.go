package sim

import "math"

// Test-only old Stage1 implementation, extracted 4d32eeca. The two
// geometric functions are verbatim except method names. Route calls count
// original immutable mask probes, retaining its exact heap/tie/edge logic.
type contactRouteWork struct{ oldCenterProbes, oldEdgeProbes, oldExpandedAfterFirst int }

func (g *Game) historicalEdge(i, j, k int, r float64, work *contactRouteWork) bool {
	work.oldEdgeProbes++
	return g.world.contactEdgeFit(i, j, k, r)
}
func (w *world) contactFitsHistorical(p vec, r float64, include func(int) bool) bool {
	if w.cell(p) < 0 || p.x-r < 0 || p.y-r < 0 || p.x+r >= float64(w.width()) || p.y+r >= float64(w.width()) {
		return false
	}
	r2 := r * r
	own := w.cell(p)
	for y := int(p.y - r); y <= int(p.y+r); y++ {
		for x := int(p.x - r); x <= int(p.x+r); x++ {
			i := w.idx(x, y)
			c := w.contact.cells[i]
			if !c.full && len(c.edges) == 0 {
				continue
			}
			if include != nil && !include(i) {
				continue
			}
			lo, hi := cellContactRect(x, y)
			if squareDistance2(p, lo, hi) >= r2 && i != own {
				continue
			}
			if c.full {
				return false
			}
			if i == own {
				for _, poly := range w.contact.contours {
					if inShore(p.x, p.y, poly) {
						return false
					}
				}
			}
			for _, edge := range c.edges {
				if distanceSegment2(p, edge) < r2 {
					return false
				}
			}
		}
	}
	return true
}
func (w *world) contactClearStepHistorical(a, b vec, r float64) bool {
	move := contactSegment{a, b}
	r2 := r * r
	for y := max(0, int(min(a.y, b.y)-r)); y <= min(w.width()-1, int(max(a.y, b.y)+r)); y++ {
		for x := max(0, int(min(a.x, b.x)-r)); x <= min(w.width()-1, int(max(a.x, b.x)+r)); x++ {
			c := w.contact.cells[w.idx(x, y)]
			if c.full {
				lo, hi := cellContactRect(x, y)
				if _, ok := clipContact(move, lo, hi); ok {
					return false
				}
				// Endpoints fit; only the swept segment can approach a corner or edge.
				for _, q := range [4]contactSegment{{lo, vec{hi.x, lo.y}}, {vec{hi.x, lo.y}, hi}, {hi, vec{lo.x, hi.y}}, {vec{lo.x, hi.y}, lo}} {
					if segmentDistance2(move, q) < r2 {
						return false
					}
				}
			} else {
				for _, q := range c.edges {
					if segmentDistance2(move, q) < r2 {
						return false
					}
				}
			}
		}
	}
	return true
}

func (g *Game) routeHistoricalContact(e *actor, goal vec, fireRange float64, work *contactRouteWork) []vec {
	g.refreshSolid()
	from, to := g.world.cell(pos(e)), g.world.cell(goal)
	if from < 0 || to < 0 {
		return nil
	}
	player := g.byPlayer[e.Owner]
	chosen := func(i int) bool {
		work.oldCenterProbes++
		if !g.world.contactCenterFit(i, e.spec.Radius) {
			return false
		}
		for _, block := range g.grid.solid[i] {
			if block != nil && block.HP > 0 && g.canSee(player, block) {
				return false
			}
		}
		return true
	}
	beg := from
	if !chosen(from) {
		// Near a curved building or wall a unit can be inside an obstructed
		// tile centre. Seed A* from the nearest reachable open centre.
		best := math.Inf(1)
		x, y := g.world.xy(from)
		for ny := max(0, y-1); ny <= min(g.world.width()-1, y+1); ny++ {
			for nx := max(0, x-1); nx <= min(g.world.width()-1, x+1); nx++ {
				i := g.world.idx(nx, ny)
				if d := g.world.center(i).sub(pos(e)).len2(); d < best && chosen(i) && g.knownLocalFit(player, e, g.world.center(i)) {
					best = d
					beg = i
				}
			}
		}
	}
	if fireRange == 0 && beg == to && chosen(to) {
		return []vec{goal}
	}
	// The range term is constant for all nodes. Subtracting it from the
	// heuristic would not help select a closer reachable firing point.
	stand := func(i int) bool {
		if fireRange == 0 {
			return i == to
		}
		return g.world.center(i).sub(goal).len2() <= fireRange*fireRange &&
			g.knownRay(player, i, to)
	}
	hitStand := false
	grid := &g.grid
	grid.seq++
	if grid.seq == 0 {
		clear(grid.mark[:])
		grid.seq++
	}
	s := grid.seq
	grid.mark[beg] = s
	grid.cost[beg] = 0
	grid.prev[beg] = -1
	grid.q = grid.q[:0]
	grid.q.put(routeItem{i: beg, s: g.world.navDist(beg, to)})
	ox, oy := g.world.xy(beg)
	tx, ty := g.world.xy(to)
	dx, dy := tx-ox, ty-oy
	best, dist := beg, g.world.navDist(beg, to)
	var dirs = [8][2]int{{0, -1}, {1, 0}, {0, 1}, {-1, 0}, {1, -1}, {1, 1}, {-1, 1}, {-1, -1}}
	for expanded := 0; len(grid.q) > 0 && expanded < pathExpandedLimit; {
		q := grid.q.take()
		if grid.cost[q.i] != q.d {
			continue
		}
		expanded++
		if d := g.world.navDist(q.i, to); d < dist {
			best = q.i
			dist = d
		}
		if stand(q.i) {
			best, hitStand = q.i, true
			break
		}
		if q.i != beg {
			work.oldExpandedAfterFirst++
		}
		x, y := g.world.xy(q.i)
		for k, dir := range dirs {
			ax, ay := x+dir[0], y+dir[1]
			if ax <= 0 || ay <= 0 || ax >= g.world.width()-1 || ay >= g.world.width()-1 {
				continue
			}
			j := g.world.idx(ax, ay)
			if !chosen(j) {
				continue
			}
			w := 10
			if k >= 4 {
				xSide, ySide := g.world.idx(ax, y), g.world.idx(x, ay)
				if !chosen(xSide) || !chosen(ySide) {
					// Physical diagonal can fit a partial contact tile. Do not relax
					// around any visible competing solid.
					visibleSolid := func(i int) bool {
						for _, b := range g.grid.solid[i] {
							if b != nil && b.HP > 0 && g.canSee(player, b) {
								return true
							}
						}
						return false
					}
					if g.world.contact != nil && !visibleSolid(xSide) && !visibleSolid(ySide) && q.i != beg && g.historicalEdge(q.i, j, k, e.spec.Radius, work) {
						// The exact swept disk fits; nothing has been published to the wire.
					} else {
						// Conservative solid padding can close all four
						// neighbouring centres around a real exit between
						// two round buildings. Only the physical first step
						// may use this diagonal if it is in known open
						// terrain and the entire short local move fits.
						// Unknown geometry and rock corners retain the usual
						// restriction; later edges still use grid adjacency.
						sight := g.teamSight[player.Team]
						dst := g.world.center(j)
						if q.i != beg || beg != from || sight[j] != 2 ||
							g.terrainKnown(player, xSide) != '.' || g.terrainKnown(player, ySide) != '.' ||
							distance(pos(e), dst) > 1.80 || !g.knownLocalFit(player, e, dst) {
							continue
						}
					}
				}
				w = 14
			}
			if g.world.contact != nil && q.i != beg && !g.historicalEdge(q.i, j, k, e.spec.Radius, work) {
				continue
			}
			d := q.d + w
			if grid.mark[j] == s && grid.cost[j] <= d {
				continue
			}
			grid.mark[j] = s
			grid.cost[j] = d
			grid.prev[j] = q.i
			u, v := ax-ox, ay-oy
			// Products fit in int16 on this 65 by 65 grid.
			grid.q.put(routeItem{i: j, s: d + g.world.navDist(j, to), d: d, side: int16(u*dy - v*dx), forward: int16(u*dx + v*dy)})
		}
	}
	if best == beg && beg == from {
		return nil
	}
	route := make([]vec, 0, 1+grid.cost[best]/10)
	for i := best; i != beg && i >= 0; i = grid.prev[i] {
		route = append(route, g.world.center(i))
	}
	if beg != from {
		route = append(route, g.world.center(beg))
	}
	for i, j := 0, len(route)-1; i < j; i, j = i+1, j-1 {
		route[i], route[j] = route[j], route[i]
	}
	if fireRange == 0 && hitStand && len(route) > 0 && distance(route[len(route)-1], goal) > .08 {
		route = append(route, goal)
	}
	return route
}

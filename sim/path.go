package sim

import "math"

const bucketsPerSide = (maxWorldSize + 4) / 5
const maxPlanRetries = 18
const pathPlansPerTick = 42

// Baseline retry delay; large standard armies need enough ticks for every
// mobile to share the same bounded number of route plans per tick.
const pathReplanDelay = 7
const pathExpandedLimit = 1024

type pathGrid struct {
	mark  [maxWorldSize * maxWorldSize]uint32
	cost  [maxWorldSize * maxWorldSize]int
	prev  [maxWorldSize * maxWorldSize]int
	solid [maxWorldSize * maxWorldSize][2]*actor
	seq   uint32
	dirty bool
	q     routeHeap
	// Only non-empty dynamic cells in a profiled route are memoized; no
	// persistent cross-route observation cache. Low bit records blocked, high
	// bits identify this invocation.
	contactVis   []uint32
	contactEpoch uint32
}
type routeItem struct {
	i, s, d       int
	side, forward int16
}
type routeHeap []routeItem

func precedes(a, b routeItem) bool {
	if a.s != b.s {
		return a.s < b.s
	}
	if a.d != b.d {
		return a.d > b.d
	}
	// Prefer a straight approach, with a consistent relative side for
	// equal distances. Absolute tile indices favoured north-west corners.
	if x, y := absInt(int(a.side)), absInt(int(b.side)); x != y {
		return x < y
	}
	if a.side != b.side {
		return a.side < b.side
	}
	return a.forward > b.forward
}
func (h *routeHeap) put(v routeItem) {
	a := append(*h, v)
	k := len(a) - 1
	for k > 0 {
		p := (k - 1) / 2
		if !precedes(v, a[p]) {
			break
		}
		a[k] = a[p]
		k = p
	}
	a[k] = v
	*h = a
}
func (h *routeHeap) take() routeItem {
	a := *h
	root := a[0]
	n := len(a) - 1
	last := a[n]
	a = a[:n]
	if n > 0 {
		k := 0
		for {
			c := k*2 + 1
			if c >= n {
				break
			}
			if j := c + 1; j < n && precedes(a[j], a[c]) {
				c = j
			}
			if !precedes(a[c], last) {
				break
			}
			a[k] = a[c]
			k = c
		}
		a[k] = last
	}
	*h = a
	return root
}

func bucket(p vec) int {
	return min(bucketsPerSide-1, max(0, int(p.y)/5))*bucketsPerSide + min(bucketsPerSide-1, max(0, int(p.x)/5))
}
func (g *Game) fillBuckets() {
	mobiles := 0
	for i := range g.spaceBuckets {
		g.spaceBuckets[i] = g.spaceBuckets[i][:0]
	}
	for _, a := range g.actors {
		if a.HP > 0 && (a.spec.Speed > 0 || broodBody(a)) {
			if a.spec.Speed > 0 {
				mobiles++
			}
			i := bucket(pos(a))
			g.spaceBuckets[i] = append(g.spaceBuckets[i], a)
		}
	}
	g.pathRetryDelay = pathReplanDelay
	if g.standard {
		g.pathRetryDelay = max(pathReplanDelay, (mobiles+pathPlansPerTick-1)/pathPlansPerTick)
	}
}
func (g *Game) neighbors(p vec, radius float64, visit func(*actor)) {
	ax, bx := min(bucketsPerSide-1, max(0, int(p.x-radius)/5)), min(bucketsPerSide-1, max(0, int(p.x+radius)/5))
	ay, by := min(bucketsPerSide-1, max(0, int(p.y-radius)/5)), min(bucketsPerSide-1, max(0, int(p.y+radius)/5))
	for y := ay; y <= by; y++ {
		for x := ax; x <= bx; x++ {
			for _, a := range g.spaceBuckets[y*bucketsPerSide+x] {
				if a.HP > 0 {
					visit(a)
				}
			}
		}
	}
}
func (g *Game) refreshSolid() {
	if !g.grid.dirty {
		return
	}
	g.grid.dirty = false
	clear(g.grid.solid[:])
	for _, e := range g.solids {
		if e.HP <= 0 {
			continue
		}
		r := e.spec.Radius + .48
		for y := max(0, int(e.Y-r)); y <= min(g.world.width()-1, int(e.Y+r)); y++ {
			for x := max(0, int(e.X-r)); x <= min(g.world.width()-1, int(e.X+r)); x++ {
				i := g.world.idx(x, y)
				if g.world.center(i).sub(pos(e)).len2() < r*r {
					// Static entities cannot touch each other; two overlaps
					// suffice at a mobile-sized grid cell near a shared edge.
					if g.grid.solid[i][0] == nil {
						g.grid.solid[i][0] = e
					} else {
						g.grid.solid[i][1] = e
					}
				}
			}
		}
	}
}
func (g *Game) clearAt(p vec, r float64, ignore int, crowd bool) bool {
	if !g.world.terrainFits(p, r) {
		return false
	}
	list := g.solids
	if crowd {
		list = g.actors
	}
	for _, e := range list {
		if e.HP <= 0 || airborne(e) || e.ID == ignore || e.Kind == "relay" || e.spec.Speed > 0 && !crowd {
			continue
		}
		dr := r + e.spec.Radius
		if pos(e).sub(p).len2() < dr*dr {
			return false
		}
	}
	return true
}
func (g *Game) freeSpot(p vec, kind string, skip int, strict bool) vec {
	return g.freeSpotRelative(p, kind, skip, strict, vec{1, 0})
}

// freeSpotRelative keeps the first candidate, collision checks, search radius
// and order of angles. It changes the heading only for production fallback.
func (g *Game) freeSpotRelative(p vec, kind string, skip int, strict bool, forward vec) vec {
	r := baseSpecs[kind].Radius
	if g.clearAt(p, r, 0, true) {
		return p
	}
	base := p
	if e := g.alive(skip); e != nil {
		base = pos(e)
	}
	side := vec{-forward.y, forward.x}
	for k := 1; k <= 8; k++ {
		ring := float64(k) * .47
		for j := 0; j < 20; j++ {
			a := float64(j)*2*math.Pi/20 + float64(k)*.33
			q := base.add(forward.scale(ring * math.Cos(a)).add(side.scale(ring * math.Sin(a))))
			if g.clearAt(q, r, 0, true) {
				return q
			}
		}
	}
	if strict {
		return vec{-1, -1}
	}
	return snapToGround(&g.world, p, r)
}
func (w *world) navDist(i, goal int) int {
	a, b := w.xy(i)
	c, d := w.xy(goal)
	dx, dy := absInt(a-c), absInt(b-d)
	return 10*max(dx, dy) + 4*min(dx, dy)
}

// Only known terrain and currently visible foreign buildings are represented in
// the planner. Physical collision still uses the real terrain and all actors.
func (g *Game) path(e *actor, goal vec) []vec { return g.route(e, goal, 0) }

// Fire approaches search for the first reachable cell in range with a known
// line of fire, rather than picking a free circle point behind an obstacle.
// The same node and per-tick search budgets also apply to combat.
func (g *Game) route(e *actor, goal vec, fireRange float64) []vec {
	g.refreshSolid()
	from, to := g.world.cell(pos(e)), g.world.cell(goal)
	if from < 0 || to < 0 {
		return nil
	}
	player := g.byPlayer[e.Owner]
	// Bind the immutable per-radius adjacency table ONCE. Unsupported radii
	// use the old exact local physical oracle. Unprofiled maps keep their
	// original known-terrain planner, including unobserved shutters.
	var nav []uint16
	grid := &g.grid
	var contactTag uint32
	if g.world.contact != nil {
		nav = g.world.contact.nav[e.spec.Radius]
		if len(grid.contactVis) != len(g.world.terrain) {
			grid.contactVis = make([]uint32, len(g.world.terrain))
		}
		grid.contactEpoch = (grid.contactEpoch + 1) & 0x7fffffff
		if grid.contactEpoch == 0 {
			clear(grid.contactVis)
			grid.contactEpoch = 1
		}
		contactTag = grid.contactEpoch << 1
	}
	visibleSolid := func(i int) bool {
		blocks := grid.solid[i]
		if blocks[0] == nil && blocks[1] == nil {
			return false
		}
		if contactTag != 0 && grid.contactVis[i]&^uint32(1) == contactTag {
			return grid.contactVis[i]&1 != 0
		}
		blocked := false
		for _, block := range blocks {
			if block != nil && block.HP > 0 && g.canSee(player, block) {
				blocked = true
				break
			}
		}
		if contactTag != 0 {
			grid.contactVis[i] = contactTag
			if blocked {
				grid.contactVis[i] |= 1
			}
		}
		return blocked
	}
	closedGate := g.knownGateClosed(player)
	chosen := func(i int) bool {
		if nav != nil {
			if nav[i]&contactCenterOK == 0 {
				return false
			}
		} else if g.world.contact != nil {
			if !g.world.contactFits(g.world.center(i), e.spec.Radius, nil) {
				return false
			}
		} else if g.terrainKnown(player, i) == '#' {
			return false
		}
		return !visibleSolid(i) && (g.world.contact == nil || g.world.gateFits(g.world.center(i), e.spec.Radius, closedGate))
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
			g.knownFireRay(player, i, to)
	}
	hitStand := false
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
		x, y := g.world.xy(q.i)
		// After the special first edge, an allowed adjacency already proves
		// both centres and their swept disk. In particular a diagonal can
		// graze an unusable neighbouring *centre*, provided neither side is
		// blocked by an observed solid. This is the prior contour rule.
		profiled := nav != nil && q.i != beg
		var edges uint16
		if profiled {
			edges = nav[q.i]
		}
		for k, dir := range dirs {
			ax, ay := x+dir[0], y+dir[1]
			if ax <= 0 || ay <= 0 || ax >= g.world.width()-1 || ay >= g.world.width()-1 {
				continue
			}
			j := g.world.idx(ax, ay)
			if profiled {
				if edges&(1<<k) == 0 || visibleSolid(j) {
					continue
				}
			} else if !chosen(j) {
				continue
			}
			w := 10
			if k >= 4 {
				xSide, ySide := g.world.idx(ax, y), g.world.idx(x, ay)
				if profiled {
					if visibleSolid(xSide) || visibleSolid(ySide) {
						continue
					}
				} else if !chosen(xSide) || !chosen(ySide) {
					if g.world.contact != nil && q.i != beg && !visibleSolid(xSide) && !visibleSolid(ySide) && g.world.contactEdgeFit(q.i, j, k, e.spec.Radius) {
						// Uncached unusual radius: same exact contour diagonal exception.
					} else {
						// Conservative solid padding can close all four neighbouring
						// centres. The exceptional first edge uses only observed local
						// geometry and is still physically checked during actual movement.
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
			if !profiled && g.world.contact != nil && q.i != beg && !g.world.contactEdgeFit(q.i, j, k, e.spec.Radius) {
				continue
			}
			if g.world.contact != nil && len(g.world.contact.gateMask) > 0 {
				a := g.world.center(q.i)
				if q.i == beg && beg == from {
					a = pos(e)
				}
				if !g.world.gateClearStep(a, g.world.center(j), e.spec.Radius, closedGate) {
					continue
				}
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

// Do not use a concealed collider to steer the exceptional edge.
// Physical movement still refuses every real collider, just as on an
// ordinary edge, once the unit actually takes a step.
func (g *Game) knownLocalFit(player *playerState, e *actor, q vec) bool {
	p := pos(e)
	n := max(1, int(math.Ceil(distance(p, q)/.24)))
	for t := 1; t <= n; t++ {
		z := p.add(q.sub(p).scale(float64(t) / float64(n)))
		if !g.knownFormationFit(player, z, e.spec.Radius, e.ID) {
			return false
		}
	}
	return true
}
func (g *Game) directFit(e *actor, goal vec) bool {
	a := pos(e)
	d := distance(a, goal)
	n := max(1, int(math.Ceil(d/.28)))
	for i := 1; i <= n; i++ {
		p := a.add(goal.sub(a).scale(float64(i) / float64(n)))
		if !g.clearAt(p, e.spec.Radius, e.ID, false) {
			return false
		}
	}
	return true
}

// Local route shortcuts also respect known dynamic terrain, not an actual
// hidden gate or structure. The final movement step still checks physics.
func (g *Game) routeDirectFit(e *actor, goal vec) bool {
	w := &g.world
	if w.contact == nil {
		return g.directFit(e, goal)
	}
	a, p, r := pos(e), g.byPlayer[e.Owner], e.spec.Radius
	if !w.contactFits(goal, r, nil) || !w.contactClearStep(a, goal, r) || !w.gateFits(goal, r, g.knownGateClosed(p)) || !w.gateClearStep(a, goal, r, g.knownGateClosed(p)) {
		return false
	}
	for _, s := range g.solids {
		if s.HP <= 0 || s.ID == e.ID || s.Kind == "relay" || s.spec.Speed > 0 || airborne(s) {
			continue
		}
		rr := r + s.spec.Radius
		if distanceSegment2(pos(s), contactSegment{a, goal}) < rr*rr && g.canSee(p, s) {
			return false
		}
	}
	return true
}
func (g *Game) knownRay(p *playerState, a, b int) bool {
	return g.world.sightRay(a, b, func(i int) bool { return g.terrainKnown(p, i) != '#' })
}

func (g *Game) walk(e *actor, goal vec) bool {
	if e.ord.alternative != (vec{}) && (e.ord.kind == "move" || e.ord.kind == "assault") {
		goal = e.ord.alternative
	}
	return g.walkTo(e, goal, 0)
}

// A blind formation slot can be cut off by a wall which becomes known en
// route. Keep the requested point on the wire, but let the unit find the
// nearest visible point it can actually occupy before moving to its tail.
func (g *Game) observedAlternate(e *actor, goal vec) (vec, bool) {
	p := g.byPlayer[e.Owner]
	i := g.world.cell(goal)
	if i < 0 || g.teamSight[p.Team][i] != 2 || g.knownFormationFit(p, goal, e.spec.Radius, e.ID) {
		return vec{}, false
	}
	center := g.world.center(i)
	if g.knownFormationFit(p, center, e.spec.Radius, e.ID) {
		return center, true
	}
	heading := g.formationHeading(p)
	for _, r := range [...]float64{.38, .76, 1.14, 1.52, 1.90} {
		for k := range 12 {
			a := float64(k) * math.Pi / 6
			q := goal.add(rotateFormation(vec{r * math.Cos(a), r * math.Sin(a)}, heading))
			if j := g.world.cell(q); j >= 0 && g.teamSight[p.Team][j] == 2 &&
				g.knownFormationFit(p, q, e.spec.Radius, e.ID) {
				return q, true
			}
		}
	}
	return vec{}, false
}

func (g *Game) walkTo(e *actor, goal vec, fireRange float64) bool {
	if airborne(e) {
		return g.flyCarrier(e, goal)
	}
	p := pos(e)
	reached := func(q vec) bool {
		if fireRange == 0 {
			return distance(q, goal) < .13
		}
		return q.sub(goal).len2() <= fireRange*fireRange &&
			g.world.fireRay(g.world.cell(q), g.world.cell(goal))
	}
	if reached(p) {
		e.ord.failed = 0
		return true
	}
	ord := &e.ord
	if ord.failed >= maxPlanRetries {
		if distance(ord.planned, goal) > .84 && g.tick-ord.lastPlan >= 10 {
			ord.failed = 0
		} else {
			return false
		}
	}
	to := goal
	if fireRange > 0 {
		// A short, unobstructed final approach needs no A* and uses the
		// attacker's actual range even when the target is sharing a tile.
		to = goal.add(p.sub(goal).unit().scale(fireRange - .23))
	}
	if distance(p, to) > 1.65 || !g.routeDirectFit(e, to) || (fireRange > 0 &&
		!g.knownFireRay(g.byPlayer[e.Owner], g.world.cell(to), g.world.cell(goal))) {
		replan := ord.at >= len(ord.path) || distance(ord.planned, goal) > .84
		if replan && distance(ord.planned, goal) > .84 {
			ord.at = len(ord.path)
		}
		if replan && (ord.lastPlan == 0 || g.tick-ord.lastPlan >= max(pathReplanDelay, g.pathRetryDelay)) && g.pathPlans < pathPlansPerTick {
			if fireRange > 0 && ord.kind == "attack" {
				d := distance(p, goal)
				// A visible target behind an uncharted barrier can yield multiple
				// short speculative routes in an A* with a finite expansion budget.
				// Attempts without a nearer approach must not claim progress forever.
				if ord.focusTries == 0 || distance(ord.focusAnchor, goal) > .84 || d+.65 < ord.focusBest {
					ord.focusAnchor, ord.focusBest, ord.focusTries = goal, d, 0
				}
				ord.focusTries++
				if ord.focusTries > 6 {
					ord.failed = maxPlanRetries
					return false
				}
			}
			g.pathPlans++
			if fireRange == 0 && goal == ord.goal && (ord.kind == "move" || ord.kind == "assault") {
				if q, ok := g.observedAlternate(e, goal); ok {
					ord.alternative, goal = q, q
				}
			}
			ord.path = g.route(e, goal, max(0, fireRange-.19))
			ord.at = 0
			ord.lastPlan = g.tick
			ord.planned = goal
			if len(ord.path) == 0 {
				ord.failed++
				return false
			}
		}
		for ord.at < len(ord.path) && distance(p, ord.path[ord.at]) < .17 {
			// The final endpoint is governed by the real arrival rule, not
			// the more permissive threshold used for intermediate waypoints.
			if fireRange == 0 && ord.at == len(ord.path)-1 && ord.path[ord.at] == goal && !reached(p) {
				break
			}
			ord.at++
		}
		if ord.at >= len(ord.path) {
			return false
		}
		to = ord.path[ord.at]
		// Skip a nearby tile when its successor is reached without clipping.
		if ord.at+1 < len(ord.path) && distance(p, ord.path[ord.at+1]) <= 1.65 && g.routeDirectFit(e, ord.path[ord.at+1]) {
			ord.at++
			to = ord.path[ord.at]
		}
	}
	step := min(g.movementSpeed(e)/Hz, distance(p, to))
	dv := to.sub(p).unit()
	if step < .03 {
		return false
	}
	push := vec{}
	g.neighbors(p, 1.35, func(f *actor) {
		if f.ID == e.ID || airborne(f) {
			return
		}
		delta := p.sub(pos(f))
		r := e.spec.Radius + f.spec.Radius + .12
		d := math.Sqrt(delta.len2())
		if d < r && d > .001 {
			push = push.add(delta.scale((r - d) / r / d))
		}
	})
	centered := p.add(dv.add(push.scale(.68)).unit().scale(step))
	// Separation is soft: never accept a lateral detour that stalls all
	// progress when a clean straight step is available in a bottleneck.
	need := distance(p, to)
	if distance(centered, to) > need-min(.06, step*.25) {
		centered = p
	}
	for _, q := range [...]vec{centered, p.add(dv.scale(step)), p.add(vec{dv.x * step, 0}), p.add(vec{0, dv.y * step})} {
		if q.sub(p).len2() > .015*.015 && g.clearAt(q, e.spec.Radius, e.ID, false) && g.world.clearStep(p, q, e.spec.Radius) {
			e.X, e.Y = q.x, q.y
			ord.failed = 0
			return reached(q)
		}
	}
	// A near-straight approach can clip a rock corner while its lateral
	// projection falls below the motion filter. Give replanning the first
	// chance. If still blocked, align the short axis without overshooting.
	if ord.failed > 0 {
		limit := min(step, .015*distance(p, to)/step)
		for _, offset := range []vec{{to.x - p.x, 0}, {0, to.y - p.y}} {
			if offset.len2() <= 1e-16 || offset.len2() > limit*limit {
				continue
			}
			q := p.add(offset)
			if g.clearAt(q, e.spec.Radius, e.ID, false) && g.world.clearStep(p, q, e.spec.Radius) {
				e.X, e.Y = q.x, q.y
				ord.failed = 0
				return reached(q)
			}
		}
	}
	ord.at = len(ord.path)
	// A fresh plan whose first step is blocked is also a failed attempt.
	// Otherwise the next plan resets lastPlan forever without any progress.
	if g.tick == ord.lastPlan || g.tick-ord.lastPlan >= 5 {
		ord.failed++
	}
	return false
}

func interactionRange(a, b *actor) float64 { return a.spec.Radius + b.spec.Radius + .55 }
func (g *Game) reach(e, t *actor, r float64) bool {
	return g.reachPoint(e, pos(t), t.spec.Radius, r)
}
func (g *Game) reachPoint(e *actor, p vec, targetRadius, r float64) bool {
	d := distance(pos(e), p)
	if d <= r && g.world.clearRay(g.world.cell(pos(e)), g.world.cell(p)) {
		return true
	}
	dir := pos(e).sub(p).unit()
	if dir.len2() == 0 {
		dir = vec{1, 0}
	}
	theta := math.Atan2(dir.y, dir.x)
	delta := max(targetRadius+e.spec.Radius+.06, r-.28)
	// Stable near-side points; changing side to dodge local obstacles is OK.
	for _, angle := range []float64{0, .42, -.42, .85, -.85, 1.32, -1.32, 1.9, -1.9, 2.4, -2.4, math.Pi} {
		q := p.add(vec{math.Cos(theta + angle), math.Sin(theta + angle)}.scale(delta))
		if g.clearAt(q, e.spec.Radius, e.ID, false) {
			g.walk(e, q)
			break
		}
	}
	return distance(pos(e), p) <= r && g.world.clearRay(g.world.cell(pos(e)), g.world.cell(p))
}

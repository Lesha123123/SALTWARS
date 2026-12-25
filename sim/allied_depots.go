package sim

import "math"

// Only the worker's current load owns this navigation intent. It isn't
// an order to the warehouse and is never part of the wire entity.
type cargoTrip struct {
	enabled       bool
	ally          bool
	hasStand      bool
	id            int
	center, stand vec
	radius        float64
}

const depotPlansPerTick = 4

func (g *Game) teamCargo(p *playerState) bool {
	if g.standard || p.Bot || g.mode != "teams" || g.objective == SkirmishObjective {
		return false
	}
	for _, q := range g.players {
		if q.ID != p.ID && q.Team == p.Team && !q.out {
			return true
		}
	}
	return false
}

type cargoStand struct {
	drop  *actor
	point vec
	tail  int
}
type cargoApproaches struct{ own, ally cargoStand }
type cargoRoute struct {
	drop       *actor
	stand      vec
	cell, cost int
}

var cargoDirections = [...][2]int{{0, -1}, {1, 0}, {0, 1}, {-1, 0}, {1, -1}, {1, 1}, {-1, 1}, {-1, -1}}

func (g *Game) visibleAlliedDepot(p *playerState, a *actor) bool {
	return !g.standard && a != nil && a.Kind == "depot" && a.Owner != p.ID && g.team(a.Owner) == p.Team && a.HP > 0 &&
		a.Build >= 1 && g.canSee(p, a)
}

func (g *Game) provenCargoStand(p *playerState, e *actor, t *actor, q vec) (cargoStand, bool) {
	centre := pos(t)
	d := distance(q, centre)
	r := interactionRange(e, t)
	if d > r || d <= e.spec.Radius+t.spec.Radius {
		return cargoStand{}, false
	}
	// Keep the proof point .15 inside range because walk may stop .13 short.
	// A grid centre beyond that safe radius can still be a lawful waypoint;
	// prove the short fractional tail and include it in both prices.
	stand := q
	if d > r-.15 {
		stand = centre.add(q.sub(centre).scale((r - .15) / d))
	}
	if !g.knownCargoLeg(p, e, q, stand) ||
		!g.world.sightRay(g.world.cell(stand), g.world.cell(centre), func(i int) bool { return g.terrainKnown(p, i) == '.' }) {
		return cargoStand{}, false
	}
	return cargoStand{drop: t, point: stand, tail: int(math.Ceil(10 * distance(q, stand)))}, true
}

// A known, swept short edge. Check every touched terrain tile conservatively,
// then quantify contact against only the locally indexed visible buildings.
// The same grid padding already used by move/shoot takes out tight cells.
func (g *Game) knownCargoLeg(p *playerState, e *actor, a, b vec) bool {
	r := e.spec.Radius
	lx, hx := int(math.Floor(min(a.x, b.x)-r)), int(math.Floor(max(a.x, b.x)+r))
	ly, hy := int(math.Floor(min(a.y, b.y)-r)), int(math.Floor(max(a.y, b.y)+r))
	n := g.world.width()
	if lx < 0 || ly < 0 || hx >= n || hy >= n {
		return false
	}
	for y := ly; y <= hy; y++ {
		for x := lx; x <= hx; x++ {
			if g.terrainKnown(p, g.world.idx(x, y)) != '.' {
				return false
			}
		}
	}
	d := b.sub(a)
	l := d.len2()
	for y := max(0, ly-1); y <= min(n-1, hy+1); y++ {
		for x := max(0, lx-1); x <= min(n-1, hx+1); x++ {
			for _, o := range g.grid.solid[g.world.idx(x, y)] {
				if o == nil {
					continue
				}
				step := 0.
				p0 := pos(o).sub(a)
				if l > 0 {
					step = max(0., min(1., (p0.x*d.x+p0.y*d.y)/l))
				}
				delta := p0.sub(d.scale(step))
				spacing := r + o.spec.Radius
				if delta.len2() < spacing*spacing && g.canSee(p, o) {
					return false
				}
			}
		}
	}
	return true
}

// At most one work item for a new load. Both options must reach a real
// drop-off stand in the same bounded search; an optimistic partial route or
// unknown shortcut never justifies switching to an allied depot.
func (g *Game) provenCargoRoute(e *actor, p *playerState) (cargoRoute, []vec) {
	if g.standard || g.depotPlans >= depotPlansPerTick || g.pathPlans >= pathPlansPerTick {
		return cargoRoute{}, nil
	}
	var sites []*actor
	hasAlly := false
	for _, t := range g.solids {
		if t.HP <= 0 || t.Build < 1 || t.ID == e.blocked && g.tick < e.blockedUntil {
			continue
		}
		switch {
		case t.Owner == p.ID && (t.Kind == "hq" || t.Kind == "depot"):
			sites = append(sites, t)
		case g.visibleAlliedDepot(p, t):
			sites = append(sites, t)
			hasAlly = true
		}
	}
	if !hasAlly {
		return cargoRoute{}, nil
	}
	g.depotPlans++
	g.pathPlans++
	g.refreshSolid()
	chosen := func(i int) bool {
		if g.terrainKnown(p, i) != '.' {
			return false
		}
		q := g.world.center(i)
		for _, obstacle := range g.grid.solid[i] {
			if obstacle != nil {
				r := e.spec.Radius + obstacle.spec.Radius
				if q.sub(pos(obstacle)).len2() < r*r && g.canSee(p, obstacle) {
					return false
				}
			}
		}
		return true
	}
	goals := make(map[int]cargoApproaches, len(sites)*4)
	n := g.world.width()
	for _, t := range sites {
		x, y := g.world.xy(g.world.cell(pos(t)))
		for j := max(1, y-2); j <= min(n-2, y+2); j++ {
			for k := max(1, x-2); k <= min(n-2, x+2); k++ {
				i := g.world.idx(k, j)
				if !chosen(i) {
					continue
				}
				goal, ok := g.provenCargoStand(p, e, t, g.world.center(i))
				if !ok {
					continue
				}
				v := goals[i]
				slot := &v.ally
				if t.Owner == p.ID {
					slot = &v.own
				}
				if slot.drop == nil || goal.tail < slot.tail || goal.tail == slot.tail && t.ID < slot.drop.ID {
					*slot = goal
				}
				goals[i] = v
			}
		}
	}
	gd := &g.grid
	gd.seq++
	if gd.seq == 0 {
		clear(gd.mark[:])
		gd.seq++
	}
	seq := gd.seq
	gd.q = gd.q[:0]
	home := pos(e)
	origin := g.world.cell(home)
	if origin < 0 {
		return cargoRoute{}, nil
	}
	ox, oy := g.world.xy(origin)
	for y := max(1, oy-1); y <= min(n-2, oy+1); y++ {
		for x := max(1, ox-1); x <= min(n-2, ox+1); x++ {
			i := g.world.idx(x, y)
			q := g.world.center(i)
			if !chosen(i) || !g.knownCargoLeg(p, e, home, q) {
				continue
			}
			d := int(math.Ceil(10 * distance(home, q)))
			gd.mark[i], gd.cost[i], gd.prev[i] = seq, d, -1
			gd.q.put(routeItem{i: i, s: d, d: d})
		}
	}
	var own, ally cargoRoute
	finalize := func() (cargoRoute, []vec) {
		if own.drop == nil || ally.drop == nil {
			return cargoRoute{}, nil
		}
		pick := own
		if ally.cost < own.cost {
			pick = ally
		}
		path := make([]vec, 0, 2+pick.cost/10)
		for i := pick.cell; i >= 0; i = gd.prev[i] {
			path = append(path, g.world.center(i))
		}
		for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
			path[i], path[j] = path[j], path[i]
		}
		if pick.stand != path[len(path)-1] {
			path = append(path, pick.stand)
		}
		return pick, path
	}
	for expanded := 0; len(gd.q) > 0 && expanded < pathExpandedLimit; {
		it := gd.q.take()
		if gd.cost[it.i] != it.d {
			continue
		}
		if own.drop != nil && ally.drop != nil && it.d > max(own.cost, ally.cost) {
			return finalize()
		}
		expanded++
		if v, ok := goals[it.i]; ok {
			for j, goal := range [...]cargoStand{v.own, v.ally} {
				if goal.drop == nil {
					continue
				}
				slot := &own
				if j == 1 {
					slot = &ally
				}
				cost := it.d + goal.tail
				if slot.drop == nil || cost < slot.cost || cost == slot.cost && goal.drop.ID < slot.drop.ID {
					*slot = cargoRoute{drop: goal.drop, stand: goal.point, cell: it.i, cost: cost}
				}
			}
		}
		x, y := g.world.xy(it.i)
		for k, d := range cargoDirections {
			ax, ay := x+d[0], y+d[1]
			if ax < 1 || ay < 1 || ax >= n-1 || ay >= n-1 {
				continue
			}
			j := g.world.idx(ax, ay)
			w := 10
			if k >= 4 {
				w = 14
			}
			cost := it.d + w
			if gd.mark[j] == seq && gd.cost[j] <= cost || !chosen(j) {
				continue
			}
			if k >= 4 && (!chosen(g.world.idx(ax, y)) || !chosen(g.world.idx(x, ay))) {
				continue
			}
			if !g.knownCargoLeg(p, e, g.world.center(it.i), g.world.center(j)) {
				continue
			}
			gd.mark[j], gd.cost[j], gd.prev[j] = seq, cost, it.i
			gd.q.put(routeItem{i: j, s: cost, d: cost})
		}
	}
	if len(gd.q) == 0 {
		return finalize()
	}
	return cargoRoute{}, nil
}

func loadCargoReceiver(e, drop *actor) {
	e.returnTrip = cargoTrip{enabled: true}
	if drop != nil {
		e.returnTrip.id, e.returnTrip.center, e.returnTrip.radius = drop.ID, pos(drop), drop.spec.Radius
	}
}

func (g *Game) beginTeamCargo(e *actor, p *playerState) {
	if !g.teamCargo(p) {
		return
	}
	if plan, path := g.provenCargoRoute(e, p); plan.drop != nil {
		loadCargoReceiver(e, plan.drop)
		d := &e.returnTrip
		d.ally = plan.drop.Owner != e.Owner
		d.hasStand, d.stand = true, plan.stand
		e.ord.path, e.ord.planned, e.ord.lastPlan = path, d.stand, g.tick
		return
	}
	loadCargoReceiver(e, g.nearestDrop(e))
}

func (g *Game) creditCargo(e *actor, p *playerState, receiver int) {
	if g.standard {
		b := g.alive(receiver)
		if b == nil || b.Owner != p.ID || b.Build < 1 || b.Kind != "hq" {
			return
		}
	}
	if b := g.alive(receiver); b != nil && b.Mod == "glut" && b.Morph == 0 {
		e.cargo += (e.cargo + 5) / 10
	}
	p.ore += e.cargo
	p.mined += e.cargo
	e.cargo = 0
	e.delivered, e.receiver = g.tick, receiver
	e.returnTrip = cargoTrip{}
}

func (g *Game) fallBackCargo(e *actor) {
	resetRoute(&e.ord)
	loadCargoReceiver(e, g.nearestDrop(e))
}

func (g *Game) teamDelivery(e *actor, p *playerState) {
	trip := &e.returnTrip
	if trip.id == 0 {
		loadCargoReceiver(e, g.nearestDrop(e))
		if trip.id == 0 {
			return
		}
	}
	if trip.ally {
		// Read the remembered location, never the authoritative life/state of
		// a depot whose centre is outside this worker's existing team sight.
		sight := g.teamSight[p.Team]
		centre := g.world.cell(trip.center)
		var seen *actor
		if centre >= 0 && sight[centre] == 2 {
			seen = g.alive(trip.id)
			if !g.visibleAlliedDepot(p, seen) || pos(seen) != trip.center {
				g.fallBackCargo(e)
				return
			}
		}
		stand := g.world.cell(trip.stand)
		if stand >= 0 && sight[stand] == 2 && !g.knownFormationFit(p, trip.stand, e.spec.Radius, e.ID) {
			g.fallBackCargo(e)
			return
		}
		if seen != nil && g.atCargoReceiver(e, trip) {
			g.creditCargo(e, p, trip.id)
			return
		}
		// Failed motion under fog is not evidence of a missing structure.
		// The existing backoff and global path budget still apply.
		if e.ord.failed >= maxPlanRetries {
			e.ord.failed = maxPlanRetries - 1
		}
		g.walk(e, trip.stand)
		if seen != nil && g.atCargoReceiver(e, trip) {
			g.creditCargo(e, p, trip.id)
		}
		return
	}
	drop := g.alive(trip.id) // our own structure is never concealed from this seat
	if drop == nil || drop.Build < 1 || drop.Owner != e.Owner {
		g.fallBackCargo(e)
		return
	}
	if trip.hasStand {
		if !g.atCargoReceiver(e, trip) {
			g.walk(e, trip.stand)
		}
		if g.atCargoReceiver(e, trip) {
			g.creditCargo(e, p, trip.id)
			return
		}
	} else if g.reach(e, drop, interactionRange(e, drop)) {
		g.creditCargo(e, p, trip.id)
		return
	}
	if e.ord.failed >= maxPlanRetries {
		e.blocked, e.blockedUntil = drop.ID, g.tick+100
		g.fallBackCargo(e)
	}
}

func (g *Game) atCargoReceiver(e *actor, d *cargoTrip) bool {
	r := e.spec.Radius + d.radius + .55
	return pos(e).sub(d.center).len2() <= r*r &&
		g.world.clearRay(g.world.cell(pos(e)), g.world.cell(d.center))
}

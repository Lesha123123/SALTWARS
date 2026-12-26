package sim

import "math"

func frontline(u *actor) bool { return u.Kind == "bulwark" || u.Kind == "heavy" }
func fighter(u *actor) bool {
	return u != nil && u.assemblyYard == 0 && u.HP > 0 && u.spec.Speed > 0 && u.spec.Damage > 0 && u.Kind != "worker"
}
func (g *Game) leader(u *actor, units []*actor) *actor {
	var best *actor
	score := math.Inf(1)
	for _, v := range units {
		if !fighter(v) || v == u || v.Owner != u.Owner {
			continue
		}
		d := distance(pos(u), pos(v))
		if d > 14 {
			continue
		}
		if v.ID == u.partner {
			return v
		}
		if frontline(v) {
			d -= 4
		}
		if d < score {
			best, score = v, d
		}
	}
	return best
}

// Only borrow a local frontline's *current firing* contact. Ordinary
// acquisition and guard leash stay unchanged. This is a second pass over
// the pre-movement frame: a later actor cannot gain a head start by using
// a leader who already moved, or follow a hidden/retreating target.
const assaultLineRadius = 3.0

func (g *Game) prepareAssaultFollowers(active []*actor) {
	for _, u := range active {
		previous := u.lineEngage
		u.lineEngage, u.lineFlank = 0, vec{}
		if !fighter(u) || u.Build < 1 || frontline(u) || u.Kind == "suppressor" ||
			u.ord.kind != "assault" || u.ord.suspect || u.ord.resumeAt > g.tick {
			continue
		}
		lead := g.alive(u.ord.target)
		if !fighter(lead) || lead.Build < 1 || !frontline(lead) || lead.Owner != u.Owner ||
			lead.ord.kind != "assault" || !lead.contactReady ||
			distance(pos(u), pos(lead)) > assaultLineRadius {
			if previous != 0 && !u.contactReady {
				resetRoute(&u.ord)
			}
			continue
		}
		t := g.alive(lead.ord.watch)
		p := g.byPlayer[u.Owner]
		if !g.canSee(p, t) || !g.enemy(u, t) || !g.canFireAt(lead, t) {
			if previous != 0 && !u.contactReady {
				resetRoute(&u.ord)
			}
			continue
		}
		// Keep the follower's own valid contact if it has one. The extra
		// local allowance only helps a short-range follower deploy from
		// behind the stopped frontline; it is not a new idle aggro range.
		if u.contactReady {
			u.lineEngage = u.ord.watch
			if own := g.alive(u.ord.watch); g.canSee(p, own) {
				g.assaultLineFlank(u, lead, own)
			}
			continue
		}
		// Borrowed contacts do not have their own watch/ordinary chase
		// retries. If a position was genuinely unreachable, give the line
		// a bounded opportunity to regroup before trying again instead of
		// freezing forever with an exhausted path.
		if previous == t.ID && u.ord.failed >= maxPlanRetries {
			u.ord.resumeAt = g.tick + 24
			resetRoute(&u.ord)
			continue
		}
		r := g.autoPursuitRadius(u)
		limit := min(r+assaultLineRadius, float64(g.sightRadius(p, u, g.tick)))
		d2 := pos(t).sub(pos(u)).len2()
		if r > 0 && canTargetActor(u, t) && d2 <= limit*limit &&
			d2 >= u.spec.MinRange*u.spec.MinRange && g.world.fireRay(g.world.cell(pos(u)), g.world.cell(pos(t))) {
			u.lineEngage = t.ID
			u.contactPoint, u.contactRadius, u.contactReady = pos(t), t.spec.Radius, true
			g.assaultLineFlank(u, lead, t)
			if previous != t.ID {
				resetRoute(&u.ord)
			}
		} else if previous != 0 {
			resetRoute(&u.ord)
		}
	}
}

// Soft unit separation is unchanged globally. While developing around an
// actual own frontline, prefer a short side step over a direct path
// through the larger friendly hull. Each waypoint is computed in the
// common pre-movement frame and must have a known clear straight route.
// Tight passages without such a local waypoint keep normal pathing.
func (g *Game) assaultLineFlank(u, lead, t *actor) {
	if g.canFireAt(u, t) {
		return
	}
	p := g.byPlayer[u.Owner]
	start, centre, target := pos(u), pos(lead), pos(t)
	r := u.spec.Radius + lead.spec.Radius + .10
	fire := fireDistance(u, t, u.spec.Range)
	aim := target.add(start.sub(target).unit().scale(max(.12, fire-.23)))
	if distanceSegment2(centre, contactSegment{start, aim}) >= r*r {
		return
	}
	fwd := target.sub(centre).unit()
	if fwd.len2() < .5 {
		return
	}
	side := vec{-fwd.y, fwd.x}
	rel := start.sub(centre)
	axial, lateral := rel.x*fwd.x+rel.y*fwd.y, rel.x*side.x+rel.y*side.y
	sign := 1.
	if lateral < -.05 || math.Abs(lateral) <= .05 && u.ID%2 != 0 {
		sign = -1
	}
	startDist := rel.len2()
	for _, direction := range [...]float64{sign, -sign} {
		// Choose the most forward safe local point; if the tank is
		// directly in front, first move sideways behind its back edge.
		for _, forward := range [...]float64{r + .20, 0, min(axial, -r-.20)} {
			at := centre.add(fwd.scale(forward)).add(side.scale(direction * (r + .36)))
			if distance(start, at) < .16 {
				continue
			}
			clearLead := distanceSegment2(centre, contactSegment{start, at}) >= r*r
			if !clearLead && startDist < r*r {
				// If ordinary soft separation already overlapped the
				// bodies, a direct outward step may separate them safely.
				v := at.sub(start)
				clearLead = rel.x*v.x+rel.y*v.y >= 0 && at.sub(centre).len2() > startDist
			}
			if clearLead && g.knownFormationFit(p, at, u.spec.Radius, u.ID) && g.routeDirectFit(u, at) {
				u.lineFlank = at
				return
			}
		}
	}
}

// Followers use their own side's positions. No enemy position is read through fog.
func (g *Game) followLine(u *actor) bool {
	o := &u.ord
	if o.target == 0 {
		return false
	}
	lead := g.alive(o.target)
	if !fighter(lead) || lead.Owner != u.Owner {
		if u.spec.Damage > 0 {
			o.target = 0
			return false
		}
		lead = g.leader(u, g.actors)
		if lead == nil {
			u.ord = order{}
			return true
		}
		o.target = lead.ID
	}
	if u.spec.Damage > 0 && (lead.ord.kind != "assault" || (u.contactReady && distance(pos(u), pos(lead)) < 2.1) ||
		g.standard && u.lineEngage != 0) {
		return false
	}
	if (lead.ord.kind == "" || lead.ord.kind == "hold") && len(u.nextOrders) > 0 {
		u.ord = order{}
		return true
	}
	dir := o.facing
	if dir.len2() < .1 {
		dir = o.goal.sub(pos(u)).unit()
		o.facing = dir
	}
	if lead.ord.kind == "assault" || lead.ord.kind == "attack" {
		if v := lead.ord.goal.sub(pos(lead)); v.len2() > 1 {
			dir = v.unit()
			o.facing = dir
		}
	}
	gap := 1.65
	if u.Kind == bastionShield {
		gap = .92
	}
	if u.spec.Damage > 0 {
		gap = 1.05
	}
	goal := pos(lead).sub(dir.scale(gap))
	if !g.world.terrainFits(goal, u.spec.Radius) || !g.world.clearRay(g.world.cell(pos(lead)), g.world.cell(goal)) {
		g.walkTo(u, pos(lead), gap)
	} else if distance(pos(u), goal) > .48 {
		g.walkTo(u, goal, .35)
	}
	return true
}

// Short idle pursuit is bounded by the initial guard position. Explicit hold,
// mining, construction and queued orders always take precedence.
func (g *Game) guardStep(u *actor) {
	if !g.standard || g.autoPursuitRadius(u) == 0 || len(u.nextOrders) > 0 {
		return
	}
	o := &u.ord
	if o.guardReturning {
		if g.walk(u, o.anchor) || o.failed >= maxPlanRetries {
			u.ord = order{}
		}
		return
	}
	valid := u.guardTarget != 0
	if o.watch != 0 && (!valid || distance(pos(u), o.anchor) >= g.autoLeash(u) && !u.guardCanFire || o.chaseTicks >= 36 && !u.guardCanFire) {
		o.guardReturning = true
		resetRoute(o)
		return
	}
	if !valid || u.guardCanFire {
		if u.guardCanFire {
			o.chaseTicks = 0
		}
		return
	}
	if o.watch == 0 {
		o.anchor = pos(u)
	}
	if o.watch != u.guardTarget {
		resetRoute(o)
	}
	o.watch = u.guardTarget
	o.chaseTicks++
	g.walkTo(u, u.guardPoint, u.guardFireRange)
}

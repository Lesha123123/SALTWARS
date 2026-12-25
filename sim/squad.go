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
	if u.spec.Damage > 0 && (lead.ord.kind != "assault" || (u.contactReady && distance(pos(u), pos(lead)) < 2.1)) {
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

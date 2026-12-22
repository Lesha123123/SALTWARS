package sim

import "math"

func frontline(u *actor) bool { return u.Kind == "bulwark" || u.Kind == "heavy" }
func fighter(u *actor) bool {
	return u != nil && u.HP > 0 && u.spec.Speed > 0 && u.spec.Damage > 0 && u.Kind != "worker"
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
	if !fighter(u) || u.Kind == "suppressor" || g.world.width() <= 89 {
		return
	}
	o := &u.ord
	if o.watch == 0 {
		o.anchor = pos(u)
	}
	t := g.bestEnemy(u, u.spec.Range+2.25)
	if t == nil || g.canFireAt(u, t) || distance(pos(u), o.anchor) >= 2.5 {
		if t == nil && o.watch != 0 {
			if g.walk(u, o.anchor) || o.failed >= maxPlanRetries {
				u.ord = order{}
			}
		}
		return
	}
	o.watch = t.ID
	g.walkTo(u, pos(t), fireDistance(u, t, u.spec.Range))
}

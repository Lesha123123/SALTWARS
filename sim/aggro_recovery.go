package sim

import "math"

// Chase candidates use center distances, independently of physical weapon
// hit distance (which retains target-radius padding). No team-shared sight
// can extend the acquirer's own geometric sight/ray.
func autoPursuit(kind string, s Spec, sight float64) float64 {
	if s.Speed <= 0 || s.Damage <= 0 || kind == "worker" || kind == "suppressor" {
		return 0
	}
	r := s.Range + 1
	switch kind {
	case "heavy", "bulwark", "interceptor", "borer":
		r = 5
	}
	return min(r, sight)
}
func (g *Game) autoPursuitRadius(e *actor) float64 {
	if !fighter(e) || e.Build < 1 || e.Moving || e.Morph > 0 {
		return 0
	}
	return autoPursuit(e.Kind, e.spec, float64(g.sightRadius(g.byPlayer[e.Owner], e, g.tick)))
}
func (g *Game) autoEligible(e, t *actor) bool {
	if t == nil || t.HP <= 0 || t.Owner <= 0 || t.Kind == "relay" || !g.enemy(e, t) || !canTargetActor(e, t) {
		return false
	}
	r := g.autoPursuitRadius(e)
	d := pos(e).sub(pos(t)).len2()
	return r > 0 && d <= r*r && d >= e.spec.MinRange*e.spec.MinRange &&
		g.canSee(g.byPlayer[e.Owner], t) && g.world.fireRay(g.world.cell(pos(e)), g.world.cell(pos(t)))
}
func (g *Game) autoTarget(e *actor, ignore int, fireOnly bool) *actor {
	r := g.autoPursuitRadius(e)
	if r == 0 {
		return nil
	}
	var best *actor
	score := -math.MaxFloat64
	consider := func(t *actor) {
		if t.ID == ignore || !g.autoEligible(e, t) || fireOnly && !g.canFireAt(e, t) {
			return
		}
		v := -distance(pos(e), pos(t))
		if frontline(t) && distance(pos(e), pos(t)) <= 5 {
			v += 1.75
		}
		if g.canFireAt(e, t) {
			v += r
		}
		if best == nil || v > score || v == score && t.ID < best.ID {
			best, score = t, v
		}
	}
	g.neighbors(pos(e), r, consider)
	for _, t := range g.solids {
		consider(t)
	}
	return best
}
func (g *Game) autoLeash(e *actor) float64 {
	// Existing short leash retained for ranged; melee must be able to close
	// from its new 5m acquisition boundary and reach a stationary target.
	return max(assaultLeash, g.autoPursuitRadius(e)-e.spec.Range+.35)
}

const guardHelpRadius = 3.0 // conservative candidate: same-owner nearby only

// All source contacts are frozen before movement. A helper is never a new
// source in this pass; busy/marching/patrolling/holding units are not recruited.
// Even assistance stays inside the helper's ordinary own acquisition range.
func (g *Game) prepareIdleGuards(active []*actor) {
	for _, e := range active {
		e.guardSeed, e.guardTarget = 0, 0
		e.guardCanFire = false
		if g.autoPursuitRadius(e) <= 0 {
			continue
		}
		var t *actor
		switch e.ord.kind {
		case "":
			if len(e.nextOrders) > 0 || e.ord.guardReturning {
				continue
			}
			t = g.autoTarget(e, 0, false)
			if t != nil {
				e.guardTarget = t.ID
			}
		case "attack":
			t = g.alive(e.ord.target)
		case "assault":
			if e.contactReady {
				t = g.alive(e.ord.watch)
			}
		case "hold":
			t = g.autoTarget(e, 0, true)
		}
		if g.autoEligible(e, t) {
			e.guardSeed = t.ID
		}
	}
	for _, e := range active {
		if g.autoPursuitRadius(e) <= 0 || e.ord.kind != "" || len(e.nextOrders) > 0 || e.ord.guardReturning {
			continue
		}
		var source *actor
		best := guardHelpRadius * guardHelpRadius
		g.neighbors(pos(e), guardHelpRadius, func(a *actor) {
			if a == e || a.Owner != e.Owner || a.guardSeed == 0 {
				return
			}
			d := pos(e).sub(pos(a)).len2()
			if d > best || !g.autoEligible(e, g.alive(a.guardSeed)) {
				return
			}
			if source == nil || d < best || d == best && a.ID < source.ID {
				source, best = a, d
			}
		})
		if source != nil {
			direct := g.alive(e.guardTarget)
			if direct == nil || !g.canFireAt(e, direct) || g.canFireAt(e, g.alive(source.guardSeed)) {
				e.guardTarget = source.guardSeed
			}
		}
	}
	for _, e := range active {
		if t := g.alive(e.guardTarget); t != nil && g.autoEligible(e, t) {
			e.guardPoint = pos(t)
			e.guardFireRange = fireDistance(e, t, e.spec.Range)
			e.guardCanFire = g.canFireAt(e, t)
		} else {
			e.guardTarget = 0
		}
	}

}

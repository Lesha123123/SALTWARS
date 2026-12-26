package sim

import "math"

const (
	idealCrew             = 3
	workerLoad            = 6
	suppressorSettleTicks = 12
	workTicks             = 34
	richWorkTicks         = 25
)

// The cost is per player's own assignments. Hostile and allied miners never
// change another player's extraction timers or disclose hidden activity.
func (g *Game) countMiners() {
	for _, q := range g.solids {
		if q.Kind == "ore" {
			clear(q.miners[:])
		}
	}
	for _, w := range g.actors {
		if w.HP <= 0 || w.Kind != "worker" || (w.ord.kind != "mine" && w.ord.kind != "mine-once") {
			continue
		}
		if q := g.alive(w.ord.target); q != nil && q.Kind == "ore" {
			q.miners[w.Owner]++
		}
	}
}
func mineTicks(n int) int { return workTicks + max(0, n-idealCrew)*Hz }

func (g *Game) stepUnit(e *actor) {
	if e.Kind == "worker" && g.irisRace(g.byPlayer[e.Owner]) && (e.ord.kind == "mine" || e.ord.kind == "mine-once" || e.ord.kind == "mine-site" || e.ord.kind == "mine-site-once" || e.ord.kind == "deliver") {
		e.ord = order{}
		return
	}
	switch e.ord.kind {
	case "":
		g.guardStep(e)
	case "dismantle":
		g.stepDismantle(e)
	case "support":
		g.stepSupport(e)
	case "mine":
		g.mineStep(e)
	case "mine-once":
		g.oneMineStep(e)
	case "mine-site", "mine-site-once":
		g.stepMineSite(e)
	case "deliver":
		g.finiteDelivery(e)
	case "build-plan":
		g.stepBuildPlan(e)
	case "build":
		t := g.alive(e.ord.target)
		if t == nil || t.Build == 1 {
			if g.standard {
				g.finishField(e, t != nil)
			} else {
				e.ord = order{}
			}
			if len(e.nextOrders) == 0 {
				g.resumeMining(e)
			}
			return
		}
		if !g.reach(e, t, interactionRange(e, t)) && e.ord.failed >= maxPlanRetries {
			if g.standard {
				g.finishField(e, false)
			} else {
				setOrder(e, "", vec{}, 0)
			}
		}
	case "patrol":
		g.stepPatrol(e)
	case "move":
		if g.reachedRallyOre(e) {
			return
		}
		if arrived := g.walk(e, e.ord.goal); arrived || e.ord.failed >= maxPlanRetries {
			if g.standard {
				g.finishField(e, arrived)
			} else {
				e.ord = order{}
			}
		}
	case "assault":
		if g.standard && e.Kind == "suppressor" && e.contactReady {
			// Stop in the actual firing band, even before the required
			// stationary preparation completes. Resume the same assault
			// waypoint/formation when the visible contact is gone.
			return
		}
		if g.followLine(e) {
			return
		}
		if e.contactReady {
			if g.standard && e.lineEngage != 0 && e.lineFlank != (vec{}) {
				g.walkTo(e, e.lineFlank, 0)
			} else {
				g.walkTo(e, e.contactPoint, e.spec.Range+e.contactRadius*.58)
			}
		} else if arrived := g.walk(e, e.ord.goal); arrived || e.ord.failed >= maxPlanRetries {
			if g.standard {
				g.finishField(e, arrived && !e.ord.suspect)
			} else {
				e.ord = order{}
			}
		}
	case "attack":
		t := g.alive(e.ord.target)
		// The target may already have moved this tick. Movement uses only the
		// last shared position; visibility and actual range are checked again
		// for firing against the completed movement frame.
		if t == nil {
			g.loseFocus(e)
			return
		}
		if g.standard && g.canSee(g.byPlayer[e.Owner], t) && !canTargetActor(e, t) {
			g.finishField(e, false)
			return
		}
		if e.Kind == "suppressor" {
			// A stationary gun waits for an explicit target but cannot swallow a
			// player's next waypoint if that target never enters either firing arc.
			if g.canFireAt(e, t) {
				e.ord.failed = 0
			} else if len(e.nextOrders) > 0 {
				e.ord.failed++
				if e.ord.failed >= 30 {
					e.ord = order{}
				}
			}
			return
		}
		if !g.walkTo(e, e.ord.goal, e.spec.Range+t.spec.Radius*.58) && e.ord.failed >= maxPlanRetries {
			if g.standard {
				g.finishField(e, false)
			} else {
				e.ord = order{}
			}
		}

	}
}

const assaultLeash = 2.6
const assaultNear = 1.85

func resetRoute(o *order) {
	o.path = nil
	o.at, o.lastPlan, o.failed = 0, 0, 0
}

// This is a pre-movement decision, not an early shot. A suppressor
// never chases beyond its weapon band on assault; it simply stops there,
// prepares for the normal interval, and acts in the shared firing pass.
func (g *Game) prepareSuppressorAssault(e *actor) {
	previous := e.contactReady
	e.contactReady = false
	if e.ord.suspect || e.ord.resumeAt > g.tick {
		return
	}
	p := g.byPlayer[e.Owner]
	var best *actor
	bestDistance := math.Inf(1)
	consider := func(t *actor) {
		if t == nil || t.HP <= 0 || t.Owner == 0 || t.Kind == "relay" ||
			!g.enemy(e, t) || !canTargetActor(e, t) || !g.canSee(p, t) {
			return
		}
		d := pos(t).sub(pos(e)).len2()
		if d < e.spec.MinRange*e.spec.MinRange || d > e.spec.Range*e.spec.Range ||
			!g.world.fireRay(g.world.cell(pos(e)), g.world.cell(pos(t))) {
			return
		}
		if best == nil || d < bestDistance || d == bestDistance && t.ID < best.ID {
			best, bestDistance = t, d
		}
	}
	g.neighbors(pos(e), e.spec.Range, consider)
	for _, t := range g.solids {
		consider(t)
	}
	e.contactReady = best != nil
	if previous != e.contactReady {
		resetRoute(&e.ord)
	}
}

func (g *Game) prepareAssault(e *actor) {
	e.contactReady = false
	o := &e.ord
	if o.suspect || o.resumeAt > g.tick {
		return
	}
	r := e.spec.Range + assaultNear
	leash := assaultLeash
	if g.standard {
		r = g.autoPursuitRadius(e)
		leash = g.autoLeash(e)
		if r == 0 {
			return
		}
	}
	t := g.alive(o.watch)
	if o.watch != 0 {
		visible := g.canSee(g.byPlayer[e.Owner], t)
		if g.standard {
			visible = g.autoEligible(e, t)
		}
		fire := visible && g.canFireAt(e, t)
		// An assault may engage a nearby threat instead of chasing a retreating unit.
		// Explicit attack orders use another path and are never redirected here.
		if visible && !fire && o.chaseTicks >= 2 && e.cooldown <= 1 {
			alt := g.bestEnemyExcept(e, e.spec.Range, o.ignoredContact)
			if g.standard {
				alt = g.autoTarget(e, o.ignoredContact, true)
			}
			if alt != nil && alt.spec.Damage > 0 {
				t, fire = alt, true
				o.watch, o.anchor = t.ID, pos(e)
				resetRoute(o)
			}
		}
		if !fire {
			o.chaseTicks++
		} else {
			o.chaseTicks = 0
		}
		if !visible || (!fire && (o.failed >= maxPlanRetries || o.chaseTicks >= 36 ||
			pos(e).sub(o.anchor).len2() >= leash*leash ||
			pos(t).sub(pos(e)).len2() > (r+t.spec.Radius*.58)*(r+t.spec.Radius*.58) ||
			!g.world.fireRay(g.world.cell(pos(e)), g.world.cell(pos(t))))) {
			o.ignoredContact, o.watch = o.watch, 0
			o.resumeAt = g.tick + 24
			resetRoute(o)
			return
		}
	}
	if t == nil {
		if g.standard {
			t = g.autoTarget(e, o.ignoredContact, false)
		} else {
			t = g.bestEnemyExcept(e, r, o.ignoredContact)
		}
		if t == nil {
			return
		}
		o.watch, o.anchor, o.chaseTicks = t.ID, pos(e), 0
		resetRoute(o)
	}
	e.contactPoint, e.contactRadius, e.contactReady = pos(t), t.spec.Radius, true
}

func (g *Game) canFireAt(e, t *actor) bool {
	if !canTargetActor(e, t) {
		return false
	}
	d := pos(t).sub(pos(e)).len2()
	if e.Kind == "suppressor" && (e.still < suppressorSettleTicks || d < e.spec.MinRange*e.spec.MinRange) {
		return false
	}
	r := fireDistance(e, t, e.spec.Range)
	return d <= r*r && g.world.fireRay(g.world.cell(pos(e)), g.world.cell(pos(t)))
}

func fireDistance(e, t *actor, r float64) float64 {
	if e.Kind == "suppressor" {
		return r
	}
	return r + t.spec.Radius*.58
}

// Sharing vision does not imply consent to automatically divert workers
// onto a teammate's starting supply. Humans may still make an explicit
// mine order. Once the allied HQ is gone, these deposits are neutral again.
func (g *Game) alliedReserve(p *playerState, vein *actor) bool {
	return g.alliedReserveAt(p, pos(vein))
}

func (g *Game) alliedReserveAt(p *playerState, point vec) bool {
	for _, mate := range g.players {
		if mate.ID == p.ID || mate.Team != p.Team || mate.out {
			continue
		}
		if h := g.alive(mate.hq); h != nil && point.sub(pos(h)).len2() <= 10*10 {
			return true
		}
	}
	return false
}

func (g *Game) nearestOre(e *actor, seen bool) *actor {
	return g.nearestOreWhere(e, seen, nil)
}

func (g *Game) nearestOreWhere(e *actor, seen bool, accept func(*actor) bool) *actor {
	if g.irisRace(g.byPlayer[e.Owner]) && e.Kind == "worker" {
		return nil
	}
	var best *actor
	// Reach a scouted central deposit from either side of the home HQ.
	// This is an upper bound, not a way to discover ore through fog.
	bestScore := math.Inf(1)
	p := pos(e)
	for _, t := range g.actors {
		if t.Kind != "ore" || t.HP <= 0 || t.ID == e.blocked && g.tick < e.blockedUntil {
			continue
		}
		if seen && (!g.canSee(g.byPlayer[e.Owner], t) || g.alliedReserve(g.byPlayer[e.Owner], t)) {
			continue
		}
		if accept != nil && !accept(t) {
			continue
		}
		d := distance(pos(t), p)
		if d > 21 {
			continue
		}
		if seen {
			// A new worker can choose a second local patch. Keep the penalty
			// bounded: do not send it across the whole map just for load.
			others := 0
			for _, w := range g.actors {
				if w.HP > 0 && w.Owner == e.Owner && w != e && (w.ord.kind == "mine" || w.ord.kind == "mine-once") && w.ord.target == t.ID {
					others++
				}
			}
			d += min(8., float64(max(0, others-idealCrew+1))*5.)
		}
		if d < bestScore {
			best = t
			bestScore = d
		}
	}
	return best
}
func (g *Game) nearestDrop(e *actor) *actor {
	var best *actor
	distance2 := math.Inf(1)
	p := pos(e)
	for _, t := range g.actors {
		if t.Owner != e.Owner || t.Build < 1 || t.HP <= 0 || (t.Kind != "hq" && (g.standard || t.Kind != "depot")) || t.ID == e.blocked && g.tick < e.blockedUntil {
			continue
		}
		if d := pos(t).sub(p).len2(); d < distance2 {
			best = t
			distance2 = d
		}
	}
	return best
}
func (g *Game) resumeMining(e *actor) {
	if o := g.nearestAutomaticOre(e); o != nil {
		setOrder(e, "mine", vec{}, o.ID)
	} else if e.cargo > 0 {
		setOrder(e, "mine", vec{}, 0)
	}
}
func (g *Game) mineStep(e *actor) {
	p := g.byPlayer[e.Owner]
	if e.cargo > 0 {
		if e.returnTrip.enabled {
			g.teamDelivery(e, p)
			return
		}
		drop := g.nearestDrop(e)
		if drop == nil {
			return
		}
		if g.reach(e, drop, interactionRange(e, drop)) {
			g.creditCargo(e, p, drop.ID)
		} else if e.ord.failed >= maxPlanRetries {
			e.blocked, e.blockedUntil = drop.ID, g.tick+100
			e.ord.failed, e.ord.lastPlan = 0, 0
			e.ord.path = nil
			e.ord.at = 0
		}
		return
	}
	// A previously assigned vein can be far from the depot. Do not
	// divert merely because it was exhausted while no ally was watching.
	if i, ok := g.depositIndex[e.ord.target]; ok && !g.seesDeposit(p, i) {
		g.approachDeposit(e, i)
		if e.ord.failed >= maxPlanRetries {
			g.finishField(e, false)
		}
		return
	}
	t := g.alive(e.ord.target)
	if t == nil || t.ID == e.blocked && g.tick < e.blockedUntil {
		t = g.nearestAutomaticOre(e)
		if t == nil {
			setOrder(e, "", vec{}, 0)
			return
		}
		setOrder(e, "mine", vec{}, t.ID)
	}
	if g.reach(e, t, interactionRange(e, t)) {
		e.work++
		needed := mineTicks(int(t.miners[e.Owner]))
		if t.rich {
			needed -= workTicks - richWorkTicks
		}
		if e.work >= needed {
			n := min(t.HP, workerLoad)
			t.HP -= n
			e.cargo = n
			e.work = 0
			e.ord.path = nil
			e.ord.at = 0
			e.ord.lastPlan = 0
			e.ord.failed = 0
			g.beginTeamCargo(e, p)
		}
	} else {
		e.work = 0
		if e.ord.failed >= maxPlanRetries {
			e.blocked, e.blockedUntil = t.ID, g.tick+100
			e.ord.failed, e.ord.lastPlan = 0, 0
			e.ord.path = nil
			e.ord.at = 0
		}
	}
}
func (g *Game) idleFire(e *actor) bool {
	if e.Mod == "ridge" && e.Morph == 0 && e.cooldown == 0 {
		return g.ridgeAutoFire(e)
	}
	if e.cooldown > 0 {
		return g.bestEnemy(e, e.spec.Range) != nil
	}
	if target := g.bestEnemy(e, e.spec.Range); target != nil {
		g.fire(e, target)
		e.autoFocus, e.focusUntil = target.ID, g.tick+e.cooldown+Hz
		return true
	}
	return false
}
func (g *Game) bestEnemy(e *actor, r float64) *actor { return g.bestEnemyExcept(e, r, 0) }

func (g *Game) bestEnemyExcept(e *actor, r float64, ignore int) *actor {
	if e.Kind == "suppressor" && e.still < 12 {
		return nil
	}
	p := g.byPlayer[e.Owner]
	var best *actor
	priority := -math.MaxFloat64
	origin := pos(e)
	consider := func(t *actor) {
		if t.ID == ignore || t.HP <= 0 || t.Owner <= 0 || t.Kind == "relay" || !g.enemy(e, t) || !canTargetActor(e, t) {
			return
		}
		// Towers defend against troops; they are not free siege platforms.
		if e.Kind == "tower" && structureTarget(t) {
			return
		}
		d2 := pos(t).sub(origin).len2()
		limit := fireDistance(e, t, r)
		if d2 > limit*limit || d2 < e.spec.MinRange*e.spec.MinRange || !g.canSee(p, t) ||
			!g.world.fireRay(g.world.cell(origin), g.world.cell(pos(t))) {
			return
		}
		prio := -math.Sqrt(d2)
		if g.standard {
			if frontline(t) && d2 <= 25 {
				prio += 1.75
			}
			if g.canFireAt(e, t) {
				prio += r
			}
			if prio > priority {
				priority, best = prio, t
			}
			return
		}
		// Prefer finishing a contact over pivoting for a fractional distance gain.
		// Sight, range and ray checks above always take precedence.
		if r == e.spec.Range && e.spec.Speed > 0 && e.autoFocus == t.ID && g.tick <= e.focusUntil {
			prio += .55
		}
		if r > e.spec.Range && d2 <= (e.spec.Range+t.spec.Radius*.58)*(e.spec.Range+t.spec.Radius*.58) {
			prio += r
		}
		if e.Kind == "heavy" && structureTarget(t) {
			prio += 1.2
		}
		if e.Kind == "guard" && t.Kind == "scout" {
			prio += .9
		}
		if t.spec.Damage > 0 {
			prio += .7
		}
		if t.HP < t.MaxHP/4 {
			prio += .7
		}
		if prio > priority {
			priority = prio
			best = t
		}
	}
	g.neighbors(origin, r+.9, consider)
	if e.Kind != "tower" {
		for _, t := range g.solids {
			consider(t)
		}
	}
	return best
}

// attackInterval is the normal number of simulation ticks between shots.
func attackInterval(kind, mod string) int {
	switch kind {
	case "worker":
		return 13
	case "borer":
		return 10
	case "rocket":
		return 20
	case "star":
		return 12
	case "hq":
		return 14
	case "tower":
		if mod == "stinger" {
			return 24
		}
		if mod == "spike" {
			return 20
		}
		return 12
	case "guard":
		return 11
	case "heavy":
		return 17
	case "interceptor":
		return 9
	case "suppressor":
		return 13
	case "bulwark":
		return 11
	case "pulse":
		return 12
	case "scout":
		return 9
	}
	return 0
}

func (g *Game) fire(e, t *actor) {
	var line ridgeLine
	if e.Mod == "ridge" && e.Morph == 0 && canTargetActor(e, t) {
		// Explicit attack keeps the player’s primary target.
		line = g.ridgeLine(e, t, g.ridgeContacts(e))
	}
	g.fireWithLine(e, t, line)
}
func (g *Game) fireWithLine(e, t *actor, line ridgeLine) {
	if !canTargetActor(e, t) {
		return
	}
	e.lastShot = g.tick
	g.delayBuildingShield(e)
	if ticks := attackInterval(e.Kind, e.Mod); ticks > 0 {
		e.cooldown = ticks
	}
	d := float64(e.spec.Damage)
	if e.fury > g.tick {
		d *= 1.25
	}
	if e.Mod == "ridge" && e.Morph == 0 {
		for _, v := range line.hits[:line.n] {
			g.hits = append(g.hits, hit{source: e, target: v, damage: max(1, ridgeDamage-v.spec.Armor)})
		}
	}
	if e.Mod == "acid" || e.Kind == "rocket" {
		for _, v := range g.actors {
			if v != t && v.HP > 0 && (v.spec.Speed > 0 || broodBody(v)) && g.enemy(e, v) && distance(pos(v), pos(t)) < 1.6 && (!(airborne(v) || broodBody(v)) || g.canSee(g.byPlayer[e.Owner], v)) {
				damage := 8
				if broodBody(v) {
					damage = max(1, damage-v.spec.Armor)
				}
				g.hits = append(g.hits, hit{source: e, target: v, damage: damage})
			}
		}
	}
	slowUntil := 0
	switch e.Kind {
	case "borer":
		if structureTarget(t) {
			d *= 4
		}
	case "rocket":
		if distance(pos(e), pos(t)) < 2 {
			d *= .45
		}
	case "star":
		for _, u := range g.actors {
			if u.Owner == e.Owner && u.HP > 0 && u != e && (!g.standard || u.spec.Speed > 0 && u.Build >= 1) && u.Shield < u.spec.Shield && distance(pos(e), pos(u)) < 4 {
				u.Shield = min(u.spec.Shield, u.Shield+5)
				g.emitSupport("support-shield", e, u)
				break
			}
		}
	case "tower":
		if e.Mod == "spike" {
			d += float64(t.spec.Armor)
		}
		if t.Kind == "heavy" {
			d *= .60
		}
	case "guard":
		if t.Kind == "scout" || t.Kind == "interceptor" {
			d *= 1.35
		}
		if structureTarget(t) {
			d *= .47
		}
		if t.Kind == "heavy" {
			d *= .68
		}
	case "heavy":
		if structureTarget(t) {
			d *= 1.50
		}
		if t.Kind == "heavy" {
			d *= .80
		}
	case "interceptor":
		switch {
		case t.Kind == "worker" || t.Kind == "scout":
			d *= 1.22
		case t.Kind == "guard":
			d *= .72
		case structureTarget(t) || t.Kind == "heavy":
			d *= .38
		}
	case "suppressor":
		if structureTarget(t) {
			d *= .30
		}
	case "bulwark":
		if structureTarget(t) {
			d *= .37
		}
	case "pulse":
		if t.spec.Speed > 0 && t.spec.Pop == 1 {
			slowUntil = g.tick + Hz + 1
		}
		if structureTarget(t) || t.Kind == "heavy" {
			d *= .40
		}
	case "scout":
		if t.Kind == "worker" {
			d *= 1.35
		}
		if structureTarget(t) {
			d *= .43
		}
		if t.Kind == "heavy" {
			d *= .45
		}
	}
	if t.Kind == "bulwark" && t.still >= 8 && (t.ord.kind == "" || t.ord.kind == "hold") && (e.Kind == "scout" || e.Kind == "pulse") {
		d *= .73
	}
	victim := g.byPlayer[t.Owner]
	if t.Kind == "hq" {
		if victim.lastBaseThreat == 0 || g.tick-victim.lastBaseThreat >= 10*Hz {
			victim.lastBaseThreat = g.tick
			g.emit("alarm", "Штаб под огнём", pos(t), 0, t.ID, 1<<t.Owner)
		}
	} else if victim.lastThreat == 0 || g.tick-victim.lastThreat >= 8*Hz {
		victim.lastThreat = g.tick
		g.emit("attack", "Под огнём: "+t.spec.Name, pos(t), 0, t.ID, 1<<t.Owner)
	}
	// Every participant fires from this tick's pre-damage state. A scout
	// inserted earlier in the actor list doesn't win a simultaneous exchange
	// by pre-emptively suppressing the opponent's last shot.
	if e.Mod == "ridge" && e.Morph == 0 {
		g.emitRidgeShot(e, t, line)
	} else {
		g.emit("shot", "", pos(t), e.ID, t.ID, g.audienceAt(pos(t))|1<<t.Owner)
	}
	armor := float64(t.spec.Armor)
	if e.Mod == "stinger" && e.Morph == 0 {
		armor *= float64(100-stingerPierce) / 100
	}
	g.hits = append(g.hits, hit{source: e, target: t, damage: max(1, int(math.Round(d-armor))), slowUntil: slowUntil})
}

func (g *Game) applyHits() {
	var cover []coverHit
	if g.hasBastion {
		if g.standard {
			g.standardBastionHits()
		} else {
			cover = g.bastionHits()
		}
	}
	for _, h := range g.hits {
		t := h.target
		if t.HP <= 0 {
			continue
		}
		t.slowUntil = max(t.slowUntil, h.slowUntil)
		g.resolveDamage(h.source, t, h.damage)
	}
	for _, h := range cover {
		g.resolveDamage(h.source, h.shield, h.damage)
	}
	clear(g.hits)
	g.hits = g.hits[:0]
}

func (g *Game) resolveDamage(source, target *actor, damage int) {
	if target.HP <= 0 {
		return
	}
	if target.spec.Shield > 0 {
		if g.prismBuilding(target) {
			g.delayBuildingShield(target)
		} else {
			target.nextShield = g.tick + 5*Hz
		}
		blocked := min(target.Shield, damage)
		target.Shield -= blocked
		damage -= blocked
	}
	target.lastHit = g.tick
	target.HP -= damage
	if target.HP > 0 {
		return
	}
	if target.partner > 0 {
		target.HP = 0 // outcome of a simultaneous salvo is independent of overkill order
	}
	g.deaths = append(g.deaths, seenDeath{id: target.ID, audience: g.audienceAt(pos(target))})
	if g.enemy(source, target) {
		g.byPlayer[source.Owner].kills++
	}
	if g.objective != SkirmishObjective {
		g.fallen(target)
	}
	if target.spec.Salvage > 0 {
		g.byPlayer[target.Owner].refund(target.spec.Salvage)
	}
	if structureTarget(target) {
		g.grid.dirty = true
	}
	g.emit("loss", target.spec.Name+": потерян", pos(target), 0, 0, 1<<target.Owner)
}

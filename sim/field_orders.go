package sim

import (
	"fmt"
	"math"
)

const standardTailLimit = 10

// Paid plans reserve their owner’s build squares only, never physical
// movement occupancy, actors or sight.
// One plan may have many workers. Its cost is settled once, when a real
// foundation is created or the final unstarted reference is released.
type buildPlan struct {
	id, owner, cost int
	kind            string
	site            vec
	foundation      int
	failed, settled bool
	departing       map[int]vec
	departureAt     int
	kit             weltsKit
}

func (g *Game) martenWorking(e *actor) bool {
	if !g.standard || e.Kind != "worker" || g.byPlayer[e.Owner].Faction != "forge" || e.ord.kind != "build" {
		return false
	}
	b := g.alive(e.ord.target)
	return b != nil && b.Build < 1 && e.ord.buildEngaged
}
func finiteField(e *actor) bool {
	switch e.ord.kind {
	case "move":
		return e.ord.arrivalOre == 0
	case "assault", "attack", "build", "build-plan", "mine-once", "mine-site-once", "deliver", "dismantle":
		return true
	}
	return false
}
func fieldOrder(op string) bool {
	switch op {
	case "move", "assault", "attack", "force-fire", "build", "mine", "deliver", "hold", "patrol", "support", "dismantle":
		return true
	}
	return false
}
func (g *Game) appendField(e *actor, c Command) bool {
	return c.Append || g.martenWorking(e) && fieldOrder(c.Op)
}
func (g *Game) terminalBastionPlan(e *actor) bool {
	if e.Kind != "worker" || !isBastion(g.byPlayer[e.Owner]) {
		return false
	}
	if e.ord.kind == "build-plan" {
		return true
	}
	for _, q := range e.nextOrders {
		if q.op == "build-plan" {
			return true
		}
	}
	return false
}
func (g *Game) applyManual(e *actor, appendOrder bool, op string, goal vec, target int) {
	if !g.standard {
		applyManual(e, appendOrder, op, goal, target)
		return
	}
	// Ordinary new commands replace a finite order unless a started Marten
	// foundation already owns the worker. Stop is handled explicitly.
	if g.martenWorking(e) && fieldOrder(op) {
		appendOrder = true
	}
	if appendOrder && finiteField(e) {
		e.nextOrders = append(e.nextOrders, pendingOrder{op, goal, target})
		return
	}
	e.nextOrders = nil
	e.fieldFailures = 0
	e.returnTrip = cargoTrip{}
	setOrder(e, op, goal, target)
}
func (g *Game) finishField(e *actor, ok bool) {
	setOrder(e, "", vec{}, 0)
	if !g.standard {
		return
	}
	if ok {
		e.fieldFailures = 0
		return
	}
	e.fieldFailures++
	if e.fieldFailures >= 2 {
		e.nextOrders = nil
		g.emit("warning", "Два приказа подряд недоступны. Остальные отменены.", pos(e), e.ID, 0, 1<<e.Owner)
	} else {
		g.emit("warning", "Приказ недоступен. Перехожу к следующему.", pos(e), e.ID, 0, 1<<e.Owner)
	}
}
func (g *Game) releasePlan(p *buildPlan) {
	if p == nil || p.settled {
		return
	}
	p.settled = true
	if owner := g.byPlayer[p.owner]; owner != nil {
		owner.refund(p.cost)
	}
}
func (g *Game) sweepBuildPlans() {
	if len(g.buildPlans) == 0 {
		return
	}
	// Scanning actual live references avoids separate refund logic for
	// every death, Stop, replacement, undo and queue failure.
	used := make(map[int]bool, len(g.buildPlans))
	for _, e := range g.actors {
		if e.HP <= 0 || e.Kind != "worker" {
			continue
		}
		if e.ord.kind == "build-plan" {
			used[e.ord.target] = true
		}
		for _, q := range e.nextOrders {
			if q.op == "build-plan" {
				used[q.target] = true
			}
		}
	}
	for id, p := range g.buildPlans {
		// Stop/replacement/death discards the carried kit immediately,
		// even if a different group reference keeps the paid plan alive.
		if p.kit.courier != 0 && !g.weltsCarrierActive(p) {
			p.kit = weltsKit{}
		}
		if used[id] {
			continue
		}
		g.releasePlan(p)
		delete(g.buildPlans, id)
	}
}
func knownBuildGround(g *Game, p *playerState, q vec, r float64) bool {
	if q.x-r < 0 || q.y-r < 0 || q.x+r >= float64(g.world.width()) || q.y+r >= float64(g.world.width()) {
		return false
	}
	for y := int(q.y - r); y <= int(q.y+r); y++ {
		for x := int(q.x - r); x <= int(q.x+r); x++ {
			if cellCovered(q, r, x, y) && g.publicBuildGround(p, g.world.idx(x, y)) != '.' {
				return false
			}
		}
	}
	return true
}
func freeForBuild(a *actor, owner int) bool {
	return a.Owner == owner && a.spec.Speed > 0 && a.Build >= 1 && a.HP > 0 && a.cargo == 0 && a.ord.kind == "" && len(a.nextOrders) == 0 && a.cooldown == 0
}
func planHasActor(e *actor, id int) bool {
	if e.ord.kind == "build-plan" && e.ord.target == id {
		return true
	}
	for _, q := range e.nextOrders {
		if q.op == "build-plan" && q.target == id {
			return true
		}
	}
	return false
}
func (g *Game) pendingBuild(owner int, kind string) bool {
	for _, b := range g.buildPlans {
		if b.owner == owner && b.kind == kind && b.foundation == 0 && !b.failed && !b.settled {
			return true
		}
	}
	return false
}
func (g *Game) reserveBuild(p *playerState, selected []*actor, c Command, q vec) error {
	workers := make([]*actor, 0, len(selected))
	for _, u := range selected {
		if u.Kind == "worker" {
			workers = append(workers, u)
		}
	}
	if len(workers) == 0 {
		return fmt.Errorf("Для строительства нужен рабочий")
	}
	switch c.Kind {
	case "hq", "yard", "depot", "tower", "node", "lab":
	default:
		return fmt.Errorf("Такую постройку нельзя возвести")
	}
	q = g.world.center(g.world.cell(q))
	// Clicking the same unfinished own foundation adds genuine helpers but
	// never another debit. Repeated acknowledgements of a plan are idempotent.
	for _, b := range g.solids {
		if b.HP <= 0 || b.Owner != p.ID || b.Kind != c.Kind || b.Build >= 1 || g.world.cell(pos(b)) != g.world.cell(q) {
			continue
		}
		for _, u := range workers {
			if u.ord.kind == "build" && u.ord.target == b.ID {
				continue
			}
			g.applyManual(u, g.appendField(u, c), "build", q, b.ID)
		}
		return nil
	}
	for _, b := range g.buildPlans {
		if b.owner != p.ID || b.kind != c.Kind || b.site != q || !liveBuildPlan(b) {
			continue
		}
		for _, u := range workers {
			if !planHasActor(u, b.id) {
				g.applyManual(u, g.appendField(u, c), "build-plan", q, b.id)
			}
		}
		return nil
	}
	// Already paid/started shared plans above stay valid even if the
	// origin has since been lost. A direct fresh Assembler needs a ready
	// Brain; queued future steps recheck when they actually start.
	if g.weltsLargePlan(p, c.Kind) && c.Kind == "yard" && !c.Append {
		if _, ready := g.weltsSource(p, "yard", p.home, nil); !ready {
			return fmt.Errorf("Для Сборщика нужен готовый Мозг.")
		}
	}
	s := g.spec(p, c.Kind)
	if p.ore < s.Cost {
		return fmt.Errorf("Не хватает соли: нужно %d", s.Cost)
	}
	r := siteFootprintRadius(c.Kind, s.Radius)
	// Only remembered terrain and currently legitimate actors at command
	// time. Newly occupied fog cannot change this response.
	if g.forbiddenSlime(p, q, r, true) {
		return fmt.Errorf("На вражеском Зарастании нельзя возводить здания")
	}
	if !g.world.flatFoundation(q, r) {
		return fmt.Errorf("На склоне нельзя строить. Выберите ровную площадку.")
	}
	if !knownBuildGround(g, p, q, r) {
		return fmt.Errorf("Для строительства найдите свободную площадку")
	}
	if g.ownPlanConflict(p.ID, 0, q, r) || g.staticFootprintConflict(p, q, r, true, 0) {
		return fmt.Errorf("Площадка занята или перекрыта")
	}
	selectedIDs := map[int]bool{}
	for _, u := range workers {
		selectedIDs[u.ID] = true
	}
	for _, a := range g.actors {
		if a.HP <= 0 || airborne(a) || a.Kind == "relay" || !g.canSee(p, a) || distance(pos(a), q) >= r+a.spec.Radius {
			continue
		}
		if selectedIDs[a.ID] || freeForBuild(a, p.ID) {
			continue
		}
		return fmt.Errorf("Площадка занята или перекрыта")
	}
	for _, a := range g.stations {
		if distance(pos(a), q) < r+a.spec.Radius+.85 {
			return fmt.Errorf("Оставьте проход вокруг ретранслятора")
		}
	}
	if g.buildPlans == nil {
		g.buildPlans = make(map[int]*buildPlan)
	}
	g.nextBuildPlan++
	b := &buildPlan{id: g.nextBuildPlan, owner: p.ID, kind: c.Kind, cost: s.Cost, site: q}
	p.ore -= b.cost
	p.spent += b.cost
	g.buildPlans[b.id] = b
	for _, u := range workers {
		g.applyManual(u, g.appendField(u, c), "build-plan", q, b.id)
	}
	return nil
}

func (g *Game) buildApproach(u *actor, b *buildPlan, frame float64) bool {
	// The builder must stand OUTSIDE the physical foundation footprint.
	// It is explicitly ordered, so approach may move even if it carried
	// cargo previously. Do not displace any unrelated busy worker.
	delta := pos(u).sub(b.site)
	d := math.Sqrt(delta.len2())
	inner := frame + .18 + u.spec.Radius
	outer := interactionRange(u, &actor{spec: Spec{Radius: frame}})
	if d >= inner && d <= outer+.05 && g.world.clearRay(g.world.cell(pos(u)), g.world.cell(b.site)) {
		return true
	}
	if d < inner {
		if delta.len2() < 1e-8 {
			delta = vec{1, 0}
		}
		dir := math.Atan2(delta.y, delta.x)
		for _, a := range []float64{0, .45, -.45, .9, -.9, 1.57, -1.57, math.Pi} {
			q := b.site.add(vec{math.Cos(dir+a) * (outer - .1), math.Sin(dir+a) * (outer - .1)})
			if g.clearAt(q, u.spec.Radius, u.ID, false) {
				g.walk(u, q)
				return false
			}
		}
		u.ord.failed = maxPlanRetries
		return false
	}
	return g.fieldReachPoint(u, b.site, frame, outer)
}

// Finite field approaches choose stand points using the player's observed
// scene. When a completely known ring has no candidate, count a bounded
// retry rather than hanging a paid queue forever. Hidden static occupants
// are resolved only by ordinary motion and subsequent sight.
func (g *Game) fieldReachPoint(e *actor, q vec, radius, reach float64) bool {
	if distance(pos(e), q) <= reach && g.world.clearRay(g.world.cell(pos(e)), g.world.cell(q)) {
		return true
	}
	p := g.byPlayer[e.Owner]
	dir := pos(e).sub(q).unit()
	theta := math.Atan2(dir.y, dir.x)
	delta := max(radius+e.spec.Radius+.06, reach-.28)
	for _, angle := range []float64{0, .42, -.42, .85, -.85, 1.32, -1.32, 1.9, -1.9, 2.4, -2.4, math.Pi} {
		at := q.add(vec{math.Cos(theta + angle), math.Sin(theta + angle)}.scale(delta))
		if !g.knownFormationFit(p, at, e.spec.Radius, e.ID) {
			continue
		}
		g.walk(e, at)
		return distance(pos(e), q) <= reach && g.world.clearRay(g.world.cell(pos(e)), g.world.cell(q))
	}
	if e.ord.lastPlan == 0 || g.tick-e.ord.lastPlan >= pathReplanDelay {
		e.ord.lastPlan = g.tick
		e.ord.failed++
	}
	return false
}

func (g *Game) failBuild(b *buildPlan, u *actor, why string) {
	b.failed = true
	g.releasePlan(b)
	g.emit("warning", why, b.site, u.ID, 0, 1<<b.owner)
	g.finishField(u, false)
}
func (g *Game) stepBuildPlan(u *actor) {
	b := g.buildPlans[u.ord.target]
	if b == nil || b.failed {
		g.finishField(u, false)
		return
	}
	p := g.byPlayer[u.Owner]
	if b.foundation != 0 {
		h := g.alive(b.foundation)
		if h == nil {
			g.finishField(u, false)
			return
		}
		if h.Build >= 1 || p.Faction != "forge" {
			g.finishField(u, true)
			if len(u.nextOrders) == 0 {
				g.resumeMining(u)
			}
			return
		}
		setOrder(u, "build", b.site, h.ID)
		return
	}
	if !g.stepWeltsKit(p, u, b) {
		return
	}
	s := g.spec(p, b.kind)
	r := siteFootprintRadius(b.kind, s.Radius)
	if !g.buildApproach(u, b, s.Radius) {
		if u.ord.failed >= maxPlanRetries {
			g.finishField(u, false)
		}
		return
	}
	// No pre-arrival information from the physical scene. At the site
	// require the complete clearance envelope to be currently observed,
	// then run physical and occupancy checks.
	if !g.siteInSight(p, b.site, r) || !g.buildStampInSight(p, b.site, r) {
		// Movement uses the previous completed shared sight, so reaching the
		// stand this tick is not proof of incomplete exploration. Wait for
		// the next real view (including an allied scout); suppress no final
		// check and do not inspect the concealed occupancy while waiting.
		if g.publicTerrain != "" {
			if u.ord.buildInspectAt == 0 {
				u.ord.buildInspectAt = g.tick + 1
			}
			if g.tick+1-u.ord.buildInspectAt < 2*Hz {
				return
			}
		}
		g.failBuild(b, u, "Не удалось осмотреть площадку.")
		return
	}
	u.ord.buildInspectAt = 0
	if g.forbiddenSlime(p, b.site, r, false) {
		g.failBuild(b, u, "Площадку покрывает вражеское Зарастание.")
		return
	}
	if !g.world.flatFoundation(b.site, r) {
		g.failBuild(b, u, "На склоне нельзя строить.")
		return
	}
	if !g.world.buildTerrainFits(b.site, r) || g.openKnownApproaches(p, b.site, s.Radius) < 2 {
		g.failBuild(b, u, "Площадка перекрыта или нет подхода.")
		return
	}
	// The own private reservation cannot pre-empt another player's physical
	// arrival. Recheck actual static cell stamps only after approaching and
	// observing the full site. A competing player may have built first.
	if g.ownPlanConflict(p.ID, b.id, b.site, r) || g.staticFootprintConflict(p, b.site, r, false, 0) {
		g.failBuild(b, u, "Площадка занята другим объектом.")
		return
	}
	for _, a := range g.stations {
		if distance(pos(a), b.site) < r+a.spec.Radius+.85 {
			g.failBuild(b, u, "Площадка у станции занята.")
			return
		}
	}
	type departure struct {
		u      *actor
		target vec
	}
	var moves []departure
	waiting := false
	for _, a := range g.actors {
		if a.HP <= 0 || airborne(a) || a.Kind == "relay" || distance(pos(a), b.site) >= r+a.spec.Radius {
			continue
		}
		if a.ID == u.ID {
			return
		} // builder is still leaving the footprint
		if a.ord.kind == "build-plan" && a.ord.target == b.id {
			waiting = true
			continue
		}
		if q, ok := b.departing[a.ID]; ok {
			if a.ord.kind == "move" && a.ord.goal == q && g.tick-b.departureAt < 40 {
				waiting = true
				continue
			}
			g.failBuild(b, u, "Площадка снова занята.")
			return
		}
		if !freeForBuild(a, b.owner) {
			g.failBuild(b, u, "Площадка занята другим объектом.")
			return
		}
		found := false
		for k := 0; k < 16 && !found; k++ {
			angle := float64(k) * math.Pi / 8
			q := b.site.add(vec{math.Cos(angle) * (r + a.spec.Radius + .55), math.Sin(angle) * (r + a.spec.Radius + .55)})
			if !g.clearAt(q, a.spec.Radius, a.ID, true) || !g.directFit(a, q) {
				continue
			}
			clear := true
			for _, m := range moves {
				if distance(m.target, q) < m.u.spec.Radius+a.spec.Radius+.12 {
					clear = false
					break
				}
			}
			if !clear {
				continue
			}
			moves = append(moves, departure{a, q})
			found = true
		}
		if !found {
			g.failBuild(b, u, "Нет безопасного места для отхода.")
			return
		}
	}
	if len(moves) > 0 {
		if b.departing == nil {
			b.departing = make(map[int]vec)
			b.departureAt = g.tick
		}
		for _, m := range moves {
			b.departing[m.u.ID] = m.target
			setOrder(m.u, "move", m.target, 0)
		}
		waiting = true
	}
	if waiting {
		return
	}
	// All physical checks passed. This is the single point at which the
	// plan becomes a real building, consumes its already paid cost and may
	// spend an Ostov worker. Stable actor processing resolves equal ticks.
	h := g.createAt(b.owner, b.kind, b.site, false)
	h.paidFoundation = true
	h.paidBuildCost = b.cost
	h.started = true
	b.foundation = h.ID
	b.settled = true
	if isBastion(p) {
		h.consumedBuilder = true
		u.HP = 0
		u.ord = order{}
		u.nextOrders = nil
	} else if p.Faction == "forge" {
		setOrder(u, "build", b.site, h.ID)
		u.ord.buildEngaged = true
	} else {
		g.finishField(u, true)
		if len(u.nextOrders) == 0 {
			g.resumeMining(u)
		}
	}
}

func (g *Game) oneMineStep(e *actor) {
	if e.cargo > 0 {
		g.finishField(e, true)
		return
	}
	p := g.byPlayer[e.Owner]
	t := g.alive(e.ord.target)
	if !g.canSee(p, t) {
		at := g.world.cell(e.ord.goal)
		if at < 0 || g.teamSight[p.Team][at] == 2 {
			g.finishField(e, false)
			return
		}
		if g.walk(e, e.ord.goal) || e.ord.failed >= maxPlanRetries {
			g.finishField(e, false)
		}
		return
	}
	if t.Kind != "ore" {
		g.finishField(e, false)
		return
	}
	if !g.fieldReachPoint(e, pos(t), t.spec.Radius, interactionRange(e, t)) {
		e.work = 0
		if e.ord.failed >= maxPlanRetries {
			g.finishField(e, false)
		}
		return
	}
	e.work++
	needed := mineTicks(int(t.miners[e.Owner]))
	if t.rich {
		needed -= workTicks - richWorkTicks
	}
	if e.work >= needed {
		amount := min(workerLoad, t.HP)
		if amount <= 0 {
			g.finishField(e, false)
			return
		}
		t.HP -= amount
		e.cargo = amount
		g.finishField(e, true)
	}
}
func (g *Game) finiteDelivery(e *actor) {
	p := g.byPlayer[e.Owner]
	t := g.alive(e.ord.target)
	if e.cargo <= 0 || t == nil || t.Owner != p.ID || t.Kind != "hq" || t.Build < 1 {
		g.finishField(e, false)
		return
	}
	if g.fieldReachPoint(e, pos(t), t.spec.Radius, interactionRange(e, t)) {
		g.creditCargo(e, p, t.ID)
		g.finishField(e, true)
		return
	}
	if e.ord.failed >= maxPlanRetries {
		g.finishField(e, false)
	}
}

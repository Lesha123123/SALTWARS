package sim

import (
	"fmt"
	"math"
)

const maxPlannedOrders = 8

// All three are private, copied into the owner's View only.
type RallyPoint struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Target int     `json:"target,omitempty"`
}

type QueueOrder struct {
	ID       int     `json:"id"`
	Kind     string  `json:"kind"`
	Progress float64 `json:"progress"`
}

type PlannedOrder struct {
	Kind   string  `json:"kind,omitempty"`
	Op     string  `json:"op"`
	X      float64 `json:"x,omitempty"`
	Y      float64 `json:"y,omitempty"`
	Target int     `json:"target,omitempty"`
}

type pendingOrder struct {
	op     string
	goal   vec
	target int
}

type producerRally struct {
	enabled  bool
	goal     vec
	vein     int
	released int
}

// Choose the least estimated remaining factory work, not the shortest
// length; a nearly done heavy can be quicker than a fresh guard. Stable
// ties never depend on the caller's selection order.
func productionNext(ready []*actor) *actor {
	var next *actor
	wait := 0
	for _, b := range ready {
		if len(b.queue) >= hardQueue {
			continue
		}
		load := 0
		for i, q := range b.queue {
			if i == 0 {
				load += max(1, q.ticks-q.done)
			} else {
				load += q.ticks
			}
		}
		if next == nil || load < wait || load == wait && (len(b.queue) < len(next.queue) ||
			len(b.queue) == len(next.queue) && b.ID < next.ID) {
			next, wait = b, load
		}
	}
	return next
}

func (g *Game) enqueueProduction(p *playerState, selected []*actor, kind string, count int) error {
	if g.broodRace(p) {
		return g.enqueueBrood(p, selected, kind, count)
	}
	if count == 0 {
		count = 1
	}
	if count != 1 && count != 3 {
		return fmt.Errorf("Заказать можно одного юнита или серию из трёх")
	}
	var candidates [maxCap + 12]*actor
	n, free := 0, 0
	unfinished := false
	var blocked error
	for _, b := range selected {
		if !g.canTrain(p, b.Kind, kind) {
			if blocked == nil {
				blocked = g.gateReason(p, b.Kind, kind)
			}
			continue
		}
		if g.standard && b.dismantler != 0 {
			if blocked == nil {
				blocked = fmt.Errorf("Постройка разбирается")
			}
			continue
		}
		if b.Build < 1 || b.Moving || b.Morph > 0 {
			unfinished = true
			continue
		}
		candidates[n] = b
		n++
		free += max(0, hardQueue-len(b.queue))
	}
	switch {
	case n == 0 && unfinished:
		return fmt.Errorf("Сначала завершите строительство производящего здания")
	case n == 0 && blocked != nil:
		return blocked
	case n == 0:
		return fmt.Errorf("Выбранные здания не выпускают этот отряд.")
	case free < count && count == 1:
		return fmt.Errorf("Все подходящие очереди заполнены")
	case free < count:
		return fmt.Errorf("Для трёх заказов нужны три места в очередях. Свободно: %d.", free)
	}
	s := g.spec(p, kind)
	cost := s.Cost * count
	if p.ore < cost {
		if count == 3 {
			return fmt.Errorf("Для серии из 3 не хватает соли: нужно %d", cost)
		}
		return fmt.Errorf("Не хватает соли: нужно %d", cost)
	}
	pop, cap := g.used(p.ID)
	if pop+s.Pop*count > cap {
		if count == 3 {
			return fmt.Errorf("Для серии из 3 не хватает мест: нужно %d, свободно %d", s.Pop*count, max(0, cap-pop))
		}
		return fmt.Errorf("Не хватает мест в армии. Увеличьте её вместимость.")
	}

	// All resource and capacity checks precede any write. The hub holds the
	// same match lock for the whole loop. There are at least count free slots;
	// choose again after each append exactly as three ordinary train orders.
	p.ore -= cost
	p.spent += cost
	steps := max(1, int(s.Seconds*Hz+.5))
	for range count {
		next := productionNext(candidates[:n])
		p.nextProductionID++
		next.queue = append(next.queue, training{id: p.nextProductionID, kind: kind, cost: s.Cost, ticks: steps})
	}
	return nil
}

// An explicit cancellation names both the building and unchanging order
// ID. An item that completed or a destroyed factory does not cancel its
// neighbor by accident. Target zero keeps the old single-building UI route.
func (g *Game) cancelledWorkerSpot(p *playerState, b *actor) (vec, bool) {
	r := g.actorSpec(p, "worker").Radius
	centre := pos(b)
	if g.clearAt(centre, r, b.ID, true) {
		return centre, true
	}
	for k := 1; k <= 8; k++ {
		for j := 0; j < 20; j++ {
			a := float64(j)*2*math.Pi/20 + float64(k)*.33
			q := centre.add(vec{math.Cos(a), math.Sin(a)}.scale(float64(k) * .47))
			if g.clearAt(q, r, b.ID, true) {
				return q, true
			}
		}
	}
	return vec{}, false
}

func (g *Game) cancelProduction(p *playerState, b *actor, target int) error {
	if target == 0 && b.Build < 1 {
		var workerSpot vec
		if g.standard && b.consumedBuilder {
			// Reserve a physical safe return position before releasing any
			// resources. The dying foundation itself is excluded.
			var ok bool
			workerSpot, ok = g.cancelledWorkerSpot(p, b)
			if !ok {
				return fmt.Errorf("Освободите место для рабочего и повторите отмену")
			}
		}
		cost := b.spec.Cost
		if g.standard && b.paidFoundation {
			cost = b.paidBuildCost
		}
		p.refund((7*cost + 5) / 10)
		for _, u := range g.actors {
			if u.HP > 0 && u.Owner == p.ID && u.ord.kind == "build" && u.ord.target == b.ID {
				u.ord = order{}
				if len(u.nextOrders) == 0 {
					g.resumeMining(u)
				}
			}
		}
		b.HP = 0
		g.grid.dirty = true
		if g.standard && b.consumedBuilder {
			b.consumedBuilder = false
			u := g.createAt(p.ID, "worker", workerSpot, true)
			u.HP = max(1, u.MaxHP/5)
		}
		return nil
	}
	if g.broodRace(p) && (b.Kind == "hq" || b.Kind == cocoonKind) {
		return g.cancelPhysicalBrood(p, b, target)
	}
	index := -1
	if target == 0 && len(b.queue) > 0 {
		index = len(b.queue) - 1
	} else if target > 0 {
		for i, item := range b.queue {
			if item.id == target {
				index = i
				break
			}
		}
	}
	if index < 0 {
		return fmt.Errorf("Заказа уже нет в очереди. Проверьте список заказов.")
	}
	item := b.queue[index]
	if hull := g.alive(item.hullID); hull != nil {
		hull.HP = 0
	} // same job, same ordinary refund
	copy(b.queue[index:], b.queue[index+1:])
	b.queue[len(b.queue)-1] = training{}
	b.queue = b.queue[:len(b.queue)-1]
	refund := item.cost
	if item.done > 0 && !g.broodRace(p) {
		refund = refund * 3 / 4
	}
	p.refund(refund)
	return nil
}

func (g *Game) assignRally(p *playerState, selected []*actor, c Command, goal vec) error {
	next := producerRally{enabled: c.Kind != "clear", goal: goal}
	if c.Kind != "" && c.Kind != "clear" {
		return fmt.Errorf("Неизвестный тип точки сбора")
	}
	if next.enabled && c.Target != 0 {
		if g.irisRace(p) {
			return fmt.Errorf("Укажите точку сбора на земле: Ткачи не добывают соль")
		}
		t := g.alive(c.Target)
		if !g.canSee(p, t) || t.Kind != "ore" {
			return fmt.Errorf("Укажите видимую жилу для добычи с точки сбора")
		}
		next.goal, next.vein = pos(t), t.ID
	}
	count := 0
	for _, b := range selected {
		switch b.Kind {
		case "hq", "yard":
			b.rally = next
			count++
		}
	}
	if count == 0 {
		return fmt.Errorf("Выберите здание, которое выпускает юнитов.")
	}
	return nil
}

// Target removal under fog is not observed. Route to the previously issued
// public location; start extraction only after a worker actually sees the vein.
func (g *Game) initialProductionOrder(b, u *actor) {
	if b.rally.enabled {
		p := g.byPlayer[u.Owner]
		if u.Kind == "worker" && !g.irisRace(p) && b.rally.vein != 0 {
			t := g.alive(b.rally.vein)
			if g.canSee(p, t) && t.Kind == "ore" {
				setOrder(u, "mine", vec{}, t.ID)
				return
			}
			if i := g.world.cell(b.rally.goal); i >= 0 && g.teamSight[p.Team][i] == 2 {
				// The empty target is confirmed by current sight. A fallback
				// uses ordinary automatic mine rules, never allied reserves.
				if g.tryRallyFallback(u) {
					return
				}
			}
			setOrder(u, "move", b.rally.goal, 0)
			u.ord.arrivalOre = b.rally.vein
			return
		}
		goal := g.formationGoal(p, u, b.rally.goal, b.rally.released%9)
		b.rally.released++
		setOrder(u, "move", goal, 0)
		return
	}
	if u.Kind == "worker" {
		if o := g.nearestAutomaticOre(u); o != nil {
			setOrder(u, "mine", vec{}, o.ID)
		}
	}
}

func (g *Game) tryRallyFallback(e *actor) bool {
	if vein := g.nearestAutomaticOre(e); vein != nil {
		setOrder(e, "mine", vec{}, vein.ID)
		return true
	}
	return false
}

func (g *Game) reachedRallyOre(e *actor) bool {
	if g.irisRace(g.byPlayer[e.Owner]) || e.Kind != "worker" || e.ord.kind != "move" || e.ord.arrivalOre == 0 {
		return false
	}
	p := g.byPlayer[e.Owner]
	if t := g.alive(e.ord.arrivalOre); g.canSee(p, t) && t.Kind == "ore" && distance(pos(e), pos(t)) <= e.spec.Sight {
		setOrder(e, "mine", vec{}, t.ID)
		return true
	}
	if i := g.world.cell(e.ord.goal); i >= 0 && g.teamSight[p.Team][i] == 2 && distance(pos(e), e.ord.goal) <= e.spec.Sight {
		if g.tryRallyFallback(e) {
			return true
		}
		e.ord.arrivalOre = 0 // no revealed alternative: finish movement as ordered
	}
	return false
}

func applyManual(e *actor, appendOrder bool, op string, goal vec, target int) {
	// Shift adds a leg to a finite manual route. Mining and the automatic
	// approach to a flagged vein are one job, whether the vein is currently
	// visible or not. A manual route must not sit behind either indefinitely.
	finite := e.ord.kind == "move" && e.ord.arrivalOre == 0 ||
		e.ord.kind == "assault" || e.ord.kind == "attack" || e.ord.kind == "build"
	if appendOrder && finite {
		e.nextOrders = append(e.nextOrders, pendingOrder{op, goal, target})
		return
	}

	e.nextOrders = nil
	setOrder(e, op, goal, target)
}

// Called just before movement, so completing one move cannot consume ticks
// from the next move in the same step. A lost attack never follows unseen
// coordinates. Hold at the end of a queue has no hidden destination.
func (g *Game) advancePlanned(e *actor) {
	for e.ord.kind == "" && len(e.nextOrders) > 0 {
		next := e.nextOrders[0]
		if len(e.nextOrders) == 1 || next.op == "hold" {
			e.nextOrders = nil
		} else {
			e.nextOrders = e.nextOrders[1:]
		}
		if next.op == "attack" {
			if g.standard && next.target == 0 {
				g.finishField(e, false)
				continue
			}
			if t := g.alive(next.target); g.canSee(g.byPlayer[e.Owner], t) {
				if g.standard && !canTargetActor(e, t) {
					g.finishField(e, false)
					continue
				}
				next.goal = pos(t)
			} else if e.Kind == "suppressor" {
				if g.standard {
					g.finishField(e, false)
				}
				// Match loss of the same active focus: a stationary gun must
				// not inherit the ordinary last-seen ground pursuit. Continue
				// to the next real command, if any, without using concealed state.
				continue
			} else {
				setOrder(e, "assault", next.goal, 0)
				e.ord.suspect = true
				return
			}
		}
		setOrder(e, next.op, next.goal, next.target)
	}
}

func (g *Game) writeProductionView(p *playerState, e *actor, v *Entity) {
	if e.rally.enabled {
		v.Rally = &RallyPoint{X: wirePos(e.rally.goal.x), Y: wirePos(e.rally.goal.y)}
		if t := g.alive(e.rally.vein); g.canSee(p, t) {
			v.Rally.Target = t.ID
		}
	}
	if g.standard && e.ord.kind == "build-plan" {
		if b := g.buildPlans[e.ord.target]; b != nil && !b.failed && b.foundation == 0 {
			v.Plan = &PlannedOrder{Op: "build", Kind: b.kind, X: wirePos(b.site.x), Y: wirePos(b.site.y)}
			g.writeWeltsKitView(p, e, b, v)
		}
	}
	if len(e.nextOrders) > 0 {
		v.NextOrders = make([]PlannedOrder, 0, len(e.nextOrders))
		for _, n := range e.nextOrders {
			o := PlannedOrder{Op: n.op}
			if n.op != "hold" {
				o.X, o.Y = wirePos(n.goal.x), wirePos(n.goal.y)
			}
			if n.op == "build-plan" {
				b := g.buildPlans[n.target]
				if b == nil || b.failed {
					continue
				}
				o.Op = "build"
				if b.foundation == 0 {
					o.Kind = b.kind
				} else if g.canSee(p, g.alive(b.foundation)) {
					o.Target = b.foundation
				}
			} else if n.target != 0 && g.canSee(p, g.alive(n.target)) {
				o.Target = n.target
			}
			v.NextOrders = append(v.NextOrders, o)
		}
	}

	if len(e.queue) == 0 {
		return
	}
	v.Action = "train"
	if g.broodRace(p) {
		v.Action = "grow"
	}
	v.Queue = make([]string, len(e.queue))
	v.Orders = make([]QueueOrder, len(e.queue))
	for i, q := range e.queue {
		v.Queue[i] = q.kind
		v.Orders[i] = QueueOrder{ID: q.id, Kind: q.kind, Progress: wireProgress(min(1, float64(q.done)/float64(q.ticks)))}
	}
	v.Progress = v.Orders[0].Progress
}

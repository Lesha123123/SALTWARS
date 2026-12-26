package sim

import (
	"fmt"
	"math"
)

func (g *Game) Command(id int, c Command) error {
	if id < 1 || id > 8 || g.byPlayer[id] == nil {
		return fmt.Errorf("Игрок не найден")
	}
	if g.over {
		return fmt.Errorf("Матч завершён")
	}
	p := g.byPlayer[id]
	if g.standard {
		defer g.sweepBuildPlans()
		defer g.sweepDismantles()
	}
	if g.objective == SkirmishObjective {
		switch c.Op {
		case "move", "assault", "attack", "hold", "stop", "undo-step", "patrol":
		default:
			return fmt.Errorf("В Стычке доступны только приказы отряду")
		}
	}
	if p.out {
		return fmt.Errorf("Вы выбыли из матча")
	}
	if len(c.IDs) > g.supplyLimit()+12 {
		return fmt.Errorf("Слишком много объектов в приказе")
	}
	if c.Count != 0 && c.Op != "train" {
		return fmt.Errorf("Серия доступна только в производстве")
	}
	if c.Append {
		if g.standard {
			switch c.Op {
			case "move", "assault", "attack", "mine", "deliver", "build", "dismantle":
			default:
				return fmt.Errorf("Этот приказ нельзя добавлять в очередь")
			}
		} else {
			switch c.Op {
			case "move", "assault", "attack", "hold":
			default:
				return fmt.Errorf("Этот приказ не добавляется в маршрут. Отпустите Shift.")
			}
		}
	}
	if c.Op == "tech" {
		return g.tech(p, c.Kind, c.IDs...)
	}
	if c.Op == "resign" {
		g.eliminate(p)
		g.removeDead()
		g.reveal()
		g.decide()
		return nil
	}
	if c.Op == "ping-ack" {
		return g.acknowledgeMark(p, c)
	}
	q := vec{c.X, c.Y}
	switch c.Op {
	case "relocate", "move", "assault", "build", "ping", "rally", "patrol":
		if (c.Op != "rally" || c.Kind != "clear") && (math.IsNaN(q.x) || math.IsNaN(q.y) || g.world.cell(q) < 0 || !g.world.playableAt(q) || q.x < 1 || q.y < 1 || q.x >= float64(g.world.width())-1 || q.y >= float64(g.world.width())-1) {
			return fmt.Errorf("Выберите клетку на карте.")
		}
	}
	if c.Op == "ping" {
		var label string
		switch c.Kind {
		case "":
			label = "отметка"
		case "attack":
			label = "атакую здесь"
		case "defend":
			label = "защищаю здесь"
		case "help":
			label = "нужна помощь"
		default:
			return fmt.Errorf("Неизвестный вид сигнала")
		}
		if g.tick-p.lastPing < 18 {
			return fmt.Errorf("Подождите перед следующей отметкой")
		}
		p.lastPing = g.tick
		var m uint16
		for _, a := range g.players {
			if a.Team == p.Team {
				m |= 1 << a.ID
			}
		}
		g.sendMark(p, label, c.Kind, q, m)
		return nil
	}
	if len(c.IDs) == 0 {
		return fmt.Errorf("Сначала выберите свои объекты")
	}
	var selected [maxCap + 12]*actor
	n := 0
	for _, entityID := range c.IDs {
		e := g.alive(entityID)
		if !g.owns(p, e) {
			return fmt.Errorf("Выберите свой юнит или здание.")
		}
		dup := false
		for i := 0; i < n; i++ {
			if selected[i] == e {
				dup = true
				break
			}
		}
		if !dup {
			selected[n] = e
			n++
		}
	}
	sel := selected[:n]
	if g.standard {
		// Inspecting the hull is allowed, but until ready it follows only the
		// paid job. Ignore it in mixed selections, as for ineligible units.
		k := 0
		for _, e := range sel {
			if e.assemblyYard == 0 {
				sel[k] = e
				k++
			}
		}
		if k == 0 {
			return fmt.Errorf("Корпус ещё собирается. Заказ можно отменить в Сборщике")
		}
		sel = sel[:k]
	}
	if g.standard {
		for _, e := range sel {
			if e.spec.Speed <= 0 || !fieldOrder(c.Op) {
				continue
			}
			a := g.appendField(e, c)
			if !a {
				continue
			}
			if c.Op == "dismantle" && e.Kind != "worker" || c.Op == "build" && e.Kind != "worker" || c.Op == "mine" && e.Kind != "worker" || c.Op == "deliver" && e.Kind != "worker" || c.Op == "attack" && e.spec.Damage <= 0 {
				continue
			}
			if c.Op == "hold" || c.Op == "patrol" || c.Op == "support" || c.Op == "force-fire" {
				return fmt.Errorf("Приказ нельзя добавить во время стройки")
			}
			if e.ord.kind == "patrol" {
				return fmt.Errorf("Патруль повторяется. Задайте обычный приказ")
			}
			if g.terminalBastionPlan(e) {
				return fmt.Errorf("Стройка Остова завершает очередь")
			}
			if len(e.nextOrders) >= standardTailLimit {
				return fmt.Errorf("Очередь заполнена: до 10 следующих приказов")
			}
		}
	} else {
		if c.Append {
			for _, e := range sel {
				if e.spec.Speed <= 0 || (c.Op == "attack" && e.spec.Damage <= 0) {
					continue
				}
				if e.ord.kind == "patrol" {
					return fmt.Errorf("Патруль повторяется. Задайте новый приказ без Shift")
				}
				if len(e.nextOrders) >= maxPlannedOrders {
					return fmt.Errorf("Очередь движения заполнена: до %d приказов", maxPlannedOrders)
				}
				if len(e.nextOrders) > 0 && e.nextOrders[len(e.nextOrders)-1].op == "hold" {
					return fmt.Errorf("Удержание завершает очередь. Задайте новый приказ без Shift")
				}
			}
		}

	}

	switch c.Op {
	case "undo-step":
		if c.Target != 0 || c.Kind != "" || q != (vec{}) {
			return fmt.Errorf("Для отмены последнего шага цель не нужна")
		}
		// Selection above was validated atomically. Do not stop or rewrite
		// the active order if the tail has since become empty.
		for _, e := range sel {
			if e.spec.Speed <= 0 || len(e.nextOrders) == 0 {
				continue
			}
			last := len(e.nextOrders) - 1
			e.nextOrders[last] = pendingOrder{}
			e.nextOrders = e.nextOrders[:last]
		}
	case "patrol":
		return g.commandPatrol(p, sel, q)
	case "move", "assault":
		var slots [maxCap + 12]formationSlot
		n := 0
		for _, e := range sel {
			if e.spec.Speed <= 0 {
				continue
			}
			goal := g.formationGoal(p, e, q, n)
			if airborne(e) {
				g.applyManual(e, c.Append, "move", goal, 0)
				n++
				continue
			}
			goal = g.spaceFormationSlot(p, e, goal, slots[:n])
			slots[n] = formationSlot{goal, e.spec.Radius}
			op := c.Op
			if op == "assault" && g.standard {
				lead := g.leader(e, sel)
				if e.spec.Damage == 0 && lead == nil {
					lead = g.leader(e, g.actors)
				}
				if lead != nil && (e.spec.Damage == 0 || (!frontline(e) && frontline(lead) && e.Kind != "worker")) {
					g.applyManual(e, c.Append, op, goal, lead.ID)
					n++
					continue
				}
				if e.spec.Damage == 0 {
					if g.standard && c.Append {
						g.applyManual(e, true, "move", goal, 0)
					} else {
						g.applyManual(e, c.Append, "hold", vec{}, 0)
					}
					n++
					continue
				}
			}
			if e.spec.Damage == 0 && op == "assault" {
				op = "move"
			}
			g.applyManual(e, c.Append, op, goal, 0)
			n++
		}
		if n == 0 {
			return fmt.Errorf("Эти объекты не передвигаются")
		}
	case "attack", "force-fire":
		t := g.alive(c.Target)
		if !g.canSee(p, t) || t.Owner == 0 || t.Kind == "relay" || (c.Op == "force-fire" && (t.Owner != id || g.objective == SkirmishObjective || c.Append)) || (c.Op == "attack" && g.team(t.Owner) == p.Team) {
			return fmt.Errorf("Здесь нет видимой вражеской цели")
		}
		n := 0
		for _, e := range sel {
			if e == t || e.Build < 1 || !canTargetActor(e, t) {
				continue
			}
			if e.Kind == "tower" && g.canFireAt(e, t) && !c.Append {
				g.applyManual(e, false, "attack", pos(t), t.ID)
				n++
				continue
			}
			if e.spec.Speed <= 0 || e.spec.Damage <= 0 {
				continue
			}
			g.applyManual(e, c.Append, "attack", pos(t), t.ID)
			n++
		}
		if n > 0 && c.Op == "attack" && !c.Append && g.standard {
			for _, u := range sel {
				if u.spec.Damage == 0 && u.spec.Speed > 0 && !airborne(u) {
					if lead := g.leader(u, sel); lead != nil {
						g.applyManual(u, false, "assault", pos(t), lead.ID)
					}
				}
			}
		}
		if n == 0 {
			return fmt.Errorf("Выберите бойца или цель в пределах дальности вышки.")
		}
	case "dismantle":
		return g.commandDismantle(p, sel, c)
	case "support":
		return g.commandSupport(p, sel, c.Target)
	case "deliver":
		if g.irisRace(p) {
			return fmt.Errorf("Ткачи не перевозят соль. Её добывают Сифоны")
		}
		if g.standard {
			d := g.alive(c.Target)
			if d == nil || d.Owner != id || d.Kind != "hq" || d.Build < 1 {
				return fmt.Errorf("Выберите своё готовое главное здание")
			}
			sent := 0
			for _, e := range sel {
				if e.Kind != "worker" || e.cargo <= 0 && !g.appendField(e, c) {
					continue
				}
				g.applyManual(e, g.appendField(e, c), "deliver", pos(d), d.ID)
				sent++
			}
			if sent == 0 {
				return fmt.Errorf("У рабочих нет соли")
			}
			return nil
		}
		d := g.alive(c.Target)
		if d == nil || d.Owner != id || (d.Kind != "hq" && d.Kind != "depot") || d.Build < 1 {
			return fmt.Errorf("Выберите готовый штаб или склад")
		}
		sent := 0
		for _, e := range sel {
			if e.Kind != "worker" || e.cargo <= 0 {
				continue
			}
			target := 0
			if e.ord.kind == "mine" {
				target = e.ord.target
			}
			g.applyManual(e, false, "mine", vec{}, target)
			loadCargoReceiver(e, d)
			sent++
		}
		if sent == 0 {
			return fmt.Errorf("У рабочих нет соли")
		}
	case "mine":
		if g.irisRace(p) {
			return fmt.Errorf("У Ириса соль добывают Сифоны")
		}
		if g.standard {
			if c.Target == 0 && g.publicTerrain != "" {
				return g.commandMineSite(p, sel, c, q)
			}
			t := g.alive(c.Target)
			if !g.canSee(p, t) || t.Kind != "ore" {
				return fmt.Errorf("Укажите видимую жилу соли")
			}
			sent := 0
			for _, e := range sel {
				if e.Kind != "worker" {
					continue
				}
				appendOrder := g.appendField(e, c)
				op := "mine"
				goal := vec{}
				if appendOrder {
					op = "mine-once"
					goal = pos(t)
				}
				g.applyManual(e, appendOrder, op, goal, t.ID)
				e.blocked, e.blockedUntil = 0, 0
				sent++
			}
			if sent == 0 {
				return fmt.Errorf("Для добычи нужны рабочие")
			}
			return nil
		}
		t := g.alive(c.Target)
		if !g.canSee(p, t) || t.Kind != "ore" {
			return fmt.Errorf("Укажите видимую жилу соли")
		}
		n := 0
		for _, e := range sel {
			if e.Kind == "worker" {
				e.blocked, e.blockedUntil = 0, 0
				if e.ord.kind != "mine" || e.ord.target != t.ID || e.cargo > 0 {
					g.applyManual(e, false, "mine", vec{}, t.ID)
				} else {
					e.nextOrders = nil
					resetRoute(&e.ord)
				}
				n++
			}
		}
		if n == 0 {
			return fmt.Errorf("Для добычи нужны рабочие")
		}
	case "build":
		if g.standard {
			return g.reserveBuild(p, sel, c, q)
		}
		n := 0
		for _, e := range sel {
			if e.Kind == "worker" {
				n++
			}
		}
		if n == 0 {
			return fmt.Errorf("Для строительства нужен рабочий")
		}
		switch c.Kind {
		case "hq", "node", "lab", "yard", "depot", "tower":
		default:
			return fmt.Errorf("Такую постройку нельзя возвести")
		}
		q = g.world.center(g.world.cell(q))
		for _, b := range g.solids {
			if b.HP <= 0 || b.Owner != id || b.Kind != c.Kind || b.Build >= 1 || g.world.cell(pos(b)) != g.world.cell(q) {
				continue
			}
			for _, e := range sel {
				if e.Kind == "worker" {
					g.applyManual(e, false, "build", q, b.ID)
				}
			}
			return nil
		}
		spec := g.spec(p, c.Kind)
		if p.ore < spec.Cost {
			return fmt.Errorf("Не хватает соли: нужно %d", spec.Cost)
		}
		r := spec.Radius + .18
		if !g.siteInSight(p, q, r) {
			return fmt.Errorf("Для строительства осмотрите всю площадку")
		}
		if !g.clearAt(q, r, 0, true) {
			return fmt.Errorf("Площадка занята или перекрыта")
		}
		for _, e := range g.actors {
			if e.Kind == "relay" && distance(pos(e), q) < e.spec.Radius+r+.85 {
				return fmt.Errorf("Оставьте проход вокруг ретранслятора")
			}
		}
		// A defender can place walls, but not a building across a one-tile passage
		// without enough open room for a guard to approach the foundations.
		if g.openKnownApproaches(p, q, spec.Radius) < 2 {
			return fmt.Errorf("Оставьте свободный проход к постройке")
		}
		p.ore -= spec.Cost
		p.spent += spec.Cost
		b := g.createAt(id, c.Kind, q, false)
		for _, e := range sel {
			if e.Kind == "worker" {
				g.applyManual(e, false, "build", q, b.ID)
			}
		}
	case "special", "relocate":
		return g.specialize(p, sel, c, q)
	case "train":
		if c.Kind == siphonKind {
			return g.orderSiphon(p, sel, c.Target, c.Count)
		}
		return g.enqueueProduction(p, sel, c.Kind, c.Count)
	case "rally":
		return g.assignRally(p, sel, c, q)
	case "hold":
		n := 0
		for _, e := range sel {
			if e.spec.Speed > 0 {
				g.applyManual(e, c.Append, "hold", vec{}, 0)
				n++
			}
		}
		if n == 0 {
			return fmt.Errorf("Чтобы удерживать позицию, выберите подвижный юнит.")
		}
	case "stop":
		n := 0
		for _, e := range sel {
			if e.spec.Speed > 0 || e.Kind == "tower" {
				if g.martenWorking(e) {
					e.nextOrders = nil
					e.fieldFailures = 0
				} else {
					g.applyManual(e, false, "", vec{}, 0)
				}
				n++
			}
		}
		if n == 0 {
			return fmt.Errorf("Чтобы остановиться, выберите подвижный юнит.")
		}
	case "cancel":
		if len(sel) != 1 {
			return fmt.Errorf("Для отмены выберите одно здание")
		}
		if c.Kind == "morph" {
			return g.cancelBroodMorph(p, sel[0], c.Target)
		}
		if c.Kind != "" {
			return fmt.Errorf("Неизвестная отмена")
		}
		return g.cancelProduction(p, sel[0], c.Target)
	default:
		return fmt.Errorf("Неизвестный приказ")
	}
	return nil
}
func (p *playerState) refund(n int) {
	p.ore += n
	p.refunded += n
}

func setOrder(e *actor, kind string, p vec, target int) {
	e.autoFocus, e.focusUntil = 0, 0
	e.ord = order{kind: kind, goal: p, target: target}
	if e.Kind == "suppressor" && (kind == "move" || kind == "assault") {
		e.still = 0
	}
	e.work = 0
}

// A blind spot just outside the foundation can still contain the centre of
// a colliding object. Check the complete clearance zone before occupancy.
// Structures sit on tile centres; ore and moving units can be off-centre.
func (g *Game) siteInSight(p *playerState, q vec, r float64) bool {
	anchored := r + baseSpecs["hq"].Radius
	free := r + baseSpecs["ore"].Radius
	for y := max(0, int(q.y-anchored)); y <= min(g.world.width()-1, int(q.y+anchored)); y++ {
		for x := max(0, int(q.x-anchored)); x <= min(g.world.width()-1, int(q.x+anchored)); x++ {
			i := g.world.idx(x, y)
			if g.teamSight[p.Team][i] == 2 {
				continue
			}
			d := q.sub(g.world.center(i))
			if d.len2() < anchored*anchored {
				return false
			}
			d.x = max(0., math.Abs(d.x)-.5)
			d.y = max(0., math.Abs(d.y)-.5)
			if d.len2() < free*free {
				return false
			}
		}
	}
	return true
}
func (g *Game) openKnownApproaches(player *playerState, p vec, r float64) int {
	n := 0
	for k := 0; k < 8; k++ {
		a := float64(k) * math.Pi / 4
		q := p.add(vec{math.Cos(a) * (r + .65), math.Sin(a) * (r + .65)})
		if g.siteInSight(player, q, .36) && g.clearAt(q, .36, 0, false) {
			n++
			if n == 2 {
				break
			}
		}
	}
	return n
}
func (g *Game) formationGoal(p *playerState, e *actor, q vec, k int) vec {
	// A compact golden-angle formation cannot assign the whole group to one
	// point. The requested spot stays the centre, even for a big group.
	s := q
	var heading vec
	if k > 0 {
		heading = g.formationHeading(p)
		r := .81 * math.Sqrt(float64(k))
		a := float64(k) * 2.39996323
		s = s.add(rotateFormation(vec{math.Cos(a) * r, math.Sin(a) * r}, heading))
	}
	s.x = max(1.5, min(float64(g.world.width())-1.5, s.x))
	s.y = max(1.5, min(float64(g.world.width())-1.5, s.y))
	if r := g.world.playableRect; r != [4]int{} {
		s.x = max(float64(r[0])+.5, min(float64(r[2])-.5, s.x))
		s.y = max(float64(r[1])+.5, min(float64(r[3])-.5, s.y))
	}
	if airborne(e) {
		return s
	}
	if i := g.world.cell(s); i >= 0 && g.teamSight[p.Team][i] == 2 && !g.knownFormationFit(p, s, e.spec.Radius, e.ID) {
		if k == 0 {
			heading = g.formationHeading(p)
		}
		for j := 1; j <= 4; j++ {
			for dir := 0; dir < 12; dir++ {
				a := float64(dir)*math.Pi/6 + float64(k)*.71
				offset := vec{math.Cos(a) * float64(j) * .42, math.Sin(a) * float64(j) * .42}
				z := s.add(rotateFormation(offset, heading))
				if i := g.world.cell(z); i >= 0 && g.teamSight[p.Team][i] == 2 && g.knownFormationFit(p, z, e.spec.Radius, e.ID) {
					return z
				}
			}
		}
	}
	return s
}

type formationSlot struct {
	point  vec
	radius float64
}

// Only reserve positions commanded in this group selection. Do not select
// different slots just because a concealed enemy happens to stand there.
func (g *Game) spaceFormationSlot(p *playerState, e *actor, q vec, placed []formationSlot) vec {
	clearSlot := func(at vec) bool {
		for _, used := range placed {
			gap := e.spec.Radius + used.radius + .13
			if at.sub(used.point).len2() < gap*gap {
				return false
			}
		}
		return true
	}
	if clearSlot(q) {
		return q
	}
	heading := g.formationHeading(p)
	for _, r := range [...]float64{.34, .68, 1.02, 1.36, 1.70} {
		for k := range 12 {
			a := float64(k) * math.Pi / 6
			dest := q.add(rotateFormation(vec{r * math.Cos(a), r * math.Sin(a)}, heading))
			if clearSlot(dest) && g.knownFormationFit(p, dest, e.spec.Radius, e.ID) {
				return dest
			}
		}
	}
	return q
}

// Orders expose their intended goal before any motion. Picking that goal
// may use what the seat can see or remembers, not the physical scene used
// later by movement and collisions.
func (g *Game) knownFormationFit(p *playerState, q vec, r float64, ignore int) bool {
	if g.world.cell(q) < 0 || q.x-r < 0 || q.y-r < 0 || q.x+r >= float64(g.world.width()) || q.y+r >= float64(g.world.width()) {
		return false
	}
	if g.world.contact != nil {
		if !g.world.contactFits(q, r, func(i int) bool { return g.terrainKnown(p, i) == '#' }) || !g.world.gateFits(q, r, g.knownGateClosed(p)) {
			return false
		}
	} else {
		for y := int(q.y - r); y <= int(q.y+r); y++ {
			for x := int(q.x - r); x <= int(q.x+r); x++ {
				i := g.world.idx(x, y)
				if g.terrainKnown(p, i) != '#' {
					continue
				}
				edge := vec{max(float64(x), min(float64(x+1), q.x)), max(float64(y), min(float64(y+1), q.y))}
				if q.sub(edge).len2() < r*r {
					return false
				}
			}
		}
	}
	for _, solid := range g.solids {
		if solid.HP <= 0 || solid.ID == ignore || solid.Kind == "relay" || solid.spec.Speed > 0 {
			continue
		}
		dr := r + solid.spec.Radius
		if pos(solid).sub(q).len2() < dr*dr && g.canSee(p, solid) {
			return false
		}
	}
	return true
}

// Use the original north heading as a reference and turn with the home
// sector. Motion, command direction and unrevealed map state cannot turn it.
func (g *Game) formationHeading(p *playerState) vec {
	middle := g.world.middle()
	v := vec{middle.y - p.home.y, p.home.x - middle.x}
	if v == (vec{}) {
		return vec{1, 0}
	}
	return v.unit()
}

func rotateFormation(offset, heading vec) vec {
	return vec{
		offset.x*heading.x - offset.y*heading.y,
		offset.x*heading.y + offset.y*heading.x,
	}
}

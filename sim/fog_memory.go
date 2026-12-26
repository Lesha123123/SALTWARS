package sim

import (
	"fmt"
	"sort"
)

// Public static ground is only a fallback for an unobserved placement. Do
// not initialize personal terrain memory, vision, target or path certainty.
func (g *Game) publicBuildGround(p *playerState, i int) byte {
	k := g.terrainKnown(p, i)
	if k == '?' && i >= 0 && i < len(g.publicTerrain) {
		return g.publicTerrain[i]
	}
	return k
}

func (g *Game) seesDeposit(p *playerState, i int) bool {
	if i < 0 || i >= len(g.deposits) {
		return false
	}
	q := g.deposits[i]
	cell := g.world.cell(vec{q.X, q.Y})
	return cell >= 0 && g.teamSight[p.Team][cell] == 2
}

// Bind authored Standard deposits once after map-specific creation routines.
// Old and new maps can provide positions independently of addDeposit; no
// future hidden event changes these associations. Exact exported coordinates
// are the identity used by public mining intentions.
func (g *Game) bindPublicDeposits() {
	byPoint := make(map[vec]int, len(g.deposits))
	for _, a := range g.solids {
		if a.Kind == "ore" {
			byPoint[vec{wirePos(a.X), wirePos(a.Y)}] = a.ID
		}
	}
	g.depositActors = make([]int, len(g.deposits))
	g.depositIndex = make(map[int]int, len(g.deposits))
	g.depositPoints = make(map[vec]int, len(g.deposits))
	for i, d := range g.deposits {
		g.depositPoints[vec{d.X, d.Y}] = i
		if id := byPoint[vec{d.X, d.Y}]; id != 0 {
			g.depositActors[i] = id
			g.depositIndex[id] = i
		}
	}
}

// Called once per completed reveal. An unobserved death/depletion/upgrade
// cannot change memory. Coordinates and index of the original deposits are
// independent of actors and their live state.
func (g *Game) rememberFogObjects() {
	if g.publicTerrain == "" {
		return
	}
	for _, p := range g.players {
		if len(p.oreMemory) != len(g.deposits) {
			old := p.oreMemory
			p.oreMemory = make([]int, len(g.deposits))
			for i := range p.oreMemory {
				p.oreMemory[i] = -1
			}
			copy(p.oreMemory, old)
		}
		for i, id := range g.depositActors {
			if !g.seesDeposit(p, i) {
				continue
			}
			n := 0
			if e := g.alive(id); e != nil {
				n = e.HP
			}
			p.oreMemory[i] = n
		}
		for id, m := range p.enemyMemory {
			i := g.world.cell(vec{m.X, m.Y})
			if i >= 0 && (g.teamSight[p.Team][i] == 2 || g.canSee(p, g.alive(id))) {
				delete(p.enemyMemory, id)
			}
		}
	}
}

func (g *Game) hiddenBuildingMemory(p *playerState) []RememberedBuilding {
	var out []RememberedBuilding
	for id, m := range p.enemyMemory {
		i := g.world.cell(vec{m.X, m.Y})
		// Also omit buildings whose legitimate public exposure from HQ loss
		// already puts the actual body in the personal entity list.
		if i >= 0 && g.teamSight[p.Team][i] != 2 && !g.canSee(p, g.alive(id)) {
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.X != b.X {
			return a.X < b.X
		}
		if a.Y != b.Y {
			return a.Y < b.Y
		}
		if a.Owner != b.Owner {
			return a.Owner < b.Owner
		}
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		return a.Mod < b.Mod
	})
	return out
}

func (g *Game) eachHiddenPublicOre(p *playerState, visit func(vec)) {
	if g.publicTerrain == "" {
		return
	}
	for i, d := range g.deposits {
		if g.seesDeposit(p, i) || i < len(p.oreMemory) && p.oreMemory[i] == 0 {
			continue
		}
		visit(vec{d.X, d.Y})
	}
}
func (g *Game) knownOreFootprint(p *playerState, q vec, r float64) bool {
	found := false
	g.eachHiddenPublicOre(p, func(at vec) {
		if footprintsOverlap(q, r, at, baseSpecs["ore"].Radius) {
			found = true
		}
	})
	return found
}

func (g *Game) publicDepositAt(q vec) (int, bool) {
	if i, ok := g.depositPoints[q]; ok {
		return i, true
	}
	for i, d := range g.deposits {
		if q.sub(vec{d.X, d.Y}).len2() < .02*.02 {
			return i, true
		}
	}
	return 0, false
}
func (g *Game) commandMineSite(p *playerState, sel []*actor, c Command, q vec) error {
	i, ok := g.publicDepositAt(q)
	if !ok || i >= len(g.depositActors) {
		return fmt.Errorf("Укажите отмеченную жилу соли")
	}
	d := g.deposits[i]
	goal := vec{d.X, d.Y}
	// Only look up an actual ore actor when within completed team vision.
	// Same accepted order for unknown live/depleted ore under fog.
	var target *actor
	if i < len(p.oreMemory) && p.oreMemory[i] == 0 {
		return fmt.Errorf("Жила исчерпана по последней разведке")
	}
	if g.seesDeposit(p, i) {
		target = g.alive(g.depositActors[i])
		if target == nil {
			return fmt.Errorf("Жила исчерпана")
		}
	}
	sent := 0
	for _, e := range sel {
		if e.Kind != "worker" {
			continue
		}
		appendOrder := g.appendField(e, c)
		op := "mine-site"
		if appendOrder {
			op = "mine-site-once"
		}
		id := 0
		if target != nil {
			op = "mine"
			if appendOrder {
				op = "mine-once"
			}
			id = target.ID
		}
		g.applyManual(e, appendOrder, op, goal, id)
		e.blocked, e.blockedUntil = 0, 0
		sent++
	}
	if sent == 0 {
		return fmt.Errorf("Для добычи нужны рабочие")
	}
	return nil
}
func (g *Game) approachDeposit(e *actor, i int) {
	d := g.deposits[i]
	at := vec{d.X, d.Y}
	spec := baseSpecs["ore"]
	g.fieldReachPoint(e, at, spec.Radius, interactionRange(e, &actor{spec: spec}))
}
func (g *Game) stepMineSite(e *actor) {
	p := g.byPlayer[e.Owner]
	once := e.ord.kind == "mine-site-once"
	if once && e.cargo > 0 {
		g.finishField(e, true)
		return
	}
	if e.cargo > 0 {
		// Preserve normal delivery before the new repeating mining trip.
		g.mineStep(e)
		return
	}
	i, ok := g.publicDepositAt(e.ord.goal)
	if !ok || i >= len(g.depositActors) {
		g.finishField(e, false)
		return
	}
	if g.seesDeposit(p, i) {
		target := g.alive(g.depositActors[i])
		if target == nil {
			g.finishField(e, false)
			return
		}
		op := "mine"
		if once {
			op = "mine-once"
		}
		setOrder(e, op, pos(target), target.ID)
		return
	}
	g.approachDeposit(e, i)
	if e.ord.failed >= maxPlanRetries {
		g.finishField(e, false)
	}
}

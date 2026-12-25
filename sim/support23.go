package sim

import "errors"

const repairReach = 2.5

func (g *Game) validSupportTarget(p *playerState, target *actor) bool {
	return p != nil && g.owns(p, target) && target.HP > 0 && target.Build >= 1 && target.Kind != "repairer"
}

// Explicit follow/repair intentionally uses owned objects only. Even in
// team games it must not divert one player's stock to another player's units.
func (g *Game) commandSupport(p *playerState, selected []*actor, id int) error {
	target := g.alive(id)
	if !g.validSupportTarget(p, target) {
		return errors.New("Выберите своё готовое здание или свой готовый юнит, кроме Сварщика.")
	}
	n := 0
	for _, e := range selected {
		if !g.owns(p, e) || e.HP <= 0 || e.Kind != "repairer" || e.Build < 1 {
			continue
		}
		g.applyManual(e, false, "support", pos(target), target.ID)
		n++
	}
	if n == 0 {
		return errors.New("Для сопровождения выберите Сварщика.")
	}
	return nil
}

func (g *Game) stepSupport(e *actor) {
	target := g.alive(e.ord.target)
	if e.Kind != "repairer" || !g.validSupportTarget(g.byPlayer[e.Owner], target) {
		setOrder(e, "", vec{}, 0)
		return
	}
	before := pos(e)
	reached := g.reach(e, target, max(1.75, interactionRange(e, target)))
	// As before, repair spends ore only at a stopped position. An escort can
	// follow a unit on the move but repairs only on a tick when it has stopped.
	e.marching = pos(e).sub(before).len2() > 1e-8
	if !reached && e.ord.failed >= maxPlanRetries {
		setOrder(e, "", vec{}, 0)
	}
}

func (g *Game) assignedRepair(e *actor, p *playerState) *actor {
	t := g.alive(e.ord.target)
	if g.validSupportTarget(p, t) && t.HP < t.MaxHP &&
		pos(e).sub(pos(t)).len2() < repairReach*repairReach &&
		g.world.clearRay(g.world.cell(pos(e)), g.world.cell(pos(t))) {
		return t
	}
	return nil
}

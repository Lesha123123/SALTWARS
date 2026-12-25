package sim

import "fmt"

const martenDismantleTicks = 12 * Hz
const martenDismantlePercent = 40

// Dismantle is finite physical work by one owned Marten builder. The
// accounting belongs to the building so Stop, replacement, death and resume
// never duplicate previously credited salt. No new salvage-cargo mechanic.
func (g *Game) dismantleReason(p *playerState, b, u *actor) error {
	if !g.standard || p == nil || p.Faction != "forge" || u == nil || u.Owner != p.ID || u.Kind != "worker" {
		return fmt.Errorf("Для разбора нужен один свой Клепальщик")
	}
	if b == nil || b.Owner != p.ID || !standardSite(b.Kind) || b.Build < 1 || b.Moving || b.Morph > 0 {
		return fmt.Errorf("Выберите свою готовую постройку")
	}
	if !b.paidFoundation || b.paidBuildCost <= 0 {
		return fmt.Errorf("Стартовую бесплатную постройку разобрать нельзя")
	}
	if len(b.queue) > 0 || p.research.source == b.ID {
		return fmt.Errorf("Сначала завершите или отмените текущие заказы")
	}
	if b.dismantler != 0 && b.dismantler != u.ID {
		return fmt.Errorf("Эту постройку уже разбирают")
	}
	if b.Kind == "hq" {
		another := false
		for _, e := range g.solids {
			if e != b && e.Owner == p.ID && e.HP > 0 && e.Kind == "hq" && e.Build >= 1 && e.dismantler == 0 {
				another = true
				break
			}
		}
		if !another {
			return fmt.Errorf("Последний готовый Завод разобрать нельзя")
		}
	}
	return nil
}
func (g *Game) commandDismantle(p *playerState, sel []*actor, c Command) error {
	if len(sel) != 1 || c.Target <= 0 || c.Kind != "" || c.X != 0 || c.Y != 0 {
		return fmt.Errorf("Выберите одного Клепальщика и свою постройку")
	}
	u, b := sel[0], g.alive(c.Target)
	if err := g.dismantleReason(p, b, u); err != nil {
		return err
	}
	if u.ord.kind == "dismantle" && u.ord.target == b.ID {
		return nil
	}
	if g.appendField(u, c) {
		for _, q := range u.nextOrders {
			if q.op == "dismantle" && q.target == b.ID {
				return nil
			}
		}
	}
	g.applyManual(u, g.appendField(u, c), "dismantle", pos(b), b.ID)
	return nil
}
func (g *Game) sweepDismantles() {
	for id, worker := range g.dismantles {
		b, u := g.alive(id), g.alive(worker)
		if b != nil && u != nil && u.ord.kind == "dismantle" && u.ord.target == id {
			continue
		}
		if b != nil {
			b.dismantler = 0
		}
		delete(g.dismantles, id)
	}
}
func (g *Game) stepDismantle(u *actor) {
	p := g.byPlayer[u.Owner]
	b := g.alive(u.ord.target)
	if err := g.dismantleReason(p, b, u); err != nil {
		g.emit("warning", err.Error(), pos(u), u.ID, 0, 1<<u.Owner)
		g.finishField(u, false)
		g.sweepDismantles()
		return
	}
	if !g.fieldReachPoint(u, pos(b), b.spec.Radius, interactionRange(u, b)) {
		if u.ord.failed >= maxPlanRetries {
			g.finishField(u, false)
			g.sweepDismantles()
		}
		return
	}
	if b.dismantler == 0 {
		b.dismantler = u.ID
		if g.dismantles == nil {
			g.dismantles = map[int]int{}
		}
		g.dismantles[b.ID] = u.ID
		g.emit("warning", "Начат разбор постройки.", pos(b), u.ID, 0, 1<<p.ID)
	}
	// Integer cumulative accounting, based on actually paid construction cost.
	b.dismantleWork = min(martenDismantleTicks, b.dismantleWork+1)
	earned := b.paidBuildCost * martenDismantlePercent * b.dismantleWork / (100 * martenDismantleTicks)
	if earned > b.dismantlePaid {
		p.refund(earned - b.dismantlePaid)
		b.dismantlePaid = earned
	}
	if b.dismantleWork == martenDismantleTicks {
		b.HP = 0
		b.dismantler = 0
		delete(g.dismantles, b.ID)
		g.grid.dirty = true
		g.emit("built", fmt.Sprintf("%s: разобрано, возвращено %d соли.", b.spec.Name, b.dismantlePaid), pos(b), u.ID, 0, 1<<p.ID)
		g.finishField(u, true)
	}
}

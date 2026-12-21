package sim

import (
	"cmp"
	"math"
	"slices"
)

// BastionFaction is explicit in the human lobby. Adding it to the catalog
// does not add it to the legacy automatic bot assignment.
const BastionFaction = "bastion"

const (
	bastionPair   = "bastion_pair"
	bastionShield = "shield"
	coverDistance = 2.4
)

func isBastion(p *playerState) bool { return p != nil && p.Faction == BastionFaction }

func bastionShieldSpec() Spec {
	return chassisSpec(BastionFaction, bastionShield, Spec{
		Name: "Щитовик", Desc: "Без оружия. Рядом принимает до трети урона Богомола из своего звена. Сам не захватывает ретрансляторы.",
		Cost: 60, Seconds: 10, Pop: 1, Radius: .37, Sight: 5, HP: 125, Speed: 2.35,
	})
}

func bastionPairSpec() Spec {
	guard, shield := baseSpecs["guard"], bastionShieldSpec()
	return Spec{Name: "Звено", Desc: "Один заказ: Богомол и Скарабей. Двигайте их вместе по земле. Скарабей принимает до трети урона Богомола рядом и без преграды.",
		Cost: guard.Cost + shield.Cost, Seconds: guard.Seconds + shield.Seconds, Pop: guard.Pop + shield.Pop}
}

func (g *Game) coverInReach(a, b *actor) bool {
	x, y := pos(a), pos(b)
	return x.sub(y).len2() <= coverDistance*coverDistance &&
		g.world.clearRay(g.world.cell(x), g.world.cell(y))
}

func (g *Game) coverPartner(e *actor) *actor {
	if e.partner <= 0 || e.HP <= 0 {
		return nil
	}
	p := g.alive(e.partner)
	if p == nil || p.Owner != e.Owner || p.partner != e.ID {
		return nil
	}
	if (e.Kind == "guard" && p.Kind == bastionShield) || (e.Kind == bastionShield && p.Kind == "guard") {
		return p
	}
	return nil
}

func (g *Game) bastionCoverState(e *actor) string {
	if p := g.coverPartner(e); p != nil {
		if g.coverInReach(e, p) {
			return "near"
		}
		return "apart"
	}
	return "lost"
}

// Both centres are reserved from the same board before inserting any actor.
// If either spot is obstructed, the one paid queue item waits at 100%.
func (g *Game) releaseBastionPair(hq *actor, inward vec) bool {
	near := pos(hq).add(inward.scale(hq.spec.Radius + .65))
	guardPos := g.freeSpotRelative(near, "guard", hq.ID, true, inward)
	if g.world.cell(guardPos) < 0 {
		return false
	}
	guardSpec, shieldSpec := baseSpecs["guard"], bastionShieldSpec()
	side := vec{-inward.y, inward.x}
	for _, ring := range []float64{.8, 1.10, 1.4, 1.65} {
		for i := range 16 {
			a := float64(i) * math.Pi / 8
			q := guardPos.add(side.scale(ring * math.Cos(a)).add(inward.scale(ring * math.Sin(a))))
			if ring < guardSpec.Radius+shieldSpec.Radius || !g.clearAt(q, shieldSpec.Radius, 0, true) ||
				!g.world.clearRay(g.world.cell(guardPos), g.world.cell(q)) {
				continue
			}
			guard := g.createAt(hq.Owner, "guard", guardPos, true)
			shield := g.createAt(hq.Owner, bastionShield, q, true)
			guard.partner, shield.partner = shield.ID, guard.ID
			g.byPlayer[hq.Owner].made += 2
			g.initialProductionOrder(hq, guard)
			g.initialProductionOrder(hq, shield)
			g.emit("ready", "Звено: готово", guardPos, 0, guard.ID, 1<<hq.Owner)
			return true
		}
	}
	return false
}

type coverHit struct {
	source, shield *actor
	damage         int
}

// Reserve health for all direct hits on the shield before spending any of
// it on the guard. All reductions are fixed before per-hit death updates.
func (g *Game) bastionHits() []coverHit {
	type eligible struct {
		i      int
		shield *actor
	}
	var incoming []eligible
	for i, h := range g.hits {
		t := h.target
		if h.damage < 3 || t.Kind != "guard" || t.partner <= 0 {
			continue
		}
		if s := g.coverPartner(t); s != nil && g.coverInReach(t, s) {
			incoming = append(incoming, eligible{i, s})
		}
	}
	if len(incoming) == 0 {
		return nil
	}
	budget := make(map[int]int)
	for _, h := range incoming {
		budget[h.shield.ID] = h.shield.HP
	}
	for _, h := range g.hits {
		if reserve, ok := budget[h.target.ID]; ok {
			budget[h.target.ID] = max(0, reserve-h.damage)
		}
	}
	slices.SortFunc(incoming, func(a, b eligible) int {
		if d := cmp.Compare(a.shield.ID, b.shield.ID); d != 0 {
			return d
		}
		return cmp.Compare(g.hits[a.i].source.ID, g.hits[b.i].source.ID)
	})
	out := make([]coverHit, 0, len(incoming))
	for _, c := range incoming {
		h := &g.hits[c.i]
		n := min(budget[c.shield.ID], h.damage/3)
		if n <= 0 {
			continue
		}
		budget[c.shield.ID] -= n
		h.damage -= n
		out = append(out, coverHit{h.source, c.shield, n})
	}
	return out
}

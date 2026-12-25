package sim

import "errors"

const siphonKind = "siphon"
const siphonSourceRadius = 15
const siphonBatch = idealCrew * workerLoad

var siphonSpec = Spec{Name: "Сифон", Desc: "Добывает соль из одной жилы и сразу начисляет её владельцу. Не даёт обзора и не поддерживает связь Щели.", Cost: 100, Seconds: 14, HP: 155, Shield: 155, Radius: .71}

const irisWorkerName = "Ткач"
const irisWorkerDesc = "Закладывает фундамент и освобождается, постройка достраивается сама. Каждый живой Ткач даёт мощность одной стройке. Не добывает и не переносит соль."
const irisHQDesc = "Выпускает Ткачей, позволяет поставить Сифон на жилу и даёт места для армии. Соль поступает от Сифонов напрямую."

type irisGrantKey struct{ owner, cluster int }
type irisEconomy struct {
	// Immutable geometry, including exhausted veins: the nearest cluster must
	// never jump when its final vein runs dry. Authored home arcs share one ID.
	veins   []*actor
	granted map[irisGrantKey]bool
	pending map[irisGrantKey]bool
	dirty   bool
}

func (g *Game) irisRace(p *playerState) bool { return g.standard && p != nil && p.Faction == "prism" }
func (g *Game) startIrisEconomy() {
	for _, p := range g.players {
		if g.irisRace(p) {
			if g.iris.granted == nil {
				g.iris.granted = make(map[irisGrantKey]bool)
				g.iris.pending = make(map[irisGrantKey]bool)
				for _, v := range g.solids {
					if v.Kind == "ore" {
						if v.oreCluster == 0 {
							v.oreCluster = v.ID
						}
						g.iris.veins = append(g.iris.veins, v)
					}
				}
			}
			g.irisHQReady(g.alive(p.hq), true)
		}
	}
}
func (g *Game) localCluster(h *actor) int {
	if h == nil {
		return 0
	}
	return g.localClusterAt(pos(h))
}
func (g *Game) localClusterAt(q vec) int {
	var best *actor
	bound := float64(siphonSourceRadius * siphonSourceRadius)
	for _, v := range g.iris.veins {
		d := q.sub(pos(v)).len2()
		if d < bound || d == bound && (best == nil || v.ID < best.ID) {
			best = v
			bound = d
		}
	}
	if best == nil {
		return 0
	}
	return best.oreCluster
}
func (g *Game) legalSiphon(p *playerState, h, v *actor, cluster int) bool {
	return cluster != 0 && h != nil && h.Owner == p.ID && h.Kind == "hq" && h.Build >= 1 && h.HP > 0 &&
		v != nil && v.Kind == "ore" && v.HP > 0 && v.oreCluster == cluster && distance(pos(v), pos(h)) <= siphonSourceRadius &&
		g.world.flatFoundation(pos(v), siphonSpec.Radius) && g.canSee(p, v) && g.siteInSight(p, pos(v), siphonSpec.Radius) && (g.world.contact == nil || g.world.buildTerrainFits(pos(v), siphonSpec.Radius)) && !g.forbiddenSlime(p, pos(v), siphonSpec.Radius, false) && g.clearAt(pos(v), siphonSpec.Radius, v.ID, true)
}
func (g *Game) nearestSiphon(p *playerState, h *actor, cluster int) *actor {
	var best *actor
	var near float64
	for _, v := range g.iris.veins {
		if !g.legalSiphon(p, h, v, cluster) {
			continue
		}
		d := pos(h).sub(pos(v)).len2()
		if best == nil || d < near || d == near && v.ID < best.ID {
			best = v
			near = d
		}
	}
	return best
}
func (g *Game) installSiphon(p *playerState, v *actor, paid int, ready bool) *actor {
	s := g.createAt(p.ID, siphonKind, pos(v), ready)
	s.siphonOre = v.ID
	s.started = true
	s.paidFoundation = true
	s.paidBuildCost = paid
	return s
}
func (g *Game) irisHQReady(h *actor, starting bool) {
	if h == nil || !g.irisRace(g.byPlayer[h.Owner]) || g.iris.granted == nil {
		return
	}
	cluster := g.localCluster(h)
	if cluster == 0 {
		return
	}
	k := irisGrantKey{h.Owner, cluster}
	if g.iris.granted[k] {
		return
	}
	g.iris.pending[k] = true
	if starting {
		g.tryIrisGrant(h, k, true)
	} else {
		g.iris.dirty = true
	}
}
func (g *Game) tryIrisGrant(h *actor, k irisGrantKey, starting bool) {
	if g.iris.granted[k] {
		return
	}
	p := g.byPlayer[k.owner]
	v := g.nearestSiphon(p, h, k.cluster)
	if v == nil {
		return
	}
	g.installSiphon(p, v, 0, starting)
	g.iris.granted[k] = true
	delete(g.iris.pending, k)
}
func (g *Game) wakeSiphonsNear(a, b vec) {
	if len(g.iris.pending) == 0 || g.iris.dirty {
		return
	}
	// Only an event that could change obstruction or sight at a pending site
	// wakes it. Never re-run eligibility on each idle tick or consume a right
	// just because the last eligible HQ died.
	for _, v := range g.iris.veins {
		if pos(v).sub(a).len2() > 17*17 && pos(v).sub(b).len2() > 17*17 {
			continue
		}
		for k := range g.iris.pending {
			if k.cluster == v.oreCluster {
				g.iris.dirty = true
				return
			}
		}
	}
}

// A runner circling the same rock must not poll an unavailable right.
// Only a transition across a possible foundation footprint or a friendly
// LOS cell/radius change can unlock a pending placement on movement.
func (g *Game) wakeSiphonsMoved(e *actor, before, after vec, sightChanged bool) {
	if len(g.iris.pending) == 0 || g.iris.dirty {
		return
	}
	movedSight := sightChanged || g.world.cell(before) != g.world.cell(after)
	air := airborne(e)
	if air && !movedSight {
		return
	}
	radius := siphonSpec.Radius + e.spec.Radius
	for _, v := range g.iris.veins {
		a, b := pos(v).sub(before).len2(), pos(v).sub(after).len2()
		// A flyer can reveal a pending allied site, but never obstructs it.
		crossed := !air && a < radius*radius && b >= radius*radius
		if !crossed && (!movedSight || min(a, b) > 17*17) {
			continue
		}
		for k := range g.iris.pending {
			if k.cluster == v.oreCluster && (crossed || e.assemblyYard == 0 && e.spec.Sight > 0 && g.team(k.owner) == g.team(e.Owner)) {
				g.iris.dirty = true
				return
			}
		}
	}
}
func (g *Game) retryIrisGrants() {
	if !g.iris.dirty {
		return
	}
	g.iris.dirty = false
	for _, h := range g.solids {
		if h.Kind != "hq" || h.HP <= 0 || h.Build < 1 || !g.irisRace(g.byPlayer[h.Owner]) {
			continue
		}
		k := irisGrantKey{h.Owner, g.localCluster(h)}
		if g.iris.pending[k] && !g.byPlayer[h.Owner].out {
			g.tryIrisGrant(h, k, false)
		}
	}
}
func (g *Game) orderSiphon(p *playerState, sel []*actor, target, count int) error {
	if !g.irisRace(p) || len(sel) != 1 || sel[0].Kind != "hq" || sel[0].Build < 1 || count > 1 {
		return errors.New("Выберите один готовый Исток и одну жилу")
	}
	h := sel[0]
	v := g.alive(target)
	if !g.legalSiphon(p, h, v, g.localCluster(h)) {
		return errors.New("Нужна свободная видимая жила в скоплении этого Истока")
	}
	if p.ore < siphonSpec.Cost {
		return errors.New("На Сифон нужно 100 соли")
	}
	p.ore -= siphonSpec.Cost
	p.spent += siphonSpec.Cost
	g.installSiphon(p, v, siphonSpec.Cost, false)
	return nil
}
func (g *Game) extractSiphon(s *actor) {
	v := g.alive(s.siphonOre)
	if v == nil || v.Kind != "ore" {
		return
	}
	duration := workTicks
	if v.rich {
		duration = richWorkTicks
	}
	s.work++
	if s.work < duration {
		return
	}
	s.work = 0
	n := min(v.HP, siphonBatch)
	v.HP -= n
	p := g.byPlayer[s.Owner]
	p.ore += n
	p.mined += n
	// Same private last-successful-credit tick used by salt workers.
	// This is presentation metadata only; no extra economic action.
	if n > 0 {
		s.delivered = g.tick
	}
}

// A Siphon can visibly work only with a real, living source and a tick
// of processing or a successful nonterminal batch. No position or vein ID
// is published by this state.
func (g *Game) writeSiphonActivity(s *actor, v *Entity) {
	v.Delivered = s.delivered
	vein := g.alive(s.siphonOre)
	v.Extracting = s.HP > 0 && s.Build >= 1 && vein != nil && vein.Kind == "ore" &&
		(s.work > 0 || s.delivered > 0 && s.delivered == g.tick)
}

func (g *Game) liveIrisLink(e *actor) bool {
	if e == nil || e.HP <= 0 || e.Build < 1 || e.Kind == siphonKind {
		return false
	}
	for _, b := range g.solids {
		if b != e && b.Owner == e.Owner && b.Kind != "relay" && b.Kind != siphonKind && b.HP > 0 && b.Build >= 1 && pos(e).sub(pos(b)).len2() <= 49 {
			return true
		}
	}
	return false
}

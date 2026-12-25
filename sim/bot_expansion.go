package sim

import (
	"math"
	"sort"
)

// A bot reserves its own bank for one observed, ordinary paid HQ. No
// resources, workers, buildings or visibility are granted by this intent.
// A short lease survives a transient loss of sight, but cannot commit a
// hidden site or keep saving for a permanently lost opportunity.
type botHQIntent struct {
	vein, until int
	site        vec
}

const botHQOreRadius = 10.

func botReadyHQs(hqs []*actor) []*actor {
	var ready []*actor
	for _, h := range hqs {
		if h.HP > 0 && h.Build >= 1 && h.Morph == 0 && !h.Moving && h.dismantler == 0 {
			ready = append(ready, h)
		}
	}
	return ready
}

func botOreHQ(ready []*actor, at vec) *actor {
	var best *actor
	dist := botHQOreRadius * botHQOreRadius
	for _, h := range ready {
		if d := pos(h).sub(at).len2(); d <= dist && (best == nil || d < dist || h.ID < best.ID) {
			best, dist = h, d
		}
	}
	return best
}

// Historical Expanded boards do not publish expansion-pad markers. The
// final fixed maps provide the authored markers here instead of arbitrary
// placements. All are immutable map geometry, not current occupancy.
func (g *Game) botExpansionMarkers() []Objective { return g.baseSites }

func (g *Game) botVisibleMiningOre(p *playerState) []*actor {
	var veins []*actor
	for _, v := range g.solids {
		if v.Kind == "ore" && g.canSee(p, v) && !g.alliedReserve(p, v) {
			veins = append(veins, v)
		}
	}
	return veins
}

func (g *Game) botExpansionWorker(p *playerState, workers []*actor, at vec) *actor {
	var best *actor
	for _, w := range workers {
		if w.HP <= 0 || w.Build < 1 || w.cargo > 0 || len(w.nextOrders) > 0 || w.ord.kind != "" && w.ord.kind != "mine" || w.ID == p.bot.survey.unit || w.ID == p.bot.survey.helper {
			continue
		}
		if best == nil || pos(w).sub(at).len2() < pos(best).sub(at).len2() {
			best = w
		}
	}
	return best
}

// The full clearance envelope must be in sight, just as on actual
// foundation arrival. Reuse the public build rules; no hidden blocker can
// determine whether to keep saving or where to send the builder.
func (g *Game) botHQSite(p *playerState, q vec, workers []*actor) bool {
	s := g.spec(p, "hq")
	r := s.Radius + .18
	if !g.siteInSight(p, q, r) || !knownBuildGround(g, p, q, r) || !g.world.flatFoundation(q, r) || g.alliedReserveAt(p, q) || g.forbiddenSlime(p, q, r, true) {
		return false
	}
	if g.standard && (g.ownPlanConflict(p.ID, 0, q, r) || g.staticFootprintConflict(p, q, r, true, 0)) {
		return false
	}
	w := g.botExpansionWorker(p, workers, q)
	for _, a := range g.actors {
		if a == w || airborne(a) || a.Kind == "relay" || !g.canSee(p, a) || distance(pos(a), q) >= r+a.spec.Radius || freeForBuild(a, p.ID) {
			continue
		}
		return false
	}
	for _, m := range g.hiddenKnownBlocks(p) {
		if distance(vec{m.X, m.Y}, q) < r+m.Radius {
			return false
		}
	}
	for _, a := range g.stations {
		if distance(pos(a), q) < r+a.spec.Radius+.85 {
			return false
		}
	}
	if !g.world.terrainFits(q, r) || g.openKnownApproaches(p, q, s.Radius) < 2 {
		return false
	}
	return true
}

func (g *Game) botFindHQSite(p *playerState, workers, ready []*actor, target *actor) (vec, bool) {
	anchor := pos(target)
	markers := g.botExpansionMarkers()
	if len(markers) > 0 {
		// Use the nearest authored pad belonging to this observed ore line.
		// Do not improvise a replacement beside a blocked or hidden pad.
		var q vec
		near := math.Inf(1)
		for _, m := range markers {
			at := vec{m.X, m.Y}
			if d := at.sub(anchor).len2(); d <= botHQOreRadius*botHQOreRadius && d < near {
				q, near = at, d
			}
		}
		if math.IsInf(near, 1) || botOreHQ(ready, q) != nil || !g.botHQSite(p, q, workers) {
			return vec{}, false
		}
		return q, true
	}
	// Same bounded observed-ore placement used by the Iris bot on the
	// historical maps. New fixed maps take only the authored-pad branch.
	base := math.Atan2(p.home.y-anchor.y, p.home.x-anchor.x)
	for i := 0; i < 24; i++ {
		d := 3.2 + float64(i/12)*1.5
		a := base + float64((i%12+1)/2)*math.Pi/6*float64(1-2*(i%2))
		at := anchor.add(vec{math.Cos(a) * d, math.Sin(a) * d})
		if c := g.world.cell(at); c >= 0 {
			q := g.world.center(c)
			if botOreHQ(ready, q) == nil && g.botHQSite(p, q, workers) {
				return q, true
			}
		}
	}
	return vec{}, false
}

// Redistribute no more than the existing three-worker expansion crew, and
// only toward a visible vein that an actually ready owned HQ serves. This
// does not remove the old one-worker exploration/trial recovery policy.
func (g *Game) botStaffHQ(p *playerState, workers, ready, veins []*actor) bool {
	var expansion *actor
	for _, h := range ready {
		if h.ID == p.hq {
			continue
		}
		for _, v := range veins {
			if v.HP >= 60 && botOreHQ(ready, pos(v)) == h {
				expansion = h
				break
			}
		}
		if expansion != nil {
			break
		}
	}
	if expansion == nil {
		return false
	}
	n := 0
	claims := map[int]int{}
	for _, w := range workers {
		if w.ord.kind == "mine" {
			if v := g.alive(w.ord.target); v != nil && g.canSee(p, v) && botOreHQ(ready, pos(v)) == expansion {
				n++
				claims[v.ID]++
			}
		}
	}
	for _, w := range workers {
		if n >= min(3, len(workers)-2) {
			break
		}
		if w.cargo > 0 || len(w.nextOrders) > 0 || w.ord.kind != "" && w.ord.kind != "mine" || w.ID == p.bot.survey.unit || w.ID == p.bot.survey.helper {
			continue
		}
		if v := g.alive(w.ord.target); w.ord.kind == "mine" && v != nil && g.canSee(p, v) && botOreHQ(ready, pos(v)) == expansion {
			continue
		}
		var target *actor
		for _, v := range veins {
			if botOreHQ(ready, pos(v)) != expansion || v.HP < 60 {
				continue
			}
			if target == nil || claims[v.ID] < claims[target.ID] || claims[v.ID] == claims[target.ID] && distance(pos(v), pos(expansion)) < distance(pos(target), pos(expansion)) {
				target = v
			}
		}
		if target != nil && g.Command(p.ID, Command{Op: "mine", IDs: []int{w.ID}, Target: target.ID}) == nil {
			n++
			claims[target.ID]++
		}
	}
	return true
}

func (g *Game) botMiningExpansion(p *playerState, u map[string][]*actor, threatened bool, wantWorkers int) (int, bool) {
	if !g.standard || !p.Bot || g.irisRace(p) || g.tick <= 750 {
		return wantWorkers, false
	}
	b := &p.bot
	ready := botReadyHQs(u["hq"])
	veins := g.botVisibleMiningOre(p)
	if g.botStaffHQ(p, u["worker"], ready, veins) {
		if b.strategy == "expand" {
			wantWorkers = 7
		} else if b.strategy == "balance" {
			wantWorkers = 6
		}
	}
	remaining := 0
	for _, v := range veins {
		if botOreHQ(ready, pos(v)) != nil {
			remaining += v.HP
		}
	}
	lowOre := remaining < 750 && g.tick >= 95*Hz
	fighters := len(u["guard"]) + len(u["scout"]) + len(u["heavy"])
	if threatened || len(u["worker"]) == 0 || len(ready) == 0 || len(ready) != len(u["hq"]) || g.pendingBuild(p.ID, "hq") || !g.readyGateSite(p, "yard") || !(!b.training && b.strategy == "expand" && len(ready) == 1 || lowOre) || !(fighters >= 2 || lowOre && fighters >= 1) {
		b.expansion = botHQIntent{}
		return wantWorkers, false
	}
	intent := &b.expansion
	if intent.vein != 0 {
		v := g.alive(intent.vein)
		// At most one existing survey trip of a transient obscuration.
		// A hidden/dead actor cannot cause a different action; wait for
		// actual observation or the same lease expiration in either case.
		if v == nil || !g.canSee(p, v) || !g.siteInSight(p, intent.site, g.spec(p, "hq").Radius+.18) {
			if g.tick < intent.until {
				return wantWorkers, remaining > 0 || p.ore >= g.spec(p, "hq").Cost
			}
			*intent = botHQIntent{}
		} else if v.HP < 180 || g.alliedReserve(p, v) || botOreHQ(ready, pos(v)) != nil || !g.botHQSite(p, intent.site, u["worker"]) {
			*intent = botHQIntent{}
		} else {
			intent.until = g.tick + oreSurveyTrip
		}
	}
	if intent.vein == 0 {
		var targets []*actor
		for _, v := range veins {
			if v.HP >= 180 && botOreHQ(ready, pos(v)) == nil {
				targets = append(targets, v)
			}
		}
		sort.SliceStable(targets, func(i, j int) bool {
			a, z := pos(targets[i]).sub(p.home).len2(), pos(targets[j]).sub(p.home).len2()
			return a < z || a == z && targets[i].ID < targets[j].ID
		})
		for _, v := range targets {
			if q, ok := g.botFindHQSite(p, u["worker"], ready, v); ok {
				*intent = botHQIntent{vein: v.ID, site: q, until: g.tick + oreSurveyTrip}
				break
			}
		}
	}
	if intent.vein == 0 {
		return wantWorkers, false
	}
	if p.ore < g.spec(p, "hq").Cost || g.tick-b.lastBuild < 24 || g.tick < b.expansionRetry {
		return wantWorkers, true
	}
	if !g.botHQSite(p, intent.site, u["worker"]) {
		*intent = botHQIntent{}
		return wantWorkers, false
	}
	w := g.botExpansionWorker(p, u["worker"], intent.site)
	if w == nil {
		return wantWorkers, len(u["worker"]) > 0
	}
	b.lastBuild = g.tick
	b.expansionRetry = g.tick + oreSurveyRetry
	q := intent.site
	*intent = botHQIntent{}
	return wantWorkers, g.Command(p.ID, Command{Op: "build", IDs: []int{w.ID}, Kind: "hq", X: q.x, Y: q.y}) == nil
}

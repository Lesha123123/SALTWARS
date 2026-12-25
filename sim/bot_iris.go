package sim

import (
	"math"
	"sort"
)

// Keep the existing bot's two-producing-Siphon target and local low-ore
// threshold. These are policy choices for a bot, not game balance rules.
// Only the missing recovery path differs: a spent Siphon is not production,
// and ordinary paid construction of a new Исток can unlock a distinct patch.
func (g *Game) botIrisEconomy(p *playerState, hqs, siphons, workers []*actor, hasYard, threatened bool) (reserveHQ bool) {
	if !g.irisRace(p) || len(hqs) == 0 {
		return false
	}
	owned := make(map[int]bool, len(hqs))
	ready := make([]*actor, 0, len(hqs))
	building := g.pendingBuild(p.ID, "hq")
	for _, h := range hqs {
		if k := g.localCluster(h); k != 0 {
			owned[k] = true
		}
		if h.Build >= 1 {
			ready = append(ready, h)
		} else {
			building = true
		}
	}
	active := 0
	for _, s := range siphons {
		// A local own binding is known; only a currently visible living vein
		// is counted as available production. Dead shells don't consume a slot.
		if v := g.alive(s.siphonOre); v != nil && g.canSee(p, v) {
			active++
		}
	}
	var offer, source *actor
	best := math.Inf(1)
	if active < 2 {
		for _, h := range ready {
			k := g.localCluster(h)
			// Geometry is immutable/public; live stock/occupancy requires sight.
			for _, v := range g.iris.veins {
				if !g.legalSiphon(p, h, v, k) || g.alliedReserve(p, v) {
					continue
				}
				d := pos(h).sub(pos(v)).len2()
				if offer == nil || d < best || d == best && (h.ID < source.ID || h.ID == source.ID && v.ID < offer.ID) {
					offer, source, best = v, h, d
				}
			}
		}
	}
	remaining := 0
	for _, v := range g.iris.veins {
		if owned[v.oreCluster] && g.canSee(p, v) {
			remaining += v.HP
		}
	}
	// If all producing sources are exhausted, a local legal paid
	// Siphon is the only recovery when a new Исток is unaffordable.
	// Keep the normal price; don't endlessly reserve unreachable salt.
	if hasYard && active == 0 && offer != nil && p.ore >= siphonSpec.Cost && p.ore < g.spec(p, "hq").Cost {
		_ = g.Command(p.ID, Command{Op: "train", IDs: []int{source.ID}, Kind: siphonKind, Target: offer.ID})
		return false
	}
	// Preserve the established opening before reserving expansion funds, but
	// don't wait for an arbitrary stage timer after our producing patch dies.
	if hasYard && !threatened && !building && len(workers) > 0 && (remaining < 750 || active == 0 && offer == nil) {
		var targets []*actor
		for _, v := range g.iris.veins {
			if owned[v.oreCluster] || g.iris.granted[irisGrantKey{p.ID, v.oreCluster}] || !g.canSee(p, v) || g.alliedReserve(p, v) {
				continue
			}
			targets = append(targets, v)
		}
		sort.SliceStable(targets, func(i, j int) bool {
			a, b := pos(targets[i]).sub(p.home).len2(), pos(targets[j]).sub(p.home).len2()
			return a < b || a == b && targets[i].ID < targets[j].ID
		})
		if len(targets) > 0 {
			if p.ore < g.spec(p, "hq").Cost {
				return active > 0
			}
			if g.tick-p.bot.lastBuild >= 24 {
				p.bot.lastBuild = g.tick
				// Try visible alternatives after an occupied footprint,
				// but at most one paid ordinary plan.
				for _, target := range targets {
					if g.botIrisPlaceHQ(p, workers, target) {
						return true
					}
				}
				return false
			}
			return true
		}
		// Static public markers can guide an ordinary movement order.
		// No hidden stock, owner, units or clearance determine the choice.
		if g.botIrisSurvey(p, workers, owned) {
			return active > 0 || p.ore >= g.spec(p, "hq").Cost
		}
	}
	// Buy a Siphon only against a live eligible vein tied to an actually
	// ready own Исток, and retain the prior first-scout reserve.
	if hasYard && offer != nil && active < 2 && p.ore >= siphonSpec.Cost+g.spec(p, "scout").Cost {
		_ = g.Command(p.ID, Command{Op: "train", IDs: []int{source.ID}, Kind: siphonKind, Target: offer.ID})
	}
	return false
}

func (g *Game) botIrisPlaceHQ(p *playerState, workers []*actor, target *actor) bool {
	if target == nil || !g.canSee(p, target) || g.pendingBuild(p.ID, "hq") {
		return false
	}
	// A deterministic bounded placement search centred on observed public
	// deposit. Never inspect hidden blockers or issue hidden-geometry builds.
	r := g.spec(p, "hq").Radius + .18
	anchor := pos(target)
	base := math.Atan2(p.home.y-anchor.y, p.home.x-anchor.x)
	for i := 0; i < 24; i++ {
		d := 3.2 + float64(i/12)*1.5
		a := base + float64((i%12+1)/2)*math.Pi/6*float64(1-2*(i%2))
		q := anchor.add(vec{math.Cos(a) * d, math.Sin(a) * d})
		c := g.world.cell(q)
		if c < 0 {
			continue
		}
		q = g.world.center(c)
		if g.localClusterAt(q) != target.oreCluster || !g.siteInSight(p, q, r) || !knownBuildGround(g, p, q, r) {
			continue
		}
		var worker *actor
		dist := math.Inf(1)
		for _, w := range workers {
			if w.HP <= 0 || w.Build < 1 || w.ord.kind == "build" || w.ord.kind == "build-plan" || w.cargo > 0 {
				continue
			}
			d2 := pos(w).sub(q).len2()
			if d2 < dist {
				worker, dist = w, d2
			}
		}
		if worker == nil {
			return false
		}
		if g.Command(p.ID, Command{Op: "build", IDs: []int{worker.ID}, Kind: "hq", X: q.x, Y: q.y}) == nil {
			return true
		}
	}
	return false
}

func (g *Game) botIrisSurvey(p *playerState, workers []*actor, owned map[int]bool) bool {
	// Iris never invokes the old ore-mining/trial survey. Reuse its
	// bounded movement lease, cooldown and visible-marker visit book.
	a := &p.bot.survey
	if a.unit != 0 {
		w := g.alive(a.unit)
		if w != nil && w.Owner == p.ID && w.ord.kind == "move" && w.ord.goal == a.goal {
			if g.tick < a.until {
				return true
			}
			_ = g.Command(p.ID, Command{Op: "stop", IDs: []int{w.ID}})
		}
		a.close(g.tick)
		return false
	}
	if a.next > g.tick {
		return false
	}
	if a.lastMined != p.mined {
		a.n, a.lastMined = 0, p.mined
	}
	if a.n >= len(a.tried) {
		return false
	}
	var worker *actor
	for _, w := range workers {
		if w.HP > 0 && w.Build >= 1 && w.ord.kind == "" && w.cargo == 0 {
			worker = w
			break
		}
	}
	if worker == nil {
		return false
	}
	var target *actor
	near := math.Inf(1)
	for _, v := range g.iris.veins {
		// Immutable coordinates and cluster grouping are static public map
		// geometry; not HP or actual current occupancy.
		if owned[v.oreCluster] || g.iris.granted[irisGrantKey{p.ID, v.oreCluster}] || g.alliedReserveAt(p, pos(v)) {
			continue
		}
		i := g.world.cell(pos(v))
		if i < 0 || p.memory[i] != 0 || a.visited(i) {
			continue
		}
		d := pos(worker).sub(pos(v)).len2()
		if target == nil || d < near || d == near && v.ID < target.ID {
			target, near = v, d
		}
	}
	if target == nil {
		return false
	}
	if g.Command(p.ID, Command{Op: "move", IDs: []int{worker.ID}, X: target.X, Y: target.Y}) != nil {
		return false
	}
	a.unit, a.goal, a.until = worker.ID, worker.ord.goal, g.tick+oreSurveyTrip
	a.tried[a.n] = uint16(g.world.cell(pos(target)) + 1)
	a.n++
	return true
}

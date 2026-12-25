package sim

import (
	"fmt"
	"strings"
)

const (
	tumorKind      = "bastion_tumor"
	slimeBaseSteps = 3
	slimeGrowTicks = 6 * Hz
	slimeFadeMin   = 5
	slimeFadeMax   = 11
	tumorSteps     = 6
	tumorTicks     = 18 * Hz
	tumorLimit     = 2
)

var tumorSpec = Spec{Name: "Опухоль", Desc: "Неподвижный отросток Корневища. Даёт слизь, но не открывает туман и не выращивает новые отростки.", HP: 90, Radius: .28}

type slimeSeed struct{ i, budget int }

func (g *Game) slimeNeighbors(i int, visit func(int)) {
	w := g.world.width()
	if i >= w {
		visit(i - w)
	}
	if i+w < len(g.world.terrain) {
		visit(i + w)
	}
	if i%w > 0 {
		visit(i - 1)
	}
	if i%w < w-1 {
		visit(i + 1)
	}
}

// The source budget is a cell plus N ground steps (same cardinal flood as
// the previous slime). Remaining budget controls edge-to-core decay, not
// arbitrary per-cell randomness. A special layer has independent seeds.
func (g *Game) floodSlime(mask []byte, seeds []slimeSeed) {
	if len(seeds) == 0 {
		return
	}
	n := len(g.world.terrain)
	best := make([]int, n)
	todo := make([]slimeSeed, 0, 96)
	add := func(i, b int) {
		if i >= 0 && i < n && b > best[i] && g.world.terrain[i] == '.' {
			best[i] = b
			todo = append(todo, slimeSeed{i, b})
		}
	}
	for _, s := range seeds {
		add(s.i, s.budget)
	}
	for j := 0; j < len(todo); j++ {
		s := todo[j]
		if s.budget < best[s.i] {
			continue
		}
		mask[s.i] = byte(slimeFadeMin + min(slimeFadeMax-slimeFadeMin, s.budget-1))
		if s.budget > 1 {
			g.slimeNeighbors(s.i, func(i int) { add(i, s.budget-1) })
		}
	}
}
func decaySlime(mask []byte) (live, expired bool) {
	for i, v := range mask {
		if v > 0 {
			mask[i]--
			if v == 1 {
				expired = true
			} else {
				live = true
			}
		}
	}
	return
}
func (g *Game) growStandardSlime(p *playerState) {
	var normal, special []slimeSeed
	n := len(g.world.terrain)
	if !p.out {
		for _, b := range g.solids {
			if b.Owner != p.ID || b.HP <= 0 || b.Build < 1 || b.Kind == "relay" || b.spec.Speed > 0 {
				continue
			}
			steps := slimeBaseSteps
			if b.Kind == "node" {
				steps += max(0, (g.tick-b.rootReadyAt)/slimeGrowTicks)
				b.growth = steps // actual covered depth of the latest normal flood
			} else if b.Kind == tumorKind {
				steps = tumorSteps
			}
			seed := slimeSeed{g.world.cell(pos(b)), min(n, steps) + 1}
			normal = append(normal, seed)
			if b.Kind == "node" && b.Mod == "overgrowth" && b.Morph == 0 {
				special = append(special, seed)
			}
		}
	}
	if len(normal) > 0 && len(p.slime) != n {
		p.slime = make([]byte, n)
	}
	live, _ := decaySlime(p.slime)
	if len(normal) > 0 {
		g.floodSlime(p.slime, normal)
	} else if !live {
		p.slime = nil
	}
	if len(special) > 0 && len(p.overgrowth) != n {
		p.overgrowth = make([]byte, n)
	}
	live, expired := decaySlime(p.overgrowth)
	if len(special) > 0 {
		g.floodSlime(p.overgrowth, special)
	} else if !live {
		p.overgrowth = nil
	}
	// A previously blocked free Siphon entitlement might now be legal;
	// preserve the existing event-driven retry rather than polling every tick.
	if expired && len(g.iris.pending) > 0 {
		g.iris.dirty = true
	}
}

func (g *Game) tryTumor(b *actor) {
	if b.Build < 1 || b.HP <= 0 || b.Morph > 0 || b.Mod != "tumors" || g.tick < b.tumorNext || b.tumorNext == 0 {
		return
	}
	b.tumorNext = g.tick + tumorTicks
	count := 0
	for _, u := range g.solids {
		if u.Kind == tumorKind && u.HP > 0 && u.Owner == b.Owner && u.tumorParent == b.ID {
			count++
		}
	}
	if count >= tumorLimit {
		return
	}
	p := g.byPlayer[b.Owner]
	start := g.world.cell(pos(b))
	if start < 0 {
		return
	}
	// Only this root's own connected coverage, not another root's union or
	// a nearby tumor. A rare 18s cycle searches once, deterministically.
	depth := max(slimeBaseSteps, b.growth)
	seen := make([]bool, len(g.world.terrain))
	seen[start] = true
	todo := []slimeSeed{{start, 0}}
	for j := 0; j < len(todo); j++ {
		cur := todo[j]
		if cur.budget == depth {
			continue
		}
		g.slimeNeighbors(cur.i, func(i int) {
			if !seen[i] && g.world.terrain[i] == '.' {
				seen[i] = true
				todo = append(todo, slimeSeed{i, cur.budget + 1})
			}
		})
	}
	// Reservoir over *all* legal source-local candidates. A private
	// deterministic generator keyed by game seed, stable parent identity and
	// cycle tick cannot change other simulation randomness or replay order.
	best := -1
	seenLegal := uint64(0)
	random := g.seed ^ uint64(b.ID)*0x9e3779b97f4a7c15 ^ uint64(g.tick)*0xbf58476d1ce4e5b9
	next := func() uint64 {
		random += 0x9e3779b97f4a7c15
		z := random
		z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
		z = (z ^ (z >> 27)) * 0x94d049bb133111eb
		return z ^ (z >> 31)
	}
	for _, cur := range todo {
		if p.slime == nil || p.slime[cur.i] == 0 || g.teamSight[p.Team][cur.i] != 2 {
			continue
		}
		q := g.world.center(cur.i)
		if !g.world.flatFoundation(q, tumorSpec.Radius) || !g.siteInSight(p, q, tumorSpec.Radius) || (g.world.contact != nil && !g.world.buildTerrainFits(q, tumorSpec.Radius)) || !g.clearAt(q, tumorSpec.Radius, 0, true) || g.ownPlanConflict(b.Owner, 0, q, tumorSpec.Radius) || g.staticFootprintConflict(p, q, tumorSpec.Radius, false, 0) || g.forbiddenSlime(p, q, tumorSpec.Radius, false) {
			continue
		}
		seenLegal++
		// Rejection removes modulo bias; every legal tile has equal opportunity.
		bound := -seenLegal % seenLegal
		r := next()
		for r < bound {
			r = next()
		}
		if r%seenLegal == 0 {
			best = cur.i
		}
	}
	if best >= 0 {
		u := g.createAt(b.Owner, tumorKind, g.world.center(best), true)
		u.tumorParent = b.ID
		g.emit("built", u.spec.Name+": выросла", pos(u), 0, u.ID, 1<<u.Owner)
	}
}

// Construction intent uses only an already observed hostile patch; arrival
// checks the real whole footprint after legitimate full-site observation.
func (g *Game) forbiddenSlime(p *playerState, q vec, r float64, visibleOnly bool) bool {
	if !g.standard {
		return false
	}
	enemies := g.hostileSlime(p)
	if len(enemies) == 0 {
		return false
	}
	for y := max(0, int(q.y-r)); y <= min(g.world.width()-1, int(q.y+r)); y++ {
		for x := max(0, int(q.x-r)); x <= min(g.world.width()-1, int(q.x+r)); x++ {
			edge := vec{max(float64(x), min(float64(x+1), q.x)), max(float64(y), min(float64(y+1), q.y))}
			if q.sub(edge).len2() >= r*r {
				continue
			}
			i := g.world.idx(x, y)
			if visibleOnly && g.teamSight[p.Team][i] != 2 {
				continue
			}
			for _, mask := range enemies {
				if mask[i] > 0 {
					return true
				}
			}
		}
	}
	return false
}
func (g *Game) hostileSlime(p *playerState) [][]byte {
	if !g.standard || p == nil {
		return nil
	}
	var masks [][]byte
	for _, owner := range g.players {
		if owner.Team != p.Team && len(owner.overgrowth) == len(g.world.terrain) {
			masks = append(masks, owner.overgrowth)
		}
	}
	return masks
}

// Compact union of currently legally seen hostile cells. No owner identity,
// source position, hidden TTL, or full-board data is sent to this seat.
func (g *Game) forbiddenSlimeView(p *playerState) string {
	masks := g.hostileSlime(p)
	if len(masks) == 0 {
		return ""
	}
	var out strings.Builder
	seenBlocked := func(i int) bool {
		if g.teamSight[p.Team][i] != 2 {
			return false
		}
		for _, m := range masks {
			if m[i] > 0 {
				return true
			}
		}
		return false
	}
	for i := 0; i < len(g.world.terrain); {
		if !seenBlocked(i) {
			i++
			continue
		}
		start := i
		for i < len(g.world.terrain) && seenBlocked(i) {
			i++
		}
		fmt.Fprintf(&out, "%d,%d;", start, i-start)
	}
	return out.String()
}

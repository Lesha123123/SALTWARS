package sim

import (
	"math"
	"strconv"
	"strings"
)

// Standard placement uses the same conservative closed-cell stencil from
// order reservation to physical foundation. Moving actors still use ordinary
// circle clearance and exact terrain contact; a paid plan is not a solid.
const foundationMargin = .18

func siteFootprintRadius(kind string, radius float64) float64 {
	if standardSite(kind) {
		return radius + foundationMargin
	}
	// Special occupied objects have their actual footprint (including a
	// vein or its mounted Siphon). Their existing construction procedures
	// do not acquire the ordinary foundation margin.
	return radius
}

func cellCovered(q vec, r float64, x, y int) bool {
	dx := math.Max(0, math.Max(float64(x)-q.x, q.x-float64(x+1)))
	dy := math.Max(0, math.Max(float64(y)-q.y, q.y-float64(y+1)))
	return dx*dx+dy*dy < r*r
}

// Two circles can be physically disjoint and still own the same square.
// Compare the cell stamps, not a circle/circle intersection or an AABB.
func footprintsOverlap(a vec, ar float64, b vec, br float64) bool {
	for y := max(int(math.Floor(a.y-ar)), int(math.Floor(b.y-br))); y <= min(int(math.Floor(a.y+ar)), int(math.Floor(b.y+br))); y++ {
		for x := max(int(math.Floor(a.x-ar)), int(math.Floor(b.x-br))); x <= min(int(math.Floor(a.x+ar)), int(math.Floor(b.x+br))); x++ {
			if cellCovered(a, ar, x, y) && cellCovered(b, br, x, y) {
				return true
			}
		}
	}
	return false
}

func liveBuildPlan(b *buildPlan) bool {
	return b != nil && !b.failed && !b.settled && b.foundation == 0
}

func (g *Game) ownPlanConflict(owner, skipPlan int, q vec, r float64) bool {
	for _, b := range g.buildPlans {
		if !liveBuildPlan(b) || b.id == skipPlan || b.owner != owner {
			continue
		}
		s := g.spec(g.byPlayer[owner], b.kind)
		if footprintsOverlap(q, r, b.site, siteFootprintRadius(b.kind, s.Radius)) {
			return true
		}
	}
	return false
}

func (g *Game) staticFootprintConflict(p *playerState, q vec, r float64, knownOnly bool, skipActor int) bool {
	for _, a := range g.solids {
		if a.HP <= 0 || a.Kind == "relay" || a.ID == skipActor || knownOnly && !g.canSee(p, a) {
			continue
		}
		if footprintsOverlap(q, r, pos(a), siteFootprintRadius(a.Kind, a.spec.Radius)) {
			return true
		}
	}
	if knownOnly {
		if g.knownOreFootprint(p, q, r) {
			return true
		}
		for _, m := range g.hiddenKnownBlocks(p) {
			if footprintsOverlap(q, r, vec{m.X, m.Y}, m.FootprintRadius()) {
				return true
			}
		}
	}
	return false
}

// The old visibility envelope used the circles' physical distances. A
// disjoint pair can now share an edge/corner square at a larger distance.
// Require observation of any such possible ordinary-site centre before an
// actual occupancy check, irrespective of whether an undisclosed site
// exists there. Only known rock can rule a potential footprint out.
func (g *Game) buildStampInSight(p *playerState, q vec, r float64) bool {
	w := g.world.width()
	for y := max(0, int(math.Floor(q.y-r))-1); y <= min(w-1, int(math.Floor(q.y+r))+1); y++ {
		for x := max(0, int(math.Floor(q.x-r))-1); x <= min(w-1, int(math.Floor(q.x+r))+1); x++ {
			i := g.world.idx(x, y)
			if g.teamSight[p.Team][i] == 2 || g.terrainKnown(p, i) == '#' {
				continue
			}
			centre := g.world.center(i)
			for _, kind := range sites {
				other := siteFootprintRadius(kind, baseSpecs[kind].Radius)
				if !footprintsOverlap(q, r, centre, other) {
					continue
				}
				possible := centre.x-other >= 0 && centre.y-other >= 0 &&
					centre.x+other < float64(w) && centre.y+other < float64(w)
				for yy := int(centre.y - other); possible && yy <= int(centre.y+other); yy++ {
					for xx := int(centre.x - other); possible && xx <= int(centre.x+other); xx++ {
						if cellCovered(centre, other, xx, yy) && g.terrainKnown(p, g.world.idx(xx, yy)) == '#' {
							possible = false
						}
					}
				}
				if possible {
					return false
				}
			}
		}
	}
	return true
}

// Exact, recipient-private RLE of occupied and reserved build squares.
// Includes only currently disclosed actors, last-observed geometry and
// this player's own paid plans. A foreign planned foundation is absent,
// even when its builder is visible. Existing mobile/terrain/relay/slime
// checks are kept separately. No physical occupancy is derived from this.
func (g *Game) blockedBuildView(p *playerState, remembered []KnownBlock) string {
	if !g.standard || p == nil {
		return ""
	}
	w := g.world.width()
	mask := make([]bool, len(g.world.terrain))
	mark := func(q vec, r float64) {
		for y := max(0, int(math.Floor(q.y-r))); y <= min(w-1, int(math.Floor(q.y+r))); y++ {
			for x := max(0, int(math.Floor(q.x-r))); x <= min(w-1, int(math.Floor(q.x+r))); x++ {
				if cellCovered(q, r, x, y) {
					mask[y*w+x] = true
				}
			}
		}
	}
	for _, a := range g.solids {
		if a.Kind != "relay" && g.canSee(p, a) {
			mark(pos(a), siteFootprintRadius(a.Kind, a.spec.Radius))
		}
	}
	for _, m := range remembered {
		mark(vec{m.X, m.Y}, m.FootprintRadius())
	}
	g.eachHiddenPublicOre(p, func(at vec) { mark(at, baseSpecs["ore"].Radius) })
	for _, b := range g.buildPlans {
		if liveBuildPlan(b) && b.owner == p.ID {
			mark(b.site, siteFootprintRadius(b.kind, g.spec(p, b.kind).Radius))
		}
	}
	var out strings.Builder
	for i := 0; i < len(mask); {
		if !mask[i] {
			i++
			continue
		}
		start := i
		for i < len(mask) && mask[i] {
			i++
		}
		out.WriteString(strconv.Itoa(start))
		out.WriteByte(',')
		out.WriteString(strconv.Itoa(i - start))
		out.WriteByte(';')
	}
	return out.String()
}

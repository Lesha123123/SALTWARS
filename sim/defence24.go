package sim

const (
	homeTowerRadius   = 6
	homeThreatRadius  = 9
	homeTowerWorkRate = 3.2
)

// Classic only: an already paid tower being worked on can receive the home-defence
// construction rate. Read only contacts the owner can see in the current
// authoritative frame; an invisible raider does not accelerate construction.
// No special shot, repair, vision, or order is granted to the foundation.
func (g *Game) localDefenceBuild(tower *actor) bool {
	if g.standard {
		return false
	}
	p := g.byPlayer[tower.Owner]
	h := g.alive(p.hq)
	if h == nil || h.HP <= 0 || h.Owner != tower.Owner || h.Build < 1 ||
		pos(tower).sub(pos(h)).len2() > homeTowerRadius*homeTowerRadius {
		return false
	}
	// More than one home tower may be under construction. Do the spatial
	// lookup at most once per seat and tick, and only while a builder is there.
	if g.localBuildAt[p.ID] != g.tick {
		g.localBuildAt[p.ID] = g.tick
		found := false
		q := pos(h)
		g.neighbors(q, homeThreatRadius, func(enemy *actor) {
			if !found && enemy.Owner > 0 && enemy.spec.Speed > 0 && enemy.Kind != "worker" && enemy.spec.Damage > 0 && g.enemy(tower, enemy) &&
				pos(enemy).sub(q).len2() <= homeThreatRadius*homeThreatRadius && g.canSee(p, enemy) {
				found = true
			}
		})
		g.localBuildThreat[p.ID] = found
	}
	return g.localBuildThreat[p.ID]
}

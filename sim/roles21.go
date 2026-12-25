package sim

// A move bonus can only be emitted by an owned guide that was already
// stationary before this movement phase. One source suffices; no stacking
// and no influence on the combat phase or on anyone else's private stock.
func (g *Game) captureGuidePosts() {
	for i := range g.guidePosts {
		g.guidePosts[i] = g.guidePosts[i][:0]
	}
	for _, e := range g.actors {
		if e.Kind == "guide" && e.HP > 0 && e.Owner > 0 && e.still >= 4 && (e.ord.kind == "" || e.ord.kind == "hold") {
			g.guidePosts[e.Owner] = append(g.guidePosts[e.Owner], pos(e))
		}
	}
}

func (g *Game) movementSpeed(e *actor) float64 {
	speed := e.spec.Speed
	if e.haste > g.tick {
		if isBastion(g.byPlayer[e.Owner]) {
			speed *= 1.1
		} else {
			speed *= 1.2
		}
	}
	if g.tick < e.slowUntil {
		speed *= .88
	}
	if e.Kind == "guide" || !(e.ord.kind == "move" || e.Kind == "worker" && (e.ord.kind == "mine" || e.ord.kind == "deliver") && e.cargo > 0) {
		return speed
	}
	q := pos(e)
	for _, s := range g.guidePosts[e.Owner] {
		if q.sub(s).len2() <= 16 && g.world.clearRay(g.world.cell(s), g.world.cell(q)) {
			return speed * 1.12
		}
	}
	return speed
}

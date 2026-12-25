package sim

// Short, presentation-only events. The private queue cannot evict a combat
// report or consume its retention budget. Existing Event IDs/deltas suffice.
const supportFXLimit = 24
const supportFXTicks = 4

func (g *Game) seesSupportActor(p *playerState, a *actor) bool {
	if a == nil || a.HP <= 0 || p.out {
		return false
	}
	if a.Owner == p.ID {
		return true
	}
	i := g.world.cell(pos(a))
	return i >= 0 && g.teamSight[p.Team][i] == 2
}

// An actual support operation just took place. Foreign recipients must have
// seen the involved actors at the time, not merely an exposed building.
func (g *Game) emitSupport(kind string, source, target *actor) {
	if !g.standard || target == nil {
		return
	}
	switch kind {
	case "support-repair", "support-shield", "support-haste":
		if source == nil || source == target || source.Owner != target.Owner {
			return
		}
	case "support-shield-self", "support-heal-self":
		if source != nil {
			return
		}
	default:
		return
	}
	for _, p := range g.players {
		if !g.seesSupportActor(p, target) || source != nil && !g.seesSupportActor(p, source) {
			continue
		}
		from := 0
		if source != nil {
			from = source.ID
		}
		q := p.supportEvents
		if len(q) >= supportFXLimit {
			// A burst may drop surplus decorative feedback, never a game report.
			continue
		}
		duplicate := false
		for i := len(q) - 1; i >= 0 && q[i].Tick == g.tick; i-- {
			if q[i].Kind == kind && q[i].From == from && q[i].Target == target.ID {
				duplicate = true
				break
			}
		}
		if duplicate {
			continue
		}
		// Defer the ID until the completed frame confirms visibility. An
		// event that disappears into fog during this tick never consumes
		// a foreign recipient's publicly observed event sequence.
		p.supportEvents = append(q, Event{Tick: g.tick, Kind: kind, X: target.X, Y: target.Y, From: from, Target: target.ID})
	}
}

func (g *Game) currentSupport(p *playerState, ev Event) bool {
	if g.tick-ev.Tick >= supportFXTicks {
		return false
	}
	dst := g.alive(ev.Target)
	if !g.seesSupportActor(p, dst) {
		return false
	}
	if ev.From == 0 {
		return true // explicit local regeneration, no source to reveal
	}
	src := g.alive(ev.From)
	if !g.seesSupportActor(p, src) || src.Moving || src.Owner != dst.Owner {
		return false
	}
	d := distance(pos(src), pos(dst))
	switch src.Kind {
	case "node":
		return src.Build >= 1 && d <= nodeSupportRadius(g.byPlayer[src.Owner].Faction)
	case "repairer":
		return !src.marching && d < repairReach && g.world.clearRay(g.world.cell(pos(src)), g.world.cell(pos(dst)))
	case "nurse":
		return d < 3.6 && g.world.clearRay(g.world.cell(pos(src)), g.world.cell(pos(dst)))
	case "star":
		return d < 4
	default:
		// Linked Iris structures really transfer charge at 4 m,
		// even though the structure-to-structure link reaches 7 m.
		return ev.Kind == "support-shield" && src.Build >= 1 && src.Linked && d <= nodeSupportRadius("prism")
	}
}

func (g *Game) pruneSupportEvents(p *playerState) {
	q := p.supportEvents
	n := 0
	for _, ev := range q {
		if g.currentSupport(p, ev) {
			if ev.ID == 0 {
				g.nextEvent[p.ID]++
				ev.ID = g.nextEvent[p.ID]
			}
			q[n] = ev
			n++
		}
	}
	clear(q[n:])
	p.supportEvents = q[:n]
}

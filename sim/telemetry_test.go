package sim

import "strconv"

// These counters observe an already resolved tick. None is sent to a bot or
// stored in a production actor. Zero time means that the event was not seen.
type macroObservation struct {
	farStart, farReady, priorHome, assignedWorkerSeconds   int
	frontStart, frontReady, coveringSeconds, firingSeconds int
	lost, lostEnRoute, lostAwayFromHome, occupiedSeconds   int
	firstKnown, firstHit, knownBy                          int
}

var macroColumns = []string{
	"far_depot_tick", "far_ready_sec", "home_depots_before", "far_worker_seconds",
	"front_tower_tick", "front_ready_sec", "front_cover_seconds", "front_firing_seconds",
	"unit_losses", "route_losses", "away_losses", "station_seconds",
	"hq_seen_sec", "hq_hit_sec", "hq_seen_by",
}

func (m *macroObservation) row() []string {
	s := strconv.Itoa
	return []string{s(m.farStart), s(m.farReady), s(m.priorHome), s(m.assignedWorkerSeconds),
		s(m.frontStart), s(m.frontReady), s(m.coveringSeconds), s(m.firingSeconds),
		s(m.lost), s(m.lostEnRoute), s(m.lostAwayFromHome), s(m.occupiedSeconds),
		s(m.firstKnown), s(m.firstHit), s(m.knownBy)}
}

type macroObserver struct {
	metrics          [9]macroObservation
	spawned          [9]uint32
	lastArmy, relays []*actor
}

func (o *macroObserver) onTick(g *Game) {
	if o.spawned != g.nextID {
		o.spawned = g.nextID
		if len(o.relays) == 0 {
			for _, r := range g.actors {
				if r.Kind == "relay" {
					o.relays = append(o.relays, r)
				}
			}
		}
		var home [9]int
		for _, b := range g.solids {
			if b.Owner == 0 || b.HP <= 0 {
				continue
			}
			p := g.byPlayer[b.Owner]
			m := &o.metrics[p.ID]
			far := distance(pos(b), p.home) > 11.5
			switch b.Kind {
			case "depot":
				if !far {
					home[p.ID]++
					continue
				}
				if m.farStart == 0 {
					m.farStart = g.tick
					m.priorHome = home[p.ID]
				}
			case "tower":
				if distance(pos(b), p.home) > 7.5 && m.frontStart == 0 {
					m.frontStart = g.tick
				}
			}
		}
	}
	if g.tick%Hz != 0 && !g.over {
		return
	}
	for _, p := range g.players {
		m := &o.metrics[p.ID]
		if p.lastBaseThreat > 0 && m.firstHit == 0 {
			m.firstHit = (p.lastBaseThreat + Hz - 1) / Hz
		}
		m.knownBy = 0
		for _, q := range g.players {
			// Bot memory is filled only from actual vision. Record the first
			// observation and cumulative distinct opponents, not live vision.
			if q.Team != p.Team && q.bot.knownAt[p.ID] {
				m.knownBy++
				if m.firstKnown == 0 {
					m.firstKnown = g.tick / Hz
				}
			}
		}
	}
	// A loss is observed between one-second samples. Exclude an army
	// disappearing as a consequence of a defeated or resigned HQ.
	for _, e := range o.lastArmy {
		if e.HP > 0 || g.byPlayer[e.Owner].out {
			continue
		}
		m := &o.metrics[e.Owner]
		m.lost++
		if distance(pos(e), g.byPlayer[e.Owner].home) > 10 {
			m.lostAwayFromHome++
		}
		if e.ord.kind == "move" || e.ord.kind == "assault" {
			dispatched, arrived := false, false
			for _, r := range o.relays {
				dispatched = dispatched || distance(e.ord.goal, pos(r)) <= captureRadius
				arrived = arrived || distance(pos(e), pos(r)) <= captureRadius
			}
			if dispatched && !arrived {
				m.lostEnRoute++
			}
		}
	}
	o.lastArmy = o.lastArmy[:0]
	for _, e := range g.actors {
		if e.Owner == 0 || e.HP <= 0 || e.Build < 1 {
			continue
		}
		p := g.byPlayer[e.Owner]
		m := &o.metrics[p.ID]
		switch e.Kind {
		case "scout", "heavy", "guard":
			o.lastArmy = append(o.lastArmy, e)
		case "worker":
			if e.ord.kind == "mine" {
				if q := g.alive(e.ord.target); q != nil && distance(pos(q), p.home) > 10 {
					m.assignedWorkerSeconds++
				}
			}
		case "relay":
			if e.presence == p.Team {
				m.occupiedSeconds++
			}
		case "depot":
			if m.farReady == 0 && distance(pos(e), p.home) > 11.5 {
				m.farReady = g.tick / Hz
			}
		case "tower":
			if distance(pos(e), p.home) <= 7.5 {
				continue
			}
			if m.frontReady == 0 {
				m.frontReady = g.tick / Hz
			}
			if e.cooldown > 0 {
				m.firingSeconds++
			}
			for _, r := range o.relays {
				if distance(pos(e), pos(r)) <= e.spec.Range && g.world.clearRay(cell(pos(e)), cell(pos(r))) {
					m.coveringSeconds++
					break
				}
			}
		}
	}
}

package sim

import "strings"

// IsOut reports authoritative elimination, not a client request or its
// connection status. An unassigned seat can never become a spectator.
func (g *Game) IsOut(id int) bool {
	return id >= 1 && id < len(g.byPlayer) && g.byPlayer[id] != nil && g.byPlayer[id].out
}

// SpectatorView only projects state. The room must also verify the matching
// round, authenticated seat and explicit choice to watch before calling it.
func (g *Game) SpectatorView(id int) (State, bool) {
	if !g.IsOut(id) {
		return State{}, false
	}
	s := g.View(id)
	if g.mode != "ffa" { // Fail closed; do not extend the team's vision.
		return s, true
	}

	// Omniscient FFA view shows the world, not the other players' private
	// accounts, command queues, research, goals, events or production.
	s.Fog = strings.Repeat("2", s.W*s.H)
	s.Terrain = string(g.world.terrain)
	s.RememberedBuildings = nil
	if s.PublicTerrain != "" {
		s.OreMemory = make([]int, len(g.deposits))
		for i, id := range g.depositActors {
			if a := g.alive(id); a != nil {
				s.OreMemory[i] = a.HP
			}
		}
	}
	s.Ore, s.Pop, s.Cap = 0, 0, 0
	s.Technologies = nil
	s.Events = []Event{}
	if !s.Over {
		for i, score := range s.Scores {
			s.Scores[i] = Score{ID: score.ID, Score: score.Score, Out: score.Out}
		}
	}
	s.Entities = make([]Entity, 0, len(g.actors))
	for _, e := range g.actors {
		if e.HP <= 0 {
			continue
		}
		v := Entity{Mod: e.Mod, Moving: e.Moving, Morph: e.Morph, Linked: e.Linked, ID: e.ID, Owner: e.Owner, Kind: e.Kind, X: wirePos(e.X), Y: wirePos(e.Y),
			Shield: e.Shield, HP: e.HP, MaxHP: e.MaxHP, Build: wireProgress(e.Build)}
		if g.standard {
			v.MaxShield = e.spec.Shield
		}
		if e.Kind == "relay" {
			n := captureTicks
			if e.Owner != 0 {
				n = stealTicks
			}
			v.Progress = wireProgress(float64(e.claim) / float64(n))
		}
		s.Entities = append(s.Entities, v)
	}
	return s, true
}

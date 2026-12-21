package sim

const (
	SkirmishTeamArena = "arena-teams"
	skirmishTeamSize  = 33
)

func teamArenaWorld() world {
	const size = skirmishTeamSize
	w := world{size: size, terrain: make([]byte, size*size), sightCache: make(map[int][]uint16)}
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			c := byte('.')
			if x == 0 || y == 0 || x == size-1 || y == size-1 ||
				x >= 15 && x <= 17 && (y <= 6 || y >= 14 && y <= 18 || y >= 26) {
				c = '#'
			}
			w.terrain[w.idx(x, y)] = c
		}
	}
	return w
}

// Arena seat assignment is fixed for the series. A declared exit leaves a
// vacant squad but doesn't turn that seat into a bot or a normal-game team.
func NewTeamArenaFight(players [4]Player, rosters [4]ArenaRoster, departed [4]bool, seed int64, fight int) *Game {
	if fight < 1 || fight > 3 {
		return nil
	}
	const size = skirmishTeamSize
	g := &Game{world: teamArenaWorld(), byID: make(map[int]*actor), seed: uint64(seed),
		end: skirmishFightTicks, mode: "teams", objective: SkirmishObjective}
	var counts [3]int
	humans := 0
	for i, p := range players {
		if p.ID < 1 || p.ID > 8 || g.byPlayer[p.ID] != nil || p.Team < 1 || p.Team > 2 ||
			!rosters[i].valid() {
			return nil
		}
		if !p.Bot {
			humans++
		}
		wing := counts[p.Team]
		if wing >= 2 {
			return nil
		}
		counts[p.Team]++
		p.Faction = ""
		bank := (int(g.seed&1) + p.Team - 1 + fight - 1) & 1
		x, middle := 5.5, 9.5+14*float64(wing)
		if bank == 1 {
			x, middle = size-x, size-middle
		}
		state := &playerState{Player: p, home: vec{x, middle}, out: departed[i], memory: make([]byte, size*size)}
		if p.Bot {
			state.bot.phase = (p.ID - 1) * 3 % 12
		}
		g.players = append(g.players, state)
		g.byPlayer[p.ID] = state
		if g.teamSight[p.Team] == nil {
			g.teamSight[p.Team] = make([]byte, size*size)
		}
		g.nextID[p.ID] = uint32((fight - 1) * 8)
		if departed[i] {
			continue
		}
		for slot, k := range rosters[i] {
			dy := float64(slot-1) * 1.35
			if bank == 1 {
				dy = -dy
			}
			g.createAt(p.ID, k, vec{x, middle + dy}, true)
		}
	}
	if humans == 0 {
		return nil
	}
	g.reveal()
	return g
}

// Arena bots use familiar orders towards public terrain. They do not run the
// normal base/technology AI or query hidden actors; the same assault action
// handles any legitimately exposed opposition. At a cleared end they sweep
// the other lane via the far bank; no repeated replan during an active route.
func (g *Game) teamArenaBotStep(p *playerState) {
	var ids [3]int
	var n int
	for _, a := range g.actors {
		if a.Owner != p.ID || a.HP <= 0 {
			continue
		}
		if a.ord.kind != "" && a.ord.kind != "hold" {
			return
		}
		ids[n] = a.ID
		n++
	}
	if n == 0 {
		return
	}
	x, y := skirmishTeamSize-p.home.x, p.home.y
	if p.bot.routeSide == 1 {
		y = skirmishTeamSize - y
	}
	if g.Command(p.ID, Command{Op: "assault", IDs: ids[:n], X: x, Y: y}) == nil {
		p.bot.routeSide = 1 - p.bot.routeSide
	}
}

func (g *Game) decideTeamArena() {
	var alive [3]bool
	for _, e := range g.actors {
		if e.Owner > 0 && e.HP > 0 {
			alive[g.team(e.Owner)] = true
		}
	}
	switch {
	case !alive[1] && !alive[2]:
		g.finish(0, "double")
	case !alive[1]:
		g.finish(2, "eliminated")
	case !alive[2]:
		g.finish(1, "eliminated")
	case g.tick >= g.end:
		g.finish(0, "timeout")
	}
}

// Only a deliberate room leave reaches this method, not an SSE disconnect.
// Do not call the ordinary elimination helper: that would emit HQ loss.
func (g *Game) RemoveTeamArenaSquad(id int) {
	if g.over || g.objective != SkirmishObjective || g.mode != "teams" ||
		id < 1 || id > 8 || g.byPlayer[id] == nil || g.byPlayer[id].out {
		return
	}
	g.byPlayer[id].out = true
	for _, e := range g.actors {
		if e.Owner == id {
			e.HP = 0
		}
	}
	g.removeDead()
	g.reveal()
	g.decideTeamArena()
}

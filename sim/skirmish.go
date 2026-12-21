package sim

const (
	SkirmishObjective  = "skirmish"
	SkirmishArena      = "arena"
	skirmishSize       = 25
	skirmishFightTicks = 50 * Hz
)

type ArenaRoster [3]string

func FirstArenaRoster() ArenaRoster { return ArenaRoster{"scout", "guard", "heavy"} }

func (a ArenaRoster) Swap(pick string) (ArenaRoster, bool) {
	switch pick {
	case "keep":
	case "recon":
		if a[0] == "scout" {
			a[0] = "pulse"
		} else {
			a[0] = "scout"
		}
	case "line":
		if a[1] == "guard" {
			a[1] = "interceptor"
		} else {
			a[1] = "guard"
		}
	default:
		return a, false
	}
	return a, true
}

func (a ArenaRoster) valid() bool {
	return (a[0] == "scout" || a[0] == "pulse") && (a[1] == "guard" || a[1] == "interceptor") && a[2] == "heavy"
}

func arenaWorld() world {
	w := world{size: skirmishSize, terrain: make([]byte, skirmishSize*skirmishSize), sightCache: make(map[int][]uint16)}
	for y := 0; y < skirmishSize; y++ {
		for x := 0; x < skirmishSize; x++ {
			c := '.'
			if x == 0 || y == 0 || x == skirmishSize-1 || y == skirmishSize-1 ||
				(x >= 11 && x <= 13 && (y >= 5 && y <= 8 || y >= 16 && y <= 19)) {
				c = '#'
			}
			w.terrain[w.idx(x, y)] = byte(c)
		}
	}
	return w
}

// This reuses the ordinary authoritative movement, targeting, damage and
// private sight; only creation, stock specs and the end condition are special.
func NewArenaFight(players [2]Player, roster [2]ArenaRoster, seed int64, fight int) *Game {
	if fight < 1 || fight > 3 || players[0].ID == players[1].ID {
		return nil
	}
	g := &Game{world: arenaWorld(), byID: make(map[int]*actor), seed: uint64(seed),
		end: skirmishFightTicks, mode: "ffa", objective: SkirmishObjective}
	for i, p := range players {
		if p.Bot || p.ID < 1 || p.ID > 8 || !roster[i].valid() {
			return nil
		}
		p.Team = p.ID
		p.Faction = ""
		side := (int(g.seed&1) + i + fight - 1) & 1
		x := []float64{4.5, 20.5}[side]
		home := vec{x, 12.5}
		state := &playerState{Player: p, home: home, memory: make([]byte, skirmishSize*skirmishSize)}
		g.players = append(g.players, state)
		g.byPlayer[p.ID] = state
		g.teamSight[p.Team] = make([]byte, skirmishSize*skirmishSize)
		// Same seed and a disjoint range in the existing ID permutation on
		// each fight. Even a stale actor ID cannot hit a new live actor.
		g.nextID[p.ID] = uint32((fight - 1) * 8)
		for slot, k := range roster[i] {
			y := 12.5 + float64(slot-1)*1.5
			if side == 1 {
				y = 25 - y
			}
			g.createAt(p.ID, k, vec{x, y}, true)
		}
	}
	g.reveal()
	return g
}

func (g *Game) decideArena() {
	if g.mode == "teams" {
		g.decideTeamArena()
		return
	}
	var alive [9]bool
	for _, a := range g.actors {
		if a.Owner > 0 && a.HP > 0 {
			alive[a.Owner] = true
		}
	}
	left, right := g.players[0].ID, g.players[1].ID
	switch {
	case !alive[left] && !alive[right]:
		g.finish(0, "double")
	case !alive[left]:
		g.finish(right, "eliminated")
	case !alive[right]:
		g.finish(left, "eliminated")
	case g.tick >= g.end:
		g.finish(0, "timeout")
	}
}

func (g *Game) ArenaOutcome() (winner int, reason string, tick int) {
	if g.objective != SkirmishObjective || !g.over {
		return 0, "", 0
	}
	return g.winner, g.reason, g.tick
}

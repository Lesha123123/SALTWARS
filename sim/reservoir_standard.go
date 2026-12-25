package sim

import (
	"fmt"
	"slices"
)

// Fixed Standard board uses the exact existing four-seat reservoir shoreline
// (77 -> 154). Eight authored occupied/unoccupied starts and distinct nearby
// expansions are static; Classic keeps its old 65/77-cell layout and roster.
const reservoirStandardSize = 154
const reservoirStandardDesc = "Четыре моста ведут в обход центральной станции. В каждом углу есть места для баз с группами соляных жил."
const reservoirTeamsProblem = "«Резервуар»: нужны две равные команды от 1×1 до 4×4."
const reservoirPlayersProblem = "«Резервуар»: нужно от 2 до 8 игроков."

type reservoirBase struct {
	home, expansion, inward, oreward vec
}

// Ordered by bank, then north to south. Each quadrant has two homes and
// two separate expansion pads. Opposite sides are exact reflected geometry;
// the old broad peripheral bridges remain clear of the relocated side stock.
var reservoirBases = [...]reservoirBase{
	{vec{12.5, 16.5}, vec{26.5, 16.5}, vec{1, 0}, vec{0, -1}},
	{vec{12.5, 31.5}, vec{26.5, 31.5}, vec{1, 0}, vec{0, 1}},
	{vec{12.5, 122.5}, vec{26.5, 122.5}, vec{1, 0}, vec{0, -1}},
	{vec{12.5, 137.5}, vec{26.5, 137.5}, vec{1, 0}, vec{0, 1}},
	{vec{141.5, 16.5}, vec{127.5, 16.5}, vec{-1, 0}, vec{0, -1}},
	{vec{141.5, 31.5}, vec{127.5, 31.5}, vec{-1, 0}, vec{0, 1}},
	{vec{141.5, 122.5}, vec{127.5, 122.5}, vec{-1, 0}, vec{0, -1}},
	{vec{141.5, 137.5}, vec{127.5, 137.5}, vec{-1, 0}, vec{0, 1}},
}

func reservoirStandardFormats() []MapFormat {
	return []MapFormat{{Mode: "teams", Players: []int{2, 4, 6, 8}}, {Mode: "ffa", Players: []int{2, 3, 4, 5, 6, 7, 8}}}
}
func reservoirStandardStartProblem(mode string, total, team1, team2 int) string {
	for _, f := range reservoirStandardFormats() {
		if f.Mode != mode {
			continue
		}
		if mode == "teams" && (!slices.Contains(f.Players, total) || team1 != team2 || team1+team2 != total) {
			return reservoirTeamsProblem
		}
		if slices.Contains(f.Players, total) {
			return ""
		}
	}
	return reservoirPlayersProblem
}
func reservoirStandardOption(m Option) Option {
	m.Size = reservoirStandardSize
	m.Formats = reservoirStandardFormats()
	m.Desc = fmt.Sprintf("%s 2–8 игроков, %d × %d м.", reservoirStandardDesc, m.Size, m.Size)
	return m
}
func reservoirStandardLayout() mapLayout {
	// The existing one central control point, at exactly the old position.
	return fixedObjectives(reservoirMap, vec{77, 77})
}
func reservoirStandardWorld() world {
	w := newReservoir(reservoirStandardSize / 2)
	n, old := w.width(), w.terrain
	w.size = reservoirStandardSize
	w.terrain = make([]byte, w.size*w.size)
	for i, t := range old {
		j := (i/n)*2*w.size + (i%n)*2
		w.terrain[j], w.terrain[j+1], w.terrain[j+w.size], w.terrain[j+w.size+1] = t, t, t, t
	}
	for i, b := range reservoirBases {
		w.starts[i] = b.home
	}
	w.fixedStarts = len(reservoirBases)
	return w
}

// Opposite teams receive exact 180-degree paired positions; one-player
// teams keep the diagonal duel. Smaller even teams fill one pad per
// quadrant before the remaining pads. FFA 4 uses a single equal home type
// on each quadrant; other counts distribute by the ordered perimeter.
func reservoirStandardSlot(mode string, total, i, team, used, rotation int) int {
	if mode != "teams" {
		if total == 4 {
			ring := [4]int{0, 4, 7, 3}
			if rotation&4 != 0 {
				ring = [4]int{1, 5, 6, 2}
			}
			return ring[(i+rotation)%4]
		}
		ring := [8]int{0, 4, 5, 6, 7, 3, 2, 1}
		return ring[(rotation+(i*8+total/2)/total)%8]
	}
	rows := [4]int{0, 3, 1, 2}
	if rotation&4 != 0 {
		rows = [4]int{1, 2, 0, 3}
	}
	row := rows[used^((rotation>>1)&1)]
	if team == 2 {
		row = 3 - row
	}
	return ((team-1)^(rotation&1))*4 + row
}

type reservoirVeinSpec struct {
	out, cross float64
	salt       int
}

// Home stock matches old expanded 4-vein arc 6900. Each new expansion
// uses three old 420*3 side-reserve values. Four original central stocks
// 840*3 remain. No rich-speed flag, no change to global extraction rates.
var reservoirHomeVeins = [...]reservoirVeinSpec{{4, -3, 1680}, {5, -1.5, 1860}, {5, 1.5, 1680}, {4, 3, 1680}}
var reservoirExpansionVeins = [...]reservoirVeinSpec{{4.75, -2.5, 1260}, {5.4, 0, 1260}, {4.75, 2.5, 1260}}

func (g *Game) addReservoirVein(at vec, amount, cluster int) *actor {
	e := g.createAt(0, "ore", at, true)
	e.HP, e.MaxHP = amount, amount
	if cluster == 0 {
		cluster = e.ID
	}
	e.oreCluster = cluster
	g.deposits = append(g.deposits, Objective{X: wirePos(at.x), Y: wirePos(at.y)})
	return e
}
func (g *Game) addReservoirCluster(b reservoirBase, at vec, specs []reservoirVeinSpec) {
	cluster := 0
	for _, v := range specs {
		q := at.add(b.oreward.scale(v.out)).add(b.inward.scale(v.cross))
		e := g.addReservoirVein(q, v.salt, cluster)
		cluster = e.oreCluster
	}
}
func (g *Game) addReservoirStandardResources() {
	for _, b := range reservoirBases {
		g.baseSites = append(g.baseSites, Objective{X: b.home.x, Y: b.home.y})
		g.addReservoirCluster(b, b.home, reservoirHomeVeins[:])
	}
	for _, b := range reservoirBases {
		g.baseSites = append(g.baseSites, Objective{X: b.expansion.x, Y: b.expansion.y})
		g.addReservoirCluster(b, b.expansion, reservoirExpansionVeins[:])
	}
	for _, p := range []vec{{67, 73}, {67, 81}, {87, 73}, {87, 81}} {
		g.addReservoirVein(p, 2520, 0)
	}
}

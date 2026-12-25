package sim

import (
	"fmt"
	"slices"
)

// New Standard matches use the existing four-seat Dams terrain (77 -> 154).
// Content and start occupancy are separate. Historical Classic uses its
// original sizes, banks, resources and roster validation.
const damsStandardSize = 154
const damsStandardDesc = "Два фронта на отдельных насыпях. Меняйте фронт через тыл. Рядом с отмеченными местами для баз находятся скопления соли."
const damsTeamsProblem = "«Две дамбы»: нужны две равные команды от 1×1 до 4×4."
const damsPlayersProblem = "«Две дамбы»: нужно от 2 до 8 игроков."

type damsBase struct{ home, expansion, inward vec }

var damsBases = [...]damsBase{
	{vec{17.5, 35.5}, vec{34.5, 35.5}, vec{1, 0}},
	{vec{17.5, 63.5}, vec{34.5, 63.5}, vec{1, 0}},
	{vec{17.5, 90.5}, vec{34.5, 90.5}, vec{1, 0}},
	{vec{17.5, 118.5}, vec{34.5, 118.5}, vec{1, 0}},
	{vec{136.5, 35.5}, vec{119.5, 35.5}, vec{-1, 0}},
	{vec{136.5, 63.5}, vec{119.5, 63.5}, vec{-1, 0}},
	{vec{136.5, 90.5}, vec{119.5, 90.5}, vec{-1, 0}},
	{vec{136.5, 118.5}, vec{119.5, 118.5}, vec{-1, 0}},
}

func damsStandardFormats() []MapFormat {
	return []MapFormat{{Mode: "teams", Players: []int{2, 4, 6, 8}}, {Mode: "ffa", Players: []int{2, 3, 4, 5, 6, 7, 8}}}
}
func damsStandardStartProblem(mode string, total, team1, team2 int) string {
	for _, f := range damsStandardFormats() {
		if f.Mode != mode {
			continue
		}
		if mode == "teams" && (!slices.Contains(f.Players, total) || team1 != team2 || team1+team2 != total) {
			return damsTeamsProblem
		}
		if slices.Contains(f.Players, total) {
			return ""
		}
	}
	return damsPlayersProblem
}
func damsStandardOption(m Option) Option {
	m.Size = damsStandardSize
	m.Formats = damsStandardFormats()
	m.Desc = fmt.Sprintf("%s 2–8 игроков, %d × %d м.", damsStandardDesc, m.Size, m.Size)
	return m
}

func damsStandardLayout() mapLayout {
	// Old control points, one per crossing, unchanged.
	old := fixedObjectives(damsMap, vec{38.5, 38.5})
	for i := range old.objectives {
		old.objectives[i] = old.objectives[i].scale(2)
	}
	return old
}
func damsStandardWorld() world {
	w := newFixedWorld(damsMap, damsStandardSize/2)
	n, old := w.width(), w.terrain
	w.size = damsStandardSize
	w.terrain = make([]byte, w.size*w.size)
	for i, t := range old {
		j := (i/n)*2*w.size + (i%n)*2
		w.terrain[j], w.terrain[j+1], w.terrain[j+w.size], w.terrain[j+w.size+1] = t, t, t, t
	}
	for i, b := range damsBases {
		w.starts[i] = b.home
	}
	w.fixedStarts = len(damsBases)
	return w
}

// Opposing teams have identical mirrored rows. Smaller teams occupy inner
// slots first. FFA seats are spaced around the perimeter; odd rosters need
// not be perfectly paired but never concentrate more than ceil(n/2) on a bank.
func damsStandardSlot(mode string, total, i, team, used, rotation int) int {
	if mode != "teams" {
		perimeter := [8]int{0, 4, 5, 6, 7, 3, 2, 1}
		return perimeter[(rotation+(i*8+total/2)/total)%8]
	}
	rows := [4]int{1, 2, 0, 3}
	row := rows[used]
	if used < 2 {
		row = rows[used^((rotation>>1)&1)]
	} else {
		row = rows[used^((rotation>>2)&1)]
	}
	return ((team-1)^(rotation&1))*4 + row
}

type damsVeinSpec struct {
	forward, lateral float64
	salt             int
}

// Home stock = old Standard four-vein 6900 at each potential site.
// Expansion reserve = three veins of the old side-vein stock, 440×3.
// These are authored geometry/budget candidates; no extraction rate change.
// Superseded four old standalone flanks are accounted for as the new groups;
// no extra overlapping duplicates. The two central 860×3 reserves stay.
var damsHomeVeins = [...]damsVeinSpec{{4, -3, 1680}, {5, -1.5, 1860}, {5, 1.5, 1680}, {4, 3, 1680}}
var damsExpansionVeins = [...]damsVeinSpec{{4.75, -2.5, 1320}, {5.4, 0, 1320}, {4.75, 2.5, 1320}}

func (g *Game) addDamsVein(at vec, amount, cluster int) *actor {
	e := g.createAt(0, "ore", at, true)
	e.HP, e.MaxHP = amount, amount
	if cluster == 0 {
		cluster = e.ID
	}
	e.oreCluster = cluster
	g.deposits = append(g.deposits, Objective{X: wirePos(at.x), Y: wirePos(at.y)})
	return e
}
func (g *Game) addDamsCluster(b damsBase, at vec, specs []damsVeinSpec) {
	cluster := 0
	for _, v := range specs {
		q := at.add(b.inward.scale(v.forward)).add(vec{0, v.lateral})
		e := g.addDamsVein(q, v.salt, cluster)
		cluster = e.oreCluster
	}
}
func (g *Game) addDamsStandardResources() {
	for _, b := range damsBases {
		g.baseSites = append(g.baseSites, Objective{X: b.home.x, Y: b.home.y})
		g.addDamsCluster(b, b.home, damsHomeVeins[:])
	}
	for _, b := range damsBases {
		g.baseSites = append(g.baseSites, Objective{X: b.expansion.x, Y: b.expansion.y})
		g.addDamsCluster(b, b.expansion, damsExpansionVeins[:])
	}
	g.addDamsVein(vec{77, 43}, 2580, 0)
	g.addDamsVein(vec{77, 111}, 2580, 0)
}

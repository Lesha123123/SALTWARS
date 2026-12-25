package sim

import (
	"fmt"
	"slices"
)

// Standard-only authored pilot. Coordinates already belong to the final
// 154-cell world; no per-seat resizing, salt snapping or seed rotation of
// physical geometry. Classic newFixedWorld / expandBoard remain unchanged.
const quarryStandardSize = 154
const quarryStandardDesc = "Два открытых съезда ведут к большой жиле на дне. Вокруг чаши есть места для новых баз с собственными скоплениями соли."
const quarryTeamsProblem = "«Нижний карьер»: нужны две равные команды от 1×1 до 4×4."
const quarryPlayersProblem = "«Нижний карьер»: нужно от 2 до 8 игроков."

type quarryBase struct {
	home, expansion vec
	in, lateral     vec
}

// Clockwise around the outside. Home and expansion centres are exact build
// cell centres. Mid-side pairs preserve old 2×2 slots (at most .5 m shift).
// Left and right sets are mirrored; northern/southern seats fill the wide
// gaps for FFA. Each of the 16 sites exists even when nobody starts there.
var quarryBases = [...]quarryBase{
	{vec{49.5, 17.5}, vec{49.5, 36.5}, vec{0, 1}, vec{1, 0}},
	{vec{104.5, 17.5}, vec{104.5, 36.5}, vec{0, 1}, vec{-1, 0}},
	{vec{136.5, 63.5}, vec{117.5, 63.5}, vec{-1, 0}, vec{0, 1}},
	{vec{136.5, 90.5}, vec{117.5, 90.5}, vec{-1, 0}, vec{0, 1}},
	{vec{104.5, 136.5}, vec{104.5, 117.5}, vec{0, -1}, vec{-1, 0}},
	{vec{49.5, 136.5}, vec{49.5, 117.5}, vec{0, -1}, vec{1, 0}},
	{vec{17.5, 90.5}, vec{36.5, 90.5}, vec{1, 0}, vec{0, 1}},
	{vec{17.5, 63.5}, vec{36.5, 63.5}, vec{1, 0}, vec{0, 1}},
}

func quarryStandardFormats() []MapFormat {
	return []MapFormat{{Mode: "teams", Players: []int{2, 4, 6, 8}}, {Mode: "ffa", Players: []int{2, 3, 4, 5, 6, 7, 8}}}
}

func quarryStandardStartProblem(mode string, total, team1, team2 int) string {
	for _, f := range quarryStandardFormats() {
		if f.Mode != mode {
			continue
		}
		if mode == "teams" && (!slices.Contains(f.Players, total) || team1 != team2 || team1+team2 != total) {
			return quarryTeamsProblem
		}
		if slices.Contains(f.Players, total) {
			return ""
		}
	}
	return quarryPlayersProblem
}

func quarryStandardOption(m Option) Option {
	m.Size = quarryStandardSize
	m.Formats = quarryStandardFormats()
	m.Desc = fmt.Sprintf("%s 2–8 игроков, размер %d × %d м.", quarryStandardDesc, m.Size, m.Size)
	return m
}

func quarryStandardLayout() mapLayout {
	m := float64(quarryStandardSize) / 2
	// Same objective centres as the older 4-player expanded board.
	return mapLayout{objectives: []vec{{m, m - 38}, {m - 32, m - 18}, {m + 32, m - 18}}}
}

func quarryStandardWorld() world {
	w := quarryStandardCoarseWorld()
	// Install the exact existing immutable artwork profile only after the
	// authored final dimensions/starts are known, before any vein, relay,
	// HQ, or worker is constructed. No resource relocation is permitted.
	w.installContact(quarryMap)
	return w
}

// Retain the independently accepted original rectangular mask as the source
// baseline. Only the Standard Quarry constructor applies the contact overlay.
func quarryStandardCoarseWorld() world {
	// Reuse the previously authored 77-cell collision mask exactly, scaled
	// twofold.
	w := newFixedWorld(quarryMap, quarryStandardSize/2)
	n, old := w.width(), w.terrain
	w.size = quarryStandardSize
	w.terrain = make([]byte, w.size*w.size)
	for i, t := range old {
		j := (i/n)*2*w.size + (i%n)*2
		w.terrain[j], w.terrain[j+1], w.terrain[j+w.size], w.terrain[j+w.size+1] = t, t, t, t
	}
	for i, b := range quarryBases {
		w.starts[i] = b.home
	}
	w.fixedStarts = len(quarryBases)
	return w
}

// Ordered opposing banks; prior 2×2 uses only slots 0 and 1 per bank.
// Seed swaps shores and row order, not sites, resources or topology.
func quarryStandardSlot(mode string, total, i, team, used, rotation int) int {
	if mode != "teams" {
		return (rotation + (i*8+total/2)/total) % 8
	}
	bank := [2][4]int{{7, 6, 0, 5}, {2, 3, 1, 4}}
	row := used
	if used < 2 {
		row = used ^ ((rotation >> 1) & 1)
	}
	if used >= 2 {
		row = used ^ ((rotation >> 2) & 1)
	}
	return bank[(team-1)^(rotation&1)][row]
}

// A legal authored ore position is already final. Unlike legacy addDeposit,
// never silently move a vein away from its individually tested coordinates.
func (g *Game) addQuarryVein(at vec, amount, cluster int) *actor {
	e := g.createAt(0, "ore", at, true)
	e.HP, e.MaxHP = amount, amount
	if cluster == 0 {
		cluster = e.ID
	}
	e.oreCluster = cluster
	g.deposits = append(g.deposits, Objective{X: wirePos(at.x), Y: wirePos(at.y)})
	return e
}

type quarryVeinSpec struct {
	forward, lateral float64
	salt             int
}

var quarryHomeVeins = [...]quarryVeinSpec{{4, -3, 1680}, {5, -1.5, 1860}, {5, 1.5, 1680}, {4, 3, 1680}}

// Existing secondary reserve amount (360×3) per vein. Three finite veins per
// expansion; balance candidate only, not a renormalisation of mining rates.
var quarryExpansionVeins = [...]quarryVeinSpec{{4.75, -2.5, 1080}, {5.4, 0, 1080}, {4.75, 2.5, 1080}}

func (g *Game) addQuarryCluster(b quarryBase, at vec, specs []quarryVeinSpec) {
	cluster := 0
	for _, v := range specs {
		q := at.add(b.in.scale(v.forward)).add(b.lateral.scale(v.lateral))
		e := g.addQuarryVein(q, v.salt, cluster)
		cluster = e.oreCluster
	}
}

func (g *Game) addQuarryStandardResources() {
	// Public descriptors contain only neutral coordinates, even where an
	// actual HQ is occupied or an ore cluster is depleted behind fog.
	for _, b := range quarryBases {
		g.baseSites = append(g.baseSites, Objective{X: b.home.x, Y: b.home.y})
		g.addQuarryCluster(b, b.home, quarryHomeVeins[:])
	}
	for _, b := range quarryBases {
		g.baseSites = append(g.baseSites, Objective{X: b.expansion.x, Y: b.expansion.y})
		g.addQuarryCluster(b, b.expansion, quarryExpansionVeins[:])
	}
	// Existing bowl reserve and two outside single veins, no rich-rate flag.
	g.addQuarryVein(vec{77, 79}, 4680, 0)
	g.addQuarryVein(vec{37, 43}, 1080, 0)
	g.addQuarryVein(vec{117, 43}, 1080, 0)
}

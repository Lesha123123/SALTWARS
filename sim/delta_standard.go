package sim

import (
	"fmt"
	"math"
	"slices"
)

// Fixed Standard-only Delta candidate. Preserve the old eight-seat 89→178
// rock mask and its axis-zero objective positions; the older generated
// worlds still exist for Classic and historical fixtures.
const deltaStandardSize = 178
const deltaStandardDesc = "Скальные гряды прерывают обзор. В центре соль добывается быстрее. По краям карты отмечены места для баз рядом со скоплениями соли."
const deltaTeamsProblem = "«Разлом»: нужны две равные команды от 1×1 до 4×4."
const deltaPlayersProblem = "«Разлом»: нужно от 2 до 8 игроков."

type deltaBase struct{ home, expansion vec }

// All 16 headquarters markers are exact construction-grid centres. Each
// base retains the old radial direction; four new-mapped axial homes differ
// from the previously unanchored centres by at most 0.71m.
var deltaBases = [...]deltaBase{
	{vec{88.5, 19.5}, vec{88.5, 37.5}},     // N
	{vec{138.5, 39.5}, vec{125.5, 52.5}},   // NE
	{vec{158.5, 88.5}, vec{140.5, 88.5}},   // E
	{vec{138.5, 138.5}, vec{125.5, 125.5}}, // SE
	{vec{89.5, 158.5}, vec{89.5, 140.5}},   // S
	{vec{39.5, 138.5}, vec{52.5, 125.5}},   // SW
	{vec{19.5, 89.5}, vec{37.5, 89.5}},     // W
	{vec{39.5, 39.5}, vec{52.5, 52.5}},     // NW
}

func deltaStandardFormats() []MapFormat {
	return []MapFormat{{Mode: "teams", Players: []int{2, 4, 6, 8}}, {Mode: "ffa", Players: []int{2, 3, 4, 5, 6, 7, 8}}}
}
func deltaStandardStartProblem(mode string, total, team1, team2 int) string {
	for _, f := range deltaStandardFormats() {
		if f.Mode != mode {
			continue
		}
		if mode == "teams" && (!slices.Contains(f.Players, total) || team1 != team2 || team1+team2 != total) {
			return deltaTeamsProblem
		}
		if slices.Contains(f.Players, total) {
			return ""
		}
	}
	return deltaPlayersProblem
}
func deltaStandardOption(m Option) Option {
	m.Size = deltaStandardSize
	m.Formats = deltaStandardFormats()
	m.Desc = fmt.Sprintf("%s 2–8 игроков, %d × %d м.", deltaStandardDesc, m.Size, m.Size)
	return m
}
func deltaStandardLayout() mapLayout {
	old := mapOf("delta", deltaStandardSize/2, 0)
	for i := range old.objectives {
		old.objectives[i] = old.objectives[i].scale(2)
	}
	return old
}
func deltaStandardWorld() world {
	w := newWorld("delta", deltaStandardSize/2, 0)
	n, old := w.width(), w.terrain
	w.size = deltaStandardSize
	w.terrain = make([]byte, w.size*w.size)
	for i, t := range old {
		j := (i/n)*2*w.size + (i%n)*2
		w.terrain[j], w.terrain[j+1], w.terrain[j+w.size], w.terrain[j+w.size+1] = t, t, t, t
	}
	for i, b := range deltaBases {
		w.starts[i] = b.home
	}
	w.fixedStarts = len(deltaBases)
	return w
}

// Opposite seats have identical geography and economics. For teams,
// choose compact adjacent arcs on opposite half-rings; smaller rosters
// occupy central arc slots first. For FFA cyclic gaps differ by at most one.
// The seed only rotates occupied slots and never resources/objectives.
func deltaStandardSlot(mode string, total, i, team, used, rotation int) int {
	if mode != "teams" {
		return (rotation + (i*8+total/2)/total) % 8
	}
	rows := [4]int{1, 2, 0, 3}
	return (rotation + (team-1)*4 + rows[used]) % 8
}

type deltaVeinSpec struct {
	forward, lateral float64
	salt             int
}

// The old Standard three veins per start total 5670. Preserve that finite
// budget and ordinary extraction. Three expansion veins use the old
// ordinary midfield stock 560×3 each, now as a readable new base group.
// The eight old central rich veins stay at their exact pre-existing points
// with their 485×3 reserve and original extraction flag.
var deltaHomeVeins = [...]deltaVeinSpec{{-4, -2.8, 1950}, {-5.2, 0, 1770}, {-4, 2.8, 1950}}
var deltaExpansionVeins = [...]deltaVeinSpec{{4, -2.8, 1680}, {5.2, 0, 1680}, {4, 2.8, 1680}}

func (g *Game) addDeltaVein(at vec, amount, cluster int, rich bool) *actor {
	e := g.createAt(0, "ore", at, true)
	e.HP, e.MaxHP, e.rich = amount, amount, rich
	if cluster == 0 {
		cluster = e.ID
	}
	e.oreCluster = cluster
	g.deposits = append(g.deposits, Objective{X: wirePos(at.x), Y: wirePos(at.y)})
	return e
}
func (g *Game) addDeltaCluster(b deltaBase, site vec, specs []deltaVeinSpec) {
	inward := b.expansion.sub(b.home).unit()
	side := vec{-inward.y, inward.x}
	cluster := 0
	for _, v := range specs {
		q := site.add(inward.scale(v.forward)).add(side.scale(v.lateral))
		a := g.addDeltaVein(q, v.salt, cluster, false)
		cluster = a.oreCluster
	}
}
func (g *Game) addDeltaStandardResources() {
	for _, b := range deltaBases {
		g.baseSites = append(g.baseSites, Objective{X: b.home.x, Y: b.home.y})
		g.addDeltaCluster(b, b.home, deltaHomeVeins[:])
	}
	for _, b := range deltaBases {
		g.baseSites = append(g.baseSites, Objective{X: b.expansion.x, Y: b.expansion.y})
		g.addDeltaCluster(b, b.expansion, deltaExpansionVeins[:])
	}
	// These are the old mapOf baseline positions; no snap or terrain edit.
	old := deltaStandardLayout()
	m := g.world.middle()
	for i := 0; i < old.coreCount; i++ {
		a := float64(2*i+1) * math.Pi / float64(old.coreCount)
		q := m.add(vec{math.Cos(a), math.Sin(a)}.scale(2 * old.centerRadius))
		g.addDeltaVein(q, old.coreOre*3, 0, true)
	}
}

package sim

import (
	"fmt"
	"math"
	"slices"
)

// Fixed Standard Ring uses the original four-seat artwork/terrain profile,
// independent of seat count and seed. Classic keeps its original radial
// generation, seed-rotated flank points, variable size and roster contract.
const ringMap = "ring"
const ringStandardSize = 154
const ringStandardDesc = "Первый захват центральной точки контроля открывает горные проходы для всех. До захвата можно пройти по диагональным обходам. Места для новых баз отмечены рядом со скоплениями соли."
const ringTeamsProblem = "«Перевал»: нужны две равные команды от 1×1 до 4×4."
const ringPlayersProblem = "«Перевал»: нужно от 2 до 8 игроков."

type ringBase struct{ home, expansion vec }

// Clockwise from north. Old eight starts snap at most .71 m onto the
// construction grid. Cardinal expansion centres shift tangentially by 5 m
// to clear the original flank relays and rock edges; diagonal centres keep
// two side approaches. Home→expansion distances differ by <.4 m. Opposite
// centres and routes are exact 180-degree partners.
var ringBases = [...]ringBase{
	{vec{76.5, 17.5}, vec{71.5, 38.5}},
	{vec{119.5, 34.5}, vec{104.5, 49.5}},
	{vec{136.5, 76.5}, vec{115.5, 71.5}},
	{vec{119.5, 119.5}, vec{104.5, 104.5}},
	{vec{77.5, 136.5}, vec{82.5, 115.5}},
	{vec{34.5, 119.5}, vec{49.5, 104.5}},
	{vec{17.5, 77.5}, vec{38.5, 82.5}},
	{vec{34.5, 34.5}, vec{49.5, 49.5}},
}

func (b ringBase) inward() vec { return b.expansion.sub(b.home).unit() }

func ringStandardFormats() []MapFormat {
	return []MapFormat{{Mode: "teams", Players: []int{2, 4, 6, 8}}, {Mode: "ffa", Players: []int{2, 3, 4, 5, 6, 7, 8}}}
}
func ringStandardStartProblem(mode string, total, team1, team2 int) string {
	for _, f := range ringStandardFormats() {
		if f.Mode != mode {
			continue
		}
		if mode == "teams" && (!slices.Contains(f.Players, total) || team1 != team2 || team1+team2 != total) {
			return ringTeamsProblem
		}
		if slices.Contains(f.Players, total) {
			return ""
		}
	}
	return ringPlayersProblem
}
func ringStandardOption(m Option) Option {
	m.Size = ringStandardSize
	m.Formats = ringStandardFormats()
	m.Desc = fmt.Sprintf("%s 2–8 игроков, %d × %d м.", ringStandardDesc, m.Size, m.Size)
	return m
}
func ringStandardLayout() mapLayout {
	// Axis zero is the authored ring77 mask, no seed-dependent change to
	// terrain/relay position. Both side relays and central gate kept.
	l := mapOf(ringMap, ringStandardSize/2, 0)
	for i := range l.objectives {
		l.objectives[i] = l.objectives[i].scale(2)
	}
	return l
}
func ringStandardWorld() world {
	w := newWorld(ringMap, ringStandardSize/2, 0)
	n, old := w.width(), w.terrain
	children := func(i int) [4]int { j := 4*n*(i/n) + 2*(i%n); return [4]int{j, j + 1, j + 2*n, j + 2*n + 1} }
	w.size = ringStandardSize
	w.terrain = make([]byte, w.size*w.size)
	for i, t := range old {
		for _, j := range children(i) {
			w.terrain[j] = t
		}
	}
	gates := w.passCells
	w.passCells = nil
	for _, i := range gates {
		for _, j := range children(i) {
			w.passCells = append(w.passCells, j)
		}
	}
	for i, b := range ringBases {
		w.starts[i] = b.home
	}
	w.fixedStarts = len(ringBases)
	return w
}

// Opposite matched team seats occupy contiguous sectors, inner neighbours
// first. Seed rotates both teams together: it changes occupancy, not the
// world. FFA uses round-to-nearest evenly spaced slots around the ring.
func ringStandardSlot(mode string, total, i, team, used, rotation int) int {
	if mode != "teams" {
		return (rotation + (i*8+total/2)/total) % 8
	}
	order := [4]int{0, 1, -1, 2}
	return (rotation + order[used] + (team-1)*4 + 8) % 8
}

type ringVeinSpec struct {
	forward, lateral float64
	salt             int
}

// Preserve old total finite salt exactly. Old home group had 2340/2700/
// 2340; split the middle vein into two 1350 veins with a clear corridor.
// Old single midfield 1800 is now a three-vein expansion (600 each).
// Four contested core reserves remain 1710 each, not rich.
var ringHomeVeins = [...]ringVeinSpec{{4, -3.5, 2340}, {5, -2, 1350}, {5, 2, 1350}, {4, 3.5, 2340}}
var ringExpansionVeins = [...]ringVeinSpec{{4.75, -2.5, 600}, {5.4, 0, 600}, {4.75, 2.5, 600}}

func (g *Game) addRingVein(at vec, amount, cluster int) *actor {
	e := g.createAt(0, "ore", at, true)
	e.HP, e.MaxHP = amount, amount
	if cluster == 0 {
		cluster = e.ID
	}
	e.oreCluster = cluster
	g.deposits = append(g.deposits, Objective{X: wirePos(at.x), Y: wirePos(at.y)})
	return e
}
func (g *Game) addRingCluster(b ringBase, at vec, specs []ringVeinSpec) {
	in := b.inward()
	side := vec{-in.y, in.x}
	cluster := 0
	for _, v := range specs {
		q := at.add(in.scale(v.forward)).add(side.scale(v.lateral))
		// Deliberate authored quarter-metre coordinates, not terrain snapping:
		// 180-degree counterparts and public marker positions are exact.
		q = vec{math.Round(q.x*4) / 4, math.Round(q.y*4) / 4}
		e := g.addRingVein(q, v.salt, cluster)
		cluster = e.oreCluster
	}
}
func (g *Game) addRingStandardResources() {
	for _, b := range ringBases {
		g.baseSites = append(g.baseSites, Objective{X: b.home.x, Y: b.home.y})
		g.addRingCluster(b, b.home, ringHomeVeins[:])
	}
	for _, b := range ringBases {
		g.baseSites = append(g.baseSites, Objective{X: b.expansion.x, Y: b.expansion.y})
		g.addRingCluster(b, b.expansion, ringExpansionVeins[:])
	}
	l := ringStandardLayout()
	m := g.world.middle()
	// Keep the old central vein coordinates in the same four places inside
	// the ridge, rather than silently snapping or duplicating them.
	for i := 0; i < l.coreCount; i++ {
		a := (float64(2*i) + .5) * math.Pi / float64(l.coreCount)
		g.addRingVein(m.add(vec{math.Cos(a), math.Sin(a)}.scale(2*l.centerRadius)), l.coreOre*3, 0)
	}
}

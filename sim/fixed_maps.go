package sim

import "math"

const (
	quarryMap = "quarry"
	damsMap   = "dams"
)

func fixedBoard(id string) bool { return id == reservoirMap || id == quarryMap || id == damsMap }

// RadialMaps names the two historical boards. Tests and legacy offline
// simulations with 8-slot/radial geometry keep their original fixtures.
func RadialMaps() []Option {
	return []Option{
		{ID: "ring", Name: "Перевал", Desc: "Первый захват центральной станции открывает горные проходы для всех. До захвата можно пройти в обход."},
		{ID: "delta", Name: "Разлом", Desc: "Гряды закрывают обзор. В центре добыча занимает 2,5 с вместо 3,4 с до перегруза, но подходы уязвимы."},
	}
}

// MapStartProblem governs fixed boards. Old rooms and their
// arbitrary engine fixtures keep the legacy roster contract.
func MapStartProblem(id, mode, objective string, total, team1, team2 int) string {
	if m, ok := authoredBoard(id); ok {
		return authoredStartProblem(m, mode, total, team1, team2)
	}
	if id == ringMap {
		return ringStandardStartProblem(mode, total, team1, team2)
	}
	if id == damsMap {
		return damsStandardStartProblem(mode, total, team1, team2)
	}
	if id == quarryMap {
		return quarryStandardStartProblem(mode, total, team1, team2)
	}
	if id == reservoirMap {
		return reservoirStandardStartProblem(mode, total, team1, team2)
	}
	if id == "delta" {
		return deltaStandardStartProblem(mode, total, team1, team2)
	}
	return classicMapStartProblem(id, mode, objective, total, team1, team2)
}
func classicMapStartProblem(id, mode, objective string, total, team1, team2 int) string {
	if !fixedBoard(id) {
		return ""
	}
	if id == reservoirMap && mode != "teams" {
		if total >= 2 && total <= 4 {
			return ""
		}
		return "«Резервуар»: нужно от 2 до 4 игроков."
	}
	name := "Нижний карьер"
	if id == reservoirMap {
		name = "Резервуар"
	}
	if id == damsMap {
		name = "Две дамбы"
	}
	if mode != "teams" || (total != 2 && total != 4) {
		return "«" + name + "»: нужны команды 1×1 или 2×2."
	}
	if team1 != team2 || team1+team2 != total {
		return "«" + name + "»: распределите игроков поровну по командам."
	}
	return ""
}

func fixedObjectives(id string, m vec) mapLayout {
	if id == reservoirMap {
		return mapLayout{objectives: []vec{m}}
	}
	if id == quarryMap {
		return mapLayout{objectives: []vec{m.add(vec{0, -19}), m.add(vec{-16, -9}), m.add(vec{16, -9})}}
	}
	return mapLayout{objectives: []vec{m.add(vec{0, -13}), m.add(vec{0, 13})}, equalRelayPoints: 2}
}

func (w world) publicStarts() []vec {
	if w.fixedStarts > 0 {
		return w.starts[:w.fixedStarts]
	}
	return w.starts[:]
}

func newFixedWorld(id string, size int) world {
	if id == reservoirMap {
		return newReservoir(size)
	}
	w := world{size: size, terrain: make([]byte, size*size), sightCache: make(map[int][]uint16)}
	m := w.middle()
	startX := 24 + (float64(size)-65)/2
	var rows = []float64{0}
	if size >= 77 {
		rows = []float64{-7, 7}
	}
	for _, side := range []float64{-1, 1} {
		for _, y := range rows {
			w.starts[w.fixedStarts] = m.add(vec{side * startX, y})
			w.fixedStarts++
		}
	}
	damX := 15 + (float64(size)-65)/6
	for i := range w.terrain {
		x, y := w.xy(i)
		p := w.center(i)
		dx, dy := p.x-m.x, p.y-m.y
		rock := x == 0 || y == 0 || x == size-1 || y == size-1
		switch id {
		case quarryMap:
			dy--
			outer := dx*dx/(15*15) + dy*dy/(13*13)
			inner := dx*dx/(12*12) + dy*dy/(9*9)
			// The ring never opens or changes. The only two holes are the
			// west/east side ramps, wide enough for ordinary formations.
			rock = rock || (outer <= 1 && inner >= 1 && math.Abs(dy) > 2)
		case damsMap:
			// Between the two home banks there are exactly two straight
			// lanes; the outer shallows aren't a third crossing.
			rock = rock || (math.Abs(dx) <= damX && (math.Abs(dy) <= 10 || math.Abs(dy) > 22))
		}
		w.terrain[i] = '.'
		if rock {
			w.terrain[i] = '#'
		}
	}
	return w
}

func (g *Game) addFixedResources(id string) {
	if id == reservoirMap {
		g.addReservoirSalt()
		return
	}
	m := g.world.middle()
	amounts := []int{560, 620, 560}
	for _, home := range g.world.publicStarts() {
		side := 1.
		if home.x > m.x {
			side = -1.
		}
		for i, off := range []vec{{4, -3}, {5, 0}, {4, 4}} {
			g.addDeposit(home.add(vec{side * off.x, off.y}), amounts[i], false)
		}
	}
	if id == quarryMap {
		// Rich in reserve, not in extraction speed. Never set the rich flag.
		g.addDeposit(m.add(vec{0, 1}), 1560, false)
		for _, side := range []float64{-1, 1} {
			g.addDeposit(m.add(vec{side * 20, -17}), 360, false)
		}
	} else {
		for _, side := range []float64{-1, 1} {
			g.addDeposit(m.add(vec{0, side * 17}), 860, false)
			for _, x := range []float64{-21, 21} {
				g.addDeposit(m.add(vec{x, side * 17}), 440, false)
			}
		}
	}
}

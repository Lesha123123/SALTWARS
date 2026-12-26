package sim

// Every completed, living own Tkach contributes one share of ordinary
// construction power. Count actual unfinished foundations, never reserved
// plans or separate Siphon orders. These predicates are also used by View.
func (g *Game) irisConstructionSite(e *actor) bool {
	return g.standard && e != nil && e.Owner > 0 && e.HP > 0 && e.Build < 1 &&
		g.irisRace(g.byPlayer[e.Owner]) && standardSite(e.Kind)
}

func irisConstructionWorker(e *actor) bool {
	return e != nil && e.Kind == "worker" && e.HP > 0 && e.Build >= 1
}

func (s IrisConstructionState) share() float64 {
	if s.Sites == 0 || s.Workers >= s.Sites {
		return 1
	}
	return float64(s.Workers) / float64(s.Sites)
}

// Snapshot once immediately before the construction phase, after movement,
// new production and hits. A foundation completing earlier in actor order
// cannot give the remaining sites an extra share in the same tick.
func (g *Game) irisConstructionSnapshot() [9]IrisConstructionState {
	var byOwner [9]IrisConstructionState
	if !g.standard {
		return byOwner
	}
	hasIris := false
	for _, p := range g.players {
		if g.irisRace(p) {
			hasIris = true
			break
		}
	}
	if !hasIris {
		return byOwner
	}
	active := false
	for _, e := range g.solids {
		if g.irisConstructionSite(e) {
			byOwner[e.Owner].Sites++
			active = true
		}
	}
	if !active {
		return byOwner
	}
	for _, e := range g.actors {
		if irisConstructionWorker(e) && byOwner[e.Owner].Sites > 0 {
			byOwner[e.Owner].Workers++
		}
	}
	return byOwner
}

const irisConstructionExplanation = "Каждый живой готовый Ткач даёт мощность одной стройке независимо от приказов. Начатые незавершённые здания делят общую мощность поровну, но ни одно не строится быстрее обычного. Например, два Ткача на четыре стройки дают каждой половину скорости. Без Ткачей стройка ждёт, сохраняя прогресс. Сифоны строятся отдельно. Поток не расходуется."
const irisConstructionBuildingExplanation = "Указанное время относится к полной мощности. Начатые стройки поровну делят мощность всех живых готовых Ткачей, но не быстрее обычной скорости. Без Ткачей стройка ждёт, сохраняя прогресс."

func irisHomeTowerExplanation() string {
	return "Проектор строится в обычном темпе по общей доле мощности Ткачей, нападение на базу не ускоряет стройку."
}

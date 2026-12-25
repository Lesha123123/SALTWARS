package sim

import "errors"

const standardDeepSightDescription = "Око видит на 11 м в движении и на 15 м после 2 секунд стоянки вместо 10 и 13."

var technologyCatalog = [...]Technology{
	{ID: "field_repair", Faction: "forge", Name: "Полевая инженерия", Desc: "Открывает «Залп» в сборочном цехе. Сварщики восстанавливают до 7 вместо 4 здоровья за 1 ед. соли в секунду.", Building: "yard", Upgrade: "repairer", Unlock: "suppressor", Cost: 105, Seconds: 20},
	{ID: "interception", Faction: "drift", Name: "Скоростная рама", Desc: "Скорость всех «Соколов» растёт с 4,03 до 4,25 м/с.", Building: "yard", Upgrade: "interceptor", Cost: 95, Seconds: 20},
	{ID: "deep_sight", Faction: "prism", Name: "Дальний дозор", Desc: "У разведывательных машин «Око» обзор 9 в движении и 13 после 2 секунд стоянки вместо 8 и 11.", Building: "yard", Upgrade: "observer", Cost: 95, Seconds: 20},
}

type researchState struct {
	source, done int
	complete     bool
}

func factionTech(faction string) (Technology, bool) {
	for _, t := range technologyCatalog {
		if faction == t.Faction {
			return t, true
		}
	}
	return Technology{}, false
}

func (g *Game) spec(p *playerState, kind string) Spec {
	s := g.unitSpec(p, kind)
	if g.standard {
		faction := ""
		if p != nil {
			faction = p.Faction
		}
		s = standardDurability(faction, kind, standardSpec(faction, kind, s))
		return s
	}
	return s
}
func (g *Game) unitSpec(p *playerState, kind string) Spec {
	if p == nil || g.objective == SkirmishObjective {
		return baseSpecs[kind]
	}
	if isBastion(p) {
		switch kind {
		case bastionPair:
			return bastionPairSpec()
		case larvaKind:
			if g.standard {
				return larvaSpec
			}
		case cocoonKind:
			if g.standard {
				return cocoonSpec
			}
		case tumorKind:
			if g.standard {
				return tumorSpec
			}
		case carrierKind:
			if g.standard {
				return carrierSpec
			}
		case spiderPair:
			if g.standard {
				return spiderPairSpec
			}
		case bastionShield:
			return bastionShieldSpec()
		}
	}
	s := specFor(p.Faction, kind)
	if g.broodRace(p) && kind == "borer" && p.fleshActive {
		s.Range = fleshRange
	}
	if p.research.complete {
		switch kind {
		case "interceptor":
			if p.Faction == "drift" {
				s.Speed = 4.25
			}
		case "observer":
			if p.Faction == "prism" {
				s.Sight = 9
			}
		}
	}
	return s
}

func headquartersChoice(faction string) string {
	switch faction {
	case "forge":
		return "bulwark"
	case "drift":
		return "guide"
	case "prism":
		return "pulse"
	}
	return ""
}

func (g *Game) factionTraining(p *playerState, producerKind string) string {
	switch producerKind {
	case "hq":
		if isBastion(p) {
			return bastionPair
		}
		return headquartersChoice(p.Faction)
	case "yard":
		t, ok := g.techFor(p.Faction)
		if ok && t.Building == producerKind {
			return t.Upgrade
		}
	}
	return ""
}

func (g *Game) canTrain(p *playerState, producerKind, kind string) bool {
	if defs, ok := g.ordinaryGates(p, producerKind); ok {
		for _, r := range defs {
			if r.Kind == kind {
				return g.gateAllowed(p, r)
			}
		}
		return false
	}
	if producerKind == "yard" && p != nil {
		for _, k := range recruits[p.Faction] {
			if k == kind {
				return true
			}
		}
	}
	if isBastion(p) && producerKind == "yard" {
		return kind == "heavy"
	}
	for _, built := range baseSpecs[producerKind].Produces {
		if built == kind {
			return true
		}
	}
	return kind != "" && (g.factionTraining(p, producerKind) == kind || g.factionUnlock(p, producerKind) == kind)
}

func (g *Game) factionUnlock(p *playerState, producerKind string) string {
	if p == nil || !p.research.complete {
		return ""
	}
	t, ok := g.techFor(p.Faction)
	if ok && t.Building == producerKind {
		return t.Unlock
	}
	return ""
}

func (g *Game) produces(p *playerState, producerKind string) []string {
	if defs, ok := g.ordinaryGates(p, producerKind); ok {
		var out []string
		for _, r := range defs {
			if g.gateAllowed(p, r) {
				out = append(out, r.Kind)
			}
		}
		return out
	}
	if isBastion(p) && producerKind == "yard" {
		return []string{"heavy", "borer", "nurse"}
	}
	base := baseSpecs[producerKind].Produces
	if len(base) == 0 {
		return nil
	}
	res := append([]string(nil), base...)
	if kind := g.factionTraining(p, producerKind); kind != "" {
		res = append(res, kind)
	}
	if kind := g.factionUnlock(p, producerKind); kind != "" {
		res = append(res, kind)
	}
	if producerKind == "yard" {
		res = append(res, recruits[p.Faction]...)
	}
	return res
}

func (g *Game) tech(p *playerState, kind string, selected ...int) error {
	t, ok := g.techFor(p.Faction)
	if !ok || kind != t.ID {
		return errors.New("Эта технология недоступна вашей расы")
	}
	if p.research.complete || p.research.source != 0 {
		return errors.New("Технология уже заказана")
	}
	if p.ore < t.Cost {
		return errors.New("Не хватает соли на исследование")
	}
	var source *actor
	if g.broodRace(p) {
		if len(selected) != 1 {
			return errors.New("Выберите один свой готовый Яйцеклад")
		}
		e := g.alive(selected[0])
		if !g.owns(p, e) || e.Kind != t.Building || e.Build < 1 || e.Moving {
			return errors.New("Выберите один свой готовый Яйцеклад")
		}
		source = e
	}
	for _, e := range g.solids {
		if g.broodRace(p) {
			break
		}
		if g.owns(p, e) && e.Kind == t.Building && e.HP > 0 && e.Build >= 1 && (!g.standard || e.dismantler == 0) {
			source = e
			break
		}
	}
	if source == nil {
		return errors.New("Нужен готовый сборочный цех")
	}
	p.research = researchState{source: source.ID}
	p.ore -= t.Cost
	p.spent += t.Cost
	return nil
}

func (g *Game) stepTechnologies() {
	for _, p := range g.players {
		if p.research.source == 0 || p.out {
			continue
		}
		t, ok := g.techFor(p.Faction)
		if !ok {
			continue
		}
		source := g.alive(p.research.source)
		if source == nil {
			p.research = researchState{}
			g.emit("tech", "Исследование прервано: цех потерян", p.home, 0, 0, 1<<p.ID)
			continue
		}
		p.research.done++
		if p.research.done >= t.Seconds*Hz {
			p.research = researchState{complete: true}
			for _, e := range g.actors {
				if e.Owner == p.ID && e.HP > 0 && e.Kind == t.Upgrade {
					e.spec = g.spec(p, e.Kind)
				}
			}
			g.emit("tech", "Изучено: "+t.Name, pos(source), source.ID, 0, 1<<p.ID)
		}
	}
}

func (g *Game) technologyView(p *playerState) []TechState {
	t, ok := g.techFor(p.Faction)
	if !ok {
		return nil
	}
	s := TechState{ID: t.ID, State: "available"}
	if p.research.complete {
		s.State, s.Progress = "complete", 1
	} else if p.research.source != 0 {
		s.State, s.Progress = "researching", wireProgress(float64(p.research.done)/float64(t.Seconds*Hz))
	}
	return []TechState{s}
}

func (g *Game) stepRepairs() {
	if g.tick%Hz != 0 {
		return
	}
	for _, e := range g.actors {
		if e.Kind != "repairer" || e.HP <= 0 || e.ord.kind != "" && e.ord.kind != "hold" && e.ord.kind != "support" && e.ord.kind != "assault" || e.marching {
			continue
		}
		p := g.byPlayer[e.Owner]
		if p.out || p.ore < 1 {
			continue
		}
		var best *actor
		if e.ord.kind == "support" {
			best = g.assignedRepair(e, p)
		} else {
			distance := repairReach * repairReach
			for _, t := range g.actors {
				if !g.validSupportTarget(p, t) || t == e || t.HP >= t.MaxHP {
					continue
				}
				if d := pos(e).sub(pos(t)).len2(); d < distance && g.world.clearRay(g.world.cell(pos(e)), g.world.cell(pos(t))) {
					best, distance = t, d
				}
			}
		}
		if best != nil {
			repair := 4
			if p.research.complete {
				repair = 7
			}
			before := best.HP
			best.HP = min(best.MaxHP, best.HP+repair)
			if best.HP > before {
				g.emitSupport("support-repair", e, best)
			}
			p.ore--
			p.spent++
		}
	}
}

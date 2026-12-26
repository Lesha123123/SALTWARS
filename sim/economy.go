package sim

// Standard LAN matches use the same price list for the server, HUD and bots.
// The fixed-budget skirmish draft keeps its own rules.
var prices = map[string]int{
	"worker": 50, "scout": 60, "guard": 90, "heavy": 230, "bulwark": 110,
	"repairer": 110, "guide": 90, "pulse": 120, "observer": 110, "interceptor": 140,
	"suppressor": 150, "rocket": 190, "star": 180, "borer": 120, "nurse": 120,
	bastionShield: 120,
	"hq":          300, "yard": 110, "depot": 80, "tower": 180, "node": 110, "lab": 150,
}

// Effective production/build times from the accepted rules. Forge keeps its
// already-defined 0.8 site work multiplier exactly once.
const standardEvolutionCost = 100
const standardMartenModuleCost = 80
const standardEvolutionSeconds = 18

var standardTimes = map[string]float64{
	"worker": 10, "scout": 13, "guard": 14, "heavy": 25, "bulwark": 16, "repairer": 14,
	"guide": 13, "pulse": 14, "observer": 16, "interceptor": 16, "suppressor": 21,
	"rocket": 23, "star": 18, "borer": 13, "nurse": 16,
	"hq": 50, "yard": 19, "depot": 14, "tower": 20, "node": 17, "lab": 21,
}

func standardSite(kind string) bool {
	for _, k := range sites {
		if kind == k {
			return true
		}
	}
	return false
}

func standardSpec(faction, kind string, s Spec) Spec {
	if faction == "prism" {
		switch kind {
		case siphonKind:
			return siphonSpec
		case "worker":
			s.Name = irisWorkerName
			s.Desc = irisWorkerDesc
		case "hq":
			s.Desc = irisHQDesc
		}
	}
	if faction == BastionFaction {
		switch kind {
		case "hq":
			s.Desc = "Выращивает бойцов из местного запаса личинок. Новая личинка появляется каждые 11 с."
		case "yard":
			s.Desc = "Открывает Паука и Короеда в Матке. Здесь изучается Симбиоз."
		case "node":
			s.Desc = "Открывает Трутня в Матке. Слизь разрастается на один шаг каждые 6 с."
		case "lab":
			s.Desc = "Открывает Геркулеса в Матке и эволюции зданий."
		case "worker":
			s.Desc = "Нюхает соль; при фактическом начале строительства превращается в фундамент."
		case "depot":
			s.Desc = "Даёт 8 мест. Не принимает соль и не оставляет её при гибели. При Мутаторе эволюционирует в Носителя или Утробу."
		}
	}
	if faction == "" && (kind == bastionShield || kind == bastionPair) {
		s.Desc = standardDescriptions[BastionFaction][kind]
	}
	if kind == bastionPair {
		s.Cost = standardBastionPairCost
		s.Seconds = 28
	} else {
		if cost, ok := prices[kind]; ok {
			s.Cost = cost
		}
		if seconds, ok := standardTimes[kind]; ok {
			s.Seconds = seconds
		}
	}
	if faction == "prism" {
		switch kind {
		case "heavy":
			s.Cost = 250
		}
	}
	if standardSite(kind) {
		if faction == "forge" {
			s.Seconds *= .8
		}
		if kind == "hq" {
			// Independent HQ prices reflect the races' different expansion
			// economies. The ordinary baseline above is Marten's raw cost.
			switch faction {
			case "drift":
				s.Cost = 320
			case "prism":
				s.Cost = 340
			case BastionFaction:
				s.Cost = 280
			}
		}
		if faction == BastionFaction {
			// All sites spend one already-owned worker. Subtract its
			// cost exactly once; Matka costs 230 salt plus that worker.
			s.Cost = max(0, s.Cost-prices["worker"])
		}
	}

	if kind == "observer" {
		s.Desc = "Обзор 10 м в движении, 13 м после двух секунд стоянки. Исследование даёт 11 и 15 м. Скалы закрывают обзор. Без оружия."
	}
	if kind == "depot" {
		s.Desc = "Даёт дополнительные места для армии. Соль принимают только свои главные здания."
	}
	if s.Salvage > 0 {
		s.Salvage = s.Cost / 10
	}
	if desc := standardDescriptions[faction][kind]; desc != "" {
		s.Desc = desc
	} else if faction == "" {
		if desc := standardGenericDescriptions[kind]; desc != "" {
			s.Desc = desc
		}
	}
	return s
}
func StandardRules() Rules {
	r := Catalog()
	r.ConstructionSight = constructionSight
	for i, m := range r.Maps {
		if m.ID == quarryMap || m.ID == ringMap || m.ID == "delta" {
			m.Archived = true
		}
		if m.ID == damsMap {
			r.Maps[i] = damsStandardOption(m)
		} else if m.ID == quarryMap {
			r.Maps[i] = quarryStandardOption(m)
		} else if m.ID == reservoirMap {
			r.Maps[i] = reservoirStandardOption(m)
		} else if m.ID == "delta" {
			r.Maps[i] = deltaStandardOption(m)
		} else if m.ID == ringMap {
			r.Maps[i] = ringStandardOption(m)
		}
	}
	for _, id := range []string{"gorges", "aqueduct", "pinnacle-grove"} {
		if m, ok := authoredBoard(id); ok {
			r.Maps = append(r.Maps, m.option())
		}
	}
	r.PlayerColors = PlayerPalette()
	r.Sites["prism"][siphonKind] = siphonSpec
	r.Kinds[larvaKind] = larvaSpec
	r.Rosters[BastionFaction][larvaKind] = larvaSpec
	r.Kinds[cocoonKind] = cocoonSpec
	r.Rosters[BastionFaction][cocoonKind] = cocoonSpec
	r.Kinds[tumorKind] = tumorSpec
	r.Sites[BastionFaction][tumorKind] = tumorSpec
	r.Kinds[carrierKind] = carrierSpec
	r.Rosters[BastionFaction][carrierKind] = carrierSpec
	r.Kinds[spiderPair] = spiderPairSpec
	r.Rosters[BastionFaction][spiderPair] = spiderPairSpec
	r.MartenModuleCost = standardMartenModuleCost
	r.BastionEvolutionCost = standardEvolutionCost
	r.BastionEvolutionSeconds = standardEvolutionSeconds
	for i := range r.Factions {
		f := r.Factions[i].ID
		if name := standardRaceNames[f]; name != "" {
			r.Factions[i].Name = name
		}
		if desc := guideFactionIntro[f]; desc != "" {
			r.Factions[i].Desc = desc
		}
	}
	update := func(faction string, set map[string]Spec) {
		for k, s := range set {
			s = standardDurability(faction, k, standardSpec(faction, k, s))
			s.StandardSight = standardSight(k, faction, s.Sight, false, false, false)
			set[k] = s
		}
	}
	update("", r.Kinds)
	for faction, set := range r.Rosters {
		update(faction, set)
	}
	r.Production = map[string]map[string][]ProductionGate{}
	for faction, set := range r.Sites {
		update(faction, set)
		node := set["node"]
		node.SupportRadius = nodeSupportRadius(faction)
		set["node"] = node
		if tree, ok := ordinaryProduction[faction]; ok {
			r.Production[faction] = map[string][]ProductionGate{}
			for kind, defs := range tree {
				r.Production[faction][kind] = append([]ProductionGate(nil), defs...)
				s := set[kind]
				s.Produces = nil
				for _, rule := range defs {
					s.Produces = append(s.Produces, rule.Kind)
				}
				set[kind] = s
			}
		}
	}

	for i := range r.Technologies {
		r.Technologies[i].Cost += 15
		r.Technologies[i].Desc = standardTechnologyDescription(r.Technologies[i])
	}
	r.Technologies = append(r.Technologies, symbiosis)
	for i := range r.Technologies {
		t := &r.Technologies[i]
		t.Affected = technologyAffected(*t)
	}
	r.Specializations = standardSpecializationInfo()
	return r
}
func (g *Game) techFor(f string) (Technology, bool) {
	if g.standard && f == BastionFaction {
		return symbiosis, true
	}
	t, ok := factionTech(f)
	if g.standard && ok {
		t.Cost += 15
		t.Desc = standardTechnologyDescription(t)
	}
	return t, ok
}

func standardTechnologyDescription(t Technology) string {
	switch t.ID {
	case "field_repair":
		return "Открывает Залп в Роддоме. Сварщик восстанавливает до 7 здоровья за 1 ед. соли в секунду вместо 4."
	case "deep_sight":
		return standardDeepSightDescription
	default:
		return t.Desc
	}
}

package sim

import (
	"fmt"
	"maps"
	"slices"
)

type EncyclopediaDocument struct {
	Schema   int                   `json:"schema"`
	Version  string                `json:"version"`
	Factions []EncyclopediaFaction `json:"factions"`
	Entries  []*EncyclopediaEntry  `json:"entries"`
	Stats    []EncyclopediaStat    `json:"stats"`
	Modes    []EncyclopediaMode    `json:"modes"`
	Maps     []EncyclopediaMap     `json:"maps"`
	Sources  []string              `json:"sources"`
}
type EncyclopediaText struct {
	Title  string `json:"title"`
	Desc   string `json:"desc"`
	Source string `json:"source"`
}
type EncyclopediaFaction struct {
	ID        string             `json:"id"`
	Name      string             `json:"name"`
	Desc      string             `json:"desc"`
	Mechanics []EncyclopediaText `json:"mechanics"`
}
type EncyclopediaRequirement struct {
	Text    string `json:"text"`
	EntryID string `json:"entryId,omitempty"`
}
type EncyclopediaEntry struct {
	ID           string                    `json:"id"`
	Key          string                    `json:"key"`
	Faction      *string                   `json:"faction"`
	Category     string                    `json:"category"`
	Name         string                    `json:"name"`
	Role         string                    `json:"role"`
	Desc         string                    `json:"desc"`
	Availability string                    `json:"availability"`
	Stats        map[string]any            `json:"stats"`
	Requirements []EncyclopediaRequirement `json:"requirements"`
	Producers    []string                  `json:"producers"`
	Produces     []string                  `json:"produces"`
	Modes        []string                  `json:"modes"`
	Mechanics    []EncyclopediaText        `json:"mechanics"`
}
type EncyclopediaStat struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Unit  string `json:"unit"`
}
type EncyclopediaMode struct {
	ID        string             `json:"id"`
	Name      string             `json:"name"`
	Desc      string             `json:"desc"`
	Stats     map[string]any     `json:"stats"`
	Mechanics []EncyclopediaText `json:"mechanics"`
}
type EncyclopediaFormat = MapFormat
type EncyclopediaMap struct {
	Archived  bool                 `json:"archived,omitempty"`
	ID        string               `json:"id"`
	Name      string               `json:"name"`
	Desc      string               `json:"desc"`
	Formats   []EncyclopediaFormat `json:"formats"`
	Stats     map[string]any       `json:"stats"`
	Mechanics []EncyclopediaText   `json:"mechanics"`
}

var encyclopediaStats = []EncyclopediaStat{
	{"cost", "Стоимость", "соли"}, {"hp", "Здоровье", "ед."}, {"shield", "Щит", "ед."}, {"armor", "Броня", "ед."},
	{"speed", "Скорость", "м/с"}, {"damage", "Урон", "ед."}, {"armed", "Может атаковать", ""},
	{"interval", "Интервал атаки", "с"}, {"minRange", "Минимальная дальность", "м"}, {"range", "Дальность атаки", "м"},
	{"sight", "Обзор", "м"}, {"specSight", "Обзор в базовой спецификации", "кл."}, {"stationarySight", "Обзор на месте", "м"},
	{"pulseSight", "Обзор во время импульса", "м"}, {"autoAggro", "Порог автоматического сближения", "м"},
	{"foundationHP", "Здоровье фундамента", "ед."}, {"foundationShield", "Щит фундамента", "ед."}, {"buildingShieldPause", "Пауза восстановления щита", "с"}, {"buildingShieldRecovery", "Восстановление щита", "ед./с"},
	{"radius", "Радиус корпуса", "кл."}, {"time", "Время", "с"}, {"pop", "Занимаемые места", ""}, {"providesCap", "Дополнительные места", ""},
	{"larvaInitial", "Личинок на старте", ""}, {"larvaCapacity", "Запас личинок", ""}, {"larvaBirth", "Появление личинки", "с"},
	{"larvaCost", "Нужно личинок", ""}, {"orphanLifetime", "Жизнь личинки без Матки", "с"},
	{"organHealPause", "Пауза регенерации", "с"}, {"organHealRate", "Регенерация здоровья", "ед./с"},
	{"evolvedRange", "Дальность с Кузницей плоти", "м"}, {"lineDamage", "Дополнительный урон по линии", "ед."}, {"lineHalfWidth", "Половина ширины линии", "м"}, {"lineTargets", "Дополнительных целей", ""},
	{"armorPierce", "Пробой брони", "%"}, {"slimeBaseRadius", "Дальность слизи", "шагов"}, {"slimeRootStep", "Разрастание на шаг", "с"},
	{"slimeFadeMin", "Исчезновение слизи от края", "с"}, {"slimeFadeMax", "Последняя слизь исчезнет", "с"}, {"tumorInterval", "Цикл появления опухоли", "с"}, {"tumorLimit", "Опухолей от одного Корневища", ""},
	{"queueSize", "Слотов в очереди", ""}, {"salvage", "Возврат соли при потере", "соли"}, {"capture", "Может занимать точки", ""},
	{"cargo", "Груз за рейс", "соли"}, {"crew", "Рабочих без задержки", ""}, {"mining", "Добыча одной порции", "с"},
	{"extractBatch", "Добыча за цикл", "соли"}, {"sourceRange", "Радиус Истока", "м"},
	{"richMining", "Добыча на богатой жиле", "с"}, {"crowdDelay", "Задержка за лишнего рабочего", "с"},
	{"setup", "Подготовка к атаке", "с"}, {"captureRadius", "Радиус захвата", "м"}, {"captureTime", "Захват нейтральной точки", "с"},
	{"stealTime", "Перехват занятой точки", "с"}, {"repairRange", "Дальность ремонта", "м"}, {"coverRange", "Дальность прикрытия напарника", "м"},
	{"coverPool", "Защитный запас Звена", "ед."}, {"coverRecoveryPause", "Пауза восстановления запаса", "с"}, {"coverRecoveryRate", "Восстановление запаса", "ед./с"},
	{"afterSpeed", "Скорость после исследования", "м/с"}, {"afterSight", "Обзор в пути после исследования", "м"},
	{"afterStationarySight", "Обзор стоя после исследования", "м"},
	{"goal", "Очков для победы", ""}, {"startSalt", "Соль в начале матча", "соли"}, {"capacity", "Предел мест на игрока", ""},
	{"maxPlannedOrders", "Запланированных приказов в хвосте", ""}, {"hz", "Шагов симуляции в секунду", ""},
	{"size", "Сторона карты", "кл."}, {"baseCount", "Стартовых и дополнительных баз", ""}, {"depositCount", "Жил соли", ""}, {"pointCount", "Точек на карте в режиме удержания", ""},
	{"equalPoints", "Очков в секунду с каждой точки", ""}, {"refill", "Минимум времени аварийного резерва", "с"},
}

func guideSeconds(ticks int) float64 { return float64(ticks) / Hz }
func guideText(title, desc, source string) EncyclopediaText {
	return EncyclopediaText{title, desc, source}
}
func guideNeed(text, id string) EncyclopediaRequirement { return EncyclopediaRequirement{text, id} }
func guideScope(faction, key string) string             { return faction + ":" + key }
func guideEntry(scope, key string, faction *string, category, name, role, desc string, modes ...string) *EncyclopediaEntry {
	return &EncyclopediaEntry{
		ID: guideScope(scope, key), Key: key, Faction: faction, Category: category, Name: name, Role: role, Desc: desc, Modes: modes,
		Stats: map[string]any{}, Requirements: []EncyclopediaRequirement{}, Producers: []string{}, Produces: []string{}, Mechanics: []EncyclopediaText{},
	}
}

var guideRoles = map[string]string{
	"worker": "Добыча и строительство", "scout": "Разведка и захват", "guard": "Дальний бой",
	"heavy": "Осада", "bulwark": "Удержание позиции", "suppressor": "Огневая поддержка", "repairer": "Ремонт",
	"guide": "Поддержка движения", "pulse": "Огневая поддержка", "observer": "Дальний обзор", "interceptor": "Перехват",
	"rocket": "Урон по площади", "star": "Огонь и заряд щитов", "borer": "Осада", "nurse": "Лечение",
	bastionShield: "Прикрытие напарника", bastionPair: "Боевой заказ из двух корпусов", spiderPair: "Выращивание двух Пауков", carrierKind: "Летающий запас мест и обзор", larvaKind: "Свободный выводок", cocoonKind: "Оплаченное выращивание",
	"hq": "Штаб и экономика", "yard": "Производство", "depot": "Вместимость армии",
	"tower": "Оборона", "node": "Полевая поддержка", "lab": "Особая механика расы",
}

func guideActorStats(g *Game, p *playerState, key string, s Spec) map[string]any {
	m := map[string]any{"hp": s.HP, "armor": s.Armor, "shield": s.Shield, "radius": s.Radius,
		"armed": s.Damage > 0}
	if g.standard && s.Speed == 0 && key != larvaKind && key != cocoonKind {
		m["foundationHP"] = max(1, s.HP/5)
		if g.broodRace(p) {
			m["organHealPause"], m["organHealRate"] = organHealTicks/Hz, 1
		}
		if p != nil && p.Faction == "prism" && s.Shield > 0 {
			m["foundationShield"] = s.Shield / 5
			m["buildingShieldPause"] = buildingShieldPause / Hz
			m["buildingShieldRecovery"] = buildingShieldRecovery(s.Shield)
		}
	}
	if s.Sight > 0 {
		e := &actor{Entity: Entity{Kind: key, Build: 1}, spec: s}
		m["specSight"], m["sight"] = s.Sight, g.sightRadius(p, e, -1)
		if g.standard {
			live := g.sightRadius(p, e, -1)
			m["specSight"] = live
			if r := autoPursuit(key, s, float64(live)); r > 0 {
				m["autoAggro"] = r
			}
		}
		if key == "observer" {
			e.still = 2 * Hz
			m["stationarySight"] = g.sightRadius(p, e, -1)
			e.still = 0 // Pulse is independent of stationary scout vision.
		}
		if pulse := g.sightRadius(p, e, 0); pulse != m["sight"] {
			m["pulseSight"] = pulse
		}
	}
	if s.Speed > 0 {
		m["speed"] = s.Speed
		if g.objective != SkirmishObjective {
			m["capture"] = key != "worker" && s.Damage > 0
		}
	}
	if s.Damage > 0 {
		m["damage"], m["range"], m["interval"] = s.Damage, s.Range, guideSeconds(attackInterval(key, ""))
		if s.MinRange > 0 {
			m["minRange"] = s.MinRange
		}
	}
	if g.objective != SkirmishObjective {
		m["salvage"] = s.Salvage
	}
	switch key {
	case siphonKind:
		m["extractBatch"], m["sourceRange"] = siphonBatch, siphonSourceRadius
		m["mining"], m["richMining"] = guideSeconds(workTicks), guideSeconds(richWorkTicks)
	case "worker":
		if g.irisRace(p) {
			break
		}
		m["cargo"], m["crew"] = workerLoad, idealCrew
		m["mining"], m["richMining"] = guideSeconds(workTicks), guideSeconds(richWorkTicks)
		m["crowdDelay"] = guideSeconds(mineTicks(idealCrew+1) - mineTicks(idealCrew))
	case "hq", "depot":
		m["providesCap"] = providedCap(key)
	case "node":
		if g.broodRace(p) {
			m["slimeBaseRadius"], m["slimeRootStep"], m["slimeFadeMin"], m["slimeFadeMax"] = slimeBaseSteps, guideSeconds(slimeGrowTicks), slimeFadeMin, slimeFadeMax
		}
	case tumorKind:
		delete(m, "foundationHP")
		m["slimeBaseRadius"] = tumorSteps
	case carrierKind:
		m["providesCap"] = carrierCap
	case "borer":
		if g.broodRace(p) {
			m["evolvedRange"] = fleshRange
		}
	case "repairer":
		m["repairRange"] = repairReach
	case "suppressor":
		m["setup"] = guideSeconds(suppressorSettleTicks)
	case "guard":
		if isBastion(p) {
			m["coverRange"] = coverDistance
			if g.standard {
				addBastionReserveStats(m)
			}
		}
	case bastionShield:
		m["coverRange"] = coverDistance
		if g.standard {
			addBastionReserveStats(m)
		}
	}
	return m
}

func addBastionReserveStats(m map[string]any) {
	m["coverPool"] = bastionReserveMax
	m["coverRecoveryPause"] = bastionReservePause / Hz
	m["coverRecoveryRate"] = bastionReserveRate
}

func guideOrderStats(m map[string]any, s Spec, isUnit bool) {
	m["cost"] = s.Cost
	if isUnit {
		m["time"], m["pop"] = guideSeconds(max(1, int(s.Seconds*Hz+.5))), s.Pop
	} else {
		m["time"] = s.Seconds
	}
}

// Encyclopedia projects the rules of new normal Expanded matches.
// It does not construct or inspect a live match.
func Encyclopedia(version string) EncyclopediaDocument {
	r := StandardRules()
	g := &Game{standard: true}
	doc := EncyclopediaDocument{Schema: 1, Version: version, Stats: encyclopediaStats, Modes: guideModes(), Maps: guideMaps(r),
		Sources: []string{"sim/catalog.go", "sim/economy.go", "sim/doctrine.go", "sim/factions20.go", "sim/houses.go", "sim/roles21.go",
			"sim/bastion.go", "sim/allied_depots.go", "sim/game.go", "sim/unit.go", "sim/view.go", "sim/expansion.go", "sim/fixed_maps.go",
			"sim/production20.go", "room.go",
			"web/lore.js (отображаемые названия рас)"}}
	for _, f := range r.Factions {
		doc.Factions = append(doc.Factions, EncyclopediaFaction{ID: f.ID, Name: f.Name, Desc: guideFactionIntro[f.ID], Mechanics: guideFactionMechanics[f.ID]})
		p := &playerState{Player: Player{ID: 1, Faction: f.ID}}
		mem := map[string]*EncyclopediaEntry{}
		add := func(e *EncyclopediaEntry) {
			doc.Entries = append(doc.Entries, e)
			mem[e.Key] = e
		}
		ordinary := []string{"control", "elimination"}
		makeEntry := func(key, category, name, role, desc string) *EncyclopediaEntry {
			return guideEntry(f.ID, key, &f.ID, category, name, role, desc, ordinary...)
		}
		for _, k := range sites {
			s := g.actorSpec(p, k)
			e := makeEntry(k, "building", s.Name, guideRoles[k], guideDesc(k, s))
			e.Stats = guideActorStats(g, p, k, s)
			if g.broodRace(p) {
				switch k {
				case "hq":
					e.Stats["larvaInitial"], e.Stats["larvaCapacity"], e.Stats["larvaBirth"] = broodInitial, broodCapacity, guideSeconds(broodBirthTicks)
					e.Desc = s.Desc
				case "yard", "node", "lab", "depot":
					e.Desc = s.Desc
					if k == "yard" {
						e.Role = "Открытие бойцов и исследований"
					}
				}
			}
			guideOrderStats(e.Stats, s, false)
			e.Requirements = append(e.Requirements, guideNeed("Выберите своего рабочего и место под постройку.", guideScope(f.ID, "worker")))
			e.Availability = ""
			e.Producers = append(e.Producers, guideScope(f.ID, "worker"))
			if !g.broodRace(p) || k != "yard" {
				e.Mechanics = append(e.Mechanics, guideEntryMechanics["all:"+k]...)
				e.Mechanics = append(e.Mechanics, guideEntryMechanics[guideScope(f.ID, k)]...)
			}
			if g.broodRace(p) {
				workerCost := g.spec(p, "worker").Cost
				e.Mechanics = append(e.Mechanics, guideText("Расход Муравья", fmt.Sprintf("При начале строительства расходуется Муравей. Показанная цена постройки (%d соли) не включает уже выращенного рабочего (%d соли).", s.Cost, workerCost), "sim/economy.go · sim/field_orders.go"))
			}
			if g.irisRace(p) {
				text := irisConstructionBuildingExplanation
				if k == "tower" {
					text += " " + irisHomeTowerExplanation()
				}
				e.Mechanics = append(e.Mechanics, guideText("Кристаллический поток", text, "sim/iris_build_power.go · sim/game.go"))
			}
			if f.ID == "forge" {
				e.Mechanics = append(e.Mechanics, guideText("Разбор", fmt.Sprintf("Клепальщик разбирает свою готовую оплаченную постройку за %d с после прибытия. Возвращает постепенно до %d%% уплаченной цены (%d соли при обычной цене). Бесплатная стартовая постройка и последний готовый Завод защищены; текущие заказы сначала завершите или отмените.", martenDismantleTicks/Hz, martenDismantlePercent, s.Cost*martenDismantlePercent/100), "sim/marten_dismantle.go"))
			}
			add(e)
		}
		if g.broodRace(p) {
			s := g.spec(p, tumorKind)
			e := makeEntry(tumorKind, "building", s.Name, "Распространение слизи", s.Desc)
			e.Stats = guideActorStats(g, p, tumorKind, s)
			e.Availability = "Вырастает автоматически у готового Корневища нужной ветви. Нельзя заказать или поставить вручную."
			e.Producers = append(e.Producers, guideScope(f.ID, "tumors"))
			e.Requirements = append(e.Requirements, guideNeed("Нужно Корневище с завершённой эволюцией «Опухоли».", guideScope(f.ID, "tumors")))
			add(e)
		}
		if g.irisRace(p) {
			mem["hq"].Desc = irisHQDesc
			s := g.spec(p, siphonKind)
			e := makeEntry(siphonKind, "building", s.Name, "Автоматическая добыча", s.Desc)
			e.Stats = guideActorStats(g, p, siphonKind, s)
			guideOrderStats(e.Stats, s, false)
			e.Requirements = append(e.Requirements, guideNeed("Выберите один готовый Исток и свободную видимую жилу его скопления.", mem["hq"].ID))
			e.Availability = "Первый Сифон у стартового Истока уже готов. Чтобы построить следующий, выберите один свой готовый Исток и неистощённую видимую жилу его скопления. Площадка вокруг жилы тоже должна быть видна и свободна для строительства. На новом скоплении Исток бесплатно строит один Сифон, остальные нужно оплачивать. Повторный Исток на том же месте не даёт нового бонуса."
			e.Mechanics = append(e.Mechanics, guideText("Добыча из жилы", "Сифон извлекает соль только из своей жилы. Когда она опустеет, добыча остановится.", "sim/iris_siphon.go"))
			add(e)
		}
		for _, k := range slices.Sorted(maps.Keys(r.Rosters[f.ID])) {
			s := g.actorSpec(p, k)
			e := makeEntry(k, "unit", s.Name, guideRoles[k], guideDesc(k, s))
			if k == larvaKind || k == cocoonKind {
				e.Stats = guideActorStats(g, p, k, s)
				e.Stats["capture"] = false
				if k == larvaKind {
					e.Stats["orphanLifetime"] = guideSeconds(orphanTicks)
					e.Availability = "Появляется возле готовой Матки. Выберите саму личинку, чтобы начать выращивание."
					e.Producers = append(e.Producers, guideScope(f.ID, "hq"))
					e.Produces = append(e.Produces, guideScope(f.ID, cocoonKind))
					mem["hq"].Produces = append(mem["hq"].Produces, e.ID)
				} else {
					e.Availability = "После оплаты личинка превращается в кокон. Он растёт даже после гибели Матки, пока у игрока остаются здания."
					e.Producers = append(e.Producers, guideScope(f.ID, larvaKind))
					e.Mechanics = append(e.Mechanics, guideText("Выращивание", "Гибель кокона освобождает занятые им места в армии.", "sim/brood.go"))
				}
			} else if k == carrierKind {
				e.Stats = guideActorStats(g, p, k, s)
				e.Availability = "Вылупляется из готового Пуза выбранной ветви. Не выпускается отдельной заявкой."
				e.Producers = append(e.Producers, guideScope(f.ID, "carrier"))
				e.Requirements = append(e.Requirements, guideNeed("Завершите эволюцию Пуза.", guideScope(f.ID, "carrier")))
			} else if k == bastionPair || k == spiderPair {
				guideOrderStats(e.Stats, s, true)
				if k == bastionPair {
					e.Stats["coverRange"] = coverDistance
					addBastionReserveStats(e.Stats)
				}
				e.Availability = "Одна личинка выращивает двух бойцов."
			} else {
				e.Stats = guideActorStats(g, p, k, s)
				if !isBastion(p) || (k != "guard" && k != bastionShield) {
					guideOrderStats(e.Stats, s, true)
					e.Availability = ""
				} else {
					e.Availability = "Выходит только в составе Звена. Отдельно не заказывается; стоимость и время относятся ко всему Звену."
					e.Stats["pop"] = s.Pop
				}
			}
			if g.broodRace(p) && k != "guard" && k != bastionShield && k != carrierKind && k != larvaKind && k != cocoonKind {
				e.Stats["larvaCost"] = 1
				e.Availability = "Выращивание начинается сразу из одной личинки. Ручная отмена возвращает всю соль, но не личинку."
			}
			e.Mechanics = append(e.Mechanics, guideEntryMechanics["all:"+k]...)
			e.Mechanics = append(e.Mechanics, guideEntryMechanics[guideScope(f.ID, k)]...)
			add(e)
		}
		if w := mem["worker"]; w != nil {
			if g.irisRace(p) {
				w.Role = "Строительство"
				w.Desc = irisWorkerDesc
				w.Mechanics = []EncyclopediaText{guideText("Стройка", "Ткач закладывает фундамент, после чего может уйти. Он не добывает соль ни обычным приказом, ни через Shift, ни с точки сбора.", "sim/order.go · sim/production20.go"), guideText("Кристаллический поток", irisConstructionExplanation, "sim/iris_build_power.go · sim/game.go")}
				mem["depot"].Mechanics = []EncyclopediaText{guideText("Вместимость", "Тайник даёт места для армии. Соль поступает от Сифонов.", "sim/iris_siphon.go"), guideText("Кристаллический поток", irisConstructionBuildingExplanation, "sim/iris_build_power.go · sim/game.go")}
			}
			for _, k := range sites {
				w.Produces = append(w.Produces, mem[k].ID)
			}
		}
		t, hasTech := g.techFor(f.ID)
		if hasTech {
			desc := guideResearchDesc[t.ID]
			if desc == "" {
				// Existing mechanical facts must come from the same live
				// Standard technology description that the HUD receives.
				desc = t.Desc
			}
			e := makeEntry(t.ID, "research", t.Name, "Исследование", desc)
			e.Stats["cost"], e.Stats["time"] = t.Cost, t.Seconds
			e.Requirements = append(e.Requirements, guideNeed("Исследование требует готового здания.", mem[t.Building].ID))
			e.Producers = append(e.Producers, mem[t.Building].ID)
			mem[t.Building].Produces = append(mem[t.Building].Produces, e.ID)
			e.Availability = "После завершения исследование действует до конца матча, даже если здание уничтожат. Прерванное исследование можно заказать заново."
			if upgrade := mem[t.Upgrade]; upgrade != nil {
				p.research.complete = true
				base, upgraded := upgrade.Stats, guideActorStats(g, p, t.Upgrade, g.actorSpec(p, t.Upgrade))
				p.research.complete = false
				for key, after := range map[string]string{"speed": "afterSpeed", "sight": "afterSight", "stationarySight": "afterStationarySight"} {
					if v, ok := upgraded[key]; ok && v != base[key] {
						e.Stats[after], upgrade.Stats[after] = v, v
					}
				}
				e.Mechanics = append(e.Mechanics, guideText("Улучшает "+upgrade.Name, guideResearchEffect[t.ID], "sim/factions20.go"))
			}
			if t.Unlock != "" && mem[t.Unlock] != nil {
				e.Produces = append(e.Produces, mem[t.Unlock].ID)
			}
			add(e)
		}
		for _, producer := range sites {
			site := mem[producer]
			if site == nil {
				continue
			}
			if defs, ok := g.ordinaryGates(p, producer); ok {
				for _, rule := range defs {
					e := mem[rule.Kind]
					if e == nil {
						continue
					}
					if g.broodRace(p) {
						e.Requirements = append(e.Requirements, guideNeed("Выберите свободную личинку. После гибели Матки личинка ещё 15 с может начать выращивание.", site.ID))
					} else {
						site.Stats["queueSize"] = hardQueue
					}
					site.Produces = append(site.Produces, e.ID)
					e.Producers = append(e.Producers, site.ID)
					if rule.Site != "" && mem[rule.Site] != nil {
						req := mem[rule.Site]
						e.Requirements = append(e.Requirements, guideNeed("Нужно готовое своё здание «"+req.Name+"».", req.ID))
					}
					if rule.Mod != "" {
						e.Requirements = append(e.Requirements, guideNeed("Нужен свой готовый Яйцеклад с завершённым Рассадником.", guideScope(f.ID, rule.Mod)))
					}
					if rule.Research != "" && mem[rule.Research] != nil {
						req := mem[rule.Research]
						e.Requirements = append(e.Requirements, guideNeed("Завершите исследование «"+req.Name+"».", req.ID))
					}
				}
				continue
			}

			before := g.produces(p, producer)
			p.research.complete = true
			after := g.produces(p, producer)
			for _, k := range after {
				e := mem[k]
				if e == nil || !g.canTrain(p, producer, k) {
					continue
				}
				site.Stats["queueSize"] = hardQueue
				site.Produces = append(site.Produces, e.ID)
				e.Producers = append(e.Producers, site.ID)
				e.Requirements = append(e.Requirements, guideNeed("Готовое здание со свободной очередью; нужны соль и свободные места.", site.ID))
				if !slices.Contains(before, k) && hasTech {
					e.Requirements = append(e.Requirements, guideNeed("Сначала завершите исследование.", mem[t.ID].ID))
				}
			}
			p.research.complete = false
		}
		if pair := mem[bastionPair]; pair != nil {
			for _, k := range []string{"guard", bastionShield} {
				e := mem[k]
				pair.Produces = append(pair.Produces, e.ID)
				e.Producers = append(e.Producers, pair.ID)
				e.Requirements = append(e.Requirements, guideNeed("Выпускается в составе Звена.", pair.ID))
			}
		}
		if pair := mem[spiderPair]; pair != nil {
			pair.Produces = append(pair.Produces, mem["scout"].ID)
		}
		for _, opt := range guideSpecializations(f.ID) {
			site := mem[opt.site]
			e := makeEntry(opt.id, "research", opt.name, opt.role, opt.desc)
			e.Availability = opt.availability
			if opt.paid {
				e.Stats = guideSpecializationStats(f.ID, opt)
				if g.broodRace(p) {
					switch opt.id {
					case "queen":
						s := g.actorSpec(p, "hq")
						a := &actor{Entity: Entity{Kind: "hq", Owner: p.ID, HP: s.HP, MaxHP: s.HP, Build: 1, Mod: "queen"}, spec: s}
						g.completeBroodMorph(a)
						e.Stats["hp"], e.Stats["armed"], e.Stats["damage"], e.Stats["range"], e.Stats["interval"] = a.MaxHP, a.spec.Damage > 0, a.spec.Damage, a.spec.Range, guideSeconds(attackInterval("hq", "queen"))
					case "carrier":
						e.Stats["providesCap"], e.Stats["speed"], e.Stats["sight"] = carrierCap, carrierSpec.Speed, carrierSight
						e.Produces = append(e.Produces, mem[carrierKind].ID)
					case "uterus":
						e.Stats["providesCap"], e.Stats["hp"], e.Stats["organHealPause"], e.Stats["organHealRate"] = uterusCap, uterusHP, organHealTicks/Hz, 1
					case "ridge":
						e.Stats["armed"], e.Stats["damage"], e.Stats["range"], e.Stats["interval"] = true, g.spec(p, "tower").Damage, g.spec(p, "tower").Range, guideSeconds(attackInterval("tower", "ridge"))
						e.Stats["lineDamage"], e.Stats["lineHalfWidth"], e.Stats["lineTargets"] = ridgeDamage, ridgeHalfWidth, ridgeCount
					case "stinger":
						e.Stats["armed"], e.Stats["damage"], e.Stats["range"], e.Stats["interval"], e.Stats["armorPierce"] = true, stingerDamage, stingerRange, guideSeconds(attackInterval("tower", "stinger")), stingerPierce
					case "flesh":
						e.Stats["evolvedRange"] = fleshRange
					case "tumors":
						e.Stats["tumorInterval"], e.Stats["tumorLimit"] = guideSeconds(tumorTicks), tumorLimit
						e.Produces = append(e.Produces, mem[tumorKind].ID)
					case "overgrowth":
						e.Stats["slimeBaseRadius"], e.Stats["slimeRootStep"], e.Stats["slimeFadeMin"], e.Stats["slimeFadeMax"] = slimeBaseSteps, guideSeconds(slimeGrowTicks), slimeFadeMin, slimeFadeMax
					}
				}
				if g.broodRace(p) && opt.id == "mother" {
					e.Stats["larvaCapacity"], e.Stats["larvaBirth"] = praCapacity, guideSeconds(praBirthTicks)
				}
				if g.broodRace(p) && opt.id == "hatch" {
					e.Produces = append(e.Produces, mem[spiderPair].ID)
				}
				e.Requirements = append(e.Requirements, guideNeed("Нужно своё готовое здание «"+mem["lab"].Name+"».", mem["lab"].ID))
			}
			if !opt.paid {
				e.Stats = guideSpecializationStats(f.ID, opt)
			}
			e.Requirements = append(e.Requirements, guideNeed("Выберите подходящее готовое здание.", site.ID))
			e.Producers = append(e.Producers, site.ID)
			site.Produces = append(site.Produces, e.ID)
			e.Mechanics = append(e.Mechanics, guideText("Условия", opt.availability, "sim/houses.go"))
			add(e)
		}
	}

	ore := guideEntry("neutral", "ore", nil, "other", r.Kinds["ore"].Name, "Ресурс", "Места жил видны с начала матча. До первого осмотра запас неизвестен; под туманом сохраняется последний разведанный остаток. При повторной разведке сведения обновляются.", "control", "elimination")
	ore.Stats["radius"], ore.Stats["cargo"], ore.Stats["crew"] = r.Kinds["ore"].Radius, workerLoad, idealCrew
	ore.Stats["mining"], ore.Stats["richMining"], ore.Stats["crowdDelay"] = guideSeconds(workTicks), guideSeconds(richWorkTicks), guideSeconds(mineTicks(idealCrew+1)-mineTicks(idealCrew))
	ore.Mechanics = append(ore.Mechanics, guideText("Рейсы", "Задержка считается по работникам одного владельца. Рабочий сдаёт груз только в своё готовое главное здание.", "sim/unit.go · sim/allied_depots.go"))
	relay := guideEntry("neutral", "relay", nil, "other", "Точка контроля", "Цель карты", "Для захвата подведите вооружённого бойца, который видит точку. Рабочие и безоружные юниты не захватывают её. Если рядом бойцы обеих сторон, очки не начисляются.", "control")
	relay.Stats["radius"], relay.Stats["captureRadius"] = r.Kinds["relay"].Radius, captureRadius
	relay.Stats["captureTime"], relay.Stats["stealTime"] = guideSeconds(captureTicks), guideSeconds(stealTicks)
	relay.Mechanics = append(relay.Mechanics, guideText("Начисление", "Удерживайте занятую точку бойцом той же стороны. На Дамбах точки равноценны; на других картах основная приносит больше, а вторая боковая у той же стороны даёт очко через секунду.", "sim/game.go · sim/fixed_maps.go"))
	doc.Entries = append(doc.Entries, ore, relay)

	return doc
}

func guideModes() []EncyclopediaMode {
	construction := guideText("Обзор при стройке", fmt.Sprintf("После начала работ здание открывает туман в радиусе %d м, а после завершения даёт полный обзор. Простая разметка будущей стройки обзор не даёт. Сифоны и отдельные отростки, которые сами не дают обзора, остаются исключением.", constructionSight), "sim/view.go · sim/field_orders.go")
	visibility := guideText("Туман войны", "Рельеф и местоположение жил известны с начала. В тумане сохраняются последние разведанные запасы соли и силуэты построек, а не их текущее состояние. Невидимые вражеские юниты не показываются. Положение контрольных точек известно заранее; захват требует обзора.", "sim/fog_memory.go · sim/view.go")
	blindOrders := guideText("Приказы под туманом", "Можно запланировать стройку и отправить добывающего рабочего к жиле до разведки. Прибыв на место, он проверит, свободна ли площадка или есть ли соль. Сифон требует видимой жилы и площадки, а переезд готовой постройки Вельтов — видимой свободной площадки.", "sim/field_orders.go · sim/fog_memory.go · sim/iris_siphon.go · sim/houses.go")
	hqReveal := guideText("Потеря главного здания", "Через 60 с после потери последнего готового главного здания остальные строения раскрываются противникам. Готовое новое главное здание снова скрывает их за туманом.", "sim/expansion.go")
	common := func() map[string]any {
		return map[string]any{"startSalt": startOre, "capacity": maxCap, "maxPlannedOrders": standardTailLimit, "hz": Hz, "refill": guideSeconds(reserveWait)}
	}
	control := common()
	control["goal"] = StandardRules().Goal
	return []EncyclopediaMode{
		{"control", "Удержание точек", "Удерживайте захваченные точки бойцами. Побеждает сторона, которая набрала нужное число очков и опередила соперника. Если время вышло, побеждает лидер. Уничтожение всех вражеских зданий тоже завершает матч.", control, []EncyclopediaText{
			guideText("Общий обзор союзников", "Союзники делятся обзором карты, но добывают и расходуют соль отдельно. Каждый управляет своими юнитами.", "room.go · sim/expansion.go · sim/view.go"),
			visibility, blindOrders, construction, hqReveal,
			guideText("Время матча", "Ведущий выбирает длительность. При равном счёте по окончании времени объявляется ничья.", "room.go · sim/game.go"),
			guideText("Пауза", "Нажмите кнопку паузы и дождитесь нужного числа голосов. В матче двух подключённых игроков нужны оба голоса, четырёх три. Боты и выбывшие не голосуют. Матч не продолжится сам: проголосуйте за продолжение.", "pause.go"),
		}},
		{"elimination", "На выбывание", "Уничтожьте все здания противников. Лимита времени и победы по очкам нет. После потери главного здания можно продолжать игру, пока остаются другие свои здания.", common(), []EncyclopediaText{
			visibility, blindOrders, construction, hqReveal,
			guideText("Пауза", "Нажмите кнопку паузы и дождитесь нужного числа голосов. В матче двух подключённых игроков нужны оба голоса, четырёх три. Боты и выбывшие не голосуют. Матч не продолжится сам: проголосуйте за продолжение.", "pause.go"),
		}},
	}
}

func guideMaps(r Rules) []EncyclopediaMap {
	g := []EncyclopediaMap{}
	for _, m := range r.Maps {
		e := EncyclopediaMap{ID: m.ID, Name: m.Name, Archived: m.Archived, Desc: guideMapDesc[m.ID], Stats: map[string]any{}, Formats: []EncyclopediaFormat{}, Mechanics: []EncyclopediaText{}}
		if a, ok := authoredBoard(m.ID); ok {
			e.Desc = m.Desc
			e.Stats["size"] = m.Size
			e.Stats["pointCount"] = len(a.Stations)
			if a.layout().equalRelayPoints > 0 {
				e.Stats["equalPoints"] = a.layout().equalRelayPoints
			}
			e.Stats["baseCount"] = len(a.Bases)
			e.Stats["depositCount"] = len(a.Deposits)
			e.Formats = append(e.Formats, m.Formats...)
			e.Mechanics = append(e.Mechanics, guideText("Размер карты", fmt.Sprintf("%d × %d м.", m.Size, m.Size), "sim/authored_maps.go"))
			if a.Author != "" {
				e.Mechanics = append(e.Mechanics, guideText("Основа карты", a.Source+" · "+a.Author+" · Public Domain ("+a.SourceURL+")", "sim/authored_maps/"+a.ID+".json"))
			}
			g = append(g, e)
			continue
		}
		layout := mapOf(m.ID)
		e.Stats["pointCount"] = len(layout.objectives)
		if layout.equalRelayPoints > 0 {
			e.Stats["equalPoints"] = layout.equalRelayPoints
		}
		if m.ID == ringMap && m.Size > 0 && len(m.Formats) > 0 {
			e.Desc = ringStandardDesc
			e.Stats["size"] = m.Size
			e.Formats = append(e.Formats, m.Formats...)
			e.Mechanics = append(e.Mechanics, guideText("Размер карты", fmt.Sprintf("%d × %d м.", m.Size, m.Size), "sim/ring_standard.go"))
			e.Mechanics = append(e.Mechanics, guideText("Новые базы", "Места для баз и жилы не меняются от состава матча. Приказ на стройку можно отдать под туманом; площадку проверят при разведке.", "sim/ring_standard.go"))
			g = append(g, e)
			continue
		}
		if m.ID == damsMap && m.Size > 0 && len(m.Formats) > 0 {
			e.Desc = damsStandardDesc
			e.Stats["size"] = m.Size
			e.Formats = append(e.Formats, m.Formats...)
			e.Mechanics = append(e.Mechanics, guideText("Размер карты", fmt.Sprintf("%d × %d м.", m.Size, m.Size), "sim/dams_standard.go"))
			e.Mechanics = append(e.Mechanics, guideText("Новые базы", "Места для баз и жилы не меняются от состава матча. Приказ на стройку можно отдать под туманом; площадку проверят при разведке.", "sim/dams_standard.go"))
			g = append(g, e)
			continue
		}
		if m.ID == quarryMap && m.Size > 0 && len(m.Formats) > 0 {
			e.Desc = quarryStandardDesc
			e.Stats["size"] = m.Size
			e.Formats = append(e.Formats, m.Formats...)
			e.Mechanics = append(e.Mechanics, guideText("Размер карты", fmt.Sprintf("%d × %d м.", m.Size, m.Size), "sim/quarry_standard.go"))
			e.Mechanics = append(e.Mechanics, guideText("Новые базы", "Места для баз и жилы не меняются от состава матча. Приказ на стройку можно отдать под туманом; площадку проверят при разведке.", "sim/quarry_standard.go"))
			e.Mechanics = append(e.Mechanics, guideText("Высоты", "С верхней площадки видно дно. Снизу цель наверху видна только при наличии своего или союзного обзора. Перепад высот сам по себе не меняет урон. По съездам можно двигаться, но строить на них нельзя.", "sim/elevation.go"))
			g = append(g, e)
			continue
		}
		if m.ID == reservoirMap && m.Size > 0 && len(m.Formats) > 0 {
			e.Desc = reservoirStandardDesc
			e.Stats["size"] = m.Size
			e.Formats = append(e.Formats, m.Formats...)
			e.Mechanics = append(e.Mechanics, guideText("Размер карты", fmt.Sprintf("%d × %d м.", m.Size, m.Size), "sim/reservoir_standard.go"))
			e.Mechanics = append(e.Mechanics, guideText("Новые базы", "Места для баз и жилы не меняются от состава матча. Приказ на стройку можно отдать под туманом; площадку проверят при разведке.", "sim/reservoir_standard.go"))
			g = append(g, e)
			continue
		}
		if m.ID == "delta" && m.Size > 0 && len(m.Formats) > 0 {
			e.Desc = deltaStandardDesc
			e.Stats["size"] = m.Size
			e.Formats = append(e.Formats, m.Formats...)
			e.Mechanics = append(e.Mechanics, guideText("Размер карты", fmt.Sprintf("%d × %d м.", m.Size, m.Size), "sim/delta_standard.go"))
			e.Mechanics = append(e.Mechanics, guideText("Новые базы", "Места для баз и жилы не меняются от состава матча. Приказ на стройку можно отдать под туманом; площадку проверят при разведке.", "sim/delta_standard.go"))
			g = append(g, e)
			continue
		}
		for _, mode := range []string{"teams", "ffa"} {
			f := EncyclopediaFormat{Mode: mode}
			for n := 2; n <= 8; n++ {
				if mode == "teams" && n%2 != 0 {
					continue
				}
				if MapStartProblem(m.ID, mode, "control", n, n/2, n/2) == "" {
					f.Players = append(f.Players, n)
				}
			}
			if len(f.Players) > 0 {
				e.Formats = append(e.Formats, f)
			}
		}
		for _, n := range []int{2, 4, 6} {
			for _, format := range e.Formats {
				if slices.Contains(format.Players, n) {
					e.Mechanics = append(e.Mechanics, guideText(fmt.Sprintf("Размер от %d мест", n), fmt.Sprintf("%d × %d клеток.", 2*worldSizeFor(n), 2*worldSizeFor(n)), "sim/world.go · sim/expansion.go"))
					break
				}
			}
		}
		g = append(g, e)
	}
	return g
}

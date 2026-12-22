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
type EncyclopediaFormat struct {
	Mode    string `json:"mode"`
	Players []int  `json:"players"`
}
type EncyclopediaMap struct {
	ID        string               `json:"id"`
	Name      string               `json:"name"`
	Desc      string               `json:"desc"`
	Formats   []EncyclopediaFormat `json:"formats"`
	Stats     map[string]any       `json:"stats"`
	Mechanics []EncyclopediaText   `json:"mechanics"`
}

var encyclopediaStats = []EncyclopediaStat{
	{"cost", "Стоимость", "соли"}, {"hp", "Здоровье", "ед."}, {"shield", "Щит", "ед."}, {"armor", "Броня за попадание", "ед."},
	{"speed", "Базовая скорость", "кл./с"}, {"damage", "Базовый урон за попадание", "ед."}, {"armed", "Может атаковать", ""},
	{"interval", "Интервал атаки", "с"}, {"minRange", "Минимальная дальность", "кл."}, {"range", "Базовая дальность", "кл."},
	{"sight", "Обзор до преград", "кл."}, {"specSight", "Обзор в базовой спецификации", "кл."}, {"stationarySight", "Обзор после остановки", "кл."},
	{"pulseSight", "Обзор во время импульса", "кл."},
	{"radius", "Радиус корпуса", "кл."}, {"time", "Базовое время", "с"}, {"pop", "Занимает мест", ""}, {"providesCap", "Даёт мест", ""},
	{"queueSize", "Слотов в очереди", ""}, {"salvage", "Возврат при потере", "соли"}, {"capture", "Может занимать точки", ""},
	{"cargo", "Груз за рейс", "соли"}, {"crew", "Рабочих без задержки на жиле", ""}, {"mining", "Извлечение без перегруза", "с"},
	{"richMining", "Извлечение на богатой жиле Разлома", "с"}, {"crowdDelay", "За каждого лишнего рабочего", "с"},
	{"setup", "Подготовка к стрельбе стоя", "с"}, {"captureRadius", "Радиус захвата", "кл."}, {"captureTime", "Захват нейтральной", "с"},
	{"stealTime", "Перехват занятой", "с"}, {"repairRange", "Дальность ремонта", "кл."}, {"coverRange", "Дальность прикрытия напарника", "кл."},
	{"afterSpeed", "Скорость после исследования", "кл./с"}, {"afterSight", "Обзор в пути после исследования", "кл."},
	{"afterStationarySight", "Обзор стоя после исследования", "кл."},
	{"goal", "Очков для победы", ""}, {"startSalt", "Начальный запас соли", "соли"}, {"capacity", "Предел мест на игрока", ""},
	{"maxPlannedOrders", "Запланированных приказов в хвосте", ""}, {"hz", "Шагов симуляции в секунду", ""},
	{"size", "Сторона карты", "кл."}, {"fighters", "Бойцов на участника", ""}, {"fightTime", "Лимит одного боя", "с"},
	{"fightLimit", "Максимум боёв", ""}, {"pickTime", "Время выбора между боями", "с"}, {"pointCount", "Точек на карте в режиме удержания", ""},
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
	bastionShield: "Прикрытие напарника", bastionPair: "Боевой заказ из двух корпусов",
	"hq": "Штаб и экономика", "yard": "Производство", "depot": "Приём соли и вместимость",
	"tower": "Оборона", "node": "Полевая поддержка", "lab": "Особая механика фракции",
}

func guideActorStats(g *Game, p *playerState, key string, s Spec) map[string]any {
	m := map[string]any{"hp": s.HP, "armor": s.Armor, "shield": s.Shield, "radius": s.Radius,
		"armed": s.Damage > 0}
	if s.Sight > 0 {
		e := &actor{Entity: Entity{Kind: key, Build: 1}, spec: s}
		m["specSight"], m["sight"] = s.Sight, g.sightRadius(p, e, -1)
		if key == "observer" {
			e.still = 2 * Hz
			m["stationarySight"] = g.sightRadius(p, e, -1)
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
	case "worker":
		m["cargo"], m["crew"] = workerLoad, idealCrew
		m["mining"], m["richMining"] = guideSeconds(workTicks), guideSeconds(richWorkTicks)
		m["crowdDelay"] = guideSeconds(mineTicks(idealCrew+1) - mineTicks(idealCrew))
	case "hq", "depot":
		m["providesCap"] = providedCap(key)
	case "repairer":
		m["repairRange"] = repairReach
	case "suppressor":
		m["setup"] = guideSeconds(suppressorSettleTicks)
	case "guard":
		if isBastion(p) {
			m["coverRange"] = coverDistance
		}
	case bastionShield:
		m["coverRange"] = coverDistance
	}
	return m
}

func guideOrderStats(m map[string]any, s Spec, isUnit bool) {
	m["cost"] = s.Cost
	if isUnit {
		m["time"], m["pop"] = guideSeconds(max(1, int(s.Seconds*Hz+.5))), s.Pop
	} else {
		m["time"] = s.Seconds
	}
}

// Encyclopedia projects the rules actually used by ordinary Expanded rooms and
// by the two faction-free arenas. It does not construct or inspect a live match.
func Encyclopedia(version string) EncyclopediaDocument {
	r := StandardRules()
	g := &Game{standard: true}
	doc := EncyclopediaDocument{Schema: 1, Version: version, Stats: encyclopediaStats, Modes: guideModes(), Maps: guideMaps(r),
		Sources: []string{"sim/catalog.go", "sim/economy.go", "sim/doctrine.go", "sim/factions20.go", "sim/houses.go", "sim/roles21.go",
			"sim/bastion.go", "sim/allied_depots.go", "sim/game.go", "sim/unit.go", "sim/view.go", "sim/expansion.go", "sim/fixed_maps.go",
			"sim/production20.go", "sim/skirmish.go", "sim/skirmish_team.go", "room.go", "skirmish.go", "skirmish_teams.go",
			"web/lore.js (отображаемые названия фракций)"}}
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
			guideOrderStats(e.Stats, s, false)
			e.Requirements = append(e.Requirements, guideNeed("Свой рабочий, видимая свободная площадка и как минимум два известных свободных подхода.", guideScope(f.ID, "worker")))
			e.Availability = "Строится рабочим; в таблице указано время работы на площадке без дороги, ускорения и модулей."
			e.Producers = append(e.Producers, guideScope(f.ID, "worker"))
			e.Mechanics = append(e.Mechanics, guideEntryMechanics["all:"+k]...)
			e.Mechanics = append(e.Mechanics, guideEntryMechanics[guideScope(f.ID, k)]...)
			add(e)
		}
		for _, k := range slices.Sorted(maps.Keys(r.Rosters[f.ID])) {
			s := g.actorSpec(p, k)
			e := makeEntry(k, "unit", s.Name, guideRoles[k], guideDesc(k, s))
			if k == bastionPair {
				guideOrderStats(e.Stats, s, true)
				e.Availability = "Это одна позиция очереди, которая выпускает двух бойцов, а не отдельный корпус."
			} else {
				e.Stats = guideActorStats(g, p, k, s)
				if !isBastion(p) || (k != "guard" && k != bastionShield) {
					guideOrderStats(e.Stats, s, true)
					e.Availability = "Заказ в готовом здании. Время указано без ожидания в очереди и места выпуска."
				} else {
					e.Availability = "Выходит только в составе Звена. Отдельно не заказывается; стоимость и время относятся ко всему Звену."
					e.Stats["pop"] = s.Pop
				}
			}
			e.Mechanics = append(e.Mechanics, guideEntryMechanics["all:"+k]...)
			e.Mechanics = append(e.Mechanics, guideEntryMechanics[guideScope(f.ID, k)]...)
			add(e)
		}
		if w := mem["worker"]; w != nil {
			for _, k := range sites {
				w.Produces = append(w.Produces, mem[k].ID)
			}
		}
		t, hasTech := g.techFor(f.ID)
		if hasTech {
			e := makeEntry(t.ID, "research", t.Name, "Исследование", guideResearchDesc[t.ID])
			e.Stats["cost"], e.Stats["time"] = t.Cost, t.Seconds
			e.Requirements = append(e.Requirements, guideNeed("Готовое здание; при его потере исследование прерывается.", mem[t.Building].ID))
			e.Producers = append(e.Producers, mem[t.Building].ID)
			mem[t.Building].Produces = append(mem[t.Building].Produces, e.ID)
			e.Availability = "Завершить исследование можно один раз за матч; прерванное можно заказать заново."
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
		for _, opt := range guideSpecializations(f.ID) {
			site := mem[opt.site]
			e := makeEntry(opt.id, "research", opt.name, opt.role, opt.desc)
			e.Availability = opt.availability
			if opt.paid {
				e.Stats = guideSpecializationStats(f.ID, opt)
				e.Requirements = append(e.Requirements, guideNeed("Нужно готовое особое здание фракции.", mem["lab"].ID))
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

	ore := guideEntry("neutral", "ore", nil, "other", r.Kinds["ore"].Name, "Ресурс", "Запас соли зависит от карты и конкретной жилы. Координаты месторождений видны заранее, а остаток проверяйте после разведки.", "control", "elimination")
	ore.Stats["radius"], ore.Stats["cargo"], ore.Stats["crew"] = r.Kinds["ore"].Radius, workerLoad, idealCrew
	ore.Stats["mining"], ore.Stats["richMining"], ore.Stats["crowdDelay"] = guideSeconds(workTicks), guideSeconds(richWorkTicks), guideSeconds(mineTicks(idealCrew+1)-mineTicks(idealCrew))
	ore.Mechanics = append(ore.Mechanics, guideText("Рейсы", "Задержка считается по работникам одного владельца. Соль зачисляется тому, кто её привёз, даже при доставке на союзный склад.", "sim/unit.go · sim/allied_depots.go"))
	relay := guideEntry("neutral", "relay", nil, "other", "Точка контроля", "Цель карты", "Подведите к точке вооружённого мобильного бойца с прямой линией видимости. Рабочий и безоружные юниты не занимают точку. Присутствие обеих сторон останавливает начисление.", "control")
	relay.Stats["radius"], relay.Stats["captureRadius"] = r.Kinds["relay"].Radius, captureRadius
	relay.Stats["captureTime"], relay.Stats["stealTime"] = guideSeconds(captureTicks), guideSeconds(stealTicks)
	relay.Mechanics = append(relay.Mechanics, guideText("Начисление", "Удерживайте занятую точку бойцом той же стороны. На Дамбах точки равноценны; на других картах основная приносит больше, а вторая боковая у той же стороны даёт очко через секунду.", "sim/game.go · sim/fixed_maps.go"))
	doc.Entries = append(doc.Entries, ore, relay)

	ar := &Game{objective: SkirmishObjective}
	roster := FirstArenaRoster()
	arenaMember := map[string]string{}
	for _, k := range roster {
		arenaMember[k] = "Входит в стартовый отряд каждого места."
	}
	for _, change := range []string{"recon", "line"} {
		swap, _ := roster.Swap(change)
		for _, k := range swap {
			if _, ok := arenaMember[k]; !ok {
				arenaMember[k] = "Доступен как личная замена между боями."
			}
		}
	}
	for _, k := range slices.Sorted(maps.Keys(arenaMember)) {
		s := ar.actorSpec(nil, k)
		e := guideEntry("arena", k, nil, "unit", s.Name, guideRoles[k], guideDesc(k, s), SkirmishArena, SkirmishTeamArena)
		e.Stats = guideActorStats(ar, nil, k, s)
		e.Availability = arenaMember[k] + " Здесь нет фракционных бонусов, покупки и производства."
		e.Mechanics = append(e.Mechanics, guideEntryMechanics["all:"+k]...)
		doc.Entries = append(doc.Entries, e)
	}
	return doc
}

func guideModes() []EncyclopediaMode {
	common := func() map[string]any {
		return map[string]any{"startSalt": startOre, "capacity": maxCap, "maxPlannedOrders": maxPlannedOrders, "hz": Hz, "refill": guideSeconds(reserveWait)}
	}
	control := common()
	control["goal"] = StandardRules().Goal
	arena := func(size int) map[string]any {
		return map[string]any{"size": size, "fighters": len(FirstArenaRoster()), "fightTime": guideSeconds(skirmishFightTicks), "hz": Hz}
	}
	return []EncyclopediaMode{
		{"control", "Удержание точек", "Очки дают занятые точки с присутствием бойцов. Побеждает сторона, набравшая нужный счёт без равенства, либо лидер к истечению выбранного лимита; уничтожение всех зданий соперников тоже завершает матч.", control, []EncyclopediaText{
			guideText("Фракции и туман", "Обычные правила цен и строительства. Союзники делят обзор, но не соль или управление. На экране указаны клетки уже расширенной карты; обзор фактически больше значения из базовой спецификации.", "room.go · sim/expansion.go · sim/view.go"),
			guideText("Таймер", "Длительность выбирает ведущий. При равном счёте по окончании времени — ничья.", "room.go · sim/game.go"),
		}},
		{"elimination", "На выбывание", "Матч без таймера и победы по очкам. Вы остаётесь в игре, пока живо хотя бы одно своё здание; потерю штаба можно пережить и отстроиться.", common(), []EncyclopediaText{
			guideText("Восстановление штаба", "Когда готового штаба больше нет, начинается отсчёт до раскрытия оставшихся зданий противникам. Новый готовый штаб снова прячет их туманом.", "sim/expansion.go"),
		}},
		{SkirmishArena, "Стычка 1×1", "Два человека, без ботов. Каждый получает нейтральный отряд без экономики, производства и фракционных модификаторов.", arena(skirmishSize), []EncyclopediaText{
			guideText("Внутри боя", "Победа за уничтожение противоположного отряда. Истечение времени или одновременная гибель обоих отрядов дают ничью.", "sim/skirmish.go"),
		}},
		{SkirmishTeamArena, "Стычка 2×2", "Две команды по два места, видимость общая внутри команды. Ведущий может явно заполнить свободные места ботами; занятое место не замещается.", arena(skirmishTeamSize), []EncyclopediaText{
			guideText("Места и бой", "Игрок управляет только своим отрядом. Явный выход снимает его звено, обрыв и обновление страницы — нет. Команда выигрывает бой только когда у соперника не осталось бойцов; по таймеру или двойному разгрому — ничья.", "sim/skirmish_team.go · skirmish_teams.go"),
		}},
	}
}

func guideMaps(r Rules) []EncyclopediaMap {
	g := []EncyclopediaMap{}
	for _, m := range r.Maps {
		e := EncyclopediaMap{ID: m.ID, Name: m.Name, Desc: guideMapDesc[m.ID], Stats: map[string]any{}, Formats: []EncyclopediaFormat{}, Mechanics: []EncyclopediaText{}}
		layout := mapOf(m.ID)
		e.Stats["pointCount"] = len(layout.objectives)
		if layout.equalRelayPoints > 0 {
			e.Stats["equalPoints"] = layout.equalRelayPoints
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

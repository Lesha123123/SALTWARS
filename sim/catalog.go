package sim

const (
	worldSize = 65
	relayGoal = 1350
	maxCap    = 36
	startOre  = 180
	hardQueue = 5
)

var baseSpecs = map[string]Spec{
	"hq":          {Name: "Штаб", Desc: "Принимает соль, даёт 12 мест. Через минуту после потери штаба враг увидит оставшиеся здания.", Cost: 250, Seconds: 40, HP: 1150, Radius: 1.25, Sight: 9, Produces: []string{"worker", "scout"}},
	"yard":        {Name: "Сборочный цех", Desc: "Собирает боевые дроны и специалистов фракции. Несколько цехов работают параллельно.", Cost: 100, Seconds: 15, Radius: .87, Sight: 5, HP: 450, Produces: []string{"guard", "heavy"}},
	"depot":       {Name: "Склад", Desc: "Даёт 8 мест и принимает соль ближе к жиле. Общий предел — 36 мест.", Cost: 75, Seconds: 11, Radius: .69, Sight: 4, HP: 310},
	"tower":       {Name: "Вышка", Desc: "Стреляет после завершения. Стройка в пределах 6 клеток от своего готового штаба ускоряется в 3,2 раза, пока в 9 клетках от штаба виден вражеский боевой дрон.", Cost: 115, Seconds: 17, Radius: .66, Range: 5.2, Sight: 6, HP: 410, Damage: 22},
	"worker":      {Name: "Рабочий", Desc: "Нюхает соль и строит. Несколько рабочих ускоряют одно строительство.", Cost: 40, Seconds: 8, Pop: 1, Radius: .26, Sight: 5, HP: 75, Speed: 2.45},
	"scout":       {Name: "Разведчик", Desc: "Быстрый обзор и захват. Слаб против стражей, опасен для одиноких рабочих.", Cost: 55, Seconds: 10, Pop: 1, Radius: .30, Range: 1.45, Sight: 8, HP: 96, Speed: 3.4, Damage: 13},
	"guard":       {Name: "Страж", Desc: "Дальний огонь; особенно силён против разведчиков. Плохо пробивает постройки.", Cost: 78, Seconds: 10, Pop: 2, Radius: .35, Range: 3.6, Sight: 6, HP: 160, Speed: 2.35, Damage: 23},
	"heavy":       {Name: "Таран", Desc: "Осадный урон по зданиям и броня против стражей. Медленный, стрельба только вблизи.", Cost: 142, Seconds: 18, Pop: 3, Radius: .47, Range: 1.7, Sight: 5, HP: 315, Speed: 1.75, Damage: 40},
	"suppressor":  {Name: "Подавитель", Desc: "Дальняя поддержка Мартена. Стреляет после 1,2 секунды неподвижности, на дистанции 2,6–6 клеток. Вблизи и на ходу беззащитен. Не преследует сам.", Cost: 112, Seconds: 15, Pop: 2, Radius: .40, MinRange: 2.6, Range: 6, Sight: 6, HP: 120, Speed: 1.9, Damage: 19},
	"bulwark":     {Name: "Заслон", Desc: "Неподвижный заслон лучше переносит огонь разведчиков и импульсников. Прикрывает точку, но уязвим перед дальним огнём стража.", Cost: 68, Seconds: 12, Pop: 2, Radius: .36, Range: 1.3, Sight: 6, HP: 138, Speed: 2.0, Damage: 11},
	"guide":       {Name: "Проводник", Desc: "Стоя ускоряет свои отряды по приказу движения и работников с грузом на 12% в 4 клетках. Бонусы не складываются. Не стреляет и не захватывает.", Cost: 57, Seconds: 10, Pop: 1, Radius: .28, Sight: 5, HP: 76, Speed: 3.15},
	"pulse":       {Name: "Импульсник", Desc: "Огонь замедляет лёгкую подвижную цель на 12% на секунду. Поддерживает отход, но проигрывает дальнему огню стража.", Cost: 64, Seconds: 11, Pop: 1, Radius: .29, Range: 2.8, Sight: 6, HP: 75, Speed: 2.2, Damage: 8},
	"repairer":    {Name: "Ремонтник", Desc: "Стоя на месте, ремонтирует один свой объект рядом: до 4 здоровья за 1 ед. соли в секунду (7 после полевой инженерии). Без оружия.", Cost: 68, Seconds: 11, Pop: 1, Radius: .29, Sight: 5, HP: 100, Speed: 2.1},
	"interceptor": {Name: "Перехватчик", Desc: "Быстрый ближний дрон. Силен против рабочих и разведчиков, уязвим перед стражами, плохо пробивает постройки.", Cost: 90, Seconds: 12, Pop: 2, Radius: .30, Range: 1.4, Sight: 7, HP: 78, Speed: 3.9, Damage: 17},
	"observer":    {Name: "Дозорный", Desc: "Обзор 8 в пути, 11 после двух секунд стоянки. Улучшение даёт 9 и 13. Скалы закрывают лучи. Не стреляет и не захватывает станции.", Cost: 77, Seconds: 12, Pop: 1, Radius: .28, Sight: 8, HP: 72, Speed: 2},
	"ore":         {Name: "Жила соли", Desc: "До 3 рабочих на жилу. Каждый лишний добавляет всем вашим рабочим на ней 1 с за рейс. Разделите добычу между жилами.", Radius: .71, HP: 780},
	"relay":       {Name: "Ретранслятор", Desc: "Встаньте боевыми юнитами рядом. Центр даёт 2 очка/с, боковая станция — 1, вторая боковая — 0,5. Соперник блокирует начисление.", Radius: .59, HP: 1},
}

func Catalog() Rules {
	kinds := make(map[string]Spec, len(baseSpecs))
	for name, spec := range baseSpecs {
		spec.Produces = append([]string(nil), spec.Produces...)
		kinds[name] = spec
	}
	kinds[bastionPair] = bastionPairSpec()
	kinds[bastionShield] = bastionShieldSpec()
	rules := Rules{
		Maps: append(RadialMaps(),
			Option{ID: quarryMap, Name: "Нижний карьер", Desc: "Два открытых спуска к богатой жиле. Пояс чаши даёт безопаснее расшириться и обойти низ. Команды 1×1 и 2×2."},
			Option{ID: reservoirMap, Name: "Резервуар", Desc: "Четыре моста ведут в обход центральной станции. По углам — базы, на подходах к центру — богатые залежи соли. 2–4 игрока."},
			Option{ID: damsMap, Name: "Две дамбы", Desc: "Две отдельные насыпи. Между фронтами можно перейти только в тылу. Команды 1×1 и 2×2. На удержании обе точки дают по 2 очка в секунду."},
		),
		Factions: []Option{
			{ID: "forge", Name: "Цех", Desc: "Строит за 80% обычного времени. Заслон удерживает позиции, ремонтник помогает своим войскам."},
			{ID: "drift", Name: "Поток", Desc: "Рабочие движутся на 15% быстрее. Проводник помогает сменить позицию, перехватчик быстро выходит во фланг."},
			{ID: "prism", Name: "Призма", Desc: "Разведчики видят на 2 клетки дальше. Импульсник сдерживает противника, дозорный расширяет обзор."},
			{ID: BastionFaction, Name: "Бастион", Desc: "Рабочий и Звено в одной очереди Штаба. Щитовик прикрывает своего Стража. Цех: только Таран."},
		},
		Kinds: kinds, Goal: relayGoal, Technologies: append([]Technology(nil), technologyCatalog[:]...),
	}
	rules.Rosters = map[string]map[string]Spec{}
	rules.Sites = map[string]map[string]Spec{}
	for i, opt := range rules.Factions {
		f := opt.ID
		rules.Factions[i].Desc = doctrines[f]
		rules.Rosters[f] = map[string]Spec{}
		rules.Sites[f] = map[string]Spec{}
		for _, k := range sites {
			rules.Sites[f][k] = specFor(f, k)
		}
		for k := range roster[f] {
			rules.Rosters[f][k] = specFor(f, k)
		}
		if f == BastionFaction {
			rules.Rosters[f][bastionPair] = bastionPairSpec()
		}
	}
	return rules
}

func specFor(faction, kind string) Spec {
	s := siteSpec(faction, kind, baseSpecs[kind])
	if faction == BastionFaction && kind == bastionShield {
		return bastionShieldSpec()
	}
	switch faction {
	case "forge":
		if kind == "hq" || kind == "yard" || kind == "depot" || kind == "tower" || kind == "lab" || kind == "node" {
			s.Seconds *= .80
		}
	case "prism":
		if kind == "scout" {
			s.Sight += 2
		}
	}
	if kind == "worker" {
		switch faction {
		case "drift":
			s.Desc = "Нюхает соль. Ставит маяк доставки и сразу уходит."
		case "prism":
			s.Desc = "Нюхает соль. Создаёт ядро и возвращается к работе."
		case "bastion":
			s.Desc = "Нюхает соль. Отдаёт 16 здоровья за личинку, затем лечится вне боя."
		}
	}
	return chassisSpec(faction, kind, s)
}

package sim

// Each chassis keeps its command and targeting role. The same values feed the
// authoritative simulation, production and public catalog.
type chassis struct {
	name         string
	hull, shield int
	speed        float64
	damage       int
}

var roster = map[string]map[string]chassis{
	"forge": {
		"worker":     {"Клепальщик", 81, 0, 2.34, 0},
		"scout":      {"Искра", 97, 0, 3.28, 13},
		"guard":      {"Стрелок", 151, 0, 2.24, 22},
		"heavy":      {"Крушитель", 319, 0, 1.62, 41},
		"bulwark":    {"Заслон", 141, 0, 1.96, 11},
		"repairer":   {"Сварщик", 104, 0, 2.05, 0},
		"suppressor": {"Залп", 116, 0, 1.86, 19},
	},
	"drift": {
		"worker":      {"Курьер", 69, 0, 2.8175, 0},
		"scout":       {"Стриж", 93, 0, 3.81, 13},
		"guard":       {"Коршун", 153, 0, 2.64, 23},
		"heavy":       {"Буран", 302, 0, 2.01, 40},
		"guide":       {"Маяк", 72, 0, 3.38, 0},
		"interceptor": {"Сокол", 77, 0, 4.03, 17},
	},
	"prism": {
		"worker":   {"Собиратель", 55, 20, 2.45, 0},
		"scout":    {"Луч", 68, 22, 3.43, 12},
		"guard":    {"Спектр", 110, 36, 2.32, 22},
		"heavy":    {"Обелиск", 232, 68, 1.71, 41},
		"pulse":    {"Вспышка", 53, 21, 2.26, 8},
		"observer": {"Око", 48, 24, 2.12, 0},
	},
	BastionFaction: {
		"worker":      {"Муравей", 78, 0, 2.38, 0},
		"scout":       {"Паук", 101, 0, 3.32, 13},
		"guard":       {"Богомол", 160, 0, 2.44, 23},
		"heavy":       {"Геркулес", 335, 0, 1.72, 40},
		bastionShield: {"Скарабей", 125, 0, 2.44, 0},
	},
}
var doctrines = map[string]string{
	"forge":        "Переплавка возвращает 10% цены каждой потерянной машины с округлением вниз. Стройка занимает на 20% меньше времени. Работают до трёх строителей. Военкомат открывает модули Роддома.",
	"drift":        "Все машины быстрее аналогов, но легче бронированы. Курьер на 15% быстрее обычного рабочего. Курьер оставляет маяк и уходит. Готовые здания, кроме Мозга, переезжают по прямой.",
	"prism":        "У всех машин есть щит. Через 5 секунд без попаданий он восстанавливает 10% запаса в секунду с округлением вверх. Стройка автономна. Здания образуют связь на расстоянии до 7 м. Щель принимает подкрепления.",
	BastionFaction: "Панцирь каждой машины поглощает 1 урон за попадание. Скарабей принимает до трети урона своего Богомола, пока они рядом. Муравей отдаёт 16 здоровья за личинку. Мутатор открывает эволюции.",
}

func chassisSpec(faction, kind string, s Spec) Spec {
	c, ok := roster[faction][kind]
	if !ok {
		return s
	}
	s.Name, s.HP, s.Shield, s.Speed, s.Damage = c.name, c.hull, c.shield, c.speed, c.damage
	switch faction {
	case "drift":
		if kind == "guard" {
			s.Range = 3.73
		}
	case BastionFaction:
		s.Armor = 1
		if kind == "guard" {
			s.Range = 3.60
		}
	case "forge":
		s.Salvage = s.Cost / 10
		if kind == "guard" {
			s.Range = 3.63
		}
	}
	return s
}
func (e *actor) recharge(tick int) {
	if e.spec.Shield == 0 || e.HP <= 0 || e.Shield >= e.spec.Shield || tick < e.nextShield {
		return
	}
	e.Shield = min(e.spec.Shield, e.Shield+(e.spec.Shield+9)/10)
	e.nextShield = tick + Hz
}

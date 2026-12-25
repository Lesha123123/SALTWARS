package sim

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

var sites = []string{"hq", "yard", "depot", "tower", "node", "lab"}
var labels = map[string][]string{
	"forge":   {"Завод", "Роддом", "Закладка", "Дырокол", "Шиномонтаж", "Военкомат"},
	"drift":   {"Мозг", "Сборщик", "Буфер", "Шокер", "Разгон", "Подслушка"},
	"prism":   {"Исток", "Лоно", "Тайник", "Проектор", "Зарядка", "Щель"},
	"bastion": {"Матка", "Яйцеклад", "Пузо", "Плеватель", "Корневище", "Мутатор"},
}
var perks = map[string][2]string{
	"forge":   {"Восстанавливает каждой своей машине в радиусе 4 м до 3 здоровья в секунду.", "Открывает модули для Роддомов. Выберите один модуль на каждый Роддом."},
	"drift":   {"Ускоряет свои машины на 20% на 4 с в радиусе 3.", "Каждые 8 секунд на 2 секунды увеличивает обзор до 11."},
	"prism":   {"Восстанавливает щиты своим юнитам в радиусе 4 м. Соединяет здания на расстоянии до 7 м.", "Выберите активную Щель. Через неё выходят новые боевые юниты, пока она подключена к сети."},
	"bastion": {"Распространяет слизь по земле. На ней жуки быстрее на 10% и лечатся вне боя.", "Даёт каждому другому зданию выбор из двух эволюций. Кокон на 12 с, выбор необратим."},
}
var recruits = map[string][]string{"bastion": {"borer", "nurse"}, "prism": {"star"}, "drift": {"rocket"}}

func init() {
	baseSpecs["node"] = Spec{Name: "Поддержка", Cost: 95, Seconds: 13, HP: 340, Radius: .77, Sight: 5}
	baseSpecs["lab"] = Spec{Name: "Спецздание", Cost: 125, Seconds: 16, HP: 370, Radius: .81, Sight: 5}
	for k, s := range map[string]Spec{
		"rocket": {Name: "Салют", Desc: "Ракетный залп с уроном по площади. Уязвим вблизи.", Cost: 126, Seconds: 16, Pop: 3, Radius: .38, Sight: 6, Speed: 2.4, Damage: 23, Range: 5},
		"star":   {Name: "Звезда", Desc: "Каждый выстрел возвращает до 5 щита раненому союзнику рядом.", Cost: 104, Seconds: 13, Pop: 2, Radius: .33, Sight: 6, Speed: 2.25, Damage: 15, Range: 3.3},
		"borer":  {Name: "Короед", Desc: "Жвалы наносят четырёхкратный урон зданиям.", Cost: 76, Seconds: 10, Pop: 2, Radius: .31, Sight: 5, Speed: 2.7, Damage: 10, Range: 1.15},
		"nurse":  {Name: "Трутень", Desc: "Лечит соседей даже в бою. При гибели замедляет врагов.", Cost: 88, Seconds: 12, Pop: 2, Radius: .32, Sight: 6, Speed: 2.3},
	} {
		baseSpecs[k] = s
	}
	roster["drift"]["rocket"] = chassis{"Салют", 118, 0, 2.7, 23}
	roster["prism"]["star"] = chassis{"Звезда", 82, 38, 2.25, 15}
	roster["bastion"]["borer"] = chassis{"Короед", 115, 0, 2.7, 10}
	roster["bastion"]["nurse"] = chassis{"Трутень", 97, 0, 2.3, 0}
}
func siteSpec(f, k string, s Spec) Spec {
	for i, kind := range sites {
		if kind == k && labels[f] != nil {
			s.Name = labels[f][i]
			if i >= 4 {
				s.Desc = perks[f][i-4]
			}
			if f == "bastion" && k == "yard" {
				s.Desc = "Выращивает Геркулесов, Короедов и Трутней."
			}
			return s
		}
	}
	return s
}
func (g *Game) hasSite(id int, k string) bool {
	for _, e := range g.solids {
		if e.Owner == id && e.HP > 0 && e.Build >= 1 && e.Kind == k {
			return true
		}
	}
	return false
}

var choices = map[string][2]string{"hq": {"mother", "queen"}, "yard": {"hatch", "flesh"}, "depot": {"glut", "stomach"}, "tower": {"acid", "spike"}, "node": {"fungus", "nerve"}}

func (g *Game) specialize(p *playerState, sel []*actor, c Command, q vec) error {
	bad := fmt.Errorf("Выберите одно готовое здание с доступным улучшением")
	if len(sel) != 1 {
		return bad
	}
	e := sel[0]
	if e.Build < 1 || e.spec.Speed > 0 || e.Kind == "relay" || e.Morph > 0 || e.Moving || g.standard && e.dismantler != 0 {
		return bad
	}
	if c.Op == "relocate" {
		if p.Faction != "drift" || e.Kind == "hq" || len(e.queue) > 0 {
			return fmt.Errorf("Мозг не переезжает. У другого здания перед переездом освободите очередь.")
		}
		q = g.world.center(g.world.cell(q))
		if !g.world.flatFoundation(q, e.spec.Radius+.18) {
			return fmt.Errorf("На склоне нельзя остановить здание.")
		}
		if g.standard {
			// Command admission can inspect only the player's known scene.
			// Even a formerly observed neighbouring square may now contain
			// a hidden fractional-position building in transit.
			r := siteFootprintRadius(e.Kind, e.spec.Radius)
			if !g.siteInSight(p, q, r) || !knownBuildGround(g, p, q, r) ||
				g.knownRelocationApproaches(p, q, e.spec.Radius, e.ID) < 2 {
				return fmt.Errorf("Нужна свободная видимая площадка")
			}
			if g.ownPlanConflict(p.ID, 0, q, r) || g.staticFootprintConflict(p, q, r, true, e.ID) ||
				!g.visibleRelocationMobilesFit(p, q, r, e.ID) {
				return fmt.Errorf("Площадка занята или перекрыта")
			}
		} else if !g.siteInSight(p, q, e.spec.Radius+.18) || (g.world.contact != nil && !g.world.buildTerrainFits(q, e.spec.Radius+.18)) || !g.clearAt(q, e.spec.Radius+.18, e.ID, true) || g.openKnownApproaches(p, q, e.spec.Radius) < 2 {
			return fmt.Errorf("Нужна свободная видимая площадка")
		}
		if !g.canRoll(e, q) {
			return fmt.Errorf("Нет прямого проезда. Выберите промежуточную точку")
		}
		e.dest = q
		e.Moving = true
		return nil
	}
	cost := 85
	if g.standard {
		cost = standardEvolutionCost
	}
	switch p.Faction {
	case "prism":
		if e.Kind != "lab" {
			return bad
		}
		on := e.Mod != "gate"
		for _, b := range g.solids {
			if b.Owner == p.ID && b.Kind == "lab" {
				b.Mod = ""
			}
		}
		if on {
			e.Mod = "gate"
		}
		return nil
	case "forge":
		if e.Kind != "yard" || e.Mod != "" || (c.Kind != "armor" && c.Kind != "line") {
			return bad
		}
		cost = 65
		if g.standard {
			cost = standardMartenModuleCost
		}
	case "bastion":
		a, ok := g.evolutionChoices(e.Kind)
		if !ok || e.Mod != "" || (c.Kind != a[0] && c.Kind != a[1]) {
			return bad
		}
	default:
		return bad
	}
	if !g.hasSite(p.ID, "lab") {
		return fmt.Errorf("Сначала постройте %s", labels[p.Faction][5])
	}
	if p.ore < cost {
		return fmt.Errorf("Не хватает соли. Нужно %d", cost)
	}
	p.ore -= cost
	p.spent += cost
	e.Mod = c.Kind
	if isBastion(p) {
		seconds := 12
		if g.standard {
			seconds = standardEvolutionSeconds
			e.morphPaid = cost
			p.nextProductionID++
			e.morphID = p.nextProductionID
		}
		e.Morph = seconds
		e.until = g.tick + seconds*Hz
	}
	return nil
}

// Arrival checks use actual geometry; command-time approaches must not
// count an unseen solid, including an enemy building between tile centres.
func (g *Game) knownRelocationApproaches(p *playerState, q vec, r float64, ignore int) int {
	n := 0
	for k := 0; k < 8; k++ {
		a := float64(k) * math.Pi / 4
		at := q.add(vec{math.Cos(a) * (r + .65), math.Sin(a) * (r + .65)})
		if g.siteInSight(p, at, .36) && g.knownFormationFit(p, at, .36, ignore) {
			n++
		}
	}
	return n
}

func (g *Game) visibleRelocationMobilesFit(p *playerState, q vec, r float64, ignore int) bool {
	for _, u := range g.actors {
		if u.HP <= 0 || u.ID == ignore || u.spec.Speed <= 0 || airborne(u) || !g.canSee(p, u) {
			continue
		}
		if distance(pos(u), q) < r+u.spec.Radius {
			return false
		}
	}
	return true
}

func (g *Game) canRoll(e *actor, q vec) bool {
	// Static exact ridge/bridge geometry and personally known structures
	// may reject the order, but an unseen actor or shutter may not.
	profiled := g.world.contact != nil
	if profiled || g.standard {
		if profiled {
			if !g.routeDirectFit(e, q) {
				return false
			}
		} else {
			// Standard synthetic/flat fixtures without a contact profile:
			// sample the same player-known scene, never actual hidden solids.
			d := q.sub(pos(e))
			n := max(1, int(math.Ceil(distance(q, pos(e))*4)))
			for j := 1; j <= n; j++ {
				at := pos(e).add(d.scale(float64(j) / float64(n)))
				if !g.knownFormationFit(g.byPlayer[e.Owner], at, e.spec.Radius, e.ID) {
					return false
				}
			}
		}
		sweep := contactSegment{pos(e), q}
		for _, u := range g.actors {
			if u.HP > 0 && u.ID != e.ID && u.spec.Speed > 0 && !airborne(u) && g.canSee(g.byPlayer[e.Owner], u) {
				r := e.spec.Radius + u.spec.Radius
				if distanceSegment2(pos(u), sweep) < r*r {
					return false
				}
			}
		}
		for _, r := range g.stations {
			rad := r.spec.Radius + e.spec.Radius + .85
			if distanceSegment2(pos(r), sweep) < rad*rad {
				return false
			}
		}
		return true
	}
	// Historic maps keep their original admission rule.
	d := q.sub(pos(e))
	n := max(1, int(math.Ceil(distance(q, pos(e))*4)))
	for j := 1; j <= n; j++ {
		p := pos(e).add(d.scale(float64(j) / float64(n)))
		if !g.clearAt(p, e.spec.Radius, e.ID, true) {
			return false
		}
		for _, r := range g.stations {
			if distance(pos(r), p) < r.spec.Radius+e.spec.Radius+.85 {
				return false
			}
		}
	}
	return true
}

// The support perimeter is measured between world-space centres, without
// a line-of-sight test. Iris's seven-metre building link is separate.
func nodeSupportRadius(faction string) float64 {
	switch faction {
	case "forge", "prism":
		return 4
	case "drift":
		return 3
	}
	return 0
}

// Actual stopping destination: unlike the preliminary, player-known
// route, this final admission uses physical occupancy and all own paid
// plans. A plan does not become a solid during the journey.
func (g *Game) actualRelocationFits(e *actor, q vec) bool {
	r := siteFootprintRadius(e.Kind, e.spec.Radius)
	return g.world.flatFoundation(q, r) && g.world.buildTerrainFits(q, r) &&
		g.clearAt(q, r, e.ID, true) &&
		!g.ownPlanConflict(e.Owner, 0, q, r) &&
		!g.staticFootprintConflict(g.byPlayer[e.Owner], q, r, false, e.ID)
}

func (g *Game) stepSites() {
	converted := false
	for _, e := range g.solids {
		if e.Owner == 0 || e.HP <= 0 {
			continue
		}
		if e.Moving {
			q := e.dest
			if distance(pos(e), q) > .15 {
				q = pos(e).add(q.sub(pos(e)).unit().scale(.15))
			}
			if !g.clearAt(q, e.spec.Radius, e.ID, true) ||
				(g.world.contact != nil && !g.world.clearStep(pos(e), q, e.spec.Radius)) ||
				(g.standard && q == e.dest && !g.actualRelocationFits(e, q)) {
				e.Moving = false
				continue
			}
			if len(g.iris.pending) > 0 && pos(e) != q {
				g.wakeSiphonsMoved(e, pos(e), q, false)
			}
			e.X, e.Y = q.x, q.y
			g.grid.dirty = true
			e.Moving = q != e.dest
		}
		if g.standard && e.Mod == "tumors" && e.Morph == 0 {
			g.tryTumor(e)
		}
		if e.Morph > 0 {
			e.Morph = (e.until - g.tick + Hz - 1) / Hz
			if e.Morph == 0 {
				if g.broodRace(g.byPlayer[e.Owner]) {
					g.completeBroodMorph(e)
					converted = converted || airborne(e)
					continue
				}
				switch e.Mod {
				case "queen":
					e.MaxHP += 240
					e.HP += 240
					e.spec.Damage = 21
					e.spec.Range = 5
				case "spike":
					e.spec.Range = 7
					e.spec.Sight = 8
					e.spec.Damage = 42
				}
			}
		}
	}
	if converted {
		n := 0
		for _, e := range g.solids {
			if !airborne(e) {
				g.solids[n] = e
				n++
			}
		}
		clear(g.solids[n:])
		g.solids = g.solids[:n]
	}
	if g.tick%Hz != 0 {
		return
	}
	for _, p := range g.players {
		if isBastion(p) && (!p.out || g.standard && (len(p.slime) > 0 || len(p.overgrowth) > 0)) {
			g.grow(p)
		}
	}
	for _, e := range g.solids {
		if e.HP <= 0 || e.Owner <= 0 || e.Build < 1 || e.Kind == "relay" {
			continue
		}
		p := g.byPlayer[e.Owner]
		if g.irisRace(p) {
			e.Linked = g.liveIrisLink(e)
			continue
		}
		if p.Faction == "prism" {
			e.Linked = false
			for _, b := range g.solids {
				if b != e && b.Owner == p.ID && b.Kind != "relay" && b.HP > 0 && b.Build >= 1 && distance(pos(e), pos(b)) <= 7 {
					e.Linked = true
					break
				}
			}
		}
	}
	for _, u := range g.actors {
		if u.Owner == 0 || u.assemblyYard != 0 || airborne(u) || u.spec.Speed <= 0 || u.HP <= 0 {
			continue
		}
		p := g.byPlayer[u.Owner]
		heal, charge := 0, 0
		var healer, charger, accelerator *actor
		hasteBefore := u.haste
		if isBastion(p) {
			if g.slimy(p, pos(u)) {
				u.haste = g.tick + Hz
				heal = 2
			}
			if u.Kind == "worker" {
				heal = max(heal, 2)
			}
			for _, v := range g.actors {
				if v.Kind == "nurse" && v != u && v.Owner == u.Owner && v.HP > 0 && distance(pos(v), pos(u)) < 3.6 {
					if g.standard {
						if !g.world.clearRay(g.world.cell(pos(v)), g.world.cell(pos(u))) {
							continue
						}
						before := u.HP
						u.HP = min(u.MaxHP, u.HP+4)
						if u.HP > before {
							g.emitSupport("support-repair", v, u)
						}
					} else {
						heal += 4
					}
					break
				}
			}
		} else {
			reach := nodeSupportRadius(p.Faction)
			for _, b := range g.solids {
				if b.Owner != u.Owner || b.Build < 1 || b.HP <= 0 || b.Moving {
					continue
				}
				if distance(pos(u), pos(b)) > reach {
					continue
				}
				switch p.Faction {
				case "forge":
					if b.Kind == "node" {
						heal = 3
						if healer == nil {
							healer = b
						}
					}
				case "prism":
					if b.Linked && charge < 3 {
						charge, charger = 3, b
					}
					if b.Kind == "node" && charge < 7 {
						charge, charger = 7, b
					}
				case "drift":
					if b.Kind == "node" {
						u.haste = g.tick + 4*Hz
						if accelerator == nil {
							accelerator = b
						}
					}
				}
			}
		}
		if !isBastion(p) || g.tick-u.lastHit >= 4*Hz && u.cooldown == 0 {
			before := u.HP
			u.HP = min(u.MaxHP, u.HP+heal)
			if u.HP > before {
				if healer == nil {
					g.emitSupport("support-heal-self", nil, u)
				} else {
					g.emitSupport("support-repair", healer, u)
				}
			}
		}
		if charge > 0 && g.tick >= u.nextShield-Hz {
			before := u.Shield
			u.Shield = min(u.spec.Shield, u.Shield+charge)
			if u.Shield > before {
				g.emitSupport("support-shield", charger, u)
			}
		}
		if accelerator != nil && u.haste > hasteBefore {
			g.emitSupport("support-haste", accelerator, u)
		}
	}
}

func (g *Game) slimy(p *playerState, v vec) bool {
	i := g.world.cell(v)
	return i >= 0 && i < len(p.slime) && p.slime[i] > 0
}
func (g *Game) grow(p *playerState) {
	if g.standard {
		g.growStandardSlime(p)
		return
	}
	w := g.world.width()
	n := len(g.world.terrain)
	if len(p.slime) != n {
		p.slime = make([]byte, n)
	}
	for i, v := range p.slime {
		if v > 0 {
			p.slime[i]--
		}
	}
	// Multi-source flood. Different root ages are remaining travel budgets.
	type seed struct{ i, d int }
	todo := make([]seed, 0, 96)
	best := make([]int, n)
	add := func(i, d int) {
		if i >= 0 && i < n && d > best[i] && g.world.terrain[i] == '.' {
			best[i] = d
			todo = append(todo, seed{i, d})
		}
	}
	for _, b := range g.solids {
		if b.Owner != p.ID || b.Kind == "relay" || b.Build < 1 || b.HP <= 0 {
			continue
		}
		r := 4
		if !g.standard && b.Mod == "mother" && b.Morph == 0 {
			r = 6
		}
		if b.Kind == "node" {
			b.growth++
			if b.Mod == "fungus" && b.Morph == 0 {
				b.growth++
			}
			r += min(n, b.growth/3)
		}
		add(g.world.cell(pos(b)), r)
	}
	for j := 0; j < len(todo); j++ {
		t := todo[j]
		if t.d < best[t.i] {
			continue
		}
		p.slime[t.i] = byte(5 + t.i%7)
		if t.d > 1 {
			add(t.i+w, t.d-1)
			add(t.i-w, t.d-1)
			if t.i%w > 0 {
				add(t.i-1, t.d-1)
			}
			if t.i%w < w-1 {
				add(t.i+1, t.d-1)
			}
		}
	}
	if g.tick%(4*Hz) == 0 {
		for _, b := range g.solids {
			if b.Owner != p.ID || b.Mod != "nerve" || b.Morph > 0 {
				continue
			}
			for _, u := range g.actors {
				if u.HP > 0 && u.spec.Speed > 0 && g.enemy(b, u) && u.ord.kind != "" && distance(pos(b), pos(u)) < 12 && g.slimy(p, pos(u)) && !g.canSee(p, u) {
					v := vec{math.Floor(u.X/4)*4 + 2, math.Floor(u.Y/4)*4 + 2}
					g.emit("alarm", "Движение на слизи", v, 0, 0, 1<<p.ID)
					break
				}
			}
		}
	}
}

type residue struct {
	origin *actor
	kind   string
	at     vec
	until  int
}

func (g *Game) fieldView(p *playerState) string {
	var sb strings.Builder
	for _, owner := range g.players {
		if owner.out && !g.standard || len(owner.slime) == 0 {
			continue
		}
		for i := 0; i < len(owner.slime); {
			if owner.slime[i] == 0 || owner.ID != p.ID && g.teamSight[p.Team][i] != 2 || p.memory[i] == '#' || p.memory[i] == '?' && g.teamSight[p.Team][i] != 2 {
				i++
				continue
			}
			a := i
			for i < len(owner.slime) && owner.slime[i] > 0 && (owner.ID == p.ID || g.teamSight[p.Team][i] == 2) && (p.memory[i] == '.' || g.teamSight[p.Team][i] == 2) {
				i++
			}
			if i == a {
				i++
				continue
			}
			sb.WriteString(strconv.Itoa(a) + "," + strconv.Itoa(i-a) + ";")
		}
	}
	for _, z := range g.zones {
		if g.teamSight[p.Team][g.world.cell(z.at)] == 2 {
			fmt.Fprintf(&sb, "%s,%.1f,%.1f;", z.kind, z.at.x, z.at.y)
		}
	}
	return sb.String()
}
func (g *Game) fallen(e *actor) {
	if e.Owner == 0 || e.Kind == "relay" || broodBody(e) {
		return
	}
	for _, b := range g.solids {
		if !g.standard && b.Mod == "stomach" && b.Morph == 0 && b.HP > 0 && e.spec.Speed > 0 && distance(pos(b), pos(e)) <= 4 {
			g.byPlayer[b.Owner].ore += 5
			break
		}
	}
	if !isBastion(g.byPlayer[e.Owner]) || e.Build < 1 {
		return
	}
	add := func(k string, v vec, t int) { g.zones = append(g.zones, residue{e, k, v, g.tick + t*Hz}) }
	switch e.Kind {
	case "hq":
		for i := 0; i < 3; i++ {
			add("larva", pos(e).add(vec{float64(i - 1), 0}), 4)
		}
	case "yard":
		for i, q := range e.queue {
			if i >= 3 {
				break
			}
			if spot := g.freeSpot(pos(e).add(vec{float64(i - 1), 0}), q.kind, e.ID, true); g.world.cell(spot) >= 0 {
				u := g.createAt(e.Owner, q.kind, spot, true)
				u.HP = max(1, u.MaxHP/3)
				u.spec.Damage /= 2
				u.expires = g.tick + 8*Hz
			}
		}
	case "depot":
		if g.standard {
			return
		}
		for _, v := range []vec{{-1, 0}, {1, 0}, {0, 1}} {
			q := pos(e).add(v)
			if g.world.cell(q) >= 0 && g.world.terrainFits(q, .1) {
				add("salt", q, 25)
			}
		}
	case "tower":
		add("puddle", pos(e), 5)
	case "node", "lab", "nurse":
		for _, u := range g.actors {
			if u.spec.Speed <= 0 || airborne(u) || u.HP <= 0 || distance(pos(e), pos(u)) > 4 {
				continue
			}
			if u.Owner == e.Owner {
				if e.Kind == "node" {
					u.HP = min(u.MaxHP, u.HP+24)
				}
				if e.Kind == "lab" {
					u.fury = g.tick + 6*Hz
				}
			} else if e.Kind == "nurse" && g.enemy(e, u) {
				u.slowUntil = g.tick + 4*Hz
			}
		}
	}
}
func (g *Game) stepZones() {
	for i := 0; i < len(g.zones); i++ {
		z := &g.zones[i]
		if g.tick >= z.until {
			continue
		}
		for _, u := range g.actors {
			if u.HP <= 0 || airborne(u) || u.spec.Speed <= 0 {
				continue
			}
			d := distance(z.at, pos(u))
			if z.kind == "salt" {
				if d < 1.1 && u.assemblyYard == 0 {
					g.byPlayer[u.Owner].ore += 6
					z.until = 0
					break
				}
				continue
			}
			if !g.enemy(z.origin, u) {
				continue
			}
			if z.kind == "larva" && d <= 5 {
				if d < 1 {
					z.until = 0
					g.resolveDamage(z.origin, u, 12)
				} else {
					v := z.at.add(pos(u).sub(z.at).unit().scale(.38))
					if g.world.terrainFits(v, .1) {
						z.at = v
					}
				}
				break
			}
			if z.kind == "puddle" && d < 2 && g.tick%Hz == 0 {
				g.resolveDamage(z.origin, u, 6)
			}
		}
	}
	keep := g.zones[:0]
	for _, z := range g.zones {
		if z.until > g.tick {
			keep = append(keep, z)
		}
	}
	g.zones = keep
}
func (g *Game) startSite(e *actor, workers int) int {
	f := g.byPlayer[e.Owner].Faction
	if f == "forge" || f == "" {
		return workers
	}
	if !e.started && workers > 0 {
		for _, u := range g.actors {
			if u.HP <= 0 || u.Owner != e.Owner || u.Kind != "worker" || u.ord.kind != "build" || u.ord.target != e.ID || distance(pos(u), pos(e)) > interactionRange(u, e)+.13 {
				continue
			}
			if f == "bastion" {
				if u.HP <= 16 {
					continue
				}
				u.HP -= 16
			}
			e.started = true
			break
		}
	}
	if !e.started {
		return 0
	}
	if workers > 0 {
		for _, u := range g.actors {
			if u.ord.kind == "build" && u.ord.target == e.ID {
				u.ord = order{}
				if len(u.nextOrders) == 0 {
					if o := g.nearestAutomaticOre(u); o != nil {
						u.ord = order{kind: "mine", target: o.ID}
					}
				}
			}
		}
	}
	return 1
}

package sim

import (
	"cmp"
	"fmt"
	"math"
	"slices"
)

const (
	spiderPair      = "spider_pair"
	broodInitial    = 2
	broodCapacity   = 3
	broodBirthTicks = 11 * Hz
	praCapacity     = 6
	praBirthTicks   = 95 // 9.5 seconds at the authoritative 10 Hz
)

var symbiosis = Technology{ID: "bastion_symbiosis", Faction: BastionFaction, Name: "Симбиоз",
	Desc: "Открывает Звено (Богомол и Скарабей) в Матке. Одна личинка на пару.", Building: "yard", Unlock: bastionPair, Cost: 110, Seconds: 20}
var spiderPairSpec = Spec{Name: "Пара Пауков", Desc: "Одна личинка выращивает двух Пауков одновременно.", Cost: 110, Seconds: 13, Pop: 2}

func (g *Game) broodRace(p *playerState) bool { return g.standard && isBastion(p) }

const (
	larvaKind   = "bastion_larva"
	cocoonKind  = "bastion_cocoon"
	orphanTicks = 15 * Hz
)

var larvaSpec = Spec{Name: "Личинка", Desc: "Невооружённый выводок Матки. Выберите для начала оплаченного выращивания.", HP: 24, Armor: 14, Radius: .20}
var cocoonSpec = Spec{Name: "Кокон", Desc: "Оплаченный растущий отряд. Может быть уничтожен; не считается зданием.", HP: 36, Armor: 16, Radius: .28}

func broodBody(e *actor) bool       { return e != nil && (e.Kind == larvaKind || e.Kind == cocoonKind) }
func structureTarget(e *actor) bool { return e.spec.Speed <= 0 && !broodBody(e) }

func (g *Game) startBastionBrood() {
	for _, p := range g.players {
		if g.broodRace(p) {
			if h := g.alive(p.hq); h != nil {
				for range broodInitial {
					g.spawnLarva(h)
				}
			}
		}
	}
}
func broodLimits(h *actor) (int, int) {
	if h.Mod == "mother" && h.Morph == 0 {
		return praCapacity, praBirthTicks
	}
	return broodCapacity, broodBirthTicks
}
func (g *Game) freeBroodCount(h *actor) int {
	n := 0
	if h != nil {
		for _, u := range g.broodChildren[h.ID] {
			if u.HP > 0 && u.Kind == larvaKind {
				n++
			}
		}
	}
	return n
}
func (g *Game) paidBroodCount(parent int) int {
	n := 0
	for _, u := range g.broodChildren[parent] {
		if u.HP > 0 && u.Kind == cocoonKind && u.broodProject.id > 0 {
			n++
		}
	}
	return n
}
func (g *Game) producerOrderCount(b *actor) int {
	if b == nil {
		return 0
	}
	if g.broodRace(g.byPlayer[b.Owner]) && b.Kind == "hq" {
		return g.paidBroodCount(b.ID)
	}
	return len(b.queue)
}
func (g *Game) broodJobs(h *actor) []training {
	var jobs []training
	for _, u := range g.broodChildren[h.ID] {
		if u.HP > 0 && u.Kind == cocoonKind && u.broodProject.id > 0 {
			jobs = append(jobs, u.broodProject)
		}
	}
	slices.SortFunc(jobs, func(a, b training) int { return cmp.Compare(a.id, b.id) })
	return jobs
}
func (g *Game) canGrowLarva(p *playerState, b *actor) bool {
	if b == nil || b.Kind != larvaKind || b.HP <= 0 || b.Owner != p.ID {
		return false
	}
	if h := g.alive(b.broodParent); h != nil {
		return h.Kind == "hq" && h.Build >= 1 && h.Morph == 0 && !h.Moving
	}
	return b.orphanUntil > g.tick
}
func (g *Game) spawnLarva(h *actor) *actor {
	// Reserve the eventual cocoon clearance at birth. Bodies are soft local
	// occupants, not walls; this search never moves another unit to make room.
	in := g.world.middle().sub(g.byPlayer[h.Owner].home).unit()
	side := vec{-in.y, in.x}
	for k := range 6 {
		r := h.spec.Radius + .55 + .45*float64(k)
		for j := range 20 {
			a := float64(j)*2*math.Pi/20 + float64(k)*.33
			q := pos(h).add(in.scale(r * math.Cos(a)).add(side.scale(r * math.Sin(a))))
			if !g.clearAt(q, cocoonSpec.Radius, 0, true) {
				continue
			}
			overlap := false
			for _, other := range g.actors {
				if other.Kind == larvaKind && other.HP > 0 && distance(pos(other), q) < 2*cocoonSpec.Radius {
					overlap = true
					break
				}
			}
			if overlap {
				continue
			}
			u := g.createAt(h.Owner, larvaKind, q, true)
			u.broodParent = h.ID
			if g.broodChildren == nil {
				g.broodChildren = make(map[int][]*actor)
			}
			g.broodChildren[h.ID] = append(g.broodChildren[h.ID], u)
			return u
		}
	}
	return nil
}

// Selection of a Matka and one of its visible larvae is a single set of
// bodies, never two authorities. All payments/slots are preflighted before
// any physical transformation. Orphans use the same live tech gates.
// A true live building includes a paid foundation, matching checkBases.
// A carrier or body is never in solids. A between-tick cancellation can
// kill the last foundation before checkBases flips p.out.
func (g *Game) liveBroodBuilding(owner int) bool {
	for _, e := range g.solids {
		if e.Owner == owner && e.HP > 0 && e.Kind != "relay" {
			return true
		}
	}
	return false
}
func (g *Game) enqueueBrood(p *playerState, selected []*actor, kind string, count int) error {
	if !g.liveBroodBuilding(p.ID) {
		return fmt.Errorf("Все здания потеряны")
	}
	if count == 0 {
		count = 1
	}
	if count != 1 && count != 3 {
		return fmt.Errorf("Можно выращивать одного или серию из трёх")
	}
	if !g.canTrain(p, "hq", kind) {
		if err := g.gateReason(p, "hq", kind); err != nil {
			return err
		}
		return fmt.Errorf("Этот вид ещё недоступен")
	}
	var free []*actor
	add := func(b *actor) {
		if !g.canGrowLarva(p, b) {
			return
		}
		for _, e := range free {
			if e == b {
				return
			}
		}
		free = append(free, b)
	}
	for _, b := range selected {
		if b.Kind == "hq" {
			for _, u := range g.broodChildren[b.ID] {
				add(u)
			}
		} else if b.Kind == larvaKind {
			add(b)
		}
	}
	if len(free) < count {
		return fmt.Errorf("Недостаточно местных личинок: нужно %d, доступно %d", count, len(free))
	}
	spec := g.spec(p, kind)
	if p.ore < spec.Cost*count {
		return fmt.Errorf("Не хватает соли: нужно %d", spec.Cost*count)
	}
	pop, cap := g.used(p.ID)
	if pop+spec.Pop*count > cap {
		return fmt.Errorf("Не хватает мест: нужно %d, свободно %d", spec.Pop*count, max(0, cap-pop))
	}
	p.ore -= spec.Cost * count
	p.spent += spec.Cost * count
	for range count {
		var next *actor
		load := 0
		for _, b := range free {
			if b.Kind != larvaKind {
				continue
			}
			n := g.paidBroodCount(b.broodParent)
			if next == nil || n < load || n == load && (b.broodParent < next.broodParent || b.broodParent == next.broodParent && b.ID < next.ID) {
				next, load = b, n
			}
		}
		damage := next.MaxHP - next.HP
		next.Kind, next.spec = cocoonKind, cocoonSpec
		next.MaxHP, next.HP = cocoonSpec.HP, max(1, cocoonSpec.HP-damage)
		if h := g.alive(next.broodParent); h != nil {
			next.rally = h.rally
		}
		next.orphanUntil = 0
		p.nextProductionID++
		next.broodProject = training{id: p.nextProductionID, kind: kind, cost: spec.Cost, ticks: max(1, int(spec.Seconds*Hz+.5))}
	}
	return nil
}

func (g *Game) stepBrood(h *actor) {
	if h.Morph > 0 {
		return
	}
	cap, birth := broodLimits(h)
	if g.freeBroodCount(h) >= cap {
		h.broodProgress = 0
		return
	}
	h.broodProgress = min(birth, h.broodProgress+1)
	if h.broodProgress >= birth && g.tick >= h.nextBroodTry {
		if g.spawnLarva(h) != nil {
			h.broodProgress = 0
			h.nextBroodTry = 0
		} else {
			h.nextBroodTry = g.tick + Hz
		}
	}
}

func (g *Game) stepBroodBody(b *actor) {
	if b.Kind == larvaKind {
		if b.orphanUntil > 0 && g.tick >= b.orphanUntil {
			b.HP = 0
			g.deaths = append(g.deaths, seenDeath{id: b.ID, audience: g.audienceAt(pos(b))})
			g.emit("loss", "Личинка погибла без Матки", pos(b), 0, 0, 1<<b.Owner)
		}
		return
	}
	q := &b.broodProject
	if q.id == 0 || g.byPlayer[b.Owner].out {
		return
	}
	q.done = min(q.ticks, q.done+1)
	if q.done < q.ticks || !g.liveBroodBuilding(b.Owner) || !g.hasReleaseCapacity(b.Owner, q.kind) {
		return
	}
	h := g.alive(b.broodParent)
	if h != nil {
		b.rally = h.rally
	}
	if g.releaseBrood(b, q.kind) {
		if h != nil {
			h.rally.released = b.rally.released
		}
		b.HP = 0
		b.broodProject = training{}
		g.deaths = append(g.deaths, seenDeath{id: b.ID, audience: g.audienceAt(pos(b))})
	}
}
func (g *Game) reconcileBrood() {
	// Called inside removeDead after building defeat checks. A surviving
	// paid cocoon remains independent. Newly orphaned free bodies get one
	// authoritative deadline, never extended by later ticks or morphs.
	for parent, list := range g.broodChildren {
		h := g.alive(parent)
		old := g.byID[parent]
		n := 0
		for _, b := range list {
			if b.HP <= 0 {
				continue
			}
			if h == nil {
				if b.Kind == larvaKind && b.orphanUntil == 0 {
					b.orphanUntil = g.tick + orphanTicks
				}
				if old != nil {
					b.rally = old.rally
				}
			}
			list[n] = b
			n++
		}
		clear(list[n:])
		if n == 0 {
			delete(g.broodChildren, parent)
		} else {
			g.broodChildren[parent] = list[:n]
		}
	}
}
func (g *Game) cancelPhysicalBrood(p *playerState, b *actor, target int) error {
	if !g.liveBroodBuilding(p.ID) {
		return fmt.Errorf("Все здания потеряны")
	}
	var c *actor
	if target > 0 {
		if b.Kind == cocoonKind && b.broodProject.id == target {
			c = b
		}
		if b.Kind == "hq" {
			for _, u := range g.broodChildren[b.ID] {
				if u.Kind == cocoonKind && u.broodProject.id == target && u.HP > 0 {
					c = u
					break
				}
			}
		}
	}
	if c == nil || c.HP <= 0 || c.Owner != p.ID || c.broodProject.id == 0 {
		return fmt.Errorf("Это выращивание уже завершено, отменено или утрачено")
	}
	p.refund(c.broodProject.cost)
	c.broodProject = training{}
	c.HP = 0
	return nil
}
func (g *Game) broodWorkerPending(owner int) bool {
	for _, list := range g.broodChildren {
		for _, e := range list {
			if e.HP > 0 && e.Owner == owner && e.Kind == cocoonKind && e.broodProject.kind == "worker" {
				return true
			}
		}
	}
	return false
}
func (g *Game) writeBroodView(p *playerState, e *actor, v *Entity) {
	if !g.broodRace(p) {
		return
	}
	if e.Kind == "hq" && e.Build >= 1 {
		cap, birth := broodLimits(e)
		v.Larvae, v.LarvaCapacity = g.freeBroodCount(e), cap
		v.LarvaProgress = wireProgress(min(1, float64(e.broodProgress)/float64(birth)))
		for _, q := range g.broodJobs(e) {
			v.Queue = append(v.Queue, q.kind)
			v.Orders = append(v.Orders, QueueOrder{ID: q.id, Kind: q.kind, Progress: wireProgress(float64(q.done) / float64(q.ticks))})
		}
		if len(v.Orders) > 0 {
			v.Action = "grow"
			v.Progress = v.Orders[0].Progress
		}
	} else if broodBody(e) {
		v.BroodParent = e.broodParent
		v.Rally = nil
		if e.Kind == larvaKind {
			v.Larvae, v.LarvaCapacity = 1, 1
			if e.orphanUntil > 0 {
				v.OrphanSec = max(0, (e.orphanUntil-g.tick+Hz-1)/Hz)
			}
			if g.canGrowLarva(p, e) {
				v.Produces = g.produces(p, "hq")
			}
		} else if q := e.broodProject; q.id > 0 {
			v.Action = "grow"
			v.BroodKind = q.kind
			v.BroodOrderID = q.id
			v.Progress = wireProgress(float64(q.done) / float64(q.ticks))
		}
	}
}
func (g *Game) releaseBrood(h *actor, kind string) bool {
	in := g.world.middle().sub(g.byPlayer[h.Owner].home).unit()
	if kind == bastionPair {
		return g.releaseBastionPair(h, in)
	}
	near := pos(h).add(in.scale(h.spec.Radius + .65))
	spawnKind := kind
	if kind == spiderPair {
		spawnKind = "scout"
	}
	x := g.freeSpotRelative(near, spawnKind, h.ID, true, in)
	if g.world.cell(x) < 0 {
		return false
	}
	positions := []vec{x}
	if kind == spiderPair {
		// Commit neither until both collision-free slots are reserved.
		r := g.spec(g.byPlayer[h.Owner], "scout").Radius
		found := false
		for _, ring := range []float64{.8, 1.1, 1.4, 1.65} {
			for i := range 16 {
				a := float64(i) * math.Pi / 8
				q := x.add(vec{math.Cos(a), math.Sin(a)}.scale(ring))
				if ring < 2*r || !g.clearAt(q, r, 0, true) || !g.world.clearRay(g.world.cell(x), g.world.cell(q)) {
					continue
				}
				positions = append(positions, q)
				found = true
				break
			}
			if found {
				break
			}
		}
		if !found {
			return false
		}
	}
	for _, q := range positions {
		u := g.createAt(h.Owner, spawnKind, q, true)
		g.byPlayer[h.Owner].made++
		g.initialProductionOrder(h, u)
		g.emit("ready", u.spec.Name+": готово", q, 0, u.ID, 1<<h.Owner)
	}
	return true
}

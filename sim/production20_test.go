package sim

import (
	"slices"
	"testing"
)

func newProductionFixture() (*Game, *playerState, *actor, *actor) {
	g := New(Config{Seed: 1942, Map: "ring", Mode: "ffa", Minutes: 20, Players: []Player{
		{ID: 1, Team: 1, Faction: "drift"}, {ID: 2, Team: 2, Faction: "forge"},
	}})
	p := g.byPlayer[1]
	in := g.world.middle().sub(p.home).unit()
	side := vec{-in.y, in.x}
	a := g.createAt(1, "yard", p.home.add(in.scale(4)).add(side.scale(3.0)), true)
	b := g.createAt(1, "yard", p.home.add(in.scale(4)).sub(side.scale(3.0)), true)
	p.ore = 1200
	g.reveal()
	return g, p, a, b
}

func approved(t *testing.T, g *Game, id int, c Command) {
	t.Helper()
	if err := g.Command(id, c); err != nil {
		t.Fatalf("%s (%s): %v", c.Op, c.Kind, err)
	}
}

func TestProduction20SharedQueueDeterministicConcurrentAndExactCancel(t *testing.T) {
	g, p, a, b := newProductionFixture()
	start := p.ore
	ids := []int{b.ID, a.ID, b.ID}
	for range 4 {
		approved(t, g, p.ID, Command{Op: "train", Kind: "guard", IDs: ids})
	}
	guard := g.spec(p, "guard")
	if len(a.queue) != 2 || len(b.queue) != 2 || p.ore != start-4*guard.Cost {
		t.Fatalf("unequal queues or wrong charge: %d %d %d", len(a.queue), len(b.queue), p.ore)
	}
	first := a
	if b.ID < a.ID {
		first = b
	}
	if first.queue[0].id != 1 {
		t.Fatal("tied first order followed input order rather than stable ID")
	}
	g.Step()
	if a.queue[0].done != 1 || b.queue[0].done != 1 {
		t.Fatal("the two producers did not work on the same tick")
	}
	before := p.ore
	q := first.queue[0]
	wrong := a
	if first == a {
		wrong = b
	}
	if err := g.Command(1, Command{Op: "cancel", IDs: []int{wrong.ID}, Target: q.id}); err == nil || p.ore != before {
		t.Fatal("stale handle cancelled someone else's queued order")
	}
	waiting := first.queue[1].id
	approved(t, g, 1, Command{Op: "cancel", IDs: []int{first.ID}, Target: q.id})
	if len(first.queue) != 1 || first.queue[0].id != waiting || p.ore != before+q.cost*3/4 {
		t.Fatal("did not preserve waiting item, or wrong partial refund")
	}
	before = p.ore
	approved(t, g, 1, Command{Op: "cancel", IDs: []int{first.ID}, Target: waiting})
	if len(first.queue) != 0 || p.ore != before+q.cost {
		t.Fatal("wrong waiting order removed")
	}
	if err := g.Command(1, Command{Op: "cancel", IDs: []int{first.ID}, Target: waiting}); err == nil {
		t.Fatal("replayed cancellation accepted")
	}
}

func TestProduction20WorkloadRatherThanListLength(t *testing.T) {
	g, p, a, b := newProductionFixture()
	approved(t, g, 1, Command{Op: "train", Kind: "heavy", IDs: []int{a.ID}})
	approved(t, g, 1, Command{Op: "train", Kind: "guard", IDs: []int{b.ID}})
	a.queue[0].done = a.queue[0].ticks - 2
	approved(t, g, 1, Command{Op: "train", Kind: "guard", IDs: []int{b.ID, a.ID}})
	if len(a.queue) != 2 || len(b.queue) != 1 {
		t.Fatal("wrong choice for nearly completed heavy and newly started guard")
	}
	before := p.ore
	used, _ := g.used(1)
	a.HP = 0
	g.removeDead()
	now, _ := g.used(1)
	if p.ore != before || used-now != g.spec(p, "heavy").Pop+g.spec(p, "guard").Pop {
		t.Fatal("destroyed producer granted refund or retained invisible population")
	}
	if err := g.Command(1, Command{Op: "cancel", IDs: []int{a.ID}, Target: a.queue[0].id}); err == nil {
		t.Fatal("cancel on destroyed producer succeeded")
	}
	approved(t, g, 1, Command{Op: "train", Kind: "guard", IDs: []int{b.ID}})
}

func TestProduction20SelectionAndShortageAreAtomic(t *testing.T) {
	g, p, a, b := newProductionFixture()
	remote := g.byPlayer[2].hq
	q := Command{Op: "train", Kind: "guard", IDs: []int{a.ID, b.ID}}
	p.ore = g.spec(p, "guard").Cost - 1
	before := p.ore
	if err := g.Command(1, q); err == nil || len(a.queue)+len(b.queue) != 0 || p.ore != before {
		t.Fatal("invalid budget was not atomic")
	}
	p.ore += 1000
	before = p.ore
	q.IDs = append(q.IDs, remote)
	if err := g.Command(1, q); err == nil || len(a.queue)+len(b.queue) != 0 || p.ore != before {
		t.Fatal("foreign ID accepted or deducted funds")
	}
	q.IDs = q.IDs[:2]
	b.Build = .5
	approved(t, g, 1, q)
	if len(a.queue) != 1 || len(b.queue) != 0 {
		t.Fatal("unfinished production consumed a request")
	}
	for i := 0; i < 10; i++ {
		g.createAt(1, "scout", g.world.middle(), true)
	}
	before = p.ore
	if err := g.Command(1, q); err == nil || len(a.queue) != 1 || p.ore != before {
		t.Fatal("population reservation was not atomic")
	}
}

func TestProduction20RallyVeinAndPrivateOrders(t *testing.T) {
	g, p, a, _ := newProductionFixture()
	h := g.alive(p.hq)
	var vein *actor
	for _, v := range g.solids {
		if v.Kind == "ore" && g.canSee(p, v) && (vein == nil || distance(pos(v), p.home) < distance(pos(vein), p.home)) {
			vein = v
		}
	}
	if vein == nil {
		t.Fatal("fixture has no visible ore")
	}
	at := pos(vein)
	approved(t, g, 1, Command{Op: "rally", IDs: []int{h.ID, a.ID}, X: at.x, Y: at.y, Target: vein.ID})
	for _, b := range []*actor{a, h} {
		if !b.rally.enabled || b.rally.vein != vein.ID {
			t.Fatal("group rally omitted a building")
		}
	}
	starter := map[int]bool{}
	for _, e := range g.actors {
		if e.Kind == "worker" && e.Owner == 1 {
			starter[e.ID] = true
			approved(t, g, 1, Command{Op: "hold", IDs: []int{e.ID}})
		}
	}
	approved(t, g, 1, Command{Op: "train", Kind: "worker", IDs: []int{h.ID, a.ID}})
	dir := g.world.middle().sub(p.home).unit()
	sniffer := g.createAt(2, "scout", p.home.add(dir.scale(2.3)), true)
	g.reveal()
	owner := g.View(1)
	guest := g.View(2)
	i := slices.IndexFunc(owner.Entities, func(e Entity) bool { return e.ID == h.ID })
	j := slices.IndexFunc(guest.Entities, func(e Entity) bool { return e.ID == h.ID })
	if i < 0 || j < 0 || owner.Entities[i].Rally == nil || owner.Entities[i].Rally.Target != vein.ID || len(owner.Entities[i].Orders) != 1 ||
		guest.Entities[j].Rally != nil || len(guest.Entities[j].Orders) != 0 || len(guest.Entities[j].Queue) != 0 {
		t.Fatal("orders or rally not scoped to the owner")
	}
	sniffer.HP = 0
	for range 390 {
		g.Step()
	}
	var worker *actor
	for _, e := range g.actors {
		if e.Kind == "worker" && e.Owner == 1 && !starter[e.ID] {
			worker = e
		}
	}
	if worker == nil || worker.ord.kind != "mine" || worker.ord.target != vein.ID || p.mined == 0 {
		t.Fatal("new worker never mined the chosen ore")
	}
	approved(t, g, 1, Command{Op: "rally", Kind: "clear", IDs: []int{h.ID, a.ID}})
	if a.rally.enabled || h.rally.enabled {
		t.Fatal("group rally did not clear")
	}
}

func TestProduction20QueuedMovementAndHold(t *testing.T) {
	g, _, _, _ := newProductionFixture()
	m := g.world.middle()
	var q vec
	for y := -6; y <= 6 && q == (vec{}); y++ {
		for x := -6; x <= 6; x++ {
			c := m.add(vec{float64(x), float64(y)})
			if g.clearAt(c, .80, 0, true) && g.clearAt(c.add(vec{1.5, 0}), .80, 0, true) && g.clearAt(c.add(vec{0, 1.5}), .80, 0, true) {
				q = c
				break
			}
		}
	}
	if q == (vec{}) {
		t.Fatal("fixture: no open triangle")
	}
	w := g.createAt(1, "scout", q, true)
	g.reveal()
	one := q.add(vec{1.5, 0})
	two := q.add(vec{0, 1.5})
	approved(t, g, 1, Command{Op: "move", IDs: []int{w.ID}, X: one.x, Y: one.y})
	approved(t, g, 1, Command{Op: "move", Append: true, IDs: []int{w.ID}, X: two.x, Y: two.y})
	approved(t, g, 1, Command{Op: "hold", Append: true, IDs: []int{w.ID}})
	if w.ord.goal != one || len(w.nextOrders) != 2 || w.nextOrders[0].goal != two {
		t.Fatal("queuing changed the active way point")
	}
	if err := g.Command(1, Command{Op: "move", Append: true, IDs: []int{w.ID}, X: one.x, Y: one.y}); err == nil {
		t.Fatal("hold would swallow later appended command")
	}
	visited := false
	for range 140 {
		g.Step()
		if distance(pos(w), one) < .5 {
			visited = true
		}
	}
	if !visited || w.ord.kind != "hold" || len(w.nextOrders) != 0 || distance(pos(w), two) > .5 {
		t.Fatalf("waypoints not executed in order: %v %v %v", visited, w.ord.kind, pos(w))
	}
	origin := pos(w)
	for range 15 {
		g.Step()
	}
	if origin != pos(w) {
		t.Fatal("hold still drifted")
	}
	approved(t, g, 1, Command{Op: "move", Append: true, IDs: []int{w.ID}, X: one.x, Y: one.y})
	if w.ord.kind != "move" || len(w.nextOrders) != 0 {
		t.Fatal("a completed hold swallowed a new route")
	}
}

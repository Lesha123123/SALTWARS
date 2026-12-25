package sim

import (
	"math"
	"reflect"
	"testing"
)

func stage2Fixture(n, owner int) (*Game, *playerState, *actor) {
	g := New(liveBoard("dams", n))
	p := g.byPlayer[owner]
	// Isolated fixture: no competing income. Tests explicitly report this
	// and a separate actual HTTP round covers real paid production.
	for _, e := range g.actors {
		if e.Kind == "worker" {
			setOrder(e, "", vec{}, 0)
		}
	}
	p.ore = 1000
	g.reveal()
	return g, p, firstActor(g, owner, "worker")
}
func fieldSite(t *testing.T, g *Game, p *playerState, kind string, avoid ...vec) vec {
	t.Helper()
	r := g.spec(p, kind).Radius + .18
	for dy := -8; dy <= 8; dy++ {
		for dx := -8; dx <= 8; dx++ {
			// Fixed starts are already at cell centres. Match the same snapping
			// performed by the public build command, not integer cell corners.
			q := g.world.center(g.world.cell(p.home.add(vec{float64(dx), float64(dy)})))
			if !g.siteInSight(p, q, r) || !g.clearAt(q, r, 0, true) || g.openKnownApproaches(p, q, r-.18) < 2 || g.standard && (g.staticFootprintConflict(p, q, r, false, 0) || g.ownPlanConflict(p.ID, 0, q, r)) {
				continue
			}
			good := true
			for _, at := range avoid {
				if distance(q, at) < 4 {
					good = false
					break
				}
			}
			if good {
				return q
			}
		}
	}
	t.Fatal("no legal test site")
	return vec{}
}
func fieldCmd(t *testing.T, g *Game, id int, c Command) {
	t.Helper()
	if err := g.Command(id, c); err != nil {
		t.Fatalf("%+v: %v", c, err)
	}
}
func fieldBuild(k string, at vec, appendOrder bool, ids ...int) Command {
	return Command{Op: "build", Kind: k, X: at.x, Y: at.y, Append: appendOrder, IDs: ids}
}
func fieldMove(q vec, appendOrder bool, id int) Command {
	return Command{Op: "move", X: q.x, Y: q.y, Append: appendOrder, IDs: []int{id}}
}
func fieldAdvance(g *Game, n int, done func() bool) bool {
	for i := 0; i < n; i++ {
		if done() {
			return true
		}
		g.Step()
	}
	return done()
}
func findOwnedSite(g *Game, owner int, kind string, q vec) *actor {
	for _, e := range g.solids {
		if e.Owner == owner && e.Kind == kind && e.HP > 0 && pos(e) == q {
			return e
		}
	}
	return nil
}
func TestStage2GroupReservation(t *testing.T) {
	g, p, u := stage2Fixture(2, 1)
	var v *actor
	for _, e := range g.actors {
		if e.Owner == p.ID && e.Kind == "worker" && e != u {
			v = e
			break
		}
	}
	site := fieldSite(t, g, p, "depot")
	initial := p.ore
	cost := g.spec(p, "depot").Cost
	cmd := fieldBuild("depot", site, false, u.ID, v.ID)
	fieldCmd(t, g, p.ID, cmd)
	if len(g.buildPlans) != 1 || p.ore != initial-cost || findOwnedSite(g, p.ID, "depot", site) != nil {
		t.Fatal("not one paid nonphysical group")
	}
	fieldCmd(t, g, p.ID, cmd)
	if p.ore != initial-cost || len(g.buildPlans) != 1 {
		t.Fatal("duplicate debit")
	}
	fieldCmd(t, g, p.ID, Command{Op: "stop", IDs: []int{u.ID}})
	if p.ore != initial-cost || len(g.buildPlans) != 1 {
		t.Fatal("released group too early")
	}
	v.HP = 0
	g.removeDead()
	if p.ore != initial || len(g.buildPlans) != 0 {
		t.Fatal("last dying builder did not release once")
	}
	t.Logf("one group %d salt, duplicate none, 1nd stop retained, last member death 100%% refund", cost)
}
func TestStage2MixedFive(t *testing.T) {
	g, p, u := stage2Fixture(2, 1)
	a := fieldSite(t, g, p, "depot")
	b := fieldSite(t, g, p, "depot", a)
	first := pos(u).add(vec{0, 1.2})
	second := pos(u).add(vec{0, 2.4})
	end := pos(u)
	fieldCmd(t, g, p.ID, fieldMove(first, false, u.ID))
	fieldCmd(t, g, p.ID, fieldMove(second, true, u.ID))
	fieldCmd(t, g, p.ID, fieldBuild("depot", a, true, u.ID))
	fieldCmd(t, g, p.ID, fieldBuild("depot", b, true, u.ID))
	fieldCmd(t, g, p.ID, fieldMove(end, true, u.ID))
	if len(u.nextOrders) != 4 || p.ore != 1000-2*g.spec(p, "depot").Cost || findOwnedSite(g, p.ID, "depot", a) != nil || findOwnedSite(g, p.ID, "depot", b) != nil {
		t.Fatal("wrong five-command reservation")
	}
	if !fieldAdvance(g, 1200, func() bool { return u.ord.kind == "" && len(u.nextOrders) == 0 }) {
		t.Fatalf("route stalled %s %v", u.ord.kind, u.nextOrders)
	}
	aSite, bSite := findOwnedSite(g, p.ID, "depot", a), findOwnedSite(g, p.ID, "depot", b)
	if aSite == nil || bSite == nil || aSite.Build != 1 || bSite.Build != 1 || distance(pos(u), end) > .3 {
		t.Fatalf("five steps incomplete: a=%v b=%v last=%v expected=%v", aSite, bSite, pos(u), end)
	}
}
func TestStage2MartenProtection(t *testing.T) {
	g, p, u := stage2Fixture(2, 1)
	a := fieldSite(t, g, p, "depot")
	b := fieldSite(t, g, p, "depot", a)
	fieldCmd(t, g, p.ID, fieldBuild("depot", a, false, u.ID))
	if !fieldAdvance(g, 300, func() bool { return g.martenWorking(u) }) {
		t.Fatal("no started Marten foundation")
	}
	first := g.alive(u.ord.target)
	if first == nil {
		t.Fatal("foundation lost")
	}
	paid := p.ore
	// Synthetic displacement outside the interaction ring after real start.
	// The existing building must still own this worker's active order.
	old := pos(u)
	u.X, u.Y = old.x+4, old.y
	if distance(pos(u), pos(first)) <= interactionRange(u, first)+.13 {
		u.X = old.x - 4
	}
	if !g.martenWorking(u) {
		t.Fatal("started work protection lost outside range")
	}
	fieldCmd(t, g, p.ID, fieldBuild("depot", b, false, u.ID))
	u.X, u.Y = old.x, old.y
	fieldCmd(t, g, p.ID, fieldMove(pos(u).add(vec{0, 2}), false, u.ID))
	if u.ord.target != first.ID || len(u.nextOrders) != 2 || u.nextOrders[0].op != "build-plan" || u.nextOrders[1].op != "move" || p.ore != paid-g.spec(p, "depot").Cost {
		t.Fatal("normal command replaced build")
	}
	for i := 2; i < 10; i++ {
		fieldCmd(t, g, p.ID, fieldMove(pos(u).add(vec{0, float64(i%2 + 1)}), false, u.ID))
	}
	before := p.ore
	if g.Command(p.ID, fieldBuild("yard", fieldSite(t, g, p, "yard", a, b), false, u.ID)) == nil || len(u.nextOrders) != 10 || p.ore != before {
		t.Fatal("11th tail not atomic")
	}
	fieldCmd(t, g, p.ID, Command{Op: "stop", IDs: []int{u.ID}})
	if u.ord.target != first.ID || len(u.nextOrders) != 0 || p.ore != paid {
		t.Fatal("Stop lost build or refund")
	}
	if !fieldAdvance(g, 300, func() bool { return first.Build >= 1 }) {
		t.Fatal("first building not completed")
	}
}
func TestStage2OstovConsumeCancel(t *testing.T) {
	g, p, u := stage2Fixture(4, 4)
	site := fieldSite(t, g, p, "depot")
	if g.spec(p, "depot").Cost != 30 {
		t.Fatal("wrong discounted depot", g.spec(p, "depot").Cost)
	}
	oldCount := 0
	for _, e := range g.actors {
		if e.Owner == p.ID && e.Kind == "worker" {
			oldCount++
		}
	}
	fieldCmd(t, g, p.ID, fieldBuild("depot", site, false, u.ID))
	if g.alive(u.ID) == nil || p.ore != 970 || findOwnedSite(g, p.ID, "depot", site) != nil {
		t.Fatal("worker consumed before foundation")
	}
	if g.Command(p.ID, fieldMove(pos(u).add(vec{0, 1}), true, u.ID)) == nil {
		t.Fatal("Ostov terminal build accepted tail")
	}
	if !fieldAdvance(g, 300, func() bool { return findOwnedSite(g, p.ID, "depot", site) != nil }) {
		t.Fatal("foundation absent")
	}
	b := findOwnedSite(g, p.ID, "depot", site)
	if g.alive(u.ID) != nil || !b.consumedBuilder || b.Build >= 1 {
		t.Fatal("worker not consumed exactly at arrival")
	}
	// Crowded neighborhood outside the physical solid foundation.
	for k := 0; k < 12; k++ {
		angle := float64(k) * math.Pi / 6
		radius := b.spec.Radius + g.actorSpec(p, "scout").Radius + .02
		at := site.add(vec{math.Cos(angle), math.Sin(angle)}.scale(radius))
		if g.clearAt(at, g.actorSpec(p, "scout").Radius, 0, true) {
			g.createAt(p.ID, "scout", at, true)
		}
	}
	fieldCmd(t, g, p.ID, Command{Op: "cancel", IDs: []int{b.ID}})
	if p.ore != 991 {
		t.Fatalf("cancel paid cost: want991 got%d", p.ore)
	}
	count, weak := 0, 0
	for _, e := range g.actors {
		if e.Owner == p.ID && e.Kind == "worker" && e.HP > 0 {
			count++
			if e.HP < e.MaxHP/2 {
				weak++
				if pos(e) != site || !g.clearAt(pos(e), e.spec.Radius, e.ID, true) {
					t.Fatal("restored worker overlaps crowd or terrain")
				}
			}
		}
	}
	if count != oldCount || weak != 1 {
		t.Fatal("not exactly one weakened worker restored", count, weak)
	}
	if g.Command(p.ID, Command{Op: "cancel", IDs: []int{b.ID}}) == nil || p.ore != 991 {
		t.Fatal("repeat cancel refunded")
	}
}
func TestStage2TwoFailuresRefundTail(t *testing.T) {
	g, p, u := stage2Fixture(2, 1)
	a := fieldSite(t, g, p, "depot")
	b := fieldSite(t, g, p, "depot", a)
	c := fieldSite(t, g, p, "depot", a, b)
	fieldCmd(t, g, p.ID, fieldMove(pos(u).add(vec{0, 1}), false, u.ID))
	for _, q := range []vec{a, b, c} {
		fieldCmd(t, g, p.ID, fieldBuild("depot", q, true, u.ID))
	}
	g.createAt(2, "depot", a, true)
	g.createAt(2, "depot", b, true)
	g.reveal()
	if !fieldAdvance(g, 700, func() bool { return len(g.buildPlans) == 0 && len(u.nextOrders) == 0 && u.fieldFailures >= 2 }) {
		t.Fatal("two failures did not settle", u.ord.kind, u.fieldFailures, len(g.buildPlans), p.ore)
	}
	if p.ore != 1000 || findOwnedSite(g, p.ID, "depot", c) != nil {
		t.Fatal("tail not refunded")
	}
}
func TestStage2OneLoadOwnOnly(t *testing.T) {
	g, p, u := stage2Fixture(4, 1)
	ore := g.nearestOre(u, true)
	hq := g.alive(p.hq)
	if ore == nil {
		t.Fatal("no starting ore")
	}
	depot := g.createAt(p.ID, "depot", fieldSite(t, g, p, "depot"), true)
	ally := g.byPlayer[3]
	allyHQ := g.alive(ally.hq)
	fieldCmd(t, g, p.ID, Command{Op: "mine", IDs: []int{u.ID}, Target: ore.ID, Append: true})
	fieldCmd(t, g, p.ID, Command{Op: "deliver", IDs: []int{u.ID}, Target: hq.ID, Append: true})
	if !fieldAdvance(g, 200, func() bool { return u.cargo > 0 }) {
		t.Fatal("one-shot not mined")
	}
	amount := u.cargo
	if p.ore != 1000 || amount > workerLoad {
		t.Fatal("pickup credited before delivery")
	}
	for _, bad := range []*actor{depot, allyHQ} {
		if g.Command(p.ID, Command{Op: "deliver", IDs: []int{u.ID}, Target: bad.ID}) == nil {
			t.Fatal("non-own-HQ accepted")
		}
		g.creditCargo(u, p, bad.ID)
		if u.cargo != amount || p.ore != 1000 {
			t.Fatal("non-own-HQ credit")
		}
	}
	if g.nearestDrop(u).Kind != "hq" {
		t.Fatal("auto drop selects warehouse")
	}
	if !fieldAdvance(g, 200, func() bool { return u.cargo == 0 && p.ore == 1000+amount }) {
		t.Fatal("explicit delivery not completed")
	}
	for range 20 {
		g.Step()
	}
	if p.ore != 1000+amount || u.cargo != 0 {
		t.Fatal("one shot repeated")
	}
}
func TestStage2FogCounterfactual(t *testing.T) {
	var frames [2]State
	for i := 0; i < 2; i++ {
		g, p, u := stage2Fixture(2, 1)
		q := g.world.middle().add(vec{0, -32})
		q = g.world.center(g.world.cell(q))
		// Use previously scouted static ground away from the home formation.
		if !g.world.terrainFits(q, 2) {
			q = p.home.add(vec{0, 18})
			q = g.world.center(g.world.cell(q))
		}
		if !g.world.terrainFits(q, 2) || g.teamSight[p.Team][g.world.cell(q)] == 2 {
			t.Fatal("fixture not concealed free ground", q)
		}
		for y := int(q.y) - 2; y <= int(q.y)+2; y++ {
			for x := int(q.x) - 2; x <= int(q.x)+2; x++ {
				j := g.world.idx(x, y)
				p.memory[j] = g.world.terrain[j]
			}
		}
		if i == 1 {
			g.createAt(2, "depot", q, true)
			g.reveal()
		}
		if g.teamSight[p.Team][g.world.cell(q)] == 2 {
			t.Fatal("unexpected visibility")
		}
		fieldCmd(t, g, p.ID, fieldBuild("depot", q, false, u.ID))
		frames[i] = g.View(p.ID)
	}
	if !reflect.DeepEqual(frames[0], frames[1]) {
		t.Fatal("concealed occupancy changed plan or private view")
	}
}

func TestStage2FreeAndBusyFootprint(t *testing.T) {
	for _, busy := range []bool{false, true} {
		g, p, u := stage2Fixture(2, 1)
		q := fieldSite(t, g, p, "depot")
		e := g.createAt(p.ID, "scout", q, true)
		if busy {
			setOrder(e, "hold", q, 0)
		}
		g.reveal()
		initial := p.ore
		err := g.Command(p.ID, fieldBuild("depot", q, false, u.ID))
		if busy {
			if err == nil || p.ore != initial || pos(e) != q {
				t.Fatal("busy occupant moved or charged")
			}
			continue
		}
		if err != nil || pos(e) != q {
			t.Fatalf("free occupant moved before builder arrival %v", err)
		}
		if !fieldAdvance(g, 300, func() bool { return findOwnedSite(g, p.ID, "depot", q) != nil }) {
			t.Fatalf("free occupant never cleared site: worker %+v scout %+v", u.ord, e.ord)
		}
		if distance(pos(e), q) < g.spec(p, "depot").Radius+.18+e.spec.Radius {
			t.Fatal("foundation overlapped free ally")
		}
		t.Log("free occupant left physically only after arrival; busy occupant unchanged/rejected without debit")
	}
}

func TestStage2RememberedOccupancy(t *testing.T) {
	g, p, u := stage2Fixture(2, 1)
	q := g.world.center(g.world.cell(p.home.add(vec{0, 18})))
	if !g.world.terrainFits(q, 2) {
		t.Skip("concealed site not available in fixture")
	}
	home := pos(u)
	enemy := g.createAt(2, "depot", q, true)
	u.X, u.Y = q.x-3, q.y
	g.reveal()
	if !g.canSee(p, enemy) {
		t.Fatal("fixture not visible")
	}
	u.X, u.Y = home.x, home.y
	g.reveal()
	memory := g.hiddenKnownBlocks(p)
	if len(memory) == 0 {
		t.Fatal("observed building not retained")
	}
	enemy.HP = 0
	g.removeDead()
	g.reveal()
	if !reflect.DeepEqual(memory, g.hiddenKnownBlocks(p)) {
		t.Fatal("hidden demolition changed known geometry")
	}
	initial := p.ore
	if g.Command(p.ID, fieldBuild("depot", q, false, u.ID)) == nil || p.ore != initial {
		t.Fatal("stale known occupancy accepted or charged")
	}
	u.X, u.Y = q.x-3, q.y
	g.reveal()
	if len(g.hiddenKnownBlocks(p)) != 0 {
		t.Fatal("visibly gone geometry not cleared")
	}
	fieldCmd(t, g, p.ID, fieldBuild("depot", q, false, u.ID))
}

func TestStage2SealedKnownApproachReleasesTail(t *testing.T) {
	g, p, u := stage2Fixture(2, 1)
	q := fieldSite(t, g, p, "depot")
	var avoid []vec
	avoid = append(avoid, q)
	for k := 0; k < 12; k++ {
		a := float64(k) * math.Pi / 6
		avoid = append(avoid, q.add(vec{math.Cos(a), math.Sin(a)}.scale(1.7)))
	}
	next := fieldSite(t, g, p, "depot", avoid...)
	initial := p.ore
	cost := g.spec(p, "depot").Cost
	fieldCmd(t, g, p.ID, fieldBuild("depot", q, false, u.ID))
	fieldCmd(t, g, p.ID, fieldBuild("depot", next, true, u.ID))
	// After paying, physically seal the visible stand ring. Each obstacle
	// is an actual static actor, not altered terrain/path data.
	for k := 0; k < 12; k++ {
		a := float64(k) * math.Pi / 6
		at := q.add(vec{math.Cos(a), math.Sin(a)}.scale(1.7))
		g.createAt(p.ID, "tower", at, true)
	}
	g.reveal()
	if !fieldAdvance(g, 500, func() bool { return findOwnedSite(g, p.ID, "depot", next) != nil }) {
		t.Fatalf("sealed approach swallowed following order: active %+v salt %d", u.ord, p.ore)
	}
	if findOwnedSite(g, p.ID, "depot", q) != nil || p.ore != initial-cost {
		t.Fatalf("sealed site not refunded exactly once: got %d want %d", p.ore, initial-cost)
	}
}

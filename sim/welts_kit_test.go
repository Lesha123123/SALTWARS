package sim

import (
	"reflect"
	"testing"
)

func weltsFixture(t *testing.T) (*Game, *playerState, *actor, vec) {
	t.Helper()
	g, q := stage3Scene(t)
	p := g.byPlayer[2]
	q = g.world.center(g.world.cell(q))
	w := firstActor(g, p.ID, "worker")
	w.X, w.Y = q.x-5, q.y
	g.grid.dirty = true
	stage3Refresh(g)
	p.ore = 2000
	return g, p, w, q
}
func kitPlan(t *testing.T, g *Game, w *actor) *buildPlan {
	t.Helper()
	b := g.buildPlans[w.ord.target]
	if w.ord.kind != "build-plan" || b == nil {
		t.Fatalf("missing active paid plan %+v", w.ord)
	}
	return b
}
func kitPlace(t *testing.T, g *Game, p *playerState, w *actor, k string, q vec, appendOrder bool) {
	t.Helper()
	fieldCmd(t, g, p.ID, fieldBuild(k, q, appendOrder, w.ID))
}
func kitAdvance(t *testing.T, g *Game, why string, condition func() bool) {
	t.Helper()
	if !fieldAdvance(g, 260, condition) {
		t.Fatal(why)
	}
}
func TestWeltsKitPaidRouteQueueAndAutonomy(t *testing.T) {
	g, p, w, q := weltsFixture(t)
	source := g.createAt(p.ID, "hq", q.add(vec{0, 0}), true)
	far := g.createAt(p.ID, "hq", q.add(vec{6, -6}), true)
	g.createAt(4, "hq", q.add(vec{-8, 2}), true) // ally is not a source
	g.createAt(1, "hq", q.add(vec{-5, -4}), true)
	stage3Refresh(g)
	first, second := q.add(vec{-4, 5}), q.add(vec{5, 4})
	kitPlace(t, g, p, w, "hq", first, false)
	b := kitPlan(t, g, w)
	kitPlace(t, g, p, w, "yard", second, true)
	kitPlace(t, g, p, w, "yard", second, true)
	if p.spent != 430 || p.ore != 1570 || b.cost != 320 || b.kit.loaded || len(w.nextOrders) != 1 || findOwnedSite(g, p.ID, "hq", first) != nil {
		t.Fatal("prepaid plans or duplicate queue")
	}
	own := broodView(g, p.ID, w.ID)
	if own.Action != "kit-pickup" || own.DX != wirePos(source.X) || own.DY != wirePos(source.Y) || own.Plan == nil || own.Plan.X != first.x || own.Plan.Y != first.y {
		t.Fatal("pickup route is not real own source with target ghost", own)
	}
	if enemy := broodView(g, 1, w.ID); enemy.ID == 0 || enemy.Action != "" || enemy.Plan != nil || enemy.DX != 0 || enemy.DY != 0 || len(enemy.NextOrders) != 0 {
		t.Fatal("foreign private plan")
	}
	initial := pos(w)
	kitAdvance(t, g, "never collected the first kit", func() bool { return b.kit.loaded })
	if b.kit.source != source.ID || distance(pos(w), pos(source)) > interactionRange(w, source)+.001 || pos(w) == initial || findOwnedSite(g, p.ID, "hq", first) != nil {
		t.Fatal("virtual pickup or wrong own source", b.kit, pos(w))
	}
	if own = broodView(g, p.ID, w.ID); own.Action != "kit-deliver" || own.Plan == nil || own.DX != first.x || own.DY != first.y {
		t.Fatal("loaded delivery not visible", own)
	}
	// Destroy the origin after physical loading. The kit is still carried.
	source.HP = 0
	g.removeDead()
	kitAdvance(t, g, "loaded kit should survive source destruction", func() bool { return findOwnedSite(g, p.ID, "hq", first) != nil })
	h := findOwnedSite(g, p.ID, "hq", first)
	if h.paidBuildCost != 320 || h.Build >= 1 || g.alive(w.ID) == nil || w.ord.kind != "idle" && w.ord.kind != "" {
		t.Fatal("not autonomous paid foundation", h.Build, w.ord)
	}
	kitAdvance(t, g, "second paid plan not started after unloading", func() bool { return w.ord.kind == "build-plan" })
	c := kitPlan(t, g, w)
	if c.kind != "yard" || c.kit.loaded {
		t.Fatal("kit reused across Shift jobs")
	}
	kitAdvance(t, g, "second kit not loaded", func() bool { return c.kit.loaded })
	if c.kit.source != far.ID || h.Build >= 1 {
		t.Fatal("second kit source not ready or first failed to build independently", c.kit, h.Build)
	}
	kitAdvance(t, g, "second paid foundation not installed", func() bool { return findOwnedSite(g, p.ID, "yard", second) != nil })
	y := findOwnedSite(g, p.ID, "yard", second)
	if y.paidBuildCost != 110 || y.Build >= 1 || p.spent != 430 {
		t.Fatal("second price or progress")
	}
	before := h.Build
	g.stepBuild(h)
	if h.Build <= before {
		t.Fatal("first autonomous progress stops when worker leaves")
	}
	before = y.Build
	g.stepBuild(y)
	if y.Build <= before {
		t.Fatal("second autonomous progress stops")
	}
	t.Log("One courier: actual source pickup -> site; Shift second obtains a new physical kit from surviving ready Brain; source death after pickup safe, two paid foundations debit430 once and both autonomous")
}

func TestWeltsKitGroupCarrierDeathAndCancel(t *testing.T) {
	g, p, w, q := weltsFixture(t)
	source := g.createAt(p.ID, "hq", q, true)
	destination := q.add(vec{-4, 5})
	helper := g.createAt(p.ID, "worker", q.add(vec{-5, 1}), true)
	enemy := g.createAt(1, "scout", q.add(vec{-5, -3}), true)
	stage3Refresh(g)
	order := fieldBuild("yard", destination, false, w.ID, helper.ID)
	fieldCmd(t, g, p.ID, order)
	b := kitPlan(t, g, w)
	kitAdvance(t, g, "group carrier never got kit", func() bool { return b.kit.loaded })
	if b.kit.courier != w.ID || b.kit.source != source.ID || p.spent != 110 {
		t.Fatal("group duplicate kit or charge", b.kit, p.spent)
	}
	if v := broodView(g, p.ID, helper.ID); v.Action != "kit-wait" {
		t.Fatal("helper does not wait", v)
	}
	before := p.ore
	g.resolveDamage(enemy, w, w.HP+1)
	g.removeDead()
	if g.alive(w.ID) != nil || p.ore != before || p.refunded != 0 || b.kit.courier != 0 || b.kit.loaded {
		t.Fatal("shared paid plan refunded on first death")
	}
	g.stepBuildPlan(helper)
	if b.kit.courier != helper.ID || b.kit.loaded {
		t.Fatal("new carrier inherited unavailable kit", b.kit)
	}
	kitAdvance(t, g, "replacement courier did not collect", func() bool { return b.kit.loaded })
	if b.kit.courier != helper.ID || b.kit.source != source.ID {
		t.Fatal("replacement carrier not legitimate")
	}
	g.resolveDamage(enemy, helper, helper.HP+1)
	g.removeDead()
	if p.ore != before+110 || p.refunded != 110 || p.spent != 110 || g.buildPlans[b.id] != nil || findOwnedSite(g, p.ID, "yard", destination) != nil {
		t.Fatal("last carrier death should release whole payment once")
	}
	t.Log("Group paid110 once; first carrier killed, helper must re-collect; last death returns110 once, no foundation or leaked kit")
}

func TestWeltsKitRebindEmergencySmallAndClassic(t *testing.T) {
	g, p, w, q := weltsFixture(t)
	a := g.createAt(p.ID, "hq", q, true)
	b := g.createAt(p.ID, "hq", q.add(vec{6, -2}), true)
	stage3Refresh(g)
	site := q.add(vec{-4, 5})
	kitPlace(t, g, p, w, "yard", site, false)
	plan := kitPlan(t, g, w)
	g.stepBuildPlan(w)
	if plan.kit.source != a.ID || plan.kit.loaded {
		t.Fatal("initial pickup source", plan.kit)
	}
	a.HP = 0
	g.removeDead()
	g.stepBuildPlan(w)
	if plan.kit.source != b.ID || plan.kit.loaded || p.spent != 110 {
		t.Fatal("source loss not rebound", plan.kit)
	}
	// Stop during collection; repeat stop has no duplicate refund.
	before := p.ore
	fieldCmd(t, g, p.ID, Command{Op: "stop", IDs: []int{w.ID}})
	fieldCmd(t, g, p.ID, Command{Op: "stop", IDs: []int{w.ID}})
	if p.ore != before+110 || p.refunded != 110 {
		t.Fatal("Stop payment")
	}
	for _, e := range g.solids {
		if e.Owner == p.ID && e.Kind == "hq" {
			e.HP = 0
		}
	}
	// Preserve a real ready Assembler, but no Brain.
	yard := g.createAt(p.ID, "yard", q.add(vec{0, -1}), true)
	g.removeDead()
	stage3Refresh(g)
	kitPlace(t, g, p, w, "hq", site, false)
	plan = kitPlan(t, g, w)
	g.stepBuildPlan(w)
	if plan.kit.source != yard.ID || plan.kit.loaded {
		t.Fatal("emergency Brain not supplied by Assembler", plan.kit)
	}
	fieldCmd(t, g, p.ID, Command{Op: "stop", IDs: []int{w.ID}})
	yard.HP = 0
	// Keep another true building so the player remains alive.
	g.createAt(p.ID, "depot", q.add(vec{2, -4}), true)
	g.removeDead()
	stage3Refresh(g)
	// No Brain or Assembler: only Brain can be built directly.
	before = p.ore
	if g.Command(p.ID, fieldBuild("yard", site, false, w.ID)) == nil || p.ore != before {
		t.Fatal("direct Assembler without Brain must reject before debit")
	}
	// A future Shift order is legal to reserve. If there is still no ready
	// Brain when it reaches the head, it fails with the normal full refund.
	kitPlace(t, g, p, w, "yard", site, true)
	if p.ore != before-110 {
		t.Fatal("future paid reservation missing")
	}
	g.stepBuildPlan(w)
	g.sweepBuildPlans()
	if p.ore != before || findOwnedSite(g, p.ID, "yard", site) != nil {
		t.Fatal("queued Assembler without Brain")
	}
	kitPlace(t, g, p, w, "hq", site, false)
	plan = kitPlan(t, g, w)
	g.stepBuildPlan(w)
	if !plan.kit.emergency || plan.kit.loaded || plan.kit.source != 0 {
		t.Fatal("emergency order must be a direct build, not a loaded kit")
	}
	if v := broodView(g, p.ID, w.ID); v.Action != "build-plan" || v.Plan == nil || v.DX != site.x || v.DY != site.y {
		t.Fatal("emergency route must not display a physical kit", v)
	}
	// A newly ready source before physical placement cancels only the
	// bypass, not the paid order. It must not be possible to carry a
	// fictitious kit into the site while a legitimate source exists.
	newSource := g.createAt(p.ID, "yard", q.add(vec{5, -3}), true)
	stage3Refresh(g)
	g.stepBuildPlan(w)
	if plan.kit.emergency || plan.kit.loaded || plan.kit.source != newSource.ID || plan.foundation != 0 {
		t.Fatal("direct bypass persisted after a source became ready", plan.kit)
	}
	newSource.HP = 0
	g.removeDead()
	g.stepBuildPlan(w)
	if !plan.kit.emergency || plan.kit.loaded {
		t.Fatal("no-source emergency recovery did not restore direct mode")
	}
	kitAdvance(t, g, "paid direct emergency Brain did not place", func() bool { return findOwnedSite(g, p.ID, "hq", site) != nil })
	h := findOwnedSite(g, p.ID, "hq", site)
	if h.paidBuildCost != 320 || h.Build >= 1 || plan.kit.source != 0 || p.spent <= 0 {
		t.Fatal("emergency Brain must be real and paid")
	}
	before = p.ore
	fieldCmd(t, g, p.ID, Command{Op: "cancel", IDs: []int{h.ID}})
	if p.ore != before+224 {
		t.Fatal("70% paid Brain refund")
	}
	// Four small sites retain ordinary direct installation; no kit source.
	for _, kind := range []string{"depot", "tower", "node", "lab"} {
		free := fieldSite(t, g, p, kind)
		free = g.world.center(g.world.cell(free))
		kitPlace(t, g, p, w, kind, free, false)
		small := kitPlan(t, g, w)
		kitAdvance(t, g, "direct small beacon", func() bool { return findOwnedSite(g, p.ID, kind, free) != nil })
		h := findOwnedSite(g, p.ID, kind, free)
		if small.kit.loaded || small.kit.courier != 0 || h.paidBuildCost != g.spec(p, kind).Cost || h.Build >= 1 {
			t.Fatal("small site changed", kind)
		}
	}
	legacy, lp, at := houseGame("drift")
	if legacy.weltsLargePlan(lp, "hq") || legacy.weltsLargePlan(lp, "yard") || legacy.spec(lp, "hq").Cost != 250 {
		t.Fatal("Classic changed")
	}
	_ = at
	t.Log("Source death before pickup rebound; Stop full once; fallback Assembler emits only emergency Brain, no-source paid Brain direct, other four sites unchanged, Classic excluded")
}

func TestWeltsKitBotPaidEmergency(t *testing.T) {
	g, p, w, q := weltsFixture(t)
	for _, e := range g.solids {
		if e.Owner == p.ID && e.Kind == "hq" {
			e.HP = 0
		}
	}
	source := g.createAt(p.ID, "yard", q, true)
	g.removeDead()
	stage3Refresh(g)
	// Keep only the real local fixture courier eligible; bot must use
	// exactly the same paid public build path, not injected foundation.
	for _, e := range g.actors {
		if e.Owner == p.ID && e.Kind == "worker" && e != w {
			e.HP = 0
		}
	}
	g.removeDead()
	stage3Refresh(g)
	// All living Couriers (one here) carry a real cargo slot from mining.
	// With no Brain it cannot be unloaded; recover with available bank.
	w.cargo = workerLoad
	p.ore = 320
	g.tick = 100
	g.botStep(p)
	if !g.pendingBuild(p.ID, "hq") || p.spent != 320 || p.ore != 0 || w.cargo != workerLoad {
		t.Fatal("bot failed to order paid emergency Brain", p.spent, p.ore, w.ord)
	}
	plan := kitPlan(t, g, w)
	g.stepBuildPlan(w)
	if plan.kit.source != source.ID || w.cargo != workerLoad {
		t.Fatal("bot bypassed kit source or lost carried salt", plan.kit, w.cargo)
	}
	if !fieldAdvance(g, 260, func() bool { return findOwnedSite(g, p.ID, "hq", plan.site) != nil }) {
		t.Fatal("loaded emergency bot never delivers the paid kit")
	}
	built := findOwnedSite(g, p.ID, "hq", plan.site)
	if built.paidBuildCost != 320 || built.Build >= 1 || w.cargo != workerLoad || p.ore != 0 || p.spent != 320 || p.mined != 0 {
		t.Fatal("loaded recovery foundation lost or duplicated salt", w.cargo, p.ore, p.spent, p.mined)
	}
	t.Log("Bot after last Brain loss reserves full320 with a Courier already carrying6 salt; physically uses ready Assembler, delivers real paid foundation and preserves salt cargo")
}

func TestWeltsKitStopAndRejoinSameTickCannotRestoreKit(t *testing.T) {
	g, p, w, q := weltsFixture(t)
	source := g.createAt(p.ID, "hq", q, true)
	helper := g.createAt(p.ID, "worker", q.add(vec{-5, 1}), true)
	stage3Refresh(g)
	site := q.add(vec{-4, 5})
	fieldCmd(t, g, p.ID, fieldBuild("yard", site, false, w.ID, helper.ID))
	plan := kitPlan(t, g, w)
	kitAdvance(t, g, "carrier not loaded", func() bool { return plan.kit.loaded })
	g.Step() // physically leave the source before stopping
	before := p.ore
	fieldCmd(t, g, p.ID, Command{Op: "stop", IDs: []int{w.ID}})
	if plan.kit.loaded || plan.kit.courier != 0 || p.ore != before {
		t.Fatal("stale kit after Stop; shared payment still held")
	}
	kitPlace(t, g, p, w, "yard", site, false)
	if plan.kit.loaded || p.spent != 110 || p.ore != before {
		t.Fatal("same-tick rejoin revived kit or double debit")
	}
	g.stepBuildPlan(w)
	if plan.kit.courier != w.ID || plan.kit.source != source.ID {
		t.Fatal("fresh pickup source")
	}
	// If stopping inside pickup reach, reacquiring is legal. Verify the
	// previous kit was already discarded rather than require an extra wait.
	t.Log("Stop drops carried kit immediately while group payment remains; same-tick rejoin cannot resurrect it")
}

func TestWeltsKitIndependentParallelAndDestroyedFoundation(t *testing.T) {
	g, p, w, q := weltsFixture(t)
	source := g.createAt(p.ID, "hq", q, true)
	other := g.createAt(p.ID, "worker", q.add(vec{-5, 1}), true)
	enemy := g.createAt(1, "scout", q.add(vec{-7, -4}), true)
	stage3Refresh(g)
	first, second := q.add(vec{-4, 5}), q.add(vec{5, 4})
	kitPlace(t, g, p, w, "hq", first, false)
	kitPlace(t, g, p, other, "yard", second, false)
	a, b := kitPlan(t, g, w), kitPlan(t, g, other)
	if a.id == b.id || p.spent != 430 || p.ore != 1570 {
		t.Fatal("different paid plans not preserved")
	}
	kitAdvance(t, g, "parallel kit pickups", func() bool { return a.kit.loaded && b.kit.loaded })
	if a.kit.courier != w.ID || b.kit.courier != other.ID || a.kit.source != source.ID || b.kit.source != source.ID || a.foundation != 0 || b.foundation != 0 {
		t.Fatal("independent carriers cannot share one plan or kit")
	}
	kitAdvance(t, g, "both autonomous foundations", func() bool {
		return findOwnedSite(g, p.ID, "hq", first) != nil && findOwnedSite(g, p.ID, "yard", second) != nil
	})
	h, y := findOwnedSite(g, p.ID, "hq", first), findOwnedSite(g, p.ID, "yard", second)
	if h.paidBuildCost != 320 || y.paidBuildCost != 110 || h.Build >= 1 || y.Build >= 1 {
		t.Fatal("parallel financial/physical foundation mismatch")
	}
	before, refund := p.ore, p.refunded
	g.resolveDamage(enemy, h, h.HP+1)
	g.removeDead()
	if g.alive(h.ID) != nil || g.alive(y.ID) == nil || p.ore != before || p.refunded != refund || g.Command(p.ID, Command{Op: "cancel", IDs: []int{h.ID}}) == nil {
		t.Fatal("destroyed foundation must not refund or affect another plan")
	}
	t.Log("Two real distinct carriers hold two separate paid kits at once; reservations430; both foundations placed; combat-destroyed Brain gave no refund while separate Assembler survived")
}

func TestWeltsKitHiddenConflictPaysThenRefunds(t *testing.T) {
	var frames [2]State
	for i := range 2 {
		g, p, w := stage2Fixture(4, 2)
		q := g.world.center(g.world.cell(p.home.add(vec{0, 18})))
		if !g.world.terrainFits(q, 2) || g.teamSight[p.Team][g.world.cell(q)] == 2 {
			q = g.world.center(g.world.cell(p.home.add(vec{0, -18})))
		}
		if !g.world.terrainFits(q, 2) || g.teamSight[p.Team][g.world.cell(q)] == 2 {
			t.Fatal("hidden free ground fixture", q)
		}
		for y := int(q.y) - 2; y <= int(q.y)+2; y++ {
			for x := int(q.x) - 2; x <= int(q.x)+2; x++ {
				j := g.world.idx(x, y)
				p.memory[j] = g.world.terrain[j]
			}
		}
		if i == 1 {
			g.createAt(1, "depot", q, true)
			g.reveal()
		}
		if g.teamSight[p.Team][g.world.cell(q)] == 2 {
			t.Fatal("unexpected visibility")
		}
		kitPlace(t, g, p, w, "yard", q, false)
		plan := kitPlan(t, g, w)
		if p.ore != 890 || p.spent != 110 {
			t.Fatal("hidden order should reserve normally")
		}
		frames[i] = g.View(p.ID)
		if i == 1 {
			kitAdvance(t, g, "concealed occupancy disclosed before pickup", func() bool { return plan.kit.loaded })
			if p.refunded != 0 || g.teamSight[p.Team][g.world.cell(q)] == 2 {
				t.Fatal("expected pickup while destination is concealed")
			}
			kitAdvance(t, g, "hidden site never released payment", func() bool { return g.buildPlans[plan.id] == nil })
			if p.refunded != 110 || p.ore != 1000+p.mined || findOwnedSite(g, p.ID, "yard", q) != nil {
				t.Fatal("actual discovered conflict lost or duplicated payment", p.ore, p.mined, p.refunded)
			}
		}
	}
	if !reflect.DeepEqual(frames[0], frames[1]) {
		t.Fatal("hidden occupancy changed visible/paid plan before travel")
	}
	t.Log("Two prior owner views identical with/without concealed blockade; full110 charged, kit picked before disclosure, actual discovered obstruction refunded110 and no foundation")
}

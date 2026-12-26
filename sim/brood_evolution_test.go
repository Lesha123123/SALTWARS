package sim

import (
	"math"
	"testing"
)

func finishMorph(g *Game, b *actor) { g.tick = b.until; g.stepSites() }
func TestRecoveryMorphB1CostCancelCarrierVictory(t *testing.T) {
	g, q := stage3Scene(t)
	p := g.byPlayer[4]
	p.ore = 1000
	lab := g.createAt(p.ID, "lab", q.add(vec{0, 6}), true)
	depot := g.createAt(p.ID, "depot", q, true)
	id := depot.ID
	_, cap0 := g.used(p.ID)
	special := Command{Op: "special", Kind: "carrier", IDs: []int{id}}
	cancel := Command{Op: "cancel", Kind: "morph", IDs: []int{id}}
	depot.HP = 230
	depot.lastHit = g.tick
	fieldCmd(t, g, p.ID, special)
	cancel.Target = depot.morphID
	if p.ore != 900 || depot.Morph != 18 || depot.Kind != "depot" || g.actorProvidedCap(depot) != 8 {
		t.Fatal("pre-completion")
	}
	g.tick += 179
	g.stepSites()
	if depot.Kind != "depot" || depot.Morph != 1 {
		t.Fatal("early carrier")
	}
	fieldCmd(t, g, p.ID, cancel)
	if p.ore != 970 || depot.HP != 230 || depot.Mod != "" || depot.Morph != 0 || g.Command(p.ID, cancel) == nil {
		t.Fatal("cancel and exact refund")
	}
	fieldCmd(t, g, p.ID, special)
	finishMorph(g, depot)
	if depot.ID != id || depot.Kind != carrierKind || depot.HP != 230 || depot.MaxHP != 310 || depot.spec.Speed != .6 || depot.spec.Sight != carrierSight || depot.spec.Damage != 0 || g.actorProvidedCap(depot) != 8 || g.Command(p.ID, cancel) == nil {
		t.Fatal("actual carrier transform", depot)
	}
	if _, cap := g.used(p.ID); cap != cap0 {
		t.Fatal("cap changed during transform", cap0, cap)
	}
	for _, s := range g.solids {
		if s == depot {
			t.Fatal("flying actor is solid")
		}
	}
	if !g.clearAt(q, .3, 0, true) {
		t.Fatal("carrier blocks ground")
	}
	// Known impassable strip; flying route must be straight, not rerouted or slowed.
	for dx := 2; dx <= 3; dx++ {
		g.world.terrain[g.world.cell(q.add(vec{float64(dx), 0}))] = '#'
	}
	g.world.sightCache = map[int][]uint16{}
	stage3Refresh(g)
	to := q.add(vec{5, 0})
	fieldCmd(t, g, p.ID, Command{Op: "move", IDs: []int{id}, X: to.x, Y: to.y})
	for range 40 {
		g.stepUnit(depot)
	}
	if math.Abs(depot.X-q.x-2.4) > 1e-8 || g.world.terrain[g.world.cell(pos(depot))] != '#' {
		t.Fatal("didn't fly straight above cliff", pos(depot), q)
	}
	for range 44 {
		g.stepUnit(depot)
	}
	if distance(pos(depot), to) > 1e-6 || depot.ord.kind != "" {
		t.Fatal("not arrived", pos(depot), to)
	}
	if g.sightRadius(p, depot, g.tick) != carrierSight || g.canTrain(p, carrierKind, "worker") {
		t.Fatal("carrier capability")
	}
	enemy := g.createAt(1, "guard", to.add(vec{0, 2}), true)
	melee := g.createAt(1, "heavy", to.add(vec{0, .8}), true)
	stage3Refresh(g)
	if !g.canSee(g.byPlayer[1], depot) || !g.canFireAt(enemy, depot) || g.canFireAt(melee, depot) {
		t.Fatal("regular ranged vs melee")
	}
	if g.Command(1, Command{Op: "attack", IDs: []int{melee.ID}, Target: id}) == nil {
		t.Fatal("ground melee accepted carrier")
	}
	fieldCmd(t, g, 1, Command{Op: "attack", IDs: []int{enemy.ID}, Target: id})
	g.fire(enemy, depot)
	g.applyHits()
	if depot.HP >= 230 {
		t.Fatal("ranged immune")
	}
	// Carrier alone never maintains a living player; actual checkBases removes it.
	for _, e := range g.solids {
		if e.Owner == p.ID {
			e.HP = 0
		}
	}
	g.removeDead()
	if !p.out || g.alive(id) != nil || g.alive(lab.ID) != nil {
		t.Fatal("carrier saved defeat")
	}
	t.Log("100→70 cancel, stable carrier ID and damage, cap8, sight10, no collision, rock crossed at exactly .6m/s, legal ordinary ranged hit, melee rejected and last-building defeat")
}

func TestRecoveryMorphB1UterusFleshRegenAndResidue(t *testing.T) {
	g, q := stage3Scene(t)
	p := g.byPlayer[4]
	p.ore = 2000
	g.createAt(p.ID, "lab", q.add(vec{12, 0}), true)
	depot := g.createAt(p.ID, "depot", q, true)
	depot.HP = 230
	_, cap0 := g.used(p.ID)
	fieldCmd(t, g, p.ID, Command{Op: "special", Kind: "uterus", IDs: []int{depot.ID}})
	if g.actorProvidedCap(depot) != 8 || depot.MaxHP != 310 {
		t.Fatal("premature capacity")
	}
	finishMorph(g, depot)
	if depot.MaxHP != 410 || depot.HP != 330 || g.actorProvidedCap(depot) != 12 {
		t.Fatal("damage not preserved")
	}
	if _, cap := g.used(p.ID); cap != cap0+4 {
		t.Fatal("real cap changed incorrectly", cap0, cap)
	}
	borer := g.createAt(p.ID, "borer", q.add(vec{0, 5}), true)
	a := g.createAt(p.ID, "yard", q.add(vec{4, 5}), true)
	b := g.createAt(p.ID, "yard", q.add(vec{-4, 5}), true)
	fieldCmd(t, g, p.ID, Command{Op: "special", Kind: "flesh", IDs: []int{a.ID}})
	if borer.spec.Range != 1.15 {
		t.Fatal("early reach")
	}
	finishMorph(g, a)
	if borer.spec.Range != 2.15 || g.autoPursuitRadius(borer) != 5 || g.spec(p, "borer").Range != 2.15 || borer.spec.Damage != 12 {
		t.Fatal("flesh applied incorrectly")
	}
	fieldCmd(t, g, p.ID, Command{Op: "special", Kind: "flesh", IDs: []int{b.ID}})
	finishMorph(g, b)
	a.HP = 0
	g.removeDead()
	if borer.spec.Range != 2.15 {
		t.Fatal("one remaining source")
	}
	b.HP = 0
	g.removeDead()
	if borer.spec.Range != 1.15 || g.spec(p, "borer").Range != 1.15 {
		t.Fatal("last source removal")
	}
	// Organic healing outside slime: independent of global seconds, hit/shot pause and morph.
	depot.HP = 301
	depot.lastHit = g.tick
	at := g.tick
	g.tick = at + 99
	g.regenerateOrgan(depot)
	if depot.HP != 301 {
		t.Fatal("early organic")
	}
	g.tick++
	g.regenerateOrgan(depot)
	if depot.HP != 302 {
		t.Fatal("late organic")
	}
	g.tick = at + 109
	g.regenerateOrgan(depot)
	if depot.HP != 302 {
		t.Fatal("too fast")
	}
	g.tick++
	g.regenerateOrgan(depot)
	if depot.HP != 303 {
		t.Fatal("1/s")
	}
	depot.lastShot = g.tick
	g.tick += 99
	g.regenerateOrgan(depot)
	if depot.HP != 303 {
		t.Fatal("shot pause")
	}
	g.tick++
	g.regenerateOrgan(depot)
	if depot.HP != 304 {
		t.Fatal("shot pause late")
	}
	depot.Morph = 1
	g.tick += 10
	g.regenerateOrgan(depot)
	if depot.HP != 304 {
		t.Fatal("active cocoon heals")
	}
	depot.Morph = 0
	depot.Build = .5
	g.tick += 10
	g.regenerateOrgan(depot)
	if depot.HP != 304 {
		t.Fatal("foundation heals")
	}
	depot.Build = 1
	g.fallen(depot)
	for _, z := range g.zones {
		if z.kind == "salt" {
			t.Fatal("salt drop")
		}
	}
	h := g.alive(p.hq)
	g.fallen(h)
	count := 0
	for _, z := range g.zones {
		if z.kind == "larva" {
			count++
		}
	}
	if count != 3 {
		t.Fatal("legacy tactical death boundary", count)
	}
	t.Log("Uterus +4 capacity,+100 max/current HP only at completion; active flesh all-unit range2.15/aggro5, reverses last source; organic 1/s after 10s hit/shot pause, no morph/foundation heal; no salt drop, 3 old tactical larvae zones intact")
}

func TestRecoveryMorphB1RidgeStingerGuide(t *testing.T) {
	g, q := stage3Scene(t)
	p := g.byPlayer[4]
	p.ore = 2000
	g.createAt(p.ID, "lab", q.add(vec{0, 6}), true)
	ridge := g.createAt(p.ID, "tower", q, true)
	fieldCmd(t, g, p.ID, Command{Op: "special", Kind: "ridge", IDs: []int{ridge.ID}})
	finishMorph(g, ridge)
	primary := g.createAt(1, "guard", q.add(vec{1, 0}), true)
	var line []*actor
	for i := 2; i <= 5; i++ {
		u := g.createAt(1, "guard", q.add(vec{float64(i), 0}), true)
		u.spec.Armor = 3
		line = append(line, u)
	}
	off := g.createAt(1, "guard", q.add(vec{2, .7}), true)
	air := g.createAt(p.ID, carrierKind, q.add(vec{2, -.1}), true)
	// Test an enemy carrier but never give it ground roles.
	air.Owner = 1
	stage3Refresh(g)
	g.fire(ridge, primary)
	if len(g.hits) != 4 || ridge.cooldown != 12 {
		t.Fatal("ridge cap/cooldown", g.hits)
	}
	for i := 0; i < 3; i++ {
		if g.hits[i].target != line[i] || g.hits[i].damage != 15 {
			t.Fatal("ordered line targets/armor", g.hits)
		}
	}
	for _, h := range g.hits {
		if h.target == off || h.target == air || h.target == line[3] {
			t.Fatal("invalid collateral")
		}
	}
	g.hits = nil
	// Concealed beyond a known rock: cannot be a secondary victim.
	g.world.terrain[g.world.cell(q.add(vec{2, 0}))] = '#'
	g.world.sightCache = map[int][]uint16{}
	stage3Refresh(g)
	g.fire(ridge, primary)
	for _, h := range g.hits {
		if h.target == line[1] || h.target == line[2] || h.target == line[3] {
			t.Fatal("line through rock")
		}
	}
	g.hits = nil
	s := g.createAt(p.ID, "tower", q.add(vec{-6, 0}), true)
	fieldCmd(t, g, p.ID, Command{Op: "special", Kind: "stinger", IDs: []int{s.ID}})
	finishMorph(g, s)
	victim := g.createAt(1, "guard", q.add(vec{-3, 0}), true)
	victim.spec.Armor = 4
	victim.spec.Shield = 20
	victim.Shield = 20
	stage3Refresh(g)
	g.fire(s, victim)
	if len(g.hits) != 1 || g.hits[0].damage != 50 || s.spec.Range != 8 || s.spec.Damage != 52 || s.cooldown != 24 {
		t.Fatal("stinger exact", g.hits, s)
	}
	old := victim.HP
	g.applyHits()
	if victim.Shield != 0 || victim.HP != old-30 {
		t.Fatal("actual shield/armor")
	}
	// Explicit cancelled and completed effects, based on the earlier authoritative catalogue.
	doc := Encyclopedia("b1")
	by := map[string]*EncyclopediaEntry{}
	for _, e := range doc.Entries {
		by[e.ID] = e
	}
	for id, wants := range map[string]map[string]any{
		"bastion_carrier": {"hp": 310, "speed": .6, "providesCap": 8, "sight": carrierSight, "armed": false, "capture": false},
		"uterus":          {"hp": 410, "providesCap": 12, "cost": 100, "time": 18.},
		"carrier":         {"providesCap": 8, "speed": .6, "sight": carrierSight, "cost": 100, "time": 18.},
		"flesh":           {"evolvedRange": 2.15, "cost": 100},
		"ridge":           {"damage": 34, "range": 6.4, "lineDamage": 18, "lineHalfWidth": .45, "lineTargets": 3, "interval": 1.2},
		"stinger":         {"damage": 52, "range": 8., "armorPierce": 50, "interval": 2.4},
		"hq":              {"organHealPause": 10, "organHealRate": 1},
	} {
		got := by["bastion:"+id]
		if got == nil {
			t.Fatal("missing", id)
		}
		for key, want := range wants {
			if got.Stats[key] != want {
				t.Fatalf("%s:%s=%v != %v", id, key, got.Stats[key], want)
			}
		}
	}
	if by["bastion:glut"] != nil || by["bastion:stomach"] != nil || by["bastion:acid"] != nil || by["bastion:spike"] != nil || by["bastion:bastion_carrier"].Stats["larvaCost"] != nil {
		t.Fatal("retired branch or bogus production")
	}
	t.Log("Ridge exact primary + three ordered legal ground contacts, armor/wall/off-line; Stinger 8/52/2.4s, 50% armor, one hit, shield intact logic. Independent seven B1 guide records agree")
}

func TestRecoveryMorphB1VisibleSameIDAttackLifecycle(t *testing.T) {
	g, q := stage3Scene(t)
	p := g.byPlayer[4]
	p.ore = 1000
	g.createAt(p.ID, "lab", q.add(vec{0, 6}), true)
	depot := g.createAt(p.ID, "depot", q, true)
	a := g.createAt(1, "heavy", q.add(vec{-3, 0}), true)
	b := g.createAt(1, "bulwark", q.add(vec{-3, 2}), true)
	ranged := g.createAt(1, "guard", q.add(vec{-3, -2}), true)
	stage3Refresh(g)
	move := q.add(vec{-6, 3})
	fieldCmd(t, g, 1, Command{Op: "attack", IDs: []int{a.ID, ranged.ID}, Target: depot.ID})
	fieldCmd(t, g, 1, Command{Op: "move", IDs: []int{a.ID}, X: move.x, Y: move.y, Append: true})
	fieldCmd(t, g, 1, Command{Op: "move", IDs: []int{b.ID}, X: move.x, Y: move.y})
	fieldCmd(t, g, 1, Command{Op: "attack", IDs: []int{b.ID}, Target: depot.ID, Append: true})
	fieldCmd(t, g, 1, Command{Op: "move", IDs: []int{b.ID}, X: move.x, Y: move.y + 1, Append: true})
	id := depot.ID
	fieldCmd(t, g, p.ID, Command{Op: "special", Kind: "carrier", IDs: []int{id}})
	finishMorph(g, depot)
	if depot.ID != id || depot.Kind != carrierKind {
		t.Fatal("not real same-ID conversion")
	}
	// A legally observed morph invalidates the ground-only active attack and
	// queued attack, not the ranged attack or the later independent move.
	stage3Refresh(g)
	if a.ord.kind != "" || a.fieldFailures != 1 || len(a.nextOrders) != 1 || b.nextOrders[0].target != 0 || ranged.ord.kind != "attack" || ranged.ord.target != id {
		t.Fatal("visible lifecycle", a.ord, b.nextOrders, ranged.ord)
	}
	g.advancePlanned(a)
	if a.ord.kind != "move" {
		t.Fatal("active failed but tail never began")
	}
	g.finishField(b, true)
	g.advancePlanned(b)
	if b.ord.kind != "move" || b.fieldFailures != 1 || len(b.nextOrders) != 0 {
		t.Fatal("queued incompatible attack swallowed later move", b.ord, b.fieldFailures)
	}
	// Hidden changed kind cannot disclose itself as observed failure.
	hidden := g.createAt(1, "heavy", q.add(vec{15, 15}), true)
	setOrder(hidden, "attack", q, id)
	hidden.nextOrders = []pendingOrder{{op: "attack", goal: q, target: id}}
	// Remove legal team contact, call reveal to force last-known search.
	for _, e := range g.actors {
		if e.Owner == 1 {
			e.X, e.Y = q.x+15, q.y+15
		}
	}
	stage3Refresh(g)
	if g.canSee(g.byPlayer[1], depot) {
		t.Fatal("hidden test has legal contact")
	}
	if hidden.ord.kind != "assault" || !hidden.ord.suspect || hidden.fieldFailures != 0 || hidden.nextOrders[0].target != id {
		t.Fatal("hidden kind leaked")
	}
	// Ridge cannot use its ground line as an anti-air primary. Ordinary
	// ranged and Stinger still use existing visibility/range.
	aTower := g.createAt(p.ID, "tower", q.add(vec{0, 3}), true)
	aTower.Mod = "ridge"
	if canTargetActor(aTower, depot) || g.canFireAt(aTower, depot) {
		t.Fatal("ridge anti-air")
	}
	aTower.Mod = "stinger"
	if !canTargetActor(aTower, depot) {
		t.Fatal("ordinary single shot lost")
	}
	t.Log("Real same-ID carrier conversion: visible incompatible active/queued attack fails and later move runs, ranged unchanged, hidden kind no leak; Ridge cannot attack air")
}

func TestRecoveryMorphB1CancelGenerationKeepsPaidJobs(t *testing.T) {
	g, q := stage3Scene(t)
	p := g.byPlayer[4]
	p.ore = 1000
	g.createAt(p.ID, "lab", q.add(vec{0, 6}), true)
	h := g.alive(p.hq)
	fieldCmd(t, g, p.ID, Command{Op: "train", IDs: []int{h.ID}, Kind: "worker"})
	job := g.broodJobs(h)[0].id
	command := Command{Op: "special", Kind: "mother", IDs: []int{h.ID}}
	fieldCmd(t, g, p.ID, command)
	first := h.morphID
	if first <= 0 || first == job {
		t.Fatal("not uniquely identified")
	}
	cancel := Command{Op: "cancel", Kind: "morph", Target: first, IDs: []int{h.ID}}
	stepBroodFixture(g, h)
	fieldCmd(t, g, p.ID, cancel)
	before := p.ore
	if g.Command(p.ID, cancel) == nil || p.ore != before || len(g.broodJobs(h)) != 1 || g.broodJobs(h)[0].id != job || g.broodJobs(h)[0].done != 1 || g.freeBroodCount(h) != 1 {
		t.Fatal("duplicate cancelled paid larva project")
	}
	fieldCmd(t, g, p.ID, command)
	before = p.ore
	if h.morphID == first || g.Command(p.ID, cancel) == nil || p.ore != before || h.Morph == 0 || len(g.broodJobs(h)) != 1 {
		t.Fatal("stale packet cancelled newly paid generation")
	}
	second := h.morphID
	finishMorph(g, h)
	cancel.Target = second
	if g.Command(p.ID, cancel) == nil || p.ore != before || len(g.broodJobs(h)) != 1 || g.broodJobs(h)[0].id != job || h.Mod != "mother" {
		t.Fatal("completed stale cancel removed unrelated project")
	}
	t.Log("Distinct stable morph-generation IDs; duplicate, prior generation and completed cancel all rejected without affecting paid concurrent project/larva/salt")
}

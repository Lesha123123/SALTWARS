package sim

import (
	"strings"
	"testing"
)

func TestRecoverySlimeB2VisiblePlacementGrowthAndFade(t *testing.T) {
	g, q := stage3Scene(t)
	q = g.world.center(g.world.cell(q))
	p := g.byPlayer[4]
	enemy := g.byPlayer[1]
	ally := g.byPlayer[2]
	p.ore = 1000
	enemy.ore = 1000
	g.createAt(p.ID, "lab", q.add(vec{0, 8}), true)
	node := g.createAt(p.ID, "node", q, true)
	cell := func(dx int) int { return g.world.cell(q.add(vec{float64(dx), 0})) }
	g.growStandardSlime(p)
	if node.growth != 3 || p.slime[cell(3)] != 5 || p.slime[cell(4)] != 0 {
		t.Fatal("base steps/edge", node.growth)
	}
	g.tick = 59
	g.growStandardSlime(p)
	if node.growth != 3 {
		t.Fatal("premature root step")
	}
	g.tick = 60
	g.growStandardSlime(p)
	if node.growth != 4 || p.slime[cell(4)] == 0 {
		t.Fatal("late root step")
	}
	site := q.add(vec{4, 0})
	worker := g.createAt(enemy.ID, "worker", site.add(vec{1.4, 0}), true)
	stage3Refresh(g)
	build := Command{Op: "build", Kind: "depot", IDs: []int{worker.ID}, X: site.x, Y: site.y}
	fieldCmd(t, g, enemy.ID, build)
	if enemy.ore != 920 || worker.ord.kind != "build-plan" {
		t.Fatal("ordinary slime blocked prematurely")
	}
	cmd := Command{Op: "special", Kind: "overgrowth", IDs: []int{node.ID}}
	fieldCmd(t, g, p.ID, cmd)
	g.tick = 120
	g.growStandardSlime(p)
	if node.growth != 5 || len(p.overgrowth) != 0 {
		t.Fatal("morph reset root clock or early effect")
	}
	fieldCmd(t, g, p.ID, Command{Op: "cancel", Kind: "morph", IDs: []int{node.ID}, Target: node.morphID})
	if node.growth != 5 || node.rootReadyAt != 0 {
		t.Fatal("cancel reset growth")
	}
	fieldCmd(t, g, p.ID, cmd)
	finishMorph(g, node)
	if node.growth != 8 || p.overgrowth[cell(8)] != 5 || p.overgrowth[cell(0)] != 11 {
		t.Fatal("exact root steps/TTL at completion", node.growth)
	}
	stage3Refresh(g)
	if !g.forbiddenSlime(enemy, site, .87, true) || g.forbiddenSlime(p, site, .87, false) || g.forbiddenSlime(ally, site, .87, false) {
		t.Fatal("wrong team restriction")
	}
	if g.View(enemy.ID).ForbiddenBuild == "" || g.View(ally.ID).ForbiddenBuild != "" || g.View(p.ID).ForbiddenBuild != "" {
		t.Fatal("visible hostile-only output")
	}
	// The paid plan predates special slime; physical arrival now refuses
	// without creating a foundation or consuming the builder, and refunds fully.
	g.stepBuildPlan(worker)
	if enemy.ore != 1000 || worker.ord.kind != "" || worker.HP <= 0 {
		t.Fatal("arrival rejection/refund", enemy.ore, worker.ord.kind)
	}
	g.sweepBuildPlans()
	if g.Command(enemy.ID, build) == nil || enemy.ore != 1000 {
		t.Fatal("known special ground accepted")
	}
	// Artificially remove current team observation but keep memory; hidden
	// live special layer cannot change reservation response or wire.
	clear(g.teamSight[enemy.Team])
	if g.forbiddenSlime(enemy, site, .87, true) || g.View(enemy.ID).ForbiddenBuild != "" || !g.forbiddenSlime(enemy, site, .87, false) {
		t.Fatal("hidden special leaked")
	}
	fieldCmd(t, g, enemy.ID, build)
	if enemy.ore != 920 {
		t.Fatal("hidden preflight unnaturally rejected")
	}
	fieldCmd(t, g, enemy.ID, Command{Op: "stop", IDs: []int{worker.ID}})
	if enemy.ore != 1000 {
		t.Fatal("hidden paid plan stop refund")
	}
	stage3Refresh(g)
	// Existing foundation remains, can accept real helpers without a second debit.
	old := g.createAt(enemy.ID, "depot", q.add(vec{3, 3}), false)
	fieldCmd(t, g, enemy.ID, Command{Op: "build", Kind: "depot", IDs: []int{worker.ID}, X: old.X, Y: old.Y})
	if old.HP <= 0 || enemy.ore != 1000 || worker.ord.target != old.ID {
		t.Fatal("existing foundation removed/recharged")
	}
	// One ordinary organ may keep normal slime at center, but not the hostile
	// special mask. Edge expires at 5s, core at 11s.
	node.HP = 0
	g.createAt(p.ID, "yard", q, true)
	for range 4 {
		g.tick += Hz
		g.growStandardSlime(p)
	}
	if p.overgrowth[cell(8)] == 0 {
		t.Fatal("edge expired early")
	}
	g.tick += Hz
	g.growStandardSlime(p)
	if p.overgrowth[cell(8)] != 0 || p.overgrowth[cell(0)] == 0 {
		t.Fatal("not edge fade")
	}
	for range 6 {
		g.tick += Hz
		g.growStandardSlime(p)
	}
	if len(p.overgrowth) != 0 || p.slime[cell(0)] == 0 || g.forbiddenSlime(enemy, q, .8, false) {
		t.Fatal("ordinary slime illegally prolongs was-overgrowth")
	}
	t.Log("Root3 +1 each60 tick; same depth during/after cancellation, completed branch only; visible hostile/no ally, paid before effect arrival full refund, hidden reservation and omitted mask, existing foundation retained, edge5/core11 independent fade")
}

func TestRecoverySlimeB2TumorLifecycleAndGuide(t *testing.T) {
	g, q := stage3Scene(t)
	q = g.world.center(g.world.cell(q))
	p := g.byPlayer[4]
	p.ore = 1000
	node := g.createAt(p.ID, "node", q, true)
	g.createAt(p.ID, "lab", q.add(vec{0, 8}), true)
	stage3Refresh(g)
	fieldCmd(t, g, p.ID, Command{Op: "special", Kind: "tumors", IDs: []int{node.ID}})
	finishMorph(g, node)
	// First cycle at exactly 18s after completion using latest observed source/slime.
	collect := func() []*actor {
		var out []*actor
		for _, u := range g.solids {
			if u.Owner == p.ID && u.Kind == tumorKind && u.HP > 0 {
				out = append(out, u)
			}
		}
		return out
	}
	g.tick = node.tumorNext - 1
	g.stepSites()
	if len(collect()) != 0 {
		t.Fatal("early tumor")
	}
	g.tick++
	g.stepSites()
	first := collect()
	if len(first) != 1 {
		t.Fatal("first legal tumor", first)
	}
	u := first[0]
	if u.tumorParent != node.ID || u.HP != 90 || u.spec.Radius != .28 || u.spec.Sight != 0 || u.spec.Speed != 0 || g.sightRadius(p, u, g.tick) != 0 || u.Mod != "" {
		t.Fatal("bad tumor spec", u)
	}
	qx, qy := g.world.xy(g.world.cell(pos(node)))
	ux, uy := g.world.xy(g.world.cell(pos(u)))
	if absInt(qx-ux)+absInt(qy-uy) > node.growth {
		t.Fatal("not source-local", pos(u), node.growth)
	}
	if g.Command(p.ID, Command{Op: "special", Kind: "overgrowth", IDs: []int{u.ID}}) == nil {
		t.Fatal("tumor allowed to evolve")
	}
	for range 2 {
		g.tick = node.tumorNext
		g.stepSites()
	}
	if len(collect()) != 2 {
		t.Fatal("source cap2")
	}
	u.HP = 0
	g.removeDead()
	g.tick = node.tumorNext
	g.stepSites()
	survivors := collect()
	if len(survivors) != 2 || survivors[0].ID == u.ID || survivors[1].ID == u.ID {
		t.Fatal("vacant slot on next cycle")
	}
	// When source dies, tumors persist; the two living tumors alone do not
	// make more, have their own normal 6-step spread and count as buildings.
	node.HP = 0
	for _, b := range g.solids {
		if b.Owner == p.ID && b.Kind != tumorKind {
			b.HP = 0
		}
	}
	g.removeDead()
	if p.out || len(collect()) != 2 {
		t.Fatal("tumor not a building or lost with parent")
	}
	for range 3 {
		g.tick += tumorTicks
		g.stepSites()
	}
	if len(collect()) != 2 {
		t.Fatal("propagation chain")
	}
	grown := collect()[0]
	grown.HP = 80
	grown.lastHit = g.tick
	g.tick += 100
	g.regenerateOrgan(grown)
	if grown.HP != 81 {
		t.Fatal("generic ready-organ regeneration")
	}
	for _, b := range collect() {
		b.HP = 0
	}
	g.removeDead()
	if !p.out {
		t.Fatal("destruction of last tumor did not eliminate")
	}
	by := map[string]*EncyclopediaEntry{}
	for _, e := range Encyclopedia("b2").Entries {
		by[e.ID] = e
	}
	for id, wants := range map[string]map[string]any{
		"node":       {"slimeBaseRadius": 3, "slimeRootStep": 6., "slimeFadeMin": 5, "slimeFadeMax": 11},
		tumorKind:    {"hp": 90, "radius": .28, "slimeBaseRadius": 6, "organHealPause": 10, "organHealRate": 1},
		"tumors":     {"tumorInterval": 18., "tumorLimit": 2, "cost": 100, "time": 18.},
		"overgrowth": {"slimeBaseRadius": 3, "slimeRootStep": 6., "slimeFadeMin": 5, "slimeFadeMax": 11},
	} {
		e := by["bastion:"+id]
		if e == nil {
			t.Fatal(id)
		}
		for k, w := range wants {
			if e.Stats[k] != w {
				t.Fatalf("%s:%s=%v != %v", id, k, e.Stats[k], w)
			}
		}
	}
	if by["bastion:fungus"] != nil || by["bastion:nerve"] != nil || by["bastion:"+tumorKind].Stats["sight"] != nil || by["bastion:"+tumorKind].Stats["cost"] != nil {
		t.Fatal("obsolete branch or tumor order/sight")
	}
	if !strings.Contains(by["bastion:tumors"].Produces[0], tumorKind) {
		t.Fatal("guide production edge")
	}
	t.Log("18s exact tumor cycle, cap2/local free visible ground, slot returns next cycle; no recursive spawn/sight/manual evolution; survives source, generic regeneration, last-building elimination; exact B2 guide fields")
}

func TestRecoverySlimeB2IrisPendingWakeOnFade(t *testing.T) {
	g, q := stage3Scene(t)
	q = g.world.center(g.world.cell(q))
	iris := g.byPlayer[3]
	ostov := g.byPlayer[4]
	source := g.createAt(ostov.ID, "node", q.add(vec{-2.5, 0}), true)
	source.Mod = "overgrowth"
	v := g.createAt(0, "ore", q, true)
	v.HP, v.MaxHP, v.oreCluster = 540, 540, v.ID
	g.iris.veins = []*actor{v}
	h := g.createAt(iris.ID, "hq", q.add(vec{3, 0}), true)
	g.growStandardSlime(ostov)
	stage3Refresh(g)
	k := irisGrantKey{iris.ID, v.ID}
	g.irisHQReady(h, false)
	g.reveal()
	if !g.iris.pending[k] || g.iris.granted[k] || g.legalSiphon(iris, h, v, v.ID) {
		t.Fatal("hostile slime did not block grant")
	}
	before := iris.ore
	if g.Command(iris.ID, Command{Op: "train", Kind: siphonKind, IDs: []int{h.ID}, Target: v.ID}) == nil || iris.ore != before {
		t.Fatal("paid siphon allowed")
	}
	source.HP = 0
	g.removeDead()
	g.reveal()
	if !g.iris.pending[k] || g.iris.dirty {
		t.Fatal("initial death retry incorrectly grants")
	}
	// No movement/sight changes: expiration itself must wake the pending right.
	for i := 1; i <= slimeFadeMax; i++ {
		g.tick += Hz
		g.growStandardSlime(ostov)
		g.reveal()
		if i < slimeFadeMin && !g.iris.pending[k] {
			t.Fatal("granted before fade")
		}
	}
	if g.iris.pending[k] || !g.iris.granted[k] || iris.ore != before {
		t.Fatal("fade didn't wake entitlement")
	}
	count := 0
	for _, u := range irisStructures(g, iris.ID, siphonKind) {
		if u.siphonOre == v.ID {
			count++
			if u.Build != 0 || u.paidBuildCost != 0 {
				t.Fatal("not free foundation")
			}
		}
	}
	if count != 1 {
		t.Fatal("duplicated/no grant", count)
	}
	t.Log("Enemy overgrowth blocks both paid command and free grant; last hostile TTL expiry alone wakes legal pending right exactly once without charging")
}

func TestRecoverySlimeB2SeededTumorNoPerimeterBias(t *testing.T) {
	g, q := stage3Scene(t)
	q = g.world.center(g.world.cell(q))
	p := g.byPlayer[4]
	node := g.createAt(p.ID, "node", q, true)
	node.Mod = "tumors"
	g.tick = 1
	g.growStandardSlime(p)
	stage3Refresh(g)
	origin := g.world.cell(q)
	x, y := g.world.xy(origin)
	choose := func(seed uint64) int {
		g.seed = seed
		node.tumorNext = g.tick
		g.tryTumor(node)
		var u *actor
		for _, e := range g.solids {
			if e.Kind == tumorKind && e.tumorParent == node.ID && e.HP > 0 {
				u = e
				break
			}
		}
		if u == nil {
			t.Fatal("no seeded legal candidate")
		}
		i := g.world.cell(pos(u))
		ax, ay := g.world.xy(i)
		if absInt(x-ax)+absInt(y-ay) > node.growth || p.slime[i] == 0 || g.teamSight[p.Team][i] != 2 {
			t.Fatal("seeded illegal or foreign cell", i)
		}
		u.HP = 0
		g.removeDead()
		return i
	}
	a := choose(41)
	b := choose(41)
	if a != b {
		t.Fatal("non-replay-stable same seed/source/cycle", a, b)
	}
	unique := map[int]bool{}
	near, far := 99, 0
	for seed := uint64(1); seed <= 24; seed++ {
		i := choose(seed)
		unique[i] = true
		ax, ay := g.world.xy(i)
		d := absInt(x-ax) + absInt(y-ay)
		near = min(near, d)
		far = max(far, d)
	}
	if len(unique) < 2 || near >= far || far != node.growth {
		t.Fatal("biased perimeter or invariant seed", len(unique), near, far)
	}
	t.Logf("same seed/source/cycle repeats exact cell %d; 24 deterministic inputs selected %d distinct legal cells including depths %d..%d", a, len(unique), near, far)
}

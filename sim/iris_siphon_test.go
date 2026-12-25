package sim

import (
	"slices"
	"testing"
)

func irisMatch(t *testing.T) *Game {
	t.Helper()
	return New(Config{Seed: 17, Map: "dams", Mode: "teams", Objective: "elimination", Expanded: true, Players: []Player{{ID: 1, Team: 1, Faction: "prism"}, {ID: 2, Team: 2, Faction: "forge"}}})
}
func irisStructures(g *Game, owner int, kind string) []*actor {
	var a []*actor
	for _, e := range g.solids {
		if e.Kind == kind && e.Owner == owner && e.HP > 0 {
			a = append(a, e)
		}
	}
	return a
}
func TestIrisEconomyExtractionAndDepletion(t *testing.T) {
	for _, rich := range []bool{false, true} {
		g := irisMatch(t)
		p := g.byPlayer[1]
		ss := irisStructures(g, 1, siphonKind)
		if len(ss) != 1 || ss[0].Build != 1 || p.ore != 180 || ss[0].HP != 155 || ss[0].Shield != 155 {
			t.Fatal(ss, p.ore)
		}
		s := ss[0]
		v := g.alive(s.siphonOre)
		if v == nil || pos(v) != pos(s) || s.spec.Sight != 0 {
			t.Fatal("unbound source")
		}
		v.HP = 20
		v.rich = rich
		period := 34
		if rich {
			period = 25
		}
		for i := 1; i < period; i++ {
			g.Step()
		}
		if p.ore != 180 {
			t.Fatal("early credit")
		}
		g.Step()
		if p.ore != 198 || p.mined != 18 || v.HP != 2 {
			t.Fatal("missed first debit", p.ore, p.mined, v.HP)
		}
		for range period {
			g.Step()
		}
		if p.ore != 200 || v.HP != 0 || p.mined != 20 {
			t.Fatal("terminal partial", p.ore, v.HP)
		}
		for range period {
			g.Step()
		}
		if p.ore != 200 {
			t.Fatal("infinite credit")
		}
	}
}
func TestIrisGrantsEventsAndConstruction(t *testing.T) {
	g := irisMatch(t)
	p := g.byPlayer[1]
	h := g.alive(p.hq)
	homeCluster := g.localCluster(h)
	g.irisHQReady(h, false)
	g.reveal()
	original := irisStructures(g, 1, siphonKind)[0]
	original.HP = 0
	g.removeDead()
	g.irisHQReady(h, false)
	g.reveal()
	if len(irisStructures(g, 1, siphonKind)) != 0 || !g.iris.granted[irisGrantKey{1, homeCluster}] {
		t.Fatal("same patch granted twice")
	}
	// Ready a second HQ at an entirely new location, with all available
	// sites occupied. Death of the blocker (not a new order) releases the right.
	var exp, vein *actor
	for _, v := range g.iris.veins {
		if v.oreCluster != homeCluster && distance(pos(v), p.home) > 21 && distance(pos(v), g.byPlayer[2].home) > 21 {
			candidate := pos(v).add(vec{3, 0})
			if g.clearAt(candidate, 1.25, 0, true) && g.world.terrainFits(pos(v), siphonSpec.Radius) {
				exp = g.createAt(1, "hq", candidate, false)
				vein = v
				break
			}
		}
	}
	if exp == nil {
		t.Fatal("test map has no expansion")
	}
	// Authored expansions now have several eligible veins in one cluster.
	// Block the entire cluster to test that the right remains pending,
	// then remove precisely the intended blocker as before.
	cluster := g.localCluster(exp)
	if cluster == 0 || cluster != vein.oreCluster {
		t.Fatal("expansion fixture did not select its vein cluster", cluster, vein.oreCluster)
	}
	var blocker *actor
	for _, v := range g.iris.veins {
		if v.HP > 0 && v.oreCluster == cluster {
			b := g.createAt(2, "depot", pos(v), true)
			if v.ID == vein.ID {
				blocker = b
			}
		}
	}
	if blocker == nil {
		t.Fatal("missing blocker")
	}
	exp.started = true
	exp.Build = .9995
	g.stepBuild(exp)
	g.reveal()
	k := irisGrantKey{1, g.localCluster(exp)}
	if !g.iris.pending[k] || g.iris.granted[k] || len(irisStructures(g, 1, siphonKind)) != 0 {
		t.Fatal("unavailable right was spent", k)
	}
	for range 4 {
		g.reveal()
	}
	if g.iris.dirty {
		t.Fatal("idle reveal polled pending rights")
	}
	blocker.HP = 0
	g.removeDead()
	g.reveal()
	ss := irisStructures(g, 1, siphonKind)
	if len(ss) != 1 || ss[0].Build != 0 || ss[0].HP != 31 || ss[0].Shield != 31 || ss[0].siphonOre != vein.ID || !g.iris.granted[k] || g.iris.pending[k] {
		t.Fatal("event did not create exactly one free foundation", k, ss)
	}
	s := ss[0]
	before := p.ore
	if err := g.Command(p.ID, Command{Op: "cancel", IDs: []int{s.ID}}); err != nil || p.ore != before {
		t.Fatal("unpaid cancel gave salt")
	}
	g.removeDead()
	exp.HP = 0
	g.removeDead()
	rebuilt := g.createAt(1, "hq", pos(exp), true)
	g.irisHQReady(rebuilt, false)
	g.reveal()
	if len(irisStructures(g, 1, siphonKind)) != 0 {
		t.Fatal("rebuilt HQ recreated grant")
	}
}
func TestIrisPaidOrderLegalityAndWorkers(t *testing.T) {
	g := irisMatch(t)
	p := g.byPlayer[1]
	h := g.alive(p.hq)
	c := g.localCluster(h)
	v := g.nearestSiphon(p, h, c)
	if v == nil {
		t.Fatal("no free local vein")
	}
	command := Command{Op: "train", IDs: []int{h.ID}, Kind: siphonKind, Target: v.ID}
	before := p.ore
	w := firstActor(g, 1, "worker")
	if w.ord.kind == "mine" {
		t.Fatal("starter miner")
	}
	for _, op := range []string{"mine", "deliver"} {
		for _, queue := range []bool{false, true} {
			if g.Command(1, Command{Op: op, IDs: []int{w.ID}, Target: v.ID, Append: queue}) == nil {
				t.Fatal(op, queue)
			}
		}
	}
	if g.Command(1, Command{Op: "rally", IDs: []int{h.ID}, X: v.X, Y: v.Y, Target: v.ID}) == nil {
		t.Fatal("rally mining accepted")
	}
	if g.nearestAutomaticOre(w) != nil || g.nearestOre(w, false) != nil {
		t.Fatal("implicit mining restored")
	}
	if err := g.Command(1, command); err != nil {
		t.Fatal(err)
	}
	ss := irisStructures(g, 1, siphonKind)
	s := ss[1]
	if len(ss) != 2 || p.ore != before-100 || s.HP != 31 || s.Shield != 31 || s.Build != 0 || len(h.queue) > 0 {
		t.Fatal("paid foundation")
	}
	if g.Command(1, command) == nil || p.ore != before-100 {
		t.Fatal("duplicate site")
	}
	// Wrong cluster inside radius: immutable cluster, not all veins around HQ.
	v2 := g.nearestSiphon(p, h, c)
	if v2 == nil {
		t.Fatal("test needs third local vein")
	}
	v2.oreCluster++
	command.Target = v2.ID
	if g.Command(1, command) == nil {
		t.Fatal("foreign cluster accepted")
	}
	sc := g.byPlayer[2]
	w2 := firstActor(g, sc.ID, "worker")
	if g.nearestAutomaticOre(w2) == nil {
		t.Fatal("other race mining broken")
	}
	// Create an in-progress ordinary Iris structure and progress via its worker.
	q := pos(w).add(vec{1, 0})
	b := g.createAt(1, "node", q, false)
	w.ord = order{kind: "build", target: b.ID}
	g.stepBuild(b)
	if b.Build <= 0 || !b.started || w.ord.kind == "mine" {
		t.Fatal("builder cast/resume")
	}
	for range 14*Hz - 1 {
		g.stepBuild(s)
	}
	if s.Build >= 1 {
		t.Fatal("free instant progression")
	}
	g.stepBuild(s)
	if s.Build != 1 || s.HP != 155 || s.Shield != 155 {
		t.Fatal("wrong 14s final", s.Build, s.HP, s.Shield)
	}
	s.Shield = 110
	g.delayBuildingShield(s)
	g.tick += 10*Hz - 1
	g.rechargeBuilding(s)
	if s.Shield != 110 {
		t.Fatal("early regen")
	}
	g.tick++
	g.rechargeBuilding(s)
	if s.Shield != 117 {
		t.Fatal("shield regen", s.Shield)
	}
}
func TestIrisGateLiveLinksAndPaidFallback(t *testing.T) {
	g := irisMatch(t)
	p := g.byPlayer[1]
	hq := g.alive(p.hq)
	q := g.world.middle().add(vec{0, -34})
	yard := g.createAt(1, "yard", pos(hq).add(vec{0, 6}), true)
	gate := g.createAt(1, "lab", q, true)
	s := g.createAt(1, siphonKind, q.add(vec{1, 0}), true)
	g.createAt(2, "depot", q.add(vec{2, 0}), true)
	if g.liveIrisLink(gate) || g.liveIrisLink(s) {
		t.Fatal("Siphon/enemy linked")
	}
	neighbor := g.createAt(1, "node", q.add(vec{7, 0}), false)
	if g.liveIrisLink(gate) {
		t.Fatal("unfinished link")
	}
	neighbor.Build = 1
	if !g.liveIrisLink(gate) {
		t.Fatal("7m inclusive")
	}
	neighbor.X += .01
	if g.liveIrisLink(gate) {
		t.Fatal("exceeded link range")
	}
	neighbor.X -= .01
	gate.Mod = "gate"
	gate.Linked = true
	if err := g.Command(1, Command{Op: "train", Kind: "guard", IDs: []int{yard.ID}}); err != nil {
		t.Fatal(err)
	}
	neighbor.HP = 0
	yard.queue[0].done = yard.queue[0].ticks - 1
	g.stepTraining(yard)
	unit := firstActor(g, 1, "guard")
	if unit == nil || distance(pos(unit), pos(yard)) > 5 || p.ore != 90 || len(yard.queue) > 0 {
		t.Fatal("paid guard teleported or refunded")
	}
	if !slices.Equal(g.produces(p, "hq"), []string{"worker", siphonKind}) {
		t.Fatal("hq tree")
	}
}
func TestIrisStartAllBoards(t *testing.T) {
	for _, name := range []string{"ring", "delta", "quarry", "dams", "reservoir"} {
		for _, seed := range []int64{0, 1, 7, 512} {
			g := New(Config{Seed: seed, Map: name, Mode: "teams", Objective: "elimination", Expanded: true, Players: []Player{{ID: 1, Team: 1, Faction: "prism"}, {ID: 2, Team: 2, Faction: "prism"}}})
			if g == nil {
				t.Fatal(name)
			}
			for _, p := range g.players {
				if len(irisStructures(g, p.ID, siphonKind)) != 1 {
					t.Fatal("missing starter", name, seed, p.ID)
				}
			}
		}
	}
}
func TestIrisPortalBlockedTransferAndDeath(t *testing.T) {
	g := irisMatch(t)
	h := g.alive(g.byPlayer[1].hq)
	yard := g.createAt(1, "yard", pos(h).add(vec{0, 6}), true)
	// Remote gate, far from the producer. Find a genuinely clear room
	// rather than painting over the authored immutable contact geometry.
	// Keep enough space for the blocking 9x9 field, the link, and the
	// authoritative free-spot search without changing actual map physics.
	q := vec{}
	mid := g.world.middle()
	for y := -28; y <= 28 && q == (vec{}); y++ {
		for x := -28; x <= 28; x++ {
			at := g.world.center(g.world.cell(mid.add(vec{float64(x), float64(y)})))
			if distance(at, pos(yard)) < 20 || !g.world.buildTerrainFits(at, 7.5) || !g.clearAt(at, 7.5, 0, true) {
				continue
			}
			nearStation := false
			for _, relay := range g.stations {
				nearStation = nearStation || distance(at, pos(relay)) < 7.5+relay.spec.Radius
			}
			if !nearStation {
				q = at
				break
			}
		}
	}
	if q == (vec{}) {
		t.Fatal("no genuinely clear remote gate room on the authored map")
	}
	gate := g.createAt(1, "lab", q, true)
	link := g.createAt(1, "depot", q.add(vec{6, 0}), true)
	_ = link
	g.createAt(1, "lab", pos(yard).add(vec{0, 2}), true).Mod = "gate"
	if err := g.Command(1, Command{Op: "special", Kind: "gate", IDs: []int{gate.ID}}); err != nil {
		t.Fatal(err)
	}
	gates := 0
	for _, e := range g.solids {
		if e.Owner == 1 && e.Mod == "gate" {
			gates++
		}
	}
	if gates != 1 || gate.Mod != "gate" {
		t.Fatal("exclusive gate")
	}
	cmd := Command{Op: "train", Kind: "guard", IDs: []int{yard.ID}}
	if err := g.Command(1, cmd); err != nil {
		t.Fatal(err)
	}
	yard.queue[0].done = yard.queue[0].ticks - 1
	var obstacles []*actor
	for x := -4; x <= 4; x++ {
		for y := -4; y <= 4; y++ {
			obstacles = append(obstacles, g.createAt(2, "depot", q.add(vec{float64(x), float64(y)}), true))
		}
	}
	g.stepTraining(yard)
	if len(yard.queue) != 1 || yard.queue[0].done != yard.queue[0].ticks || firstActor(g, 1, "guard") != nil {
		t.Fatal("blocked gate did not wait")
	}
	gate.HP = 0
	g.stepTraining(yard)
	first := firstActor(g, 1, "guard")
	if first == nil || distance(pos(first), pos(yard)) > 5 || len(yard.queue) != 0 || g.byPlayer[1].ore != 90 {
		t.Fatal("lost gate paid fallback")
	}
	for _, e := range obstacles {
		e.HP = 0
	}
	gate2 := g.createAt(1, "lab", q, true)
	gate2.Mod = "gate"
	if !g.liveIrisLink(gate2) {
		t.Fatal("open remote site")
	}
	if err := g.Command(1, cmd); err != nil {
		t.Fatal(err)
	}
	yard.queue[0].done = yard.queue[0].ticks - 1
	g.stepTraining(yard)
	count := 0
	for _, e := range g.actors {
		if e.HP > 0 && e.Owner == 1 && e.Kind == "guard" && distance(pos(e), q) < 4 {
			count++
		}
	}
	if count != 1 || distance(pos(first), pos(yard)) > 5 {
		t.Fatal("ready moved / missing new exit", count)
	}
	g.byPlayer[1].ore = 60
	if err := g.Command(1, Command{Op: "train", Kind: "worker", IDs: []int{h.ID}}); err != nil {
		t.Fatal(err)
	}
	h.queue[0].done = h.queue[0].ticks - 1
	g.stepTraining(h)
	worker := g.actors[len(g.actors)-1]
	if worker.Kind != "worker" || distance(pos(worker), pos(h)) > 5 || worker.ord.kind == "mine" {
		t.Fatal("worker teleported/mining")
	}
}
func TestIrisNearestAndIndependentSharedCluster(t *testing.T) {
	g := New(Config{Seed: 0, Map: "dams", Mode: "teams", Objective: "elimination", Expanded: true, Players: []Player{{ID: 1, Team: 1, Faction: "prism"}, {ID: 2, Team: 2, Faction: "prism"}}})
	p := g.byPlayer[1]
	h := g.alive(p.hq)
	k := g.localCluster(h)
	b := g.byPlayer[2]
	h2 := g.alive(b.hq)
	// No hidden-ID oracle, even for an authenticated player of the correct race.
	hidden := g.nearestSiphon(b, h2, g.localCluster(h2))
	c := Command{Op: "train", Kind: "siphon", IDs: []int{h.ID}, Target: hidden.ID}
	hiddenErr := g.Command(1, c)
	c.Target = 0
	invalidErr := g.Command(1, c)
	if hiddenErr == nil || invalidErr == nil || hiddenErr.Error() != invalidErr.Error() {
		t.Fatal("private occupancy error leaked")
	}
	// Second player's independently acquired entitlement in the first player's
	// cluster can use a remaining free vein, never the existing extractor.
	ext := g.createAt(2, "hq", pos(h).add(vec{0, 3}), true)
	g.reveal()
	want := g.nearestSiphon(b, ext, k)
	if want == nil {
		t.Fatal("no free vein")
	}
	g.irisHQReady(ext, false)
	g.reveal()
	other := irisStructures(g, 2, siphonKind)
	if len(other) != 2 || other[1].siphonOre != want.ID || !g.iris.granted[irisGrantKey{2, k}] || !g.iris.granted[irisGrantKey{1, k}] {
		t.Fatal("cluster ownership/nearest", other)
	}
	for _, v := range g.iris.veins {
		if v != want && g.legalSiphon(b, ext, v, k) && distance(pos(ext), pos(v))+1e-8 < distance(pos(ext), pos(want)) {
			t.Fatal("missed nearer legal vein")
		}
	}
}

// The only unclaimed expansion vein has clear ground but is outside the
// completed HQ's ordinary sight. Other starting armies are out of this
// fixture; a stationary source alone must make the right legal.
func irisHiddenExpansion(t *testing.T) (*Game, *actor, *actor, irisGrantKey) {
	t.Helper()
	g := New(Config{Seed: 17, Map: "dams", Mode: "teams", Objective: "elimination", Expanded: true, Players: []Player{{ID: 1, Team: 1, Faction: "prism"}, {ID: 2, Team: 1, Faction: "drift"}, {ID: 3, Team: 2, Faction: "forge"}, {ID: 4, Team: 2, Faction: "forge"}}})
	for _, e := range g.actors {
		if e.Kind != "hq" {
			e.HP = 0
		}
	}
	g.removeDead()
	q := g.world.center(g.world.cell(g.world.middle()))
	fixtureOpenPatch(g, q, 20)
	for i, p := range g.players {
		h := g.alive(p.hq)
		if h == nil {
			t.Fatal("missing remote home", p.ID)
		}
		remote := g.world.center(g.world.idx(2+5*i, 2))
		h.X, h.Y = remote.x, remote.y
	}
	g.grid.dirty = true
	v := g.createAt(0, "ore", q, true)
	v.HP, v.MaxHP, v.oreCluster = 540, 540, v.ID
	g.iris.veins = []*actor{v}
	h := g.createAt(1, "hq", q.add(vec{14, 0}), true)
	k := irisGrantKey{1, v.ID}
	return g, h, v, k
}

func TestIrisGrantFromStationaryAlliedPulse(t *testing.T) {
	g, h, v, k := irisHiddenExpansion(t)
	lab := g.createAt(2, "lab", pos(v).add(vec{-11, 0}), true)
	original := pos(lab)
	g.tick = 8*Hz - 3
	g.irisHQReady(h, false)
	g.reveal()
	if !g.iris.pending[k] || g.iris.granted[k] || g.iris.dirty || g.canSee(g.byPlayer[1], v) {
		t.Fatal("ordinary allied vision unexpectedly eligible", g.iris)
	}
	for range 2 {
		g.Step()
		if !g.iris.pending[k] || g.iris.dirty {
			t.Fatal("unlit idle step polled or spent entitlement")
		}
	}
	g.Step() // allied pulse at the eight-second boundary
	ss := irisStructures(g, 1, siphonKind)
	if g.tick != 8*Hz || pos(lab) != original || !g.iris.granted[k] || g.iris.pending[k] || len(ss) != 1 || ss[0].siphonOre != v.ID || ss[0].Build != 0 {
		t.Fatal("stationary pulse missed grant", g.tick, ss)
	}
	if g.canSee(g.byPlayer[3], ss[0]) {
		t.Fatal("allied pulse disclosed site to enemy")
	}
	for range 8 * Hz {
		g.Step()
	}
	if len(irisStructures(g, 1, siphonKind)) != 1 || g.iris.dirty || len(irisStructures(g, 2, siphonKind)) != 0 {
		t.Fatal("later pulse created duplicate or ally's siphon")
	}
}

func TestIrisGrantFromCompletedObserverResearch(t *testing.T) {
	g, h, v, k := irisHiddenExpansion(t)
	o := g.createAt(1, "observer", pos(v).add(vec{-13, 0}), true)
	o.still = 2 * Hz
	original := pos(o)
	g.createAt(1, "yard", pos(h).add(vec{0, 4}), true)
	g.irisHQReady(h, false)
	g.reveal()
	if !g.iris.pending[k] || g.iris.granted[k] || g.iris.dirty || g.siteInSight(g.byPlayer[1], pos(v), siphonSpec.Radius) {
		t.Fatal("base radius unexpectedly covers complete footprint")
	}
	if err := g.Command(1, Command{Op: "tech", Kind: "deep_sight"}); err != nil {
		t.Fatal(err)
	}
	for range 20*Hz - 1 {
		g.Step()
		if g.iris.dirty || !g.iris.pending[k] {
			t.Fatal("uncompleted research consumed or polled pending", g.tick)
		}
	}
	g.Step() // completion after firing phase, before completed reveal
	ss := irisStructures(g, 1, siphonKind)
	if pos(o) != original || !g.byPlayer[1].research.complete || !g.iris.granted[k] || g.iris.pending[k] || len(ss) != 1 || ss[0].siphonOre != v.ID {
		t.Fatal("stationary research completion missed grant", g.tick, ss)
	}
	for range 2 {
		g.reveal()
		g.Step()
	}
	if g.iris.dirty || len(irisStructures(g, 1, siphonKind)) != 1 {
		t.Fatal("research granted again on repeated frames")
	}
}

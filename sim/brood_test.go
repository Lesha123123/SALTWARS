package sim

import (
	"slices"
	"testing"
)

func stepBroodFixture(g *Game, h *actor) {
	g.stepBrood(h)
	for _, u := range g.broodChildren[h.ID] {
		if u.HP > 0 && u.Kind == cocoonKind {
			g.stepBroodBody(u)
		}
	}
}
func TestRecoveryBroodLocalClockConcurrentAndRefund(t *testing.T) {
	g, q := stage3Scene(t)
	p := g.byPlayer[4]
	p.ore = 1000
	h := g.alive(p.hq)
	if g.freeBroodCount(h) != 2 {
		t.Fatal("starting larvae", g.freeBroodCount(h))
	}
	next := g.createAt(p.ID, "hq", q, true)
	if g.freeBroodCount(next) != 0 {
		t.Fatal("new nest gets bonus larvae")
	}
	train := Command{Op: "train", IDs: []int{h.ID}, Kind: "worker"}
	pop0, _ := g.used(p.ID)
	series := train
	series.Count = 3
	if g.Command(p.ID, series) == nil || p.ore != 1000 || g.freeBroodCount(h) != 2 {
		t.Fatal("atomic reject")
	}
	fieldCmd(t, g, p.ID, train)
	fieldCmd(t, g, p.ID, train)
	if g.freeBroodCount(h) != 0 || p.ore != 900 || len(g.broodJobs(h)) != 2 {
		t.Fatal("immediate local debit")
	}
	if v, _ := g.used(p.ID); v != pop0+2 {
		t.Fatal("missing reserved supply", v)
	}
	wrong := train
	wrong.IDs = []int{next.ID}
	if g.Command(p.ID, wrong) == nil || g.Command(p.ID, train) == nil {
		t.Fatal("future larva queued")
	}
	g.Step()
	if g.broodJobs(h)[0].done != 1 || g.broodJobs(h)[1].done != 1 {
		t.Fatal("projects not concurrent", g.broodJobs(h))
	}
	cancel := Command{Op: "cancel", IDs: []int{h.ID}, Target: g.broodJobs(h)[0].id}
	fieldCmd(t, g, p.ID, cancel)
	if p.ore != 950 || g.freeBroodCount(h) != 0 || len(g.broodJobs(h)) != 1 || g.Command(p.ID, cancel) == nil {
		t.Fatal("refund not full exactly once")
	}
	if v, _ := g.used(p.ID); v != pop0+1 {
		t.Fatal("reservation not released")
	}
	for range 108 {
		stepBroodFixture(g, h)
		stepBroodFixture(g, next)
	}
	if g.freeBroodCount(h) != 0 || g.freeBroodCount(next) != 0 || len(g.broodJobs(h)) != 0 {
		t.Fatal("wrong 109th tick birth or delayed ready", g.freeBroodCount(h), g.freeBroodCount(next), len(g.broodJobs(h)))
	}
	stepBroodFixture(g, h)
	stepBroodFixture(g, next)
	if g.freeBroodCount(h) != 1 || g.freeBroodCount(next) != 1 {
		t.Fatal("110th tick birth", g.freeBroodCount(h), g.freeBroodCount(next))
	}
	for range 220 {
		stepBroodFixture(g, next)
	}
	if g.freeBroodCount(next) != 3 {
		t.Fatal("regular stock cap")
	}
	series.IDs = []int{next.ID}
	fieldCmd(t, g, p.ID, series)
	stepBroodFixture(g, next)
	if len(g.broodJobs(next)) != 3 || g.freeBroodCount(next) != 0 {
		t.Fatal("three actual simultaneous jobs")
	}
	for _, o := range g.broodJobs(next) {
		if o.done != 1 {
			t.Fatal("tail waiting", o)
		}
	}
	next.Mod = "mother"
	next.Morph = 1
	before := next.broodProgress
	stepBroodFixture(g, next)
	if next.broodProgress != before || g.broodJobs(next)[2].done != 2 {
		t.Fatal("morph altered paid projects or produced larva")
	}
	next.Morph = 0
	next.broodProgress = 0
	for range 94 {
		stepBroodFixture(g, next)
	}
	if g.freeBroodCount(next) != 0 {
		t.Fatal("early Pra birth")
	}
	stepBroodFixture(g, next)
	if g.freeBroodCount(next) != 1 {
		t.Fatal("late Pra birth")
	}
	for range 95 * 8 {
		stepBroodFixture(g, next)
	}
	if g.freeBroodCount(next) != 6 {
		t.Fatal("Pra cap")
	}
	fieldCmd(t, g, p.ID, series)
	fieldCmd(t, g, p.ID, series)
	if g.freeBroodCount(next) != 0 || len(g.broodJobs(next)) != 6 {
		t.Fatal("six paid simultaneous projects")
	}
	stepBroodFixture(g, next)
	for _, o := range g.broodJobs(next) {
		if o.done != 1 {
			t.Fatal("sixth job waiting", o)
		}
	}
	t.Log("2/3 starting, 0/3 new, paid at once, local no-borrow; concurrent 3 and 6; 100% cancel/no larva, exact 110/95 tick birth, cap 3/6, paid progression during morph")
}

func TestRecoveryBroodTreeSymbiosisAndPairs(t *testing.T) {
	g, q := stage3Scene(t)
	p := g.byPlayer[4]
	p.ore = 2000
	h := g.createAt(p.ID, "hq", q, true)
	for range 3 {
		if g.spawnLarva(h) == nil {
			t.Fatal("physical fixture larva did not fit")
		}
	}
	if !slices.Equal(g.produces(p, "hq"), []string{"worker"}) || len(g.produces(p, "yard")) != 0 {
		t.Fatal("initial tree")
	}
	if g.canTrain(p, "hq", "guard") || g.canTrain(p, "hq", bastionShield) {
		t.Fatal("individual pair combatants")
	}
	ally := g.createAt(2, "yard", q.add(vec{10, 0}), true)
	own1 := g.createAt(p.ID, "yard", q.add(vec{6, 0}), true)
	own2 := g.createAt(p.ID, "yard", q.add(vec{-6, 0}), false)
	own1.Build = .8
	if g.canTrain(p, "hq", "scout") || g.canTrain(p, "hq", "borer") {
		t.Fatal("foreign/incomplete gate")
	}
	own1.Build = 1
	own2.Build = 1
	own2.Mod = "hatch"
	own2.Morph = 2
	if !g.canTrain(p, "hq", "scout") || !g.canTrain(p, "hq", "borer") || g.canTrain(p, "hq", spiderPair) {
		t.Fatal("yard and unfinished morph gates")
	}
	for _, ids := range [][]int{nil, {ally.ID}, {own1.ID, own2.ID}} {
		if g.Command(p.ID, Command{Op: "tech", Kind: symbiosis.ID, IDs: ids}) == nil || p.ore != 2000 {
			t.Fatal("wrong source accepted")
		}
	}
	fieldCmd(t, g, p.ID, Command{Op: "tech", Kind: symbiosis.ID, IDs: []int{own2.ID}})
	if p.research.source != own2.ID || p.ore != 1890 {
		t.Fatal("not selected yard")
	}
	for range 199 {
		g.stepTechnologies()
	}
	if g.canTrain(p, "hq", bastionPair) {
		t.Fatal("research completed early")
	}
	g.stepTechnologies()
	if !g.canTrain(p, "hq", bastionPair) || !p.research.complete {
		t.Fatal("permanent unlock absent")
	}
	// Morph must complete before paid spider pair starts.
	own2.Morph = 0
	fieldCmd(t, g, p.ID, Command{Op: "train", Kind: spiderPair, IDs: []int{h.ID}})
	fieldCmd(t, g, p.ID, Command{Op: "train", Kind: bastionPair, IDs: []int{h.ID}})
	if g.freeBroodCount(h) != 1 || p.ore != 1570 {
		t.Fatal("one larva each; exact paired price", g.freeBroodCount(h), p.ore)
	}
	// Paid results survive loss of a tech gate, but new spider pairs do not.
	own1.HP, own2.HP = 0, 0
	if g.canTrain(p, "hq", spiderPair) || !g.canTrain(p, "hq", bastionPair) {
		t.Fatal("gate loss")
	}
	popBefore, _ := g.used(p.ID)
	before := p.made
	for range 129 {
		stepBroodFixture(g, h)
	}
	if p.made != before {
		t.Fatal("pair released early")
	}
	stepBroodFixture(g, h)
	if p.made != before+2 || len(g.broodJobs(h)) != 1 || g.broodJobs(h)[0].kind != bastionPair {
		t.Fatal("two spiders not atomic")
	}
	for range 150 {
		stepBroodFixture(g, h)
	}
	if p.made != before+4 || len(g.broodJobs(h)) != 0 {
		t.Fatal("Zveno didn't release")
	}
	if pop, _ := g.used(p.ID); pop != popBefore {
		t.Fatal("double supply", pop, popBefore)
	}
	var guard, shield *actor
	for _, u := range g.actors {
		if u.Owner == p.ID {
			if u.Kind == "guard" {
				guard = u
			}
			if u.Kind == bastionShield {
				shield = u
			}
		}
	}
	if guard == nil || shield == nil || guard.partner != shield.ID || shield.partner != guard.ID {
		t.Fatal("reciprocal pair not restored")
	}
	node := g.createAt(p.ID, "node", q.add(vec{0, 7}), true)
	lab := g.createAt(p.ID, "lab", q.add(vec{0, -7}), true)
	if !g.canTrain(p, "hq", "nurse") || !g.canTrain(p, "hq", "heavy") || g.canTrain(p, "yard", "heavy") {
		t.Fatal("late gates")
	}
	node.HP, lab.HP = 0, 0
	if g.canTrain(p, "hq", "heavy") || g.canTrain(p, "hq", "nurse") {
		t.Fatal("lost late gate")
	}
	// Private fields even when enemy actually has legal sight of this HQ.
	g.createAt(1, "scout", q.add(vec{4, 0}), true)
	stage3Refresh(g)
	var own, enemy Entity
	for _, e := range g.View(p.ID).Entities {
		if e.ID == h.ID {
			own = e
		}
	}
	for _, e := range g.View(1).Entities {
		if e.ID == h.ID {
			enemy = e
		}
	}
	if enemy.ID == 0 || enemy.LarvaCapacity != 0 || enemy.Larvae != 0 || enemy.LarvaProgress != 0 || len(enemy.Orders) > 0 || own.LarvaCapacity != 3 {
		t.Fatal("private view leak", own, enemy)
	}
	t.Log("Selected second mutated Yard, cost110/200 ticks, independence from mutation, permanent Zveno after Yard death; paid pair survives lost gate, atomic real 2+2 releases, reciprocal cover, supply unchanged and visible enemy lacks private fields")
}

func TestRecoveryBroodExactOracle(t *testing.T) {
	want := map[string]struct {
		cost           int
		sec            float64
		pop            int
		dep, mod, tech string
	}{
		"worker": {50, 10, 1, "", "", ""}, "scout": {60, 13, 1, "yard", "", ""}, "borer": {120, 13, 2, "yard", "", ""},
		bastionPair: {210, 28, 3, "", "", symbiosis.ID}, "nurse": {120, 16, 2, "node", "", ""}, "heavy": {230, 25, 3, "lab", "", ""}, spiderPair: {110, 13, 2, "yard", "hatch", ""},
	}
	rules := StandardRules()
	doc := Encyclopedia("brood-a")
	by := map[string]*EncyclopediaEntry{}
	for _, e := range doc.Entries {
		by[e.ID] = e
	}
	defs := rules.Production[BastionFaction]["hq"]
	if len(defs) != len(want) || len(rules.Sites[BastionFaction]["yard"].Produces) != 0 {
		t.Fatal("tree")
	}
	for _, d := range defs {
		w, ok := want[d.Kind]
		if !ok || d.Site != w.dep || d.Mod != w.mod || d.Research != w.tech {
			t.Fatal("wrong gate", d)
		}
		s := rules.Rosters[BastionFaction][d.Kind]
		e := by["bastion:"+d.Kind]
		if s.Cost != w.cost || s.Seconds != w.sec || s.Pop != w.pop || e.Stats["cost"] != w.cost || e.Stats["time"] != w.sec || e.Stats["pop"] != w.pop || e.Stats["larvaCost"] != 1 || !slices.Equal(e.Producers, []string{"bastion:hq"}) {
			t.Fatal("oracle mismatch", d.Kind, s, e)
		}
		for _, dep := range []string{w.dep, w.mod, w.tech} {
			if dep != "" {
				ok := false
				for _, req := range e.Requirements {
					if req.EntryID == "bastion:"+dep {
						ok = true
					}
				}
				if !ok {
					t.Fatal("guide missing gate", dep)
				}
			}
		}
	}
	h := by["bastion:hq"]
	m := by["bastion:mother"]
	tech := by["bastion:bastion_symbiosis"]
	if h.Stats["larvaCapacity"] != 3 || h.Stats["larvaInitial"] != 2 || h.Stats["larvaBirth"] != 11. || h.Stats["queueSize"] != nil || m.Stats["larvaCapacity"] != 6 || m.Stats["larvaBirth"] != 9.5 || tech.Stats["cost"] != 110 || tech.Stats["time"] != 20 || !slices.Equal(tech.Producers, []string{"bastion:yard"}) || !slices.Equal(by["bastion:hatch"].Produces, []string{"bastion:spider_pair"}) {
		t.Fatal("larva and research export", h, m, tech)
	}
	if !slices.Equal(by["bastion:spider_pair"].Produces, []string{"bastion:scout"}) {
		t.Fatal("pair output")
	}
	t.Log("7 independent Ostov tree records and price/time/pop/dependencies match retained oracle; actual Matka/Pra/tech/production guide stats")
}

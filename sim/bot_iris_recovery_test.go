package sim

import "testing"

func TestRecoveryIrisBotDepletionExpansionAndPaidIncome(t *testing.T) {
	g := irisMatch(t)
	p := g.byPlayer[1]
	oldHome := g.alive(p.hq)
	oldK := g.localCluster(oldHome)
	oldSiphon := irisStructures(g, p.ID, siphonKind)[0]
	var workers []*actor
	for _, e := range g.actors {
		if e.Owner == p.ID && e.Kind == "worker" {
			workers = append(workers, e)
		}
	}
	if len(workers) != 3 || p.ore != 180 {
		t.Fatal("not real starting economy")
	}
	// Normal worker build command, exact paid cost, not a fixture-created HQ.
	g.botPlace(p, workers, "yard", p.home, g.world.middle().sub(p.home).unit())
	yardCost := g.spec(p, "yard").Cost
	if p.spent != yardCost || p.ore != 180-yardCost {
		t.Fatal("yard not ordinarily paid")
	}
	var ready bool
	// Budget the fixture from the real ordinary Siphon batches at the
	// approved new price of the HQ, rather than the old 500-tick limit.
	needed := max(0, g.spec(p, "hq").Cost+30-p.ore)
	maxTicks := ((needed+siphonBatch-1)/siphonBatch + 1) * workTicks
	for range maxTicks {
		g.Step()
		for _, e := range irisStructures(g, p.ID, "yard") {
			ready = ready || e.Build >= 1
		}
		if ready && p.ore >= g.spec(p, "hq").Cost+30 {
			break
		}
	}
	if !ready || p.ore < g.spec(p, "hq").Cost+30 {
		t.Fatal("no real fund accumulation", ready, p.ore, p.mined)
	}
	// Shorten the actual local stock in this one fixture. Let normal
	// extraction consume the last 18; do not inject salt or create HQs.
	for _, v := range g.iris.veins {
		if v.oreCluster == oldK {
			if v.ID == oldSiphon.siphonOre {
				v.HP = 18
			} else {
				v.HP = 0
			}
		}
	}
	mined0 := p.mined
	for range 34 {
		g.Step()
	}
	if p.mined != mined0+18 || g.alive(oldSiphon.siphonOre) != nil || g.alive(oldSiphon.ID) == nil {
		t.Fatal("depletion not real", p.mined, mined0)
	}
	initialOre, spent0, mined0 := p.ore, p.spent, p.mined
	// Run the real bot scheduler with no manually observed distant units,
	// bonus salt, or direct HQ/site creation after depletion.
	p.Bot = true
	var newHQ, newSiphon *actor
	var paidPlan bool
	for range 1000 {
		g.Step()
		for _, e := range g.actors {
			if e.Owner == p.ID && e.Kind == "worker" && (e.ord.kind == "mine" || e.ord.kind == "mine-once" || e.ord.kind == "deliver" || e.cargo != 0) {
				t.Fatal("Iris bot restored worker mining")
			}
		}
		for _, q := range g.buildPlans {
			if q.owner == p.ID && q.kind == "hq" && !q.failed {
				paidPlan = true
			}
		}
		for _, e := range irisStructures(g, p.ID, "hq") {
			if e.ID != oldHome.ID && e.Build >= 1 {
				newHQ = e
				break
			}
		}
		if newHQ != nil {
			for _, e := range irisStructures(g, p.ID, siphonKind) {
				if e.ID != oldSiphon.ID && e.paidBuildCost == 0 && e.Build >= 1 {
					newSiphon = e
					break
				}
			}
		}
		if newHQ != nil && newSiphon != nil && p.mined > mined0 {
			break
		}
	}
	if !paidPlan || newHQ == nil || newSiphon == nil || p.mined <= mined0 {
		t.Fatal("depleted bot did not restore actual income", g.tick, paidPlan, newHQ, newSiphon, initialOre, p.ore, p.mined, mined0)
	}
	k := g.localCluster(newHQ)
	v := g.alive(newSiphon.siphonOre)
	if k == oldK || k == 0 || v == nil || v.oreCluster != k || newHQ.paidBuildCost != g.spec(p, "hq").Cost || !g.iris.granted[irisGrantKey{p.ID, k}] || !g.iris.granted[irisGrantKey{p.ID, oldK}] || p.spent < spent0+g.spec(p, "hq").Cost {
		t.Fatal("wrong cluster or free HQ", k, oldK, newHQ.paidBuildCost)
	}
	if p.ore != initialOre+(p.mined-mined0)-(p.spent-spent0) {
		t.Fatal("unearned bot salt", p.ore, initialOre, p.mined-mined0, p.spent-spent0)
	}
	t.Logf("Actual Dams bot after terminal18 salt and retained spent Siphon: funds%d→%d, paid Исток%d at new cluster%d (old%d), free legal Siphon%d income+%d, ordinary cost%d, no worker mine", initialOre, p.ore, newHQ.ID, k, oldK, newSiphon.ID, p.mined-mined0, newHQ.paidBuildCost)
}

// Two built but exhausted shells used to permanently block the bot's
// target of two Siphons. This is a second small cost/eligibility case, not
// a timing study or a match balance run.
func TestRecoveryIrisBotReplacesSpentSiphons(t *testing.T) {
	g := irisMatch(t)
	p := g.byPlayer[1]
	home := g.alive(p.hq)
	k := g.localCluster(home)
	free := irisStructures(g, p.ID, siphonKind)[0]
	var workers []*actor
	for _, e := range g.actors {
		if e.Owner == p.ID && e.Kind == "worker" {
			workers = append(workers, e)
		}
	}
	g.botPlace(p, workers, "yard", p.home, g.world.middle().sub(p.home).unit())
	offer := g.nearestSiphon(p, home, k)
	if offer == nil {
		t.Fatal("no real second local vein")
	}
	for i := 0; i < 200 && p.ore < siphonSpec.Cost; i++ {
		g.Step()
	}
	if err := g.Command(p.ID, Command{Op: "train", IDs: []int{home.ID}, Kind: siphonKind, Target: offer.ID}); err != nil {
		t.Fatal(err)
	}
	var paid *actor
	for _, e := range irisStructures(g, p.ID, siphonKind) {
		if e.ID != free.ID {
			paid = e
		}
	}
	if paid == nil || paid.paidBuildCost != 100 {
		t.Fatal("missing paid source")
	}
	for range 500 {
		g.Step()
		if paid.Build >= 1 && p.ore >= 100 && g.readyGateSite(p, "yard") {
			break
		}
	}
	if paid.Build < 1 || p.ore < 100 || !g.readyGateSite(p, "yard") {
		t.Fatal("unfunded real opening")
	}
	for _, s := range []*actor{free, paid} {
		v := g.alive(s.siphonOre)
		if v == nil {
			t.Fatal("already depleted")
		}
		v.HP = 1
	}
	for range 34 {
		g.Step()
	}
	if g.alive(free.siphonOre) != nil || g.alive(paid.siphonOre) != nil || g.alive(free.ID) == nil || g.alive(paid.ID) == nil {
		t.Fatal("not two live spent shells")
	}
	replacement := g.nearestSiphon(p, home, k)
	if replacement == nil || replacement.ID == free.siphonOre || replacement.ID == paid.siphonOre {
		t.Fatal("no third legal free source")
	}
	startOre, startSpent, startMined := p.ore, p.spent, p.mined
	if startOre >= g.spec(p, "hq").Cost {
		t.Fatal("fixture should need local paid rescue", startOre)
	}
	p.Bot = true
	var next *actor
	for range 36 {
		g.Step()
		for _, s := range irisStructures(g, p.ID, siphonKind) {
			if s != free && s != paid {
				next = s
				break
			}
		}
		if next != nil {
			break
		}
	}
	if next == nil || next.paidBuildCost != 100 || g.localCluster(home) != k || next.siphonOre != replacement.ID || p.spent < startSpent+100 || p.ore != startOre+(p.mined-startMined)-(p.spent-startSpent) {
		t.Fatal("no real legal replacement", startOre, p.ore, next)
	}
	t.Logf("Two real depleted retained shells -> third paid100 local Siphon on eligible observed free vein%d, salt %d→%d", replacement.ID, startOre, p.ore)
}

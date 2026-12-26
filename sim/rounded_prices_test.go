package sim

import "testing"

// A narrow accounting witness: fixture buildings are ready, but every module
// and worker payment below uses the real command handler. All durations,
// eligibility and cancellation percentages remain the old rules.
func TestRoundedModuleAndWorkerPayment(t *testing.T) {
	g, q := stage3Scene(t)
	p := g.byPlayer[1]
	lab := g.createAt(p.ID, "lab", q, true)
	if lab.Build != 1 || StandardRules().MartenModuleCost != 80 || Catalog().MartenModuleCost != 0 {
		t.Fatal("module rule publication")
	}
	for i, mod := range []string{"line", "armor"} {
		yard := g.createAt(p.ID, "yard", q.add(vec{float64(3 + 4*i), 0}), true)
		cmd := Command{Op: "special", IDs: []int{yard.ID}, Kind: mod}
		p.ore = 79
		spent := p.spent
		if g.Command(p.ID, cmd) == nil || p.ore != 79 || p.spent != spent || yard.Mod != "" {
			t.Fatal("underfunded module accepted", mod)
		}
		p.ore = 80
		fieldCmd(t, g, p.ID, cmd)
		if p.ore != 0 || p.spent != spent+80 || yard.Mod != mod || g.Command(p.ID, cmd) == nil {
			t.Fatal("module cost or exclusivity changed", mod)
		}
	}
	// Ordinary worker cancellation returns exactly what was paid while
	// waiting; a started order still returns floor(75%).
	h := g.alive(p.hq)
	cmd := Command{Op: "train", IDs: []int{h.ID}, Kind: "worker"}
	p.ore = 49
	if g.Command(p.ID, cmd) == nil || p.ore != 49 || len(h.queue) != 0 {
		t.Fatal("49-salt worker accepted")
	}
	p.ore = 50
	spent, refunded := p.spent, p.refunded
	fieldCmd(t, g, p.ID, cmd)
	if p.ore != 0 || p.spent != spent+50 || h.queue[0].cost != 50 {
		t.Fatal("worker payment")
	}
	fieldCmd(t, g, p.ID, Command{Op: "cancel", IDs: []int{h.ID}, Target: h.queue[0].id})
	if p.ore != 50 || p.refunded != refunded+50 {
		t.Fatal("waiting worker cancellation full")
	}
	fieldCmd(t, g, p.ID, cmd)
	g.stepTraining(h)
	if h.queue[0].done <= 0 {
		t.Fatal("started worker fixture")
	}
	fieldCmd(t, g, p.ID, Command{Op: "cancel", IDs: []int{h.ID}, Target: h.queue[0].id})
	if p.ore != 37 || p.spent != spent+100 || p.refunded != refunded+87 {
		t.Fatal("started worker cancellation not floor(75%)")
	}
	// Classic payment path remains unchanged, not merely its published price.
	legacy, lp, at := houseGame("forge")
	legacy.createAt(lp.ID, "lab", at, true)
	oldYard := legacy.createAt(lp.ID, "yard", at.add(vec{3, 0}), true)
	lp.ore = 65
	fieldCmd(t, legacy, lp.ID, Command{Op: "special", IDs: []int{oldYard.ID}, Kind: "armor"})
	if lp.ore != 0 || lp.spent != 65 || legacy.spec(lp, "worker").Cost != 40 {
		t.Fatal("Classic costs changed")
	}
}

func TestRoundedStandardReserveAndSalvage(t *testing.T) {
	g, _, _ := stage2Fixture(2, 1)
	p := g.byPlayer[1]
	stranded(g, p, 49)
	p.reserveTicks = reserveWait - 1
	g.stepReserve()
	if p.reserveGrant != 1 || p.ore != 50 || p.reserveTicks != 0 {
		t.Fatal("reserve no longer reaches exact worker price", p.reserveGrant, p.ore)
	}
	fieldCmd(t, g, p.ID, Command{Op: "train", IDs: []int{p.hq}, Kind: "worker"})
	if p.ore != 0 {
		t.Fatal("reserve should purchase exactly one worker")
	}
	for k, n := range map[string]int{"worker": 5, "guard": 9, "bulwark": 11, "repairer": 11, "suppressor": 15} {
		s := g.spec(p, k)
		if s.Salvage != n || StandardRules().Rosters["forge"][k].Salvage != n {
			t.Fatal("salvage must still derive from cost/10", k, s.Salvage)
		}
	}
}

// Real build commands in a small functional fixture, not a match duration
// test. Every race debits exactly once and an unfinished foundation refunds
// 70% of the recorded payment, irrespective of stock acquired while walking.
func TestRoundedHQPaymentAndCancellation(t *testing.T) {
	for i, price := range []int{300, 320, 340, 230} {
		g, p, w := stage2Fixture(4, i+1)
		t.Run(p.Faction, func(t *testing.T) {
			if g.spec(p, "hq").Cost != price {
				t.Fatal("wrong HQ cost", p.Faction, g.spec(p, "hq").Cost)
			}
			site := g.world.center(g.world.cell(fieldSite(t, g, p, "hq")))
			order := fieldBuild("hq", site, false, w.ID)
			plans, spend, refund := len(g.buildPlans), p.spent, p.refunded
			p.ore = price - 1
			if g.Command(p.ID, order) == nil || p.ore != price-1 || p.spent != spend || len(g.buildPlans) != plans {
				t.Fatal("underfunded HQ order was not atomic")
			}
			p.ore = price
			fieldCmd(t, g, p.ID, order)
			fieldCmd(t, g, p.ID, order)
			if p.ore != 0 || p.spent != spend+price || len(g.buildPlans) != plans+1 || g.alive(w.ID) == nil {
				t.Fatal("order did not debit once or consumed worker early")
			}
			if !fieldAdvance(g, 300, func() bool { return findOwnedSite(g, p.ID, "hq", site) != nil }) {
				t.Fatal("paid foundation not installed")
			}
			h := findOwnedSite(g, p.ID, "hq", site)
			bastion := p.Faction == BastionFaction
			if h.Build >= 1 || h.paidBuildCost != price || h.consumedBuilder != bastion || (g.alive(w.ID) == nil) != bastion {
				t.Fatal("incorrect recorded foundation or consumed builder")
			}
			before := p.ore
			fieldCmd(t, g, p.ID, Command{Op: "cancel", IDs: []int{h.ID}})
			expected := price * 7 / 10
			if p.refunded != refund+expected || p.ore != before+expected || g.Command(p.ID, Command{Op: "cancel", IDs: []int{h.ID}}) == nil || p.ore != before+expected {
				t.Fatal("incorrect 70% or double cancel")
			}
			if bastion {
				weak := 0
				for _, a := range g.actors {
					if a.Owner == p.ID && a.Kind == "worker" && a.HP > 0 && a.HP == max(1, a.MaxHP/5) {
						weak++
					}
				}
				if weak != 1 || price+g.spec(p, "worker").Cost != 280 {
					t.Fatal("Matka gross price or restored builder", weak)
				}
			}
			t.Logf("%s real payment %d once, cancellation refund %d; consumed builder %v", p.Faction, price, expected, bastion)
		})
	}
}

// A controlled flat-region fixture with one clear, new local vein. Purchase
// and rebuild the real Istok through commands, finishing only its last
// simulation step; we are checking accounting/grant events, not build time.
func TestRoundedIrisHQGrantNoDuplicate(t *testing.T) {
	g, oldFixture, vein, grant := irisHiddenExpansion(t)
	p := g.byPlayer[1]
	oldFixture.HP = 0
	g.removeDead()
	site := g.world.center(g.world.cell(pos(vein).add(vec{4, 0})))
	w := g.createAt(p.ID, "worker", site.add(vec{0, 2}), true)
	g.reveal()
	if g.localClusterAt(site) != grant.cluster || g.iris.granted[grant] {
		t.Fatal("new unclaimed cluster fixture")
	}
	buy := func() *actor {
		w.X, w.Y = site.x, site.y+2
		g.fillBuckets()
		g.reveal()
		p.ore = 340
		spend := p.spent
		fieldCmd(t, g, p.ID, fieldBuild("hq", site, false, w.ID))
		if p.ore != 0 || p.spent != spend+340 {
			t.Fatal("Istok debit")
		}
		g.stepBuildPlan(w)
		h := findOwnedSite(g, p.ID, "hq", site)
		if h == nil || h.paidBuildCost != 340 || h.Build >= 1 {
			t.Fatal("Istok paid foundation")
		}
		h.Build = .9995
		g.stepBuild(h)
		g.reveal()
		if h.Build != 1 || p.ore != 0 || p.spent != spend+340 {
			t.Fatal("Istok finish incorrectly charged salt")
		}
		return h
	}
	h := buy()
	ss := irisStructures(g, p.ID, siphonKind)
	if len(ss) != 1 || ss[0].siphonOre != vein.ID || ss[0].paidBuildCost != 0 || !g.iris.granted[grant] || g.iris.pending[grant] {
		t.Fatal("first paid Istok did not grant one free Siphon")
	}
	h.HP, ss[0].HP = 0, 0
	g.removeDead()
	buy()
	if len(irisStructures(g, p.ID, siphonKind)) != 0 || !g.iris.granted[grant] || g.iris.pending[grant] {
		t.Fatal("paid rebuilt Istok duplicated free Siphon")
	}
	t.Log("Istok paid 340 twice through commands; first finished new cluster grants one free Siphon, destroyed/rebuilt same cluster grants none")
}

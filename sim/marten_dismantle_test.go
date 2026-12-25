package sim

import "testing"

func paidMartenFixture(g *Game, p *playerState, kind string, q vec, cost int) *actor {
	b := g.createAt(p.ID, kind, q, true)
	b.paidFoundation = true
	b.paidBuildCost = cost
	return b
}
func dismantleCmd(u, b *actor) Command {
	return Command{Op: "dismantle", IDs: []int{u.ID}, Target: b.ID}
}

func TestMartenDismantlePhysicalStopResumeAndGates(t *testing.T) {
	g, p, u := stage2Fixture(4, 1)
	base := g.alive(p.hq)
	initial := p.ore
	if g.Command(p.ID, dismantleCmd(u, base)) == nil || p.ore != initial {
		t.Fatal("free initial HQ was eligible")
	}
	site := fieldSite(t, g, p, "yard")
	fieldCmd(t, g, p.ID, fieldBuild("yard", site, false, u.ID))
	if !fieldAdvance(g, 400, func() bool { b := findOwnedSite(g, p.ID, "yard", site); return b != nil && b.Build >= 1 }) {
		t.Fatal("paid yard did not finish")
	}
	b := findOwnedSite(g, p.ID, "yard", site)
	if !b.paidFoundation || b.paidBuildCost != 110 {
		t.Fatal("missing actual paid cost")
	}
	fieldCmd(t, g, p.ID, Command{Op: "stop", IDs: []int{u.ID}})
	fieldCmd(t, g, p.ID, Command{Op: "train", IDs: []int{b.ID}, Kind: "scout"})
	before := p.ore
	if g.Command(p.ID, dismantleCmd(u, b)) == nil || p.ore != before {
		t.Fatal("dismantle cancelled live production")
	}
	fieldCmd(t, g, p.ID, Command{Op: "cancel", IDs: []int{b.ID}, Target: b.queue[0].id})
	fieldCmd(t, g, p.ID, Command{Op: "tech", Kind: "field_repair"})
	before = p.ore
	if g.Command(p.ID, dismantleCmd(u, b)) == nil || p.ore != before || p.research.source != b.ID {
		t.Fatal("dismantle interrupted live research")
	}
	for i := 0; i < 200; i++ {
		g.stepTechnologies()
	}
	if !p.research.complete {
		t.Fatal("research did not complete")
	}
	// Actual physical trip away and back. No refund/lock until arrival.
	away := fieldSite(t, g, p, "depot", site)
	fieldCmd(t, g, p.ID, fieldMove(away, false, u.ID))
	if !fieldAdvance(g, 180, func() bool { return distance(pos(u), away) < .3 }) {
		t.Fatal("failed to move away")
	}
	before = p.ore
	fieldCmd(t, g, p.ID, dismantleCmd(u, b))
	if b.dismantler != 0 || b.dismantleWork != 0 || p.ore != before {
		t.Fatal("credited before arrival")
	}
	if !fieldAdvance(g, 200, func() bool { return b.dismantler == u.ID }) {
		t.Fatal("worker never physically arrived")
	}
	if distance(pos(u), pos(b)) > interactionRange(u, b)+.05 {
		t.Fatal("dismantling from beyond interaction range")
	}
	for b.dismantleWork < 30 {
		g.Step()
		if b.HP <= 0 {
			t.Fatal("early removal")
		}
	}
	earned := p.ore - before
	if earned != 11 || b.dismantlePaid != 11 {
		t.Fatalf("30 work ticks must return11, got%d", earned)
	}
	// Other clients can see the same actual structure, not private progress.
	ownerFound, allyFound := false, false
	for _, e := range g.View(1).Entities {
		if e.ID == b.ID {
			ownerFound = e.Dismantling && e.DismantleProgress > 0
		}
	}
	for _, e := range g.View(3).Entities {
		if e.ID == b.ID {
			allyFound = true
			if e.Dismantling || e.DismantleProgress != 0 {
				t.Fatal("private dismantle status leaked to ally")
			}
		}
	}
	if !ownerFound || !allyFound {
		t.Fatal("missing visible owner/ally fixture")
	}
	if g.Command(p.ID, Command{Op: "train", IDs: []int{b.ID}, Kind: "scout"}) == nil || p.ore != before+earned {
		t.Fatal("active dismantle accepted production")
	}
	paidMartenFixture(g, p, "lab", p.home.add(vec{0, 6}), 145)
	if g.Command(p.ID, Command{Op: "special", IDs: []int{b.ID}, Kind: "line"}) == nil || p.ore != before+earned {
		t.Fatal("active dismantle accepted module")
	}
	fieldCmd(t, g, p.ID, Command{Op: "stop", IDs: []int{u.ID}})
	if b.dismantler != 0 || b.dismantleWork != 30 || b.HP <= 0 || p.ore != before+earned {
		t.Fatal("Stop lost earned progress or retained lock")
	}
	for i := 0; i < 8; i++ {
		g.Step()
	}
	if p.ore != before+earned {
		t.Fatal("Stopped work credited further salt")
	}
	fieldCmd(t, g, p.ID, dismantleCmd(u, b))
	if !fieldAdvance(g, 160, func() bool { return g.alive(b.ID) == nil }) {
		t.Fatal("resume did not finish")
	}
	if p.ore != before+44 || !p.research.complete {
		t.Fatalf("resumed payout/technology %d/%d tech%v", p.ore, before+44, p.research.complete)
	}
	if g.Command(p.ID, dismantleCmd(u, b)) == nil || p.ore != before+44 {
		t.Fatal("repeat demolished ID paid twice")
	}
	t.Log("actual paid Yard110: travel no credit, live order/research reject, 30 ticks+11; Stop no further, resume 120 cumulative +44 once; private owner status, tech persists")
}

func TestMartenDismantleLastHQEnemyLossAndResearchLock(t *testing.T) {
	g, p, u := stage2Fixture(4, 1)
	q := fieldSite(t, g, p, "hq")
	first := paidMartenFixture(g, p, "hq", q, 275)
	g.alive(p.hq).HP = 0
	g.removeDead()
	initial := p.ore
	if g.Command(p.ID, dismantleCmd(u, first)) == nil || p.ore != initial {
		t.Fatal("last ready paid HQ eligible")
	}
	second := paidMartenFixture(g, p, "hq", q.add(vec{6, 0}), 275)
	u.X, u.Y = q.x+first.spec.Radius+u.spec.Radius+.2, q.y
	g.reveal()
	fieldCmd(t, g, p.ID, dismantleCmd(u, first))
	for i := 0; i < 20; i++ {
		g.stepDismantle(u)
	}
	if first.dismantlePaid != 18 || first.dismantler != u.ID {
		t.Fatalf("partial HQ payout %d", first.dismantlePaid)
	}
	// Loss of the other HQ revokes eligibility at the next physical work tick.
	second.HP = 0
	g.removeDead()
	hold := p.ore
	g.stepDismantle(u)
	if p.ore != hold || first.HP <= 0 || first.dismantler != 0 || u.ord.kind != "" {
		t.Fatal("remaining HQ lost/credited after last-HQ rule")
	}
	yard := paidMartenFixture(g, p, "yard", q.add(vec{0, 5}), 110)
	u.X, u.Y = yard.X+yard.spec.Radius+u.spec.Radius+.2, yard.Y
	g.reveal()
	fieldCmd(t, g, p.ID, dismantleCmd(u, yard))
	g.stepDismantle(u)
	hold = p.ore
	if g.Command(p.ID, Command{Op: "tech", Kind: "field_repair"}) == nil || p.ore != hold {
		t.Fatal("active dismantle allowed new research")
	}
	for i := 0; i < 29; i++ {
		g.stepDismantle(u)
	}
	hold = p.ore
	enemy := g.createAt(2, "heavy", q.add(vec{0, 9}), true)
	g.resolveDamage(enemy, yard, yard.HP+1000)
	g.removeDead()
	g.stepDismantle(u)
	if p.ore != hold || g.alive(yard.ID) != nil || len(g.dismantles) != 0 {
		t.Fatal("enemy demolition credited unpaid portion or left lock")
	}
}

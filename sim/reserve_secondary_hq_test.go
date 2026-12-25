package sim

import "testing"

// Only the relevant tick phases: a paid worker cannot exit while the army
// is at its post-loss capacity. No artificial queue or production progress.
func TestStandardReserveSecondaryHQPaidBlockedWorker(t *testing.T) {
	g, p, _ := stage2Fixture(2, 1)
	primary := g.alive(p.hq)
	secondary := g.createAt(p.ID, "hq", fieldSite(t, g, p, "hq"), true)
	depot := g.createAt(p.ID, "depot", fieldSite(t, g, p, "depot", pos(secondary)), true)
	stranded(g, p, 50)
	var oneGuard *actor
	// Existing army/structures are fixture setup; the order, cost, blocked
	// release, cancellation and reserve all use actual production functions.
	for i := 0; i < 12; i++ {
		oneGuard = g.createAt(p.ID, "guard", p.home.add(vec{float64(i%4)*1.0 - 2, float64(i/4) + 5}), true)
	}
	if pop, cap := g.used(p.ID); pop != 24 || cap != 32 || p.hq != primary.ID || len(mineWorkers(g, p.ID)) != 0 {
		t.Fatalf("fixture cap/workers/primary: %d/%d", pop, cap)
	}
	fieldCmd(t, g, p.ID, Command{Op: "train", IDs: []int{secondary.ID}, Kind: "worker"})
	if p.ore != 0 || p.spent != 50 || len(secondary.queue) != 1 || secondary.queue[0].cost != 50 || len(primary.queue) != 0 {
		t.Fatal("actual paid secondary worker order missing")
	}
	depot.HP = 0
	g.removeDead()
	if g.hasReleaseCapacity(p.ID, "worker") {
		t.Fatal("warehouse loss failed to block actual worker release")
	}
	for range reserveWait {
		g.tick++
		g.stepTraining(secondary)
		g.stepReserve()
	}
	if len(secondary.queue) != 1 || secondary.queue[0].done != secondary.queue[0].ticks || len(mineWorkers(g, p.ID)) != 0 {
		t.Fatal("worker was not really blocked at completion")
	}
	if p.reserveGrant != 0 || p.ore != 0 || p.reserveTicks != 0 {
		t.Fatalf("reserve wrongly triggered despite paid secondary worker: grant=%d salt=%d clock=%d full-order=%d/%d", p.reserveGrant, p.ore, p.reserveTicks, secondary.queue[0].done, secondary.queue[0].ticks)
	}
	if h := ownHQView(t, g, p.ID); h.Reserve != "ready" || h.ReserveSec != 0 {
		t.Fatal("delivered HUD countdown incorrectly active", h)
	}
	fieldCmd(t, g, p.ID, Command{Op: "cancel", IDs: []int{secondary.ID}, Target: secondary.queue[0].id})
	if len(secondary.queue) != 0 || p.ore != 37 || p.refunded != 37 {
		t.Fatal("existing paid started worker refund changed")
	}
	for range reserveWait - 1 {
		g.tick++
		g.stepReserve()
	}
	if p.ore != 37 || p.reserveGrant != 0 || p.reserveTicks != reserveWait-1 {
		t.Fatal("countdown early after actual cancellation")
	}
	g.tick++
	g.stepReserve()
	if p.ore != 50 || p.reserveGrant != 13 || p.reserveAt != g.tick || p.reserveTicks != 0 {
		t.Fatal("reserve must top up 37→50 exactly once")
	}
	onceAt := p.reserveAt
	oneGuard.HP = 0
	g.removeDead()
	fieldCmd(t, g, p.ID, Command{Op: "train", IDs: []int{secondary.ID}, Kind: "worker"})
	g.stepTraining(secondary)
	fieldCmd(t, g, p.ID, Command{Op: "cancel", IDs: []int{secondary.ID}, Target: secondary.queue[0].id})
	for range reserveWait {
		g.tick++
		g.stepReserve()
	}
	if p.ore != 37 || p.reserveGrant != 13 || p.reserveAt != onceAt || p.reserveTicks != 0 {
		t.Fatal("reserve repeated/change in ledger")
	}
	t.Log("actual paid50 secondary worker held at 100% by cap24, 250 ticks no reserve; actual cancel +37; after 250 eligible ticks +13 up to50; second paid/cancel no second reserve")
}

func TestStandardReserveIgnoresForeignUnreadyAndDeadHQOrders(t *testing.T) {
	g, p, _ := stage2Fixture(2, 1)
	unready := g.createAt(p.ID, "hq", fieldSite(t, g, p, "hq"), false)
	dead := g.createAt(p.ID, "hq", fieldSite(t, g, p, "hq", pos(unready)), true)
	stranded(g, p, 49)
	if g.Command(p.ID, Command{Op: "train", Kind: "worker", IDs: []int{unready.ID}}) == nil || len(unready.queue) != 0 || p.ore != 49 {
		t.Fatal("unready HQ accepted/debited a worker")
	}
	// Defensive fixture only: malformed stale queue on a non-ready/dead
	// actor must not suppress eligible recovery. This is not a legal order.
	unready.queue = []training{{kind: "worker", cost: 50, ticks: 80, id: 1}}
	dead.queue = []training{{kind: "worker", cost: 50, ticks: 80, id: 2}}
	dead.HP = 0
	foe := g.byPlayer[2]
	foe.ore = 50
	fieldCmd(t, g, foe.ID, Command{Op: "train", Kind: "worker", IDs: []int{foe.hq}})
	if foe.ore != 0 {
		t.Fatal("foreign order not paid")
	}
	p.reserveTicks = reserveWait - 1
	g.stepReserve()
	if p.reserveGrant != 1 || p.ore != 50 || p.reserveTicks != 0 {
		t.Fatal("foreign/unready/dead stale queue suppressed own grant")
	}
	t.Log("actual foreign paid order and unready rejection; defensive stale queues on unready/dead actors cannot suppress eligible own49→50")
}

func TestStandardReserveIrisAndBroodPendingPreserved(t *testing.T) {
	g, p, _ := stage2Fixture(4, 3)
	if p.Faction != "prism" {
		t.Fatal("Iris fixture")
	}
	h := g.createAt(p.ID, "hq", fieldSite(t, g, p, "hq"), true)
	stranded(g, p, 50)
	fieldCmd(t, g, p.ID, Command{Op: "train", IDs: []int{h.ID}, Kind: "worker"})
	p.reserveTicks = reserveWait - 1
	g.stepReserve()
	if p.ore != 0 || p.reserveGrant != 0 || p.reserveTicks != 0 {
		t.Fatal("Iris secondary worker not counted")
	}
	// Existing reserve applies to Iris too if no living/paid worker and
	// inadequate salt; merely having a Siphon is not a new exclusion.
	g.stepTraining(h)
	fieldCmd(t, g, p.ID, Command{Op: "cancel", IDs: []int{h.ID}, Target: h.queue[0].id})
	p.reserveTicks = reserveWait - 1
	g.stepReserve()
	if p.ore != 50 || p.reserveGrant != 13 {
		t.Fatal("Iris existing reserve eligibility changed")
	}
	g, p, _ = stage2Fixture(4, 4)
	if p.Faction != "bastion" {
		t.Fatal("Ostov fixture")
	}
	stranded(g, p, 50)
	h = g.alive(p.hq)
	fieldCmd(t, g, p.ID, Command{Op: "train", IDs: []int{h.ID}, Kind: "worker"})
	if !g.broodWorkerPending(p.ID) || len(h.queue) != 0 || p.ore != 0 {
		t.Fatal("actual paid physical cocoon missing")
	}
	p.reserveTicks = reserveWait - 1
	g.stepReserve()
	if p.ore != 0 || p.reserveGrant != 0 || p.reserveTicks != 0 {
		t.Fatal("existing paid brood worker exclusion changed")
	}
	t.Log("actual Iris secondary paid worker suppresses reserve, after cancellation grant unchanged +13; existing Ostov physical cocoon suppresses reserve")
}

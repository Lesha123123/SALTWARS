package sim

import (
	"slices"
	"testing"
)

func TestSuppressor23RequiresCompletedEngineeringAndRealProduction(t *testing.T) {
	g := newDuels(17)
	q := g.world.middle()
	fixtureOpenPatch(g, q, 6)
	yard := g.createAt(2, "yard", q, true)
	prism := g.createAt(7, "yard", q.add(vec{0, 6}), true)
	player, other := g.byPlayer[2], g.byPlayer[7]
	id := []int{yard.ID}
	spec := Catalog().Rosters["forge"]["suppressor"]
	tech, _ := factionTech(player.Faction)
	if spec.MinRange != 2.6 || spec.Range != 6 || tech.Unlock != "suppressor" || tech.Upgrade != "repairer" {
		t.Fatal(spec, tech)
	}
	if g.canTrain(other, "yard", "suppressor") || slices.Contains(g.produces(other, prism.Kind), "suppressor") {
		t.Fatal("other faction can train suppressor")
	}
	first := g.produces(player, "yard")
	if !slices.Equal(first, []string{"guard", "heavy", "repairer"}) {
		t.Fatal(first)
	}
	before := player.ore
	c := Command{Op: "train", IDs: id, Kind: "suppressor"}
	if err := g.Command(2, c); err == nil || player.ore != before || len(yard.queue) != 0 {
		t.Fatal("unresearched train had effects", err)
	}
	if err := g.Command(2, Command{Op: "tech", Kind: tech.ID}); err != nil {
		t.Fatal(err)
	}
	if err := g.Command(2, c); err == nil {
		t.Fatal("researching is not complete")
	}
	steps(g, tech.Seconds*Hz)
	if g.technologyView(player)[0].State != "complete" || !slices.Equal(g.produces(player, "yard"), append(first, "suppressor")) {
		t.Fatal("research didn't publish true offer")
	}
	if g.canTrain(player, "hq", "suppressor") {
		t.Fatal("requires yard, not HQ")
	}
	player.ore = max(player.ore, spec.Cost)
	before = player.ore
	if err := g.Command(2, c); err != nil || len(yard.queue) != 1 || player.ore != before-spec.Cost {
		t.Fatal("real paid queue failed", err)
	}
	steps(g, int(spec.Seconds*Hz)+2)
	e := firstActor(g, 2, "suppressor")
	if e == nil || e.HP != spec.HP {
		t.Fatal("real actor never appeared", e)
	}
}

func TestRepairer23SupportsOwnedTargetAndConservesSpend(t *testing.T) {
	g := newDuels(8)
	q := g.world.middle()
	fixtureOpenPatch(g, q, 8)
	med := g.createAt(2, "repairer", q, true)
	target := g.createAt(2, "heavy", q.add(vec{2, 0}), true)
	closer := g.createAt(2, "scout", q.add(vec{-1.4, 0}), true)
	enemy := g.createAt(7, "scout", q.add(vec{0, 3.8}), true)
	player := g.byPlayer[2]
	target.HP -= 30
	closer.HP -= 30
	enemy.HP -= 25
	g.reveal()
	if err := g.commandSupport(player, []*actor{med}, enemy.ID); err == nil {
		t.Fatal("repairer accepts enemy")
	}
	if err := g.commandSupport(player, []*actor{med}, med.ID); err == nil {
		t.Fatal("repairer accepts another repairer")
	}
	if err := g.commandSupport(player, []*actor{target}, closer.ID); err == nil {
		t.Fatal("heavy supports instead of repairer")
	}
	if err := g.commandSupport(player, []*actor{med}, target.ID); err != nil {
		t.Fatal(err)
	}
	before, hp, otherHP := player.ore, target.HP, closer.HP
	g.tick = Hz
	g.stepRepairs()
	if target.HP != hp+4 || player.ore != before-1 || closer.HP != otherHP {
		t.Fatal("prioritization or ledger incorrect")
	}
	player.research.complete = true
	g.tick += Hz
	g.stepRepairs()
	if target.HP != hp+11 || player.ore != before-2 {
		t.Fatal("upgrade ignored")
	}
	med.marching = true
	g.tick += Hz
	g.stepRepairs()
	if target.HP != hp+11 || player.ore != before-2 {
		t.Fatal("moving healer spent ore")
	}
	med.marching = false
	target.X = q.x + 4
	g.fillBuckets()
	g.stepSupport(med)
	if pos(med).x <= q.x || !med.marching {
		t.Fatal("medic did not follow dispatched target", pos(med))
	}
	target.HP = 0
	g.stepSupport(med)
	if med.ord.kind != "" || med.ord.target != 0 {
		t.Fatal("dead target still tracked")
	}
	g.tick += Hz
	g.stepRepairs()
	if player.ore != before-2 {
		t.Fatal("stale follow spent money")
	}
}

func TestSupport23PublicCommandSameOwnerAndOrdinaryShiftOrder(t *testing.T) {
	g := New(Config{Map: "ring", Mode: "teams", Players: []Player{
		{ID: 1, Name: "Альфа", Faction: "forge", Team: 1},
		{ID: 2, Name: "Бета", Faction: "forge", Team: 1},
		{ID: 3, Name: "Гамма", Faction: "prism", Team: 2},
		{ID: 4, Name: "Дельта", Faction: "drift", Team: 2},
	}})
	q := vec{19.5, 23.5}
	fixtureOpenPatch(g, q, 10)
	med := g.createAt(1, "repairer", q, true)
	friend := g.createAt(1, "heavy", q.add(vec{2, 0}), true)
	ally := g.createAt(2, "worker", q.add(vec{-1.1, 0}), true)
	enemy := g.createAt(3, "observer", q.add(vec{0, 3.8}), true)
	g.reveal()
	cmd := Command{Op: "support", IDs: []int{med.ID}, Target: ally.ID}
	if g.Command(1, cmd) == nil || med.ord.kind != "" {
		t.Fatal("ally target accepted")
	}
	cmd.Target = friend.ID
	cmd.Append = true
	if g.Command(1, cmd) == nil || med.ord.kind != "" {
		t.Fatal("ongoing support cannot be queued")
	}
	cmd.Append = false
	if err := g.Command(1, cmd); err != nil {
		t.Fatal(err)
	}
	for _, seat := range []int{1, 2, 3} {
		saw := false
		for _, e := range g.View(seat).Entities {
			if e.ID != med.ID {
				continue
			}
			saw = true
			if seat == 1 && (e.Action != "support" || e.Target != friend.ID) {
				t.Fatal("owner doesn't see accepted support", e)
			}
			if seat != 1 && (e.Action != "" || e.Target != 0) {
				t.Fatal("private support leaked", seat, e)
			}
		}
		if !saw {
			t.Fatalf("privacy fixture: seat %d cannot see support actor, observer %d", seat, enemy.ID)
		}
	}
	if err := g.Command(1, Command{Op: "move", IDs: []int{med.ID}, X: q.x - 2, Y: q.y, Append: true}); err != nil {
		t.Fatal(err)
	}
	if med.ord.kind != "move" || len(med.nextOrders) != 0 {
		t.Fatal("a new Shift move was trapped under endless escort")
	}
}

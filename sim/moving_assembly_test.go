package sim

import "testing"

func weltsSetup(t *testing.T) (*Game, *playerState, *actor, vec) {
	t.Helper()
	g, at := stage3Scene(t)
	p := g.byPlayer[2]
	p.ore = 1000
	b := g.createAt(p.ID, "yard", at, true)
	stage3Refresh(g)
	return g, p, b, at
}
func weltsRally(t *testing.T, g *Game, p *playerState, b *actor, goal vec) {
	t.Helper()
	fieldCmd(t, g, p.ID, Command{Op: "rally", IDs: []int{b.ID}, X: goal.x, Y: goal.y})
}
func weltsOrder(t *testing.T, g *Game, p *playerState, b *actor, k string) {
	t.Helper()
	fieldCmd(t, g, p.ID, Command{Op: "train", IDs: []int{b.ID}, Kind: k})
}
func weltsView(s State, id int) *Entity {
	for i := range s.Entities {
		if s.Entities[i].ID == id {
			return &s.Entities[i]
		}
	}
	return nil
}
func TestWeltsAssemblyTimeSupplyAndIdentity(t *testing.T) {
	g, p, b, at := weltsSetup(t)
	home := g.createAt(p.ID, "yard", at.add(vec{0, 7}), true)
	weltsRally(t, g, p, b, at.add(vec{11, 0}))
	weltsOrder(t, g, p, b, "scout")
	weltsOrder(t, g, p, b, "guard")
	weltsOrder(t, g, p, home, "scout")
	stock := p.ore
	wantPop, _ := g.used(p.ID)
	if wantPop != 7 || stock != 790 {
		t.Fatalf("opening paid %d/%d", wantPop, stock)
	}
	g.Step()
	u := g.alive(b.queue[0].hullID)
	if u == nil || u.Build <= 0 || u.Build >= 1 || g.byPlayer[p.ID].made != 0 {
		t.Fatal("missing single early hull")
	}
	start := pos(u)
	id := u.ID
	if len(home.queue) != 1 || home.queue[0].hullID != 0 {
		t.Fatal("home chassis escaped")
	}
	// Legitimate battle damage must not reset/eliminate the order progress.
	g.resolveDamage(g.alive(g.byPlayer[1].hq), u, 3)
	lost := max(1, u.MaxHP/5) + (u.MaxHP-max(1, u.MaxHP/5))/130 - u.HP
	for i := 1; i < 13*Hz-1; i++ {
		if pop, _ := g.used(p.ID); pop != wantPop {
			t.Fatalf("double/absent supply %d tick %d", pop, g.tick)
		}
		if b.queue[0].done != home.queue[0].done || b.queue[1].done != 0 || u.Build >= 1 {
			t.Fatal("parallel/accelerated")
		}
		g.Step()
	}
	if distance(start, pos(u)) < 3 || u.Build >= 1 || p.made != 0 {
		t.Fatalf("failed movement/too early %.2f progress %.2f", distance(start, pos(u)), u.Build)
	}
	g.Step()
	if g.tick != 13*Hz || len(home.queue) != 0 || len(b.queue) != 1 || b.queue[0].done != 0 || p.made != 2 || u.assemblyYard != 0 || g.alive(id) != u || u.Build != 1 || u.HP != u.MaxHP-lost {
		t.Fatalf("completion tick%d made%d hp%d/want%d", g.tick, p.made, u.HP, u.MaxHP-lost)
	}
	g.Step()
	if b.queue[0].done != 1 || b.queue[0].hullID == 0 || b.queue[0].hullID == id || p.ore != stock {
		t.Fatal("tail did not start or charged again")
	}
	if pop, _ := g.used(p.ID); pop != wantPop {
		t.Fatal("supply changed at handover")
	}
	t.Logf("two scouts ready together tick %d; field hull traveled %.2f; unchanged ID and battle damage; next guard starts tick %d, salt %d, pop %d", 13*Hz, distance(start, pos(u)), g.tick, stock, wantPop)
}

func TestWeltsBattlefieldDeathAndFog(t *testing.T) {
	g, p, b, at := weltsSetup(t)
	weltsRally(t, g, p, b, at.add(vec{10, 0}))
	weltsOrder(t, g, p, b, "scout")
	weltsOrder(t, g, p, b, "guard")
	weltsOrder(t, g, p, b, "scout")
	stock := p.ore
	g.Step()
	first := g.alive(b.queue[0].hullID)
	if first == nil {
		t.Fatal("missing head")
	}
	enemy := g.byPlayer[1]
	own := weltsView(g.View(p.ID), first.ID)
	if own == nil || weltsView(g.View(enemy.ID), first.ID) != nil {
		t.Fatal("self/hidden visibility")
	}
	for _, op := range []string{"move", "stop", "hold", "attack", "cancel", "assault", "patrol", "mine", "support"} {
		if err := g.Command(p.ID, Command{Op: op, IDs: []int{first.ID}, X: at.x, Y: at.y, Target: b.ID}); err == nil {
			t.Fatal("unfinished manual order", op)
		}
	}
	if err := g.Command(enemy.ID, Command{Op: "move", IDs: []int{first.ID}, X: at.x, Y: at.y}); err == nil {
		t.Fatal("foreign order")
	}
	shot := g.createAt(enemy.ID, "heavy", pos(first).add(vec{1, 0}), true)
	stage3Refresh(g)
	vis := weltsView(g.View(enemy.ID), first.ID)
	if vis == nil || vis.DX != 0 || vis.DY != 0 || vis.Rally != nil || len(vis.Orders) != 0 || vis.Action != "" || vis.Target != 0 {
		t.Fatalf("nonpersonal intent leaked: %+v", vis)
	}
	fieldCmd(t, g, enemy.ID, Command{Op: "attack", IDs: []int{shot.ID}, Target: first.ID})
	second := b.queue[1].id
	for i := 0; i < 20 && g.alive(first.ID) != nil; i++ {
		g.Step()
	}
	if g.alive(first.ID) != nil || len(b.queue) != 2 || b.queue[0].id != second || b.queue[0].done != 0 || p.ore != stock || p.refunded != 0 || p.made != 0 || enemy.kills < 1 || shot.HP != shot.MaxHP {
		t.Fatalf("death at %d queue %+v stock%d refund%d made%d", g.tick, b.queue, p.ore, p.refunded, p.made)
	}
	killTick := g.tick
	if used, _ := g.used(p.ID); used != 6 {
		t.Fatalf("dead supply %d", used)
	}
	g.Step()
	if b.queue[0].done != 1 || b.queue[0].hullID == 0 || b.queue[1].done != 0 || p.ore != stock || p.refunded != 0 {
		t.Fatal("next head delayed, doubled, refunded or charged")
	}
	t.Logf("legal paid hull killed tick%d; next head began tick%d, third at0; stock%d refund0", killTick, g.tick, stock)
}
func TestWeltsNoFreeSightCaptureOrSalt(t *testing.T) {
	g, p, b, at := weltsSetup(t)
	weltsRally(t, g, p, b, at.add(vec{11, 0}))
	weltsOrder(t, g, p, b, "scout")
	g.Step()
	u := g.alive(b.queue[0].hullID)
	// Isolate only the observer being tested from every friendly sight source.
	for _, a := range g.actors {
		if a.Owner > 0 && g.team(a.Owner) == p.Team && a != u {
			a.spec.Sight = 0
		}
	}
	relay := g.stations[0]
	u.X, u.Y = relay.X, relay.Y
	setOrder(u, "", vec{}, 0)
	stock := p.ore
	g.zones = append(g.zones, residue{b, "salt", pos(u), g.tick + 100})
	stage3Refresh(g)
	g.capture(relay)
	g.stepZones()
	i := g.world.cell(pos(u))
	if g.sightRadius(p, u, g.tick) != 0 || g.teamSight[p.Team][i] == 2 || relay.presence != 0 || relay.claim != 0 || weltsView(g.View(p.ID), u.ID).Holding || p.ore != stock {
		t.Fatal("unfinished gave intel, claimed relay, picked up salt or showed holding")
	}
}
func TestWeltsCancellationAndDestroyedProducer(t *testing.T) {
	g, p, b, at := weltsSetup(t)
	weltsRally(t, g, p, b, at.add(vec{8, 0}))
	weltsOrder(t, g, p, b, "scout")
	weltsOrder(t, g, p, b, "guard")
	weltsOrder(t, g, p, b, "scout")
	g.Step()
	first := b.queue[0]
	tail := b.queue[2]
	stock := p.ore
	fieldCmd(t, g, p.ID, Command{Op: "cancel", IDs: []int{b.ID}, Target: tail.id})
	fieldCmd(t, g, p.ID, Command{Op: "cancel", IDs: []int{b.ID}, Target: first.id})
	if p.ore != stock+60+45 || g.alive(first.hullID) != nil || len(b.queue) != 1 || b.queue[0].done != 0 {
		t.Fatal("wrong 100/75 refund/ghost")
	}
	if err := g.Command(p.ID, Command{Op: "cancel", IDs: []int{b.ID}, Target: first.id}); err == nil {
		t.Fatal("stale ID cancelled neighbor")
	}
	g.Step()
	u := g.alive(b.queue[0].hullID)
	if u == nil {
		t.Fatal("other job lost")
	}
	stock = p.ore
	g.resolveDamage(g.alive(g.byPlayer[1].hq), b, 100000)
	g.removeDead()
	if g.alive(u.ID) != nil || g.alive(b.ID) != nil || p.ore != stock || p.made != 0 {
		t.Fatal("ghost hull, refund or fake completion after yard destroyed")
	}
	if pop, _ := g.used(p.ID); pop != 3 {
		t.Fatalf("ghost supply %d", pop)
	}
}
func TestWeltsBlockedExitAndOrdinaryRallyOnly(t *testing.T) {
	g, p, b, at := weltsSetup(t)
	weltsRally(t, g, p, b, at.add(vec{8, 0}))
	weltsOrder(t, g, p, b, "scout")
	// Abnormal but controlled: one oversized solid covers all legal exit slots.
	block := g.createAt(p.ID, "depot", at, true)
	block.spec.Radius = 6
	for i := 0; i < 4; i++ {
		g.Step()
	}
	if b.queue[0].hullID != 0 || len(b.queue) != 1 || p.made != 0 {
		t.Fatal("teleported through closed exit")
	}
	block.HP = 0
	g.Step()
	if b.queue[0].hullID == 0 || b.queue[0].done != 5 {
		t.Fatal("free exit did not resume former work")
	}
	// Resource rally isn't the ordinary ground-point trigger; nor is a worker order.
	hq := g.alive(p.hq)
	weltsRally(t, g, p, hq, at)
	weltsOrder(t, g, p, hq, "worker")
	var vein *actor
	for _, a := range g.solids {
		if a.Kind == "ore" && g.canSee(p, a) {
			vein = a
			break
		}
	}
	if vein == nil {
		t.Fatal("no visible ore")
	}
	other := g.createAt(p.ID, "yard", at.add(vec{0, 6}), true)
	fieldCmd(t, g, p.ID, Command{Op: "rally", IDs: []int{other.ID}, X: vein.X, Y: vein.Y, Target: vein.ID})
	weltsOrder(t, g, p, other, "scout")
	g.Step()
	if hq.queue[0].hullID != 0 || other.queue[0].hullID != 0 {
		t.Fatal("invented rollout on HQ worker or resource rally")
	}
}

func TestWeltsAssemblyCapacityAndRallyChange(t *testing.T) {
	g, p, b, at := weltsSetup(t)
	// 11 already fielded (3 workers + 8 scouts), two queued guards. Removing
	// the extra depot after payment leaves just 12 slots at the finish line.
	d := g.createAt(p.ID, "depot", at.add(vec{0, 6}), true)
	for i := 0; i < 8; i++ {
		g.createAt(p.ID, "scout", p.home.add(vec{float64(i), 3}), true)
	}
	weltsRally(t, g, p, b, at.add(vec{10, 0}))
	weltsOrder(t, g, p, b, "guard")
	weltsOrder(t, g, p, b, "guard")
	g.Step()
	u := g.alive(b.queue[0].hullID)
	if u == nil {
		t.Fatal("missing paid hull")
	}
	goal := u.ord.goal
	fieldCmd(t, g, p.ID, Command{Op: "rally", Kind: "clear", IDs: []int{b.ID}})
	if u.ord.goal != goal {
		t.Fatal("future rally rewrote paid active job")
	}
	d.HP = 0
	for i := 1; i < 14*Hz+3; i++ {
		g.Step()
	}
	if u.Build >= 1 || p.made != 0 || b.queue[1].done != 0 {
		t.Fatal("ignored cap loss or trained in parallel")
	}
	g.createAt(p.ID, "depot", at.add(vec{0, 6}), true)
	g.Step()
	if u.Build != 1 || p.made != 1 || len(b.queue) != 1 {
		t.Fatal("did not release on recovered cap")
	}
	g.Step()
	if b.queue[0].done != 1 || b.queue[0].hullID != 0 {
		t.Fatal("cleared rally still rolling out new chassis")
	}
}

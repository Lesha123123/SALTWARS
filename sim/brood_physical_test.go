package sim

import (
	"testing"
)

func broodView(g *Game, owner, id int) Entity {
	for _, e := range g.View(owner).Entities {
		if e.ID == id {
			return e
		}
	}
	return Entity{}
}
func TestRecoveryPhysicalBroodIdentityPaymentArmorAndPrivacy(t *testing.T) {
	g, q := stage3Scene(t)
	q = g.world.center(g.world.cell(q))
	p := g.byPlayer[4]
	p.ore = 1000
	h := g.createAt(p.ID, "hq", q, true)
	if g.freeBroodCount(h) != 0 {
		t.Fatal("expansion should begin with no free body")
	}
	first, second := g.spawnLarva(h), g.spawnLarva(h)
	if first == nil || second == nil || first.ID == second.ID {
		t.Fatal("physical larva identities")
	}
	for _, u := range []*actor{first, second} {
		if u.Kind != larvaKind || u.HP != 24 || u.spec.Armor != 14 || u.spec.Speed != 0 || u.spec.Pop != 0 || g.sightRadius(p, u, g.tick) != 0 || structureTarget(u) {
			t.Fatal("candidate stats", u)
		}
		if g.clearAt(pos(u), .10, 0, true) || !g.clearAt(pos(u), .10, 0, false) {
			t.Fatal("actual crowd occupancy vs hard ground collider")
		}
		for _, solid := range g.solids {
			if solid == u {
				t.Fatal("larva hard terrain or building")
			}
		}
	}
	scout := g.createAt(1, "scout", q.add(vec{0, 5}), true)
	tower := g.createAt(1, "tower", q.add(vec{0, -4}), true)
	stage3Refresh(g)
	if t0 := g.bestEnemy(tower, tower.spec.Range); t0 == nil || !broodBody(t0) {
		t.Fatal("ordinary tower cannot acquire a visible grounded body")
	}
	g.tick = 1
	p.exposeAt = 1
	if g.exposed(first) {
		t.Fatal("body forced visible as building")
	}
	g.tick = 0
	p.exposeAt = 0
	own := broodView(g, p.ID, first.ID)
	foreign := broodView(g, 1, first.ID)
	if own.Larvae != 1 || own.BroodParent != h.ID || len(own.Produces) != 1 || foreign.ID == 0 || foreign.BroodParent != 0 || foreign.OrphanSec != 0 || foreign.BroodKind != "" || len(foreign.Produces) != 0 || foreign.LarvaCapacity != 0 {
		t.Fatal("free larva visibility/owner isolation", own, foreign)
	}
	pop0, _ := g.used(p.ID)
	series := Command{Op: "train", IDs: []int{h.ID, first.ID}, Kind: "worker", Count: 3}
	if g.Command(p.ID, series) == nil || p.ore != 1000 || g.freeBroodCount(h) != 2 {
		t.Fatal("selection dedup preflight")
	}
	first.HP = 18
	fieldCmd(t, g, p.ID, Command{Op: "train", IDs: []int{first.ID, h.ID}, Kind: "worker"})
	// Whichever stable legal body was picked, a single local larva transforms;
	// direct selection separately proves same body remains selected.
	var c *actor
	for _, u := range g.broodChildren[h.ID] {
		if u.Kind == cocoonKind {
			c = u
		}
	}
	if c == nil || p.ore != 950 || g.freeBroodCount(h) != 1 || g.paidBroodCount(h.ID) != 1 || c.spec.Armor != 16 || c.spec.HP != 36 || c.spec.Radius != .28 || structureTarget(c) {
		t.Fatal("paid physical cocoon", c)
	}
	if c == first && c.HP != 30 || c == second && c.HP != 36 {
		t.Fatal("missing HP wasn't preserved", c.HP)
	}
	if pop, _ := g.used(p.ID); pop != pop0+1 {
		t.Fatal("reservation")
	}
	g.Step()
	id := c.ID
	own = broodView(g, p.ID, id)
	foreign = broodView(g, 1, id)
	agg := broodView(g, p.ID, h.ID)
	if own.Kind != cocoonKind || own.BroodKind != "worker" || own.BroodOrderID <= 0 || own.Progress != .01 || len(agg.Orders) != 1 || agg.Orders[0].ID != own.BroodOrderID || foreign.ID == 0 || foreign.Kind != cocoonKind || foreign.BroodKind != "" || foreign.BroodOrderID != 0 || foreign.Progress != 0 || foreign.BroodParent != 0 {
		t.Fatal("paid private state", own, foreign, agg)
	}
	hp := c.HP
	g.fire(scout, c)
	g.applyHits()
	if c.HP != hp-1 {
		t.Fatal("high armor minimum one", hp, c.HP)
	}
	// Ordinary heavy attack does not gain a building-only damage multiplier.
	heavy := g.createAt(1, "heavy", q.add(vec{-4, 0}), true)
	g.fire(heavy, c)
	if len(g.hits) != 1 || g.hits[0].damage != heavy.spec.Damage-cocoonSpec.Armor {
		t.Fatal("building multiplier applied to cocoon", g.hits)
	}
	g.applyHits()
	if c.HP > 0 {
		g.fire(heavy, c)
		g.applyHits()
	}
	if p.ore != 950 || c.HP > 0 {
		t.Fatal("combat destruction refunded")
	}
	if pop, _ := g.used(p.ID); pop != pop0 {
		t.Fatal("reservation not released on destruction")
	}
	g.removeDead()
	if g.alive(id) != nil || g.freeBroodCount(h) != 1 {
		t.Fatal("dead cocoon resurrected or larva restored")
	}
	var free *actor
	for _, u := range g.broodChildren[h.ID] {
		if u.Kind == larvaKind && u.HP > 0 {
			free = u
		}
	}
	if free == nil {
		t.Fatal("remaining free body")
	}
	free.HP = 19
	fieldCmd(t, g, p.ID, Command{Op: "train", IDs: []int{free.ID}, Kind: "worker"})
	if free.Kind != cocoonKind || free.HP != 31 || free.broodProject.id <= 0 || p.ore != 900 {
		t.Fatal("direct stable transformation", free)
	}
	free.lastHit = g.tick
	at := g.tick
	g.tick += 100
	g.regenerateOrgan(free)
	if free.HP != 31 {
		t.Fatal("paid body regained organic building HP")
	}
	g.tick = at
	cancel := Command{Op: "cancel", IDs: []int{free.ID}, Target: free.broodProject.id}
	fieldCmd(t, g, p.ID, cancel)
	if p.ore != 950 || g.Command(p.ID, cancel) == nil || g.freeBroodCount(h) != 0 {
		t.Fatal("cancel exact once/no larva")
	}
	if pop, _ := g.used(p.ID); pop != pop0 {
		t.Fatal("cancel leaked reservation")
	}
	t.Log("Real local 24/14 ->36/16 stable ID and missing HP, no hard solid/structure/sight, mixed selection dedup, paid owner vs generic legal enemy, 1 damage minimum/no heavy structure bonus, hostile kill no refund releases slot, direct cancel full once and no returned body")
}

func TestRecoveryPhysicalBroodParentDeathOrphansAndVictory(t *testing.T) {
	g, q := stage3Scene(t)
	q = g.world.center(g.world.cell(q))
	p := g.byPlayer[4]
	p.ore = 1000
	p.research.complete = true
	h := g.createAt(p.ID, "hq", q, true)
	var larvae []*actor
	for range 3 {
		u := g.spawnLarva(h)
		if u == nil {
			t.Fatal("physical local fixture")
		}
		larvae = append(larvae, u)
	}
	c := larvae[0]
	id := c.ID
	fieldCmd(t, g, p.ID, Command{Op: "train", IDs: []int{id}, Kind: bastionPair})
	if c.Kind != cocoonKind || c.broodProject.cost != 160 || p.ore != 840 {
		t.Fatal("paid pair")
	}
	enemy := g.createAt(1, "guard", q.add(vec{-4, 0}), true)
	h.rally = producerRally{enabled: true, goal: q.add(vec{0, 8}), released: 2}
	stage3Refresh(g)
	// Actual destruction adds only the prior three temporary tactical zones.
	g.resolveDamage(enemy, h, h.HP+1)
	g.removeDead()
	if p.out || g.alive(h.ID) != nil || g.alive(id) == nil || c.orphanUntil != 0 || len(g.zones) != 3 {
		t.Fatal("parent loss or tactical zone conflation", p.out, g.zones)
	}
	if c.rally != h.rally {
		t.Fatal("paid cocoon lost last parent rally")
	}
	for _, u := range larvae[1:] {
		if u.Kind != larvaKind || u.orphanUntil != g.tick+150 || u.rally != h.rally {
			t.Fatal("orphan timer", u.orphanUntil, g.tick)
		}
	}
	death := g.tick
	g.tick = death + 149
	for _, u := range larvae[1:] {
		g.stepBroodBody(u)
	}
	if larvae[1].HP <= 0 || larvae[2].HP <= 0 {
		t.Fatal("early expiration")
	}
	if v := broodView(g, p.ID, larvae[1].ID); v.OrphanSec != 1 || len(v.Produces) == 0 {
		t.Fatal("orphan HUD lacks legal grow", v)
	}
	and := larvae[1]
	fieldCmd(t, g, p.ID, Command{Op: "train", IDs: []int{and.ID}, Kind: "worker"})
	if and.Kind != cocoonKind || and.orphanUntil != 0 || p.ore != 790 {
		t.Fatal("orphan cannot start new paid growth")
	}
	g.tick = death + 150
	g.stepBroodBody(larvae[2])
	g.removeDead()
	if g.alive(larvae[2].ID) != nil || g.alive(and.ID) == nil || g.alive(c.ID) == nil || p.ore != 790 {
		t.Fatal("150th tick expiration or paid refund")
	}
	madeBefore := p.made
	popBefore, _ := g.used(p.ID)
	for range 280 {
		if c.HP > 0 {
			g.stepBroodBody(c)
		}
		if and.HP > 0 {
			g.stepBroodBody(and)
		}
	}
	g.removeDead()
	if p.made != madeBefore+3 || g.alive(c.ID) != nil || g.alive(and.ID) != nil {
		t.Fatal("independent paid hatch after parent lost", p.made-madeBefore)
	}
	if pop, _ := g.used(p.ID); pop != popBefore {
		t.Fatal("paid reservation counted twice", pop, popBefore)
	}
	var guard, shield *actor
	for _, e := range g.actors {
		if e.Owner == p.ID {
			if e.Kind == "guard" {
				guard = e
			}
			if e.Kind == bastionShield {
				shield = e
			}
		}
	}
	if guard == nil || shield == nil || guard.partner != shield.ID || shield.partner != guard.ID {
		t.Fatal("orphan paired hatch atomic/reciprocal")
	}
	// Last true building defeat eliminates both existing free body and
	// newly paid body without a resource grant or revived larva.
	home := g.alive(p.hq)
	var free *actor
	for _, e := range g.broodChildren[home.ID] {
		if e.Kind == larvaKind && e.HP > 0 {
			free = e
			break
		}
	}
	if free == nil {
		t.Fatal("starting actual free body")
	}
	fieldCmd(t, g, p.ID, Command{Op: "train", IDs: []int{free.ID}, Kind: "worker"})
	ore := p.ore
	for _, e := range g.solids {
		if e.Owner == p.ID {
			e.HP = 0
		}
	}
	g.removeDead()
	if !p.out || p.ore != ore || g.alive(free.ID) != nil {
		t.Fatal("brood saved defeat or free refund")
	}
	for _, e := range g.actors {
		if e.Owner == p.ID && broodBody(e) {
			t.Fatal("orphan survives last building defeat")
		}
	}
	t.Log("Actual parent destroyed, old 3 tactical zones separate; free at149/direct new paid before150, expiry at150 no refund; existing paid pair and new orphan cocoon grow independently, atomic reciprocal pair and exact reserved cap; last real building kills all free/paid bodies immediately")
}

func TestRecoveryPhysicalBroodReadyWaitsForSupplyNoDoubleCharge(t *testing.T) {
	g, q := stage3Scene(t)
	q = g.world.center(g.world.cell(q))
	p := g.byPlayer[4]
	p.ore = 1000
	h := g.alive(p.hq)
	depot := g.createAt(p.ID, "depot", q, true)
	for i := 0; i < 9; i++ {
		g.createAt(p.ID, "scout", q.add(vec{float64(i) - 4, 4}), true)
	}
	// Starting workers3 +9 scouts =12 live; depot adds8. Reserve one
	// worker while depot present, then lose only the depot before release.
	fieldCmd(t, g, p.ID, Command{Op: "train", Kind: "worker", IDs: []int{h.ID}})
	var c *actor
	for _, e := range g.broodChildren[h.ID] {
		if e.Kind == cocoonKind && e.HP > 0 {
			c = e
			break
		}
	}
	if c == nil || p.ore != 950 {
		t.Fatal("paid project")
	}
	depot.HP = 0
	g.removeDead()
	for range 100 {
		g.stepBroodBody(c)
	}
	if c.HP <= 0 || c.broodProject.done != c.broodProject.ticks || p.ore != 950 {
		t.Fatal("lost cap released/recharged")
	}
	g.createAt(p.ID, "depot", q, true)
	pop0, _ := g.used(p.ID)
	made := p.made
	g.stepBroodBody(c)
	g.removeDead()
	if g.alive(c.ID) != nil || p.made != made+1 {
		t.Fatal("returning capacity did not release once")
	}
	if pop, _ := g.used(p.ID); pop != pop0 {
		t.Fatal("double reservation/live", pop, pop0)
	}
	t.Log("Paid physical cocoon waits at 100% after capacity loss, releases once when actual capacity returns; same population and no new debit")
}

func TestRecoveryPhysicalBroodStartFitsAllExistingBoards(t *testing.T) {
	for _, mapID := range []string{"ring", "delta", "quarry", "reservoir", "dams"} {
		cfg := Config{Map: mapID, Mode: "teams", Objective: "elimination", Expanded: true, Seed: 42, Players: []Player{{ID: 1, Team: 1, Faction: BastionFaction}, {ID: 2, Team: 2, Faction: "forge"}}}
		g := New(cfg)
		if g == nil {
			t.Fatal("board", mapID)
		}
		h := g.alive(g.byPlayer[1].hq)
		if h == nil || g.freeBroodCount(h) != 2 {
			t.Fatal("starting physical 2 didn't fit", mapID)
		}
		for _, u := range g.broodChildren[h.ID] {
			if !g.world.terrainFits(pos(u), cocoonSpec.Radius) {
				t.Fatal("future cocoon needs legal footprint", mapID, pos(u))
			}
		}
	}
	t.Log("Initial real 2/3 local stock physically fits five existing boards in fixed seed 2-seat starts; no new layout or full match")
}

func TestRecoveryPhysicalBroodLastFoundationCancelNoGhostHatch(t *testing.T) {
	g, q := stage3Scene(t)
	q = g.world.center(g.world.cell(q))
	p := g.byPlayer[4]
	p.ore = 1000
	h := g.alive(p.hq)
	free := g.broodChildren[h.ID][0]
	c := g.broodChildren[h.ID][1]
	fieldCmd(t, g, p.ID, Command{Op: "train", IDs: []int{c.ID}, Kind: "worker"})
	// A carrier can provide supply but is not a true building.
	g.createAt(p.ID, carrierKind, q.add(vec{0, 5}), true)
	last := g.createAt(p.ID, "depot", q, false)
	last.paidFoundation = true
	last.paidBuildCost = 35
	last.consumedBuilder = true
	h.HP = 0
	g.removeDead()
	if p.out || free.orphanUntil == 0 || !g.liveBroodBuilding(p.ID) || !g.hasReleaseCapacity(p.ID, "worker") {
		t.Fatal("living paid foundation fixture")
	}
	c.broodProject.done = c.broodProject.ticks - 1
	fieldCmd(t, g, p.ID, Command{Op: "cancel", IDs: []int{last.ID}})
	if g.liveBroodBuilding(p.ID) || p.out || !g.hasReleaseCapacity(p.ID, "worker") {
		t.Fatal("between-tick last foundation loss fixture")
	}
	before, made, events := p.ore, p.made, len(p.events)
	if g.Command(p.ID, Command{Op: "train", IDs: []int{free.ID}, Kind: "worker"}) == nil || g.Command(p.ID, Command{Op: "cancel", IDs: []int{c.ID}, Target: c.broodProject.id}) == nil || p.ore != before {
		t.Fatal("last foundation gone but stale paid command/cancel accepted")
	}
	g.stepBroodBody(c)
	if p.made != made || len(p.events) != events || c.HP <= 0 {
		t.Fatal("ghost ready adult before true defeat")
	}
	g.removeDead()
	if !p.out || g.alive(c.ID) != nil || g.alive(free.ID) != nil || p.ore != before || p.made != made {
		t.Fatal("last-building defeat leaked refund/hatch")
	}
	t.Log("Last paid incomplete building cancelled between steps, carrier cap not victory: direct orphan order/cancel refused, mature body can't release/emit ready before actual elimination, no extra salt/refund")
}

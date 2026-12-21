package sim

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"testing"
)

func stopForCargo(t *testing.T, g *Game, p *playerState) {
	t.Helper()
	var ids []int
	for _, a := range g.actors {
		if a.Owner == p.ID && a.Kind == "worker" && a.HP > 0 {
			ids = append(ids, a.ID)
		}
	}
	if len(ids) > 0 {
		fixedIssue(t, g, p.ID, Command{Op: "stop", IDs: ids})
	}
}

func paidSharedMapDelivery(t *testing.T, id string, seat int, front float64) (loaded, delivered int) {
	t.Helper()
	g := fixedGame(id, "elimination", 4, 0)
	m := g.world.middle()
	p := g.byPlayer[seat]
	var ally *playerState
	for _, v := range g.players {
		if v.ID != seat && v.Team == p.Team {
			ally = v
			break
		}
	}
	side := math.Copysign(1, p.home.x-m.x)
	builder := fixedActor(g, ally.ID, "worker")
	carrier := fixedActor(g, p.ID, "worker")
	var patch, site, loadAt vec
	if id == quarryMap {
		patch, site, loadAt = m.add(vec{0, 1}), m.add(vec{side * 4, 5}), m.add(vec{side * 2, 2})
		fixedDrive(t, g, builder, "allied paid quarry construction", m.add(vec{side * 18, 1}), m.add(vec{side * 8, 1}), m.add(vec{side * 5, 4}))
		fixedDrive(t, g, carrier, "same shore miner", m.add(vec{side * 18, 1}), m.add(vec{side * 8, 1}), loadAt)
	} else {
		patch, site, loadAt = m.add(vec{0, front * 17}), m.add(vec{side * 4, front * 19}), m.add(vec{side * 2, front * 17})
		fixedDrive(t, g, builder, "allied paid dam depot", m.add(vec{side * 20, front * 17}), m.add(vec{side * 9, front * 17}), m.add(vec{side * 5, front * 18}))
		fixedDrive(t, g, carrier, "same dam from own rear", m.add(vec{side * 20, front * 17}), m.add(vec{side * 9, front * 17}), loadAt)
	}
	dep := fixedBuild(t, g, builder, "depot", site, 0)
	fixedUntil(t, g, 250, "ready real allied depot", func() bool { return dep.Build == 1 })
	o := fixedDeposit(g, patch)
	if o == nil || !g.canSee(p, o) || !g.canSee(p, dep) || g.nearestDrop(carrier) == dep {
		t.Fatal("invalid paid client-visible ally fixture", id, side, front)
	}
	for _, s := range g.players {
		stopForCargo(t, g, s)
	}
	oldOre, oldMined := p.ore, p.mined
	allyOre, allyMined := ally.ore, ally.mined
	for _, u := range g.players {
		// A stopped miner may have a carried load, but it is not delivered
		// during the observation window unless sent to mine again.
		if u.ore > 1200-6 {
			t.Fatal("unexpected balance too high in normal paid fixture")
		}
	}
	fixedIssue(t, g, p.ID, Command{Op: "mine", IDs: []int{carrier.ID}, Target: o.ID})
	fixedUntil(t, g, 140, "actual extraction of first 6", func() bool { return carrier.cargo == 6 })
	loaded = g.tick
	trip := carrier.returnTrip
	if !trip.ally || trip.id != dep.ID || !trip.hasStand {
		t.Fatalf("%s seat %d front %.0f: did not prove the legal visible ally approach; trip %+v start %+v target %+v",
			id, seat, front, trip, pos(carrier), pos(dep))
	}
	fixedUntil(t, g, 175, "real deposit into allied destination", func() bool { return carrier.cargo == 0 })
	delivered = g.tick
	if p.ore != oldOre+6 || p.mined != oldMined+6 || ally.ore != allyOre || ally.mined != allyMined ||
		math.Hypot(carrier.X-dep.X, carrier.Y-dep.Y) > interactionRange(carrier, dep)+1e-8 {
		t.Fatal("one delivery was not entirely credited to the real worker owner", p.ore, ally.ore, pos(carrier), pos(dep))
	}
	t.Logf("paid %s seat %d front %.0f: load t%d, delivered t%d (+%d), 6 own / 0 ally, stand %v", id, seat, front, loaded, delivered, delivered-loaded, trip.stand)
	return
}

func TestPaidAlliedDepotRoutesQuarryAndBothDams(t *testing.T) {
	for _, id := range []string{quarryMap, damsMap} {
		fronts := []float64{1}
		if id == damsMap {
			fronts = []float64{-1, 1}
		}
		for _, front := range fronts {
			for _, seat := range []int{1, 2} {
				t.Run(fmt.Sprintf("%s/%d/%g", id, seat, front), func(t *testing.T) { paidSharedMapDelivery(t, id, seat, front) })
			}
		}
	}
}

// Small isolated navigation/credit fixtures. Only the paid-map test above
// stands for a match; here actor placement and fog can be explicitly isolated.
func closedCargoWorld(t *testing.T) (*Game, *actor, *actor, *actor) {
	t.Helper()
	g := fixedGame(quarryMap, "elimination", 4, 0)
	for _, a := range g.actors {
		if a.Kind != "hq" {
			a.HP = 0
		} else {
			a.spec.Sight = 0
		}
	}
	g.removeDead()
	// Flat known compartment, far from stock HQs.
	for i := range g.world.terrain {
		g.world.terrain[i] = '.'
	}
	g.world.sightCache = make(map[int][]uint16)
	e := g.createAt(1, "worker", vec{30.5, 36.5}, true)
	own := g.createAt(1, "depot", vec{22.5, 36.5}, true)
	ally := g.createAt(3, "depot", vec{36.5, 36.5}, true)
	g.reveal()
	for i := range g.byPlayer[1].memory {
		g.byPlayer[1].memory[i] = '.'
	}
	return g, e, own, ally
}

func TestCargoPlannerCompleteKnownCostNotDistanceOrTie(t *testing.T) {
	for _, n := range []string{"ally", "tie", "wall", "unknown", "unfinished", "foreign", "budget"} {
		t.Run(n, func(t *testing.T) {
			g, e, own, ally := closedCargoWorld(t)
			p := g.byPlayer[1]
			switch n {
			case "tie":
				own.X = 24.5 // equal known cost
			case "wall":
				for y := 1; y < 39; y++ {
					i := g.world.idx(34, y)
					g.world.terrain[i] = '#'
					p.memory[i] = '#'
				}
			case "unknown":
				for y := 0; y < g.world.width(); y++ {
					i := g.world.idx(34, y)
					p.memory[i] = '?'
					g.teamSight[p.Team][i] = 0
				}
			case "unfinished":
				ally.Build = .7
			case "foreign":
				ally.Owner = 2
			case "budget":
				g.depotPlans = depotPlansPerTick
			}
			g.grid.dirty = true
			e.cargo = 6
			g.beginTeamCargo(e, p)
			if e.returnTrip.ally != (n == "ally") || (n != "ally" && e.returnTrip.id != own.ID) {
				t.Fatal("wrong outcome for full/tied/uncertain route", n, e.returnTrip, g.depotPlans)
			}
			if (n == "tie" || n == "wall") && !e.returnTrip.hasStand {
				t.Fatal("expected a completely proved cheaper or equal own stand", n, e.returnTrip)
			}
			if n == "ally" && (!e.returnTrip.hasStand || math.Abs(distance(e.returnTrip.stand, pos(ally))) > interactionRange(e, ally)-.15+1e-8) {
				t.Fatal("not a proven stand with the walk tolerance", e.returnTrip)
			}
		})
	}
}

func TestSharedCargoKeepsChoiceAndDoesNotLearnHiddenLoss(t *testing.T) {
	g, a, own, ally := closedCargoWorld(t)
	h, b, secondOwn, missing := closedCargoWorld(t)
	a.X, b.X = 27.5, 27.5
	own.X, secondOwn.X = 15.5, 15.5
	g.grid.dirty, h.grid.dirty = true, true
	g.reveal()
	h.reveal()
	p, q := g.byPlayer[1], h.byPlayer[1]
	for _, s := range []struct {
		game  *Game
		e     *actor
		owner *playerState
		depot *actor
	}{{g, a, p, ally}, {h, b, q, missing}} {
		s.e.cargo = 6
		s.game.beginTeamCargo(s.e, s.owner)
		if !s.e.returnTrip.ally {
			t.Fatal("must first prove the known live ally")
		}
		near := s.game.createAt(3, "depot", vec{33.5, 39.5}, true)
		near.spec.Sight = 0
		s.depot.spec.Sight = 0 // test-only: depot ordinarily supplies its own vision to teammates.
		s.game.reveal()
		setOrder(s.e, "", vec{}, 0)
		setOrder(s.e, "mine", vec{}, 0) // same load, queued leg intentionally cancelled/restarted.
	}
	missing.HP = 0
	h.removeDead()
	h.reveal()
	startOre := p.ore
	same := 0
	for i := 0; i < 70; i++ {
		tile := g.world.cell(pos(ally))
		if g.teamSight[p.Team][tile] == 2 || h.teamSight[q.Team][tile] == 2 {
			break
		}
		x, _ := json.Marshal(g.View(1))
		y, _ := json.Marshal(h.View(1))
		if !bytes.Equal(x, y) || pos(a) != pos(b) || a.returnTrip.id != b.returnTrip.id || a.cargo != 6 || b.cargo != 6 || p.ore != q.ore {
			t.Fatal("hidden alive/dead twin distinguishes route or wire", i, pos(a), pos(b), a.returnTrip, b.returnTrip)
		}
		same++
		g.Step()
		h.Step()
	}
	if same < 12 {
		t.Fatal("fog twin did not remain meaningfully indistinguishable", same)
	}
	fixedUntil(t, g, 110, "live original after visibility", func() bool { return a.cargo == 0 })
	fixedUntil(t, h, 200, "fallback to own after visible empty center", func() bool { return b.cargo == 0 })
	if p.ore != startOre+6 || q.ore != startOre+6 || p.mined != 6 || q.mined != 6 ||
		distance(pos(a), pos(ally)) > interactionRange(a, ally)+1e-8 || distance(pos(b), pos(own)) > interactionRange(b, own)+1e-8 {
		t.Fatal("lost or double-counted load, or switched to new ally", p.ore, q.ore, pos(a), pos(b))
	}
	t.Logf("%d ticks byte-for-byte equal prior to seeing the remembered centre; 6 in each timeline, same known goal until observed", same)
}

func TestSharedCargoUncappedAndOnlyOwnLedger(t *testing.T) {
	g, e, _, ally := closedCargoWorld(t)
	p, q := g.byPlayer[1], g.byPlayer[3]
	e.cargo = 6
	p.ore = 1198
	g.beginTeamCargo(e, p)
	if e.returnTrip.id != ally.ID {
		t.Fatal("not allied")
	}
	e.X, e.Y = e.returnTrip.stand.x, e.returnTrip.stand.y
	g.reveal()
	g.teamDelivery(e, p)
	if p.ore != 1204 || e.cargo != 0 || p.mined != 6 || q.ore != startOre || q.mined != 0 || e.returnTrip.enabled {
		t.Fatal("delivery crossing 1200 must fully credit the worker owner")
	}
	p.refund(75)
	if p.ore != 1279 || p.refunded != 75 {
		t.Fatal("refund above 1200 was truncated")
	}

}

func TestSharedCargoOwnHQFractionalStandKeepsOrdinaryCredit(t *testing.T) {
	g, e, own, ally := closedCargoWorld(t)
	p := g.byPlayer[1]
	h := g.alive(p.hq)
	h.X, h.Y = own.X, own.Y
	own.HP = 0
	ally.X += 4
	g.removeDead()
	g.reveal()
	e.cargo = 6
	setOrder(e, "mine", vec{}, 0)
	g.beginTeamCargo(e, p)
	trip := e.returnTrip
	if trip.id != h.ID || trip.ally || !trip.hasStand || distance(trip.stand, pos(h)) > interactionRange(e, h)-.15+1e-8 {
		t.Fatal("shorter own HQ must use a complete safe fractional stand", trip, pos(h))
	}
	fixedUntil(t, g, 115, "ordinary own HQ sum from proved stand", func() bool { return e.cargo == 0 })
	if p.mined != 6 || p.ore != startOre+6 || distance(pos(e), pos(h)) > interactionRange(e, h)+1e-8 {
		t.Fatal("own HQ actual credit was not 6 within old range")
	}
}

func TestPaidTaranDestroysVisibleAlliedDepotAfterLoad(t *testing.T) {
	g := fixedGame(damsMap, "elimination", 4, 0)
	p, enemy, ally := g.byPlayer[1], g.byPlayer[2], g.byPlayer[3]
	heavy := fixedTrainHeavy(t, g, enemy.ID)
	m := g.world.middle()
	carrier, builder := fixedActor(g, p.ID, "worker"), fixedActor(g, ally.ID, "worker")
	ore := fixedDeposit(g, m.add(vec{0, -17}))
	fixedDrive(t, g, builder, "build site guarded by no simulated attacker", m.add(vec{-20, -17}), m.add(vec{-9, -17}), m.add(vec{-8, -18}))
	depot := fixedBuild(t, g, builder, "depot", m.add(vec{-7, -19}), 0)
	fixedUntil(t, g, 240, "actual paid depot", func() bool { return depot.Build == 1 })
	fixedDrive(t, g, carrier, "ordinary carrier observes central deposit", m.add(vec{-20, -17}), m.add(vec{-9, -17}), m.add(vec{-2, -17}))
	fixedDrive(t, g, heavy, "actual threat takes North Dam", m.add(vec{20, -17}), m.add(vec{9, -17}), m.add(vec{-4, -17}))
	if !g.canSee(enemy, depot) {
		t.Fatal("attacker has not legitimately seen target")
	}
	fixedIssue(t, g, heavy.Owner, Command{Op: "attack", IDs: []int{heavy.ID}, Target: depot.ID})
	fixedUntil(t, g, 240, "only real shots lower readiness health", func() bool { return depot.HP > 0 && depot.HP <= int(math.Round(1.5*float64(heavy.spec.Damage))) })
	fixedDrive(t, g, heavy, "retreat outside firing circle to wait", m.add(vec{-4, -17}))
	if depot.HP <= 0 {
		t.Fatal("fixture must leave a real standing depot until loading")
	}
	for _, seat := range g.players {
		stopForCargo(t, g, seat)
	}
	stock, stockAlly := p.ore, ally.ore
	credit, creditAlly := p.mined, ally.mined
	fixedIssue(t, g, carrier.Owner, Command{Op: "mine", IDs: []int{carrier.ID}, Target: ore.ID})
	fixedUntil(t, g, 145, "carrier actually extracts into the still-living allied route", func() bool { return carrier.cargo == 6 })
	if carrier.returnTrip.id != depot.ID || !carrier.returnTrip.ally {
		t.Fatal("needs a real locked ally target", carrier.returnTrip)
	}
	loaded := g.tick
	fixedIssue(t, g, heavy.Owner, Command{Op: "attack", IDs: []int{heavy.ID}, Target: depot.ID})
	fixedUntil(t, g, 38, "paid Taran really destroys depot after load", func() bool { return depot.HP <= 0 })
	killed := g.tick
	if carrier.cargo != 6 || p.ore != stock {
		t.Fatal("loan already credited/dropped before destruction", killed, loaded, carrier.cargo)
	}
	fixedIssue(t, g, heavy.Owner, Command{Op: "move", IDs: []int{heavy.ID}, X: m.x + 8, Y: m.y - 17})
	fixedUntil(t, g, 260, "fallback with the full same load", func() bool { return carrier.cargo == 0 })
	if p.ore != stock+6 || p.mined != credit+6 || ally.ore != stockAlly || ally.mined != creditAlly || carrier.HP <= 0 ||
		distance(pos(carrier), pos(g.alive(p.hq))) > interactionRange(carrier, g.alive(p.hq))+1e-8 {
		t.Fatal("original load not faithfully delivered at its own HQ", p.ore, ally.ore, pos(carrier))
	}
	t.Logf("real bought Taran destroyed loaded t%d depot on t%d, unchanged 6 credited to owner at own HQ t%d", loaded, killed, g.tick)
}

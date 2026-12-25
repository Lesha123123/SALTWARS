package sim

import (
	"bytes"
	"reflect"
	"slices"
	"testing"
)

func viewContains(g *Game, observer, target int) bool {
	return slices.ContainsFunc(g.View(observer).Entities, func(e Entity) bool { return e.ID == target })
}

func TestPostmatchCarrierSightAcrossHighGround(t *testing.T) {
	g, q := stage3Scene(t)
	q = g.world.center(g.world.cell(q))
	fixtureOpenPatch(g, q, 20)
	tags := bytes.Repeat([]byte{elevLow}, len(g.world.terrain))
	x, y := g.world.xy(g.world.cell(q))
	for yy := y - 11; yy <= y+11; yy++ {
		g.world.terrain[g.world.idx(x+2, yy)] = '#'
		tags[g.world.idx(x+2, yy)] = elevCliff
		g.world.terrain[g.world.idx(x+3, yy)] = '#' // ordinary opaque rock
		for xx := x + 4; xx <= x+12; xx++ {
			tags[g.world.idx(xx, yy)] = elevHigh
		}
	}
	g.world.setElevation(string(tags))
	p := g.byPlayer[4]
	ally := g.byPlayer[2]
	foe := g.byPlayer[1]
	depot := g.createAt(p.ID, "depot", q, true)
	target := g.createAt(foe.ID, "observer", q.add(vec{10, 0}), true)
	outside := g.createAt(foe.ID, "observer", q.add(vec{11, 0}), true)
	stage3Refresh(g)
	if g.canSee(p, target) || g.canSee(ally, target) || viewContains(g, p.ID, target.ID) {
		t.Fatal("ordinary depot saw uphill through solid ridge")
	}
	depot.Mod = "carrier"
	g.completeBroodMorph(depot)
	stage3Refresh(g)
	if g.sightRadius(p, depot, g.tick) != carrierSight || !g.canSee(p, target) || !g.canSee(ally, target) || !viewContains(g, ally.ID, target.ID) {
		t.Fatal("airborne 10m sight did not reach own team")
	}
	if g.canSee(p, outside) || viewContains(g, ally.ID, outside.ID) || g.canSee(foe, depot) || viewContains(g, foe.ID, depot.ID) {
		t.Fatal("sight exceeded radius or reflected to opponent")
	}
	// Air writes cover the exact circle without contaminating ground rays.
	from, to := g.world.cell(q), g.world.cell(pos(target))
	air := make([]byte, len(g.world.terrain))
	cacheCount := len(g.world.sightCache)
	g.world.revealAir(from, carrierSight, air)
	if air[to] != 2 || bytes.Count(air, []byte{2}) != 317 || len(g.world.sightCache) != cacheCount || slices.Contains(g.world.visibleFrom(from, carrierSight), uint16(to)) {
		t.Fatal("airborne vision leaked beyond circle or contaminated ground optics")
	}
	if depot.spec.Damage != 0 || g.actorProvidedCap(depot) != 8 || structureTarget(depot) {
		t.Fatal("sight changed combat, supply or victory classification")
	}
	// Over the obstructing rock itself, sight remains continuous.
	depot.X = q.x + 2
	stage3Refresh(g)
	if !g.canSee(p, outside) || !g.canSee(ally, outside) || g.world.ground(g.world.cell(pos(depot))) {
		t.Fatal("carrier lost vision above a cliff")
	}
	depot.HP = 0
	stage3Refresh(g)
	if g.canSee(p, target) || viewContains(g, ally.ID, target.ID) || g.View(p.ID).Fog[to] != '1' {
		t.Fatal("dead carrier still sees, or explored memory disappeared")
	}
	if s := StandardRules().Rosters[BastionFaction][carrierKind]; s.Sight != carrierSight || s.StandardSight != carrierSight {
		t.Fatal("catalogue sight mismatch", s)
	}
}

func TestPostmatchConstructionSightStartsAtPhysicalFoundation(t *testing.T) {
	for _, owner := range []int{1, 2, 3, 4} {
		g, q := stage3Scene(t)
		p := g.byPlayer[owner]
		t.Run(p.Faction, func(t *testing.T) {
			// An isolated flat site, with an ordinary paid order executed by a
			// real worker. Remove authored contact/elevation only in the fixture.
			q = g.world.center(g.world.cell(q))
			fixtureOpenPatch(g, q, 20)
			g.world.contact = nil
			g.world.setElevation("")
			g.grid.dirty = true
			worker := firstActor(g, owner, "worker")
			p.ore = 2000
			worker.X, worker.Y = q.x-3, q.y
			stage3Refresh(g)
			worker.X = q.x - 14
			stage3Refresh(g)
			cell := g.world.cell(q)
			if p.memory[cell] != '.' || g.teamSight[p.Team][cell] != 0 {
				t.Fatal("site not remembered in fog", p.memory[cell], g.teamSight[p.Team][cell])
			}
			before := append([]byte(nil), g.teamSight[p.Team]...)
			fieldCmd(t, g, owner, fieldBuild("depot", q, false, worker.ID))
			g.reveal()
			if findOwnedSite(g, owner, "depot", q) != nil || len(g.buildPlans) != 1 || !reflect.DeepEqual(before, g.teamSight[p.Team]) {
				t.Fatal("reserved plan disclosed the scene before arrival")
			}
			if !fieldAdvance(g, 240, func() bool { return findOwnedSite(g, owner, "depot", q) != nil }) {
				t.Fatal("worker never installed physical foundation", worker.ord)
			}
			b := findOwnedSite(g, owner, "depot", q)
			if !b.started || b.Build >= 1 || g.sightRadius(p, b, g.tick) != constructionSight {
				t.Fatal("real construction sight missing", b.started, b.Build)
			}
			// Deliberately isolate the new building from the worker's larger
			// vision, including a builder who has already become the building.
			if worker.HP > 0 {
				worker.X = q.x - 14
				setOrder(worker, "hold", pos(worker), 0)
			}
			near := g.world.cell(q.add(vec{4, 0}))
			far := g.world.cell(q.add(vec{5, 0}))
			stage3Refresh(g)
			if g.teamSight[p.Team][near] != 2 || g.teamSight[p.Team][far] == 2 {
				t.Fatal("construction circle not exactly four metres")
			}
			ally := 0
			for _, other := range g.players {
				if other.ID != owner && other.Team == p.Team {
					ally = other.ID
				}
			}
			if ally == 0 || g.View(ally).Fog[near] != '2' {
				t.Fatal("team did not share constructing-site sight")
			}
			b.Build = 1
			stage3Refresh(g)
			if g.teamSight[p.Team][far] != 2 || g.sightRadius(p, b, g.tick) != 10 {
				t.Fatal("completed building did not regain full sight")
			}
			b.HP = 0
			ghost := g.createAt(owner, "depot", q, false)
			stage3Refresh(g)
			if ghost.started || g.sightRadius(p, ghost, g.tick) != 0 || g.teamSight[p.Team][cell] == 2 {
				t.Fatal("empty foundation falsely reveals")
			}
			ghost.Build = .25 // already worked, even if currently abandoned
			stage3Refresh(g)
			if g.sightRadius(p, ghost, g.tick) != constructionSight || g.teamSight[p.Team][near] != 2 {
				t.Fatal("started, stalled foundation loses its small circle")
			}
		})
	}
	if StandardRules().ConstructionSight != constructionSight || Catalog().ConstructionSight != 0 {
		t.Fatal("standard/classic public rules mixed")
	}
	old := New(Config{Players: []Player{{ID: 1}, {ID: 2}}})
	cp := old.byPlayer[1]
	f := old.createAt(cp.ID, "depot", cp.home, false)
	if old.sightRadius(cp, f, old.tick) != 2 {
		t.Fatal("Classic empty foundation sight changed")
	}
}

func TestPostmatchNonSightConstructionExceptions(t *testing.T) {
	g, q := stage3Scene(t)
	for _, a := range []*actor{
		g.createAt(3, siphonKind, q, false),
		g.createAt(4, tumorKind, q, false),
		g.createAt(4, cocoonKind, q, false),
		g.createAt(2, "scout", q, false),
	} {
		a.started, a.Build = true, .5
		if g.sightRadius(g.byPlayer[a.Owner], a, g.tick) != 0 {
			t.Fatal("previously non-sight actor gained construction sight", a.Kind)
		}
	}
}

func TestPostmatchCarrierRevealsAlliedPendingSiphon(t *testing.T) {
	g, h, v, k := irisHiddenExpansion(t)
	g.byPlayer[2].Faction = BastionFaction
	q := pos(v)
	flyer := g.createAt(2, carrierKind, q.add(vec{-12, 0}), true)
	g.irisHQReady(h, false)
	stage3Refresh(g)
	if !g.iris.pending[k] || g.iris.granted[k] || g.canSee(g.byPlayer[1], v) {
		t.Fatal("pending site already visible")
	}
	fieldCmd(t, g, 2, fieldMove(q.add(vec{-8, 0}), false, flyer.ID))
	if !fieldAdvance(g, 100, func() bool { return g.iris.granted[k] }) {
		t.Fatal("moving allied flyer failed to wake pending Siphon grant")
	}
	ss := irisStructures(g, 1, siphonKind)
	if len(ss) != 1 || g.iris.pending[k] || ss[0].siphonOre != v.ID || g.canSee(g.byPlayer[3], ss[0]) {
		t.Fatal("grant was duplicated or exposed outside the team")
	}
}

package sim

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
)

func blockedCell(s State, q vec) bool {
	i := int(q.y)*s.W + int(q.x)
	for _, run := range strings.Split(s.BuildBlocked, ";") {
		pair := strings.Split(run, ",")
		if len(pair) != 2 {
			continue
		}
		start, e1 := strconv.Atoi(pair[0])
		length, e2 := strconv.Atoi(pair[1])
		if e1 == nil && e2 == nil && i >= start && i < start+length {
			return true
		}
	}
	return false
}

// A legal pair in the old circle-only test: the two future stencils share
// one column of cells, without physically overlapping.
func footprintPair(t *testing.T, g *Game, p *playerState) (vec, vec) {
	t.Helper()
	r := siteFootprintRadius("depot", g.spec(p, "depot").Radius)
	legal := func(q vec) bool {
		if !g.siteInSight(p, q, r) || !knownBuildGround(g, p, q, r) || !g.world.flatFoundation(q, r) ||
			!g.clearAt(q, r, 0, true) || g.staticFootprintConflict(p, q, r, true, 0) ||
			g.forbiddenSlime(p, q, r, true) || g.openKnownApproaches(p, q, r-foundationMargin) < 2 {
			return false
		}
		for _, a := range g.stations {
			if distance(pos(a), q) < r+a.spec.Radius+.85 {
				return false
			}
		}
		return true
	}
	for dy := -8; dy <= 8; dy++ {
		for dx := -8; dx <= 8; dx++ {
			a := g.world.center(g.world.cell(p.home.add(vec{float64(dx), float64(dy)})))
			b := a.add(vec{2, 0})
			if legal(a) && legal(b) && distance(a, b) >= r+r-foundationMargin && footprintsOverlap(a, r, b, r) {
				return a, b
			}
		}
	}
	t.Fatal("fixture needs two individually legal non-overlapping circles and a shared cell")
	return vec{}, vec{}
}

func TestStandardBuildFootprintsReservationAllRaces(t *testing.T) {
	for id := 1; id <= 4; id++ {
		t.Run(fmt.Sprint(id), func(t *testing.T) {
			g, p, u := stage2Fixture(4, id)
			ids := mineWorkers(g, id)
			v := g.alive(ids[1])
			if v == u {
				v = g.alive(ids[0])
			}
			a, b := footprintPair(t, g, p)
			cost := g.spec(p, "depot").Cost
			initial := p.ore
			opponent := id%4 + 1
			otherMask := g.View(opponent).BuildBlocked
			if blockedCell(g.View(id), a) || blockedCell(g.View(id), b) {
				t.Fatal("initial legal pair falsely painted occupied")
			}
			fieldCmd(t, g, id, fieldBuild("depot", a, false, u.ID))
			broke := g.View(id)
			if !blockedCell(broke, a) || !blockedCell(broke, a.add(vec{1, 0})) || g.View(opponent).BuildBlocked != otherMask {
				t.Fatal("own footprint not published, or foreign paid plan exposed")
			}
			for _, c := range []Command{fieldBuild("tower", a, false, v.ID), fieldBuild("depot", b, false, v.ID), fieldBuild("depot", b, true, u.ID)} {
				if g.Command(id, c) == nil || p.ore != initial-cost || len(g.buildPlans) != 1 {
					t.Fatalf("reserved shared cell accepted/debited: %+v, ore=%d plans=%d", c, p.ore, len(g.buildPlans))
				}
			}
			// Same kind and centre is deliberately an idempotent helper.
			fieldCmd(t, g, id, fieldBuild("depot", a, false, v.ID))
			if p.ore != initial-cost || len(g.buildPlans) != 1 {
				t.Fatal("helper paid a second time")
			}
			fieldCmd(t, g, id, Command{Op: "stop", IDs: []int{u.ID}})
			if !blockedCell(g.View(id), a) || p.ore != initial-cost {
				t.Fatal("one helper released the other helper's reservation")
			}
			v.HP = 0
			g.removeDead()
			if blockedCell(g.View(id), a) || p.ore != initial || len(g.buildPlans) != 0 {
				t.Fatal("last reference did not free cells and refund once")
			}
			fieldCmd(t, g, id, fieldBuild("depot", b, false, u.ID))
			if p.ore != initial-cost {
				t.Fatal("released footprint could not be acquired again")
			}
		})
	}
}

func TestStandardBuildFootprintsReadyAndFoundation(t *testing.T) {
	for id := 1; id <= 4; id++ {
		g, p, u := stage2Fixture(4, id)
		a, b := footprintPair(t, g, p)
		x := g.createAt(id, "depot", a, false)
		x.started = true
		g.reveal()
		initial := p.ore
		for _, build := range []float64{.01, 1} {
			x.Build = build
			if g.Command(id, fieldBuild("depot", b, false, u.ID)) == nil || p.ore != initial || !blockedCell(g.View(id), a.add(vec{1, 0})) {
				t.Fatalf("race %d real foundation/ready shared cell accepted at Build %.2f", id, build)
			}
		}
		x.HP = 0
		g.removeDead()
		if blockedCell(g.View(id), a.add(vec{1, 0})) {
			t.Fatal("dead structure footprint remained")
		}
		fieldCmd(t, g, id, fieldBuild("depot", b, false, u.ID))
	}
}

func TestStandardBuildFootprintsBoundaryAndRollback(t *testing.T) {
	q := vec{10.5, 10.5}
	if !cellCovered(q, .87, 11, 11) || cellCovered(q, .5, 11, 10) || !cellCovered(q, .500001, 11, 10) {
		t.Fatal("positive intersection vs exact tangent distinction")
	}
	if !footprintsOverlap(q, .87, q.add(vec{2, 0}), .87) || footprintsOverlap(q, .87, q.add(vec{3, 0}), .87) {
		t.Fatal("shared cell rule admits physical gap incorrectly or rejects disjoint cells")
	}
	g, p, u := stage2Fixture(2, 1)
	a, _ := footprintPair(t, g, p)
	initial := p.ore
	// Occupying even one diagonal stencil cell with known rock is rejected.
	cell := g.world.cell(a.add(vec{1, 1}))
	old := g.world.terrain[cell]
	g.world.terrain[cell] = '#'
	g.reveal()
	if g.Command(p.ID, fieldBuild("depot", a, false, u.ID)) == nil || p.ore != initial {
		t.Fatal("positive rock cell overlap was admitted")
	}
	g.world.terrain[cell] = old
	g.reveal()
	fieldCmd(t, g, p.ID, fieldMove(pos(u).add(vec{0, 2}), false, u.ID))
	fieldCmd(t, g, p.ID, fieldBuild("depot", a, true, u.ID))
	if !blockedCell(g.View(p.ID), a) {
		t.Fatal("queued reservation missing")
	}
	fieldCmd(t, g, p.ID, Command{Op: "undo-step", IDs: []int{u.ID}})
	if blockedCell(g.View(p.ID), a) || p.ore != initial {
		t.Fatal("undo released neither cells nor payment")
	}
}

func TestStandardBuildFootprintsFirstPhysicalArrival(t *testing.T) {
	g := New(liveBoard("dams", 2))
	p1, p2 := g.byPlayer[1], g.byPlayer[2]
	for _, a := range g.actors {
		if a.Kind == "worker" {
			setOrder(a, "", vec{}, 0)
		}
	}
	// Both workers can see the site, but owner 1 is farther away. Find a
	// fixture with no actual existing static footprint or relay obstacle.
	q := g.world.middle().add(vec{7, 3})
	q = g.world.center(g.world.cell(q))
	fixtureOpenPatch(g, q, 14)
	a, b := firstActor(g, 1, "worker"), firstActor(g, 2, "worker")
	a.X, a.Y = q.x-5, q.y
	b.X, b.Y = q.x+1.30, q.y
	g.reveal()
	p1.ore, p2.ore = 1000, 1000
	if g.staticFootprintConflict(p1, q, .87, false, 0) {
		t.Fatal("fixture has static blocker", q)
	}
	fieldCmd(t, g, 1, fieldBuild("depot", q, false, a.ID))
	if !blockedCell(g.View(1), q) || blockedCell(g.View(2), q) {
		t.Fatal("opponent inferred or own mask missing")
	}
	fieldCmd(t, g, 2, fieldBuild("depot", q, false, b.ID))
	if len(g.buildPlans) != 2 {
		t.Fatal("first click globally pre-empted other owner")
	}
	if !fieldAdvance(g, 120, func() bool { return findOwnedSite(g, 2, "depot", q) != nil }) {
		t.Fatal("second click, first actual arrival could not place")
	}
	fieldAdvance(g, 200, func() bool { return len(g.buildPlans) == 0 })
	if findOwnedSite(g, 1, "depot", q) != nil || p1.ore != 1000 || p2.ore != 1000-g.spec(p2, "depot").Cost {
		t.Fatal("physical race lost refund or produced overlap", p1.ore, p2.ore)
	}
}

func TestStandardBuildFootprintsSightBeforeSharedCorner(t *testing.T) {
	g, p, _ := stage2Fixture(2, 1)
	q := g.world.center(g.world.cell(p.home.add(vec{4, 4})))
	fixtureOpenPatch(g, q, 5)
	g.reveal()
	r := siteFootprintRadius("tower", g.spec(p, "tower").Radius)
	ne := q.add(vec{2, 2})
	i := g.world.cell(ne)
	// Use a deterministic sight fixture. The legacy circle envelope does
	// not reach this centre, whereas the two occupied cells can overlap.
	for y := int(q.y) - 4; y <= int(q.y)+4; y++ {
		for x := int(q.x) - 4; x <= int(q.x)+4; x++ {
			j := g.world.idx(x, y)
			g.teamSight[p.Team][j] = 2
			p.memory[j] = '.'
		}
	}
	g.teamSight[p.Team][i] = 1
	if !g.siteInSight(p, q, r) || !footprintsOverlap(q, r, ne, r) || g.buildStampInSight(p, q, r) {
		t.Fatal("shared-corner site lacks required observation")
	}
	g.createAt(2, "tower", ne, true)
	if g.buildStampInSight(p, q, r) {
		t.Fatal("hidden actual occupancy must not change visibility requirement")
	}
	g.teamSight[p.Team][i] = 2
	if !g.buildStampInSight(p, q, r) {
		t.Fatal("observed shared corner rejected for sight")
	}
}

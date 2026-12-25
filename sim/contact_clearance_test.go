package sim

import (
	"fmt"
	"math"
	"reflect"
	"testing"
)

// 178 is a synthetic scaled trace for algorithm/work-count validation, not
// authored art or a new map layout. Production uses only exact 130/154 trace.
func clearanceWorld(n int) world {
	w := world{size: n, terrain: make([]byte, n*n), sightCache: make(map[int][]uint16)}
	if n == 130 || n == 154 {
		w.installContact(quarryMap)
		return w
	}
	if n != 178 {
		panic(n)
	}
	scale := float64(n) / 154
	var scaled [][]vec
	for _, p := range quarryContacts[154] {
		q := make([]vec, len(p))
		for i, v := range p {
			q[i] = v.scale(scale)
		}
		scaled = append(scaled, q)
	}
	w.installContactRaw(scaled)
	return w
}

type geometryWork struct{ queries, fast, oldCellReadsAvoided int }

func (w *world) countEmptyRectangle(c *geometryWork, ax, ay, bx, by int) {
	c.queries++
	if w.contact.emptyRect(ax, ay, bx, by) {
		c.fast++
		c.oldCellReadsAvoided += (bx - ax + 1) * (by - ay + 1)
	}
}
func TestContactClearanceExactHistorical(t *testing.T) {
	for _, n := range []int{154, 178} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			w := clearanceWorld(n)
			var disk, sweep geometryWork
			// Boundary known/unknown filtering exercises the identical prior narrow
			// geometry. Nothing fast-paths a rectangle with real body/partial edge.
			known := func(i int) bool { return i%3 == 0 || i/n%2 == 0 }
			for i := range w.terrain {
				x, y := w.xy(i)
				for _, r := range []float64{.26, .47, .87} {
					for _, q := range []vec{w.center(i), {float64(x) + .18, float64(y) + .79}} {
						want := w.contactFitsHistorical(q, r, nil)
						if got := w.contactFits(q, r, nil); got != want {
							t.Fatalf("physical disk %v r%v got%v want%v", q, r, got, want)
						}
						if got, want := w.contactFits(q, r, known), w.contactFitsHistorical(q, r, known); got != want {
							t.Fatalf("partial known disk %v/%v", q, r)
						}
						if q.x-r >= 0 && q.y-r >= 0 && q.x+r < float64(n) && q.y+r < float64(n) {
							w.countEmptyRectangle(&disk, int(q.x-r), int(q.y-r), int(q.x+r), int(q.y+r))
						}
					}
				}
				for _, r := range []float64{.26, .47} {
					for _, dir := range []vec{{.35, .17}, {-.35, .17}, {.17, -.35}, {1, 1}} {
						a, b := w.center(i), w.center(i).add(dir)
						if w.cell(b) < 0 {
							continue
						}
						if got, want := w.contactClearStep(a, b, r), w.contactClearStepHistorical(a, b, r); got != want {
							t.Fatalf("swept disk %v→%v r%v got%v want%v", a, b, r, got, want)
						}
						w.countEmptyRectangle(&sweep, max(0, int(min(a.x, b.x)-r)), max(0, int(min(a.y, b.y)-r)), min(n-1, int(max(a.x, b.x)+r)), min(n-1, int(max(a.y, b.y)+r)))
					}
				}
			}
			t.Logf("COUNTS %d disk=%+v sweep=%+v (includes synthetic 178 when labelled)", n, disk, sweep)
		})
	}
}

// Compare historical path heap, tie ordering, first step and knowledge with
// new bound adjacency on both actual 154 and synthetic 178. At 178 no match,
// artwork or game balance is asserted; this is a planner operation census.
func clearancePlanner(n int) *Game {
	w := clearanceWorld(n)
	p := &playerState{Player: Player{ID: 1, Team: 1, Faction: "forge"}, memory: make([]byte, n*n)}
	q := &playerState{Player: Player{ID: 2, Team: 2, Faction: "drift"}, memory: make([]byte, n*n)}
	g := &Game{world: w, standard: true, players: []*playerState{p, q}, byID: make(map[int]*actor), seed: 42}
	g.byPlayer[1], g.byPlayer[2] = p, q
	g.teamSight[1], g.teamSight[2] = make([]byte, n*n), make([]byte, n*n)
	g.grid.dirty = true
	return g
}
func TestContactClearanceRouteHistorical(t *testing.T) {
	for _, n := range []int{154, 178} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			g := clearancePlanner(n)
			w := &g.world
			p := g.byPlayer[1]
			center := w.middle()
			start := vec{math.Floor(center.x-15) + .5, math.Floor(center.y-29) + .5}
			end := vec{math.Floor(center.x-11) + .5, math.Floor(center.y-1) + .5}
			h := g.createAt(2, "depot", start.add(vec{1, 2}), true)
			var sum contactRouteWork
			routes := 0
			for _, kind := range []string{"worker", "heavy"} {
				e := g.createAt(1, kind, start, true)
				for _, visible := range []bool{false, true} {
					for i := range p.memory {
						p.memory[i] = w.terrain[i] // same remembered immutable terrain
						if visible {
							g.teamSight[1][i] = 2
						} else {
							g.teamSight[1][i] = 0
						}
					}
					for _, goal := range []vec{end, start.add(vec{-5, 7}), center.add(vec{22, 3}), center.add(vec{0, -29})} {
						for _, fr := range []float64{0, 2.4} {
							stats := contactRouteWork{}
							want := g.routeHistoricalContact(e, goal, fr, &stats)
							got := g.route(e, goal, fr)
							if !reflect.DeepEqual(got, want) {
								t.Fatalf("%d %s visible=%v goal=%v range=%v differs\nold=%v\nnew=%v", n, kind, visible, goal, fr, want, got)
							}
							routes++
							sum.oldCenterProbes += stats.oldCenterProbes
							sum.oldEdgeProbes += stats.oldEdgeProbes
							sum.oldExpandedAfterFirst += stats.oldExpandedAfterFirst
						}
					}
				}
				// Explicit cache-stamp wrap: no old observation can survive.
				g.grid.contactEpoch = 0x7fffffff
				g.teamSight[1][w.cell(pos(h))] = 0
				var stats contactRouteWork
				if got, want := g.route(e, end, 0), g.routeHistoricalContact(e, end, 0, &stats); !reflect.DeepEqual(got, want) {
					t.Fatal("epoch wrap visibility")
				}
			}
			t.Logf("ROUTE_COUNTS %d exact_routes=%d oldCenterMapProbes=%d oldEdgeMapProbes=%d newBoundMapProbes=%d newAdjacencyRowsAfterFirst=%d", n, routes, sum.oldCenterProbes, sum.oldEdgeProbes, routes, sum.oldExpandedAfterFirst)
		})
	}
}

// A previously seen shutter must not alter a route when it opens out of
// sight; when the same opening is actually observed the direct route is
// available. Ring uses immutable contact geometry plus personally observed mutable doors.
func TestContactClearanceHiddenGateAndSolid(t *testing.T) {
	g := New(liveBoard("ring", 2))
	p := g.byPlayer[1]
	w := &g.world
	if w.contact == nil || len(w.passCells) == 0 || len(w.contact.gateMask) == 0 {
		t.Fatal("missing separate static contact and door geometry")
	}
	copy(p.memory, w.terrain)
	clear(g.teamSight[p.Team])
	m := w.middle()
	var a, b vec
	found := false
	// North shutter: find two ground points along an actual gate axis,
	// separated by formerly blocked cells. No hidden target motion.
	for _, gate := range w.passCells {
		q := w.center(gate)
		if q.y >= m.y || math.Abs(q.x-m.x) > 3 {
			continue
		}
		for dist := 3.; dist <= 10; dist++ {
			up, dn := q.add(vec{0, -dist}), q.add(vec{0, dist})
			if w.terrainFits(up, .26) && w.terrainFits(dn, .26) && g.clearAt(up, .26, 0, false) && g.clearAt(dn, .26, 0, false) {
				a, b = up, dn
				found = true
				break
			}
		}
		if found {
			break
		}
	}
	if !found {
		t.Fatal("no real gate axis")
	}
	e := g.createAt(1, "worker", a, true)
	first := g.route(e, b, 0)
	if !w.openPasses() {
		t.Fatal("did not open real shutter")
	}
	if after := g.route(e, b, 0); !reflect.DeepEqual(first, after) {
		t.Fatalf("hidden gate leaked: old %v new%v", first, after)
	}
	for _, i := range w.passCells {
		g.teamSight[p.Team][i] = 2
		p.memory[i] = '.'
	}
	observed := g.route(e, b, 0)
	if reflect.DeepEqual(observed, first) {
		t.Fatalf("observed opening didn't alter route %v→%v", a, b)
	}
	// Separate profiled-board case: hidden stationary solid never steers.
	g = clearancePlanner(154)
	p = g.byPlayer[1]
	w = &g.world
	copy(p.memory, w.terrain)
	a, b = vec{24.5, 23.5}, vec{34.5, 23.5}
	e = g.createAt(1, "worker", a, true)
	first = g.route(e, b, 0)
	h := g.createAt(2, "hq", vec{29.5, 23.5}, true)
	if g.canSee(p, h) {
		t.Fatal("unexpected visibility")
	}
	if after := g.route(e, b, 0); !reflect.DeepEqual(first, after) {
		t.Fatal("hidden solid leaked through route cache")
	}
	g.teamSight[p.Team][w.cell(pos(h))] = 2
	observed = g.route(e, b, 0)
	if reflect.DeepEqual(observed, first) {
		t.Fatal("now-visible obstacle wasn't applied")
	}
	h.HP = 0
	if after := g.route(e, b, 0); !reflect.DeepEqual(first, after) {
		t.Fatal("dead obstacle retained by stale per-route cache")
	}
	t.Log("observed shutter and hidden/live/dead dynamic solid verified; no shared visibility cache")
}

func TestContactClearanceBuildAndCrowd(t *testing.T) {
	// Actual Standard four-seat Quarry. A tiny clipped artwork edge
	// reserves the whole cell; physical clearance alone does not permit a
	// foundation, even when the owner knows the site and has paid resources.
	g := New(liveBoard(quarryMap, 4))
	p := g.byPlayer[1]
	w := &g.world
	u := firstActor(g, p.ID, "worker")
	p.ore = 1000
	for i := range p.memory {
		p.memory[i] = w.terrain[i]
		g.teamSight[p.Team][i] = 2
	}
	r := g.spec(p, "depot").Radius + .18
	found := false
	var site vec
	for i, c := range w.contact.cells {
		hasTiny := false
		for _, edge := range c.edges {
			if d := distance(edge.a, edge.b); d > 0 && d < 1./12 {
				hasTiny = true
				break
			}
		}
		if !hasTiny {
			continue
		}
		x, y := w.xy(i)
		lo, hi := cellContactRect(x, y)
		for dy := -1; dy <= 1 && !found; dy++ {
			for dx := -1; dx <= 1; dx++ {
				at := w.center(w.idx(x+dx, y+dy))
				if squareDistance2(at, lo, hi) < r*r && w.terrainFits(at, r) && !w.buildTerrainFits(at, r) && g.clearAt(at, r, 0, true) {
					site = at
					found = true
					break
				}
			}
		}
		if found {
			break
		}
	}
	if !found {
		t.Fatal("no actual subpixel footprint witness")
	}
	if err := g.Command(p.ID, fieldBuild("depot", site, false, u.ID)); err == nil || p.ore != 1000 || len(g.buildPlans) != 0 {
		t.Fatalf("subpixel reserved build accepted %v, ore=%d", err, p.ore)
	}
	// Modern Stage2 reservation and free-versus-busy dislocation on the
	// profiled map, using actual logical construction and each physical step.
	for _, busy := range []bool{false, true} {
		g = New(liveBoard(quarryMap, 4))
		p = g.byPlayer[1]
		w = &g.world
		u = firstActor(g, p.ID, "worker")
		for _, a := range g.actors {
			if a.Kind == "worker" {
				setOrder(a, "", vec{}, 0)
			}
		}
		p.ore = 1000
		g.reveal()
		// Static Quarry starts are already grid-centred, unlike the old
		// integer-centred fixture. Pick an exact foundation centre, not
		// fieldSite's historical +.5 offset (which the command would snap
		// elsewhere and the subsequent exact lookup would miss).
		var q vec
		found := false
		for dy := -8; dy <= 8 && !found; dy++ {
			for dx := -8; dx <= 8; dx++ {
				at := p.home.add(vec{float64(dx), float64(dy)})
				if w.center(w.cell(at)) == at && g.siteInSight(p, at, r) && w.buildTerrainFits(at, r) && g.clearAt(at, r, 0, true) && g.openKnownApproaches(p, at, r-.18) >= 2 {
					q = at
					found = true
					break
				}
			}
		}
		if !found {
			t.Fatal("no legal grid-centred crowd fixture")
		}

		e := g.createAt(p.ID, "scout", q, true)
		if busy {
			setOrder(e, "hold", q, 0)
		}
		g.reveal()
		initial := p.ore
		err := g.Command(p.ID, fieldBuild("depot", q, false, u.ID))
		if busy {
			if err == nil || p.ore != initial || pos(e) != q {
				t.Fatal("busy occupant moved/charged")
			}
			continue
		}
		if err != nil || pos(e) != q {
			t.Fatalf("free occupant moved prematurely: %v", err)
		}
		if !fieldAdvance(g, 300, func() bool { return findOwnedSite(g, p.ID, "depot", q) != nil }) {
			t.Fatalf("free occupant not cleared at %v worker=%v ord=%+v scout=%v ord=%+v", q, pos(u), u.ord, pos(e), e.ord)
		}
		if distance(pos(e), q) < r+e.spec.Radius {
			t.Fatal("foundation overlapped free ally")
		}
	}
	t.Log("real <1 artwork-pixel clip rejects paid construction; actual Quarry Stage2 free/busy occupant parity")
}

// Exhaustively check masks for the two real movement radii against the
// unaccelerated contact oracle. This proves an edge bit implies both
// endpoints fit and the exact segment fits; it is not a raster estimate.
func TestContactClearanceAllAdjacency(t *testing.T) {
	for _, n := range []int{154, 178} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			w := clearanceWorld(n)
			checked := 0
			for _, r := range []float64{.26, .47} {
				fit := make([]bool, len(w.terrain))
				mask := w.contact.nav[r]
				for i := range fit {
					fit[i] = w.contactFitsHistorical(w.center(i), r, nil)
					if fit[i] != (mask[i]&contactCenterOK != 0) {
						t.Fatalf("centre %d r%v", i, r)
					}
				}
				for i, a := range fit {
					x, y := w.xy(i)
					for k, d := range contactDirections {
						nx, ny := x+d[0], y+d[1]
						if nx < 0 || ny < 0 || nx >= n || ny >= n {
							continue
						}
						j := w.idx(nx, ny)
						want := a && fit[j] && w.contactClearStepHistorical(w.center(i), w.center(j), r)
						if got := mask[i]&(1<<k) != 0; got != want {
							t.Fatalf("edge %d→%d r%v got%v want%v", i, j, r, got, want)
						}
						checked++
						// For a non-first edge, the former chosen/diagonal exception and
						// the new edge-first filter are logically identical for every
						// combination of visible dynamic destinations/side blockers.
						if k >= 4 {
							for bits := 0; bits < 8; bits++ {
								dst, xBlocked, yBlocked := bits&1 != 0, bits&2 != 0, bits&4 != 0
								xs, ys := w.idx(nx, y), w.idx(x, ny)
								old := fit[j] && !dst
								if old && (!fit[xs] || xBlocked || !fit[ys] || yBlocked) {
									old = !xBlocked && !yBlocked && want
								}
								old = old && want
								fresh := want && !dst && !xBlocked && !yBlocked
								if old != fresh {
									t.Fatalf("visible-solid edge truth differs %d/%d/%d", i, j, bits)
								}
							}
						}
					}
				}
			}
			t.Logf("exact directed edge comparisons=%d; every diagonal exhaustively checks all 8 dynamic blocking combinations", checked)
		})
	}
}

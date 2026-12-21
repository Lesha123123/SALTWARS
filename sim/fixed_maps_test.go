package sim

import (
	"fmt"
	"math"
	"slices"
	"testing"
)

func fixedGame(id, objective string, n int, seed int64) *Game {
	p := make([]Player, n)
	for i := range p {
		p[i] = Player{ID: i + 1, Team: 1 + i%2, Faction: "forge"}
	}
	return New(Config{Map: id, Mode: "teams", Objective: objective, Minutes: 10, Seed: seed, Players: p})
}

func fixedActor(g *Game, owner int, k string) *actor {
	for _, e := range g.actors {
		if e.Owner == owner && e.Kind == k && e.HP > 0 {
			return e
		}
	}
	return nil
}

func fixedDeposit(g *Game, q vec) *actor {
	for _, e := range g.solids {
		if e.Kind == "ore" && distance(pos(e), q) < .1 {
			return e
		}
	}
	return nil
}

func fixedIssue(t *testing.T, g *Game, id int, c Command) {
	t.Helper()
	if err := g.Command(id, c); err != nil {
		t.Fatalf("tick %d seat %d %+v: %v", g.tick, id, c, err)
	}
}

func fixedUntil(t *testing.T, g *Game, n int, label string, ok func() bool) {
	t.Helper()
	for cap := g.tick + n; g.tick < cap && !ok(); {
		g.Step()
	}
	if !ok() {
		t.Fatalf("tick %d: %s", g.tick, label)
	}
}

func TestFixedMapRostersAndPrivateStart(t *testing.T) {
	for _, id := range []string{quarryMap, damsMap} {
		for _, n := range []int{2, 4} {
			for _, obj := range []string{"control", "elimination"} {
				for _, seed := range []int64{0, 1, 2, 3} {
					t.Run(fmt.Sprintf("%s/%s/%d/%d", id, obj, n, seed), func(t *testing.T) {
						g := fixedGame(id, obj, n, seed)
						if g == nil || len(g.world.publicStarts()) != n || g.world.width() != worldSizeFor(n) {
							t.Fatal("wrong roster or world size", id, obj, n)
						}
						m := g.world.middle()
						wantSide := 1.
						if seed&1 == 0 {
							wantSide = -1
						}
						seen := map[vec]bool{}
						var ore [3]int
						for _, p := range g.players {
							seen[p.home] = true
							if shore := math.Copysign(1, p.home.x-m.x); shore != wantSide*float64(3-2*p.Team) {
								t.Fatalf("allies not shore neighbours %v %v", p.home, shore)
							}
							actual := 0
							for _, e := range g.solids {
								if e.Kind == "ore" && distance(pos(e), p.home) < 7.2 {
									actual++
									ore[p.Team] += e.HP
								}
							}
							if actual != 3 {
								t.Fatalf("seat %d has %d near deposits", p.ID, actual)
							}
							v := g.View(p.ID)
							hidden := 0
							for _, e := range g.actors {
								if e.Owner == 0 || e.Owner == p.ID || g.team(e.Owner) == p.Team {
									continue
								}
								if g.canSee(p, e) {
									t.Fatalf("enemy seen at start: %v", pos(e))
								}
								hidden++
								for _, wire := range v.Entities {
									if wire.ID == e.ID || wire.Target == e.ID {
										t.Fatal("hidden enemy leaked")
									}
								}
							}
							if hidden != n/2*4 || len(v.Deposits) != len(g.deposits) {
								t.Fatal("unexpected personal view")
							}
						}
						for q := range seen {
							if !seen[vec{2*m.x - q.x, q.y}] {
								t.Fatalf("missing mirror of %+v", q)
							}
						}
						if len(seen) != n || ore[1] != ore[2] || ore[1] != n/2*(560+620+560) {
							t.Fatal("unequal ground resources", ore)
						}
						if id == damsMap {
							if obj == "elimination" {
								if len(g.stations) != 0 || g.View(1).Goal != 0 || g.end != 0 {
									t.Fatal("elimination Dams shouldn't contain score markers or a timer")
								}
							} else if len(g.stations) != 2 || g.View(1).Goal != relayGoal ||
								pos(g.stations[0]) != m.add(vec{0, -13}) || pos(g.stations[1]) != m.add(vec{0, 13}) {
								t.Fatal("two equal stationary Dams points missing")
							}
						} else {
							f := fixedDeposit(g, m.add(vec{0, 1}))
							if f == nil || f.HP != 1560 || f.rich || mineTicks(1) != 34 || len(g.stations) != 3 || pos(g.stations[0]) != m.add(vec{0, -19}) {
								t.Fatal("richness is physical reserve, not mining speed or relay position", f)
							}
						}
					})
				}
			}
		}
		for _, bad := range []Config{
			{Map: id, Mode: "ffa", Objective: "elimination", Players: []Player{{ID: 1}, {ID: 2}}},
			{Map: id, Mode: "teams", Objective: "elimination", Players: []Player{{ID: 1, Team: 1}, {ID: 2, Team: 2}, {ID: 3, Team: 2}}},
			{Map: id, Mode: "teams", Objective: "elimination", Players: []Player{{ID: 1, Team: 1}, {ID: 2, Team: 1}}},
			{Map: id, Mode: "teams", Objective: "elimination", Players: []Player{{ID: 1, Team: 1}, {ID: 2, Team: 2}, {ID: 3, Team: 1}, {ID: 4, Team: 2}, {ID: 5, Team: 1}, {ID: 6, Team: 2}, {ID: 7, Team: 1}, {ID: 8, Team: 2}}},
		} {
			if New(bad) != nil {
				t.Fatal("unsupported roster silently accepted", bad)
			}
		}
	}
}

// This is an independent graph on ordinary standable terrain, with a
// fixture-only one-section closure. No closure exists in a running match.
func fixedConnected(w world, start, finish vec, volume float64, region func(vec) bool) bool {
	a, b := w.cell(start), w.cell(finish)
	if a < 0 || b < 0 {
		return false
	}
	used := make([]bool, len(w.terrain))
	used[a] = true
	q := []int{a}
	for len(q) > 0 {
		cur := q[0]
		q = q[1:]
		if cur == b {
			return true
		}
		x, y := w.xy(cur)
		for _, d := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			u, v := x+d[0], y+d[1]
			if u < 1 || u >= w.width()-1 || v < 1 || v >= w.width()-1 {
				continue
			}
			i := w.idx(u, v)
			if used[i] {
				continue
			}
			p := w.center(i)
			if (region != nil && !region(p)) || !w.terrainFits(p, volume) {
				continue
			}
			used[i] = true
			q = append(q, i)
		}
	}
	return false
}

func fixedCut(w world, id string, side int) world {
	w.terrain = slices.Clone(w.terrain)
	w.sightCache = make(map[int][]uint16)
	m := w.middle()
	for i := range w.terrain {
		p := w.center(i)
		dx, dy := p.x-m.x, p.y-m.y
		if id == quarryMap && dx == float64(14*side) && math.Abs(dy-1) <= 2 ||
			id == damsMap && dx == 0 && float64(side)*dy >= 11 && float64(side)*dy <= 22 {
			w.terrain[i] = '#'
		}
	}
	return w
}

func TestFixedMapTwoIndependentCuts(t *testing.T) {
	for _, size := range []int{65, 77} {
		q := newWorld(quarryMap, size)
		m := q.middle()
		r := baseSpecs["heavy"].Radius
		w, e, c := m.add(vec{-19, 1}), m.add(vec{19, 1}), m.add(vec{0, 1})
		left := func(p vec) bool { return p.x <= m.x }
		right := func(p vec) bool { return p.x >= m.x }
		if !fixedConnected(q, w, c, r, left) || !fixedConnected(q, e, c, r, right) {
			t.Fatal("quarry missing an ordinary side ramp", size)
		}
		for _, side := range []int{-1, 1} {
			u := fixedCut(q, quarryMap, side)
			if !fixedConnected(u, w, c, r, nil) || !fixedConnected(u, e, c, r, nil) {
				t.Fatal("one quarry ramp disabled the other", size, side)
			}
			if side < 0 && fixedConnected(u, w, c, r, left) || side > 0 && fixedConnected(u, e, c, r, right) {
				t.Fatal("fixture didn't close the whole chosen quarry ramp", size, side)
			}
		}
		both := fixedCut(fixedCut(q, quarryMap, -1), quarryMap, 1)
		if fixedConnected(both, w, c, r, nil) || fixedConnected(both, e, c, r, nil) || !fixedConnected(both, w, e, r, nil) {
			t.Fatal("quarry should block only the lower bowl, not outside road", size)
		}
		d := newWorld(damsMap, size)
		for _, side := range []int{-1, 1} {
			f := float64(side)
			s, goal := m.add(vec{-20, f * 14}), m.add(vec{20, f * 14})
			lane := func(p vec) bool { return f*(p.y-m.y) > 10 }
			if !fixedConnected(d, s, goal, r, lane) || fixedConnected(fixedCut(d, damsMap, side), s, goal, r, lane) ||
				!fixedConnected(fixedCut(d, damsMap, side), s, goal, r, nil) {
				t.Fatal("one closure should stop only its own dam front", size, side)
			}
		}
		frontOnly := func(p vec) bool { return math.Abs(p.x-m.x) <= 15+(float64(size)-65)/6 }
		n, s := m.add(vec{0, -14}), m.add(vec{0, 14})
		if fixedConnected(d, n, s, r, frontOnly) || !fixedConnected(d, n, s, r, nil) {
			t.Fatal("two dams incorrectly switch in the front or cannot switch in rear", size)
		}
		t.Logf("%dx%d: quarry both cuts isolate bowl/exterior stays, dam front cuts isolate a front only", size, size)
	}
}

func fixedBuild(t *testing.T, g *Game, worker *actor, k string, q vec, spread int) *actor {
	t.Helper()
	owner := worker.Owner
	c := g.world.cell(q)
	x, y := g.world.xy(c)
	var spots []vec
	for dy := -spread; dy <= spread; dy++ {
		for dx := -spread; dx <= spread; dx++ {
			spots = append(spots, g.world.center(g.world.idx(x+dx, y+dy)))
		}
	}
	slices.SortStableFunc(spots, func(a, b vec) int {
		d := distance(a, q) - distance(b, q)
		if d < 0 {
			return -1
		}
		if d > 0 {
			return 1
		}
		return 0
	})
	for _, p := range spots {
		if err := g.Command(owner, Command{Op: "build", IDs: []int{worker.ID}, Kind: k, X: p.x, Y: p.y}); err == nil {
			for _, e := range g.solids {
				if e.Owner == owner && e.Kind == k && pos(e) == p && e.HP > 0 {
					return e
				}
			}
		}
	}
	t.Fatalf("no room for legal %s around %v at tick %d", k, q, g.tick)
	return nil
}

func fixedTrainHeavy(t *testing.T, g *Game, owner int) *actor {
	t.Helper()
	p := g.byPlayer[owner]
	dir := g.world.middle().sub(p.home).unit()
	worker := fixedActor(g, owner, "worker")
	b := fixedBuild(t, g, worker, "yard", p.home.add(dir.scale(3.5)), 3)
	fixedUntil(t, g, 600, "ordinary yard and mined ore", func() bool { return b.Build == 1 && p.ore >= baseSpecs["heavy"].Cost })
	fixedIssue(t, g, owner, Command{Op: "train", IDs: []int{b.ID}, Kind: "heavy"})
	fixedUntil(t, g, 230, "paid Taran", func() bool { return fixedActor(g, owner, "heavy") != nil })
	return fixedActor(g, owner, "heavy")
}

func fixedDrive(t *testing.T, g *Game, u *actor, label string, via ...vec) {
	t.Helper()
	for _, q := range via {
		fixedIssue(t, g, u.Owner, Command{Op: "move", IDs: []int{u.ID}, X: q.x, Y: q.y})
		var limit = math.Max(130, distance(pos(u), q)/u.spec.Speed*Hz*2.5+120)
		fixedUntil(t, g, int(limit), fmt.Sprintf("%s from %v to %v; actor %d", label, pos(u), q, u.ID),
			func() bool { return distance(pos(u), q) < .78 })
	}
}

func TestFixedMapPaidTaranDrivesEachRoute(t *testing.T) {
	for _, id := range []string{quarryMap, damsMap} {
		for _, size := range []int{2, 4} {
			for _, cut := range []int{0, -1, 1} {
				t.Run(fmt.Sprintf("%s/%d/cut=%d", id, size, cut), func(t *testing.T) {
					g := fixedGame(id, "elimination", size, 0)
					m := g.world.middle()
					u := fixedTrainHeavy(t, g, 1)
					if cut != 0 {
						g.world = fixedCut(g.world, id, cut)
						g.grid.dirty = true
						g.reveal()
					}
					start := g.tick
					if id == quarryMap {
						dir := -1.
						if cut == -1 {
							dir = 1
						}
						if dir > 0 {
							fixedDrive(t, g, u, "real exterior around blocked west descent",
								m.add(vec{-20, -14}), m.add(vec{0, -16}), m.add(vec{20, -14}))
						}
						fixedDrive(t, g, u, "real entry and exit from bowl",
							m.add(vec{dir * 18, 1}), m.add(vec{dir * 7, 1}), m.add(vec{dir * 5, 4}),
							m.add(vec{-dir * 5, 4}))
						if cut == 0 {
							fixedDrive(t, g, u, "unblocked east descent", m.add(vec{7, 1}), m.add(vec{18, 1}))
						}
					} else {
						dir := -1.
						if cut == -1 {
							dir = 1
						}
						fixedDrive(t, g, u, "dam crossing", m.add(vec{-20, dir * 14}), m.add(vec{-9, dir * 14}), m.add(vec{9, dir * 14}), m.add(vec{20, dir * 14}))
						if cut == 0 {
							fixedDrive(t, g, u, "switch fronts from the eastern rear only", m.add(vec{20, 0}), m.add(vec{20, -dir * 14}),
								m.add(vec{9, -dir * 14}), m.add(vec{-9, -dir * 14}), m.add(vec{-20, -dir * 14}))
						}
					}
					t.Logf("actual Taran id=%d map=%s size=%d cut fixture=%d travel=%d ticks", u.ID, id, g.world.width(), cut, g.tick-start)
				})
			}
		}
	}
}

func TestQuarryOwnUpperDepotAndMirrorDelivery(t *testing.T) {
	g := fixedGame(quarryMap, "elimination", 4, 0)
	m := g.world.middle()
	for _, p := range g.players {
		sign := math.Copysign(1, p.home.x-m.x)
		u := fixedActor(g, p.ID, "worker")
		outer := fixedDeposit(g, m.add(vec{sign * 20, -17}))
		if outer == nil {
			t.Fatal("missing upper bank")
		}
		fixedDrive(t, g, u, "ordinary worker uses the exterior on own shore",
			vec{m.x + sign*21, p.home.y}, m.add(vec{sign * 21, -13}), m.add(vec{sign * 20, -15.3}))
		if !g.canSee(p, outer) {
			t.Fatal("upper deposit not accessible from this slot", p.ID, p.home)
		}
		fixedIssue(t, g, p.ID, Command{Op: "mine", IDs: []int{u.ID}, Target: outer.ID})
		fixedUntil(t, g, 500, "upper exterior delivery", func() bool { return u.cargo > 0 })
		fixedUntil(t, g, 540, "upper exterior depot alternative", func() bool { return u.cargo == 0 })
	}
	for _, n := range []int{2, 4} {
		g := fixedGame(quarryMap, "elimination", n, 0)
		m := g.world.middle()
		ore := fixedDeposit(g, m.add(vec{0, 1}))
		var results []int
		for _, p := range g.players {
			// A fresh matched game per seat removes congestion from timing.
			g := fixedGame(quarryMap, "elimination", n, 0)
			ore := fixedDeposit(g, m.add(vec{0, 1}))
			sign := math.Copysign(1, p.home.x-m.x)
			u := fixedActor(g, p.ID, "worker")
			fixedDrive(t, g, u, "exposed normal depot in the bowl", m.add(vec{sign * 18, 1}), m.add(vec{sign * 8, 1}), m.add(vec{sign * 5, 4}))
			travel := g.tick
			want := m.add(vec{sign * 4, 5})
			b := fixedBuild(t, g, u, "depot", want, 0)
			fixedUntil(t, g, 230, "ordinary low mine depot", func() bool { return b.Build == 1 })
			fixedDrive(t, g, u, "worker physically sees the big deposit after construction", m.add(vec{sign * 2, 2}))
			if !g.canSee(g.byPlayer[p.ID], ore) || g.nearestDrop(u) != b {
				t.Fatal("the known legal bowl depot must accept the nearby worker's cargo", p.ID, pos(u), pos(b))
			}
			start := g.tick
			fixedIssue(t, g, p.ID, Command{Op: "mine", IDs: []int{u.ID}, Target: ore.ID})
			fixedUntil(t, g, 160, "normal lower ore from the rich reserve", func() bool { return u.cargo == 6 })
			if g.nearestDrop(u) != b {
				t.Fatal("paid cargo is not targeting the proven ordinary depot", p.ID)
			}
			fixedUntil(t, g, 180, "ordinary completed delivery to the low depot", func() bool { return u.cargo == 0 })
			results = append(results, g.tick-start)
			t.Logf("world=%d side=%+v route=%d ticks, ready-and-seen=%d, bowl depot at %v, delivered cargo %d ticks after order", n, p.home, travel, start, pos(b), g.tick-start)
		}
		if ore == nil {
			t.Fatal("missing quarry resource")
		}
		for i := 0; i < n/2; i++ {
			a, b := results[2*i], results[2*i+1]
			if math.Abs(float64(a-b)) > .1*float64(max(a, b)) {
				t.Fatal("mirrored normal delivery times differ by more than 10%", n, i, a, b)
			}
		}
	}
}

func TestFixedMapsOrdinaryWinConditions(t *testing.T) {
	t.Run("quarry actual score limit", func(t *testing.T) {
		g := fixedGame(quarryMap, "control", 2, 0)
		p := g.byPlayer[1]
		for range 3 {
			fixedIssue(t, g, 1, Command{Op: "train", IDs: []int{p.hq}, Kind: "scout"})
		}
		fixedUntil(t, g, 360, "all three paid scouts", func() bool { return p.made == 3 })
		var scouts []*actor
		for _, e := range g.actors {
			if e.Owner == 1 && e.Kind == "scout" {
				scouts = append(scouts, e)
			}
		}
		for i, r := range g.stations {
			q := vec{r.X, r.Y + .9}
			fixedIssue(t, g, 1, Command{Op: "move", IDs: []int{scouts[i].ID}, X: q.x, Y: q.y})
		}
		fixedUntil(t, g, 520, "ordinary visible control of all three points", func() bool {
			for _, r := range g.stations {
				if r.Owner != 1 {
					return false
				}
			}
			return true
		})
		first := g.tick
		fixedUntil(t, g, 5800, "play the exact 1350 score goal to finish", g.Ended)
		if g.reason != "Победа по очкам ретрансляторов" || g.winner != 1 || p.score < relayGoal || g.tick >= g.end {
			t.Fatalf("not an objective finish: %+v", g.View(1))
		}
		t.Logf("actual paid scouts and capture %d, normal score %d, last tick %d, reason %q", first, p.score, g.tick, g.reason)
	})
	t.Run("dams actual headquarters elimination", func(t *testing.T) {
		g := fixedGame(damsMap, "elimination", 2, 0)
		m := g.world.middle()
		p, foe := g.byPlayer[1], g.byPlayer[2]
		target := g.alive(foe.hq)
		u := fixedTrainHeavy(t, g, 1)
		fixedDrive(t, g, u, "normal north dam onwards", m.add(vec{-20, -14}), m.add(vec{-9, -14}), m.add(vec{9, -14}), m.add(vec{20, -14}),
			foe.home.add(vec{-2.2, -2.5}))
		if !g.canSee(p, target) || len(g.stations) != 0 {
			t.Fatal("real sight or no-relay contract")
		}
		fixedIssue(t, g, 1, Command{Op: "attack", IDs: []int{u.ID}, Target: target.ID})
		fixedUntil(t, g, 560, "ordinary Taran destroys the still actively mining rival headquarters", g.Ended)
		if target.HP > 0 || !foe.out || g.winner != 1 || g.reason != "Последний действующий штаб" {
			t.Fatal("not actual headquarters elimination", target.HP, g.reason, g.winner)
		}
		t.Logf("ordinary paid Taran %d from north front, finish tick %d, reason %q (no resign)", u.ID, g.tick, g.reason)
	})
}

func TestFixedMapsFirstHomeDeliveryMirrors(t *testing.T) {
	for _, id := range []string{quarryMap, damsMap} {
		for _, n := range []int{2, 4} {
			g := fixedGame(id, "elimination", n, 0)
			first := make(map[vec]int)
			for g.tick < 140 && len(first) < n {
				g.Step()
				for _, p := range g.players {
					if first[p.home] == 0 && p.mined >= 6 {
						first[p.home] = g.tick
					}
				}
			}
			if len(first) != n {
				t.Fatalf("not all seats made an actual home ore delivery on %v", id)
			}
			m := g.world.middle()
			for q, a := range first {
				b := first[vec{2*m.x - q.x, q.y}]
				if math.Abs(float64(a-b)) > .1*float64(max(a, b)) {
					t.Fatalf("%s/%d start %v first deliveries %d/%d", id, n, q, a, b)
				}
			}
			t.Logf("%s/%d physical first home delivery: %v", id, n, first)
		}
	}
}

func BenchmarkRouteBoardsStepAndPersonalViews(b *testing.B) {
	for _, id := range []string{"ring", "delta", quarryMap, damsMap} {
		b.Run(id, func(b *testing.B) {
			g := fixedGame(id, "elimination", 4, 0)
			for _, p := range g.players {
				_ = g.Command(p.ID, Command{Op: "train", IDs: []int{p.hq}, Kind: "scout"})
			}
			for range 106 {
				g.Step()
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if i%30 == 0 {
					for _, p := range g.players {
						if u := fixedActor(g, p.ID, "scout"); u != nil {
							dir := g.world.middle().sub(p.home).unit()
							wing := vec{-dir.y, dir.x}
							k := float64(i/30%2*2 - 1)
							q := p.home.add(dir.scale(6)).add(wing.scale(3 * k))
							_ = g.Command(p.ID, Command{Op: "move", IDs: []int{u.ID}, X: q.x, Y: q.y})
						}
					}
				}
				g.Step()
				for _, p := range g.players {
					_ = g.View(p.ID)
				}
			}
		})
	}
}

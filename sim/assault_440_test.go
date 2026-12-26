package sim

import (
	"math"
	"testing"
)

// The real authored Dams board and the public game command are used in
// these regressions. Stage the army without changing weapons or geometry.
func assault440Scene(t *testing.T, faction, enemy string, wide bool) (*Game, vec) {
	t.Helper()
	g := New(Config{Seed: 17, Map: "dams", Mode: "teams", Objective: "elimination", Expanded: true,
		Players: []Player{{ID: 1, Team: 1, Faction: faction}, {ID: 2, Team: 2, Faction: enemy}}})
	if g == nil || !g.standard || g.world.contact == nil {
		t.Fatal("expected an authored Standard game")
	}
	for y := 20; y < g.world.width()-20; y += 3 {
		for x := 20; x < g.world.width()-20; x += 3 {
			q := g.world.center(g.world.idx(x, y))
			if !wide {
				if g.clearAt(q, 7.5, 0, true) && g.world.buildTerrainFits(q, 7.5) {
					return g, q
				}
				continue
			}
			clear := true
			for dy := -7; dy <= 7 && clear; dy++ {
				for dx := -14; dx <= 14; dx++ {
					if !g.clearAt(q.add(vec{float64(dx), float64(dy)}), .73, 0, true) {
						clear = false
						break
					}
				}
			}
			for _, r := range g.stations {
				if distance(q, pos(r)) < 15 {
					clear = false
				}
			}
			if clear {
				return g, q
			}
		}
	}
	t.Fatal("no clear combat fixture on authored Dams")
	return nil, vec{}
}

func assault440Command(t *testing.T, g *Game, player int, units []*actor, op string, q vec, target int, appendOrder bool) {
	t.Helper()
	ids := make([]int, len(units))
	for i, u := range units {
		ids[i] = u.ID
	}
	if err := g.Command(player, Command{Op: op, IDs: ids, X: q.x, Y: q.y, Target: target, Append: appendOrder}); err != nil {
		t.Fatalf("command %s: %v", op, err)
	}
}

func TestStandardAssault440StationarySuppressor(t *testing.T) {
	for _, op := range []string{"assault", "attack", "move"} {
		t.Run(op, func(t *testing.T) {
			g, q := assault440Scene(t, "forge", "drift", false)
			z := g.createAt(1, "suppressor", q, true)
			target := g.createAt(2, "hq", q.add(vec{4, 0}), true)
			g.fillBuckets()
			g.reveal()
			var goal vec
			targetID := 0
			switch op {
			case "assault":
				goal = q.add(vec{7, 0})
			case "attack":
				goal, targetID = pos(target), target.ID
			case "move":
				goal = q.add(vec{0, 6})
			}
			assault440Command(t, g, 1, []*actor{z}, op, goal, targetID, false)
			if op == "assault" {
				assault440Command(t, g, 1, []*actor{z}, "move", q.add(vec{0, -5}), 0, true)
			}
			for i := 1; i <= suppressorSettleTicks; i++ {
				g.Step()
				if op == "move" {
					if z.still != 0 || z.lastShot != 0 || pos(z) == q {
						t.Fatal("ordinary Move acquired an attack preparation", i, z.still, z.lastShot)
					}
					continue
				}
				if pos(z) != q || z.still != i || i < suppressorSettleTicks && z.lastShot != 0 {
					t.Fatal("stationary preparation changed", op, i, pos(z), z.still, z.lastShot)
				}
				if op == "assault" {
					want := "deploying"
					if i == suppressorSettleTicks {
						want = "engage"
					}
					found := false
					for _, e := range g.View(1).Entities {
						if e.ID == z.ID {
							found = true
							if e.Action != want || e.DX != goal.x || e.DY != goal.y {
								t.Fatal("wrong owned assault preparation display or lost waypoint", i, e.Action, e.DX, e.DY)
							}
						}
					}
					if !found {
						t.Fatal("owner lost its suppressor from the view")
					}
					for _, e := range g.View(2).Entities {
						if e.ID == z.ID && (e.Action == "deploying" || e.Action == "deployed") {
							t.Fatal("owner-only preparation leaked to an opposing seat")
						}
					}
				}
			}
			if op != "move" && z.lastShot != suppressorSettleTicks {
				t.Fatal("first shot must still require exactly 12 stationary ticks", z.lastShot)
			}
			if op != "assault" {
				return
			}
			if z.ord.kind != "assault" || len(z.nextOrders) != 1 || z.nextOrders[0].op != "move" || z.ord.goal != goal {
				t.Fatal("attack preparation swallowed the original waypoint or Shift queue", z.ord, z.nextOrders)
			}
			// Only the fixture removes the target; the real assault must
			// resume its original waypoint/queue without another click.
			target.HP = 0
			g.removeDead()
			g.reveal()
			g.Step()
			if pos(z) == q || z.still != 0 || z.ord.kind != "assault" {
				t.Fatal("assault did not resume its path after target loss", pos(z), z.still)
			}
		})
	}
}

func TestStandardAssault440ShortFollowersDeploy(t *testing.T) {
	for _, f := range []string{"forge", "drift", "prism", BastionFaction} {
		t.Run(f, func(t *testing.T) {
			g, q := assault440Scene(t, f, "forge", false)
			if f == "forge" {
				g, q = assault440Scene(t, f, "drift", false)
			}
			h := g.createAt(1, "heavy", q.add(vec{1.2, 0}), true)
			u := g.createAt(1, "scout", q.add(vec{0, 1.4}), true)
			enemy := g.createAt(2, "hq", q.add(vec{4, 0}), true)
			g.fillBuckets()
			g.reveal()
			assault440Command(t, g, 1, []*actor{h, u}, "assault", q.add(vec{7, 0}), 0, false)
			original := u.ord.goal
			assault440Command(t, g, 1, []*actor{u}, "move", q.add(vec{0, -5}), 0, true)
			if u.ord.target != h.ID {
				t.Fatal("fixture expected the existing frontline leader")
			}
			seen, first := false, 0
			closest := math.Inf(1)
			for i := 0; i < 40; i++ {
				g.Step()
				closest = min(closest, distance(pos(u), pos(h)))
				seen = seen || u.lineEngage == enemy.ID
				if u.lastShot > 0 && first == 0 {
					first = u.lastShot
				}
			}
			if !seen || h.lastShot == 0 || first == 0 || first > 40 || u.ord.kind != "assault" ||
				u.ord.goal != original || len(u.nextOrders) != 1 || u.nextOrders[0].op != "move" {
				t.Fatal("armed follower did not deploy with the same A order and queued tail", f, seen, first, pos(u), u.ord, u.nextOrders)
			}
			if distance(pos(u), pos(enemy)) > fireDistance(u, enemy, u.spec.Range)+.01 {
				t.Fatal("follower stopped outside actual weapon range", distance(pos(u), pos(enemy)))
			}
			if closest < h.spec.Radius+u.spec.Radius-.01 {
				t.Fatal("open-room assault follower cut through the friendly frontline instead of flanking", f, closest)
			}
		})
	}
}

func TestStandardAssault440NoHiddenBorrowOrSupportReassignment(t *testing.T) {
	g, q := assault440Scene(t, BastionFaction, "forge", false)
	h := g.createAt(1, "heavy", q.add(vec{1.2, 0}), true)
	u := g.createAt(1, "scout", q.add(vec{0, 1.4}), true)
	m := g.createAt(1, "guard", q.add(vec{0, -1.4}), true)
	s := g.createAt(1, bastionShield, q.add(vec{-1.1, -1.4}), true)
	m.partner, s.partner = s.ID, m.ID
	target := g.createAt(2, "hq", q.add(vec{4, 0}), true)
	g.fillBuckets()
	g.reveal()
	assault440Command(t, g, 1, []*actor{h, u, m, s}, "assault", q.add(vec{7, 0}), 0, false)
	// The previous contact is stale but the target is no longer visible
	// in the current frame. A follower must not borrow that identity.
	h.contactReady, h.ord.watch = true, target.ID
	g.teamSight[g.byPlayer[1].Team][g.world.cell(pos(target))] = 0
	g.prepareAssaultFollowers(g.actors)
	if u.lineEngage != 0 || u.contactReady || s.lineEngage != 0 || s.ord.target != m.ID {
		t.Fatal("hidden contact or support role leaked through line preparation")
	}
	g.reveal()
	for i := 0; i < 60; i++ {
		g.Step()
		if s.lineEngage != 0 || s.lastShot != 0 || s.partner != m.ID || s.ord.target != m.ID {
			t.Fatal("attack deployment changed unarmed pair/support attachment")
		}
	}
	if !g.coverInReach(m, s) || u.lastShot == 0 {
		t.Fatal("real squad did not preserve the shield pair while attacking", pos(m), pos(s), u.lastShot)
	}
}

func assault440Army(t *testing.T, g *Game, owner int, centre vec, kinds []string, n int) []*actor {
	t.Helper()
	cols := max(1, int(math.Ceil(math.Sqrt(float64(n)))))
	rows := (n + cols - 1) / cols
	a := make([]*actor, 0, n)
	for i := 0; i < n; i++ {
		kind := kinds[i%len(kinds)]
		at := centre.add(vec{(float64(i%cols) - float64(cols-1)/2) * 1.15, (float64(i/cols) - float64(rows-1)/2) * 1.15})
		if !g.clearAt(at, g.spec(g.byPlayer[owner], kind).Radius, 0, true) {
			t.Fatal("invalid ready battle actor placement", kind, at)
		}
		a = append(a, g.createAt(owner, kind, at, true))
	}
	return a
}

func TestStandardAssault440MixedArmiesAndTowerLine(t *testing.T) {
	for _, towers := range []bool{false, true} {
		name := "armies"
		if towers {
			name = "tower-line"
		}
		t.Run(name, func(t *testing.T) {
			enemyFaction := "drift"
			n := 18
			ticks := 300
			if towers {
				enemyFaction, n, ticks = "prism", 24, 360
			}
			g, q := assault440Scene(t, "forge", enemyFaction, true)
			a := assault440Army(t, g, 1, q.add(vec{-9, 0}), []string{"heavy", "guard", "scout", "suppressor", "bulwark", "guard"}, n)
			var b []*actor
			if towers {
				for i := 0; i < 5; i++ {
					at := q.add(vec{3, (float64(i) - 2) * 3})
					r := siteFootprintRadius("tower", g.spec(g.byPlayer[2], "tower").Radius)
					if !g.world.buildTerrainFits(at, r) || !g.clearAt(at, r, 0, true) || g.staticFootprintConflict(g.byPlayer[2], at, r, false, 0) {
						t.Fatal("illegal tower test placement")
					}
					b = append(b, g.createAt(2, "tower", at, true))
				}
			} else {
				b = assault440Army(t, g, 2, q.add(vec{9, 0}), []string{"heavy", "guard", "scout", "interceptor", "guard", "rocket"}, n)
			}
			g.fillBuckets()
			g.reveal()
			assault440Command(t, g, 1, a, "assault", q.add(vec{9, 0}), 0, false)
			if !towers {
				assault440Command(t, g, 2, b, "assault", q.add(vec{-9, 0}), 0, false)
			}
			for i := 0; i < ticks; i++ {
				g.Step()
				if g.pathPlans > pathPlansPerTick {
					t.Fatal("A army exceeded existing path budget", g.pathPlans)
				}
			}
			count := 0
			for _, u := range a {
				if u.Kind == "suppressor" {
					count++
					if u.lastShot == 0 {
						t.Fatal("old suppressor assault silence reproduced in actual combat", u.ID)
					}
				}
			}
			if count != n/6 {
				t.Fatal("incorrect suppressor witness count", count)
			}
		})
	}
}

// If a borrowed contact cannot be reached around a physical boundary,
// exhausting route retries must not strand the follower on that route.
func TestStandardAssault440BorrowedRouteRecovers(t *testing.T) {
	g, q := assault440Scene(t, "forge", "drift", false)
	h := g.createAt(1, "heavy", q.add(vec{1.8, 0}), true)
	u := g.createAt(1, "scout", q.add(vec{0, 1.4}), true)
	target := g.createAt(2, "hq", q.add(vec{4, 0}), true)
	g.fillBuckets()
	g.reveal()
	assault440Command(t, g, 1, []*actor{h, u}, "assault", q.add(vec{7, 0}), 0, false)
	h.contactReady, h.ord.watch = true, target.ID
	u.lineEngage, u.ord.failed = target.ID, maxPlanRetries
	g.prepareAssaultFollowers(g.actors)
	if u.lineEngage != 0 || u.ord.failed != 0 || u.ord.resumeAt <= g.tick || u.ord.target != h.ID {
		t.Fatal("exhausted local approach did not release to formation", u.ord, u.lineEngage)
	}
	g.tick = u.ord.resumeAt
	g.prepareAssaultFollowers(g.actors)
	if u.lineEngage != target.ID || !u.contactReady {
		t.Fatal("temporary retry gate never released", u.ord, u.lineEngage)
	}
}

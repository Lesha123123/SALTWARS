package sim

import (
	"math"
	"reflect"
	"testing"
)

func TestAuthoredMapsActualGeometry(t *testing.T) {
	for id, m := range authoredBoards {
		t.Run(id, func(t *testing.T) {
			w := authoredWorld(m)
			if len(m.Polygons) == 0 && string(w.terrain) != joinRows(m.Terrain) {
				t.Fatal("source terrain modified")
			}
			for _, b := range m.Bases {
				p := vec{b.X, b.Y}
				if !w.buildTerrainFits(p, baseSpecs["hq"].Radius+.18) || !w.flatFoundation(p, baseSpecs["hq"].Radius+.18) {
					t.Errorf("base collision id=%s at %v kind=%s", b.ID, p, b.Kind)
				}
			}
			for _, d := range m.Deposits {
				if !w.terrainFits(vec{d.X, d.Y}, baseSpecs["ore"].Radius) {
					t.Errorf("deposit blocked at %.2f %.2f", d.X, d.Y)
				}
			}
			for i, a := range m.Deposits {
				for _, b := range m.Deposits[i+1:] {
					if distance(vec{a.X, a.Y}, vec{b.X, b.Y}) < 2*baseSpecs["ore"].Radius {
						t.Errorf("overlap ore %v %v", a, b)
					}
				}
			}

			players := []Player{{ID: 1, Team: 1, Faction: "forge"}, {ID: 2, Team: 1, Faction: "prism"}, {ID: 3, Team: 2, Faction: "drift"}, {ID: 4, Team: 2, Faction: "bastion"}}
			for _, mode := range []string{"ffa", "teams"} {
				for _, objective := range []string{"control", "elimination"} {
					for seed := 0; seed < 8; seed++ {
						g := New(Config{Expanded: true, Map: id, Mode: mode, Objective: objective, Seed: int64(seed), Players: players})
						if g == nil || g.world.width() != m.Width || len(g.deposits) != len(m.Deposits) || len(g.baseSites) != len(m.Bases) {
							t.Fatalf("config %s %s seed %d", mode, objective, seed)
						}
						seats := map[vec]bool{}
						for _, p := range g.players {
							if seats[p.home] {
								t.Fatalf("duplicate seat %v", p.home)
							}
							seats[p.home] = true
							if !g.world.terrainFits(p.home, g.alive(p.hq).spec.Radius) {
								t.Errorf("starting HQ invalid %v", p.home)
							}
							for _, a := range g.actors {
								if a.Owner == p.ID && a.Kind == "worker" && !g.world.terrainFits(pos(a), a.spec.Radius) {
									t.Errorf("worker illegal %v", pos(a))
								}
							}
						}
						for _, p := range g.players {
							if !reflect.DeepEqual(g.View(p.ID).Deposits, g.deposits) || !reflect.DeepEqual(g.View(p.ID).BaseSites, g.baseSites) {
								t.Fatal("private public marker drift")
							}
						}
					}
				}
			}
			t.Logf("%s 32 actual 4-player starts, %d bases %d deposits", id, len(m.Bases), len(m.Deposits))
		})
	}
}
func joinRows(r []string) string {
	var s string
	for _, p := range r {
		s += p
	}
	return s
}
func TestAuthoredMapAdmission(t *testing.T) {
	for id, m := range authoredBoards {
		for _, mode := range []string{"ffa", "teams"} {
			for n := 1; n <= 9; n++ {
				good := n >= 2 && n <= len(m.Starts) && (mode != "teams" || n%2 == 0)
				if (MapStartProblem(id, mode, "control", n, n/2, n-n/2) == "") != good {
					t.Errorf("%s %s %d", id, mode, n)
				}
			}
		}
	}
}

func authoredComponent(w *world, from vec, r float64) []bool {
	seen := make([]bool, len(w.terrain))
	i := w.cell(from)
	if !w.contactCenterFit(i, r) {
		return seen
	}
	seen[i] = true
	queue := []int{i}
	for j := 0; j < len(queue); j++ {
		i = queue[j]
		x, y := w.xy(i)
		for k, d := range contactDirections {
			a, b := x+d[0], y+d[1]
			if a < 0 || b < 0 || a >= w.width() || b >= w.width() {
				continue
			}
			z := w.idx(a, b)
			if seen[z] || !w.contactCenterFit(z, r) || !w.contactEdgeFit(i, z, k, r) {
				continue
			}
			seen[z] = true
			queue = append(queue, z)
		}
	}
	return seen
}

func TestAuthoredMapRoutes(t *testing.T) {
	for id, m := range authoredBoards {
		t.Run(id, func(t *testing.T) {
			w := authoredWorld(m)
			for _, r := range []float64{baseSpecs["worker"].Radius, baseSpecs["heavy"].Radius} {
				c := authoredComponent(&w, authoredVec(m.Starts[0]), r)
				for _, b := range m.Bases {
					if !c[w.cell(vec{b.X, b.Y})] {
						t.Errorf("unreachable base %v radius %.2f", b, r)
					}
				}
				for _, q := range m.Stations {
					if _, ok := authoredCaptureApproach(&w, c, authoredVec(q)); !ok {
						t.Errorf("unreachable station capture radius %v radius %.2f", q, r)
					}
				}
			}
		})
	}
}

func TestAuthoredMapIncomePaid(t *testing.T) {
	maps := map[string]authoredMap{}
	for id, m := range authoredBoards {
		maps[id] = m
	}
	for _, id := range []string{"dams", "reservoir"} {
		maps[id] = authoredMap{Starts: make([]Objective, 4)}
	}
	authoredIncomePaid(t, maps)
}
func authoredIncomePaid(t *testing.T, maps map[string]authoredMap) {
	for id, m := range maps {
		for _, race := range []string{"forge", "drift", "prism", BastionFaction} {
			t.Run(id+"/"+race, func(t *testing.T) {
				p := []Player{}
				for n := 1; n <= len(m.Starts); n++ {
					p = append(p, Player{ID: n, Faction: race})
				}
				g := New(Config{Expanded: true, Map: id, Objective: "elimination", Seed: 0, Players: p})
				paid := 0
				for _, p := range g.players {
					h := g.alive(p.hq)
					if race == "prism" {
						ss := irisStructures(g, p.ID, siphonKind)
						if len(ss) != 1 {
							t.Errorf("no starting siphon at %v", p.home)
							continue
						}
						v := g.nearestSiphon(p, h, g.localCluster(h))
						if v == nil {
							t.Errorf("no legal paid siphon at %v", p.home)
							continue
						}
						if err := g.Command(p.ID, Command{Op: "train", IDs: []int{h.ID}, Kind: siphonKind, Target: v.ID}); err != nil {
							t.Errorf("paid siphon at %v: %v", p.home, err)
						} else {
							paid++
						}
					} else {
						if err := g.Command(p.ID, Command{Op: "train", IDs: []int{h.ID}, Kind: "worker"}); err != nil {
							t.Errorf("paid worker at %v: %v", p.home, err)
						} else {
							paid++
						}
					}
				}
				if paid != len(m.Starts) {
					t.Errorf("paid admissions %d/%d", paid, len(m.Starts))
				}
				at80 := []int{}
				at120 := []int{}
				for g.tick < 1200 {
					g.Step()
					if g.tick == 800 {
						for _, p := range g.players {
							at80 = append(at80, p.mined)
						}
					}
				}
				for _, p := range g.players {
					at120 = append(at120, p.mined)
					if p.mined == 0 {
						t.Errorf("no income at %v", p.home)
					}
					if race == "prism" && len(irisStructures(g, p.ID, siphonKind)) != 2 {
						t.Errorf("paid siphon incomplete %v", p.home)
					}
				}
				t.Logf("%s %s paid %d: 80s %v 120s %v", id, race, paid, at80, at120)
			})
		}
	}
}

func authoredCaptureApproach(w *world, c []bool, q vec) (vec, bool) {
	best := vec{}
	d := captureRadius * captureRadius
	for i, reached := range c {
		if !reached {
			continue
		}
		p := w.center(i)
		s := p.sub(q).len2()
		if s <= d && w.clearRay(i, w.cell(q)) {
			best = p
			d = s
		}
	}
	return best, d < captureRadius*captureRadius
}

func TestAuthoredNativeCaptureAndMove(t *testing.T) {
	for id, m := range authoredBoards {
		t.Run(id, func(t *testing.T) {
			g := New(Config{Map: id, Expanded: true, Objective: "control", Players: []Player{{ID: 1, Faction: "forge"}, {ID: 2, Faction: BastionFaction}}})
			p := g.byPlayer[1]
			home := p.home
			from := g.freeSpot(home.add(vec{2, 0}), "guard", 0, false)
			u := g.createAt(1, "guard", from, true)
			reach := authoredComponent(&g.world, from, u.spec.Radius)
			for _, s := range g.stations {
				q, ok := authoredCaptureApproach(&g.world, reach, pos(s))
				if !ok {
					t.Fatal("no real capture approach", pos(s))
				}
				fixedDrive(t, g, u, id+" actual relay movement", q)
				fixedUntil(t, g, 200, "actual capture", func() bool { return s.Owner == 1 })
				// Verify equal four source stations grant exactly 1 per active point.
				if len(m.Stations) == 4 {
					before := p.score
					g.scoreRelays()
					if p.score-before != 1 {
						t.Errorf("source station value %d", p.score-before)
					}
				}
				t.Logf("station %v actual captured from %v", pos(s), pos(u))
				// Stop holding previous station to avoid re-capture in sequential probe.
				s.Owner = 0
				s.presence = 0
			}
			// Independent movement witness after the armed capture probe.
			u.HP = 0
			g.removeDead()
			// Carrier may cross real impassable terrain, using the existing air command.
			c := g.createAt(2, carrierKind, g.freeSpot(g.byPlayer[2].home, "guard", 0, false), true)
			goal := g.world.middle()
			if err := g.Command(2, Command{Op: "move", IDs: []int{c.ID}, X: goal.x, Y: goal.y}); err != nil {
				t.Fatal(err)
			}
			for j := 0; j < 3200 && distance(pos(c), goal) >= .78; j++ {
				g.Step()
			}
			if distance(pos(c), goal) >= .78 {
				t.Fatalf("carrier failed pos=%v goal=%v ord=%+v hp=%d over=%v tick=%d", pos(c), goal, c.ord, c.HP, g.over, g.tick)
			}
			t.Logf("actual air command arrived %v", pos(c))
			if m.PlayableRect != [4]int{} && g.Command(2, Command{Op: "move", IDs: []int{c.ID}, X: 1.5, Y: 1.5}) == nil {
				t.Fatal("air command outside source playable rect")
			}
		})
	}
}

func TestAuthoredNativeExpansion(t *testing.T) {
	for id, m := range authoredBoards {
		t.Run(id, func(t *testing.T) {
			g := New(Config{Map: id, Expanded: true, Objective: "elimination", Players: []Player{{ID: 1, Faction: "prism"}, {ID: 2, Faction: "forge"}}})
			p := g.byPlayer[1]
			home := p.home
			var q vec
			d := math.Inf(1)
			for _, b := range m.Bases {
				if b.Kind != "expansion" {
					continue
				}
				z := vec{b.X, b.Y}
				if distance(home, z) < d {
					q = z
					d = distance(home, z)
				}
			}
			if d == math.Inf(1) {
				t.Fatal("no source expansion")
			}
			for _, kind := range []string{"worker", "heavy"} {
				u := g.createAt(2, kind, g.freeSpot(home.add(vec{2, 0}), "guard", 0, false), true)
				fixedDrive(t, g, u, id+" actual "+kind+" expansion route", q)
				t.Logf("%s real %s to expansion %v", id, kind, pos(u))
				u.HP = 0
				g.removeDead()
			}
			var worker *actor
			for _, a := range g.actors {
				if a.Owner == 1 && a.Kind == "worker" {
					worker = a
					break
				}
			}
			if worker == nil {
				t.Fatal("no builder")
			}
			in := q.sub(home).unit()
			approach := q.sub(in.scale(2.85))
			if !g.world.terrainFits(approach, worker.spec.Radius) {
				approach = snapToGround(&g.world, approach, worker.spec.Radius)
			}
			fixedDrive(t, g, worker, id+" actual builder", approach)
			cost := g.spec(p, "hq").Cost
			fixedUntil(t, g, 1000, "earn actual HQ salt", func() bool { return p.ore >= cost })
			if err := g.Command(p.ID, Command{Op: "build", IDs: []int{worker.ID}, Kind: "hq", X: q.x, Y: q.y}); err != nil {
				t.Fatal("paid source expansion", err)
			}
			var h *actor
			fixedUntil(t, g, 1000, "actual paid HQ", func() bool {
				for _, a := range g.solids {
					if a.Owner == p.ID && a.Kind == "hq" && a.Build >= 1 && distance(pos(a), q) < .1 {
						h = a
						return true
					}
				}
				return false
			})
			key := irisGrantKey{p.ID, g.localCluster(h)}
			fixedUntil(t, g, 300, "local Siphon grant", func() bool { return g.iris.granted[key] })
			t.Logf("paid source expansion %v complete and one Siphon, tick %d", q, g.tick)
		})
	}
}

func TestAuthoredAllFormats(t *testing.T) {
	for id, m := range authoredBoards {
		for _, f := range m.formats() {
			for _, n := range f.Players {
				for _, seed := range []int64{0, 7, 512} {
					var p []Player
					for i := 1; i <= n; i++ {
						p = append(p, Player{ID: i, Team: 1 + (i-1)%2, Faction: "forge"})
					}
					g := New(Config{Map: id, Expanded: true, Mode: f.Mode, Objective: "elimination", Seed: seed, Players: p})
					if g == nil || len(g.players) != n || g.world.width() != m.Width {
						t.Fatal(id, f.Mode, n, seed)
					}
					occupied := map[vec]bool{}
					for _, p := range g.players {
						if occupied[p.home] {
							t.Fatal(id, "duplicate", f.Mode, n, seed, p.home)
						}
						occupied[p.home] = true
					}
				}
			}
		}
	}
}

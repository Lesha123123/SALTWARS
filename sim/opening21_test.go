package sim

import (
	"encoding/csv"
	"fmt"
	"os"
	"strconv"
	"testing"
)

func scenario21Writer(t *testing.T, env string, header []string) (*csv.Writer, func()) {
	t.Helper()
	path := os.Getenv(env)
	if path == "" {
		t.Skip("set " + env + " to retain scenario rows")
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w := csv.NewWriter(f)
	if err := w.Write(header); err != nil {
		f.Close()
		t.Fatal(err)
	}
	return w, func() {
		t.Helper()
		w.Flush()
		if err := w.Error(); err != nil {
			t.Error(err)
		}
		if err := f.Close(); err != nil {
			t.Error(err)
		}
	}
}

func rally21Order(g *Game, id int, e Entity, q vec, op string) error {
	return g.Command(id, Command{Op: op, IDs: []int{e.ID}, X: q.x, Y: q.y})
}

func TestRoles21GuideEconomicOpportunity(t *testing.T) {
	out, done := scenario21Writer(t, "SIM21_GUIDE", []string{"map", "seed", "plan", "paid", "mined_60", "mined_120", "mined_180", "stock_120", "stock_180", "guide_served_frames", "worker_count"})
	defer done()
	num := strconv.Itoa
	for _, m := range []string{"ring", "delta"} {
		for _, seat := range []int64{0, 1, 4, 5} {
			for _, plan := range []string{"save", "worker", "guide", "idle_guide"} {
				seed := 4404096 + seat
				g := New(Config{Map: m, Mode: "ffa", Minutes: 10, Seed: seed,
					Players: []Player{{ID: 1, Faction: "drift"}, {ID: 2, Faction: "drift"}}})
				view := g.View(1)
				h := g.alive(g.byPlayer[1].hq)
				home := pos(h)
				var target Entity
				actorID := 0
				for _, e := range view.Entities {
					if e.Owner == 1 && e.Kind == "worker" {
						actorID = e.Target
						break
					}
				}
				target = entity21(g, 1, actorID)
				if target.Kind != "ore" {
					t.Fatal("normal workers never selected a known vein")
				}
				v := vec{target.X, target.Y}
				straight := v.sub(home)
				center := home.add(straight.scale(.48)).add(vec{-straight.y, straight.x}.unit().scale(1.0))
				if plan == "idle_guide" {
					center = home.add(straight.unit().scale(-5.4))
				}
				paid := 0
				if plan != "save" {
					k := "guide"
					if plan == "worker" {
						k = "worker"
					}
					if err := g.Command(1, Command{Op: "train", IDs: []int{h.ID}, Kind: k}); err != nil {
						t.Fatal(err)
					}
					paid = baseSpecs[k].Cost
				}
				ordered := false
				var mined60, mined120, stock120, support int
				for g.tick < 180*Hz {
					g.Step()
					if !ordered && (plan == "guide" || plan == "idle_guide") {
						for _, e := range g.View(1).Entities {
							if e.Owner == 1 && e.Kind == "guide" {
								if err := rally21Order(g, 1, e, center, "move"); err != nil {
									t.Fatal(err)
								}
								ordered = true
								break
							}
						}
					}
					for _, e := range g.actors {
						if e.Owner == 1 && e.Kind == "worker" && e.cargo > 0 && g.movementSpeed(e) > e.spec.Speed {
							support++
						}
					}
					switch g.tick {
					case 60 * Hz:
						mined60 = g.View(1).Scores[0].Mined
					case 120 * Hz:
						mined120, stock120 = g.View(1).Scores[0].Mined, g.View(1).Ore
					}
				}
				end := g.View(1)
				if plan == "guide" && support == 0 {
					t.Fatal("guide placed alongside quarry but never sped a delivery")
				}
				out.Write([]string{m, fmt.Sprint(seed), plan, num(paid), num(mined60), num(mined120), num(end.Scores[0].Mined),
					num(stock120), num(end.Ore), num(support), num(countKind(g, 1, "worker"))})
			}
		}
	}
}

func TestRoles21PairedOpeningPressure(t *testing.T) {
	out, done := scenario21Writer(t, "SIM21_RAID", []string{"map", "seed", "faction", "raid", "defence", "raid_cost", "defence_cost", "first_visible_tick", "defence_order_tick", "first_hit_hq", "defender_hq_hp", "defender_workers_60", "defender_workers_120", "defender_mined_60", "defender_mined_120", "attackers_alive_120", "defender_kills", "ended"})
	defer done()
	num := strconv.Itoa
	for _, m := range []string{"ring", "delta"} {
		for _, f := range []string{"forge", "drift", "prism"} {
			hqKind := headquartersChoice(f)
			for _, seat := range []int64{0, 1, 4, 5} {
				for _, raid := range []string{"three_scout", "mixed"} {
					for _, defence := range []string{"tower_react", "hq_pair"} {
						seed := 4411392 + seat
						g := New(Config{Map: m, Mode: "ffa", Minutes: 10, Seed: seed, Players: []Player{{ID: 1, Faction: f}, {ID: 2, Faction: f}}})
						a, d := g.byPlayer[2], g.byPlayer[1]
						launch := func(id int, kind string) {
							p := g.byPlayer[id]
							if err := g.Command(id, Command{Op: "train", IDs: []int{p.hq}, Kind: kind}); err != nil {
								t.Fatalf("%s/%s/%s: %v", m, f, kind, err)
							}
						}
						second := "scout"
						if raid == "mixed" {
							second = hqKind
						}
						for _, k := range []string{"scout", second, "scout"} {
							launch(2, k)
						}
						rc := 110 + baseSpecs[second].Cost
						dc := baseSpecs["tower"].Cost
						if defence == "hq_pair" {
							launch(1, hqKind)
							launch(1, "scout")
							dc = 55 + baseSpecs[hqKind].Cost
						}
						publicHQ := g.world.middle().scale(2).sub(a.home)
						goal := publicHQ.add(a.home.sub(publicHQ).unit().scale(3))
						var seen, responded, hit, workers60, mined60 int
						attackDispatched := map[int]bool{}
						defencePositioned := map[int]bool{}
						for g.tick < 120*Hz && !g.over {
							if g.tick%4 == 0 {
								dView := g.View(1)
								if defence == "tower_react" && seen > 0 && responded == 0 && g.tick >= seen+Hz {
									if openingBuild(g, 1, "tower", a.home.sub(d.home)) {
										responded = g.tick
									}
								}
								if defence == "hq_pair" {
									for _, e := range dView.Entities {
										if e.Owner != 1 || e.Kind != hqKind && e.Kind != "scout" {
											continue
										}
										threat := Entity{}
										best := 1e30
										for _, q := range dView.Entities {
											if q.Owner != 2 || q.Kind == "hq" || q.Kind == "worker" {
												continue
											}
											if dis := distance(vec{e.X, e.Y}, vec{q.X, q.Y}); dis < best {
												threat, best = q, dis
											}
										}
										if e.Kind == "guide" {
											if !defencePositioned[e.ID] {
												spot := d.home.add(a.home.sub(d.home).unit().scale(3))
												_ = rally21Order(g, 1, e, spot, "move")
												defencePositioned[e.ID] = true
											}
											continue
										}
										radius := 5.0
										if e.Kind == "bulwark" {
											radius = 2.2
										}
										if threat.ID != 0 && best <= radius && e.Target != threat.ID && distance(vec{threat.X, threat.Y}, d.home) < 8 {
											_ = g.Command(1, Command{Op: "attack", IDs: []int{e.ID}, Target: threat.ID})
										} else if !defencePositioned[e.ID] {
											spot := d.home.add(a.home.sub(d.home).unit().scale(3.2))
											center := g.world.middle().sub(d.home).unit()
											if e.Kind == "pulse" {
												spot = spot.add(vec{center.y, -center.x}.scale(.9))
											}
											_ = rally21Order(g, 1, e, spot, "move")
											defencePositioned[e.ID] = true
										}
									}
								}
								for _, e := range g.View(2).Entities {
									if e.Owner != 2 || e.Kind != "scout" && e.Kind != hqKind || attackDispatched[e.ID] {
										continue
									}
									cmd := "assault"
									point := goal
									if e.Kind == "guide" {
										cmd = "move"
										point = a.home.add(publicHQ.sub(a.home).unit().scale(13))
									}
									if err := rally21Order(g, 2, e, point, cmd); err != nil {
										t.Fatal(err)
									}
									attackDispatched[e.ID] = true
								}
							}
							g.Step()
							if seen == 0 {
								for _, e := range g.actors {
									if e.Owner == 2 && (e.Kind == "scout" || e.Kind == hqKind) && g.canSee(d, e) {
										seen = g.tick
										break
									}
								}
							}
							if h := g.alive(d.hq); h != nil && hit == 0 && h.HP < h.MaxHP {
								hit = g.tick
							}
							if g.tick == 60*Hz {
								workers60, mined60 = countKind(g, 1, "worker"), d.mined
							}
						}
						hp := 0
						if h := g.alive(d.hq); h != nil {
							hp = h.HP
						}
						attackers := countKind(g, 2, "scout") + countKind(g, 2, hqKind)
						out.Write([]string{m, fmt.Sprint(seed), f, raid, defence, num(rc), num(dc), num(seen),
							num(responded), num(hit), num(hp), num(workers60), num(countKind(g, 1, "worker")),
							num(mined60), num(d.mined), num(attackers), num(d.kills), strconv.FormatBool(g.over)})
						if len(attackDispatched) != 3 {
							t.Fatalf("%s/%d %s %s incomplete raid: %d", m, seed, raid, defence, len(attackDispatched))
						}
					}
				}
			}
		}
	}
}

func TestRoles21BotAdoption(t *testing.T) {
	out, done := scenario21Writer(t, "SIM21_BOTS", []string{"map", "seed", "id", "faction", "strategy", "first_hq_role", "first_yard_role", "first_guard", "workers_120", "mined_120", "hq_alive_180", "tech_180", "guide_effect_samples"})
	defer done()
	num := strconv.Itoa
	hqUses, yardUses := map[string]int{}, map[string]int{}
	for _, m := range []string{"ring", "delta"} {
		for rot := range 8 {
			seed := 4415488 + int64(rot)
			players := make([]Player, 6)
			for i := range players {
				players[i] = Player{ID: i + 1, Faction: []string{"forge", "drift", "prism"}[(i+rot)%3], Bot: true}
			}
			g := New(Config{Map: m, Minutes: 10, Seed: seed, Players: players})
			var firstHQ, firstYard, firstGuard, workers, mined, boost [9]int
			for g.tick < 180*Hz && !g.over {
				g.Step()
				if g.tick%2 == 0 {
					for _, e := range g.actors {
						if e.Owner == 0 || e.HP <= 0 {
							continue
						}
						p := g.byPlayer[e.Owner]
						tch, _ := factionTech(p.Faction)
						if e.Kind == headquartersChoice(p.Faction) && firstHQ[p.ID] == 0 {
							firstHQ[p.ID] = g.tick
						}
						if e.Kind == tch.Upgrade && firstYard[p.ID] == 0 {
							firstYard[p.ID] = g.tick
						}
						if e.Kind == "guard" && firstGuard[p.ID] == 0 {
							firstGuard[p.ID] = g.tick
						}
						if e.Kind == "worker" && e.cargo > 0 && g.movementSpeed(e) > e.spec.Speed {
							boost[p.ID]++
						}
					}
				}
				if g.tick == 120*Hz {
					for _, p := range g.players {
						workers[p.ID], mined[p.ID] = countKind(g, p.ID, "worker"), p.mined
					}
				}
			}
			for _, p := range g.players {
				id := p.ID
				if firstHQ[id] > 0 {
					hqUses[p.Faction]++
				}
				if firstYard[id] > 0 {
					yardUses[p.Faction]++
				}
				if startOre+p.mined+p.reserveGrant+p.refunded-p.spent != p.ore {
					t.Fatal("bot has an illegal ledger")
				}
				out.Write([]string{m, fmt.Sprint(seed), num(id), p.Faction, p.bot.strategy, num(firstHQ[id]), num(firstYard[id]),
					num(firstGuard[id]), num(workers[id]), num(mined[id]), strconv.FormatBool(!p.out), strconv.FormatBool(p.research.complete), num(boost[id])})
			}
		}
	}
	for _, f := range []string{"forge", "drift", "prism"} {
		if hqUses[f] == 0 || yardUses[f] == 0 {
			t.Errorf("%s never used a new tier: HQ %d, yard %d", f, hqUses[f], yardUses[f])
		}
	}
	t.Logf("HQ adoption %v; yard adoption %v", hqUses, yardUses)
}

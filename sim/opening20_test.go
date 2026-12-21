package sim

import (
	"encoding/csv"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"
)

func openingBuild(g *Game, id int, kind string, basis vec) bool {
	v := g.View(id)
	var workers []int
	var home vec
	for _, e := range v.Entities {
		if e.Owner != id {
			continue
		}
		if e.Kind == "hq" {
			home = vec{e.X, e.Y}
		}
		if e.Kind == "worker" && e.Action != "build" && len(workers) < 2 {
			workers = append(workers, e.ID)
		}
		if e.Kind == kind {
			return true
		}
	}
	angle := math.Atan2(basis.y, basis.x)
	for _, radius := range []float64{3.8, 2.9, 4.4, 5.5} {
		for _, shift := range []float64{0, .45, -.45, .9, -.9, 1.5, -1.5, math.Pi} {
			p := home.add(vec{math.Cos(angle + shift), math.Sin(angle + shift)}.scale(radius))
			if g.Command(id, Command{Op: "build", IDs: workers, Kind: kind, X: p.x, Y: p.y}) == nil {
				return true
			}
		}
	}
	return false
}

// These are scripted commands equivalent to a client. Hidden HQ coordinates
// are never fetched; the two-start opposite approach is public by rule.
func TestPreviewOpeningAB(t *testing.T) {
	file := os.Getenv("SIM20_OPENINGS")
	if file == "" {
		t.Skip("set SIM20_OPENINGS output path")
	}
	f, err := os.Create(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	out := csv.NewWriter(f)
	defer out.Flush()
	out.Write([]string{"scout_cost", "scout_time", "map", "seed", "faction", "defence", "first_scout", "first_contact", "first_damage", "first_defence", "workers_60", "workers_120", "mined_60", "mined_120", "attacker_scouts_120", "hq_hp_120", "attack_orders", "technology", "defender_score", "first_reaction", "first_hq_hit", "hq_hp_60", "defender_kills"})
	base := baseSpecs["scout"]
	defer func() { baseSpecs["scout"] = base }()
	s := strconv.Itoa
	variants := [][2]int{{55, 8}, {55, 10}, {60, 8}}
	openings := []string{"economy", "guard", "tower", "research"}
	if os.Getenv("SIM20_REACT") == "1" {
		variants = [][2]int{{55, 10}}
		openings = []string{"react_guard", "react_tower", "evac_guard", "evac_tower"}
	}
	for _, variant := range variants {
		a := base
		a.Cost, a.Seconds = variant[0], float64(variant[1])
		baseSpecs["scout"] = a
		for _, m := range []string{"ring", "delta"} {
			for _, faction := range []string{"forge", "drift", "prism"} {
				for _, seat := range []int{0, 1, 4, 5} {
					for _, opening := range openings {
						reactive := strings.HasPrefix(opening, "react_") || strings.HasPrefix(opening, "evac_")
						evacuate := strings.HasPrefix(opening, "evac_")
						plan := opening
						if reactive {
							plan = strings.SplitN(opening, "_", 2)[1]
						}
						seed := int64(4012304 + seat)
						roster := []Player{{ID: 1, Faction: faction}, {ID: 2, Faction: faction}}
						g := New(Config{Map: m, Mode: "ffa", Minutes: 10, Seed: seed, Players: roster})
						own := g.View(2)
						var hq int
						var home vec
						for _, e := range own.Entities {
							if e.Kind == "hq" && e.Owner == 2 {
								hq = e.ID
								home = vec{e.X, e.Y}
							}
						}
						for range 3 {
							if err := g.Command(2, Command{Op: "train", IDs: []int{hq}, Kind: "scout"}); err != nil {
								t.Fatal(err)
							}
						}
						away := vec{float64(own.W), float64(own.H)}.sub(home)
						q := away.add(home.sub(away).unit().scale(3))
						goalOrders := map[int]bool{}
						var firstSci, firstSeen, firstDamage, firstDef, atkOrders, reactAt, evacAt int
						var midWorkers, midMined, hqHit, midHQHP int
						commissioned, requested := false, false
						for g.tick < 120*Hz && !g.over {
							if g.tick%4 == 0 {
								// The defender evaluates only their own regular snapshot.
								d := g.View(1)
								kind := "yard"
								if plan == "tower" {
									kind = "tower"
								}
								// Allow one full second for reading the visible threat.
								// Evacuation is a regular group movement; wait 3.4 s to
								// dispatch builders rather than cancel it immediately.
								if reactive && evacuate && evacAt == 0 && firstSeen > 0 && g.tick >= firstSeen+Hz {
									var workers []int
									var threat vec
									best := 100.
									for _, e := range d.Entities {
										if e.Owner == 1 && e.Kind == "worker" {
											workers = append(workers, e.ID)
										}
										if e.Owner == 2 && e.Kind == "scout" {
											q := vec{e.X, e.Y}
											if dis := distance(q, away); dis < best {
												threat, best = q, dis
											}
										}
									}
									if best < 100 && len(workers) > 0 {
										out := away.sub(threat).unit()
										side := vec{-out.y, out.x}
										q := away.add(out.scale(7)).add(side.scale(4))
										q.x = max(2, min(float64(d.W)-2, q.x))
										q.y = max(2, min(float64(d.H)-2, q.y))
										if g.Command(1, Command{Op: "move", IDs: workers, X: q.x, Y: q.y}) == nil {
											evacAt, reactAt = g.tick, g.tick
										}
									}
								}
								ready := g.tick < 20*Hz
								heading := home.sub(away)
								if reactive {
									ready = firstSeen > 0 && g.tick >= firstSeen+Hz && (!evacuate || evacAt > 0 && g.tick >= evacAt+34)
									// Only choose a site that can cover the
									// attack lane, not the far side of the HQ.
									if plan == "guard" {
										heading = vec{-heading.y, heading.x}
									}
								}
								if plan != "economy" && !commissioned && ready {
									commissioned = openingBuild(g, 1, kind, heading)
									if commissioned && reactive && reactAt == 0 {
										reactAt = g.tick
									}
								}
								var builder, yard, tower, workerCount int
								var guards []Entity
								for _, e := range d.Entities {
									if e.Owner != 1 {
										continue
									}
									switch e.Kind {
									case "yard":
										if e.Build >= 1 {
											yard = e.ID
										}
									case "tower":
										if e.Build >= 1 {
											tower = e.ID
										}
									case "guard", "repairer", "interceptor", "observer":
										if e.Kind == "guard" {
											guards = append(guards, e)
										}
										if firstDef == 0 {
											firstDef = g.tick
										}
									case "worker":
										workerCount++
									case "hq":
										if len(e.Queue) == 0 {
											builder = e.ID
										}
									}
								}
								if tower != 0 && firstDef == 0 {
									firstDef = g.tick
								}
								switch plan {
								case "economy":
									if builder != 0 && workerCount < 6 {
										_ = g.Command(1, Command{Op: "train", IDs: []int{builder}, Kind: "worker"})
									}
								case "guard":
									if yard != 0 && !requested {
										requested = g.Command(1, Command{Op: "train", IDs: []int{yard}, Kind: "guard"}) == nil
									}
								case "research":
									if yard != 0 && len(d.Technologies) > 0 {
										tech := d.Technologies[0]
										if tech.State == "available" {
											_ = g.Command(1, Command{Op: "tech", Kind: tech.ID})
										}
										if tech.State == "complete" && !requested {
											tch, _ := factionTech(faction)
											requested = g.Command(1, Command{Op: "train", IDs: []int{yard}, Kind: tch.Upgrade}) == nil
										}
									}
								}
								// Real defensive micro: protect the front facing
								// the visible raid. Once the target leaves fog,
								// only reassign to another actually visible drone.
								if reactive {
									for _, guard := range guards {
										best := 18.
										var target int
										for _, q := range d.Entities {
											if q.Owner != 2 || q.Kind != "scout" {
												continue
											}
											r := distance(vec{guard.X, guard.Y}, vec{q.X, q.Y})
											if r < best {
												best, target = r, q.ID
											}
										}
										if target != 0 && target != guard.Target {
											_ = g.Command(1, Command{Op: "attack", IDs: []int{guard.ID}, Target: target})
										}
									}
								}
								m := g.View(2)
								for _, e := range m.Entities {
									if e.Owner != 2 || e.Kind != "scout" || goalOrders[e.ID] {
										continue
									}
									if firstSci == 0 {
										firstSci = g.tick
									}
									if err := g.Command(2, Command{Op: "assault", IDs: []int{e.ID}, X: q.x, Y: q.y}); err != nil {
										t.Fatal(err)
									}
									goalOrders[e.ID] = true
									atkOrders++
								}
							}
							g.Step()
							h := g.byPlayer[1]
							if firstSeen == 0 {
								for _, e := range g.actors {
									if e.Owner == 2 && e.Kind == "scout" && g.canSee(h, e) {
										firstSeen = g.tick
										break
									}
								}
							}
							if firstDamage == 0 {
								for _, e := range h.events {
									if e.Kind == "attack" || e.Kind == "alarm" {
										firstDamage = e.Tick
										break
									}
								}
							}
							if e := g.alive(h.hq); e != nil {
								if hqHit == 0 && e.HP < e.MaxHP {
									hqHit = g.tick
								}
								if g.tick == 60*Hz {
									midHQHP = e.HP
								}
							}
							if g.tick == 60*Hz {
								midWorkers, midMined = countKind(g, 1, "worker"), h.mined
							}
						}
						if atkOrders == 0 || firstSci == 0 {
							t.Fatal("attacker did not actually commission a scout")
						}
						if !reactive && plan != "economy" && !commissioned {
							t.Fatal("defender no legal construction")
						}
						hp := 0
						if e := g.alive(g.byPlayer[1].hq); e != nil {
							hp = e.HP
						}
						tech := "-"
						if g.byPlayer[1].research.complete {
							tech = "complete"
						}
						if err := out.Write([]string{s(variant[0]), s(variant[1]), m, fmt.Sprint(seed), faction, opening,
							s(firstSci), s(firstSeen), s(firstDamage), s(firstDef), s(midWorkers), s(countKind(g, 1, "worker")),
							s(midMined), s(g.byPlayer[1].mined), s(countKind(g, 2, "scout")), s(hp), s(atkOrders), tech, s(g.byPlayer[1].score), s(reactAt), s(hqHit), s(midHQHP), s(g.byPlayer[1].kills)}); err != nil {
							t.Fatal(err)
						}
					}
				}
			}
		}
	}
	out.Flush()
	if out.Error() != nil {
		t.Fatal(out.Error())
	}
}

func countKind(g *Game, id int, kind string) int {
	n := 0
	for _, e := range g.actors {
		if e.Owner == id && e.Kind == kind && e.HP > 0 {
			n++
		}
	}
	return n
}

func TestPreviewRushTransitionsToControl(t *testing.T) {
	file := os.Getenv("SIM20_SWITCH")
	if file == "" {
		t.Skip("set SIM20_SWITCH output path")
	}
	f, err := os.Create(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	out := csv.NewWriter(f)
	defer out.Flush()
	out.Write([]string{"map", "seed", "retreat", "first_hazard_tick", "retreat_tick", "scouts_alive_180", "workers_defender_180", "defender_hq_hp", "points_180", "station_ownership"})
	for _, m := range []string{"ring", "delta"} {
		for _, seat := range []int64{0, 1, 4, 5} {
			for _, switchControl := range []bool{false, true} {
				g := New(Config{Map: m, Mode: "ffa", Objective: "control", Minutes: 10, Seed: 4012304 + seat,
					Players: []Player{{ID: 1, Faction: "forge"}, {ID: 2, Faction: "forge"}}})
				own := g.View(2)
				var headquarters Entity
				for _, e := range own.Entities {
					if e.Owner == 2 && e.Kind == "hq" {
						headquarters = e
					}
				}
				home := vec{headquarters.X, headquarters.Y}
				away := vec{float64(own.W), float64(own.H)}.sub(home)
				firstApproach := away.add(home.sub(away).unit().scale(3))
				flank := own.Stations[1]
				for _, s := range own.Stations[2:] {
					if distance(home, vec{s.X, s.Y}) < distance(home, vec{flank.X, flank.Y}) {
						flank = s
					}
				}
				rally := vec{flank.X, flank.Y}.add(home.sub(vec{flank.X, flank.Y}).unit().scale(1.7))
				for range 3 {
					if err := g.Command(2, Command{Op: "train", IDs: []int{headquarters.ID}, Kind: "scout"}); err != nil {
						t.Fatal(err)
					}
				}
				scoutSent := map[int]bool{}
				hazard, retreat, defSeen := 0, 0, 0
				towerSet := false
				for g.tick < 180*Hz && !g.over {
					if g.tick%4 == 0 {
						if defSeen > 0 && g.tick >= defSeen+Hz && !towerSet {
							towerSet = openingBuild(g, 1, "tower", home.sub(away))
						}
						a := g.View(2)
						damaged := false
						ids := []int{}
						for _, e := range a.Entities {
							if e.Owner == 2 && e.Kind == "scout" {
								ids = append(ids, e.ID)
								if e.HP < e.MaxHP {
									damaged = true
								}
							}
						}
						if damaged && hazard == 0 {
							hazard = g.tick
						}
						if hazard != 0 && switchControl && retreat == 0 && len(ids) > 0 {
							if err := g.Command(2, Command{Op: "move", IDs: ids, X: rally.x, Y: rally.y}); err != nil {
								t.Fatal(err)
							}
							retreat = g.tick
							for _, id := range ids {
								scoutSent[id] = true
							}
						}
						for _, id := range ids {
							if scoutSent[id] {
								continue
							}
							order := Command{Op: "assault", IDs: []int{id}, X: firstApproach.x, Y: firstApproach.y}
							if retreat > 0 {
								order.Op, order.X, order.Y = "move", rally.x, rally.y
							}
							if err := g.Command(2, order); err != nil {
								t.Fatal(err)
							}
							scoutSent[id] = true
						}
					}
					g.Step()
					if defSeen == 0 {
						for _, e := range g.View(1).Entities {
							if e.Owner == 2 && e.Kind == "scout" {
								defSeen = g.tick
								break
							}
						}
					}
				}
				if !towerSet || hazard == 0 || switchControl && retreat == 0 {
					t.Fatalf("no demonstrated counter: map=%s seat=%d firstVisible=%d towerBuilt=%t towerAlive=%d scouts=%d hazard=%d retreat=%d hq=%v", m, seat, defSeen, towerSet, countKind(g, 1, "tower"), countKind(g, 2, "scout"), hazard, retreat, g.alive(g.byPlayer[1].hq))
				}
				hp := 0
				if e := g.alive(g.byPlayer[1].hq); e != nil {
					hp = e.HP
				}
				owner := 0
				for _, s := range g.View(2).Stations {
					if s.Owner == 2 {
						owner++
					}
				}
				i := strconv.Itoa
				out.Write([]string{m, fmt.Sprint(g.seed), strconv.FormatBool(switchControl), i(hazard), i(retreat),
					i(countKind(g, 2, "scout")), i(countKind(g, 1, "worker")), i(hp), i(g.byPlayer[2].score), i(owner)})
			}
		}
	}
	out.Flush()
	if out.Error() != nil {
		t.Fatal(out.Error())
	}
}

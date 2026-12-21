package sim

import (
	"encoding/csv"
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
	"testing"
)

// Economic opening stress test, not a match. Both scripts receive only the same
// private View that the server would serialize. Orders go through Command.
// The 3-scout raid and the opening's cap are deliberately fixed, not optimised
// after seeing the enemy's roster or their production queue.
func TestOpeningRaid(t *testing.T) {
	dst := os.Getenv("SIM_RAID_CSV")
	if dst == "" {
		t.Skip("set SIM_RAID_CSV to audit scripted opening defence")
	}
	f, err := os.Create(dst)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	w := csv.NewWriter(f)
	cols := []string{"map", "seat", "faction", "opening", "raid", "first_defence_sec", "first_scout_contact_sec", "losses", "surviving_attackers", "mined_60", "mined_180", "mined_300", "workers_60", "workers_180", "workers_300", "ore_300", "hq_lost_sec", "reserve_seen_sec"}
	if err = w.Write(cols); err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, m := range RadialMaps() {
		for seat := range starts {
			for _, fac := range Catalog().Factions {
				for _, opening := range []string{"expand", "guard", "tower"} {
					for _, raid := range []bool{false, true} {
						cfg := Config{Players: []Player{{ID: 1, Faction: fac.ID}, {ID: 2, Faction: fac.ID}}, Seed: int64(810000 + seat), Map: m.ID, Minutes: 15}
						game := New(cfg)
						get := func(s State, id int, kind string) []Entity {
							var out []Entity
							for _, e := range s.Entities {
								if e.Owner == id && e.Kind == kind {
									out = append(out, e)
								}
							}
							return out
						}
						ids := func(es []Entity) []int {
							result := make([]int, len(es))
							for i, e := range es {
								result[i] = e.ID
							}
							return result
						}
						train := func(id int, e Entity, kind string) bool {
							return game.Command(id, Command{Op: "train", IDs: []int{e.ID}, Kind: kind}) == nil
						}
						enemyBase := get(game.View(2), 2, "hq")[0]
						if !train(2, enemyBase, "scout") || !train(2, enemyBase, "scout") {
							t.Fatal("attacker setup")
						}
						// In a two-player room the opponent spawns opposite home. March to
						// the approach corridor; target a worker only when actually visible.
						home := vec{enemyBase.X, enemyBase.Y}
						target := vec{65 - home.x, 65 - home.y}.add(home.sub(vec{32.5, 32.5}).unit().scale(3))
						firstDefence, firstContact, hqLost := -1, -1, -1
						reserveSeen := -1
						var mined, workers [3]int
						madeDefence, stationed := false, false
						var fighting int
						for sec := 0; sec <= 300; sec++ {
							a := game.View(1)
							for _, evt := range a.Events {
								if reserveSeen < 0 && evt.Kind == "reserve" {
									reserveSeen = sec
								}
							}
							ownHQ := get(a, 1, "hq")
							if len(ownHQ) == 0 && hqLost < 0 {
								hqLost = sec
							}
							worker := get(a, 1, "worker")
							for i, point := range []int{60, 180, 300} {
								if sec != point {
									continue
								}
								workers[i] = len(worker)
								for _, r := range a.Scores {
									if r.ID == 1 {
										mined[i] = r.Mined
									}
								}
							}
							if sec == 300 {
								break
							}
							if sec < 120 && hqLost < 0 {
								// Greed: all four new workers paid up front before the yard.
								// Guard or tower: protect the mining line before filling to seven.
								if sec == 0 && opening == "expand" {
									for i := 0; i < 4; i++ {
										if !train(1, ownHQ[0], "worker") {
											t.Fatal("worker setup")
										}
									}
								}
								h := vec{ownHQ[0].X, ownHQ[0].Y}
								to := vec{32.5, 32.5}.sub(h).unit()
								// The near mineral line has a lateral offset. Use only visible veins.
								ores := get(a, 0, "ore")
								sort.SliceStable(ores, func(i, j int) bool {
									return distance(h, vec{ores[i].X, ores[i].Y}) < distance(h, vec{ores[j].X, ores[j].Y})
								})
								if len(ores) > 0 {
									to = vec{ores[0].X, ores[0].Y}.sub(h).unit()
								}
								side := vec{-to.y, to.x}
								site := "yard"
								if opening == "tower" {
									site = "tower"
								}
								if !madeDefence && len(worker) > 0 && a.Ore >= baseSpecs[site].Cost {
									for _, d := range []float64{2.1, -2.1, 3.2, -3.2, 4.2, -4.2} {
										q := h.add(to.scale(2.4)).add(side.scale(d))
										if game.Command(1, Command{Op: "build", IDs: ids(worker[:min(2, len(worker))]), Kind: site, X: q.x, Y: q.y}) == nil {
											madeDefence = true
											break
										}
									}
								}
								yard := get(a, 1, "yard")
								tower := get(a, 1, "tower")
								guard := get(a, 1, "guard")
								if len(yard) > 0 && len(guard) == 0 && len(yard[0].Queue) == 0 && yard[0].Build == 1 && a.Ore >= baseSpecs["guard"].Cost {
									train(1, yard[0], "guard")
								}
								if len(guard) > 0 && !stationed {
									q := h.add(to.scale(3.2))
									if err := game.Command(1, Command{Op: "assault", IDs: ids(guard), X: q.x, Y: q.y}); err != nil {
										t.Fatal(err)
									}
									stationed = true
								}
								if firstDefence < 0 && (len(guard) > 0 || len(tower) > 0 && tower[0].Build == 1) {
									firstDefence = sec
								}
								if firstDefence >= 0 && len(worker)+len(ownHQ[0].Queue) < 7 && a.Ore >= 40 {
									train(1, ownHQ[0], "worker")
								}
								if raid && sec >= 17 {
									b := game.View(2)
									scouts := get(b, 2, "scout")
									if sec == 17 && len(scouts) != 3 {
										t.Fatal("scout reinforcement missing")
									}
									if sec == 17 {
										if err := game.Command(2, Command{Op: "move", IDs: ids(scouts), X: target.x, Y: target.y}); err != nil {
											t.Fatal(err)
										}
									}
									if len(scouts) > 0 {
										best, d := 0, math.Inf(1)
										for _, a := range get(b, 1, "worker") {
											q := vec{a.X, a.Y}
											v := 0.
											for _, sc := range scouts {
												v += distance(q, vec{sc.X, sc.Y})
											}
											if a.ID == fighting {
												v -= 20
											}
											if v < d {
												d = v
												best = a.ID
											}
										}
										if best != 0 && best != fighting {
											if firstContact < 0 {
												firstContact = sec
											}
											if err := game.Command(2, Command{Op: "attack", IDs: ids(scouts), Target: best}); err != nil {
												t.Fatal(err)
											}
											fighting = best
										}
									}
								}
							}
							steps(game, Hz)
						}
						a, b := game.View(1), game.View(2)
						s := strconv.Itoa
						row := []string{m.ID, s(seat), fac.ID, opening, fmt.Sprint(raid), s(firstDefence), s(firstContact), s(b.Scores[1].Kills), s(len(get(b, 2, "scout"))), s(mined[0]), s(mined[1]), s(mined[2]), s(workers[0]), s(workers[1]), s(workers[2]), s(a.Ore), s(hqLost)}
						if err = w.Write(append(row, s(reserveSeen))); err != nil {
							t.Fatal(err)
						}
						count++
					}
				}
			}
		}
	}
	w.Flush()
	if err = w.Error(); err != nil {
		t.Fatal(err)
	}
	t.Logf("%d scripted 5-minute openings (not completed games)", count)
}

// Command economy measures marginal payback using only the public game API.
// Each line is a separate opening against the same idle opponent, never a
// full match. The extra worker and depot costs are paid in the ordinary way.
package main

import (
	"contour/sim"
	"encoding/csv"
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
)

const horizon = 150

type trace [horizon + 1]int

func units(v sim.State, kind string, owner int) []sim.Entity {
	var found []sim.Entity
	for _, e := range v.Entities {
		if e.Kind == kind && e.Owner == owner {
			found = append(found, e)
		}
	}
	return found
}
func ids(es []sim.Entity) []int {
	var out []int
	for _, e := range es {
		out = append(out, e.ID)
	}
	return out
}
func issue(g *sim.Game, c sim.Command) {
	if err := g.Command(1, c); err != nil {
		panic(err)
	}
}
func dist(a, b sim.Entity) float64 { return math.Hypot(a.X-b.X, a.Y-b.Y) }

// Find a legal drop-off, facing the headquarters, close to the visible
// second deposit. Candidate selection and validation never use a global map.
func depot(g *sim.Game, worker, ore, hq sim.Entity) float64 {
	var candidates []sim.Entity
	for dx := -3; dx <= 3; dx++ {
		for dy := -3; dy <= 3; dy++ {
			q := sim.Entity{X: math.Floor(ore.X) + float64(dx) + .5, Y: math.Floor(ore.Y) + float64(dy) + .5}
			d := dist(q, ore)
			if d >= 1.8 && d <= 3.35 && dist(hq, q) < dist(hq, ore) {
				candidates = append(candidates, q)
			}
		}
	}
	cost := func(e sim.Entity) float64 { return math.Abs(dist(e, ore)-2.5) + .1*dist(e, hq) }
	sort.SliceStable(candidates, func(i, j int) bool { return cost(candidates[i]) < cost(candidates[j]) })
	for _, q := range candidates {
		c := sim.Command{Op: "build", IDs: []int{worker.ID}, Kind: "depot", X: q.X, Y: q.Y}
		if g.Command(1, c) == nil {
			return dist(q, ore)
		}
	}
	panic("No legal depot location on the visible approach")
}
func run(cfg sim.Config, workers int, plan string) (trace, float64, int) {
	g := sim.New(cfg)
	view := g.View(1)
	ores := units(view, "ore", 0)
	hq := units(view, "hq", 1)[0]
	ws := units(view, "worker", 1)
	if len(ores) < 2 || len(ws) != 3 {
		panic("unexpected opening")
	}
	sort.Slice(ores, func(i, j int) bool { return dist(ores[i], hq) < dist(ores[j], hq) })
	for n := 3; n < workers; n++ {
		issue(g, sim.Command{Op: "train", IDs: []int{hq.ID}, Kind: "worker"})
	}
	var site float64
	returned := 0
	if plan == "far" || plan == "far_depot" {
		issue(g, sim.Command{Op: "mine", IDs: ids(ws), Target: ores[1].ID})
		if plan == "far_depot" {
			site = depot(g, ws[2], ores[1], hq)
		}
	}
	var path trace
	path[0] = g.View(1).Ore
	for sec := 1; sec <= horizon; sec++ {
		for i := 0; i < sim.Hz; i++ {
			g.Step()
		}
		view = g.View(1)
		if view.Over || len(view.Scores) != 2 {
			panic("unexpected game state")
		}
		if plan == "far_depot" && returned == 0 {
			buildings := units(view, "depot", 1)
			if len(buildings) != 1 {
				panic("depot disappeared")
			}
			if buildings[0].Build == 1 {
				issue(g, sim.Command{Op: "mine", IDs: []int{ws[2].ID}, Target: ores[1].ID})
				returned = sec
			}
		}
		if plan == "six_one" && sec == 26 {
			w := units(view, "worker", 1)
			if len(w) != 6 {
				panic("third queued worker not ready")
			}
			issue(g, sim.Command{Op: "mine", IDs: ids(w), Target: ores[0].ID})
		}
		path[sec] = view.Ore
		if sec <= 120 && (view.Ore >= 1200 || view.Ore != path[0]+view.Scores[0].Mined) {
			panic(fmt.Sprintf("unexpected income or storage limit: %s %d %d %d %d", plan, sec, view.Ore, path[0], view.Scores[0].Mined))
		}
	}
	return path, site, returned
}

func main() {
	output := csv.NewWriter(os.Stdout)
	defer output.Flush()
	header := []string{"map", "seat", "faction", "plan", "workers", "compare", "spend", "payback_15s", "site_distance", "depot_ready_s"}
	for _, t := range []int{0, 30, 60, 90, 120, 150} {
		header = append(header, fmt.Sprintf("ore_%d", t))
	}
	if err := output.Write(header); err != nil {
		panic(err)
	}
	itoa := strconv.Itoa
	for _, board := range sim.RadialMaps() {
		for slot := 0; slot < 8; slot++ {
			for _, f := range sim.Catalog().Factions {
				cfg := sim.Config{Map: board.ID, Mode: "ffa", Minutes: 10, Seed: int64(slot), Players: []sim.Player{
					{ID: 1, Name: "А", Faction: f.ID}, {ID: 2, Name: "Б", Faction: f.ID}}}
				paths := map[string]trace{}
				for _, p := range []struct {
					name     string
					n        int
					previous string
				}{
					{"three", 3, ""}, {"four", 4, "three"}, {"five", 5, "four"}, {"six", 6, "five"},
					{"seven", 7, "six"}, {"six_one", 6, "six"}, {"far", 3, ""}, {"far_depot", 3, "far"},
				} {
					path, site, ready := run(cfg, p.n, p.name)
					paths[p.name] = path
					fee := paths["three"][0] - path[0]
					payoff := "NA"
					if p.previous != "" && paths[p.previous][0] > path[0] {
						payoff = "not_observed"
						streak := 0
						for t := 1; t <= horizon; t++ {
							if path[t] >= paths[p.previous][t] {
								streak++
							} else {
								streak = 0
							}
							if streak == 15 {
								payoff = itoa(t - 14)
								break
							}
						}
					}
					row := []string{board.ID, itoa(slot), f.ID, p.name, itoa(p.n), p.previous, itoa(fee), payoff, fmt.Sprintf("%.2f", site), itoa(ready)}
					for _, t := range []int{0, 30, 60, 90, 120, 150} {
						row = append(row, itoa(path[t]))
					}
					if err := output.Write(row); err != nil {
						panic(err)
					}
				}
			}
		}
	}
	output.Flush()
	if err := output.Error(); err != nil {
		panic(err)
	}
}

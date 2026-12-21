// Standalone controller. Only public config, catalogue, same client view,
// Game.Command and Game.Step; no writes to Game, private world or opponent.
// Not a bot-vs-bot win rate and not a complete match.
package main

import (
	"contour/sim"
	"crypto/sha256"
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"slices"
	"sort"
	"strconv"
)

type point struct{ x, y float64 }

func pt(e sim.Entity) point          { return point{e.X, e.Y} }
func (v point) add(b point) point    { return point{v.x + b.x, v.y + b.y} }
func (v point) sub(b point) point    { return point{v.x - b.x, v.y - b.y} }
func (v point) mul(k float64) point  { return point{v.x * k, v.y * k} }
func (v point) dist(p point) float64 { return math.Hypot(v.x-p.x, v.y-p.y) }
func (v point) unit() point          { return v.mul(1 / math.Hypot(v.x, v.y)) }
func pick(v sim.State, id int, kinds ...string) []sim.Entity {
	var out []sim.Entity
	for _, e := range v.Entities {
		if e.Owner == id && slices.Contains(kinds, e.Kind) {
			out = append(out, e)
		}
	}
	return out
}
func ids(es []sim.Entity) []int {
	v := make([]int, len(es))
	for i, e := range es {
		v[i] = e.ID
	}
	return v
}
func order(g *sim.Game, id int, c sim.Command) {
	if err := g.Command(id, c); err != nil {
		panic(fmt.Sprintf("p%d %s: %v", id, c.Op, err))
	}
}
func march(g *sim.Game, id int, es []sim.Entity, dst point) {
	if len(es) > 0 {
		order(g, id, sim.Command{Op: "assault", IDs: ids(es), X: dst.x, Y: dst.y})
	}
}
func home(v sim.State, id int) point { return pt(pick(v, id, "hq")[0]) }
func nearest(v sim.State, h point) point {
	var goal point
	best := 1e9
	for _, obj := range v.Stations {
		q := point{obj.X, obj.Y}
		if d := q.dist(h); d < best {
			best = d
			goal = q
		}
	}
	return goal
}
func yard(g *sim.Game, id int) {
	v := g.View(id)
	h := home(v, id)
	a := point{float64(v.W) / 2, float64(v.H) / 2}.sub(h).unit()
	b := point{-a.y, a.x}
	ws := pick(v, id, "worker")
	for _, r := range []float64{0, -1.2, 1.2, -2.2, 2.2} {
		for _, d := range []float64{3.3, -3.3, 4.2, -4.2, 4.9, -4.9} {
			q := h.add(a.mul(r)).add(b.mul(d))
			if g.Command(id, sim.Command{Op: "build", Kind: "yard", IDs: ids(ws[:2]), X: q.x, Y: q.y}) == nil {
				return
			}
		}
	}
	panic("could not prepare yard")
}
func schedule(g *sim.Game, id int, pending []string) []string {
	if len(pending) == 0 {
		return pending
	}
	v := g.View(id)
	y := pick(v, id, "yard")
	if len(y) != 1 || y[0].Build < 1 || len(y[0].Queue) > 0 || v.Ore < sim.Catalog().Kinds[pending[0]].Cost {
		return pending
	}
	order(g, id, sim.Command{Op: "train", Kind: pending[0], IDs: []int{y[0].ID}})
	return pending[1:]
}

func duel(m sim.Option, faction string, seat int, force, response, siege string) []string {
	// Both sides receive only standard starting funds. No worker production,
	// free defences, bonus ore or force injection. No drones are granted at the start.
	seed := int64(930200 + seat)
	g := sim.New(sim.Config{Minutes: 10, Seed: seed, Mode: "ffa", Map: m.ID, Players: []sim.Player{{ID: 1, Team: 1, Faction: faction}, {ID: 2, Team: 2, Faction: faction}}})
	plans := map[string][]string{"mixed": {"guard", "guard", "heavy"}, "range": {"guard", "guard", "guard", "guard"}, "pair": {"heavy", "heavy"}}
	a, b := plans[force], plans[siege]
	yard(g, 1)
	yard(g, 2)
	for i := 0; i < 120*sim.Hz; i++ {
		if i%sim.Hz == 0 {
			a = schedule(g, 1, a)
			b = schedule(g, 2, b)
		}
		g.Step()
	}
	left, right := g.View(1), g.View(2)
	x, y := pick(left, 1, "heavy", "guard"), pick(right, 2, "heavy", "guard")
	if len(x) != len(plans[force]) || len(y) != len(plans[siege]) {
		panic(fmt.Sprintf("incomplete setup %s %s %d, %v vs %v, remaining ore %d %d", m.ID, faction, seat, ids(x), ids(y), left.Ore, right.Ore))
	}
	// Compare equal setups before the only change: the home defence policy.
	pre, _ := json.Marshal([]sim.State{left, right})
	h, invader := home(left, 1), home(right, 2)
	post := nearest(left, h)
	flank := x
	if response == "reserve" {
		// One guard stays on the home perimeter. Everyone else goes to the same station.
		q := h.add(point{float64(left.W) / 2, float64(left.H) / 2}.sub(h).unit().mul(3.3))
		march(g, 1, x[:1], q)
		flank = x[1:]
	}
	march(g, 1, flank, post)
	for i := 0; i < 20*sim.Hz; i++ {
		g.Step()
	}
	before := g.View(1)
	stationCount := 0
	for _, e := range pick(before, 1, "heavy", "guard") {
		if pt(e).dist(post) < 2.85 {
			stationCount++
		}
	}
	// In a duel opposite start is public; no opposing view used here.
	opposite := point{float64(right.W) - invader.x, float64(right.H) - invader.y}
	march(g, 2, y, opposite)
	sight, alarm, firstAttack, react, damage, hqLost, neutralized := -1, -1, -1, -1, -1, -1, -1
	minHP := pick(before, 1, "hq")[0].HP
	responders := 0
	arrived := map[int]bool{}
	for tick := 0; tick <= 120*sim.Hz; tick++ {
		// Once per simulated second. As with real clients, the orders use only a
		// current own View and a target in that View. No new attack production.
		if tick%sim.Hz == 0 {
			v := g.View(1)
			hh := pick(v, 1, "hq")
			if len(hh) == 0 {
				hqLost = tick
				minHP = 0
				break
			}
			if hh[0].HP < minHP {
				minHP = hh[0].HP
				if damage < 0 {
					damage = tick
				}
			}
			for _, evt := range v.Events {
				if evt.Kind == "alarm" && alarm < 0 {
					alarm = evt.Tick - 140*sim.Hz
				}
				if evt.Kind == "attack" && firstAttack < 0 {
					firstAttack = evt.Tick - 140*sim.Hz
				}
			}
			threats := pick(v, 2, "heavy", "guard")
			threats = slices.DeleteFunc(threats, func(e sim.Entity) bool { return h.dist(pt(e)) > 10 })
			sort.SliceStable(threats, func(i, j int) bool { return h.dist(pt(threats[i])) < h.dist(pt(threats[j])) })
			if len(threats) > 0 && sight < 0 {
				sight = tick
			}
			active := response != "away" && (response != "alarm" || alarm >= 0) && (response != "attack" || alarm >= 0 || firstAttack >= 0)
			if active && len(threats) > 0 {
				ours := pick(v, 1, "heavy", "guard")
				if len(ours) > 0 {
					if react < 0 {
						react = tick
						responders = len(ours)
					}
					target := threats[0]
					var changed []int
					for _, e := range ours {
						if e.Target != target.ID {
							changed = append(changed, e.ID)
						}
					}
					if len(changed) > 0 {
						order(g, 1, sim.Command{Op: "attack", IDs: changed, Target: target.ID})
					}
				}
			}
			// Defender logic has ended. Attackers take no follow-up order. The
			// telemetry controller may stop once no reinforcement exists.
			observed := g.View(2)
			for _, unit := range pick(observed, 2, "heavy", "guard") {
				if pt(unit).dist(opposite) < 10 {
					arrived[unit.ID] = true
				}
			}
			if len(pick(observed, 2, "heavy", "guard")) == 0 {
				neutralized = tick
				break
			}
			if v.Over {
				break
			}
		}
		if tick < 120*sim.Hz {
			g.Step()
		}
	}
	v := g.View(1)
	z := g.View(2)
	if len(pick(v, 1, "hq")) == 0 {
		minHP = 0
		if hqLost < 0 {
			hqLost = v.Tick - 140*sim.Hz
		}
	}
	vals := []string{m.ID, faction, strconv.Itoa(seat), force, response, siege, fmt.Sprintf("%x", sha256.Sum256(pre))}
	extra := []int{stationCount, sight, firstAttack, alarm, damage, react, responders, minHP, hqLost, neutralized, len(pick(v, 1, "guard", "heavy")), len(pick(z, 2, "guard", "heavy")), len(pick(v, 1, "worker")), v.Tick, len(arrived)}
	for _, k := range extra {
		vals = append(vals, strconv.Itoa(k))
	}
	return vals
}
func main() {
	path := flag.String("o", "", "new .csv path")
	full := flag.Bool("full", false, "all seats, factions and troop plans")
	flag.Parse()
	f, err := os.OpenFile(*path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	w := csv.NewWriter(f)
	w.Write([]string{"map", "faction", "seat", "forces", "response", "siege", "setup_sha", "stationed", "sight", "attack", "alarm", "damage", "react", "responders", "min_hp", "lost", "repelled", "remaining_defenders", "remaining_invaders", "workers", "end_tick", "arrived_near_hq"})
	count := 0
	for _, m := range sim.RadialMaps() {
		for i, fac := range sim.Catalog().Factions {
			if i > 0 && !*full {
				continue
			}
			for seat := 0; seat < 8; seat++ {
				for _, force := range []string{"mixed", "range"} {
					if force == "range" && !*full {
						continue
					}
					for _, siege := range []string{"pair", "mixed"} {
						if siege == "mixed" && !*full {
							continue
						}
						setup := ""
						for _, response := range []string{"away", "alarm", "attack", "sight", "reserve"} {
							r := duel(m, fac.ID, seat, force, response, siege)
							if setup != "" && r[6] != setup {
								panic("unmatched preparation")
							}
							setup = r[6]
							w.Write(r)
							count++
						}
						w.Flush()
						if w.Error() != nil {
							panic(w.Error())
						}
					}
				}
			}
		}
	}
	fmt.Println("exact setup comparison scenarios:", count)
}

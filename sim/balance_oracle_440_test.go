package sim

import (
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
	"testing"
)

// Controlled combat only: ready bodies are placed on the same legal authored
// Dams field; normal command, contact, path, combat, support, fog and Step.
type benchOrder440 struct {
	kind      string
	cost, pop int
}
type benchBody440 struct {
	e      *actor
	weight float64
}

func benchOrders440(g *Game, owner int, phase, budgetKind string, budget int) ([]benchOrder440, int, int) {
	p := g.byPlayer[owner]
	pattern := []string{"guard", "scout", "scout", "guard"}
	if p.Faction == BastionFaction {
		pattern = []string{bastionPair, "scout", "scout", bastionPair}
	}
	if phase == "mixed" {
		switch p.Faction {
		case "forge":
			pattern = []string{"heavy", "guard", "suppressor", "scout", "bulwark", "repairer", "guard", "scout"}
		case "drift":
			pattern = []string{"heavy", "guard", "rocket", "scout", "interceptor", "guide", "guard", "scout"}
		case "prism":
			pattern = []string{"heavy", "guard", "star", "scout", "pulse", "observer", "guard", "scout"}
		case BastionFaction:
			pattern = []string{"heavy", bastionPair, "borer", "scout", bastionPair, "nurse", "scout", "scout"}
		}
	}
	var res []benchOrder440
	money, pop := 0, 0
	add := func(kind string) bool {
		s := g.spec(p, kind)
		if budgetKind == "salt" && money+s.Cost > budget || budgetKind == "pop" && pop+s.Pop > budget {
			return false
		}
		res = append(res, benchOrder440{kind, s.Cost, s.Pop})
		money += s.Cost
		pop += s.Pop
		return true
	}
	for n := 0; n < 50; n++ {
		if !add(pattern[n%len(pattern)]) {
			break
		}
	}
	for add("scout") {
	}
	// Front bodies before support. Same priority table on both sides.
	rank := func(k string) int {
		switch k {
		case "heavy", "bulwark":
			return 0
		case "scout", "interceptor", "borer":
			return 1
		case "guard", bastionPair, "pulse":
			return 2
		case "suppressor", "rocket", "star":
			return 3
		default:
			return 4
		}
	}
	sort.SliceStable(res, func(i, j int) bool { return rank(res[i].kind) < rank(res[j].kind) })
	return res, money, pop
}
func benchPlace440(t *testing.T, g *Game, owner int, center vec, order []benchOrder440, budget string) []benchBody440 {
	var out []benchBody440
	n := 0
	sign := 1.
	if owner == 2 {
		sign = -1
	}
	for i, o := range order {
		// Seven lanes, front row first. Pair mates use a neighbouring spot
		// on the same row, never on someone else's hull.
		size := o.cost
		if budget == "pop" {
			size = o.pop
		}
		if o.kind == bastionPair && n%7 == 6 {
			n++
		}
		at := func(idx int) vec { return center.add(vec{-sign * float64(idx/7) * 1.12, (float64(idx%7) - 3) * 1.16}) }
		add := func(k string, w float64) *actor {
			pos := at(n)
			n++
			if !g.clearAt(pos, g.spec(g.byPlayer[owner], k).Radius, 0, true) {
				t.Fatalf("placement %d/%d %s %v", owner, i, k, pos)
			}
			e := g.createAt(owner, k, pos, true)
			out = append(out, benchBody440{e, w})
			return e
		}
		if o.kind == bastionPair {
			a := add("guard", float64(size)*2/3)
			b := add(bastionShield, float64(size)/3)
			a.partner, b.partner = b.ID, a.ID
		} else {
			add(o.kind, float64(size))
		}
	}
	return out
}
func benchRemaining440(g *Game, army []benchBody440) (int, int, float64, float64) {
	alive, armed := 0, 0
	value, armedValue := 0., 0.
	for _, o := range army {
		if o.e.HP <= 0 {
			continue
		}
		alive++
		total := o.e.spec.HP + o.e.spec.Shield
		frac := float64(o.e.HP+o.e.Shield) / float64(total)
		value += frac * o.weight
		if o.e.spec.Damage > 0 {
			armed++
			armedValue += frac * o.weight
		}
	}
	return alive, armed, value, armedValue
}
func TestBalance440ArmyOracle(t *testing.T) {
	if os.Getenv("SALTWARS_BALANCE_440") != "1" {
		t.Skip("diagnostic, not a release gate")
	}
	races := []string{"forge", "drift", "prism", BastionFaction}
	for _, phase := range []string{"early", "mixed"} {
		for _, budgetKind := range []string{"salt", "pop"} {
			budget := 600
			if phase == "mixed" {
				budget = 1050
			}
			if budgetKind == "pop" {
				budget = 14
				if phase == "mixed" {
					budget = 24
				}
			}
			for _, f := range races {
				for _, r := range races {
					if f == r {
						continue
					}
					g, q := assault440Scene(t, f, r, true)
					oa, costA, popA := benchOrders440(g, 1, phase, budgetKind, budget)
					ob, costB, popB := benchOrders440(g, 2, phase, budgetKind, budget)
					a := benchPlace440(t, g, 1, q.add(vec{-7.5, 0}), oa, budgetKind)
					b := benchPlace440(t, g, 2, q.add(vec{7.5, 0}), ob, budgetKind)
					ids := func(bb []benchBody440) []*actor {
						p := []*actor{}
						for _, v := range bb {
							p = append(p, v.e)
						}
						return p
					}
					g.fillBuckets()
					g.reveal()
					assault440Command(t, g, 1, ids(a), "assault", q.add(vec{7.5, 0}), 0, false)
					assault440Command(t, g, 2, ids(b), "assault", q.add(vec{-7.5, 0}), 0, false)
					n := 0
					aa, ab := 0, 0
					for n = 1; n <= 500; n++ {
						g.Step()
						_, aa, _, _ = benchRemaining440(g, a)
						_, ab, _, _ = benchRemaining440(g, b)
						if aa == 0 || ab == 0 {
							break
						}
					}
					la, aa, va, wa := benchRemaining440(g, a)
					lb, ab, vb, wb := benchRemaining440(g, b)
					winner := "draw"
					if aa == 0 && ab > 0 {
						winner = r
					} else if ab == 0 && aa > 0 {
						winner = f
					}
					compose := func(os []benchOrder440) string {
						m := map[string]int{}
						keys := []string{}
						for _, o := range os {
							if m[o.kind] == 0 {
								keys = append(keys, o.kind)
							}
							m[o.kind]++
						}
						sort.Strings(keys)
						p := []string{}
						for _, k := range keys {
							p = append(p, fmt.Sprintf("%s:%d", k, m[k]))
						}
						return strings.Join(p, ",")
					}
					t.Logf("ARMY,%s,%s,%d,%s,%s,%d,%d,%d,%d,%d,%s,%d,%d,%d,%d,%.2f,%.2f,%.2f,%.2f,%s,%s", phase, budgetKind, budget, f, r, costA, costB, popA, popB, min(n, 500), winner, la, lb, aa, ab, va, vb, wa, wb, compose(oa), compose(ob))
				}
			}
		}
	}
}

// Same initial economy without paid actions; no synthetic stocks or workers.
func TestBalance440OpeningOracle(t *testing.T) {
	if os.Getenv("SALTWARS_BALANCE_440") != "1" {
		t.Skip("diagnostic")
	}
	for _, f := range []string{"forge", "drift", "prism", BastionFaction} {
		for _, seed := range []int64{0, 7, 17} {
			g := New(Config{Seed: seed, Map: "dams", Mode: "teams", Objective: "elimination", Expanded: true, Players: []Player{{ID: 1, Team: 1, Faction: f}, {ID: 2, Team: 2, Faction: "forge"}}})
			p := g.byPlayer[1]
			before := p.mined
			m60 := 0
			for j := 1; j <= 1200; j++ {
				g.Step()
				if j == 600 {
					m60 = p.mined - before
				}
			}
			t.Logf("OPENING,%s,%d,%d,%d", f, seed, m60, p.mined-before)
		}
	}
}

// Same scripted, ordinary build/produce sequence from real 180 starting salt
// and initial miners. No grant of ready bodies, forced stock, timer advance,
// or artificial map edits. Deliberately not an optimized build order.
func TestBalance440PaidChainsOracle(t *testing.T) {
	if os.Getenv("SALTWARS_BALANCE_440") != "1" {
		t.Skip("diagnostic")
	}
	for _, f := range []string{"forge", "drift", "prism", BastionFaction} {
		t.Run(f, func(t *testing.T) {
			g := New(Config{Seed: 17, Map: "dams", Mode: "teams", Objective: "elimination", Expanded: true, Players: []Player{{ID: 1, Team: 1, Faction: f}, {ID: 2, Team: 2, Faction: "forge"}}})
			p := g.byPlayer[1]
			hq := g.alive(p.hq)
			producer := hq
			var worker *actor
			selectWorker := func() *actor {
				for _, a := range g.actors {
					if a.Owner == 1 && a.HP > 0 && a.Kind == "worker" && a.cargo == 0 && a.ord.kind != "build" && a.ord.kind != "build-plan" {
						return a
					}
				}
				return nil
			}
			wait := func(label string, fn func() bool) {
				t.Helper()
				if !fieldAdvance(g, 3500, fn) {
					t.Fatalf("%s %s tick=%d ore=%d", f, label, g.tick, p.ore)
				}
			}
			get := func(kind string) *actor {
				return bastionOwn(g, 1, kind)
			}
			train := func(kind string) {
				s := g.spec(p, kind)
				before := p.made
				src := producer
				if kind == "worker" {
					src = hq
				}
				// Wait for the actual resources and (Ostov only) an available larva.
				wait("train "+kind, func() bool {
					return p.ore >= s.Cost && (!g.broodRace(p) || g.freeBroodCount(hq) > 0) && g.canTrain(p, src.Kind, kind)
				})
				fieldCmd(t, g, 1, Command{Op: "train", IDs: []int{src.ID}, Kind: kind})
				t.Logf("CHAIN,%s,order,%s,%d,%d,%d,%d", f, kind, g.tick, s.Cost, p.ore, p.mined)
				n := 1
				if kind == bastionPair || kind == spiderPair {
					n = 2
				}
				wait("ready "+kind, func() bool { return p.made >= before+n })
				t.Logf("CHAIN,%s,ready,%s,%d,%d,%d,%d", f, kind, g.tick, s.Cost, p.ore, p.mined)
			}
			build := func(kind string) *actor {
				s := g.spec(p, kind)
				wait("builder and resources "+kind, func() bool { worker = selectWorker(); return worker != nil && p.ore >= s.Cost })
				// Prefer near HQ and select legal, visible public placement. Trying
				// through actual order admission rejects occupied/unpathable cells.
				var q vec
				var found bool
				for d := 3; d <= 8 && !found; d++ {
					for j := 0; j < 16 && !found; j++ {
						angle := 2 * math.Pi * float64(j) / 16
						q = g.world.center(g.world.cell(p.home.add(vec{math.Cos(angle) * float64(d), math.Sin(angle) * float64(d)})))
						r := siteFootprintRadius(kind, s.Radius)
						if !g.siteInSight(p, q, r) || !g.clearAt(q, r, 0, true) || g.staticFootprintConflict(p, q, r, false, 0) || g.ownPlanConflict(1, 0, q, r) {
							continue
						}
						if g.Command(1, fieldBuild(kind, q, false, worker.ID)) == nil {
							found = true
						}
					}
				}
				if !found {
					t.Fatal("no paid build placement", f, kind)
				}
				t.Logf("CHAIN,%s,build,%s,%d,%d,%d,%d", f, kind, g.tick, s.Cost, p.ore, p.mined)
				wait("building ready "+kind, func() bool { a := findOwnedSite(g, 1, kind, q); return a != nil && a.Build >= 1 })
				t.Logf("CHAIN,%s,built,%s,%d,%d,%d,%d", f, kind, g.tick, s.Cost, p.ore, p.mined)
				if g.broodRace(p) {
					train("worker")
				}
				return get(kind)
			}
			y := build("yard")
			if !g.broodRace(p) {
				producer = y
			}
			train("scout")
			if !g.broodRace(p) {
				train("guard")
			} else {
				train("borer")
			}
			n := build("node")
			_ = n
			switch f {
			case "forge":
				train("bulwark")
			case "drift":
				train("interceptor")
			case "prism":
				train("pulse")
			case BastionFaction:
				train("nurse")
			}
			// One extra actual depot before more army orders.
			build("depot")
			if f == "forge" || f == BastionFaction {
				tech, _ := g.techFor(f)
				wait("research funds", func() bool { return p.ore >= tech.Cost })
				fieldCmd(t, g, 1, Command{Op: "tech", Kind: tech.ID, IDs: []int{y.ID}})
				t.Logf("CHAIN,%s,research,%s,%d,%d,%d,%d", f, tech.ID, g.tick, tech.Cost, p.ore, p.mined)
				wait("researched", func() bool { return p.research.complete })
				if f == "forge" {
					train("suppressor")
				} else {
					train(bastionPair)
				}
			} else if f == "drift" {
				train("guide")
			} else {
				train("star")
			}
			build("lab")
			train("heavy")
			if f == "drift" {
				train("rocket")
			}
			t.Logf("CHAIN_END,%s,%d,%d,%d,%d", f, g.tick, p.ore, p.mined, p.spent)
		})
	}
}

package sim

import (
	"fmt"
	"math"
	"testing"
)

// Build using a real miner, real salt, legal visible footprint and actual
// command; no synthetic building completion in the early rush.
func paid440Build(t *testing.T, g *Game, owner int, kind string) *actor {
	t.Helper()
	p := g.byPlayer[owner]
	if !fieldAdvance(g, 1600, func() bool { return p.ore >= g.spec(p, kind).Cost }) {
		t.Fatal("could not earn", p.Faction, kind)
	}
	var workers []*actor
	for _, w := range g.actors {
		if w.Owner == owner && w.Kind == "worker" && w.HP > 0 {
			workers = append(workers, w)
		}
	}
	for d := 3; d <= 8; d++ {
		for j := 0; j < 16; j++ {
			ang := 2 * math.Pi * float64(j) / 16
			q := g.world.center(g.world.cell(p.home.add(vec{math.Cos(ang) * float64(d), math.Sin(ang) * float64(d)})))
			r := siteFootprintRadius(kind, g.spec(p, kind).Radius)
			if !g.siteInSight(p, q, r) || !g.clearAt(q, r, 0, true) || g.staticFootprintConflict(p, q, r, false, 0) {
				continue
			}
			for _, w := range workers {
				if g.Command(owner, fieldBuild(kind, q, false, w.ID)) != nil {
					continue
				}
				if !fieldAdvance(g, 900, func() bool { e := findOwnedSite(g, owner, kind, q); return e != nil && e.Build >= 1 }) {
					t.Fatal("paid build did not finish", kind, owner)
				}
				return findOwnedSite(g, owner, kind, q)
			}
		}
	}
	t.Fatal("no legal paid site", kind, owner)
	return nil
}
func paid440Army(t *testing.T, g *Game, owner int, producer *actor, kinds []string) []*actor {
	t.Helper()
	p := g.byPlayer[owner]
	seen := map[int]bool{}
	for _, a := range g.actors {
		seen[a.ID] = true
	}
	before := p.made
	n := 0
	spent := p.spent
	expected := 0
	for _, k := range kinds {
		s := g.spec(p, k)
		expected += s.Cost
		if !fieldAdvance(g, 1800, func() bool {
			return p.ore >= s.Cost && len(producer.queue) < hardQueue && (!g.broodRace(p) || g.freeBroodCount(producer) > 0)
		}) {
			t.Fatal("could not earn army", owner, k, p.ore)
		}
		fieldCmd(t, g, owner, Command{Op: "train", IDs: []int{producer.ID}, Kind: k})
		n++
		if k == bastionPair || k == spiderPair {
			n++
		}
	}
	if !fieldAdvance(g, 1400, func() bool { return p.made >= before+n }) {
		t.Fatal("paid units did not release", owner, n, p.made-before)
	}
	if p.spent-spent != expected {
		t.Fatal("unexpected army spend", p.spent-spent, expected)
	}
	var a []*actor
	for _, u := range g.actors {
		if u.Owner == owner && !seen[u.ID] && u.HP > 0 && u.spec.Speed > 0 && u.Kind != "worker" {
			a = append(a, u)
		}
	}
	if len(a) != n {
		t.Fatal("paid bodies mismatch", len(a), n)
	}
	return a
}
func TestBalance440PaidEarlyRush(t *testing.T) {
	rs := []string{"forge", "drift", "prism", BastionFaction}
	for i, f := range rs {
		foe := rs[(i+1)%len(rs)]
		t.Run(f+"-"+foe, func(t *testing.T) {
			g := New(Config{Seed: 17, Map: "dams", Mode: "teams", Objective: "elimination", Expanded: true,
				Players: []Player{{ID: 1, Team: 1, Faction: f}, {ID: 2, Team: 2, Faction: foe}}})
			y1 := paid440Build(t, g, 1, "yard")
			y2 := paid440Build(t, g, 2, "yard")
			if f == BastionFaction {
				y1 = g.alive(g.byPlayer[1].hq)
			}
			if foe == BastionFaction {
				y2 = g.alive(g.byPlayer[2].hq)
			}
			a := paid440Army(t, g, 1, y1, []string{"scout", "scout", "scout"})
			defend := []string{"guard", "guard"}
			if foe == BastionFaction {
				defend = []string{"scout", "scout", "scout"}
			}
			b := paid440Army(t, g, 2, y2, defend)
			// Both start from their actual paid production exit. Send the rush
			// directly to the opponent's public starting pad, no hidden target IDs.
			enemyHome := g.byPlayer[2].home
			assault440Command(t, g, 1, a, "assault", enemyHome, 0, false)
			guardAt := enemyHome.add(g.world.middle().sub(enemyHome).unit().scale(4))
			if err := g.Command(2, Command{Op: "assault", IDs: []int{b[0].ID, b[1].ID}, X: guardAt.x, Y: guardAt.y}); err != nil {
				t.Fatal(err)
			}
			if len(b) > 2 {
				assault440Command(t, g, 2, b[2:], "assault", guardAt, 0, false)
			}
			begin := g.tick
			firstA, firstB := 0, 0
			hp0 := g.alive(g.byPlayer[2].hq).HP
			for j := 0; j < 1800; j++ {
				g.Step()
				for _, e := range a {
					if firstA == 0 && e.lastShot > begin {
						firstA = e.lastShot - begin
					}
				}
				for _, e := range b {
					if firstB == 0 && e.lastShot > begin {
						firstB = e.lastShot - begin
					}
				}
				if firstA > 0 && firstB > 0 && j > max(firstA, firstB)+300 {
					break
				}
			}
			alive := func(a []*actor) int {
				n := 0
				for _, e := range a {
					if e.HP > 0 {
						n++
					}
				}
				return n
			}
			h := g.alive(g.byPlayer[2].hq)
			hp := 0
			if h != nil {
				hp = h.HP
			}
			if firstA == 0 || firstB == 0 {
				t.Fatalf("no actual rush/response exchange: shooter %d/%d; attacker positions %v/%v goal %v, defenders %v/%v", firstA, firstB, pos(a[0]), pos(a[1]), enemyHome, pos(b[0]), pos(b[1]))
			}
			t.Logf("PAID_RUSH,%s,%s,ready=%d,firstAttack=%d,firstResponse=%d,remaining=%d/%d,enemyHQdamage=%d,armyCost=180/180", f, foe, begin, firstA, firstB, alive(a), alive(b), hp0-hp)
		})
	}
}

// A small late-game controlled arena: structures are explicitly ready
// fixtures, all army bodies and all research are actual paid commands.
// Passives are those from the existing game, not a mocked weapon formula.
func TestBalance440PaidLateExistingResearch(t *testing.T) {
	for _, pair := range [][2]string{{"forge", "drift"}, {"drift", "forge"}, {"prism", BastionFaction}, {BastionFaction, "prism"}} {
		t.Run(fmt.Sprintf("%s-%s", pair[0], pair[1]), func(t *testing.T) {
			g, q := assault440Scene(t, pair[0], pair[1], true)
			var armies [2][]*actor
			var paid [2]int
			for i, f := range pair {
				owner := i + 1
				p := g.byPlayer[owner]
				sgn := -1.
				if owner == 2 {
					sgn = 1
				}
				p.ore = 2500 // explicit equal paid army budget in controlled late fixture
				centre := q.add(vec{sgn * 10, 0})
				site := func(kind string, p0 vec) *actor {
					spec := g.spec(p, kind)
					r := siteFootprintRadius(kind, spec.Radius)
					for ring := 0; ring <= 3; ring++ {
						for j := 0; j < 12; j++ {
							ang := float64(j) * 2 * math.Pi / 12
							at := g.world.center(g.world.cell(p0.add(vec{math.Cos(ang) * float64(ring), math.Sin(ang) * float64(ring)})))
							if g.world.buildTerrainFits(at, r) && g.clearAt(at, r, 0, true) && !g.staticFootprintConflict(p, at, r, false, 0) {
								return g.createAt(owner, kind, at, true)
							}
						}
					}
					t.Fatal("invalid ready structure fixture", f, kind)
					return nil
				}
				yard := site("yard", centre)
				hq := site("hq", centre.add(vec{0, 4}))
				site("depot", centre.add(vec{0, -3}))
				site("node", centre.add(vec{0, -6}))
				site("lab", centre.add(vec{0, 6.5}))
				g.fillBuckets()
				g.reveal()
				tech, ok := g.techFor(f)
				if !ok {
					t.Fatal("existing research missing", f)
				}
				fieldCmd(t, g, owner, Command{Op: "tech", Kind: tech.ID, IDs: []int{yard.ID}})
				if !fieldAdvance(g, tech.Seconds*Hz+3, func() bool { return p.research.complete }) {
					t.Fatal("actual research failed")
				}
				k := []string{}
				prod := yard
				switch f {
				case "forge":
					k = []string{"heavy", "guard", "suppressor", "repairer", "scout"}
				case "drift":
					k = []string{"heavy", "guard", "rocket", "interceptor"}
				case "prism":
					k = []string{"heavy", "guard", "star", "pulse"}
				case BastionFaction:
					k = []string{"heavy", bastionPair, "nurse", "scout"}
					prod = hq
				}
				before := p.spent
				armies[i] = paid440Army(t, g, owner, prod, k)
				paid[i] = p.spent - before
			}
			for i, a := range armies {
				sign := 1.
				if i == 1 {
					sign = -1
				}
				assault440Command(t, g, i+1, a, "assault", q.add(vec{sign * 8, 0}), 0, false)
			}
			shots := [2]int{}
			alive := [2]int{}
			support := [2]int{}
			for j := 0; j < 500; j++ {
				g.Step()
				for i, a := range armies {
					for _, e := range a {
						if e.lastShot == g.tick {
							shots[i]++
						}
					}
				}
				for i, p := range g.players {
					for _, ev := range p.supportEvents {
						if dst := g.alive(ev.Target); ev.Tick == g.tick && dst != nil && dst.Owner == p.ID {
							support[i]++
						}
					}
				}
			}
			for i, a := range armies {
				for _, e := range a {
					if e.HP > 0 {
						alive[i]++
					}
				}
			}
			if shots[0] == 0 || shots[1] == 0 {
				t.Fatal("paid late armies did not actually exchange fire", shots)
			}
			t.Logf("PAID_LATE,%s,%s,paid=%v,shots=%v,alive=%v,supportEvents=%v,completedResearch=%v/%v", pair[0], pair[1], paid, shots, alive, support, g.byPlayer[1].research.complete, g.byPlayer[2].research.complete)
		})
	}
}

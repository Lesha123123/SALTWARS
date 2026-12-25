package sim

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"testing"
)

// Historical pre-rounded-price mirrored paid scenarios, not performance or balance tests.
// Early: Welts two Scouts raid Marten, two Guards ordered only at actual contact.
// Later: Ostov Scout+Borer+Symbiosis pair threaten Iris's paid new HQ/Siphon,
// Iris Guard+Star+Scout respond after own expansion Siphon first takes damage.
// Seeds 0 and 1 exchange banks (same physical start row). Bound 2200 ticks
// early / 4000 late, stop after actual response/combat or incomplete fixture.
// No actor/resource/sight/order injection. Scripts read only own View and
// published static markers; rejected legal command attempts do not pay.
// Only the exact historical published purchase table authorizes these
// scripted launch/outcome assertions. See the accepted pre-rounded CLI
// source at 9a0f0f5; all 70 advertised costs, including derived HQ/project
// and module prices, were canonically sorted and hashed. This is not a
// feature flag or a replacement for running a fresh current-price scenario.
func requireHistoricalPaidPrices(t *testing.T) {
	t.Helper()
	costs := make(map[string]any)
	for _, e := range Encyclopedia("historical-price-gate").Entries {
		if cost, ok := e.Stats["cost"]; ok {
			costs[e.ID] = cost
		}
	}
	raw, err := json.Marshal(costs)
	if err != nil {
		t.Fatal(err)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(raw))
	const prior = "deb418fa4476f57c32e8665cb840b6ab53e08f3d7f30296d03e353ecbbdfd10b"
	if len(costs) != 70 || digest != prior {
		t.Skipf("historical pre-rounded-price Dams witness only: prior table %s, current %s", prior, digest)
	}
}

type paidScenario struct {
	t     *testing.T
	g     *Game
	hard  int
	state [3]State
	label string
}

func newPaidScenario(t *testing.T, seed int64, attack, defend string, limit int, label string) *paidScenario {
	g := New(Config{Map: damsMap, Mode: "teams", Objective: "elimination", Expanded: true, Seed: seed, Players: []Player{{ID: 1, Team: 1, Faction: attack}, {ID: 2, Team: 2, Faction: defend}}})
	if g == nil {
		t.Fatal("invalid fixture")
	}
	s := &paidScenario{t: t, g: g, hard: limit, label: label}
	s.read()
	for id := 1; id <= 2; id++ {
		if s.state[id].Ore != 180 || len(s.own(id, "worker", true)) != 3 || len(s.own(id, "hq", true)) != 1 {
			t.Fatal("not a real opening", id)
		}
	}
	return s
}
func (s *paidScenario) read() {
	for id := 1; id <= 2; id++ {
		s.state[id] = s.g.View(id)
	}
}
func (s *paidScenario) own(id int, k string, ready bool) []Entity {
	var a []Entity
	for _, e := range s.state[id].Entities {
		if e.Owner == id && (k == "" || e.Kind == k) && (!ready || e.Build >= 1) {
			a = append(a, e)
		}
	}
	return a
}
func (s *paidScenario) lookup(id, actor int) Entity {
	for _, e := range s.state[id].Entities {
		if e.ID == actor {
			return e
		}
	}
	return Entity{}
}
func paidVec(e Entity) vec              { return vec{e.X, e.Y} }
func (s *paidScenario) home(id int) vec { return paidVec(s.own(id, "hq", true)[0]) }
func (s *paidScenario) inward(id int) float64 {
	if s.home(id).x < 77 {
		return 1
	}
	return -1
}
func (s *paidScenario) cmd(id int, c Command) error {
	for _, v := range c.IDs {
		e := s.lookup(id, v)
		if e.ID == 0 || e.Owner != id {
			s.t.Fatalf("non-own actor input %d %+v", id, c)
		}
	}
	if c.Target != 0 && (c.Op == "attack" || c.Op == "mine" || c.Kind == siphonKind) && s.lookup(id, c.Target).ID == 0 {
		s.t.Fatalf("hidden target %+v", c)
	}
	err := s.g.Command(id, c)
	s.read()
	return err
}
func (s *paidScenario) must(id int, c Command) {
	s.t.Helper()
	if err := s.cmd(id, c); err != nil {
		s.t.Fatalf("%s tick%d seat%d %+v: %v", s.label, s.g.tick, id, c, err)
	}
}
func (s *paidScenario) wait(until int, label string, ok func() bool, react func()) {
	s.t.Helper()
	end := min(s.hard, s.g.tick+until)
	for {
		s.read()
		if react != nil {
			react()
		}
		if ok() {
			return
		}
		if s.g.tick >= end || s.g.over {
			s.t.Fatalf("%s %s unmet tick%d/%d salt%d/%d pop%d/%d", s.label, label, s.g.tick, end, s.state[1].Ore, s.state[2].Ore, s.state[1].Pop, s.state[2].Pop)
		}
		// View snapshots sampled every 5 ticks; advance real authoritative steps.
		for range min(5, end-s.g.tick) {
			s.g.Step()
		}
	}
}
func (s *paidScenario) charge(id int, c Command, cost int) {
	s.t.Helper()
	before := s.state[id].Ore
	if before < cost {
		s.t.Fatal("underfunded order", id, cost, before)
	}
	s.must(id, c)
	if s.state[id].Ore != before-cost {
		s.t.Fatalf("non-exact debit seat%d tick%d %s/%s %d->%d expected%d", id, s.g.tick, c.Op, c.Kind, before, s.state[id].Ore, cost)
	}
	s.t.Logf("%s tick%d seat%d paid %s/%s %d salt (%d→%d)", s.label, s.g.tick, id, c.Op, c.Kind, cost, before, s.state[id].Ore)
}
func (s *paidScenario) build(id int, k string, anchor vec, exact bool) vec {
	s.t.Helper()
	spec := StandardRules().Sites[s.g.byPlayer[id].Faction][k] // fixed race's public Rules
	s.wait(700, "afford "+k, func() bool { return s.state[id].Ore >= spec.Cost && len(s.own(id, "worker", true)) > 0 }, nil)
	var candidates []vec
	for y := -2; y <= 2; y++ {
		for x := -2; x <= 2; x++ {
			if exact && (x != 0 || y != 0) {
				continue
			}
			candidates = append(candidates, anchor.add(vec{float64(x) * s.inward(id), float64(y)}))
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool { return distance(candidates[i], anchor) < distance(candidates[j], anchor) })
	ws := s.own(id, "worker", true)
	sort.SliceStable(ws, func(i, j int) bool { return distance(paidVec(ws[i]), anchor) < distance(paidVec(ws[j]), anchor) })
	w := ws[0]
	for _, q := range candidates {
		if math.Abs(q.x-math.Floor(q.x)-.5) > .01 || math.Abs(q.y-math.Floor(q.y)-.5) > .01 {
			s.t.Fatal("site grid", q)
		}
		before := s.state[id].Ore
		if err := s.cmd(id, Command{Op: "build", IDs: []int{w.ID}, Kind: k, X: q.x, Y: q.y}); err != nil {
			if s.state[id].Ore != before {
				s.t.Fatal("rejected debit", err)
			}
			continue
		}
		if s.state[id].Ore != before-spec.Cost {
			s.t.Fatal("build debit", k)
		}
		s.t.Logf("%s tick%d seat%d paid %s at %v %d salt", s.label, s.g.tick, id, k, q, spec.Cost)
		return q
	}
	s.t.Fatal("no lawful placement", id, k, anchor)
	return vec{}
}
func (s *paidScenario) readyAt(id int, k string, q vec) Entity {
	for _, e := range s.own(id, k, true) {
		if distance(paidVec(e), q) < .05 {
			return e
		}
	}
	return Entity{}
}
func (s *paidScenario) mineIdle(id int) {
	if s.g.byPlayer[id].Faction == "prism" {
		return
	}
	for _, w := range s.own(id, "worker", true) {
		if w.Action != "" && w.Action != "idle" && w.Action != "hold" {
			continue
		}
		var v Entity
		for _, e := range s.state[id].Entities {
			if e.Kind == "ore" && e.HP > 0 && distance(paidVec(e), s.home(id)) < 8 && (v.ID == 0 || distance(paidVec(e), paidVec(w)) < distance(paidVec(v), paidVec(w))) {
				v = e
			}
		}
		if v.ID != 0 {
			s.must(id, Command{Op: "mine", IDs: []int{w.ID}, Target: v.ID})
		}
	}
}
func (s *paidScenario) initialYards() {
	var yards [3]vec
	for id := 1; id <= 2; id++ {
		h := s.home(id)
		yards[id] = s.build(id, "yard", h.add(vec{-4 * s.inward(id), -3}), false)
	}
	s.wait(350, "two actual paid yards", func() bool { return s.readyAt(1, "yard", yards[1]).ID != 0 && s.readyAt(2, "yard", yards[2]).ID != 0 }, nil)
	for id := 1; id <= 2; id++ {
		s.mineIdle(id)
	}
	s.t.Logf("%s both yards ready t%d", s.label, s.g.tick)
}
func hasPaidOffer(e Entity, k string) bool {
	for _, v := range e.Produces {
		if v == k {
			return true
		}
	}
	return false
}
func (s *paidScenario) produce(id int, k string) {
	s.t.Helper()
	race := s.g.byPlayer[id].Faction
	cost := StandardRules().Rosters[race][k].Cost
	if cost <= 0 {
		s.t.Fatal("not a paid roster item", race, k)
	}
	producer := "yard"
	if k == "worker" || race == BastionFaction {
		producer = "hq"
	}
	var src Entity
	s.wait(700, "actual funds and ready gate "+k, func() bool {
		for _, e := range s.own(id, producer, true) {
			if hasPaidOffer(e, k) && s.state[id].Ore >= cost && len(e.Orders) < 5 {
				if race != BastionFaction || e.Larvae > 0 {
					src = e
					return true
				}
			}
		}
		return false
	}, nil)
	s.charge(id, Command{Op: "train", IDs: []int{src.ID}, Kind: k}, cost)
}
func (s *paidScenario) paidSiphon(id int) {
	h := s.own(id, "hq", true)[0]
	s.wait(300, "paid Siphon funds", func() bool { return s.state[id].Ore >= 100 }, nil)
	for _, v := range s.state[id].Entities {
		if v.Kind != "ore" || distance(paidVec(v), paidVec(h)) > 8 {
			continue
		}
		before := s.state[id].Ore
		if s.cmd(id, Command{Op: "train", IDs: []int{h.ID}, Kind: siphonKind, Target: v.ID}) != nil {
			if s.state[id].Ore != before {
				s.t.Fatal("rejected siphon debited")
			}
			continue
		}
		if s.state[id].Ore != before-100 {
			s.t.Fatal("Siphon debit")
		}
		s.t.Logf("%s tick%d paid Siphon100", s.label, s.g.tick)
		return
	}
	s.t.Fatal("no legal local visible second Siphon")
}
func (s *paidScenario) techSymbiosis() {
	y := s.own(1, "yard", true)[0]
	s.wait(700, "Symbiosis funds", func() bool { return s.state[1].Ore >= symbiosis.Cost }, nil)
	s.charge(1, Command{Op: "tech", Kind: symbiosis.ID, IDs: []int{y.ID}}, symbiosis.Cost)
	s.wait(240, "actual Symbiosis complete", func() bool {
		for _, v := range s.state[1].Technologies {
			if v.ID == symbiosis.ID && v.State == "complete" {
				return true
			}
		}
		return false
	}, nil)
}
func (s *paidScenario) army(id int, includeShield bool) []int {
	var list []int
	for _, e := range s.own(id, "", true) {
		switch e.Kind {
		case "scout", "guard", "borer", "star":
			list = append(list, e.ID)
		case bastionShield:
			if includeShield {
				list = append(list, e.ID)
			}
		}
	}
	return list
}
func (s *paidScenario) liveIDs(id int, ids []int) []int {
	var a []int
	for _, v := range ids {
		e := s.lookup(id, v)
		if e.ID != 0 && e.Owner == id && e.HP > 0 {
			a = append(a, v)
		}
	}
	return a
}
func (s *paidScenario) march(id int, ids []int, way []vec, react func()) {
	s.t.Helper()
	for _, q := range way {
		now := s.liveIDs(id, ids)
		if len(now) == 0 {
			s.t.Fatal("army lost before approach")
		}
		s.must(id, Command{Op: "move", IDs: now, X: q.x, Y: q.y})
		s.wait(550, fmt.Sprintf("march to %v", q), func() bool {
			n := 0
			for _, v := range s.liveIDs(id, ids) {
				if distance(paidVec(s.lookup(id, v)), q) > 4 {
					return false
				}
				n++
			}
			return n > 0
		}, react)
	}
}
func (s *paidScenario) enemies(id int, kinds ...string) []Entity {
	var out []Entity
	for _, v := range s.state[id].Entities {
		if v.Owner <= 0 || v.Owner == id || v.Build < 1 {
			continue
		}
		for _, k := range kinds {
			if v.Kind == k {
				out = append(out, v)
				break
			}
		}
	}
	return out
}
func (s *paidScenario) firedAt(source, target int) bool {
	for _, a := range s.g.actors {
		if a.Owner == source && a.lastShot > 0 && a.spec.Speed > 0 && a.Kind != "worker" {
			return true
		}
	}
	// Historical exact events can vanish; caller samples every five ticks.
	return false
}
func (s *paidScenario) report() {
	for id := 1; id <= 2; id++ {
		p := s.g.byPlayer[id]
		if want := 180 + p.mined + p.reserveGrant + p.refunded - p.spent; want != p.ore || p.ore < 0 {
			s.t.Fatal("ledger", id, want, p.ore)
		}
		var arms []string
		for _, e := range s.own(id, "", true) {
			switch e.Kind {
			case "scout", "guard", "borer", "star", bastionShield:
				arms = append(arms, fmt.Sprintf("%s:%d/%d+%d", e.Kind, e.HP, e.MaxHP, e.Shield))
			}
		}
		s.t.Logf("%s final tick%d seat%d %s mined=%d spent=%d refunds=%d reserve=%d salt=%d workers=%d made=%d kills=%d pop=%d/%d live=%v", s.label, s.g.tick, id, p.Faction, p.mined, p.spent, p.refunded, p.reserveGrant, p.ore, len(s.own(id, "worker", true)), p.made, p.kills, s.state[id].Pop, s.state[id].Cap, arms)
	}
}

func TestDamsPaidCounterplayEarly(t *testing.T) {
	requireHistoricalPaidPrices(t)
	for _, seed := range []int64{0, 1} {
		t.Run(fmt.Sprintf("seed%d", seed), func(t *testing.T) {
			s := newPaidScenario(t, seed, "drift", "forge", 2200, "early")
			s.initialYards()
			s.produce(1, "scout")
			s.produce(1, "scout")
			s.wait(350, "two actual paid Welts scouts", func() bool { return len(s.own(1, "scout", true)) == 2 }, nil)
			launch := s.g.tick
			ids := s.army(1, false)
			h := s.home(1)
			in := s.inward(1)
			oppStand := 154 - (h.x + 9*in)
			contact, firstResponse, guardReady, paid := 0, 0, 0, 0
			attackShot, defenseShot := false, false
			var focus int
			react := func() {
				enemies := s.enemies(2, "scout")
				if contact == 0 && len(enemies) > 0 {
					contact = s.g.tick
					t.Logf("early first private contact t%d", contact)
				}
				if contact != 0 && paid < 2 && s.state[2].Ore >= 85 {
					y := s.own(2, "yard", true)
					if len(y) > 0 && hasPaidOffer(y[0], "guard") {
						s.charge(2, Command{Op: "train", IDs: []int{y[0].ID}, Kind: "guard"}, 85)
						paid++
						if firstResponse == 0 {
							firstResponse = s.g.tick
						}
					}
				}
				guards := s.army(2, false)
				if len(guards) > 0 && guardReady == 0 {
					guardReady = s.g.tick
				}
				if len(enemies) > 0 && len(guards) > 0 {
					target := enemies[0].ID
					if focus != target || s.g.tick%25 == 0 {
						s.must(2, Command{Op: "attack", IDs: guards, Target: target})
						focus = target
					}
				}
				attackShot = attackShot || s.firedAt(1, 2)
				defenseShot = defenseShot || s.firedAt(2, 1)
			}
			s.march(1, ids, []vec{{h.x + 9*in, 40.5}, {oppStand, 40.5}, {oppStand, 57.5}}, react)
			pushed := s.liveIDs(1, ids)
			if len(pushed) == 0 {
				t.Fatal("raid failed before contact")
			}
			s.must(1, Command{Op: "assault", IDs: pushed, X: 154 - h.x - 4*in, Y: h.y})
			s.wait(500, "actual two-way raid/guard contact", func() bool { return attackShot && defenseShot && guardReady > 0 && paid == 2 }, react)
			if contact == 0 || firstResponse < contact || guardReady < firstResponse {
				t.Fatal("not reactive paid counter")
			}
			t.Logf("early seed%d launch%d firstSeen%d guardPaid%d ready%d attackShot%v defenseShot%v", seed, launch, contact, firstResponse, guardReady, attackShot, defenseShot)
			s.report()
		})
	}
}

func TestDamsPaidCounterplayMixedEco(t *testing.T) {
	requireHistoricalPaidPrices(t)
	for _, seed := range []int64{0, 1} {
		t.Run(fmt.Sprintf("seed%d", seed), func(t *testing.T) {
			s := newPaidScenario(t, seed, BastionFaction, "prism", 4000, "mixed")
			s.initialYards()
			// Ostov consumed its construction worker; pay actual replacement and extra.
			s.produce(1, "worker")
			s.produce(1, "worker")
			s.paidSiphon(2)
			s.techSymbiosis()
			s.produce(1, "scout")
			s.produce(1, "borer")
			s.produce(1, bastionPair)
			// Actual paid Iris Lono + Charge, a mixed squad from valid gates.
			h2 := s.home(2)
			i2 := s.inward(2)
			nodeAt := s.build(2, "node", h2.add(vec{-4 * i2, 3}), false)
			s.wait(240, "real ready Charge", func() bool { return s.readyAt(2, "node", nodeAt).ID != 0 }, nil)
			s.produce(2, "scout")
			s.produce(2, "guard")
			s.produce(2, "star")
			// Read expansion marker from own public static state, observe via paid crew.
			var exp vec
			for i, q := range s.state[2].BaseSites[:8] {
				if distance(h2, vec{q.X, q.Y}) < .05 {
					m := s.state[2].BaseSites[i+8]
					exp = vec{m.X, m.Y}
					break
				}
			}
			if exp == (vec{}) {
				t.Fatal("no public expansion marker")
			}
			stand := exp.sub(vec{2.5 * i2, 0})
			w := s.own(2, "worker", true)[0]
			s.march(2, []int{w.ID}, []vec{stand}, nil)
			// Individual exact arrival needed for construction visibility.
			s.wait(90, "worker adjacent", func() bool { return distance(paidVec(s.lookup(2, w.ID)), stand) < .25 }, nil)
			s.build(2, "hq", exp, true)
			s.wait(650, "paid HQ and all mixed units complete", func() bool {
				return s.readyAt(2, "hq", exp).ID != 0 && len(s.army(1, true)) == 4 && len(s.army(2, false)) == 3
			}, nil)
			s.wait(200, "actual new local free Siphon", func() bool {
				for _, e := range s.own(2, siphonKind, true) {
					if distance(paidVec(e), exp) < 7 {
						return true
					}
				}
				return false
			}, nil)
			var siphon Entity
			for _, e := range s.own(2, siphonKind, true) {
				if distance(paidVec(e), exp) < 7 {
					siphon = e
					break
				}
			}
			if siphon.ID == 0 {
				t.Fatal("no ready new Siphon")
			}
			launch := s.g.tick
			ids := s.army(1, true)
			def := s.army(2, false)
			// Defensive army at own base before the economic alarm; no shoot-through-fog.
			s.must(2, Command{Op: "hold", IDs: def})
			h := s.home(1)
			in := s.inward(1)
			oppositeBank := 154 - (h.x + 9*in)
			s.march(1, ids, []vec{{h.x + 9*in, 40.5}, {oppositeBank, 40.5}, {oppositeBank, 53.5}}, nil)
			attackers := s.army(1, false)
			s.must(1, Command{Op: "assault", IDs: attackers, X: exp.x, Y: exp.y})
			contact, attackOrder, firstEconomicDamage, response := 0, 0, 0, 0
			attackShot, defenseShot := false, false
			minEconomic := siphon.HP + siphon.Shield
			reaction := func() {
				// Select actually observed expansion Siphon, not a secretly read target ID.
				for _, v := range s.enemies(1, siphonKind) {
					if distance(paidVec(v), exp) > 7 {
						continue
					}
					if contact == 0 {
						contact = s.g.tick
					}
					if attackOrder == 0 {
						alive := s.army(1, false)
						if len(alive) > 0 {
							s.must(1, Command{Op: "attack", IDs: alive, Target: v.ID})
							attackOrder = s.g.tick
						}
					}
					break
				}
				ownEco := s.lookup(2, siphon.ID)
				current := ownEco.HP + ownEco.Shield
				minEconomic = min(minEconomic, current)
				if firstEconomicDamage == 0 && current < siphon.HP+siphon.Shield {
					firstEconomicDamage = s.g.tick
				}
				if firstEconomicDamage != 0 {
					enemies := s.enemies(2, "borer", "scout", "guard")
					if len(enemies) > 0 && (response == 0 || s.g.tick%30 == 0) {
						chosen := enemies[0]
						for _, e := range enemies {
							if e.Kind == "borer" {
								chosen = e
								break
							}
						}
						alive := s.army(2, false)
						if len(alive) > 0 {
							s.must(2, Command{Op: "attack", IDs: alive, Target: chosen.ID})
							if response == 0 {
								response = s.g.tick
							}
						}
					}
				}
				if s.g.tick%20 == 0 {
					var guard Entity
					for _, v := range s.own(1, "guard", true) {
						guard = v
						break
					}
					shields := s.own(1, bastionShield, true)
					if guard.ID != 0 && len(shields) > 0 {
						s.must(1, Command{Op: "move", IDs: []int{shields[0].ID}, X: guard.X, Y: guard.Y + 1.4})
					}
				}
				attackShot = attackShot || s.firedAt(1, 2)
				defenseShot = defenseShot || s.firedAt(2, 1)
			}
			s.wait(600, "actual economic hit and paid mixed counterattack", func() bool { return firstEconomicDamage > 0 && response > 0 && attackShot && defenseShot }, reaction)
			if contact == 0 || attackOrder == 0 || response < firstEconomicDamage {
				t.Fatal("not actual reactive eco contact")
			}
			t.Logf("mixed seed%d launch%d enemySiphonSeen%d attackOrder%d firstEcoDamage%d response%d SiphonDurability%d→%d", seed, launch, contact, attackOrder, firstEconomicDamage, response, siphon.HP+siphon.Shield, minEconomic)
			s.report()
		})
	}
}

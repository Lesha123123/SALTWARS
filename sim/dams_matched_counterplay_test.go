package sim

import (
	"fmt"
	"testing"
)

// Compared only to the independently observed beb875bd reference outcomes
// (first.log), not rerun or resampled. Both mirrors finish at the reference
// stop ticks, NOT earlier merely because a prepared defender starts firing.
// All setup/production/movement calls are ordinary Game.Command through
// the original paidScenario visibility/ownership/ledger checks.
func matchedWait(s *paidScenario, until int, react func(), done func() bool) bool {
	for {
		s.read()
		if react != nil {
			react()
		}
		if done != nil && done() {
			return true
		}
		if s.g.tick >= until || s.g.over {
			return false
		}
		for range min(5, until-s.g.tick) {
			s.g.Step()
		}
	}
}

// Preserve the original raid's waypoints/selection/4m arrival threshold
// for surviving attackers, but accept interception or the matched fixed
// horizon as a tactical outcome instead of failing a scripted march.
func matchedRaid(s *paidScenario, id int, ids []int, way []vec, horizon int, react func()) bool {
	for _, q := range way {
		now := s.liveIDs(id, ids)
		if len(now) == 0 || s.g.tick >= horizon || s.g.over {
			return false
		}
		s.must(id, Command{Op: "move", IDs: now, X: q.x, Y: q.y})
		ok := matchedWait(s, horizon, react, func() bool {
			alive := s.liveIDs(id, ids)
			if len(alive) == 0 {
				return true
			}
			for _, v := range alive {
				if distance(paidVec(s.lookup(id, v)), q) > 4 {
					return false
				}
			}
			return true
		})
		if !ok || len(s.liveIDs(id, ids)) == 0 {
			return false
		}
	}
	return true
}
func exactMatchedSpend(s *paidScenario, a, b int) {
	s.t.Helper()
	if s.g.byPlayer[1].spent != a || s.g.byPlayer[2].spent != b {
		s.t.Fatal("different paid budget", s.g.byPlayer[1].spent, s.g.byPlayer[2].spent, a, b)
	}
}

// One alternate early policy: buy the same two Strelok at the earliest
// lawful opportunity, establish a northern approach screen. No additional
// tower/worker/unit, no enemy knowledge until actual private contact.
func TestDamsMatchedEarlyPreparedCover(t *testing.T) {
	requireHistoricalPaidPrices(t)
	for _, seed := range []int64{0, 1} {
		t.Run(fmt.Sprintf("seed%d", seed), func(t *testing.T) {
			const horizon = 990
			s := newPaidScenario(t, seed, "drift", "forge", 2200, "early-prepared")
			s.initialYards()
			s.produce(1, "scout")
			s.produce(1, "scout")
			h2, i2 := s.home(2), s.inward(2)
			workerIDs := []int{}
			for _, w := range s.own(2, "worker", true) {
				workerIDs = append(workerIDs, w.ID)
			}
			paid, firstPaid, firstReady, firstPosted, contact, response, firstWorkerDamage := 0, 0, 0, 0, 0, 0, 0
			attackShot, defenseShot := false, false
			posted := map[int]bool{}
			targets := map[int]vec{}
			var focus int
			react := func() {
				enemies := s.enemies(2, "scout")
				if contact == 0 && len(enemies) > 0 {
					contact = s.g.tick
				}
				if paid < 2 && s.state[2].Ore >= 85 {
					y := s.own(2, "yard", true)
					if len(y) > 0 && hasPaidOffer(y[0], "guard") {
						s.charge(2, Command{Op: "train", IDs: []int{y[0].ID}, Kind: "guard"}, 85)
						paid++
						if firstPaid == 0 {
							firstPaid = s.g.tick
						}
					}
				}
				guards := s.army(2, false)
				if len(guards) > 0 && firstReady == 0 {
					firstReady = s.g.tick
				}
				if contact == 0 {
					// Public northern lane; screen is relative to my own HQ, not a
					// hidden enemy location. Individual endpoints avoid stacking.
					for _, id := range guards {
						if _, ok := targets[id]; !ok {
							offsetY := -3.
							if len(targets) > 0 {
								offsetY = 1
							}
							q := h2.add(vec{7 * i2, offsetY})
							targets[id] = q
							s.must(2, Command{Op: "move", IDs: []int{id}, X: q.x, Y: q.y})
						}
						if !posted[id] && distance(paidVec(s.lookup(2, id)), targets[id]) < .25 {
							s.must(2, Command{Op: "hold", IDs: []int{id}})
							posted[id] = true
							if firstPosted == 0 {
								firstPosted = s.g.tick
							}
						}
					}
				}
				if len(enemies) > 0 && len(guards) > 0 {
					target := enemies[0].ID
					if focus != target || s.g.tick%25 == 0 {
						s.must(2, Command{Op: "attack", IDs: guards, Target: target})
						focus = target
						if response == 0 {
							response = s.g.tick
						}
					}
				}
				for _, id := range workerIDs {
					w := s.lookup(2, id)
					if firstWorkerDamage == 0 && (w.ID == 0 || w.HP < w.MaxHP) {
						firstWorkerDamage = s.g.tick
					}
				}
				attackShot = attackShot || s.firedAt(1, 2)
				defenseShot = defenseShot || s.firedAt(2, 1)
			}
			s.wait(350, "two actual paid Welts scouts", func() bool { return len(s.own(1, "scout", true)) == 2 }, react)
			launch := s.g.tick
			if launch != 470 {
				t.Fatal("attacker launch differs from matched old fixture", launch)
			}
			ids := s.army(1, false)
			h, in := s.home(1), s.inward(1)
			oppStand := 154 - (h.x + 9*in)
			reached := matchedRaid(s, 1, ids, []vec{{h.x + 9*in, 40.5}, {oppStand, 40.5}, {oppStand, 57.5}}, horizon, react)
			assault := 0
			if reached && s.g.tick < horizon {
				if alive := s.liveIDs(1, ids); len(alive) > 0 {
					s.must(1, Command{Op: "assault", IDs: alive, X: 154 - h.x - 4*in, Y: h.y})
					assault = s.g.tick
				}
			}
			matchedWait(s, horizon, react, nil)
			exactMatchedSpend(s, 230, 280)
			if paid != 2 || firstPaid <= 0 || firstReady <= firstPaid || firstPosted <= firstReady || contact <= firstPosted {
				t.Fatal("preparation not demonstrated", paid, firstPaid, firstReady, firstPosted, contact)
			}
			if s.g.tick != horizon && !s.g.over {
				t.Fatal("unmatched stop", s.g.tick)
			}
			t.Logf("EARLY_MATCHED seed%d launch%d paid%d firstReady%d screen%d postedCount%d firstSeen%d response%d assault%d firstWorkerDamage%d shots=%v/%v final%d workers=%d scouts=%d guards=%d (old t990 workers0/scouts2/guards1)", seed, launch, firstPaid, firstReady, firstPosted, len(posted), contact, response, assault, firstWorkerDamage, attackShot, defenseShot, s.g.tick, len(s.own(2, "worker", true)), len(s.own(1, "scout", true)), len(s.own(2, "guard", true)))
			s.report()
		})
	}
}

// Alternate late policy: the same paid mixed Iris squad establishes cover
// on its own expansion before any raid/damage, then prioritizes actually
// visible Borer. Both attacker and defender production setup is identical
// to the original harness; same launch ticks and total paid budgets.
func TestDamsMatchedMixedExpansionCover(t *testing.T) {
	requireHistoricalPaidPrices(t)
	for _, seed := range []int64{0, 1} {
		t.Run(fmt.Sprintf("seed%d", seed), func(t *testing.T) {
			s := newPaidScenario(t, seed, BastionFaction, "prism", 4000, "mixed-prepared")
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
			horizon, wantLaunch := 2505, 1830
			if seed == 1 {
				horizon, wantLaunch = 2520, 1855
			}
			if launch != wantLaunch {
				t.Fatal("mixed launch differs from matched old fixture", seed, launch, wantLaunch)
			}
			exactMatchedSpend(s, 565, 865)
			// Screen the north-facing outside approach of my visible expansion,
			// not its ore bodies. No pre-known enemy coordinate.
			screen := exp.sub(vec{1.8 * i2, 3.8})
			s.must(2, Command{Op: "move", IDs: def, X: screen.x, Y: screen.y})
			h, in := s.home(1), s.inward(1)
			oppositeBank := 154 - (h.x + 9*in)
			screenReady, defContact, contact, attackOrder, firstEconomicDamage, response := 0, 0, 0, 0, 0, 0
			minEconomic := siphon.HP + siphon.Shield
			attackShot, defenseShot := false, false
			assault := 0
			reaction := func() {
				// The full squad should establish cover while the raid is still
				// marching, without delaying its original launch.
				if screenReady == 0 {
					ready := len(s.liveIDs(2, def)) == len(def)
					for _, id := range s.liveIDs(2, def) {
						if distance(paidVec(s.lookup(2, id)), screen) > 4 {
							ready = false
						}
					}
					if ready {
						s.must(2, Command{Op: "hold", IDs: s.liveIDs(2, def)})
						screenReady = s.g.tick
					}
				}
				// Same visible economic target selection as baseline, only ENABLED
				// after the original raid route reaches the assault step.
				if assault != 0 {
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
				}
				ownEco := s.lookup(2, siphon.ID)
				current := ownEco.HP + ownEco.Shield
				minEconomic = min(minEconomic, current)
				if firstEconomicDamage == 0 && current < siphon.HP+siphon.Shield {
					firstEconomicDamage = s.g.tick
				}
				enemies := s.enemies(2, "borer", "scout", "guard")
				if len(enemies) > 0 {
					if defContact == 0 {
						defContact = s.g.tick
					}
					if response == 0 || s.g.tick%30 == 0 {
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
				if assault != 0 && s.g.tick%20 == 0 {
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
			reached := matchedRaid(s, 1, ids, []vec{{h.x + 9*in, 40.5}, {oppositeBank, 40.5}, {oppositeBank, 53.5}}, horizon, reaction)
			if reached && s.g.tick < horizon {
				if attackers := s.army(1, false); len(attackers) > 0 {
					s.must(1, Command{Op: "assault", IDs: attackers, X: exp.x, Y: exp.y})
					assault = s.g.tick
				}
			}
			matchedWait(s, horizon, reaction, nil)
			exactMatchedSpend(s, 565, 865)
			if screenReady <= launch || defContact == 0 || screenReady >= defContact || response < defContact {
				t.Fatal("alternate preposition not demonstrated", launch, screenReady, defContact, response)
			}
			if s.g.tick != horizon && !s.g.over {
				t.Fatal("unmatched stop", s.g.tick)
			}
			endEco := s.lookup(2, siphon.ID)
			t.Logf("MIXED_MATCHED seed%d HQ%v launch%d screen%d defenderSeen%d response%d assault%d enemySiphonSeen%d attackOrder%d firstEcoDamage%d minSiphon%d endSiphon%d/%d+%d shots=%v/%v final%d (old t%d Siphon310→0)", seed, exp, launch, screenReady, defContact, response, assault, contact, attackOrder, firstEconomicDamage, minEconomic, endEco.HP, endEco.MaxHP, endEco.Shield, attackShot, defenseShot, s.g.tick, horizon)
			s.report()
		})
	}
}

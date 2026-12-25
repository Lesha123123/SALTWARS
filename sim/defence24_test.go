package sim

import (
	"fmt"
	"math"
	"testing"
)

func homeTower24Fixture(t *testing.T, m, f, threat string, offset float64) (*Game, *actor, *actor, *actor) {
	t.Helper()
	g := New(Config{Players: []Player{{ID: 1, Team: 1, Faction: f}, {ID: 2, Team: 1, Faction: "forge"}, {ID: 3, Team: 2, Faction: "forge"}}, Mode: "teams", Map: m, Seed: 240110})
	for _, p := range g.players {
		approved(t, g, p.ID, Command{Op: "stop", IDs: mineWorkers(g, p.ID)})
	}
	home := g.world.middle()
	fixtureOpenPatch(g, home, 18)
	h := g.alive(g.byPlayer[1].hq)
	h.X, h.Y = home.x, home.y
	g.grid.dirty = true
	at := home.add(vec{offset, 0})
	ws := mineWorkers(g, 1)
	for i, id := range ws {
		u := g.alive(id)
		u.X, u.Y = at.x-1.30, at.y+float64(i)*1.0
	}
	if threat == "hidden" {
		for y := int(home.y) - 7; y <= int(home.y)+7; y++ {
			g.world.terrain[g.world.idx(int(home.x)-2, y)] = '#'
		}
	}
	var enemy *actor
	switch threat {
	case "visible", "hq_dead", "hq_foreign", "hq_unbuilt":
		enemy = g.createAt(3, "scout", home.add(vec{-4, 5}), true)
	case "hidden":
		enemy = g.createAt(3, "scout", home.add(vec{-4, 0}), true)
	case "outside":
		enemy = g.createAt(3, "scout", home.add(vec{-3, 9}), true)
	case "friendly":
		enemy = g.createAt(1, "scout", home.add(vec{-4, 5}), true)
	case "ally":
		enemy = g.createAt(2, "scout", home.add(vec{-4, 5}), true)
	case "support":
		enemy = g.createAt(3, "worker", home.add(vec{-4, 5}), true)
	case "static":
		enemy = g.createAt(3, "tower", home.add(vec{-4, 5}), true)
	}
	g.reveal()
	wantSight := threat != "hidden" && threat != "outside"
	if enemy != nil && g.canSee(g.byPlayer[1], enemy) != wantSight {
		t.Fatalf("fixture contact %s is incorrectly visible=%v", threat, !wantSight)
	}
	p := g.byPlayer[1]
	before := p.ore
	approved(t, g, 1, Command{Op: "build", IDs: ws[:1], Kind: "tower", X: at.x, Y: at.y})
	builder := g.alive(ws[0])
	b := g.alive(builder.ord.target)
	if b == nil || b.Build != 0 || p.ore != before-baseSpecs["tower"].Cost {
		t.Fatal("partly free or prematurely complete tower", before, p.ore, b)
	}
	return g, h, b, builder
}

func TestHomeTower24RateScopeAndVisibility(t *testing.T) {
	for _, m := range []string{"ring", "delta"} {
		for _, f := range []string{"forge", "drift", "prism"} {
			for _, c := range []struct {
				threat  string
				offset  float64
				boosted bool
			}{
				{"visible", 4, true}, {"visible", 6, true}, {"visible", 7, false}, {"none", 4, false},
				{"hidden", 4, false}, {"outside", 4, false}, {"friendly", 4, false}, {"ally", 4, false}, {"support", 4, false}, {"static", 4, false},
				{"hq_dead", 4, false}, {"hq_unbuilt", 4, false}, {"hq_foreign", 4, false},
			} {
				t.Run(fmt.Sprintf("%s/%s/%s/%.0f", m, f, c.threat, c.offset), func(t *testing.T) {
					g, h, tower, builder := homeTower24Fixture(t, m, f, c.threat, c.offset)
					p := g.byPlayer[1]
					normal := 1 / (specFor(f, "tower").Seconds * Hz)
					want := normal
					if c.boosted {
						want *= homeTowerWorkRate
					}
					switch c.threat {
					case "hq_dead":
						h.HP = 0
					case "hq_unbuilt":
						h.Build = .8
					case "hq_foreign":
						h.Owner = 2
					}
					// The disabled HQ's player is eliminated by ordinary Step. Isolate
					// the construction phase first in those hypothetical intermediate states.
					if c.threat == "hq_dead" || c.threat == "hq_unbuilt" || c.threat == "hq_foreign" {
						g.tick++
						g.fillBuckets()
						g.stepBuild(tower)
					} else {
						g.Step()
					}
					if math.Abs(tower.Build-want) > 1e-10 {
						t.Fatalf("progress %.5f, want %.5f; ore=%d", tower.Build, want, p.ore)
					}
					if tower.cooldown != 0 {
						t.Fatal("foundation fired before completion")
					}
					before := tower.Build
					approved(t, g, 1, Command{Op: "stop", IDs: []int{builder.ID}})
					if c.threat == "hq_dead" || c.threat == "hq_unbuilt" || c.threat == "hq_foreign" {
						g.stepBuild(tower)
					} else {
						g.Step()
					}
					if (tower.Build == before) != (f == "forge") || p.ore != startOre-baseSpecs["tower"].Cost {
						t.Fatal("unexpected autonomous construction or changed treasury")
					}
				})
			}
		}
	}
}

func TestHomeTower24StopsBoostWhenThreatLeavesView(t *testing.T) {
	g, h, tower, _ := homeTower24Fixture(t, "delta", "forge", "visible", 4)
	ordinary := 1 / (specFor("forge", "tower").Seconds * Hz)
	g.Step()
	at := tower.Build
	if math.Abs(at-homeTowerWorkRate*ordinary) > 1e-10 {
		t.Fatal("first eligible tick did not accelerate")
	}
	e := firstActor(g, 3, "scout")
	e.X, e.Y = h.X-12, h.Y
	g.Step()
	if math.Abs(tower.Build-at-ordinary) > 1e-10 {
		t.Fatal("boost outlived currently visible local threat")
	}
}

func TestHomeTower24ThreeCrewRateAppliedOncePerTick(t *testing.T) {
	for _, f := range []string{"forge", "drift", "prism"} {
		t.Run(f, func(t *testing.T) {
			g, _, a, _ := homeTower24Fixture(t, "delta", f, "visible", 4)
			p := g.byPlayer[1]
			ids := mineWorkers(g, 1)
			for i, id := range ids {
				w := g.alive(id)
				angle := math.Pi + float64(i-1)*.86
				q := pos(a).add(vec{math.Cos(angle), math.Sin(angle)}.scale(1.3))
				w.X, w.Y = q.x, q.y
			}
			approved(t, g, 1, Command{Op: "build", IDs: ids, Kind: "tower", X: a.X, Y: a.Y})
			want := 2.1 * homeTowerWorkRate / (specFor(f, "tower").Seconds * Hz)
			if f != "forge" {
				want /= 2.1
			}
			for i := 1; i <= 5; i++ {
				g.Step()
				// Any number of snapshots must be side-effect free.
				for range 4 {
					_ = g.View(1)
					_ = g.View(3)
				}
				if math.Abs(a.Build-float64(i)*want) > 1e-10 {
					t.Fatalf("tick %d progress=%.7f, want %.7f", i, a.Build, float64(i)*want)
				}
			}
			if p.ore != startOre-baseSpecs["tower"].Cost {
				t.Fatal("adding the third builder charged a second tower")
			}
		})
	}
}

// The new Standard price is charged once by the actual field order. Its
// effective construction time must not depend on a nearby visible attacker.
func TestStandardTower180NoEmergencyAllRaces(t *testing.T) {
	rules := StandardRules()
	for id := 1; id <= 4; id++ {
		t.Run(fmt.Sprint(id), func(t *testing.T) {
			g, p, u := stage2Fixture(4, id)
			s := g.spec(p, "tower")
			price := 180
			workerCost := 0
			if id == 4 {
				price = 130
				workerCost = g.spec(p, "worker").Cost
			}
			if s.Cost != price || s.Cost+workerCost != 180 || rules.Sites[p.Faction]["tower"].Cost != price ||
				s.HP+s.Shield != 390 || s.Pop != 0 || s.Damage != 34 || s.Range != 6.4 ||
				attackInterval("tower", "") != 12 {
				t.Fatal("price/catalog or unchanged combat/supply rule", p.Faction, s)
			}
			q := fieldSite(t, g, p, "tower")
			before, _ := g.used(id)
			initial := p.ore
			fieldCmd(t, g, id, fieldBuild("tower", q, false, u.ID))
			if p.ore != initial-price || len(g.buildPlans) != 1 {
				t.Fatal("incorrect tower debit")
			}
			if !fieldAdvance(g, 300, func() bool { return findOwnedSite(g, id, "tower", q) != nil }) {
				t.Fatal("actual tower plan failed to produce foundation")
			}
			tower := findOwnedSite(g, id, "tower", q)
			wantPop := before
			if id == 4 {
				wantPop--
				if g.alive(u.ID) != nil || !tower.consumedBuilder {
					t.Fatal("Ostov tower did not consume worker")
				}
			}
			if pop, _ := g.used(id); pop != wantPop || tower.paidBuildCost != price {
				t.Fatal("turret changed population or paid price", pop, wantPop)
			}
			fieldCmd(t, g, id, Command{Op: "cancel", IDs: []int{tower.ID}})
			if p.ore != initial-price+(7*price+5)/10 {
				t.Fatal("price cancellation changed/refunded twice")
			}

			// Independent rate fixtures: same actual position/scenario, a
			// visible enemy close to home vs no enemy, new Standard time.
			for _, nearby := range []bool{false, true} {
				g, p, _ := stage2Fixture(4, id)
				h := g.alive(p.hq)
				spot := g.world.center(g.world.cell(pos(h).add(vec{4, 0})))
				fixtureOpenPatch(g, pos(h), 14)
				tower := g.createAt(id, "tower", spot, false)
				tower.started = true
				ws := mineWorkers(g, id)
				for i, wid := range ws {
					w := g.alive(wid)
					a := math.Pi + float64(i-1)*.65
					at := spot.add(vec{math.Cos(a), math.Sin(a)}.scale(1.30))
					w.X, w.Y = at.x, at.y
					setOrder(w, "build", spot, tower.ID)
				}
				if nearby {
					e := g.createAt(id%4+1, "scout", pos(h).add(vec{-4, 2}), true)
					g.reveal()
					if !g.canSee(p, e) {
						t.Fatal("fixture failed to expose home threat")
					}
				}
				g.tick++
				g.fillBuckets()
				g.reveal()
				if g.localDefenceBuild(tower) {
					t.Fatal("Standard emergency multiplier is still enabled")
				}
				// Three Marten builders keep their normal 2.1 factor;
				// all autonomous buildings remain one ordinary site.
				rate := 1.
				Seconds := 20.
				if id == 1 {
					rate = 2.1
					Seconds = 16
				}
				g.stepBuildWithPower(tower, 1)
				want := rate / (Seconds * Hz)
				if math.Abs(tower.Build-want) > 1e-10 {
					t.Fatalf("Standard rate near enemy=%v: got %v want %v", nearby, tower.Build, want)
				}
			}
		})
	}
}

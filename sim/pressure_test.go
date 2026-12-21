package sim

import "testing"

func TestVisibleThreatPaysForGuardBeforePacedDefense(t *testing.T) {
	for _, style := range botProfiles {
		g := newDuels(0)
		p := g.byPlayer[2]
		p.bot.strategy = style
		p.bot.nextManeuver = 360
		p.ore = baseSpecs["guard"].Cost
		g.tick = 300
		yard := g.createAt(2, "yard", p.home.add(vec{3, 0}), true)
		foe, sc := fixtureScout(g, 7), fixtureScout(g, 2)
		foe.X, foe.Y = p.home.x, p.home.y+5
		g.reveal()
		if !g.canSee(p, foe) {
			t.Fatal("bad test setup")
		}
		g.botStep(p)
		if len(yard.queue) != 1 || yard.queue[0].kind != "guard" || p.ore != 0 || len(g.alive(p.hq).queue) != 0 {
			t.Fatal(style, "spent reserve budget on something other than a guard")
		}
		if sc.ord.kind != "" || p.bot.nextManeuver != 360 {
			t.Fatal(style, "an unconfirmed threat redirected initiative")
		}
		g.tick += 12
		g.botManeuver(p, map[string][]*actor{"scout": {sc}}, []*actor{foe}, nil)
		if sc.ord.kind != "assault" || sc.ord.target != 0 || distance(sc.ord.goal, p.home) > 7 || p.bot.nextManeuver != 360 {
			t.Fatal(style, "no bounded local answer", sc.ord.kind, sc.ord.goal)
		}
	}
}

func TestFortifiedStationKeepsGuard(t *testing.T) {
	g := newDuels(0)
	p := g.byPlayer[2]
	p.bot.strategy = "fortify"
	p.bot.sentFirstWave = true
	r := firstActor(g, 0, "relay")
	tower := g.createAt(p.ID, "tower", pos(r).add(vec{0, -3}), true)
	guard := g.createAt(p.ID, "guard", p.home.add(vec{0, 3}), true)
	sc := fixtureScout(g, p.ID)
	sc.X, sc.Y = r.X-1, r.Y
	g.tick = 1300
	g.reveal()
	g.botManeuver(p, map[string][]*actor{"scout": {sc}, "guard": {guard}, "tower": {tower}}, nil, nil)
	if guard.ord.kind != "assault" || distance(guard.ord.goal, pos(r)) > captureRadius {
		t.Fatal("abandoned forward tower despite a spare guard", guard.ord.kind, guard.ord.goal)
	}
}

func TestBotResumesUnstaffedYardWithoutPayingTwice(t *testing.T) {
	g := newDuels(0)
	p := g.byPlayer[2]
	worker := firstActor(g, 2, "worker")
	if err := g.Command(p.ID, Command{Op: "build", IDs: []int{worker.ID}, Kind: "yard", X: p.home.x + 3, Y: p.home.y}); err != nil {
		t.Fatal(err)
	}
	original := firstActor(g, 2, "yard")
	worker.HP = 0
	g.removeDead()
	g.tick = 130
	g.alive(p.hq).queue = append(g.alive(p.hq).queue, training{kind: "scout", ticks: 10000})
	g.botStep(p)
	if p.spent != baseSpecs["yard"].Cost {
		t.Fatal("paid twice")
	}
	steps(g, 250)
	if original.Build != 1 {
		t.Fatal("abandoned yard")
	}
}

func TestBotReserveRestartsBeforeYard(t *testing.T) {
	g := newDuels(0)
	p := g.byPlayer[2]
	for _, id := range mineWorkers(g, p.ID) {
		g.alive(id).HP = 0
	}
	p.ore = 8
	g.removeDead()
	p.Bot = true
	steps(g, reserveWait+12)
	h := g.alive(p.hq)
	if p.reserveGrant != 32 || p.ore != 0 || len(h.queue) != 1 || h.queue[0].kind != "worker" {
		t.Fatal("no emergency worker")
	}
	steps(g, 80)
	if firstActor(g, 2, "worker") == nil {
		t.Fatal("worker never finished")
	}
}

// At each real station, opposite equal armies must fight a symmetric
// opening, regardless of which player or physical station is selected.
func TestEightScoutContention(t *testing.T) {
	for _, m := range RadialMaps() {
		for _, f := range Catalog().Factions {
			for rotation := 0; rotation < 8; rotation++ {
				for station := 0; station < 3; station++ {
					ps := previewPlayers(8, "ffa")
					for i := range ps {
						ps[i].Faction = f.ID
					}
					g := New(Config{Map: m.ID, Players: ps, Seed: int64(rotation)})
					q := pos(g.stations[station])
					for i := range g.world.terrain {
						if distance(g.world.center(i), q) <= 4 {
							g.world.terrain[i] = '.'
						}
					}
					clear(g.world.sightCache)
					left, right := 1+rotation%8, 1+(rotation+4)%8
					a := g.createAt(left, "scout", q.add(vec{-1.2, 0}), true)
					b := g.createAt(right, "scout", q.add(vec{1.2, 0}), true)
					g.reveal()
					// Move both into the engagement range at the very same tick.
					for _, e := range []*actor{a, b} {
						if err := g.Command(e.Owner, Command{Op: "assault", IDs: []int{e.ID}, X: q.x, Y: q.y}); err != nil {
							t.Fatal(err)
						}
					}
					steps(g, 14*Hz)
					if (g.alive(a.ID) == nil) != (g.alive(b.ID) == nil) || g.byPlayer[left].score != g.byPlayer[right].score {
						t.Fatalf("unequal symmetric contest: %s/%s/%d/%d hp=%d/%d points=%d/%d", m.ID, f.ID, rotation, station, a.HP, b.HP, g.byPlayer[left].score, g.byPlayer[right].score)
					}
				}
			}
		}
	}
}

func TestFirstContactAndMovementOrders(t *testing.T) {
	for _, op := range []string{"assault", "attack"} {
		for _, swap := range []bool{false, true} {
			g := newDuels(0)
			a, b := fixtureScout(g, 2), fixtureScout(g, 7)
			if swap {
				a, b = b, a
			}
			// Mirror the same chassis to isolate movement order from asymmetric stats.
			b.spec, b.HP, b.MaxHP, b.Shield = a.spec, a.HP, a.MaxHP, a.Shield
			a.X, a.Y = 31.4, 32.5
			b.X, b.Y = 33.6, 32.5
			g.reveal()
			for _, pair := range [][2]*actor{{a, b}, {b, a}} {
				if err := g.Command(pair[0].Owner, Command{Op: op, IDs: []int{pair[0].ID}, Target: pair[1].ID, X: pair[1].X, Y: pair[1].Y}); err != nil {
					t.Fatal(err)
				}
			}
			for i := 0; i < 100 && a.HP > 0; i++ {
				g.Step()
				if a.HP != b.HP {
					t.Fatalf("%s swap=%v: asymmetric firing on tick %d, hp %d/%d", op, swap, g.tick, a.HP, b.HP)
				}
			}
			if a.HP > 0 {
				t.Fatal("did not make contact")
			}
		}
	}
	g := newDuels(0)
	a, b := fixtureScout(g, 2), fixtureScout(g, 7)
	a.X, a.Y = 31.5, 32.5
	b.X, b.Y = 32.6, 32.5
	g.reveal()
	for _, goal := range []float64{31.6, 31.0} {
		if err := g.Command(a.Owner, Command{Op: "move", IDs: []int{a.ID}, X: goal, Y: 32.5}); err != nil {
			t.Fatal(err)
		}
		g.Step()
		if b.HP != b.MaxHP || b.Shield != b.spec.Shield {
			t.Fatal("move fired on target")
		}
	}
	if err := g.Command(a.Owner, Command{Op: "stop", IDs: []int{a.ID}}); err != nil {
		t.Fatal(err)
	}
	steps(g, 3)
	if (b.HP == b.MaxHP && b.Shield == b.spec.Shield) || a.ord.kind != "" {
		t.Fatal("stationary scout did not defend itself")
	}
}

func TestShotAudienceUsesPostMovementSight(t *testing.T) {
	for _, enter := range []bool{false, true} {
		g := New(Config{Players: []Player{{ID: 1}, {ID: 2}, {ID: 3}}})
		fixtureOpenPatch(g, vec{29, 32.5}, 11)
		a, b, watcher := fixtureScout(g, 1), fixtureScout(g, 2), fixtureScout(g, 3)
		a.X, a.Y = 31.5, 32.5
		b.X, b.Y = 32.5, 32.5
		watcher.X, watcher.Y = 24.05, 32.5
		goal := 23.5
		if enter {
			watcher.X = 23.95
			goal = 24.5
		}
		g.reveal()
		if g.canSee(g.byPlayer[3], b) == enter {
			t.Fatal("bad test sight")
		}
		if err := g.Command(3, Command{Op: "move", IDs: []int{watcher.ID}, X: goal, Y: 32.5}); err != nil {
			t.Fatal(err)
		}
		g.Step()
		visible := false
		for _, event := range g.View(3).Events {
			if event.Kind == "shot" && event.Target == b.ID {
				visible = true
			}
		}
		if visible != enter || g.canSee(g.byPlayer[3], b) != enter {
			t.Fatal("audience did not match sight at firing time", enter, visible, pos(watcher))
		}
	}
}

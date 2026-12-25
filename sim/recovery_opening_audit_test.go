package sim

import "testing"

// Two fixed short actual bot openings only, same approved Standard game,
// no scripted free actors, no balance sweep or performance measurements.
// One ordinary player-style forward rally on the first paid Welts Yard
// explicitly exercises the already approved optional field assembly path.
func TestRecoveryCrossRaceActualOpenings(t *testing.T) {
	cases := []struct {
		name    string
		seed    int64
		players []Player
	}{
		{"1x1", 17, []Player{{ID: 1, Team: 1, Faction: "forge", Bot: true}, {ID: 2, Team: 2, Faction: "drift", Bot: true}}},
		{"2x2", 42, []Player{{ID: 1, Team: 1, Faction: "forge", Bot: true}, {ID: 2, Team: 1, Faction: "drift", Bot: true}, {ID: 3, Team: 2, Faction: "prism", Bot: true}, {ID: 4, Team: 2, Faction: "bastion", Bot: true}}},
	}
	for _, cfg := range cases {
		t.Run(cfg.name, func(t *testing.T) {
			g := New(Config{Expanded: true, Map: "dams", Mode: "teams", Objective: "elimination", Seed: cfg.seed, Players: cfg.players})
			var yard, scout [9]int
			var seen [9]map[int]bool
			var paid [9]int
			var assembly, brood, rally bool
			for _, p := range g.players {
				seen[p.ID] = make(map[int]bool)
				if p.ore != 180 || p.mined != 0 || p.spent != 0 || p.made != 0 {
					t.Fatal("not real baseline", p)
				}
			}
			// Ninety seconds of fixed opening, and no free resource/reveal injection.
			for range 900 {
				g.Step()
				for _, e := range g.actors {
					if e.HP <= 0 || e.Owner == 0 {
						continue
					}
					p := g.byPlayer[e.Owner]
					if e.Kind == "yard" && e.Build >= 1 && yard[e.Owner] == 0 {
						yard[e.Owner] = g.tick
						if p.Faction == "drift" && !rally {
							q := pos(e).add(g.world.middle().sub(pos(e)).unit().scale(7))
							if err := g.Command(p.ID, Command{Op: "rally", IDs: []int{e.ID}, X: q.x, Y: q.y}); err != nil {
								t.Fatal("legal paid-yard rally", err)
							}
							rally = true
						}
					}
					if e.Kind == "scout" && e.Build >= 1 && e.assemblyYard == 0 && scout[e.Owner] == 0 {
						scout[e.Owner] = g.tick
					}
					if e.assemblyYard != 0 && p.Faction == "drift" {
						assembly = true
						if e.Build >= 1 {
							t.Fatal("unfinished hull marked ready")
						}
					}
					if p.Faction == "prism" && e.Kind == "worker" && (e.ord.kind == "mine" || e.ord.kind == "mine-once" || e.ord.kind == "deliver" || e.cargo != 0) {
						t.Fatal("Iris worker mining")
					}
					for _, q := range e.queue {
						if seen[e.Owner][q.id] {
							continue
						}
						seen[e.Owner][q.id] = true
						paid[e.Owner]++
						if q.cost != g.spec(p, q.kind).Cost || q.cost <= 0 || !g.canTrain(p, e.Kind, q.kind) || e.Build < 1 {
							t.Fatal("new paid queue violates approved producer/cost gate", cfg.name, p.Faction, e.Kind, q)
						}
						if q.kind == "scout" && e.Kind != "yard" {
							t.Fatal("ordinary scout leaked into HQ", p.Faction)
						}
					}
					if e.Kind == cocoonKind && e.broodProject.id > 0 {
						brood = true
						q := e.broodProject
						if seen[e.Owner][q.id] {
							continue
						}
						seen[e.Owner][q.id] = true
						paid[e.Owner]++
						if q.cost != g.spec(p, q.kind).Cost || !g.canTrain(p, "hq", q.kind) || q.cost <= 0 || len(e.queue) > 0 {
							t.Fatal("new physical paid project illegal", q)
						}
					}
				}
				if g.over {
					break
				}
			}
			for _, p := range g.players {
				pop, cap := g.used(p.ID)
				t.Logf("%s seed%d %s: yard t%d scout t%d paid jobs%d, made%d, mined%d, spent%d, refunds%d, reserve%d, salt%d, pop%d/%d, out=%v", cfg.name, cfg.seed, p.Faction, yard[p.ID], scout[p.ID], paid[p.ID], p.made, p.mined, p.spent, p.refunded, p.reserveGrant, p.ore, pop, cap, p.out)
				if yard[p.ID] == 0 || scout[p.ID] == 0 || p.mined <= 0 || p.spent <= 0 || p.made <= 0 || paid[p.ID] == 0 {
					t.Errorf("%s did not realize actual economy/paid opening", p.Faction)
				}
				if p.ore < 0 || cap < 0 || pop < 0 {
					t.Errorf("invalid resource state %s", p.Faction)
				}
				if expect := 180 + p.mined + p.reserveGrant + p.refunded - p.spent; expect != p.ore {
					t.Errorf("%s unexpected opening ledger: calculated%d actual%d", p.Faction, expect, p.ore)
				}
			}
			if !assembly {
				t.Error("real Welts field assembly not observed")
			}
			if cfg.name == "2x2" && !brood {
				t.Error("real Ostov physical paid body not observed")
			}
		})
	}
}

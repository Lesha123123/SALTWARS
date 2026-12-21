package sim

import "testing"

func TestTeamDepositsAreOptIn(t *testing.T) {
	for _, m := range RadialMaps() {
		for seat := range starts {
			var roster []Player
			for i := 1; i <= 8; i++ {
				roster = append(roster, Player{ID: i, Team: 1 + (i-1)/4})
			}
			g := New(Config{Players: roster, Mode: "teams", Map: m.ID, Seed: int64(seat)})
			p, ally := g.byPlayer[1], g.byPlayer[2]
			w := firstActor(g, 1, "worker")
			var candidate *actor
			best := 21.
			for _, e := range g.solids {
				if e.Kind != "ore" {
					continue
				}
				if distance(pos(e), p.home) <= 10 {
					e.HP = 0
					continue
				}
				if distance(pos(e), ally.home) <= 10 && distance(pos(e), pos(w)) < best && g.canSee(p, e) {
					candidate = e
					best = distance(pos(e), pos(w))
				}
			}
			if candidate == nil {
				t.Fatalf("fixture %s %d", m.ID, seat)
			}
			g.removeDead()
			g.reveal()
			steps(g, 2)
			for _, id := range mineWorkers(g, p.ID) {
				if q := g.alive(g.alive(id).ord.target); q != nil && distance(pos(q), ally.home) <= 10 {
					t.Fatal("automatic mining moved to ally", m.ID, seat)
				}
			}
			if err := g.Command(p.ID, Command{Op: "mine", IDs: []int{w.ID}, Target: candidate.ID}); err != nil {
				t.Fatal("explicit transfer refused", err)
			}
			g.Step()
			if w.ord.kind != "mine" || w.ord.target != candidate.ID {
				t.Fatal("manual choice overwritten")
			}
			sc := fixtureScout(g, p.ID)
			sc.X, sc.Y = candidate.X+1.5, candidate.Y
			if err := g.Command(ally.ID, Command{Op: "resign"}); err != nil {
				t.Fatal(err)
			}
			if !g.canSee(p, candidate) || g.nearestOre(w, true) != candidate {
				t.Fatal("freed deposit unavailable", m.ID, seat)
			}
		}
	}
}

func TestBotRespectsAlliedMine(t *testing.T) {
	g := New(Config{Mode: "teams", Players: []Player{{ID: 1, Team: 1}, {ID: 2, Team: 1}, {ID: 3, Team: 2}, {ID: 4, Team: 2}, {ID: 5, Team: 2}, {ID: 6, Team: 2}, {ID: 7, Team: 2}, {ID: 8, Team: 2}}})
	p := g.byPlayer[1]
	p.bot.strategy = "expand"
	p.ore = 480
	g.tick = 1800
	g.createAt(1, "yard", p.home.add(vec{3, 0}), true)
	g.createAt(1, "depot", p.home.add(vec{-3, 0}), true)
	g.createAt(1, "guard", p.home.add(vec{2, 2}), true)
	g.createAt(1, "guard", p.home.add(vec{-2, 2}), true)
	g.reveal()
	g.botStep(p)
	for _, e := range g.solids {
		if e.Owner == p.ID && e.Kind == "depot" && distance(pos(e), g.byPlayer[2].home) < 10 {
			t.Fatal("bot built on allied mineral line")
		}
	}
}

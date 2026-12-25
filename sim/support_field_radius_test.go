package sim

import "testing"

func TestSupportFieldPerimeters(t *testing.T) {
	rules := StandardRules()
	for _, tc := range []struct {
		race string
		want float64
	}{{"forge", 4}, {"drift", 3}, {"prism", 4}, {BastionFaction, 0}} {
		t.Run(tc.race, func(t *testing.T) {
			r := rules.Sites[tc.race]["node"].SupportRadius
			if r != tc.want {
				t.Fatalf("published range %v, want %v", r, tc.want)
			}
			for k, s := range rules.Sites[tc.race] {
				if k != "node" && s.SupportRadius != 0 {
					t.Fatal("extraneous field", k)
				}
			}
			if r == 0 {
				return
			}
			g := New(Config{Seed: 17, Expanded: true, Map: "dams", Mode: "ffa", Objective: "elimination", Players: []Player{{ID: 1, Team: 1, Faction: tc.race}, {ID: 2, Team: 2, Faction: "forge"}}})
			q := g.world.middle().add(vec{11, 8})
			fixtureOpenPatch(g, q, 10)
			node := g.createAt(1, "node", q, true)
			u := firstActor(g, 1, "worker")
			check := func(dx float64, on bool) {
				t.Helper()
				u.X = q.x + dx
				u.Y = q.y
				u.HP = u.MaxHP - 12
				u.Shield = 0
				u.nextShield = 0
				u.haste = 0
				g.tick += Hz
				g.stepSites()
				var active bool
				switch tc.race {
				case "forge":
					active = u.HP == u.MaxHP-9
				case "prism":
					active = u.Shield == 7
				case "drift":
					active = u.haste > g.tick
				}
				if active != on {
					t.Fatalf("offset %.3f => hp %d shield %d haste %d, want active=%v", dx, u.HP, u.Shield, u.haste, on)
				}
			}
			check(r-.01, true)
			check(r, true)
			check(r+.01, false)
			node.Build = .5
			check(.7, false)
			if tc.race == "drift" {
				node.Build = 1
				node.Moving = true
				node.dest = q.add(vec{0, 3})
				check(2.6, false)
				if !node.Moving {
					t.Fatal("fixture drift node should still be moving")
				}
				node.Moving = false
				check(2.6, true)
			}
		})
	}
}

func TestNearCompleteSupportFieldNotReadyInView(t *testing.T) {
	g := New(Config{Seed: 17, Expanded: true, Map: "dams", Mode: "ffa", Objective: "elimination", Players: []Player{{ID: 1, Team: 1, Faction: "prism"}, {ID: 2, Team: 2, Faction: "forge"}}})
	q := g.world.middle().add(vec{11, 8})
	fixtureOpenPatch(g, q, 10)
	b := g.createAt(1, "node", q, true)
	w := firstActor(g, 2, "worker")
	w.X = q.x + 1
	w.Y = q.y
	g.reveal()
	check := func(id int, ready bool) {
		t.Helper()
		for _, v := range g.View(id).Entities {
			if v.ID == b.ID {
				if (v.Build >= 1) != ready {
					t.Fatalf("viewer %d: wire %.3f; actual %.5f", id, v.Build, b.Build)
				}
				return
			}
		}
		t.Fatal("expected legal view", id)
	}
	b.Build = .9999
	check(1, false)
	check(2, false)
	b.Build = 1
	check(1, true)
	check(2, true)
}

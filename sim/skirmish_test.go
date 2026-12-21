package sim

import (
	"math"
	"slices"
	"testing"
)

func testArena(fight int, roster [2]ArenaRoster) *Game {
	return NewArenaFight([2]Player{{ID: 1, Faction: "prism"}, {ID: 2, Faction: BastionFaction}}, roster, 0, fight)
}

func TestArenaEqualStockStartAndFreshNamespace(t *testing.T) {
	initial := FirstArenaRoster()
	ids := map[int]bool{}
	var before float64
	for round := 1; round <= 3; round++ {
		g := testArena(round, [2]ArenaRoster{initial, initial})
		if g == nil || len(g.actors) != 6 || g.tick != 0 || g.end != 500 || len(g.stations) > 0 || len(g.deposits) > 0 {
			t.Fatal("not a clean 25 arena")
		}
		for i, p := range g.players {
			view := g.View(p.ID)
			if view.W != 25 || view.H != 25 || view.Ore != 0 || view.Cap != 0 || len(view.Entities) != 3 || len(view.Technologies) != 0 {
				t.Fatal("economy, neutral start, or fog regressed", i, view.Ore, len(view.Entities))
			}
			for j, e := range view.Entities {
				if e.Owner != p.ID || e.Kind != initial[j] || e.HP != baseSpecs[e.Kind].HP || e.Action != "idle" || e.Cover != "" || ids[e.ID] {
					t.Fatal("unequal, stale, foreign or buffed starting actor", e)
				}
				ids[e.ID] = true
			}
			if i == 0 {
				if round > 1 && math.Abs(p.home.x+before-25) > 1e-8 {
					t.Fatal("sides not swapped", before, p.home)
				}
				before = p.home.x
			}
		}
		for j := range initial {
			a, b := g.actors[j], g.actors[j+len(initial)]
			if math.Abs(a.X+b.X-25) > 1e-8 || math.Abs(a.Y+b.Y-25) > 1e-8 || a.spec.Speed != b.spec.Speed || a.spec.Sight != b.spec.Sight {
				t.Fatal("mirrored placement or effects mismatch")
			}
		}
	}
}

func TestArenaNoInflatedTimeoutOrPosthumousWinner(t *testing.T) {
	one := FirstArenaRoster()
	for _, test := range []struct {
		name      string
		dead      []int
		tick, win int
		reason    string
	}{
		{"waits", nil, 499, 0, ""},
		{"timeout even with more HP", nil, 500, 0, "timeout"},
		{"elimination on the last tick", []int{2}, 500, 1, "eliminated"},
		{"simultaneous loss", []int{1, 2}, 500, 0, "double"},
	} {
		t.Run(test.name, func(t *testing.T) {
			g := testArena(1, [2]ArenaRoster{one, one})
			for _, e := range g.actors {
				if slices.Contains(test.dead, e.Owner) {
					e.HP = 0
				} else if e.Owner == 2 {
					e.HP = 1
				} // adjudication fixture, not played evidence
			}
			g.tick = test.tick - 1
			g.Step()
			w, r, _ := g.ArenaOutcome()
			if g.over != (test.reason != "") || w != test.win || r != test.reason {
				t.Fatal(w, r, g.over)
			}
		})
	}
}

func TestArenaSameEconomicsAndCommandsCannotCrossBoundary(t *testing.T) {
	initial := FirstArenaRoster()
	g := testArena(1, [2]ArenaRoster{initial, initial})
	unit := g.actors[0]
	right := g.actors[len(initial)]
	for _, c := range []Command{
		{Op: "move", IDs: []int{right.ID}, X: 10, Y: 11},
		{Op: "attack", IDs: []int{unit.ID}, Target: right.ID},
		{Op: "build", IDs: []int{unit.ID}, Kind: "yard", X: 10, Y: 11},
		{Op: "train", IDs: []int{unit.ID}, Kind: "guard"},
		{Op: "tech", Kind: "interception"},
		{Op: "mine", IDs: []int{unit.ID}, Target: right.ID},
		{Op: "resign"},
	} {
		if g.Command(1, c) == nil {
			t.Fatal("raw arena order unexpectedly accepted", c)
		}
	}
	fixedIssue(t, g, 1, Command{Op: "move", IDs: []int{unit.ID}, X: 10.5, Y: 11.5})
	fixedUntil(t, g, 120, "real ordinary step", func() bool { return distance(pos(unit), vec{10.5, 11.5}) < 1.3 })
	recon, _ := initial.Swap("recon")
	line, _ := recon.Swap("line")
	back, _ := line.Swap("recon")
	if recon != (ArenaRoster{"pulse", "guard", "heavy"}) || back != (ArenaRoster{"scout", "interceptor", "heavy"}) || !line.valid() {
		t.Fatal("roster is not exactly one slot from the last roster", recon, line, back)
	}
}

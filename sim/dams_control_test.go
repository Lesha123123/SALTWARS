package sim

import "testing"

func TestDamsEqualControlPaidLegitimateFinal(t *testing.T) {
	for _, n := range []int{2, 4} {
		g := fixedGame(damsMap, "control", n, 0)
		p := g.byPlayer[1]
		m := g.world.middle()
		shore := -1.
		if p.home.x > m.x {
			shore = 1
		}
		before := string(g.world.terrain)
		for range 2 {
			fixedIssue(t, g, 1, Command{Op: "train", IDs: []int{p.hq}, Kind: "scout"})
		}
		fixedUntil(t, g, 320, "two paid scouts", func() bool { return p.made >= 2 })
		var scouts []*actor
		for _, e := range g.actors {
			if e.Owner == 1 && e.Kind == "scout" {
				scouts = append(scouts, e)
			}
		}
		for i, u := range scouts {
			by := -13.
			if i == 1 {
				by = 13
			}
			fixedDrive(t, g, u, "known banks and approach", m.add(vec{shore * 20, by}), m.add(vec{0, by + 1}))
			point := g.stations[i]
			fixedUntil(t, g, 150, "paid scout claims point", func() bool { return point.Owner == 1 })
			if i == 0 {
				for g.tick%Hz != 0 {
					g.Step()
				}
				s := p.score
				for range 2 * Hz {
					g.Step()
				}
				if p.score-s != 4 {
					t.Fatalf("north alone gave %d, want 4 in two seconds", p.score-s)
				}
			}
		}
		for g.tick%Hz != 0 {
			g.Step()
		}
		score := p.score
		for range 3 * Hz {
			g.Step()
		}
		if p.score-score != 12 || string(g.world.terrain) != before || g.world.passOpen {
			t.Fatalf("simultaneous holdings not equal 4/s, or terrain changed: %d", p.score-score)
		}
		fixedUntil(t, g, 4200, "real 1350-point win without common center or altered score", g.Ended)
		if g.winner != 1 || g.reason != "Победа по очкам ретрансляторов" || p.score < relayGoal || g.tick >= g.end {
			t.Fatalf("not a points win: %d %s %d %d", g.winner, g.reason, p.score, g.tick)
		}
		t.Logf("%d live seats: both paid scouts, +4/s, %d points on t%d, terrain exact", n, p.score, g.tick)
	}
}

func TestDamsControlLegalPaidTaranOnBothFronts(t *testing.T) {
	for _, seed := range []int64{0, 1} {
		g := fixedGame(damsMap, "control", 4, seed)
		m := g.world.middle()
		p := g.byPlayer[1]
		shore := -1.
		if p.home.x > m.x {
			shore = 1
		}
		h := fixedTrainHeavy(t, g, 1)
		for i, dy := range []float64{-13, 13} {
			fixedDrive(t, g, h, "ordinary Taran, each shore", m.add(vec{shore * 20, dy}), m.add(vec{0, dy + 1}))
			s := g.stations[i]
			fixedUntil(t, g, 150, "legitimate Taran capture", func() bool { return s.Owner == 1 })
			t.Logf("mirrored seed=%d point=%d t%d xy=%v", seed, i, g.tick, pos(h))
			fixedDrive(t, g, h, "return to own shore", m.add(vec{shore * 20, dy}))
		}
	}
}

package sim

import "testing"

func TestBotPacedHomeDefenseRechecksFogAndLimitsDispatch(t *testing.T) {
	for _, threats := range []int{1, 2} {
		g := newDuels(0)
		p := g.byPlayer[2]
		p.Bot = true
		p.bot.nextManeuver = 950
		// Isolated specification fixture; not presented as a stock/live battle.
		var soldiers []*actor
		for i := range 3 {
			soldiers = append(soldiers, g.createAt(p.ID, "guard", p.home.add(vec{2, float64(i-1) * 1.3}), true))
		}
		front := g.createAt(p.ID, "guard", p.home.add(vec{12, 0}), true)
		front.ord = order{kind: "assault", goal: p.home.add(vec{14, 0})}
		soldiers = append(soldiers, front)
		var foes []*actor
		for i := range threats {
			foes = append(foes, g.createAt(7, "scout", p.home.add(vec{4, float64(i) * 1.4}), true))
		}
		person := pos(foes[0])
		check := func(tick int) {
			g.tick = tick
			g.reveal()
			g.botCheckHomeContacts()
		}
		orders := func() int {
			n := 0
			for _, e := range soldiers[:3] {
				if e.ord.kind != "" {
					n++
					if e.ord.kind != "assault" || e.ord.target != 0 || distance(e.ord.goal, p.home) > 7 {
						t.Fatal("unbounded defense", e.ord.kind, e.ord.goal)
					}
				}
			}
			if front.ord.goal != p.home.add(vec{14, 0}) {
				t.Fatal("frontline hijacked")
			}
			return n
		}
		check(300)
		g.botHomeDefense(p, soldiers, foes)
		if orders() != 0 {
			t.Fatal("instant replan")
		}
		if threats == 1 {
			// Simulate an intermediate hidden cell without a botStep.
			// It must reset the timer even if the same ID returns before the next sample.
			foes[0].X, foes[0].Y = g.byPlayer[7].home.x, g.byPlayer[7].home.y
			check(306)
			if g.canSee(p, foes[0]) || p.bot.homeContacts[0].id != 0 {
				t.Fatal("visible clock survived true loss of sight")
			}
			foes[0].X, foes[0].Y = person.x, person.y
			check(312)
			g.botHomeDefense(p, soldiers, foes)
			if orders() != 0 {
				t.Fatal("old sight reused")
			}
			check(324)
		} else {
			check(312)
		}
		g.botHomeDefense(p, soldiers, foes)
		if orders() != threats {
			t.Fatal("wrong local response size", threats, orders())
		}
		for _, a := range foes {
			a.X, a.Y = g.byPlayer[7].home.x, g.byPlayer[7].home.y
		}
		check(g.tick + 1)
		for _, e := range soldiers[:3] {
			// The shared assault engine cannot track a hidden target after the reveal.
			g.prepareAssault(e)
			if e.contactReady {
				t.Fatal("chased hidden foe")
			}
		}
		if orders() != threats || p.bot.nextManeuver != 950 {
			t.Fatal("defense reset global initiative")
		}
	}
}

func TestBotPacedInitiativeOneThenAtMostTwo(t *testing.T) {
	for _, n := range []int{2, 4} {
		var players []Player
		for i := 1; i <= n; i++ {
			players = append(players, Player{ID: i, Bot: i == 2})
		}
		g := New(Config{Players: players})
		p := g.byPlayer[2]
		p.bot.strategy = "rush"
		var scouts []*actor
		for i := range 4 {
			scouts = append(scouts, g.createAt(p.ID, "scout", p.home.add(vec{3, float64(i - 1)}), true))
		}
		u := map[string][]*actor{"scout": scouts}
		at := 275 + 16*botScheduleSlot(g.seed, p.ID)
		count := func() int {
			n := 0
			for _, e := range scouts {
				if e.ord.kind != "" {
					n++
				}
			}
			return n
		}
		g.tick = at - 1
		g.botManeuver(p, u, nil, nil)
		if count() != 0 {
			t.Fatal("premature launch")
		}
		g.tick = at
		g.botManeuver(p, u, nil, nil)
		if count() != 1 {
			t.Fatal("opening budget circumvented")
		}
		active := scouts[0].ord.goal
		g.tick = at + 99
		g.botManeuver(p, u, nil, nil)
		if count() != 1 {
			t.Fatal("next wave too early")
		}
		g.tick = at + 100
		g.botManeuver(p, u, nil, nil)
		if count() != 3 || active != scouts[0].ord.goal {
			t.Fatal("next wave not capped or active route replaced", count())
		}
	}
}

func TestBotLateHQReadinessUsesExistingOrdinaryThresholds(t *testing.T) {
	for _, objective := range []string{"elimination", "control"} {
		g := New(Config{Map: "dams", Mode: "teams", Objective: objective, Players: []Player{
			{ID: 1, Team: 1}, {ID: 2, Team: 1}, {ID: 3, Team: 2, Bot: true}, {ID: 4, Team: 2, Bot: true},
		}})
		p := g.byPlayer[4]
		if p.bot.strategy != "rush" || p.bot.training {
			t.Fatal("not a stock rush seat")
		}
		if objective == "elimination" {
			g.tick = 649
			if g.botHQPressureReady(p, 1, 4) {
				t.Fatal("premature elimination rush")
			}
			g.tick = 650
			if !g.botHQPressureReady(p, 1, 4) || g.botHQPressureReady(p, 1, 3) || g.botHQPressureReady(p, -1, 4) {
				t.Fatal("existing elimination readiness not preserved")
			}
			continue
		}
		h := g.alive(g.byPlayer[1].hq)
		g.tick = 1500
		if g.canSee(p, h) || g.botHQPressureReady(p, 1, 7) {
			t.Fatal("Control rush against hidden HQ")
		}
		g.createAt(p.ID, "scout", pos(h).add(vec{0, 3}), true)
		g.reveal()
		if !g.canSee(p, h) || !g.botHQPressureReady(p, 1, 7) || g.botHQPressureReady(p, 1, 6) {
			t.Fatal("legitimate Control readiness not preserved")
		}
		g.tick = 1499
		if g.botHQPressureReady(p, 1, 7) {
			t.Fatal("premature Control rush")
		}
	}
}

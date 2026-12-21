package sim

import (
	"math"
	"testing"
)

func TestTeamArenaBotStockOrdersReachAndFight(t *testing.T) {
	for humans := 1; humans <= 3; humans++ {
		for _, seed := range []int64{20, 21} {
			players := [4]Player{{ID: 1, Team: 1}, {ID: 2, Team: 2}, {ID: 3, Team: 1}, {ID: 4, Team: 2}}
			var rosters [4]ArenaRoster
			for i := range players {
				players[i].Bot = i >= humans
				rosters[i] = FirstArenaRoster()
			}
			g := NewTeamArenaFight(players, rosters, [4]bool{}, seed, 1)
			if g == nil {
				t.Fatal(humans, seed, "no arena")
			}
			start, earliest, damage := map[int]vec{}, 0, 0
			for _, a := range g.actors {
				start[a.ID] = pos(a)
			}
			went := map[int]bool{}
			for g.tick < 500 && !g.over {
				g.Step()
				for _, a := range g.actors {
					if g.byPlayer[a.Owner].Bot && math.Abs(a.X-start[a.ID].x) > 3 {
						went[a.Owner] = true
						if earliest == 0 {
							earliest = g.tick
						}
					}
					if !g.byPlayer[a.Owner].Bot && a.HP < a.spec.HP && damage == 0 {
						damage = g.tick
					}
				}
			}
			if len(went) != 4-humans || earliest == 0 || damage == 0 {
				t.Fatal(humans, seed, went, earliest, damage)
			}
			t.Logf("humans=%d bots=%d seed=%d moved=%d first-advance=t%d visible-human-damage=t%d end=t%d", humans, 4-humans, seed, len(went), earliest, damage, g.tick)
		}
	}
}

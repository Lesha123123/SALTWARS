package sim

import (
	"math"
	"testing"
)

func humanTeamArena(f int) *Game {
	r := FirstArenaRoster()
	return NewTeamArenaFight([4]Player{{ID: 1, Team: 1, Faction: "prism"}, {ID: 2, Team: 2, Faction: BastionFaction}, {ID: 3, Team: 1}, {ID: 4, Team: 2}},
		[4]ArenaRoster{r, r, r, r}, [4]bool{}, 3, f)
}

func TestTeamArenaStockSightMirrorsAndCommandFence(t *testing.T) {
	g := humanTeamArena(1)
	other := humanTeamArena(2)
	if g == nil || g.world.width() != 33 || g.end != 500 || len(g.actors) != 12 || len(g.deposits) != 0 || len(g.stations) != 0 {
		t.Fatal("bad four-seat arena")
	}
	if len(other.actors) != 12 {
		t.Fatal("bad next round")
	}
	v := g.View(1)
	ally := g.View(3)
	if v.Fog != ally.Fog || v.Ore != 0 || v.Cap != 0 || len(v.Technologies) != 0 || len(v.Entities) != 6 {
		t.Fatal("shared sight private economy regression", len(v.Entities))
	}
	for _, e := range v.Entities {
		if e.Owner == 2 || e.Owner == 4 {
			t.Fatal("enemy leaked before movement")
		}
		if e.Owner == 3 && (e.Action != "" || e.Target != 0 || e.DX != 0) {
			t.Fatal("ally's private order leaked")
		}
	}
	for _, p := range g.players {
		next := other.byPlayer[p.ID]
		if math.Abs(p.home.x+next.home.x-33) > 1e-8 || math.Abs(p.home.y+next.home.y-33) > 1e-8 {
			t.Fatal("round sides not reflected")
		}
	}
	for _, e := range g.actors {
		if e.spec.HP != baseSpecs[e.Kind].HP || e.spec.Speed != baseSpecs[e.Kind].Speed || other.alive(e.ID) != nil {
			t.Fatal("faction bonus or previous actor id survived")
		}
	}
	friend := fixedActor(g, 3, "guard")
	if g.Command(1, Command{Op: "move", IDs: []int{friend.ID}, X: 10, Y: 9}) == nil {
		t.Fatal("accepted ally order")
	}
	mine := fixedActor(g, 1, "scout")
	dy := 9.5
	if mine.Y > 16.5 {
		dy = 23.5
	}
	fixedDrive(t, g, mine, "ordinary land route of arena scout", vec{16.5, dy})
}

func TestTeamArenaSimultaneousTimeoutAndIndividualDeparture(t *testing.T) {
	g := humanTeamArena(1)
	g.RemoveTeamArenaSquad(1)
	if g.Ended() || fixedActor(g, 3, "guard") == nil || fixedActor(g, 1, "guard") != nil || len(g.actors) != 9 {
		t.Fatal("one exit removed an ally or ended an active side")
	}
	for _, ev := range g.byPlayer[1].events {
		if ev.Kind == "loss" {
			t.Fatal("fictitious HQ loss")
		}
	}
	fixedUntil(t, g, 500, "neutral timer with uneven living HP", g.Ended)
	if w, r, k := g.ArenaOutcome(); w != 0 || r != "timeout" || k != 500 {
		t.Fatal(w, r, k)
	}
	g = humanTeamArena(1)
	for _, e := range g.actors {
		e.HP = 0
	} // Explicit adjudication fixture, not played proof.
	g.Step()
	if w, r, _ := g.ArenaOutcome(); w != 0 || r != "double" {
		t.Fatal(w, r)
	}
}

func TestTeamArenaOrdinaryExposureBothLanes(t *testing.T) {
	p := [4]Player{{ID: 1, Team: 1}, {ID: 2, Team: 2}, {ID: 3, Team: 2}, {ID: 4, Team: 1}}
	keep := FirstArenaRoster()
	swap, _ := keep.Swap("recon")
	line, _ := keep.Swap("line")
	for _, seed := range []int64{0, 1} {
		for fight := 1; fight <= 2; fight++ {
			rosters := [4]ArenaRoster{keep, keep, keep, keep}
			if fight == 2 {
				rosters[0], rosters[1] = swap, line
			}
			g := NewTeamArenaFight(p, rosters, [4]bool{}, seed, fight)
			for _, per := range g.players {
				if per.Team != 1 {
					continue
				}
				var ids []int
				for _, e := range g.actors {
					if e.Owner == per.ID {
						ids = append(ids, e.ID)
					}
				}
				fixedIssue(t, g, per.ID, Command{Op: "hold", IDs: ids})
			}
			for slot := range keep {
				var exposed []int
				for i, per := range g.players {
					if per.Team != 2 {
						continue
					}
					e := fixedActor(g, per.ID, rosters[i][slot])
					if e == nil {
						t.Fatal("missing legal staged body")
					}
					behind := 4.5
					if per.home.x < 16.5 {
						behind = 28.5
					}
					fixedIssue(t, g, per.ID, Command{Op: "move", IDs: []int{e.ID}, X: behind, Y: per.home.y})
					exposed = append(exposed, e.ID)
				}
				fixedUntil(t, g, 230, "normal scoped exposure on both lanes", func() bool {
					return g.alive(exposed[0]) == nil && g.alive(exposed[1]) == nil
				})
				t.Logf("seed%d battle%d group exposure %d at t%d", seed, fight, slot, g.tick)
			}
			w, r, k := g.ArenaOutcome()
			if w != 1 || r != "eliminated" || k >= 500 {
				for _, e := range g.actors {
					t.Log(e.Owner, e.Kind, e.HP, pos(e))
				}
				t.Fatalf("no ordinary win under both real exposures seed=%d fight=%d: %d %s %d", seed, fight, w, r, k)
			}
		}
	}
}

package sim

import (
	"fmt"
	"math"
	"testing"
)

func centeredQuarter(v vec, turns int) vec {
	for i := 0; i < turns; i++ {
		v = vec{-v.y, v.x}
	}
	return v
}

func stoppedRoster(t *testing.T, mapID string, seed int64) *Game {
	t.Helper()
	g := New(Config{Map: mapID, Mode: "ffa", Minutes: 15, Seed: seed, Players: []Player{
		{ID: 1, Faction: "forge"}, {ID: 2, Faction: "forge"},
	}})
	for _, p := range g.players {
		var workers []int
		for _, e := range g.actors {
			if e.Owner == p.ID && e.Kind == "worker" {
				workers = append(workers, e.ID)
			}
		}
		if err := g.Command(p.ID, Command{Op: "stop", IDs: workers}); err != nil {
			t.Fatal(err)
		}
	}
	return g
}

func TestOccupiedProductionExitRotates(t *testing.T) {
	for _, mapID := range []string{"ring", "delta"} {
		for start := 0; start < 2; start++ {
			t.Run(fmt.Sprintf("%s/%d", mapID, start), func(t *testing.T) {
				var want vec
				for turns := 0; turns < 4; turns++ {
					g := stoppedRoster(t, mapID, int64(start+2*turns))
					hq := g.alive(g.byPlayer[1].hq)
					a := pos(hq)
					d := g.world.middle().sub(a).unit()
					preferred := a.add(d.scale(hq.spec.Radius + .65))
					if g.clearAt(preferred, baseSpecs["scout"].Radius, 0, true) {
						t.Fatal("fixture does not exercise fallback")
					}
					if err := g.Command(1, Command{Op: "train", IDs: []int{hq.ID}, Kind: "scout"}); err != nil {
						t.Fatal(err)
					}
					firstStart := g.nextID[1]
					for i := 0; i < int(baseSpecs["scout"].Seconds*Hz+.5); i++ {
						g.Step()
					}
					if len(hq.queue) != 0 || g.nextID[1] != firstStart+1 {
						t.Fatalf("queue did not release on time from crowded exit: turn=%d", turns)
					}
					last := g.actors[len(g.actors)-1]
					if last.Owner != 1 || last.Kind != "scout" || last.Build != 1 || last.HP != last.MaxHP {
						t.Fatal("unexpected trained unit")
					}
					got := pos(last).sub(a)
					if turns == 0 {
						want = got
					}
					if d := centeredQuarter(want, turns).sub(got).len2(); d > 1e-16 {
						t.Errorf("turn=%d: paid exit displacement %+v, expected %+v", turns, got, centeredQuarter(want, turns))
					}
				}
			})
		}
	}
}

func TestTrainingQueueWaitsForClearExit(t *testing.T) {
	// Freeze the two normal armies and obstruct every search ring with
	// neutral fixture buildings. Waiting must not charge twice or lose the
	// reservation. Once the blockers are removed, it uses the normal exit.
	g := stoppedRoster(t, "ring", 0)
	p := g.byPlayer[1]
	hq := g.alive(p.hq)
	a := pos(hq)
	inward := g.world.middle().sub(a).unit()
	preferred := a.add(inward.scale(hq.spec.Radius + .65))
	// Original idle workers overlap the preferred point of the HQ.
	// Put them aside before blocking the exit so this also checks that
	// the original unobstructed point is unchanged.
	for k, e := range g.actors {
		if e.Owner == 1 && e.spec.Speed > 0 {
			z := a.add(vec{float64(k%4)*.52 - .8, -3.4})
			e.X, e.Y = z.x, z.y
		}
	}
	if !g.clearAt(preferred, baseSpecs["scout"].Radius, 0, true) {
		t.Fatal("preferred exit not clear in the resumed fixture")
	}
	var blockers []*actor
	for dy := -4; dy <= 4; dy++ {
		for dx := -4; dx <= 4; dx++ {
			if float64(dx*dx+dy*dy) <= math.Pow(4.3, 2) {
				blockers = append(blockers, g.createAt(0, "ore", a.add(vec{float64(dx), float64(dy)}), true))
			}
		}
	}
	before := p.ore
	if err := g.Command(1, Command{Op: "train", IDs: []int{hq.ID}, Kind: "scout"}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < (1+int(baseSpecs["scout"].Seconds))*Hz; i++ {
		g.Step()
	}
	if n, _ := g.used(1); n != 4 || p.made != 0 || len(hq.queue) != 1 ||
		hq.queue[0].done != hq.queue[0].ticks || before-p.ore != baseSpecs["scout"].Cost {
		t.Fatal("blocked queue lost its reservation, made a unit or charged twice")
	}
	for _, b := range blockers {
		b.HP = 0
	}
	g.removeDead()
	g.Step()
	if n, _ := g.used(1); n != 4 || p.made != 1 || len(hq.queue) != 0 ||
		before-p.ore != baseSpecs["scout"].Cost || distance(pos(g.actors[len(g.actors)-1]), preferred) > 1e-9 {
		t.Fatal("cleared exit did not resume at the normal location and price")
	}
}

package sim

import (
	"sort"
	"testing"
	"time"
)

// Synthetic dispatch saturation: 288 workers try to load in the same tick.
// This is not a match FPS/RTT claim. It checks the scheduler and times just
// dispatch, not world steps, views, rendering or delivery.
func TestDepotPlannerBudgetEightByThirtySix(t *testing.T) {
	var players []Player
	for id := 1; id <= 8; id++ {
		players = append(players, Player{ID: id, Team: 1 + id%2, Faction: "forge"})
	}
	g := New(Config{Map: "delta", Mode: "teams", Objective: "elimination", Seed: 83071, Players: players})
	for _, p := range g.players {
		spawn := p.home.add(g.world.middle().sub(p.home).unit().scale(4))
		point := g.freeSpot(spawn, "depot", p.hq, false)
		g.createAt(p.ID, "depot", point, true)
		for j := 3; j < 36; j++ {
			q := g.freeSpot(spawn, "worker", p.hq, false)
			g.createAt(p.ID, "worker", q, true)
		}
	}
	g.reveal()
	var workers []*actor
	for _, a := range g.actors {
		if a.Kind == "worker" {
			workers = append(workers, a)
		}
	}
	if len(workers) != 288 {
		t.Fatal("profile does not have 8×36", len(workers))
	}
	times := make([]time.Duration, 0, 48)
	sameTickBase := make([]time.Duration, 0, 48)
	for trial := 0; trial < 48; trial++ {
		g.pathPlans, g.depotPlans = 0, 0
		at := time.Now()
		for j := range workers {
			g.nearestDrop(workers[(trial*7+j)%len(workers)])
		}
		sameTickBase = append(sameTickBase, time.Since(at))
		at = time.Now()
		for j := range workers {
			e := workers[(trial*7+j)%len(workers)]
			e.cargo = 6
			e.returnTrip = cargoTrip{}
			resetRoute(&e.ord)
			g.beginTeamCargo(e, g.byPlayer[e.Owner])
		}
		times = append(times, time.Since(at))
		if g.depotPlans != 4 || g.pathPlans != g.depotPlans {
			t.Fatal("oversubscribed/empty synthetic plan wave", trial, g.depotPlans, g.pathPlans)
		}
		for _, e := range workers {
			if !e.returnTrip.enabled || e.returnTrip.id == 0 {
				t.Fatal("active worker stalled waiting for budget", e.ID)
			}
		}
	}
	g.pathPlans, g.depotPlans = pathPlansPerTick-1, 0
	for _, a := range workers {
		g.beginTeamCargo(a, g.byPlayer[a.Owner])
	}
	if g.pathPlans != pathPlansPerTick || g.depotPlans != 1 {
		t.Fatal("new search ran outside the previous budget", g.depotPlans, g.pathPlans)
	}
	sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })
	sort.Slice(sameTickBase, func(i, j int) bool { return sameTickBase[i] < sameTickBase[j] })
	t.Logf("synthetic 8x36 simultaneous dispatch: 4/42 searches × ≤%d; at 41 spent only one runs, 287 use own; p50/p95 current = %s/%s, legacy nearestDrop scans = %s/%s; wall time of dispatch only",
		pathExpandedLimit, times[24], times[44], sameTickBase[24], sameTickBase[44])
}

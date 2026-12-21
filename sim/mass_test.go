package sim

import (
	"encoding/json"
	"os"
	"sort"
	"testing"
	"time"
)

func TestMassView(t *testing.T) {
	if os.Getenv("KALD_MASS") == "" {
		t.Skip("manual server load test")
	}
	var players []Player
	for id := 1; id <= 8; id++ {
		players = append(players, Player{ID: id, Team: id, Faction: []string{"forge", "drift", "prism", "bastion"}[(id-1)%4]})
	}
	g := New(Config{Map: "delta", Mode: "ffa", Objective: "control", Minutes: 10, Players: players, Seed: 731})
	mid := g.world.middle()
	for _, p := range g.players {
		for j := 3; j < 36; j++ {
			spawn := p.home.add(mid.sub(p.home).unit().scale(6))
			e := g.createAt(p.ID, "scout", g.freeSpot(spawn, "scout", p.hq, false), true)
			setOrder(e, "assault", mid, 0)
		}
	}
	g.reveal()
	var times []time.Duration
	peak := 0
	for i := 0; i < 220; i++ {
		start := time.Now()
		g.Step()
		for id := 1; id <= 8; id++ {
			v := g.View(id)
			if len(v.Entities) > peak {
				peak = len(v.Entities)
			}
			if _, err := json.Marshal(v); err != nil {
				t.Fatal(err)
			}
		}
		times = append(times, time.Since(start))
	}
	sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })
	t.Log("288 starting units, simulation + eight personal views and JSON; peak visible entities", peak, "p50", times[109], "p95", times[208], "max", times[219])
}

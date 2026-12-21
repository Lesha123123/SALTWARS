package sim

import (
	"fmt"
	"os"
	"strconv"
	"sync"
	"testing"
)

func TestMatrix(t *testing.T) {
	if os.Getenv("RUN_MATRIX") == "" {
		t.Skip("manual simulation")
	}
	start, _ := strconv.Atoi(os.Getenv("OFFSET"))
	count, _ := strconv.Atoi(os.Getenv("COUNT"))
	if count <= 0 {
		count = 8
	}
	var wg sync.WaitGroup
	fs := []string{"forge", "drift", "prism", "bastion"}
	for i, a := range fs {
		for _, b := range fs[i+1:] {
			if only := os.Getenv("ONLY"); only != "" && only != a && only != b {
				continue
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				for n := start; n < start+count; n++ {
					for flip := 0; flip < 2; flip++ {
						x, y := a, b
						if flip == 1 {
							x, y = y, x
						}
						cfg := Config{Players: []Player{{ID: 1, Team: 1, Faction: x, Bot: true}, {ID: 2, Team: 2, Faction: y, Bot: true}}, Map: []string{"delta", "ring"}[n%2], Objective: "control", Minutes: 10, Seed: int64(n*521 + 24)}
						g := New(cfg)
						for !g.over && g.tick < 6000 {
							g.Step()
						}
						if !g.over {
							t.Error("timeout")
						}
						fmt.Println("MATCH", n, cfg.Map, x, y, g.winner, g.tick, g.byPlayer[1].score, g.byPlayer[2].score)
					}
				}
			}()
		}
	}
	wg.Wait()
}

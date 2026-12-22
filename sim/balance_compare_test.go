package sim

import (
	"os"
	"testing"
)

// Run paired matches with SALTWARS_BALANCE=1 go test ./sim -run TestPairedBalance -v
func TestPairedBalance(t *testing.T) {
	if os.Getenv("SALTWARS_BALANCE") != "1" {
		t.Skip("optional match comparison")
	}
	fs := []string{"forge", "drift", "prism", "bastion"}
	for m, id := range []string{"ring", "delta", "reservoir"} {
		for i, a := range fs {
			for j, b := range fs {
				if i == j {
					continue
				}
				t.Run(id+a+b, func(t *testing.T) {
					t.Parallel()
					c := liveBoard(id, 2)
					c.Seed = int64(11 + m*9)
					c.Minutes = 15
					c.Players[0].Faction = a
					c.Players[1].Faction = b
					for k := range c.Players {
						c.Players[k].Bot = true
					}
					g := New(c)
					g.byPlayer[1].bot.strategy = g.byPlayer[2].bot.strategy
					for k := 0; k < 9000 && !g.over; k++ {
						g.Step()
					}
					t.Log("result", id, a, b, g.tick, g.winner, g.byPlayer[1].mined, g.byPlayer[2].mined)
				})
			}
		}
	}
}

package sim

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"
)

// This same file runs on the frozen maps source and on its Bastion branch.
// No offers or actors for the fourth faction are used in this regression.
func TestLegacyFactionContinuityDigest(t *testing.T) {
	for _, id := range []string{"ring", "delta", "quarry", "dams"} {
		for _, seed := range []int64{0, 1536} {
			t.Run(fmt.Sprintf("%s/%d", id, seed), func(t *testing.T) {
				g := New(Config{Map: id, Mode: "teams", Objective: "elimination", Seed: seed, Players: []Player{
					{ID: 1, Team: 1, Faction: "forge"}, {ID: 2, Team: 2, Faction: "drift"},
					{ID: 3, Team: 1, Faction: "prism"}, {ID: 4, Team: 2, Faction: "forge", Bot: true},
				}})
				hash := sha256.New()
				log := json.NewEncoder(hash)
				var yards [4]int
				for i := 1; i <= 3; i++ {
					h := g.alive(g.byPlayer[i].hq)
					fixedIssue(t, g, i, Command{Op: "train", IDs: []int{h.ID}, Kind: headquartersChoice(g.byPlayer[i].Faction)})
				}
				logState := func() {
					t.Helper()
					for i := 1; i <= 4; i++ {
						if err := log.Encode(g.View(i)); err != nil {
							t.Fatal(err)
						}
					}
				}
				logState()
				for i := 1; i <= 620; i++ {
					g.Step()
					if i == 226 {
						for seat := 1; seat <= 3; seat++ {
							p := g.byPlayer[seat]
							spot := p.home.add(g.world.middle().sub(p.home).unit().scale(3.5))
							yards[seat] = fixedBuild(t, g, fixedActor(g, seat, "worker"), "yard", spot, 3).ID
						}
					}
					if i == 430 {
						for seat := 1; seat <= 3; seat++ {
							p := g.byPlayer[seat]
							yard := g.alive(yards[seat])
							if yard == nil || yard.Build != 1 {
								t.Fatal("ordinary yard unfinished", seat, id)
							}
							fixedIssue(t, g, seat, Command{Op: "train", IDs: []int{yard.ID}, Kind: g.factionTraining(p, "yard")})
						}
					}
					if i%5 == 0 {
						logState()
					}
				}
				t.Logf("LEGACY %s %d %x", id, seed, hash.Sum(nil))
			})
		}
	}
}

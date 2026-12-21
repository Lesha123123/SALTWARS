package sim

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"testing"
)

// This file is run verbatim on the accepted source by Go overlay. It never
// references allied-depot internal state and logs only real map positions,
// authoritative credits, and ticks in the conserved load interval.
func pairedStopForCargo(t *testing.T, g *Game, p *playerState) {
	t.Helper()
	var ids []int
	for _, a := range g.actors {
		if a.Owner == p.ID && a.Kind == "worker" && a.HP > 0 {
			ids = append(ids, a.ID)
		}
	}
	if len(ids) > 0 {
		fixedIssue(t, g, p.ID, Command{Op: "stop", IDs: ids})
	}
}

func pairedPhysicalDelivery(t *testing.T, id string, seat int, front float64) (loaded, delivered int) {
	t.Helper()
	g := fixedGame(id, "elimination", 4, 0)
	m := g.world.middle()
	p := g.byPlayer[seat]
	var ally *playerState
	for _, v := range g.players {
		if v.ID != seat && v.Team == p.Team {
			ally = v
			break
		}
	}
	side := math.Copysign(1, p.home.x-m.x)
	builder := fixedActor(g, ally.ID, "worker")
	carrier := fixedActor(g, p.ID, "worker")
	var patch, site, loadAt vec
	if id == quarryMap {
		patch, site, loadAt = m.add(vec{0, 1}), m.add(vec{side * 4, 5}), m.add(vec{side * 2, 2})
		fixedDrive(t, g, builder, "allied paid quarry construction", m.add(vec{side * 18, 1}), m.add(vec{side * 8, 1}), m.add(vec{side * 5, 4}))
		fixedDrive(t, g, carrier, "same shore miner", m.add(vec{side * 18, 1}), m.add(vec{side * 8, 1}), loadAt)
	} else {
		patch, site, loadAt = m.add(vec{0, front * 17}), m.add(vec{side * 4, front * 19}), m.add(vec{side * 2, front * 17})
		fixedDrive(t, g, builder, "allied paid dam depot", m.add(vec{side * 20, front * 17}), m.add(vec{side * 9, front * 17}), m.add(vec{side * 5, front * 18}))
		fixedDrive(t, g, carrier, "same dam from own rear", m.add(vec{side * 20, front * 17}), m.add(vec{side * 9, front * 17}), loadAt)
	}
	dep := fixedBuild(t, g, builder, "depot", site, 0)
	fixedUntil(t, g, 250, "ready real allied depot", func() bool { return dep.Build == 1 })
	o := fixedDeposit(g, patch)
	if o == nil || !g.canSee(p, o) || !g.canSee(p, dep) || g.nearestDrop(carrier) == dep {
		t.Fatal("invalid paid client-visible ally fixture", id, side, front)
	}
	for _, s := range g.players {
		pairedStopForCargo(t, g, s)
	}
	oldOre, oldMined := p.ore, p.mined
	allyOre, allyMined := ally.ore, ally.mined
	for _, u := range g.players {
		// A stopped miner may have a carried load, but it is not delivered
		// during the observation window unless sent to mine again.
		if u.ore > 1200-6 {
			t.Fatal("unexpected balance too high in normal paid fixture")
		}
	}
	fixedIssue(t, g, p.ID, Command{Op: "mine", IDs: []int{carrier.ID}, Target: o.ID})
	fixedUntil(t, g, 140, "actual extraction of first 6", func() bool { return carrier.cargo == 6 })
	loaded = g.tick
	fixedUntil(t, g, 380, "real delivery of the same first cargo", func() bool { return carrier.cargo == 0 })
	delivered = g.tick
	if p.ore != oldOre+6 || p.mined != oldMined+6 || ally.ore != allyOre || ally.mined != allyMined {
		t.Fatal("ledger changed or cargo not conserved", p.ore, ally.ore)
	}
	receiver := "own"
	if distance(pos(carrier), pos(dep)) <= interactionRange(carrier, dep)+1e-8 {
		receiver = "ally"
	}
	t.Logf("MATCHED %s %d %g %d %s", id, seat, front, delivered-loaded, receiver)
	return
}

func TestCargoMatchedPaidReplay(t *testing.T) {
	for _, id := range []string{quarryMap, damsMap} {
		fronts := []float64{1}
		if id == damsMap {
			fronts = []float64{-1, 1}
		}
		for _, front := range fronts {
			for _, seat := range []int{1, 2} {
				t.Run(fmt.Sprintf("%s/%d/%g", id, seat, front), func(t *testing.T) { pairedPhysicalDelivery(t, id, seat, front) })
			}
		}
	}
}

func TestCargoLegacySoloArenaDigest(t *testing.T) {
	for _, mode := range []string{"ffa", "duel", "arena"} {
		t.Run(mode, func(t *testing.T) {
			var g *Game
			fighter := []Player{{ID: 1, Team: 1}, {ID: 2, Team: 2}}
			if mode == "arena" {
				g = NewArenaFight([2]Player{fighter[0], fighter[1]}, [2]ArenaRoster{FirstArenaRoster(), FirstArenaRoster()}, 48, 1)
				for _, p := range g.players {
					var ids []int
					for _, a := range g.actors {
						if a.Owner == p.ID {
							ids = append(ids, a.ID)
						}
					}
					fixedIssue(t, g, p.ID, Command{Op: "assault", IDs: ids, X: 12.5, Y: 12.5})
				}
			} else if mode == "duel" {
				g = fixedGame(damsMap, "elimination", 2, 49)
			} else {
				g = New(Config{Map: "ring", Objective: "elimination", Mode: "ffa", Seed: 50, Players: fighter})
			}
			h := sha256.New()
			enc := json.NewEncoder(h)
			for step := 0; step < 310; step++ {
				if step%2 == 0 {
					for _, p := range g.players {
						if err := enc.Encode(g.View(p.ID)); err != nil {
							t.Fatal(err)
						}
					}
				}
				g.Step()
			}
			t.Logf("LEGACY %s %x", mode, h.Sum(nil))
		})
	}
}

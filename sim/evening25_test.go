package sim

import (
	"fmt"
	"reflect"
	"slices"
	"testing"
)

func TestEvening25LostQueuedSuppressorFocusDoesNotPropelGun(t *testing.T) {
	names := []string{"ring", "delta"}
	for _, m := range names {
		for turn := 0; turn < 4; turn++ {
			t.Run(fmt.Sprintf("%s/%d", m, turn), func(t *testing.T) {
				var traces [2][]Entity
				for gone := range 2 {
					g := stoppedRoster(t, m, 250019)
					mid := g.world.middle()
					turnPoint := func(q vec) vec { return mid.add(centeredQuarter(q.sub(mid), turn)) }
					fixtureOpenPatch(g, mid, 24)
					gun := g.createAt(1, "suppressor", turnPoint(vec{21.5, 32.5}), true)
					watcher := g.createAt(1, "observer", turnPoint(vec{33.5, 34.5}), true)
					foe := g.createAt(2, "scout", turnPoint(vec{33.5, 32.5}), true)
					g.reveal()
					initial := turnPoint(vec{20.5, 21.5})
					tail := turnPoint(vec{25.5, 22.5})
					if !g.canSee(g.byPlayer[1], foe) {
						t.Fatal("not a real visible explicit target")
					}
					unitOrder23(t, g, gun, "move", initial, 0, false)
					unitOrder23(t, g, gun, "attack", vec{}, foe.ID, true)
					unitOrder23(t, g, gun, "move", tail, 0, true)
					unitOrder23(t, g, gun, "hold", vec{}, 0, true)
					// Real withdrawal. On the first fully hidden frame alone, remove
					// the concealed witness in the paired branch, never report its ID.
					unitOrder23(t, g, foe, "move", turnPoint(vec{46.5, 33.5}), 0, false)
					unitOrder23(t, g, watcher, "move", turnPoint(vec{27.5, 30.5}), 0, false)
					hidden, arrived := 0, 0
					for range 210 {
						g.Step()
						if hidden == 0 && !g.canSee(g.byPlayer[1], foe) {
							hidden = g.tick
							if gun.ord.kind != "move" || len(gun.nextOrders) != 3 {
								t.Fatal("target did not disappear during initial move")
							}
							if gone == 1 {
								foe.HP = 0
								g.removeDead()
								g.reveal()
							}
						}
						if hidden > 0 {
							v := orderEntity23(t, g, gun)
							if v.Target != 0 {
								t.Fatal("hidden ID leaked into active focus")
							}
							for _, n := range v.NextOrders {
								if n.Target != 0 {
									t.Fatal("hidden ID leaked into tail")
								}
							}
							traces[gone] = append(traces[gone], v)
							if v.Action == "assault" {
								t.Errorf("former queued focus became a ground chase at tick %d: own=(%.2f %.2f), last aim=(%.2f %.2f)", g.tick, v.X, v.Y, v.DX, v.DY)
								break
							}
							if v.Action == "hold" && distance(pos(gun), tail) < .13 && len(v.NextOrders) == 0 {
								arrived = g.tick
								break
							}
						}
					}
					t.Logf("target left sight t=%d, Move→Hold tail settled t=%d; last pose %v", hidden, arrived, pos(gun))
					if hidden == 0 || arrived == 0 {
						t.Errorf("actionable tail was not reached: %v", orderEntity23(t, g, gun))
					}
				}
				if !reflect.DeepEqual(traces[0], traces[1]) {
					t.Fatal("concealed surviving and absent targets produced different owner traces")
				}
			})
		}
	}
}

func TestEvening25VisibleQueuedSuppressorFocusRemainsStationary(t *testing.T) {
	g := stoppedRoster(t, "delta", 250019)
	fixtureOpenPatch(g, g.world.middle(), 24)
	gun := g.createAt(1, "suppressor", vec{28.5, 32.5}, true)
	foe := g.createAt(2, "worker", vec{34.5, 32.5}, true)
	g.reveal()
	stand := vec{29.5, 32.5}
	unitOrder23(t, g, gun, "move", stand, 0, false)
	unitOrder23(t, g, gun, "attack", vec{}, foe.ID, true)
	unitOrder23(t, g, gun, "hold", vec{}, 0, true)
	fired := 0
	for range 110 {
		g.Step()
		if foe.HP < foe.MaxHP && fired == 0 {
			fired = g.tick
		}
		if fired != 0 && gun.ord.kind == "attack" && distance(pos(gun), stand) >= .13 {
			t.Fatal("visible focus moved the stationary weapon")
		}
	}
	if fired == 0 || foe.HP > 0 || gun.ord.kind != "hold" || distance(pos(gun), stand) >= .13 {
		t.Fatal("known target did not fire or did not release its queued hold", fired, foe.HP, gun.ord.kind, pos(gun))
	}
}

func TestEvening25ShiftWaypointOverridesRalliedAutoMining(t *testing.T) {
	for _, m := range []string{"ring", "delta"} {
		t.Run(m, func(t *testing.T) {
			g := stoppedRoster(t, m, 250030)
			p := g.byPlayer[1]
			h := g.alive(p.hq)
			q := p.home.add(g.world.middle().sub(p.home).unit().scale(12.4))
			fixtureOpenPatch(g, q, 7.8)
			o := g.createAt(0, "ore", q, true)
			scout := g.createAt(1, "scout", q.add(vec{0, 2.1}), true)
			g.reveal()
			if !g.canSee(p, o) {
				t.Fatal("needed scouted ore before marking rally")
			}
			approved(t, g, 1, Command{Op: "rally", IDs: []int{h.ID}, Target: o.ID, X: q.x, Y: q.y})
			prior := mineWorkers(g, 1)
			approved(t, g, 1, Command{Op: "train", IDs: []int{h.ID}, Kind: "worker"})
			// Actual scout withdrawal; the deposit persists but its quantity cannot
			// be seen from HQ before the worker goes out.
			rear := p.home.add(p.home.sub(g.world.middle()).unit().scale(3))
			unitOrder23(t, g, scout, "move", rear, 0, false)
			var w *actor
			for range 100 {
				g.Step()
				for _, id := range mineWorkers(g, 1) {
					if !slices.Contains(prior, id) {
						w = g.alive(id)
						break
					}
				}
				if w != nil {
					break
				}
			}
			if w == nil || g.canSee(p, o) || w.ord.kind != "move" || w.ord.arrivalOre != o.ID {
				t.Fatalf("expected paid new worker on concealed flagged vein: %v", w)
			}
			inbound := g.world.middle().sub(p.home).unit()
			target := p.home.add(vec{-inbound.y, inbound.x}.scale(4.5))
			unitOrder23(t, g, w, "move", target, 0, true)
			goal := w.ord.goal
			// The old engine exposed the waypoint in the queue, then started
			// infinite mining before that customer waypoint could ever run.
			if len(w.nextOrders) > 0 {
				goal = w.nextOrders[0].goal
			}
			for range 260 {
				g.Step()
				if w.ord.kind == "" && len(w.nextOrders) == 0 && distance(pos(w), goal) < .13 {
					break
				}
			}
			t.Logf("after Shift: action=%s queue=%d cargo=%d pos=%v wanted=%v", w.ord.kind, len(w.nextOrders), w.cargo, pos(w), goal)
			if w.ord.kind != "" || len(w.nextOrders) > 0 || distance(pos(w), goal) >= .13 || w.cargo != 0 {
				t.Fatalf("Shift waypoint blocked by ongoing automatic mining: %v", orderEntity23(t, g, w))
			}
		})
	}
}

func TestEvening25FinishConstructionBeforeManualShiftTail(t *testing.T) {
	for _, m := range []string{"ring", "delta"} {
		t.Run(m, func(t *testing.T) {
			g := stoppedRoster(t, m, 250030)
			p := g.byPlayer[1]
			f := g.world.middle().sub(p.home).unit()
			if !openingBuild(g, 1, "depot", f) {
				t.Fatal("no normal paid construction site")
			}
			b := firstActor(g, 1, "depot")
			if b == nil || p.ore != startOre-baseSpecs["depot"].Cost {
				t.Fatal("no single paid foundation")
			}
			var w, free *actor
			for _, e := range g.actors {
				if e.Owner == 1 && e.ord.kind == "build" && e.ord.target == b.ID {
					if w == nil {
						w = e
					} else {
						free = e
					}
				}
			}
			if w == nil || free == nil {
				t.Fatal("requires two paid-site workers, one with no manual tail")
			}

			goal := p.home.add(vec{-f.y, f.x}.scale(4.5))
			unitOrder23(t, g, w, "move", goal, 0, true)
			unitOrder23(t, g, w, "hold", vec{}, 0, true)
			if len(w.nextOrders) != 2 || w.ord.kind != "build" {
				t.Fatal("Shift should not cancel a finite build")
			}
			goal = w.nextOrders[0].goal
			steps(g, 285)
			t.Logf("foundation=%.3f work action=%s tail=%d distance to requested point=%.3f", b.Build, w.ord.kind, len(w.nextOrders), distance(pos(w), goal))
			if free.ord.kind != "mine" {
				t.Fatal("standard automatic fallback changed for the builder without a manual tail")
			}
			if b.Build != 1 || w.ord.kind != "hold" || len(w.nextOrders) != 0 || distance(pos(w), goal) >= .13 {
				t.Fatal("finished foundation sent worker to infinite automatic mining before finishing manual tail")
			}
		})
	}
}

package sim

import (
	"fmt"
	"reflect"
	"slices"
	"testing"
)

func unitOrder23(t *testing.T, g *Game, e *actor, op string, q vec, target int, tail bool) {
	t.Helper()
	approved(t, g, e.Owner, Command{Op: op, IDs: []int{e.ID}, X: q.x, Y: q.y, Target: target, Append: tail})
}

func orderEntity23(t *testing.T, g *Game, e *actor) Entity {
	t.Helper()
	if a, ok := frontierGoalSignal(g.View(e.Owner), e.ID); ok {
		return a
	}
	t.Fatal("controlled unit not in its own View")
	return Entity{}
}

func TestOrders23FocusAroundRockThenQueue(t *testing.T) {
	for rotate := 0; rotate < 4; rotate++ {
		t.Run(fmt.Sprint(rotate), func(t *testing.T) {
			g := stoppedRoster(t, "delta", 930201)
			m := g.world.middle()
			fixtureOpenPatch(g, m, 15)
			turn := func(q vec) vec { return m.add(centeredQuarter(q.sub(m), rotate)) }
			for y := 31; y <= 33; y++ {
				g.world.terrain[g.world.cell(turn(vec{31.5, float64(y) + .5}))] = '#'
			}
			guard := g.createAt(1, "guard", turn(vec{28.5, 32.5}), true)
			decoy := g.createAt(2, "worker", turn(vec{27.5, 32.5}), true)
			foe := g.createAt(2, "worker", turn(vec{33.4, 32.5}), true)
			g.createAt(1, "observer", turn(vec{36.5, 33.5}), true)
			g.reveal()
			if !g.canSee(g.byPlayer[1], foe) || g.world.clearRay(g.world.cell(pos(guard)), g.world.cell(pos(foe))) {
				t.Fatal("required shared vision, without a direct shot")
			}
			original := pos(guard)
			goal := turn(vec{27.5, 36.5})
			unitOrder23(t, g, guard, "attack", vec{}, foe.ID, false)
			unitOrder23(t, g, guard, "move", goal, 0, true)
			unitOrder23(t, g, guard, "hold", vec{}, 0, true)
			firstHit, done := 0, 0
			for range 200 {
				g.Step()
				if firstHit == 0 && foe.HP < foe.MaxHP {
					firstHit = g.tick
				}
				if guard.ord.kind == "hold" {
					done = g.tick
					break
				}
			}
			t.Logf("first focus hit=%d final hold=%d targetHP=%d own=%v/%v queue=%d", firstHit, done, foe.HP, pos(guard), original, len(guard.nextOrders))
			if firstHit == 0 || foe.HP > 0 || decoy.HP != decoy.MaxHP || done == 0 || distance(pos(guard), goal) > .13 {
				t.Fatalf("explicit focus never found a reachable firing angle or failed to release its Shift tail: %+v", orderEntity23(t, g, guard))
			}
		})
	}
}

func TestOrders23FocusLossUsesOnlyLastSeenAndAdvances(t *testing.T) {
	for _, queued := range []bool{false, true} {
		t.Run(fmt.Sprint(queued), func(t *testing.T) {
			var frames [2][]Entity
			for n := range 2 {
				g := stoppedRoster(t, "ring", 830206)
				fixtureOpenPatch(g, g.world.middle(), 23)
				hunter := g.createAt(1, "guard", vec{20.5, 32.5}, true)
				watcher := g.createAt(1, "observer", vec{32.5, 31.5}, true)
				target := g.createAt(2, "worker", vec{32.5, 32.5}, true)
				g.reveal()
				intermediate := vec{20.5, 25.5}
				if queued {
					unitOrder23(t, g, hunter, "move", intermediate, 0, false)
				}
				unitOrder23(t, g, hunter, "attack", vec{}, target.ID, queued)
				tail := vec{22.5, 36.5}
				unitOrder23(t, g, hunter, "move", tail, 0, true)
				target.X, target.Y = 34.5, 32.5
				g.reveal() // last contact is newer than the original command
				last := pos(target)
				target.X, target.Y = 45.5, 34.5
				watcher.X, watcher.Y = 20.5, 30.5
				if n == 1 {
					target.HP = 0
					g.removeDead()
				}
				g.reveal()
				if g.canSee(g.byPlayer[1], target) {
					t.Fatal("target not strictly concealed")
				}
				sawLast, sawTail := false, false
				for range 290 {
					v := orderEntity23(t, g, hunter)
					if v.Target != 0 {
						t.Fatal("hidden target leaked in active order")
					}
					for _, next := range v.NextOrders {
						if next.Target != 0 {
							t.Fatal("hidden target leaked in queue")
						}
					}
					frames[n] = append(frames[n], v)
					if v.Action == "assault" && v.DX == last.x && v.DY == last.y {
						sawLast = true
					}
					if v.Action == "idle" && distance(pos(hunter), tail) < .13 {
						sawTail = true
						break
					}
					g.Step()
				}
				t.Logf("queued=%v variant=%d last appeared=%v tail done=%v tick=%d", queued, n, sawLast, sawTail, g.tick)
				if !sawLast || !sawTail {
					t.Errorf("last observed point or Shift tail not completed: pos=%v route=%v", pos(hunter), hunter.ord.goal)
				}
			}
			if !reflect.DeepEqual(frames[0], frames[1]) {
				t.Fatal("hidden living and disappeared target produced different snapshots")
			}
		})
	}
}

func TestOrders23MoveHoldStopAndLatest(t *testing.T) {
	g := stoppedRoster(t, "delta", 930201)
	fixtureOpenPatch(g, g.world.middle(), 18)
	guard := g.createAt(1, "guard", vec{27.5, 32.5}, true)
	foe := g.createAt(2, "worker", vec{29.5, 32.5}, true)
	g.reveal()
	// Changing a waypoint by Shift never interrupts the current direct Move.
	unitOrder23(t, g, guard, "move", vec{34.5, 32.5}, 0, false)
	unitOrder23(t, g, guard, "move", vec{35.5, 36.5}, 0, true)
	unitOrder23(t, g, guard, "hold", vec{}, 0, true)
	for range 12 {
		g.Step()
		if foe.HP != foe.MaxHP || len(guard.nextOrders) != 2 {
			t.Fatal("direct Move fired or consumed its unfinished tail")
		}
	}
	// A new order without Shift always discards both route and combat intent.
	unitOrder23(t, g, guard, "hold", vec{}, 0, false)
	stand := pos(guard)
	steps(g, 4)
	if pos(guard) != stand || foe.HP == foe.MaxHP || len(guard.nextOrders) > 0 || orderEntity23(t, g, guard).Action != "hold" {
		t.Fatalf("hold was not a stable firing position, or preserved obsolete orders: %v", orderEntity23(t, g, guard))
	}
	unitOrder23(t, g, guard, "move", vec{38.5, 36.5}, 0, false)
	unitOrder23(t, g, guard, "move", vec{39.5, 37.5}, 0, true)
	unitOrder23(t, g, guard, "stop", vec{}, 0, false)
	steps(g, 4)
	if pos(guard) != stand || guard.ord.kind != "" || len(guard.nextOrders) > 0 {
		t.Fatal("stop retained old movement or a queued leg")
	}
}

func TestOrders23AssaultBreaksOffAndResumes(t *testing.T) {
	g := stoppedRoster(t, "delta", 830207)
	fixtureOpenPatch(g, g.world.middle(), 23)
	guard := g.createAt(1, "guard", vec{24.5, 30.5}, true)
	// A stopped enemy is genuinely within assault acquisition at the first
	// intersection; it then withdraws north on a real ordinary move.
	foe := g.createAt(2, "worker", vec{25.5, 26.5}, true)
	foe.spec.HP, foe.MaxHP, foe.HP = 2000, 2000, 2000
	g.reveal()
	goal, tail := vec{41.5, 30.5}, vec{39.5, 35.5}
	unitOrder23(t, g, guard, "assault", goal, 0, false)
	unitOrder23(t, g, guard, "move", tail, 0, true)
	g.Step()
	unitOrder23(t, g, foe, "move", vec{25.5, 17.5}, 0, false)
	lowest := guard.Y
	stable := true
	for range 200 {
		g.Step()
		lowest = min(lowest, guard.Y)
		if guard.ord.kind == "assault" && guard.ord.goal != goal {
			stable = false
		}
		if guard.ord.kind == "" && len(guard.nextOrders) == 0 {
			break
		}
	}
	t.Logf("minimum lane Y=%.3f goal stable=%v completed=%d position=%v targetHP=%d", lowest, stable, g.tick, pos(guard), foe.HP)
	if lowest < 27.0 || !stable || distance(pos(guard), tail) >= .13 {
		t.Fatal("temporary contact dragged the unit off the lane or lost its original route")
	}
}

func crowdedOrders23(t *testing.T, n, quarter int, reverse bool) (int, int, int, int) {
	t.Helper()
	g := stoppedRoster(t, "ring", 930203+int64(quarter))
	fixtureOpenPatch(g, g.world.middle(), 21)
	m := g.world.middle()
	turn := func(q vec) vec { return m.add(centeredQuarter(q.sub(m), quarter)) }
	// One open tile between two walls of rock; no corner can be skipped.
	for y := 25; y <= 39; y++ {
		if y == 32 {
			continue
		}
		for x := 30; x <= 35; x++ {
			g.world.terrain[g.world.cell(turn(vec{float64(x) + .5, float64(y) + .5}))] = '#'
		}
	}
	// 36 single-place scouts must fit the unmodified cap, even in this
	// positioning fixture; remove the three starting workers in that case.
	if n == 36 {
		for _, id := range mineWorkers(g, 1) {
			g.alive(id).HP = 0
		}
		g.removeDead()
	}
	crowds := make([]*actor, 0, n)
	ids := make([]int, 0, n)
	for i := range n {
		kind := "scout"
		if n == 12 && i < 6 {
			kind = "heavy"
		}
		from := turn(vec{23.5 + float64(i%6)*.75, 29.9 + float64(i/6)*1.02})
		if !g.clearAt(from, baseSpecs[kind].Radius, 0, false) {
			t.Fatalf("invalid initial layout %v", from)
		}
		e := g.createAt(1, kind, from, true)
		crowds = append(crowds, e)
		ids = append(ids, e.ID)
	}
	if reverse {
		slices.Reverse(ids)
	}
	// Keep fit/hold tests independent of mines on the real map.
	g.reveal()
	goal := turn(vec{36.5, 32.5})
	approved(t, g, 1, Command{Op: "move", IDs: ids, X: goal.x, Y: goal.y})
	tail := turn(vec{43.5, 32.5})
	approved(t, g, 1, Command{Op: "move", IDs: ids, X: tail.x, Y: tail.y, Append: true})
	crossedAt, finished, abandoned, overlapped := 0, 0, 0, 0
	for range 330 {
		g.Step()
		finished = 0
		for _, e := range crowds {
			if !g.clearAt(pos(e), e.spec.Radius, e.ID, false) {
				t.Fatalf("rock penetration at tick %d: %v", g.tick, pos(e))
			}
			if e.ord.kind == "" && distance(pos(e), tail) < 6 {
				finished++
			}
		}
		if crossedAt == 0 {
			crossing := 0
			for _, e := range crowds {
				if centeredQuarter(pos(e).sub(m), (4-quarter)%4).x+m.x > 36 {
					crossing++
				}
			}
			if crossing == n {
				crossedAt = g.tick
			}
		}
		if finished == n {
			break
		}
	}
	for i, e := range crowds {
		if len(e.nextOrders) > 0 || e.ord.kind != "" || distance(pos(e), tail) >= 6 {
			t.Logf("remaining id=%d local=%v action=%s goal=%v planned=%v path=%d/%d failed=%d tail=%d",
				e.ID, centeredQuarter(pos(e).sub(m), (4-quarter)%4).add(m), e.ord.kind,
				centeredQuarter(e.ord.goal.sub(m), (4-quarter)%4).add(m), centeredQuarter(e.ord.planned.sub(m), (4-quarter)%4).add(m),
				e.ord.at, len(e.ord.path), e.ord.failed, len(e.nextOrders))
			abandoned++
		}
		for _, f := range crowds[i+1:] {
			if distance(pos(e), pos(f)) < e.spec.Radius+f.spec.Radius-.12 {
				overlapped++
			}
		}
	}
	return crossedAt, finished, abandoned, overlapped
}

func TestOrders23GroupThroughBend(t *testing.T) {
	for _, n := range []int{12, 24, 36} {
		for turn := 0; turn < 4; turn++ {
			t.Run(fmt.Sprintf("%d/%d", n, turn), func(t *testing.T) {
				crossed, finished, abandoned, overlaps := crowdedOrders23(t, n, turn, turn%2 != 0)
				t.Logf("all crossed=%d/330 tick; finished=%d/%d; failed=%d; end overlap pairs=%d", crossed, finished, n, abandoned, overlaps)
				if crossed == 0 || finished != n || abandoned != 0 || overlaps != 0 {
					t.Fail()
				}
			})
		}
	}
}

func TestOrders23ExhaustedCombatApproachDoesNotSwallowQueue(t *testing.T) {
	for _, op := range []string{"assault", "attack"} {
		t.Run(op, func(t *testing.T) {
			g := stoppedRoster(t, "delta", 930201)
			fixtureOpenPatch(g, g.world.middle(), 23)
			for y := 1; y < g.world.width()-1; y++ {
				if y != 32 {
					g.world.terrain[g.world.idx(29, y)] = '#'
				}
			}
			// The narrow slit is open to sight, but an ordinary solid in the
			// middle fills it end-to-end for this mobile's collision radius.
			g.createAt(0, "ore", vec{29.5, 32.5}, true)
			scout := g.createAt(1, "scout", vec{27.8, 32.5}, true)
			target := g.createAt(2, "worker", vec{30.8, 32.5}, true)
			g.createAt(1, "observer", vec{34.5, 32.5}, true)
			g.reveal()
			if !g.canSee(g.byPlayer[1], target) ||
				!g.world.clearRay(g.world.cell(pos(scout)), g.world.cell(pos(target))) ||
				g.clearAt(vec{29.5, 32.5}, scout.spec.Radius, scout.ID, false) {
				t.Fatal("fixture is not a visible but impassable firing approach")
			}
			goal, tail := vec{27.5, 39.5}, vec{25.5, 37.5}
			unitOrder23(t, g, scout, op, goal, target.ID, false)
			unitOrder23(t, g, scout, "move", tail, 0, true)
			steps(g, 250)
			v := orderEntity23(t, g, scout)
			t.Logf("target HP=%d scout=%v queue=%d status=%q", target.HP, pos(scout), len(v.NextOrders), v.Action)
			if target.HP != target.MaxHP || distance(pos(scout), tail) >= .13 || len(v.NextOrders) != 0 || v.Action != "idle" {
				t.Fatal("unreachable contact fired through a wall or swallowed the queued movement")
			}
		})
	}
}

func TestOrders23SuppressorSetupRangeAndNoPursuit(t *testing.T) {
	g := stoppedRoster(t, "delta", 930201)
	fixtureOpenPatch(g, g.world.middle(), 18)
	gun := g.createAt(1, "suppressor", vec{27.5, 32.5}, true)
	close := g.createAt(2, "worker", vec{29.9, 32.5}, true)
	far := g.createAt(2, "worker", vec{33.6, 32.5}, true)
	cover := g.createAt(2, "worker", vec{32.8, 32.5}, true)
	g.createAt(1, "observer", vec{35.5, 33.5}, true)
	g.reveal()
	unitOrder23(t, g, gun, "hold", vec{}, 0, false)
	at := pos(gun)
	steps(g, 11)
	if cover.HP != cover.MaxHP || far.HP != far.MaxHP || close.HP != close.MaxHP {
		t.Fatal("fired during setup")
	}
	g.Step()
	if cover.HP >= cover.MaxHP || far.HP != far.MaxHP || close.HP != close.MaxHP || pos(gun) != at {
		t.Fatal("did not fire in the deployed range only")
	}
	// Explicit focus is not permission for this stationary weapon to chase.
	unitOrder23(t, g, gun, "attack", vec{}, far.ID, false)
	steps(g, 20)
	if pos(gun) != at || far.HP != far.MaxHP {
		t.Fatal("gun chased or shot beyond 6 tiles")
	}
	unitOrder23(t, g, gun, "move", vec{27.5, 34.5}, 0, false)
	steps(g, 12)
	if distance(pos(gun), vec{27.5, 34.5}) >= .13 || gun.still >= 12 {
		t.Fatal("move did not clear setup")
	}
}

func TestOrders23SupportPublicAndLatest(t *testing.T) {
	g := stoppedRoster(t, "delta", 930201)
	fixtureOpenPatch(g, g.world.middle(), 18)
	med := g.createAt(1, "repairer", vec{26.5, 32.5}, true)
	friend := g.createAt(1, "guard", vec{29.5, 32.5}, true)
	enemy := g.createAt(2, "worker", vec{33.5, 32.5}, true)
	g.reveal()
	if g.Command(1, Command{Op: "support", IDs: []int{med.ID}, Target: enemy.ID}) == nil {
		t.Fatal("accepted hostile attachment")
	}
	unitOrder23(t, g, med, "support", vec{}, friend.ID, false)
	if v := orderEntity23(t, g, med); v.Action != "support" || v.Target != friend.ID {
		t.Fatal("public owner never received new order", v)
	}
	steps(g, 6)
	if pos(med).x <= 26.5 {
		t.Fatal("escort never moved towards own unit")
	}
	q := vec{24.5, 35.5}
	unitOrder23(t, g, med, "move", q, 0, true)
	steps(g, 70)
	if v := orderEntity23(t, g, med); v.Target != 0 || v.Action != "idle" || distance(pos(med), q) >= .13 {
		t.Fatal("support swallowed fresh move", v)
	}
}

func TestOrders23ShiftStartsRouteInsteadOfWaitingForMining(t *testing.T) {
	g := stoppedRoster(t, "delta", 930201)
	fixtureOpenPatch(g, g.world.middle(), 18)
	worker := g.createAt(1, "worker", vec{26.5, 32.5}, true)
	vein := g.createAt(0, "ore", vec{27.5, 32.5}, true)
	g.reveal()
	unitOrder23(t, g, worker, "mine", vec{}, vein.ID, false)
	from := vec{24.5, 33.5}
	to := vec{24.5, 36.5}
	unitOrder23(t, g, worker, "move", from, 0, true)
	unitOrder23(t, g, worker, "move", to, 0, true)
	steps(g, 46)
	if v := orderEntity23(t, g, worker); v.Action != "idle" || distance(pos(worker), to) >= .13 || len(v.NextOrders) != 0 || worker.cargo != 0 {
		t.Fatal("unending mine order prevented a new Shift route", v)
	}
}

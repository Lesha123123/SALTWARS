package sim

import (
	"os"
	"testing"
)

// Check both directions for every unordered pair of open tiles within the
// largest legal sight radius, split out common six-tile guard vision as well.
func TestSightReciprocity(t *testing.T) {
	radius := 10
	if os.Getenv("SIM_ALL_RAYS") == "1" {
		radius = worldSize * 2
	}
	for _, m := range Catalog().Maps {
		w := newWorld(m.ID)
		var pairs, errors, near, nearErrors int
		for a := range w.terrain {
			if !w.ground(a) {
				continue
			}
			x, y := xy(a)
			for cy := y; cy <= min(worldSize-1, y+radius); cy++ {
				for cx := max(0, x-radius); cx <= min(worldSize-1, x+radius); cx++ {
					b := idx(cx, cy)
					d := (cx-x)*(cx-x) + (cy-y)*(cy-y)
					if b <= a || d > radius*radius || !w.ground(b) {
						continue
					}
					pairs++
					divergent := w.clearRay(a, b) != w.clearRay(b, a)
					if divergent {
						errors++
					}
					if d <= 36 {
						near++
						if divergent {
							nearErrors++
						}
					}
				}
			}
		}
		t.Logf("%s asymmetric pairs at r=6: %d/%d; at r=%d: %d/%d", m.ID, nearErrors, near, radius, errors, pairs)
		if errors != 0 {
			t.Errorf("%s one-way rays: %d", m.ID, errors)
		}
	}
}

// An allied observer exits the sight boundary while the opponent crosses it
// on the same tick. The last-known order must not acquire a sub-tile update
// that never appeared in the player's actual snapshot.
func TestVanishingTargetKeepsLastReportedPosition(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		roster := []Player{{ID: 7, Team: 2}, {ID: 3, Team: 1}, {ID: 2, Team: 1}, {ID: 8, Team: 2}}
		if reverse {
			roster[0], roster[2] = roster[2], roster[0]
		}
		g := New(Config{Players: roster, Mode: "teams"})
		fixtureOpenPatch(g, vec{27, 32.5}, 15)
		target, watcher, hunter := fixtureScout(g, 7), fixtureScout(g, 3), fixtureScout(g, 2)
		target.X, target.Y = 31.95, 32.5
		watcher.X, watcher.Y = 24.05, 32.5
		hunter.X, hunter.Y = 14.5, 32.5
		g.reveal()
		if !g.canSee(g.byPlayer[2], target) {
			t.Fatal("missing initial sight")
		}
		last := pos(target)
		attack := Command{Op: "attack", IDs: []int{hunter.ID}, Target: target.ID}
		if err := g.Command(2, attack); err != nil {
			t.Fatal(err)
		}
		if err := g.Command(7, Command{Op: "move", IDs: []int{target.ID}, X: 33.0, Y: 32.5}); err != nil {
			t.Fatal(err)
		}
		if err := g.Command(3, Command{Op: "move", IDs: []int{watcher.ID}, X: 23.0, Y: 32.5}); err != nil {
			t.Fatal(err)
		}
		g.emit("shot", "", last, hunter.ID, target.ID, 1<<2)
		g.Step()
		if g.canSee(g.byPlayer[2], target) || g.Command(2, attack) == nil {
			t.Fatal("tracked a lost target")
		}
		g.Step()
		s := g.View(2)
		for _, e := range s.Events {
			if e.From == target.ID || e.Target == target.ID {
				t.Fatal("old event named a hidden actor")
			}
		}
		for _, e := range s.Entities {
			if e.ID == target.ID || e.Target == target.ID {
				t.Fatal("lost contact visible")
			}
			if e.ID == hunter.ID && (e.Action != "assault" || e.DX != wirePos(last.x) || e.DY != wirePos(last.y)) {
				t.Fatalf("reverse=%v: stale pursuit exposed hidden movement to %.2f %.2f instead of %.2f %.2f", reverse, e.DX, e.DY, last.x, last.y)
			}
		}
	}
}

func TestRayGrazingAndCorners(t *testing.T) {
	w := newWorld("ring")
	a, b, c := idx(30, 32), idx(31, 32), idx(32, 33)
	w.terrain[b] = '#'
	if !w.clearRay(a, b) {
		t.Fatal("the first wall itself should be visible")
	}
	if w.clearRay(a, c) || w.clearRay(c, a) {
		t.Fatal("beam cut across part of a solid tile")
	}
	diagonal := idx(31, 33)
	if !w.clearRay(a, diagonal) || !w.clearRay(diagonal, a) {
		t.Fatal("single corner touch blocked")
	}
	w.terrain[idx(30, 33)] = '#'
	if w.clearRay(a, diagonal) || w.clearRay(diagonal, a) {
		t.Fatal("blocked diagonal corner leaked")
	}
}

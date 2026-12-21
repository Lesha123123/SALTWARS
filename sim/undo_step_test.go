package sim

import (
	"slices"
	"testing"
)

func TestUndoStepPreservesCurrentAndTailAcrossMixedSelection(t *testing.T) {
	g := stoppedRoster(t, "ring", 2024)
	m := g.world.middle()
	fixtureOpenPatch(g, m, 15)
	s := g.createAt(1, "scout", m.add(vec{-5, 1}), true)
	second := g.createAt(1, "scout", m.add(vec{-5, 3}), true)
	idle := g.createAt(1, "scout", m.add(vec{-5, 5}), true)
	building := g.alive(g.byPlayer[1].hq)
	foreign := g.createAt(2, "scout", m.add(vec{0, -4}), true)
	g.reveal()
	b, c, d := m.add(vec{4, 1}), m.add(vec{5, 4}), m.add(vec{0, 7})
	unitOrder23(t, g, s, "move", b, 0, false)
	unitOrder23(t, g, s, "move", c, 0, true)
	unitOrder23(t, g, s, "assault", d, 0, true)
	unitOrder23(t, g, second, "move", m.add(vec{4, 3}), 0, false)
	unitOrder23(t, g, second, "hold", vec{}, 0, true)
	unitOrder23(t, g, idle, "move", m.add(vec{-6, 6}), 0, false)
	g.Step()
	if len(s.ord.path) == 0 {
		t.Fatal("wanted a live path")
	}
	ids := []int{s.ID, second.ID, idle.ID, building.ID, s.ID}
	before := slices.Clone(s.nextOrders)
	// Ownership must be validated before anyone's route is shortened.
	trial := Command{Op: "undo-step", IDs: append(slices.Clone(ids), foreign.ID)}
	if err := g.Command(1, trial); err == nil || !slices.Equal(s.nextOrders, before) {
		t.Fatal("foreign ID did not reject atomically")
	}
	if err := g.Command(1, Command{Op: "undo-step", IDs: ids}); err != nil {
		t.Fatal(err)
	}
	if s.ord.kind != "move" || s.ord.goal != b || len(s.ord.path) == 0 || !slices.Equal(s.nextOrders, before[:1]) {
		t.Fatal("undo modified current route or removed the wrong waypoint")
	}
	if len(second.nextOrders) != 0 || second.ord.kind != "move" || idle.ord.kind != "move" || building.ord.kind != "" {
		t.Fatal("undo altered a non-pending action")
	}
	unitOrder23(t, g, second, "move", m.add(vec{6, 6}), 0, true)
	if len(second.nextOrders) != 1 || second.ord.kind != "move" {
		t.Fatal("removing Hold did not reopen the finite queue")
	}
	sawC := false
	for range 200 {
		g.Step()
		if s.ord.goal == d {
			t.Fatal("removed waypoint became active")
		}
		if s.ord.goal == c {
			sawC = true
		}
		if s.ord.kind == "" && len(s.nextOrders) == 0 {
			break
		}
	}
	if !sawC || distance(pos(s), c) >= .13 || len(s.nextOrders) != 0 {
		t.Fatal("surviving waypoint was not completed", pos(s), c)
	}
}

func TestUndoStepFinalPendingRaceAndLimit(t *testing.T) {
	g := stoppedRoster(t, "ring", 2025)
	m := g.world.middle()
	fixtureOpenPatch(g, m, 12)
	s := g.createAt(1, "scout", m, true)
	g.reveal()
	q := m.add(vec{6, 1})
	unitOrder23(t, g, s, "move", q, 0, false)
	for i := range maxPlannedOrders {
		unitOrder23(t, g, s, "move", m.add(vec{2, float64(i)}), 0, true)
	}
	full := Command{Op: "move", IDs: []int{s.ID}, X: m.x + 3, Y: m.y, Append: true}
	if err := g.Command(1, full); err == nil {
		t.Fatal("the existing queue limit changed")
	}
	undo := Command{Op: "undo-step", IDs: []int{s.ID}}
	approved(t, g, 1, undo)
	approved(t, g, 1, full)
	if len(s.nextOrders) != maxPlannedOrders || s.ord.goal != q {
		t.Fatal("undo did not free exactly one slot")
	}
	unitOrder23(t, g, s, "stop", vec{}, 0, false)
	if len(s.nextOrders) > 0 || s.ord.kind != "" {
		t.Fatal("stop changed")
	}
	unitOrder23(t, g, s, "move", pos(s), 0, false)
	unitOrder23(t, g, s, "move", q, 0, true)
	g.Step()
	g.Step()
	// The click came from an older client view, but the last queued leg
	// is now in flight. Its identity and path must not be changed by undo.
	if len(s.nextOrders) != 0 || s.ord.kind != "move" || s.ord.goal != q {
		t.Fatal("fixture never reached the race")
	}
	live := s.ord.lastPlan
	approved(t, g, 1, undo)
	if s.ord.kind != "move" || s.ord.goal != q || s.ord.lastPlan != live {
		t.Fatal("stale undo cleared the current leg")
	}
}

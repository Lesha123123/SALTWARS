package sim

import (
	"math"
	"testing"
)

func TestPatrolRepeatsAndKeepsOrdersPrivate(t *testing.T) {
	g := stoppedRoster(t, "ring", 1971)
	m := g.world.middle()
	fixtureOpenPatch(g, m, 15)
	s1 := g.createAt(1, "scout", m.add(vec{-4, -1}), true)
	s2 := g.createAt(1, "scout", m.add(vec{-4, -3}), true)
	crew := g.createAt(1, "worker", m.add(vec{-5, 1}), true)
	foe := g.createAt(2, "worker", m.add(vec{0, -.8}), true)
	p1, p2 := pos(s1), pos(s2)
	cmd := Command{Op: "patrol", IDs: []int{s1.ID, crew.ID, s2.ID}, X: m.x + 4, Y: m.y - 1}
	g.reveal()
	if err := g.Command(1, cmd); err != nil {
		t.Fatal(err)
	}
	if s1.ord.patrol.a != p1 || s2.ord.patrol.a != p2 || s1.ord.goal == s2.ord.goal || crew.ord.kind != "" {
		t.Fatal("mixed selection affected a worker or lost individual endpoints")
	}
	routes := [2]patrolPlan{s1.ord.patrol, s2.ord.patrol}
	turns := [2]int{}
	seenPeer := false
	for range 250 {
		check := [2]*actor{s1, s2}
		goals := [2]vec{s1.ord.goal, s2.ord.goal}
		g.Step()
		for i, s := range check {
			if s.ord.kind != "patrol" || s.ord.patrol.a != routes[i].a || s.ord.patrol.b != routes[i].b {
				t.Fatal("route did not remain fixed")
			}
			if s.ord.goal != goals[i] {
				if distance(pos(s), goals[i]) >= .13 {
					t.Fatal("turned without arriving")
				}
				turns[i]++
			}
			e := orderEntity23(t, g, s)
			if e.Action != "patrol" || e.Patrol == nil || e.Target != 0 || len(e.NextOrders) != 0 {
				t.Fatalf("bad own patrol view: %+v", e)
			}
		}
		for _, e := range g.View(2).Entities {
			if e.ID == s1.ID || e.ID == s2.ID {
				seenPeer = true
				if e.Patrol != nil || e.Action != "" || e.DX != 0 || e.DY != 0 || e.Target != 0 {
					t.Fatal("enemy saw a private route")
				}
			}
		}
		if foe.HP != foe.MaxHP {
			t.Fatal("patrolling scout fired")
		}
	}
	if turns[0] < 5 || turns[1] < 5 || !seenPeer {
		t.Fatalf("missing cycles or control for view leakage: %v %t", turns, seenPeer)
	}
	stop := Command{Op: "move", IDs: []int{s1.ID}, X: m.x, Y: m.y + 2, Append: true}
	if err := g.Command(1, stop); err == nil || s1.ord.kind != "patrol" {
		t.Fatal("Shift queued or reset a patrol")
	}
	stop.Append = false
	if err := g.Command(1, stop); err != nil || s1.ord.kind != "move" || orderEntity23(t, g, s1).Patrol != nil {
		t.Fatal("move did not replace patrol", err)
	}
	if err := g.Command(1, Command{Op: "attack", IDs: []int{s2.ID}, Target: foe.ID}); err != nil || s2.ord.kind != "attack" {
		t.Fatal("direct attack did not replace patrol", err)
	}
	if err := g.Command(1, cmd); err != nil {
		t.Fatal(err)
	}
	if err := g.Command(1, Command{Op: "stop", IDs: []int{s1.ID, s2.ID}}); err != nil || s1.ord.kind != "" || s2.ord.kind != "" {
		t.Fatal("stop did not cancel patrols", err)
	}
}

func TestPatrolRejectsInvalidAndEndsOnBlockedRoute(t *testing.T) {
	g := stoppedRoster(t, "ring", 1972)
	m := g.world.middle()
	fixtureOpenPatch(g, m, 20)
	s := g.createAt(1, "scout", m, true)
	foreign := g.createAt(2, "scout", m.add(vec{9, 1}), true)
	b := m.add(vec{3, 0})
	g.world.terrain[g.world.cell(b)] = '#'
	g.reveal()
	cmd := Command{Op: "patrol", IDs: []int{s.ID}, X: b.x, Y: b.y}
	for _, c := range []Command{
		cmd,
		{Op: "patrol", IDs: []int{s.ID}, X: m.x + .1, Y: m.y},
		{Op: "patrol", IDs: []int{s.ID}, X: math.NaN(), Y: m.y},
		{Op: "patrol", IDs: []int{s.ID}, X: -1, Y: m.y},
		{Op: "patrol", IDs: []int{s.ID}, X: m.x + 5, Y: m.y, Append: true},
		{Op: "patrol", IDs: []int{s.ID, foreign.ID}, X: m.x, Y: m.y + 5},
	} {
		if err := g.Command(1, c); err == nil || s.ord.kind != "" {
			t.Fatal("accepted invalid or foreign patrol", c)
		}
	}
	cmd.X, cmd.Y = m.x-6, m.y
	if err := g.Command(1, cmd); err != nil {
		t.Fatal(err)
	}
	// Simulate a terrain obstruction found after the order is committed.
	for y := -1; y <= 1; y++ {
		for x := -1; x <= 1; x++ {
			if x != 0 || y != 0 {
				g.world.terrain[g.world.cell(m.add(vec{float64(x), float64(y)}))] = '#'
			}
		}
	}
	g.reveal()
	count := 0
	for s.ord.kind == "patrol" && count < 600 {
		g.Step()
		count++
	}
	if s.ord.kind != "" || count == 0 || count >= 600 {
		t.Fatalf("unreachable patrol did not terminate with bounded retries: %d", count)
	}
}

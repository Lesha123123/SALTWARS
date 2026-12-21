package sim

import (
	"fmt"
	"reflect"
	"testing"
)

func qa21BuildYard(t *testing.T, g *Game, id int, placement ...vec) *actor {
	t.Helper()
	workers := mineWorkers(g, id)
	q := vec{52.5, 12.5}
	if len(placement) > 0 {
		q = placement[0]
	}
	if err := g.Command(id, Command{Op: "build", IDs: workers, Kind: "yard", X: q.x, Y: q.y}); err != nil {
		t.Fatalf("QA layout build: %v", err)
	}
	for range 200 {
		g.Step()
		if y := firstActor(g, id, "yard"); y != nil && y.Build >= 1 {
			return y
		}
	}
	t.Fatal("QA layout yard never built")
	return nil
}

// This authorized route deliberately crosses the HQ if interpreted as
// straight motion. Experience checked through the public order and real
// reproduction. No increase to the browser's arrival tolerance.
func TestRoute21BrowserCornerGroundRally(t *testing.T) {
	goal := vec{47.5, 16.5}
	for axis := range 4 {
		for _, phase := range []int{160, 200, 225, 250} {
			t.Run(fmt.Sprintf("axis%d/t%d", axis, phase), func(t *testing.T) {
				g := New(Config{Map: "ring", Mode: "ffa", Minutes: 10, Seed: int64(1 + 512*axis),
					Players: []Player{{ID: 1, Faction: "forge"}, {ID: 2, Faction: "drift"}}})
				g.Step()
				y := qa21BuildYard(t, g, 1)
				for g.tick < phase {
					g.Step()
				}
				if err := g.Command(1, Command{Op: "rally", IDs: []int{y.ID}, X: goal.x, Y: goal.y}); err != nil {
					t.Fatal(err)
				}
				if err := g.Command(1, Command{Op: "train", IDs: []int{y.ID}, Kind: "guard"}); err != nil {
					t.Fatal(err)
				}
				var guard *actor
				for range 125 {
					g.Step()
					guard = firstActor(g, 1, "guard")
					if guard != nil {
						break
					}
				}
				if guard == nil {
					t.Fatal("guard did not release")
				}
				begin := pos(guard)
				start := g.tick
				path := append([]vec(nil), g.path(guard, guard.ord.goal)...)
				var trace []string
				for range 28 * Hz {
					if guard.ord.kind == "" && distance(pos(guard), goal) < 1.6 {
						break
					}
					g.Step()
					if (g.tick-start)%25 == 0 {
						trace = append(trace, fmt.Sprintf("%d:(%.2f,%.2f) %s %d", g.tick, pos(guard).x, pos(guard).y, guard.ord.kind, guard.ord.failed))
					}
				}
				if distance(pos(guard), goal) >= 1.6 || guard.ord.kind != "" {
					t.Fatalf("release=%v desired=%v last=%v order=%+v initial path=%v trace=%v", begin, goal, pos(guard), guard.ord, path, trace)
				}
				t.Logf("actual detour complete %.1fs from %.2f %.2f into %v", float64(g.tick-start)/Hz, begin.x, begin.y, pos(guard))
			})
		}
	}
}

func TestRoute21BrowserInterceptorStaging(t *testing.T) {
	goal := vec{54.5, 14.5}
	for axis := range 4 {
		for _, after := range []int{0, 118} {
			t.Run(fmt.Sprintf("axis%d/t%d", axis, after), func(t *testing.T) {
				g := New(Config{Map: "delta", Mode: "ffa", Minutes: 10, Seed: int64(4 + 512*axis),
					Players: []Player{{ID: 1, Faction: "forge"}, {ID: 3, Faction: "prism"}, {ID: 2, Faction: "drift"}}})
				if err := g.Command(2, Command{Op: "train", IDs: []int{g.byPlayer[2].hq}, Kind: "guide"}); err != nil {
					t.Fatal(err)
				}
				steps(g, 10*Hz)
				y := qa21BuildYard(t, g, 2)
				for g.View(2).Ore < baseSpecs["interceptor"].Cost && g.tick < 55*Hz {
					g.Step()
				}
				if err := g.Command(2, Command{Op: "train", IDs: []int{y.ID}, Kind: "interceptor"}); err != nil {
					t.Fatal(err)
				}
				steps(g, 12*Hz+after)
				a := firstActor(g, 2, "interceptor")
				if a == nil {
					t.Fatal("interceptor not released")
				}
				q := pos(a)
				if err := g.Command(2, Command{Op: "move", IDs: []int{a.ID}, X: goal.x, Y: goal.y}); err != nil {
					t.Fatal(err)
				}
				start := g.tick
				path := append([]vec(nil), g.path(a, a.ord.goal)...)
				for range 18 * Hz {
					if a.ord.kind == "" {
						break
					}
					g.Step()
				}
				if d := distance(pos(a), goal); d > .52 || a.ord.kind != "" {
					t.Fatalf("release=%v desired=%v last=%v d=%.3f order=%+v initial path=%v", q, goal, pos(a), d, a.ord, path)
				}
				t.Logf("actual staging complete %.1fs from %v into %v", float64(g.tick-start)/Hz, q, pos(a))
			})
		}
	}
}

func corner21Guard(t *testing.T, turns int) (*Game, *actor, vec) {
	t.Helper()
	rotate := func(p vec) vec { return turn(p, turns, 65) }
	g := New(Config{Map: "ring", Minutes: 10, Seed: int64((1+2*turns)%8 + 512*(2*turns%4)),
		Players: []Player{{ID: 1, Faction: "forge"}, {ID: 2, Faction: "drift"}}})
	y := qa21BuildYard(t, g, 1, rotate(vec{52.5, 12.5}))
	for g.View(1).Ore < baseSpecs["guard"].Cost && g.tick < 250 {
		g.Step()
	}
	if err := g.Command(1, Command{Op: "train", IDs: []int{y.ID}, Kind: "guard"}); err != nil {
		t.Fatal(err)
	}
	steps(g, 10*Hz)
	e := firstActor(g, 1, "guard")
	if e == nil {
		t.Fatal("guard must be a real release")
	}
	return g, e, rotate(vec{47.5, 16.5})
}

func TestRoute21LocalExitRotates(t *testing.T) {
	var reference []vec
	var dt int
	for r := range 4 {
		g, e, goal := corner21Guard(t, r)
		if err := g.Command(1, Command{Op: "move", IDs: []int{e.ID}, X: goal.x, Y: goal.y}); err != nil {
			t.Fatal(err)
		}
		var actual []vec
		for i := 0; i < 80 && e.ord.kind != ""; i++ {
			g.Step()
			actual = append(actual, pos(e))
		}
		if e.ord.kind != "" || distance(pos(e), goal) > .13 {
			t.Fatalf("rotation %d did not finish: %v", r, pos(e))
		}
		if r == 0 {
			reference, dt = actual, len(actual)
			continue
		}
		if len(actual) != dt {
			t.Fatalf("rotation %d differs in timing: %d != %d", r, len(actual), dt)
		}
		for j, p := range actual {
			if distance(turn(reference[j], r, 65), p) > 1e-7 {
				t.Fatalf("rotation %d, tick %d: %v", r, j, p)
			}
		}
	}
}

func TestRoute21ReallyClosedCornerStillBlocks(t *testing.T) {
	g, e, goal := corner21Guard(t, 0)
	origin := pos(e)
	for _, q := range []vec{{50.5, 12.5}, {52.5, 14.5}} {
		g.world.terrain[g.world.cell(q)] = '#'
	}
	clear(g.world.sightCache)
	g.reveal()
	if err := g.Command(1, Command{Op: "move", IDs: []int{e.ID}, X: goal.x, Y: goal.y}); err != nil {
		t.Fatal(err)
	}
	steps(g, 140)
	if distance(origin, pos(e)) > .2 {
		t.Fatalf("solid-corner protection bypassed: %v → %v", origin, pos(e))
	}
}

func TestRoute21FirstEdgeDoesNotUseConcealedCollider(t *testing.T) {
	a, u, goal := corner21Guard(t, 0)
	b, v, _ := corner21Guard(t, 0)
	block := vec{50.5, 11.5}
	diagonal := vec{50.5, 12.5}
	obstacle := b.createAt(2, "depot", block, true)
	i := a.world.cell(block)
	for _, g := range []*Game{a, b} {
		// Isolate the information boundary: the edge is visible but the
		// centre of an overlapping obstacle remains outside the View.
		g.teamSight[1][i] = 0
		if g.teamSight[1][g.world.cell(diagonal)] != 2 {
			t.Fatal("diagonal must actually be visible")
		}
	}
	if b.canSee(b.byPlayer[1], obstacle) || !a.directFit(u, diagonal) || b.directFit(v, diagonal) {
		t.Fatal("fixture must physically differ while the extra collider is hidden")
	}
	c := Command{Op: "move", IDs: []int{u.ID}, X: goal.x, Y: goal.y}
	for _, g := range []*Game{a, b} {
		if err := g.Command(1, c); err != nil {
			t.Fatal(err)
		}
	}
	x, y := a.path(u, u.ord.goal), b.path(v, v.ord.goal)
	if len(x) == 0 || !reflect.DeepEqual(x, y) || !reflect.DeepEqual(a.View(1), b.View(1)) {
		t.Fatalf("concealed building changed initial known plan or public goal: %v vs %v", x, y)
	}
}

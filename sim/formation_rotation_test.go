package sim

import (
	"fmt"
	"math"
	"testing"
)

func formationQuarter(v vec, turn int) vec {
	for i := 0; i < turn; i++ {
		v = vec{-v.y, v.x}
	}
	return v
}

// The starts are chosen by the ordinary seed/seat rules. Only the army and
// the optional blocking object are a fixture, for exact formation geometry.
func formationQuarterGame(t *testing.T, mapID string, seat, turn, sector, size int, blocked bool) (goals, finish []vec) {
	t.Helper()
	seed := (turn*2 + (seat-1)*4 + sector) % 8
	g := New(Config{Seed: int64(seed), Map: mapID, Mode: "teams", Players: []Player{
		{ID: 1, Team: 1, Faction: "forge"},
		{ID: 2, Team: 2, Faction: "forge"},
	}})
	for _, e := range g.actors {
		if e.Owner == seat && e.spec.Speed > 0 {
			e.HP = 0
		}
	}
	g.removeDead()
	middle := vec{32.5, 32.5}
	if blocked {
		g.createAt(0, "ore", middle, true)
	}
	var units []*actor
	cmd := Command{Op: "assault", X: middle.x, Y: middle.y}
	for i := 0; i < size; i++ {
		v := vec{float64(i%8)*.69 - 2.4, -4 - float64(i/8)*.65}
		p := middle.add(formationQuarter(v, turn))
		if !g.clearAt(p, baseSpecs["scout"].Radius, 0, true) {
			t.Fatalf("unit %d would start on an obstacle", i)
		}
		e := g.createAt(seat, "scout", p, true)
		units = append(units, e)
		cmd.IDs = append(cmd.IDs, e.ID)
	}
	g.reveal()
	if g.teamSight[g.byPlayer[seat].Team][cell(middle)] != 2 {
		t.Fatal("centre not visible in rotational fixture")
	}
	if err := g.Command(seat, cmd); err != nil {
		t.Fatal(err)
	}
	for i, e := range units {
		if e.ord.kind != "assault" || e.ord.target != 0 {
			t.Fatal("formation changed order or participants")
		}
		if !blocked && math.Abs(distance(e.ord.goal, middle)-.81*math.Sqrt(float64(i))) > 1e-9 {
			t.Fatalf("formation changed radius for unit %d", i)
		}
		goals = append(goals, e.ord.goal)
	}
	if err := g.Command(seat, cmd); err != nil {
		t.Fatal(err)
	}
	for i, u := range units {
		if u.ord.goal != goals[i] {
			t.Fatal("repeated order changed goal")
		}
	}
	for range 80 {
		g.Step()
	}
	for _, u := range units {
		finish = append(finish, pos(u))
		if u.HP != u.MaxHP {
			t.Fatal("unexpected damage in the movement fixture")
		}
	}
	return goals, finish
}

func TestFormationFollowsHomeQuarterTurns(t *testing.T) {
	mid := vec{32.5, 32.5}
	for _, m := range []string{"ring", "delta"} {
		for _, sector := range []int{0, 1} {
			for _, c := range []struct {
				n       int
				blocked bool
			}{{1, false}, {24, false}, {1, true}, {24, true}} {
				t.Run(fmt.Sprintf("%s/sector%d/%d/%v", m, sector, c.n, c.blocked), func(t *testing.T) {
					goals, finish := formationQuarterGame(t, m, 1, 0, sector, c.n, c.blocked)
					goalError, finalError := 0., 0.
					for _, seat := range []int{1, 2} {
						for turn := 0; turn < 4; turn++ {
							next, moved := formationQuarterGame(t, m, seat, turn, sector, c.n, c.blocked)
							for i, q := range next {
								want := mid.add(formationQuarter(goals[i].sub(mid), turn))
								wantEnd := mid.add(formationQuarter(finish[i].sub(mid), turn))
								goalError = max(goalError, distance(q, want))
								finalError = max(finalError, distance(moved[i], wantEnd))
							}
						}
					}
					t.Logf("max_goal_error=%.9f max_position_error_after_80_ticks=%.6f", goalError, finalError)
					if goalError > 1e-8 {
						t.Fatal("team or absolute compass direction changed an equivalent formation")
					}
				})
			}
		}
	}
}

func TestFormationInFogDoesNotSampleHiddenObjects(t *testing.T) {
	g := New(Config{Map: "ring", Mode: "teams", Players: []Player{{ID: 1, Team: 1}, {ID: 2, Team: 2}}})
	p := g.byPlayer[1]
	var ids []int
	for _, e := range g.actors {
		if e.Owner == p.ID && e.spec.Speed > 0 {
			ids = append(ids, e.ID)
		}
	}
	q := vec{31.5, 48.5}
	c := Command{Op: "move", IDs: ids, X: q.x, Y: q.y}
	if err := g.Command(p.ID, c); err != nil {
		t.Fatal(err)
	}
	var goals []vec
	for _, id := range ids {
		goal := g.alive(id).ord.goal
		if g.View(p.ID).Fog[cell(goal)] != '0' {
			t.Fatal("fixture order has a visible goal")
		}
		goals = append(goals, goal)
	}
	if goals[0] != q {
		t.Fatal("leading unit no longer receives the literal fog click")
	}
	for _, x := range goals {
		e := g.createAt(2, "depot", x, true)
		if g.canSee(p, e) {
			t.Fatal("fixture introduced a visible obstruction")
		}
	}
	if err := g.Command(p.ID, c); err != nil {
		t.Fatal(err)
	}
	for i, id := range ids {
		if g.alive(id).ord.goal != goals[i] {
			t.Fatal("a hidden-only state change redirected the same fog command")
		}
	}
}

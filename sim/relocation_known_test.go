package sim

import "testing"

// The command-time sight envelope used to assume building centres were
// grid-aligned. The edge cell below is unseen but can contain a relocating
// enemy with a fractional centre sufficiently close to the destination.
func TestStandardRelocationHiddenFractionalCollider(t *testing.T) {
	for _, scenario := range []string{"empty", "hidden", "visible"} {
		t.Run(scenario, func(t *testing.T) {
			g := phase6Fixture("dams")
			p := g.byPlayer[2]
			q := vec{45.5, 45.5}
			e := g.createAt(p.ID, "depot", q.add(vec{-3, 0}), true)
			collider := q.add(vec{1.501, .501})
			for i := range g.teamSight[p.Team] {
				g.teamSight[p.Team][i] = 2
				p.memory[i] = g.world.terrain[i]
			}
			if scenario != "visible" {
				g.teamSight[p.Team][g.world.cell(collider)] = 1
			}
			r := siteFootprintRadius(e.Kind, e.spec.Radius)
			if !g.siteInSight(p, q, r) || !g.clearAt(q, r, e.ID, true) ||
				!g.world.buildTerrainFits(q, r) {
				t.Fatal("invalid empty approach/destination fixture")
			}
			if scenario != "empty" {
				a := g.createAt(1, "yard", collider, true)
				a.Moving = true
				a.dest = collider.add(vec{2, 0})
				if g.canSee(p, a) != (scenario == "visible") || g.clearAt(q, r, e.ID, true) {
					t.Fatal("fixture must distinguish a physically blocked location from what the seat sees")
				}
			}
			c := Command{Op: "relocate", IDs: []int{e.ID}, X: q.x, Y: q.y}
			err := g.Command(p.ID, c)
			if scenario == "visible" {
				if err == nil || e.Moving {
					t.Fatal("visible fractional collider did not reject destination")
				}
				return
			}
			if err != nil || !e.Moving || e.dest != q {
				t.Fatal("empty and hidden scene must accept identical relocation order", err)
			}
			// No further actor motion until destination physics is tested;
			// an unseen obstacle cannot have changed command admission.
			if got := g.actualRelocationFits(e, q); got != (scenario == "empty") {
				t.Fatal("true final occupancy did not distinguish counterfactual", got)
			}
		})
	}
}

func TestStandardRelocationKnownReservedFootprint(t *testing.T) {
	g := phase6Fixture("dams")
	p := g.byPlayer[2]
	q := vec{45.5, 45.5}
	e := g.createAt(p.ID, "depot", q.add(vec{-3, 0}), true)
	for i := range g.teamSight[p.Team] {
		g.teamSight[p.Team][i] = 2
		p.memory[i] = g.world.terrain[i]
	}
	other := q.add(vec{2, 0})
	r := siteFootprintRadius(e.Kind, e.spec.Radius)
	if !g.clearAt(q, r, e.ID, true) || !footprintsOverlap(q, r, other, r) {
		t.Fatal("invalid reservation fixture")
	}
	if g.buildPlans == nil {
		g.buildPlans = map[int]*buildPlan{}
	}
	g.buildPlans[4242] = &buildPlan{id: 4242, owner: p.ID, kind: "depot", site: other}
	c := Command{Op: "relocate", IDs: []int{e.ID}, X: q.x, Y: q.y}
	if err := g.Command(p.ID, c); err == nil || e.Moving {
		t.Fatal("own paid square reservation did not prevent relocation order")
	}
	delete(g.buildPlans, 4242)
	if err := g.Command(p.ID, c); err != nil || !e.Moving {
		t.Fatal("released reservation did not restore relocation admission", err)
	}
}

package sim

import (
	"reflect"
	"testing"
)

// Placement must not signal the occupancy of a neighbouring unseen
// cell. Compare counterfactual positions with identical player frames.
func TestBuildEdgeVisibility(t *testing.T) {
	for _, m := range []string{"ring", "delta"} {
		for turn := 0; turn < 2; turn++ {
			g := New(Config{Seed: int64(turn), Map: m, Mode: "ffa", Players: []Player{{ID: 1}, {ID: 2}}})
			p := g.byPlayer[1]
			w := firstActor(g, 1, "worker")
			v := g.View(1)
			found := false
			for i, f := range v.Fog {
				if f != '2' || found {
					continue
				}
				a := center(i)
				r := baseSpecs["yard"].Radius + .18
				if !g.clearAt(a, r, 0, true) {
					continue
				}
				visible := true
				for dy := -1; dy <= 1; dy++ {
					for dx := -1; dx <= 1; dx++ {
						j := cell(a.add(vec{float64(dx), float64(dy)}))
						if j < 0 || v.Fog[j] != '2' {
							visible = false
						}
					}
				}
				if !visible {
					continue
				}
				for _, d := range []vec{{1, 0}, {0, 1}, {-1, 0}, {0, -1}} {
					h := a.add(d.scale(1.51))
					j := cell(h)
					if j < 0 || v.Fog[j] == '2' || !g.clearAt(h, baseSpecs["heavy"].Radius, 0, true) {
						continue
					}
					cmd := Command{Op: "build", Kind: "yard", X: a.x, Y: a.y, IDs: []int{w.ID}}
					with := g.createAt(2, "heavy", h, true)
					g.reveal()
					if g.canSee(p, with) {
						t.Fatal("unexpected visibility")
					}
					if !reflect.DeepEqual(g.View(1), v) {
						t.Fatal("not an equivalent frame")
					}
					e1 := g.Command(1, cmd)
					if e1 == nil {
						t.Fatal("physical clearance violation")
					}
					with.HP = 0
					g.removeDead()
					g.reveal()
					e2 := g.Command(1, cmd)
					if e2 == nil || e1.Error() != e2.Error() || e1.Error() != "Для строительства осмотрите всю площадку" || !reflect.DeepEqual(g.View(1), v) {
						t.Errorf("%s turn=%d differs on hidden unit: %v / %v", m, turn, e1, e2)
					}
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("no equivalent edge found %s %d", m, turn)
			}
		}
	}
}

// The visibility envelope assumes two classes of objects. A new type
// with a larger reach needs the same change in the preview and the server.
func TestPlacementEnvelope(t *testing.T) {
	for k, s := range baseSpecs {
		if k == "relay" {
			continue
		}
		maxRadius := baseSpecs["hq"].Radius
		if s.Speed > 0 || k == "ore" {
			maxRadius = baseSpecs["ore"].Radius
		}
		if s.Radius > maxRadius {
			t.Fatalf("placement guard doesn't cover %s", k)
		}
	}
	for _, h := range starts {
		if center(cell(h)) != h {
			t.Fatal("HQ off tile centre")
		}
	}
}

package sim

import (
	"crypto/sha256"
	"fmt"
	"math"
	"testing"
)

const quarryContactMaskSHA = "1b1c2a5fb0013b8bd55a5b3392d7ab79f40f38845dd55e82edcc64eaea553093"
const quarryContactEdgesSHA = "172fd41e62138ddbd4ee2a32834f24b1fcb5d246fd03e4fed5b2bcb38e4f91ea"

func contactProfileDigest(w *world) (string, string) {
	m := fmt.Sprintf("%x", sha256.Sum256(w.terrain))
	h := sha256.New()
	for i, c := range w.contact.cells {
		fmt.Fprintf(h, "%d:%t:%d:", i, c.full, len(c.edges))
		for _, e := range c.edges {
			fmt.Fprintf(h, "%x,%x,%x,%x;", e.a.x, e.a.y, e.b.x, e.b.y)
		}
	}
	return m, fmt.Sprintf("%x", h.Sum(nil))
}
func TestQuarry154ExactHistoricalContactProfile(t *testing.T) {
	// Digests from untouched c101542 via identical overlay, not generated
	// from this candidate. 130 is historical test-only; the current fixed
	// Standard constructor installs only the exact 154 profile.
	old130 := clearanceWorld(130)
	a, b := contactProfileDigest(&old130)
	if a != "a5119804f9692f8877aeca1048390cf8f0bfe0d2d5b4724527240670099dd84a" || b != "d8ecd58d7cfaf759b599a7eeca913e86ca73f62ee2d27465803ce05c3c36b055" {
		t.Fatal("historical130 profile drift", a, b)
	}
	for _, n := range []int{2, 8} {
		g := quarryMatch(n, "teams", 42, "")
		if g == nil || g.world.width() != 154 || g.world.contact == nil {
			t.Fatal("actual fixed profile missing", n)
		}
		a, b := contactProfileDigest(&g.world)
		if a != quarryContactMaskSHA || b != quarryContactEdgesSHA {
			t.Fatal("not exact historical154 profile", a, b)
		}
		t.Logf("ACTUAL CONTACT PROFILE roster%d %s %s", n, a, b)
	}
}
func TestContactQuarryFootprintAndCache(t *testing.T) {
	for _, n := range []int{130, 154} {
		var stand world
		if n == 130 {
			stand = clearanceWorld(130)
		} else {
			stand = quarryMatch(4, "teams", 42, "").world
		}
		w := &stand
		if w.contact == nil {
			t.Fatal("missing trace", w.width())
		}
		partial, onePixel, passable := 0, 0, 0
		for i, c := range w.contact.cells {
			if len(c.edges) == 0 {
				continue
			}
			partial++
			if w.terrain[i] != '#' {
				t.Fatal("edge not reserved", i)
			}
			for _, e := range c.edges {
				if distance(e.a, e.b) > 0 && distance(e.a, e.b) < 1./12 {
					onePixel++
					break
				}
			}
			for _, r := range []float64{.26, .47} {
				at := w.center(i)
				// A real partial tile may remain traversable even when it is
				// reserved in the authoritative building mask.
				if w.terrainFits(at, r) {
					passable++
					if w.buildTerrainFits(at, r) {
						t.Fatal("reserved footprint accepted")
					}
				}
				if w.contactCenterFit(i, r) != w.terrainFits(at, r) {
					t.Fatal("cached centre differs from geometry")
				}
				x, y := w.xy(i)
				for k, d := range contactDirections {
					j := w.idx(x+d[0], y+d[1])
					q := w.center(j)
					want := w.terrainFits(at, r) && w.terrainFits(q, r) && w.clearStep(at, q, r)
					if w.contactEdgeFit(i, j, k, r) != want {
						t.Fatal("cached edge differs", i, j, k, r)
					}
				}
			}
		}
		if partial == 0 || onePixel == 0 || passable == 0 {
			t.Fatal("fixture does not exercise fractional overlap/physical travel", partial, onePixel, passable)
		}
		t.Logf("Quarry %d×%d: %d edge cells, %d <1 px clipped edge witness, %d walkable reserved body centres", w.width(), w.width(), partial, onePixel, passable)
	}
}

func TestContactQuarryWorkerHeavyBypass(t *testing.T) {
	for _, n := range []int{2, 8} {
		for _, kind := range []string{"worker", "heavy"} {
			g := New(liveBoard(quarryMap, n))
			w := &g.world
			c := w.middle()
			start := vec{math.Floor(c.x-15) + .5, math.Floor(c.y-29) + .5}
			goal := vec{math.Floor(c.x-11) + .5, math.Floor(c.y-1) + .5}
			e := g.createAt(1, kind, start, true)
			r := e.spec.Radius
			if !w.terrainFits(start, r) || !w.terrainFits(goal, r) || w.clearStep(start, goal, r) {
				t.Fatal("not an actual bypass fixture")
			}
			g.reveal()
			ref := contactReferenceDistance(w, start, goal, r)
			if math.IsInf(ref, 1) {
				t.Fatal("no reference path")
			}
			if err := g.Command(1, Command{Op: "move", IDs: []int{e.ID}, X: goal.x, Y: goal.y}); err != nil {
				t.Fatal(err)
			}
			var actual float64
			for tick := 0; tick < 600 && distance(pos(e), goal) > .13; tick++ {
				prev := pos(e)
				g.Step()
				if !w.terrainFits(pos(e), r) || !w.clearStep(prev, pos(e), r) {
					t.Fatalf("physical contact crossed: %v→%v", prev, pos(e))
				}
				actual += distance(prev, pos(e))
			}
			t.Logf("%d roster%d %s: start=%v goal=%v actualPos=%v walked=%.3f Dijkstra=%.3f ratio=%.3f", w.width(), n, kind, start, goal, pos(e), actual, ref, actual/ref)
			if distance(pos(e), goal) > .13 || actual > 1.25*ref {
				t.Errorf("ordinary move fails bypass: remaining%.3f, travelled%.3f shortest%.3f", distance(pos(e), goal), actual, ref)
			}
		}
	}
}

// Reference search is Dijkstra over exact neighbour disk sweeps. It neither
// calls the candidate route planner nor uses its cached masks or heuristic.
func contactReferenceDistance(w *world, start, goal vec, r float64) float64 {
	from, to := w.cell(start), w.cell(goal)
	d := make([]int, len(w.terrain))
	for i := range d {
		d[i] = 1 << 30
	}
	d[from] = 0
	var q routeHeap
	q.put(routeItem{i: from})
	for len(q) > 0 {
		v := q.take()
		if v.d != d[v.i] {
			continue
		}
		if v.i == to {
			return float64(v.d) / 1000
		}
		x, y := w.xy(v.i)
		p := w.center(v.i)
		for k, o := range contactDirections {
			ax, ay := x+o[0], y+o[1]
			if ax < 1 || ay < 1 || ax >= w.width()-1 || ay >= w.width()-1 {
				continue
			}
			j := w.idx(ax, ay)
			p2 := w.center(j)
			if !w.terrainFits(p2, r) || !w.clearStep(p, p2, r) {
				continue
			}
			edge := 1000
			if k >= 4 {
				edge = 1414
			}
			if nd := v.d + edge; nd < d[j] {
				d[j] = nd
				q.put(routeItem{i: j, s: nd, d: nd})
			}
		}
	}
	return math.Inf(1)
}

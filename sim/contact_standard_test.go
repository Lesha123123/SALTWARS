package sim

import (
	"crypto/sha256"
	"fmt"
	"testing"
)

func phase6Fixture(id string) *Game {
	return New(Config{Map: id, Expanded: true, Mode: "teams", Objective: "control", Players: []Player{{ID: 1, Faction: "forge", Team: 1}, {ID: 2, Faction: "drift", Team: 2}}})
}
func TestStandardExactContactAndFootprint(t *testing.T) {
	for _, id := range []string{"dams", "reservoir", "ring", "delta"} {
		g := phase6Fixture(id)
		w := &g.world
		if w.contact == nil {
			t.Fatal(id, "missing precise profile")
		}
		edges, subpx, walkable := 0, 0, 0
		for i, c := range w.contact.cells {
			if len(c.edges) == 0 {
				continue
			}
			edges++
			if w.terrain[i] != '#' {
				t.Fatal(id, "unreserved touched edge", i)
			}
			for _, e := range c.edges {
				if d := distance(e.a, e.b); d > 0 && d < 1./12 {
					subpx++
					break
				}
			}
			x, y := w.xy(i)
			for _, r := range []float64{.26, .47} {
				at := w.center(i)
				want := w.contactFits(at, r, nil)
				if w.contactCenterFit(i, r) != want {
					t.Fatal(id, "center cache geometry", i, r)
				}
				if want && w.terrainFits(at, r) {
					walkable++
					if w.buildTerrainFits(at, r) {
						t.Fatal(id, "physically walkable but reserved edge allowed building", i)
					}
				}
				for k, d := range contactDirections {
					j := w.idx(x+d[0], y+d[1])
					q := w.center(j)
					want := w.contactFits(at, r, nil) && w.contactFits(q, r, nil) && w.contactClearStep(at, q, r)
					if w.contactEdgeFit(i, j, k, r) != want {
						t.Fatal(id, "swept edge cache", i, j, r)
					}
				}
			}
		}
		if id == "dams" {
			if edges != 0 {
				t.Fatal("authored rectangles changed")
			}
		} else if edges == 0 || subpx == 0 || walkable == 0 {
			t.Fatal(id, "missing partial-cell witness", edges, subpx, walkable)
		}
		a, b := contactProfileDigest(w)
		exact := map[string][2]string{
			"dams":      {"e0e62f9a77140479bfda36ee7d7aa61df64eede40b7a78dd7adfebb793ac56eb", "753262e7358b2bf9dd96e396878c0b0d18f6869edd18beb97824a47bc25a3457"},
			"reservoir": {"5e87ec2fb57d6ff1502a784ade708216cf50adc15252ce93466fc145c93dd341", "faa8c7b2ecb3c851cbbac548ceb47b8b09082830ada51db51a0627f778a0acbf"},
			"ring":      {"8468a84560fb1a5d39a23fc9a2cceba9caf46a76e62d84482d0fff53d714071f", "a0c3bea2c1df8382ae4bef9578900859ef31c10dbdaa22eddbc9afe99ecc0b63"},
			"delta":     {"4fde3c3a585dd01048313a93526cbd1fda8e0ddd677b5cd9b886a232c7450ad0", "68943ca3d7dda51815cf88ce4dee051e86a1b6dc8f9582b5d55310c6ab627a64"},
		}
		if exact[id] != [2]string{a, b} {
			t.Fatal(id, "exact profile drift", a, b)
		}
		another := phase6Fixture(id)
		c, d := contactProfileDigest(&another.world)
		if a != c || b != d || another.world.contact != w.contact {
			t.Fatal(id, "immutable profile not fixed")
		}
		t.Logf("%s mask=%s edge=%s partial=%d <1px=%d walkable reserved=%d", id, a, b, edges, subpx, walkable)
	}
}

func TestRingDaisElevationFixedAcrossGates(t *testing.T) {
	g := phase6Fixture("ring")
	w := &g.world
	tags := w.elevation
	counts := map[byte]int{}
	if len(tags) != len(w.terrain) {
		t.Fatal("Ring elevation absent")
	}
	for i, tag := range []byte(tags) {
		counts[tag]++
		if w.contact.gateMask[i] && tag != elevRamp {
			t.Fatal("door geometry revealed as changed elevation", i)
		}
		if tag == elevHigh && w.ground(i) {
			x, y := w.xy(i)
			for _, d := range contactDirections {
				j := w.idx(x+d[0], y+d[1])
				if w.ground(j) && tags[j] == elevLow {
					t.Fatal("unramped step", i, j)
				}
			}
		}
	}
	if counts[elevHigh] == 0 || counts[elevLow] == 0 || counts[elevRamp] == 0 || counts[elevCliff] == 0 {
		t.Fatal("incomplete meaningful Ring height", counts)
	}
	found := false
	for i, tag := range []byte(tags) {
		if tag != elevHigh || !w.ground(i) {
			continue
		}
		for _, d := range contactDirections {
			for j := 6; j <= 12; j++ {
				x, y := w.xy(i)
				k := w.idx(x+d[0]*j, y+d[1]*j)
				if k >= 0 && w.ground(k) && tags[k] == elevLow && w.sightFrom(i)(k) && w.fireRay(i, k) {
					if w.sightFrom(k)(i) {
						t.Fatal("low sees high without scout")
					}
					found = true
					break
				}
			}
		}
		if found {
			break
		}
	}
	if !found {
		t.Fatal("no real downhill optical witness")
	}
	for _, s := range g.baseSites {
		if !w.flatFoundation(vec{s.X, s.Y}, 1.) {
			t.Fatal("HQ pad lost flat foundation", s)
		}
	}
	for _, s := range g.deposits {
		if !w.flatFoundation(vec{s.X, s.Y}, .25) {
			t.Fatal("salt position lost flat foundation", s)
		}
	}
	w.openPasses()
	if w.elevation != tags {
		t.Fatal("opening door changed public elevation")
	}
	another := phase6Fixture("ring")
	if another.world.elevation != tags || another.world.passOpen {
		t.Fatal("other room got shared door state")
	}
	for _, id := range []string{"dams", "reservoir", "delta"} {
		if phase6Fixture(id).world.elevation != "" {
			t.Fatal("artificial height in flat map", id)
		}
	}
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(tags)))
	if digest != "ae03dc55d4ee9e83a8ea9cfb4e3082c5a5153f04c5dd6d5c7b38a65846c8d03b" {
		t.Fatal("Ring elevation drift", digest)
	}
	t.Log("Ring actual tags SHA", digest, counts)
}

// A destination can become occupied while a real unit is already moving.
// The accepted plan is not a physical barrier in transit, but a final
// shared foundation cell is not a successful stopping position.
func TestRelocationFinalNewReservedCell(t *testing.T) {
	for _, plan := range []bool{false, true} {
		g := phase6Fixture("dams")
		q := vec{45.5, 45.5}
		e := g.createAt(2, "depot", q.add(vec{-.10, 0}), true)
		other := q.add(vec{2, 0})
		if !g.world.flatFoundation(q, e.spec.Radius+.18) || !g.clearAt(q, e.spec.Radius+.18, e.ID, true) {
			t.Fatal("invalid clear fixture")
		}
		e.dest = q
		e.Moving = true
		if plan {
			if g.buildPlans == nil {
				g.buildPlans = make(map[int]*buildPlan)
			}
			g.buildPlans[4242] = &buildPlan{id: 4242, owner: 2, kind: "depot", site: other}
		} else {
			g.createAt(2, "depot", other, true)
		}
		if !g.clearAt(q, e.spec.Radius+.18, e.ID, true) {
			t.Fatal("fixture is circle blocked, not square-only")
		}
		before := pos(e)
		g.stepSites()
		if e.Moving || pos(e) != before {
			t.Fatal("invalid final footprint settled", plan)
		}
		if plan {
			delete(g.buildPlans, 4242)
		} else {
			for _, a := range g.solids {
				if pos(a) == other {
					a.HP = 0
				}
			}
		}
		e.Moving = true
		g.stepSites()
		if e.Moving || pos(e) != q {
			t.Fatal("valid final destination did not settle", plan, pos(e))
		}
	}
}

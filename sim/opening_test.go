package sim

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"testing"
)

func TestMatchWaypointsDoNotShareRecon(t *testing.T) {
	for _, m := range RadialMaps() {
		for _, seed := range []int64{0, 1, 6, 1024} {
			g := New(Config{Seed: seed, Map: m.ID, Players: []Player{{ID: 1}, {ID: 8}}})
			v := g.View(1)
			if len(v.Stations) != 3 {
				t.Fatal(m.ID, len(v.Stations))
			}
			// Public owner changes only at an actual server capture;
			// no live neutral actor or progress can leak through the markers.
			for i, r := range g.stations {
				st := v.Stations[i]
				if st.X != wirePos(r.X) || st.Y != wirePos(r.Y) || st.Owner != 0 {
					t.Fatal("wrong public marker", st)
				}
				raw, _ := json.Marshal(st)
				var point map[string]any
				if err := json.Unmarshal(raw, &point); err != nil || len(point) != 3 {
					t.Fatal("extra station data", string(raw))
				}
			}
			s := g.View(8)
			if !reflect.DeepEqual(v.Stations, s.Stations) {
				t.Fatal("mismatched public markers")
			}
			v.Stations[0].Y = 0
			if g.View(1).Stations[0].Y == 0 {
				t.Fatal("snapshots share mutable marker storage")
			}
		}
	}
}
func TestAbandonedRelayCannotReportHiddenCapture(t *testing.T) {
	g := newDuels(0)
	r := firstActor(g, 0, "relay")
	a, b := fixtureScout(g, 2), fixtureScout(g, 7)
	a.X, a.Y = r.X-1.6, r.Y
	steps(g, 55)
	if r.Owner != 2 {
		t.Fatal("not captured")
	}
	a.X, a.Y = 32.5, 10.5
	steps(g, 30)
	b.X, b.Y = r.X+1.6, r.Y
	steps(g, 15)
	if r.claim <= 0 || r.Owner != 2 {
		t.Fatal("takeover not underway")
	}
	s := g.View(2)
	if s.Fog[cell(pos(r))] != '1' || g.canSee(g.byPlayer[2], r) {
		t.Fatal("ownership exposed live station")
	}
	for _, e := range s.Entities {
		if e.ID == r.ID || e.ID == b.ID {
			t.Fatal("hidden capture leaked", e)
		}
	}
	for _, v := range s.Events {
		if v.Target == r.ID || v.Target == b.ID {
			t.Fatal("event exposed station capture", v)
		}
	}
	steps(g, 50)
	if r.Owner != 7 {
		t.Fatal("retake failed")
	}
	for _, e := range g.View(2).Events {
		if e.Kind == "capture" {
			t.Fatal("unseen capture notified old owner", e)
		}
	}
}

func TestFactionRoles(t *testing.T) {
	for _, m := range RadialMaps() {
		for _, f := range Catalog().Factions {
			g := New(Config{Map: m.ID, Players: []Player{{ID: 1, Faction: f.ID}, {ID: 2, Faction: "forge"}}})
			sc := fixtureScout(g, 1)
			wk := firstActor(g, 1, "worker")
			if (sc.spec.Sight > 8) != (f.ID == "prism") || sc.spec.Speed != roster[f.ID]["scout"].speed || (wk.spec.Speed > 2.45) != (f.ID == "drift") {
				t.Fatal("wrong faction effects", m.ID, f.ID)
			}
			if (specFor(f.ID, "yard").Seconds < 15) != (f.ID == "forge") {
				t.Fatal("wrong build bonus", f.ID)
			}
			h := g.byPlayer[1].home
			if err := g.Command(1, Command{Op: "build", IDs: []int{wk.ID}, Kind: "yard", X: h.x + 3, Y: h.y}); err != nil {
				t.Fatal(err)
			}
			y := firstActor(g, 1, "yard")
			for y.Build < 1 && g.tick < 300 {
				g.Step()
			}
			if y.Build != 1 {
				t.Fatal("incomplete", m.ID, f.ID)
			}
			elapsed := float64(g.tick) / Hz
			steps(g, 600-g.tick)
			sc.X, sc.Y = 32.5, 32.5
			g.reveal()
			t.Logf("map=%s faction=%s worker speed=%.3f scout speed=%.3f scout vision=%.0f build=%.1fs mined_60=%d centre_scout_visible=%d", m.ID, f.ID, wk.spec.Speed, sc.spec.Speed, sc.spec.Sight, elapsed, g.byPlayer[1].mined, len(g.world.visibleFrom(cell(pos(sc)), int(sc.spec.Sight))))
		}
	}
}

// Each of the opposite physical starts pays for the same scout at tick
// zero. Probe the actual reachable formation envelope with normal movement.
func TestOpeningRouteMatrix(t *testing.T) {
	for _, m := range RadialMaps() {
		for _, count := range []int{2, 4, 8} {
			var arrivals [8][3]int
			for seat := range arrivals {
				for station := range arrivals[seat] {
					g := New(Config{Map: m.ID, Seed: int64(seat), Players: previewPlayers(count, "ffa")})
					h := g.byPlayer[1].hq
					if err := g.Command(1, Command{Op: "train", IDs: []int{h}, Kind: "scout"}); err != nil {
						t.Fatal(err)
					}
					steps(g, int(baseSpecs["scout"].Seconds*Hz)+2)
					e := firstActor(g, 1, "scout")
					if e == nil {
						t.Fatal("ordinary scout production")
					}
					r := pos(g.stations[station])
					goal := r.add(g.byPlayer[1].home.sub(r).unit().scale(1.7))
					if err := g.Command(1, Command{Op: "move", IDs: []int{e.ID}, X: goal.x, Y: goal.y}); err != nil {
						t.Fatal(err)
					}
					for g.tick < 85*Hz {
						g.Step()
						if distance(pos(e), r) < captureRadius && g.world.clearRay(g.world.cell(pos(e)), g.world.cell(r)) {
							arrivals[seat][station] = g.tick
							break
						}
					}
					if arrivals[seat][station] == 0 {
						t.Errorf("%s n%d seat%d station%d never reached: %v, order=%+v", m.ID, count, seat, station, pos(e), e.ord)
					}
				}
			}
			t.Logf("%s n%d first arrival ticks (%v)", m.ID, count, arrivals)
			for i := 0; i < 4; i++ {
				for s, opp := range [...]int{0, 2, 1} {
					if absInt(arrivals[i][s]-arrivals[i+4][opp]) > 35 {
						t.Errorf("%s n%d first arrivals not opposite-symmetric: %v", m.ID, count, arrivals)
					}
				}
			}
		}
	}
}
func TestCombatCannotCrossTerrainOrRange(t *testing.T) {
	for _, d := range []float64{2.8, 4.2} {
		for _, wall := range []bool{false, true} {
			t.Run(fmt.Sprintf("%.1f/wall=%t", d, wall), func(t *testing.T) {
				g := newDuels(1)
				g.world.sightCache = map[int][]uint16{}
				a := g.createAt(2, "guard", vec{31.5, 32.5}, true)
				b := g.createAt(7, "guard", vec{31.5 + d, 32.5}, true)
				if wall {
					g.world.terrain[idx(33, 32)] = '#'
				}
				g.reveal()
				g.fillBuckets()
				if wall {
					g.teamSight[g.team(2)][cell(pos(b))] = 2
				}
				want := !wall && d <= a.spec.Range+b.spec.Radius*.58
				if got := g.idleFire(a); got != want {
					t.Fatal("shot eligibility", got, want)
				}
				g.applyHits()
				if (b.HP < b.MaxHP || b.Shield < b.spec.Shield) != want {
					t.Fatal("range or terrain ignored")
				}
			})
		}
	}
}
func TestRefunds(t *testing.T) {
	g := newDuels(0)
	p := g.byPlayer[2]
	ids := []int{p.hq}
	for _, k := range []string{"worker", "scout"} {
		if err := g.Command(2, Command{Op: "train", IDs: ids, Kind: k}); err != nil {
			t.Fatal(err)
		}
	}
	steps(g, 1)
	if err := g.Command(2, Command{Op: "cancel", IDs: ids}); err != nil {
		t.Fatal(err)
	}
	if p.ore != startOre-40 {
		t.Fatal("unqueued unit refund", p.ore)
	}
	if err := g.Command(2, Command{Op: "cancel", IDs: ids}); err != nil {
		t.Fatal(err)
	}
	if p.ore != startOre-10 {
		t.Fatal("in-progress unit refund", p.ore)
	}
	if err := g.Command(2, Command{Op: "build", IDs: mineWorkers(g, 2), Kind: "yard", X: p.home.x + 3, Y: p.home.y}); err != nil {
		t.Fatal(err)
	}
	steps(g, 20)
	y := firstActor(g, 2, "yard")
	expected := p.ore + int(math.Floor(float64(y.spec.Cost)*(.75-.45*y.Build)))
	cancel := Command{Op: "cancel", IDs: []int{y.ID}}
	if err := g.Command(2, cancel); err != nil {
		t.Fatal(err)
	}
	if p.ore != expected || g.Command(2, cancel) == nil || p.ore != expected {
		t.Fatal("refund not atomic", p.ore, expected)
	}
}

package sim

import (
	"crypto/sha256"
	"fmt"
	"reflect"
	"testing"
)

// Geometry digest encodes exact ordered static terrain, public descriptors,
// ore actors and stock/cluster/rich attributes, station IDs/coordinates, and
// player/HQ placement from each independently accepted source revision.
// Same serialization as the separate Quarry/Dams port witness.
func TestFiveMapsExactGeometryAndRelayPolicy(t *testing.T) {
	witnesses := []struct {
		id                  string
		size, veins, points int
		eliminationRelays   bool
		terrain, digest     string
	}{
		{"dams", 154, 58, 2, false, "e0e62f9a77140479bfda36ee7d7aa61df64eede40b7a78dd7adfebb793ac56eb", "c6832edc545f9008561e74e9c6c42aa159a7d99d848cf8030a4d67f3feffff33"},
		{"quarry", 154, 59, 3, true, "ea40a377bd1b39185d1c6710ed315727b76e8aa065f19dea921a4b1ca251e311", "60dd8b9c9646d1f1a5a2818a32a0d5fef351284b3141d6d08e014a006ead7645"},
		{"reservoir", 154, 60, 1, false, "2e9d732c75ab02d700faf75aa74c923246780dddf34207d32967ca4986eb1aa8", "dbbe40eb34b4b9cee5324b474d568254c468e5b71aaf21886e2d5906f0a2310c"},
		{"delta", 178, 56, 3, true, "21f64d22fa500b2a2314f2a628a5d3c80c9d8b0ee933c1409b5a47664e427a4c", "d76920293c1b5973720c69513e5e387ebd276dad7f799e641fce4f5457ee0fa9"},
		{"ring", 154, 60, 3, true, "a12039705f49aa4683812d013bfa1750ac243e3e6daf584210da0e4d24d5dbd9", "cc7d39246bb662d6caf867f4adc56d9e6dddaae5b657591c9c5474b6a2a8bea4"},
	}
	for _, w := range witnesses {
		t.Run(w.id, func(t *testing.T) {
			h := sha256.New()
			cases := 0
			for _, objective := range []string{"elimination", "control"} {
				for _, mode := range []string{"teams", "ffa"} {
					for n := 2; n <= 8; n++ {
						if mode == "teams" && n%2 != 0 {
							continue
						}
						for _, seed := range []int64{0, 7, 512} {
							cfg := Config{Expanded: true, Map: w.id, Mode: mode, Objective: objective, Seed: seed}
							for i := 0; i < n; i++ {
								cfg.Players = append(cfg.Players, Player{ID: i + 1, Team: i%2 + 1, Faction: []string{"forge", "drift", "prism", "bastion"}[i%4]})
							}
							g := New(cfg)
							if g == nil || !g.standard || g.world.width() != w.size || len(g.baseSites) != 16 || len(g.deposits) != w.veins || len(g.world.publicStarts()) != 8 {
								t.Fatal("static dispatch/geometry count", mode, n, seed)
							}
							terrain := g.world.terrain
							if w.id == quarryMap {
								if g.world.contact == nil || fmt.Sprintf("%x", sha256.Sum256(terrain)) != quarryContactMaskSHA {
									t.Fatal("missing or non-historical Quarry contour", mode, n, seed)
								}
								// Keep the accepted source witness EXACT: only the derived
								// physical/build terrain is intentionally corrected. All other
								// static fields including ore IDs, positions and stock still
								// compare against the original independent source digest.
								terrain = quarryStandardCoarseWorld().terrain
							} else {
								const damSHA = "e0e62f9a77140479bfda36ee7d7aa61df64eede40b7a78dd7adfebb793ac56eb"
								actual := map[string]string{"dams": damSHA, "reservoir": "5f528c1f1d61fc52565584278bb1a3e5b40e249d9544b7dd9ebfb6adae21bd8b", "delta": "4fde3c3a585dd01048313a93526cbd1fda8e0ddd677b5cd9b886a232c7450ad0", "ring": "8468a84560fb1a5d39a23fc9a2cceba9caf46a76e62d84482d0fff53d714071f"}
								if g.world.contact == nil || fmt.Sprintf("%x", sha256.Sum256(terrain)) != actual[w.id] {
									t.Fatal("authored contour changed", w.id, mode, n, seed)
								}
								switch w.id {
								case damsMap:
									terrain = damsStandardWorld().terrain
								case reservoirMap:
									terrain = reservoirStandardWorld().terrain
								case "delta":
									terrain = deltaStandardWorld().terrain
								case ringMap:
									terrain = ringStandardWorld().terrain
								}
							}
							if fmt.Sprintf("%x", sha256.Sum256(terrain)) != w.terrain {
								t.Fatal("changed accepted coarse map mask", w.id, mode, n, seed)
							}
							v := g.View(0)
							if objective == "elimination" {
								pts := 0
								if w.eliminationRelays {
									pts = w.points
								}
								if g.end != 0 || v.EndTick != 0 || v.Goal != 0 || len(g.stations) != pts {
									t.Fatal("elimination actor/score/timer policy", w.id)
								}
							} else if g.end != 15*60*Hz || v.Goal != relayGoal || len(g.stations) != w.points {
								t.Fatal("control actor/score/timer policy", w.id)
							}
							fmt.Fprintf(h, "case:%s:%s:%d:%d:%d:%d:", objective, mode, n, seed, g.end, g.equalRelayPoints)
							h.Write(terrain)
							for _, s := range g.world.publicStarts() {
								fmt.Fprintf(h, "S:%x,%x;", s.x, s.y)
							}
							for _, s := range g.baseSites {
								fmt.Fprintf(h, "B:%x,%x;", s.X, s.Y)
							}
							for _, s := range g.deposits {
								fmt.Fprintf(h, "D:%x,%x;", s.X, s.Y)
							}
							for _, a := range g.solids {
								if a.Kind == "ore" {
									fmt.Fprintf(h, "O:%d:%x,%x:%d,%d:%d:%t;", a.ID, a.X, a.Y, a.HP, a.MaxHP, a.oreCluster, a.rich)
								}
							}
							for _, a := range g.stations {
								fmt.Fprintf(h, "R:%d:%x,%x;", a.ID, a.X, a.Y)
							}
							for _, p := range g.players {
								a := g.alive(p.hq)
								if a == nil {
									t.Fatal("no HQ")
								}
								fmt.Fprintf(h, "H:%d:%d:%d:%x,%x:%x,%x;", p.ID, p.Team, p.hq, p.home.x, p.home.y, a.X, a.Y)
							}
							cases++
						}
					}
				}
			}
			got := fmt.Sprintf("%x", h.Sum(nil))
			if cases != 66 || got != w.digest {
				t.Fatal("changed accepted source geometry/assignment", cases, got, w.digest)
			}
			t.Logf("STATIC_WITNESS %s cases=%d sha256=%s", w.id, cases, got)
		})
	}
}

// Default and unknown native configurations keep the old Classic radial
// fallback. Standard now selects the same static Ring and admits teams
// only after normalizing the historical default.
func TestFiveMapsDefaultFallback(t *testing.T) {
	for _, expanded := range []bool{false, true} {
		for _, id := range []string{"", "unknown"} {
			cfg := liveBoard(ringMap, 4)
			cfg.Expanded = expanded
			cfg.Seed = 512
			reference := New(cfg)
			cfg.Map = id
			g := New(cfg)
			if g == nil || reference == nil || g.world.width() != reference.world.width() || !reflect.DeepEqual(g.world.terrain, reference.world.terrain) || !reflect.DeepEqual(g.baseSites, reference.baseSites) || !reflect.DeepEqual(g.deposits, reference.deposits) || !reflect.DeepEqual(g.View(1), reference.View(1)) {
				t.Fatal("fallback drift", id, expanded)
			}
			odd := liveBoard(id, 3)
			odd.Expanded = expanded
			if admitted := New(odd) != nil; admitted == expanded {
				t.Fatal("fallback team gate", id, expanded)
			}
		}
	}
}

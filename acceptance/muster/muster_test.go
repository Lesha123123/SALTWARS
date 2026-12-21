package muster

import (
	"contour/sim"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestPrepareAndFight(t *testing.T) {
	if os.Getenv("KONTUR_MUSTER") == "" {
		t.Skip("set KONTUR_MUSTER to a fresh output directory")
	}
	path := os.Getenv("KONTUR_MUSTER")
	if err := os.Mkdir(path, 0755); err != nil {
		t.Fatal(err)
	}
	type result struct {
		Preparation                                  Record
		Error                                        string
		LiveDigest                                   string
		PeakScoutsNearCenter, Remaining, LosingSeats int
		Battles                                      [][2]int
	}
	modes := []string{"teams", "ffa"}
	if os.Getenv("KONTUR_MUSTER_FINAL") == "1" {
		modes = modes[:1]
	}
	for i, mode := range modes {
		cfg := Config(121701)
		cfg.Mode = mode
		policy := Policy{RotateStandby: true, StayHome: mode == "ffa"}
		g, rec, err := Prepare(cfg, policy)
		r := result{Preparation: rec}
		if err != nil {
			r.Error = err.Error()
			t.Errorf("%s %+v: %v", mode, policy, err)
		} else {
			hash := sha256.New()
			for id := 1; id <= Seats; id++ {
				s := g.View(id)
				if err := json.NewEncoder(hash).Encode(s); err != nil {
					t.Fatal(err)
				}
				cmd := BattleOrders(g, id)
				if len(cmd.IDs) != 24 || len(own(s, id, "worker")) != 12 || s.Cap != Full || s.Pop != Full || s.Over {
					t.Fatalf("invalid roster for %d", id)
				}
			}
			for id := 1; id <= Seats; id++ {
				if err := g.Command(id, BattleOrders(g, id)); err != nil {
					t.Fatal(err)
				}
			}
			for step := 1; step <= 45*sim.Hz; step++ {
				g.Step()
				if step%2 != 0 {
					continue
				}
				near, live, losing := 0, 0, 0
				for id := 1; id <= Seats; id++ {
					s := g.View(id)
					scouts := own(s, id, "scout")
					if len(scouts) < 24 {
						losing++
					}
					for _, e := range scouts {
						live++
						if math.Hypot(e.X-float64(s.W)/2, e.Y-float64(s.H)/2) < 10 {
							near++
						}
					}
					if err := json.NewEncoder(hash).Encode(s); err != nil {
						t.Fatal(err)
					}
				}
				r.PeakScoutsNearCenter = max(near, r.PeakScoutsNearCenter)
				r.Remaining = live
				r.LosingSeats = losing
				r.Battles = append(r.Battles, [2]int{live, near})
			}
			if r.PeakScoutsNearCenter < 1 || r.Remaining == 192 {
				t.Error("battle not observed")
			}
			r.LiveDigest = fmt.Sprintf("%x", hash.Sum(nil))
		}
		out, err := json.MarshalIndent(r, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(path, fmt.Sprintf("run-%d.json", i)), append(out, '\n'), 0644); err != nil {
			t.Fatal(err)
		}
		t.Logf("%+v: tick=%d, first_full=%v, near=%d, alive=%d, error=%q", policy, rec.Steps, rec.FirstFull, r.PeakScoutsNearCenter, r.Remaining, r.Error)
	}
}

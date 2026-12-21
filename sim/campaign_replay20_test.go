package sim

import (
	"encoding/csv"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
)

func TestPreviewCampaignReplaysDoNotDiverge(t *testing.T) {
	dir := os.Getenv("SIM20_REPLAY_DIR")
	if dir == "" {
		t.Skip("set SIM20_REPLAY_DIR to the archived CSV directory")
	}
	for _, name := range []string{"duels-control.csv", "duels-elimination.csv", "matrix-control.csv", "matrix-elimination.csv"} {
		t.Run(name, func(t *testing.T) {
			f, err := os.Open(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			rows, err := csv.NewReader(f).ReadAll()
			if err != nil || len(rows) < 3 {
				t.Fatalf("invalid CSV: %v", err)
			}
			field := make(map[string]int, len(rows[0]))
			for i, k := range rows[0] {
				field[k] = i
			}
			type gameRows struct {
				key     string
				columns [][]string
			}
			var games []gameRows
			for i := 1; i < len(rows); {
				a := rows[i]
				count, _ := strconv.Atoi(a[field["size"]])
				if count < 2 || count > 8 || i+count > len(rows) {
					t.Fatalf("bad game length at row %d", i)
				}
				games = append(games, gameRows{a[field["world_size"]], rows[i : i+count]})
				i += count
			}
			selected := map[int]bool{0: true, len(games) / 2: true, len(games) - 1: true}
			if name[:6] == "matrix" {
				for _, want := range []string{"65", "77", "89"} {
					for i, g := range games {
						if g.key == want {
							selected[i] = true
							break
						}
					}
				}
			}
			for index := range games {
				if !selected[index] {
					continue
				}
				want := games[index].columns
				r := want[0]
				n := func(k string) int {
					x, e := strconv.Atoi(r[field[k]])
					if e != nil {
						t.Fatal(e)
					}
					return x
				}
				c := matchCase{mapID: r[field["map"]], mode: r[field["mode"]], count: n("size"), rotation: n("rotation"),
					block: n("block"), seed: int64(n("seed")), design: r[field["design"]], objective: r[field["objective"]]}
				if c.design == "paired_strategy" || c.design == "paired_faction" {
					for i, q := range want {
						faction, policy := -1, -1
						for j, k := range [...]string{"forge", "drift", "prism"} {
							if q[field["faction"]] == k {
								faction = j
							}
						}
						for j, k := range botProfiles {
							if q[field["strategy"]] == k {
								policy = j
							}
						}
						if faction < 0 || policy < 0 {
							t.Fatal("different profile list")
						}
						c.dual[(i+c.block%2)%2] = faction*4 + policy
					}
				}
				got := botCase(c).rows
				if !reflect.DeepEqual(got, want) {
					for i := range got {
						for j, x := range got[i] {
							if x != want[i][j] {
								t.Fatalf("match %d seed=%d row=%d column=%s want=%q got=%q", index, c.seed, i, rows[0][j], want[i][j], x)
							}
						}
					}
					t.Fatalf("different row count seed %d: %d != %d", c.seed, len(got), len(want))
				}
				t.Logf("match %d seed %d %s %dx%d: all %d ledger rows × %d fields agree", index, c.seed, c.mapID, c.count, len(want), len(want), len(rows[0]))
			}
		})
	}
}

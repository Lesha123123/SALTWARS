package sim

import "testing"

func TestAutomaticAndExplicitMiningAssignments(t *testing.T) {
	for _, m := range RadialMaps() {
		for seat := range starts {
			g := New(Config{Players: []Player{{ID: 1}, {ID: 8}}, Map: m.ID, Seed: int64(seat)})
			p := g.byPlayer[1]
			a := firstActor(g, 1, "worker")
			initial := g.alive(a.ord.target)
			for i := 0; i < 3; i++ {
				if err := g.Command(1, Command{Op: "train", IDs: []int{p.hq}, Kind: "worker"}); err != nil {
					t.Fatal(err)
				}
			}
			steps(g, 250)
			ws := mineWorkers(g, 1)
			if len(ws) != 6 {
				t.Fatal("worker training blocked")
			}
			counts := map[int]int{}
			for _, w := range ws {
				counts[g.alive(w).ord.target]++
			}
			if len(counts) != 2 || counts[initial.ID] != 3 {
				t.Fatalf("%s/%d expected 3+3, got %v", m.ID, seat, counts)
			}
			if err := g.Command(1, Command{Op: "mine", IDs: ws, Target: initial.ID}); err != nil {
				t.Fatal(err)
			}
			steps(g, 20)
			if initial.miners[1] != 6 || mineTicks(int(initial.miners[1])) != 64 {
				t.Fatal("manual order overwritten")
			}
			for _, w := range ws {
				if e := g.alive(w); e.ord.kind != "mine" || e.ord.target != initial.ID {
					t.Fatal("manual choice lost")
				}
			}
			if err := g.Command(1, Command{Op: "stop", IDs: ws[3:]}); err != nil {
				t.Fatal(err)
			}
			steps(g, 1)
			if initial.miners[1] != 3 || mineTicks(int(initial.miners[1])) != 34 {
				t.Fatal("mine cooldown remained after release")
			}
		}
	}
}
func TestSaturationActualCadence(t *testing.T) {
	for _, n := range []int{1, 3, 4, 6, 7} {
		g := newDuels(0)
		crew := mineWorkers(g, 2)
		q := g.alive(g.alive(crew[0]).ord.target)
		for len(crew) < n {
			w := g.createAt(2, "worker", vec{q.X + 1.12, q.Y}, true)
			crew = append(crew, w.ID)
		}
		for i, id := range crew {
			w := g.alive(id)
			if i >= n {
				setOrder(w, "", vec{}, 0)
				continue
			}
			w.X, w.Y = q.X+1.12, q.Y
			setOrder(w, "mine", vec{}, q.ID)
		}
		// Foreign orders must have no effect on the local threshold even on the
		// same deposit. We inspect a specific local worker's cargo, not total ore.
		other := firstActor(g, 7, "worker")
		setOrder(other, "mine", vec{}, q.ID)
		expected := 34 + max(0, n-3)*10
		w := g.alive(crew[0])
		steps(g, expected-1)
		if w.cargo != 0 {
			t.Fatal("picked up early", n, w.cargo)
		}
		g.Step()
		if w.cargo != 6 {
			t.Fatal("unexpected work interval", n, w.work, w.cargo)
		}
	}
}

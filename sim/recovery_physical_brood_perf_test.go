package sim

import (
	"runtime"
	"slices"
	"testing"
	"time"
)

// This exact source is copied into detached, independently accepted A
// 130be717 and sealed B. See prereg; never used as a broad regression.
func TestRecoveryPhysicalBroodMatchedPerf(t *testing.T) {
	runtime.GOMAXPROCS(2)
	cfg := liveBoard("dams", 4)
	cfg.Seed = 42
	g := New(cfg)
	if g == nil {
		t.Fatal("predeclared board unavailable")
	}
	for _, p := range g.players {
		in := g.world.middle().sub(p.home).unit()
		q := g.world.center(g.world.cell(p.home.add(in.scale(14))))
		fixtureOpenPatch(g, q, 8)
		for _, at := range []vec{q.add(vec{-3, -2}), q.add(vec{3, -2})} {
			spot := g.freeSpot(at, "depot", 0, true)
			if g.world.cell(spot) < 0 {
				t.Fatal("cap fixture")
			}
			g.createAt(p.ID, "depot", spot, true)
		}
		for i := range 8 {
			z := q.add(vec{float64(i%4)*1.15 - 1.725, float64(i/4)*1.15 + 1})
			spot := g.freeSpot(z, "scout", 0, true)
			if g.world.cell(spot) < 0 {
				t.Fatal("ordinary scout fixture")
			}
			a := g.createAt(p.ID, "scout", spot, true)
			setOrder(a, "hold", vec{}, 0)
		}
	}
	for _, u := range g.actors {
		if u.Kind == "worker" {
			setOrder(u, "hold", vec{}, 0)
		}
	}
	g.fillBuckets()
	g.reveal()
	p := g.byPlayer[4]
	h := g.alive(p.hq)
	ore := p.ore
	for range 2 {
		if err := g.Command(p.ID, Command{Op: "train", IDs: []int{h.ID}, Kind: "worker"}); err != nil {
			t.Fatal("identical paid order", err)
		}
	}
	if ore-p.ore != 100 {
		t.Fatal("identical debit", ore, p.ore)
	}
	// Prevent completed workers' ordinary mining from making the geometry
	// differ merely because B's physical emergence point differs from A.
	freezeNewWorkers := func() {
		for _, u := range g.actors {
			if u.Kind == "worker" && u.ord.kind != "hold" {
				setOrder(u, "hold", vec{}, 0)
			}
		}
	}
	runtime.GC()
	for range 40 {
		g.Step()
		freezeNewWorkers()
		for i := 1; i <= 4; i++ {
			g.View(i)
		}
	}
	step, view := make([]int64, 160), make([]int64, 160)
	minActors, maxActors, peakBodies, minOrdinary, maxOrdinary, maxView := 1<<30, 0, 0, 1<<30, 0, 0
	for i := range 160 {
		at := time.Now()
		g.Step()
		step[i] = time.Since(at).Nanoseconds()
		freezeNewWorkers()
		at = time.Now()
		visible := 0
		for seat := 1; seat <= 4; seat++ {
			visible += len(g.View(seat).Entities)
		}
		view[i] = time.Since(at).Nanoseconds()
		bodies, ordinary := 0, 0
		for _, u := range g.actors {
			if u.Kind == "bastion_larva" || u.Kind == "bastion_cocoon" {
				bodies++
			} else {
				ordinary++
			}
		}
		minActors = min(minActors, len(g.actors))
		maxActors = max(maxActors, len(g.actors))
		peakBodies = max(peakBodies, bodies)
		minOrdinary = min(minOrdinary, ordinary)
		maxOrdinary = max(maxOrdinary, ordinary)
		maxView = max(maxView, visible)
	}
	if p.made != 2 || g.tick != 200 {
		t.Fatal("identical paid orders/warm+samples", p.made, g.tick)
	}
	slices.Sort(step)
	slices.Sort(view)
	t.Logf("MATCHED n=160 warm=40 seed=42 procs=2 actors=%d..%d ordinary=%d..%d bodiesPeak=%d View4EntitiesMax=%d made=%d stepP95MS=%.6f view4P95MS=%.6f", minActors, maxActors, minOrdinary, maxOrdinary, peakBodies, maxView, p.made, float64(step[151])/1e6, float64(view[151])/1e6)
}

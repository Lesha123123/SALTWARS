package sim

import "testing"

func TestSaltStationaryDeposit(t *testing.T) {
	g := newDuels(0)
	p := g.byPlayer[2]
	w := firstActor(g, 2, "worker")
	vein := g.alive(w.ord.target)
	if vein == nil {
		t.Fatal("no opening vein")
	}
	// Place a depot two cells away on the base side, with the carrier in between.
	dx, dy := 0., 0.
	for _, d := range []vec{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
		a, b := vec{vein.X + d.x, vein.Y + d.y}, vec{vein.X + 2*d.x, vein.Y + 2*d.y}
		if g.world.cell(b) >= 0 && g.world.clearRay(g.world.cell(a), g.world.cell(b)) && g.world.clearRay(g.world.cell(a), g.world.cell(pos(vein))) {
			dx, dy = d.x, d.y
			break
		}
	}
	if dx == 0 && dy == 0 {
		t.Fatal("no adjacent lane")
	}
	drop := g.createAt(2, "depot", vec{vein.X + dx*2, vein.Y + dy*2}, true)
	w.X, w.Y = vein.X+dx, vein.Y+dy
	at := pos(w)
	g.reveal()
	p.ore = 1199
	start := vein.HP
	view := func() Entity {
		for _, e := range g.View(2).Entities {
			if e.ID == w.ID {
				return e
			}
		}
		t.Fatal("worker disappeared")
		return Entity{}
	}
	for i := 1; i <= 3; i++ {
		g.tick++
		g.mineStep(w)
		if !view().Extracting {
			t.Fatal("no extraction cue")
		}
		for n := 0; n < 100 && w.cargo == 0; n++ {
			g.tick++
			g.mineStep(w)
		}
		if view().Cargo != 6 {
			t.Fatal("missing cargo")
		}
		g.tick++
		g.mineStep(w)
		v := view()
		if v.Delivered != g.tick || v.Receiver != drop.ID || v.Cargo != 0 || p.ore != 1199+6*i || vein.HP != start-6*i || at != pos(w) {
			t.Fatalf("cycle %d, worker %+v, balance %d", i, v, p.ore)
		}
	}
}

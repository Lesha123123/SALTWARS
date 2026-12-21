package muster

import (
	"testing"

	"contour/sim"
)

// Receivers get different event counters after only one of them receives
// a private production event. Match allied markers by their public content.
func TestPrivateEventBeforeTeamMarker(t *testing.T) {
	g := sim.New(Config(121701))
	hq := own(g.View(1), 1, "hq")
	if len(hq) != 1 {
		t.Fatal("expected one headquarters")
	}
	if err := g.Command(1, sim.Command{Op: "train", Kind: "scout", IDs: []int{hq[0].ID}}); err != nil {
		t.Fatal(err)
	}
	ticks := int(sim.Catalog().Kinds["scout"].Seconds*sim.Hz+.5) + 4
	for range ticks {
		g.Step()
	}
	if err := g.Command(1, sim.Command{Op: "ping", X: 32.5, Y: 32.5}); err != nil {
		t.Fatal(err)
	}
	var markers [8]sim.Event
	for id := 1; id <= 8; id++ {
		ready := false
		n := 0
		for _, ev := range g.View(id).Events {
			switch ev.Kind {
			case "ready":
				ready = true
			case "ping":
				markers[id-1] = ev
				n++
			}
		}
		if ready != (id == 1) || n > 1 || (n == 1) != (id <= 4) {
			t.Fatalf("recipient %d ready=%v markers=%d", id, ready, n)
		}
	}
	a, b := markers[0], markers[1]
	if a.ID == b.ID || a.Text != "Пилот 1: отметка" || a.Tick != ticks || a.X != 32.5 || a.Y != 32.5 {
		t.Fatalf("expected private sequence and exact public marker; got %v %v", a, b)
	}
	t.Logf("sender ID=%d; allied ID=%d; shared tick=%d; no opponents notified", a.ID, b.ID, a.Tick)
	for i, m := range markers[1:4] {
		m.ID = a.ID
		if m != a {
			t.Fatalf("recipient %d received a different marker", i+2)
		}
	}
}

package main

import (
	"contour/sim"
	"fmt"
	"math"
	"testing"
	"time"
)

// Live LAN public commands and private stream reconnect only until the first
// paid foundation is placed. No injected stock, units or match-duration run.
func TestWeltsKitHTTPPrivatePickupDelivery(t *testing.T) {
	n := newNetTest(t, false)
	a := n.enter("KitHost", "")
	b := n.enter("KitGuest", a.Snapshot.Code)
	n.cmd(a.Token, `{"op":"self","faction":"drift"}`, 200)
	n.cmd(b.Token, `{"op":"self","faction":"forge"}`, 200)
	n.cmd(a.Token, `{"op":"settings","map":"dams","mode":"teams","objective":"elimination"}`, 200)
	n.cmd(a.Token, `{"op":"start"}`, 200)
	start := n.get(a.Token)
	own := func(s snapshot, k string) sim.Entity {
		for _, e := range s.Game.Entities {
			if e.Owner == s.You && e.Kind == k {
				return e
			}
		}
		return sim.Entity{}
	}
	get := func(s snapshot, id int) sim.Entity {
		for _, e := range s.Game.Entities {
			if e.ID == id {
				return e
			}
		}
		return sim.Entity{}
	}
	h, w := own(start, "hq"), own(start, "worker")
	if h.ID == 0 || w.ID == 0 {
		t.Fatal("missing real actors")
	}
	for _, e := range start.Game.Entities {
		if e.Owner == start.You && e.Kind == "worker" {
			n.cmd(a.Token, fmt.Sprintf(`{"op":"stop","ids":[%d]}`, e.ID), 200)
		}
	}
	rules := sim.StandardRules()
	r := rules.Sites["drift"]["yard"].Radius
	clear := func(x, y float64) bool {
		for j := int(y) - 3; j <= int(y)+3; j++ {
			for i := int(x) - 3; i <= int(x)+3; i++ {
				if i < 1 || j < 1 || i >= start.Game.W-1 || j >= start.Game.H-1 || start.Game.Fog[i+j*start.Game.W] != '2' || start.Game.Terrain[i+j*start.Game.W] != '.' {
					return false
				}
			}
		}
		for _, e := range start.Game.Entities {
			if math.Hypot(e.X-x, e.Y-y) < r+.18+rules.Kinds[e.Kind].Radius+.4 {
				return false
			}
		}
		return true
	}
	var x, y float64
	for j := -6; j <= 6 && x == 0; j++ {
		for i := -6; i <= 6; i++ {
			xx, yy := math.Floor(h.X)+.5+float64(i), math.Floor(h.Y)+.5+float64(j)
			if clear(xx, yy) {
				x, y = xx, yy
				break
			}
		}
	}
	if x == 0 {
		t.Fatal("no real visible legal site")
	}
	cmd := fmt.Sprintf(`{"op":"build","kind":"yard","ids":[%d],"x":%g,"y":%g}`, w.ID, x, y)
	n.cmd(a.Token, cmd, 200)
	n.cmd(a.Token, cmd, 200)
	paid := n.get(a.Token)
	q := get(paid, w.ID)
	if paid.Game.Ore != 70 || own(paid, "yard").ID != 0 || q.Action != "kit-pickup" || q.Plan == nil || q.Plan.X != x || q.Plan.Y != y || q.DX != h.X || q.DY != h.Y {
		t.Fatal("private pickup plan/debit", q, paid.Game.Ore)
	}
	f := n.readFeed(a.Token, false)
	re := f.find(func(s snapshot) bool { return s.Phase == "game" })
	f.close()
	if got := get(re, w.ID); got.Action != "kit-pickup" || got.Plan == nil || got.DX != h.X || re.Game.Ore != 70 {
		t.Fatal("pickup lost after native reconnect", got)
	}
	seenDelivery := false
	for i := 0; i < 180; i++ {
		n.h.advance(time.Now())
		s := n.get(a.Token)
		got := get(s, w.ID)
		if got.Action == "kit-deliver" {
			if got.DX != x || got.DY != y || got.Plan == nil || s.Game.Ore != 70 {
				t.Fatal("delivery state", got, s.Game.Ore)
			}
			if !seenDelivery {
				if math.Hypot(got.X-h.X, got.Y-h.Y) > rules.Sites["drift"]["hq"].Radius+rules.Rosters["drift"]["worker"].Radius+.56 {
					t.Fatal("kit appeared before real pickup")
				}
				f = n.readFeed(a.Token, false)
				rr := f.find(func(s snapshot) bool { return s.Phase == "game" })
				f.close()
				if get(rr, w.ID).Action != "kit-deliver" || rr.Game.Ore != 70 {
					t.Fatal("delivery lost after reconnect")
				}
			}
			seenDelivery = true
		}
		if y0 := own(s, "yard"); y0.ID != 0 {
			if !seenDelivery || y0.Build >= 1 || get(s, w.ID).Plan != nil || s.Game.Ore != 70 {
				t.Fatal("not real paid autonomous foundation")
			}
			n.cmd(a.Token, fmt.Sprintf(`{"op":"cancel","ids":[%d]}`, y0.ID), 200)
			if n.get(a.Token).Game.Ore != 147 {
				t.Fatal("wrong 70% refund")
			}
			for _, e := range n.get(b.Token).Game.Entities {
				if e.Owner != b.Snapshot.You && (e.Action != "" || e.Plan != nil || len(e.NextOrders) != 0) {
					t.Fatal("private route leaked")
				}
			}
			t.Log("Actual two-player Dams, initial180→70, duplicate request no debit, real pickup/delivery and resume, autonomous foundation cancelled +77→147")
			return
		}
	}
	t.Fatal("paid foundation never arrived")
}

package main

import (
	"contour/sim"
	"fmt"
	"testing"
)

func TestUndoStepWireAndSeatOwnership(t *testing.T) {
	n, seats := lobby20(t, "teams", "control")
	a, b := seats[0], seats[1]
	w := func(s snapshot) sim.Entity {
		for _, e := range s.Game.Entities {
			if e.Kind == "worker" && e.Owner == s.You {
				return e
			}
		}
		t.Fatal("missing worker")
		return sim.Entity{}
	}
	x, y := w(n.get(a.Token)), w(n.get(b.Token))
	for _, entry := range []struct {
		token string
		unit  sim.Entity
	}{{a.Token, x}, {b.Token, y}} {
		e := entry.unit
		dx := 2.0
		if e.X > 30 {
			dx = -2
		}
		n.cmd(entry.token, fmt.Sprintf(`{"op":"move","ids":[%d],"x":%f,"y":%f}`, e.ID, e.X+dx, e.Y), 200)
		n.cmd(entry.token, fmt.Sprintf(`{"op":"move","ids":[%d],"x":%f,"y":%f,"append":true}`, e.ID, e.X+dx, e.Y+2), 200)
	}
	aBefore, bBefore := w(n.get(a.Token)), w(n.get(b.Token))
	if len(aBefore.NextOrders) != 1 || len(bBefore.NextOrders) != 1 {
		t.Fatal("missing test queues")
	}
	n.cmd(b.Token, fmt.Sprintf(`{"op":"undo-step","ids":[%d,%d]}`, y.ID, x.ID), 409)
	if len(w(n.get(b.Token)).NextOrders) != 1 || len(w(n.get(a.Token)).NextOrders) != 1 {
		t.Fatal("foreign rejection was not atomic")
	}
	for _, bad := range []string{
		`{"op":"undo-step"}`,
		fmt.Sprintf(`{"op":"undo-step","ids":[%d],"append":true}`, x.ID),
		fmt.Sprintf(`{"op":"undo-step","ids":[%d],"target":3}`, x.ID),
		fmt.Sprintf(`{"op":"undo-step","ids":[%d],"x":0}`, x.ID),
	} {
		n.cmd(a.Token, bad, 400)
	}
	good := fmt.Sprintf(`{"op":"undo-step","ids":[%d]}`, x.ID)
	n.cmd(a.Token, good, 200)
	n.cmd(a.Token, good, 200)
	after := w(n.get(a.Token))
	if len(after.NextOrders) != 0 || after.Action != "move" || after.DX != aBefore.DX || after.DY != aBefore.DY ||
		len(w(n.get(b.Token)).NextOrders) != 1 {
		t.Fatal("undo wasn't local to the expected future leg")
	}
}

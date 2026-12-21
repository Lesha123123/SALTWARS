package main

import (
	"contour/sim"
	"fmt"
	"strings"
	"testing"
)

func TestTrainSeriesWireRequiresExactCountAndKeepsPrivateOrders(t *testing.T) {
	n, seats := lobby20(t, "teams", "control")
	a, ally := seats[0], seats[2]
	getHQ := func(s snapshot, owner int) sim.Entity {
		for _, e := range s.Game.Entities {
			if e.Kind == "hq" && e.Owner == owner {
				return e
			}
		}
		t.Fatal("expected HQ in this personalised match view")
		return sim.Entity{}
	}
	s := n.get(a.Token)
	hq := getHQ(s, s.You)
	jsonOrder := func(count string) string {
		return fmt.Sprintf(`{"op":"train","kind":"worker","ids":[%d],"count":%s}`, hq.ID, count)
	}
	for _, bad := range []string{"0", "-1", "2", "4", "3.0", "null", `"3"`, `[3]`} {
		n.cmd(a.Token, jsonOrder(bad), 400)
	}
	n.cmd(a.Token, fmt.Sprintf(`{"op":"stop","ids":[%d],"count":3}`, hq.ID), 400)
	n.cmd(a.Token, jsonOrder("3"), 200)
	aAfter := n.get(a.Token)
	show := getHQ(aAfter, aAfter.You)
	if len(show.Orders) != 3 || aAfter.Game.Ore >= s.Game.Ore {
		t.Fatalf("accepted batch has wrong queue/charge: %+v", show)
	}
	visible := getHQ(n.get(ally.Token), s.You)
	if len(visible.Orders) != 0 || len(visible.Queue) != 0 || len(visible.NextOrders) != 0 {
		t.Fatal("allied human can see private queue")
	}
	other := n.get(ally.Token)
	hq2 := getHQ(other, other.You)
	n.cmd(ally.Token, fmt.Sprintf(`{"op":"train","kind":"worker","ids":[%d,%d],"count":3}`, hq2.ID, hq.ID), 409)
	after := n.get(ally.Token)
	if after.Game.Ore != other.Game.Ore || len(getHQ(after, other.You).Orders) != 0 {
		t.Fatal("foreign building caused partial purchase")
	}
	var rejected struct{ Error string }
	n.check(n.req("POST", "/api/cmd", a.Token, jsonOrder("3")), 409, &rejected)
	if !strings.Contains(rejected.Error, "слота") {
		t.Fatal("expected precise slots reason", rejected)
	}
	now := n.get(a.Token)
	if now.Game.Ore != aAfter.Game.Ore || len(getHQ(now, s.You).Orders) != 3 {
		t.Fatal("rejected batch changed state")
	}
	n.cmd(a.Token, fmt.Sprintf(`{"op":"cancel","ids":[%d],"target":%d}`, hq.ID, show.Orders[2].ID), 200)
	n.cmd(a.Token, jsonOrder("1"), 200)
	n.cmd(a.Token, fmt.Sprintf(`{"op":"train","kind":"worker","ids":[%d]}`, hq.ID), 200)
	last := n.get(a.Token)
	if len(getHQ(last, s.You).Orders) != 4 {
		t.Fatal("single orders are not equivalent")
	}
}

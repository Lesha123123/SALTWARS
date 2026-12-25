package main

import (
	"contour/sim"
	"fmt"
	"reflect"
	"testing"
	"time"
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
	workerCost := sim.StandardRules().Rosters["forge"]["worker"].Cost
	// The test must buy a batch of three, cancel one unstarted order and
	// buy two single workers. Earn at least the net four-worker price using
	// the real starting miners before the atomic batch checks; no game tick
	// advances between those checks. The old cheaper workers fit in 180.
	for ticks := 0; s.Game.Ore < 4*workerCost && ticks < 300; ticks++ {
		n.h.advance(time.Now())
		if ticks%10 == 9 {
			s = n.get(a.Token)
		}
	}
	s = n.get(a.Token)
	if s.Game.Ore < 4*workerCost || getHQ(s, s.You).ID == 0 || len(getHQ(s, s.You).Orders) != 0 {
		t.Fatal("could not earn the current four-worker test budget")
	}
	hq := getHQ(s, s.You)
	jsonOrder := func(count string) string {
		return fmt.Sprintf(`{"op":"train","kind":"worker","ids":[%d],"count":%s}`, hq.ID, count)
	}
	for _, bad := range []string{"0", "-1", "2", "4", "3.0", "null", `"3"`, `[3]`} {
		n.cmd(a.Token, jsonOrder(bad), 400)
	}
	n.cmd(a.Token, fmt.Sprintf(`{"op":"stop","ids":[%d],"count":3}`, hq.ID), 400)
	if bad := n.get(a.Token); bad.Game.Ore != s.Game.Ore || bad.Game.Pop != s.Game.Pop || !reflect.DeepEqual(getHQ(bad, s.You).Orders, hq.Orders) {
		t.Fatal("invalid batch count changed state")
	}
	n.cmd(a.Token, jsonOrder("3"), 200)
	aAfter := n.get(a.Token)
	show := getHQ(aAfter, aAfter.You)
	if len(show.Orders) != 3 || aAfter.Game.Ore != s.Game.Ore-3*workerCost || aAfter.Game.Pop != s.Game.Pop+3 {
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
	if after.Game.Ore != other.Game.Ore || after.Game.Pop != other.Game.Pop || len(getHQ(after, other.You).Orders) != 0 || !reflect.DeepEqual(getHQ(n.get(a.Token), s.You).Orders, show.Orders) {
		t.Fatal("foreign building caused partial purchase")
	}
	var rejected struct{ Error string }
	n.check(n.req("POST", "/api/cmd", a.Token, jsonOrder("3")), 409, &rejected)
	if rejected.Error != "Для трёх заказов нужны три места в очередях. Свободно: 2." {
		t.Fatal("expected precise slots reason", rejected)
	}
	now := n.get(a.Token)
	if now.Game.Ore != aAfter.Game.Ore || now.Game.Pop != aAfter.Game.Pop || !reflect.DeepEqual(getHQ(now, s.You).Orders, show.Orders) {
		t.Fatal("rejected batch changed state")
	}
	n.cmd(a.Token, fmt.Sprintf(`{"op":"cancel","ids":[%d],"target":%d}`, hq.ID, show.Orders[2].ID), 200)
	cancelled := n.get(a.Token)
	if cancelled.Game.Ore != now.Game.Ore+workerCost || cancelled.Game.Pop != now.Game.Pop-1 || !reflect.DeepEqual(getHQ(cancelled, s.You).Orders, show.Orders[:2]) {
		t.Fatal("cancelling the unstarted tail did not return exactly its price and capacity while leaving preceding orders")
	}
	n.cmd(a.Token, jsonOrder("1"), 200)
	n.cmd(a.Token, fmt.Sprintf(`{"op":"train","kind":"worker","ids":[%d]}`, hq.ID), 200)
	last := n.get(a.Token)
	finalOrders := getHQ(last, s.You).Orders
	if len(finalOrders) != 4 || last.Game.Ore != cancelled.Game.Ore-2*workerCost || last.Game.Pop != cancelled.Game.Pop+2 || !reflect.DeepEqual(finalOrders[:2], show.Orders[:2]) ||
		finalOrders[2].ID <= show.Orders[2].ID || finalOrders[3].ID <= finalOrders[2].ID || finalOrders[2].Kind != "worker" || finalOrders[3].Kind != "worker" {
		t.Fatal("single orders are not equivalent or changed the existing jobs")
	}
	if visible := getHQ(n.get(ally.Token), s.You); len(visible.Orders) != 0 || len(visible.Queue) != 0 || len(visible.NextOrders) != 0 {
		t.Fatal("ally sees the final queue")
	}
	t.Logf("real mined budget %d; 3×%d paid, two free slots -> exact refusal, full unstarted-tail refund, explicit and omitted count each pay %d; final four private jobs", s.Game.Ore, workerCost, workerCost)
}

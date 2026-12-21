package main

import (
	"fmt"
	"reflect"
	"strconv"
	"testing"
)

func TestPingAckWireIsBoundToCurrentRoundAndSeat(t *testing.T) {
	n, seats := lobby20(t, "teams", "control")
	a, ally, enemy := seats[0], seats[2], seats[1]
	n.cmd(a.Token, `{"op":"ping","kind":"attack","x":33.5,"y":31.5}`, 200)
	one, two, three := n.get(a.Token), n.get(ally.Token), n.get(enemy.Token)
	e := two.Game.Events[len(two.Game.Events)-1]
	if e.SignalSeat != one.You || e.SignalUntil != e.Tick+80 {
		t.Fatalf("team mark not present: %+v", e)
	}
	req := func(token, body string, round uint64, want int) {
		r := n.req("POST", "/api/cmd", token, body)
		r.Header.Set("X-Contour-Round", strconv.FormatUint(round, 10))
		n.check(r, want, nil)
	}
	body := fmt.Sprintf(`{"op":"ping-ack","target":%d,"signalTick":%d}`, one.You, e.Tick)
	n.cmd(ally.Token, body, 400)
	req(ally.Token, body, two.Round+1, 409)
	req(ally.Token, fmt.Sprintf(`{"op":"ping-ack","target":%d}`, one.You), two.Round, 400)
	req(ally.Token, fmt.Sprintf(`{"op":"ping-ack","target":%d,"signalTick":%d,"x":1}`, one.You, e.Tick), two.Round, 400)
	req(enemy.Token, body, three.Round, 409)
	req(a.Token, body, one.Round, 409)
	req(ally.Token, body, two.Round, 200)
	req(ally.Token, body, two.Round, 409)
	after, allyAfter := n.get(a.Token), n.get(ally.Token)
	if len(after.Game.Events) != len(one.Game.Events)+1 || len(allyAfter.Game.Events) != len(two.Game.Events) || !reflect.DeepEqual(three.Game, n.get(enemy.Token).Game) {
		t.Fatal("receipt expanded non-author event stream")
	}
	if last := after.Game.Events[len(after.Game.Events)-1]; last.Kind != "ping-ack" || last.SignalAck != two.You || last.SignalTick != e.Tick || last.X != 0 || last.Y != 0 {
		t.Fatalf("bad receipt %+v", last)
	}
}

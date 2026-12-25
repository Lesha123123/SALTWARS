package main

import (
	"contour/sim"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"
)

// Actual private native record, not a reconstruction from the current map
// definition. An ordinary worker reveals real Quarry terrain before the
// round is sealed; exact personal snapshots must survive replay encoding.
func TestQuarry154ContactNativeReplay(t *testing.T) {
	n := replayNetTest(t, standardReplayLimits)
	a := n.enter("Первый", "")
	b := n.enter("Второй", a.Snapshot.Code)
	foreign := n.enter("Другой", "")
	n.cmd(a.Token, `{"op":"settings","map":"quarry","mode":"teams","objective":"elimination"}`, 200)
	n.cmd(a.Token, `{"op":"start"}`, 200)
	start := n.get(a.Token)
	if start.Game == nil || start.Game.W != 154 || len(start.Game.BaseSites) != 16 || len(start.Game.Deposits) != 59 {
		t.Fatal("not real fixed Quarry")
	}
	at := time.Now()
	for _, seat := range []sessionReply{a, b} {
		if _, err := n.h.watch(seat.Token, at, false); err != nil {
			t.Fatal(err)
		}
	}
	want := map[int][]sim.State{}
	collect := func() {
		n.h.mu.Lock()
		defer n.h.mu.Unlock()
		gm := n.h.rooms[a.Snapshot.Code].game
		for _, seat := range []sessionReply{a, b} {
			id := seat.Snapshot.You
			want[id] = append(want[id], gm.View(id))
		}
	}
	collect()
	u := ownUnit(start, start.You, "worker")
	if u.ID == 0 {
		t.Fatal("worker missing")
	}
	x, y := 43.5, 77.5
	if u.X > 77 {
		x, y = 110.5, 81.5
	}
	n.cmd(a.Token, fmt.Sprintf(`{"op":"move","ids":[%d],"x":%g,"y":%g}`, u.ID, x, y), 200)
	// Real worker movement, no inserted unit or revealed debug map. Short
	// capture window only; sample the native recorder's every-even-tick view.
	driveReplay(n, &at, 160, func(i int) {
		if i%2 == 0 {
			collect()
		}
	})
	visible := n.get(a.Token)
	found := false
	for _, e := range visible.Game.Entities {
		if e.ID == u.ID && math.Hypot(e.X-x, e.Y-y) < 2 {
			found = true
		}
	}
	if !found || strings.Count(visible.Game.Terrain, "#") <= strings.Count(start.Game.Terrain, "#") {
		t.Fatal("ordinary movement did not reveal real rock", found)
	}
	n.cmd(b.Token, `{"op":"resign"}`, 200)
	collect()
	for _, seat := range []sessionReply{a, b} {
		manifest := waitReplay(n, seat.Token, start.Round)
		rows := replayWhole(n, seat.Token, manifest)
		vs := want[seat.Snapshot.You]
		if len(rows) != len(vs) {
			t.Fatal("replay frame count", len(rows), len(vs), seat.Snapshot.You)
		}
		for i, s := range rows {
			echoReplayProjection(t, vs[i], *s.Game)
			if len(s.Game.BaseSites) != 16 || len(s.Game.Deposits) != 59 {
				t.Fatal("marker lost in replay", i)
			}
		}
	}
	n.check(n.req("GET", fmt.Sprintf("/api/replay?round=%d&chunk=0", start.Round), foreign.Token, ""), 404, nil)
	t.Logf("two exact personal native tracks 0:2:160+final with actual Quarry rock discovery, static marker continuity and foreign replay denied")
}

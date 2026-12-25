package main

import (
	"contour/sim"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"
)

func TestMotion20DeltaShape(t *testing.T) {
	old := snapshot{Round: 1, ViewRev: 2, Phase: "game", You: 1, Game: &sim.State{Tick: 1, W: 10, H: 10,
		Entities: []sim.Entity{{ID: 1, Kind: "scout", X: 1, Y: 1}, {ID: 2, Kind: "scout", X: 3, Y: 3, HP: 25},
			{ID: 3, Kind: "scout", X: 5, Y: 5}, {ID: 4, Kind: "scout", X: 4, Y: 4}, {ID: 5, Kind: "scout", X: 8, Y: 1}}}}
	cur := old
	g := *old.Game
	cur.Game = &g
	g.Tick++
	g.Entities = []sim.Entity{{ID: 1, Kind: "scout", X: 1.04, Y: 1.99}, {ID: 2, Kind: "scout", X: 3.01, Y: 3.02, HP: 23},
		{ID: 4, Kind: "scout", X: 4, Y: 4.333}, {ID: 5, Kind: "scout", X: 8, Y: 1}, {ID: 6, Kind: "scout", X: 4, Y: 2}}
	compact := deltaScratch{motion: true}
	frame, ok := compact.build(old, cur, 1)
	if !ok || !slices.Equal(frame.Motion, [][3]int{{1, 104, 199}}) || !slices.Equal(frame.RemoveEntities, []int{3}) {
		t.Fatal("compact format lost exact movement, used a nonexistent ID or missed a removal")
	}
	ids := func(es []sim.Entity) []int {
		var r []int
		for _, e := range es {
			r = append(r, e.ID)
		}
		return r
	}
	if !slices.Equal(ids(frame.Entities), []int{2, 4, 6}) {
		t.Fatal("HP, sub-centicell data or a new ID need full replacement")
	}
	legacy := deltaScratch{}
	f, ok := legacy.build(old, cur, 1)
	if !ok || len(f.Motion) > 0 || !slices.Equal(ids(f.Entities), []int{1, 2, 4, 6}) {
		t.Fatal("legacy client format changed")
	}
	pure := old
	gp := *old.Game
	pure.Game = &gp
	gp.Entities = slices.Clone(old.Game.Entities)
	gp.Entities[0].Y = 2
	gp.Tick++
	if f, ok := compact.build(old, pure, 1); !ok || f.canHoldClock(old.Game) || len(f.Motion) != 1 {
		t.Fatal("movement-only frame was coalesced with the clock")
	}
	next := cur
	next.ViewRev++
	if _, ok := compact.build(cur, next, 2); ok {
		t.Fatal("same-round viewpoint change should reset the baseline")
	}
}

func TestMotion20LiveMixedClientsAndReconnect(t *testing.T) {
	n, seats := lobby20(t, "teams", "control")
	seat := seats[0]
	peer := seats[1]
	legacy := n.readFeed(seat.Token, true, true, true)
	defer legacy.close()
	modern := n.readFeed(seat.Token, true, true, true, true)
	defer modern.close()
	fullOnly := n.readFeed(seat.Token, true, false, false, true) // Motion without delta cannot negotiate.
	defer fullOnly.close()
	var l, m, f receivedFrame
	la, ma, fa := legacy.readDelta(&l), modern.readDelta(&m), fullOnly.readDelta(&f)
	if !la.full || !ma.full || !fa.full || !reflect.DeepEqual(la.snap, ma.snap) || !reflect.DeepEqual(ma.snap, fa.snap) {
		t.Fatal("base mismatch")
	}
	other := n.readFeed(peer.Token, true, true, true, true)
	defer other.close()
	var ob receivedFrame
	if !other.readDelta(&ob).full {
		t.Fatal("peer initial snapshot missing")
	}
	// Connecting a different eligible human sends one real same-tick
	// pause/electorate frame to all three existing streams of the first seat.
	requirePresenceNotification(t, n, seat.Token, legacy, &l, peer.Snapshot.You, 2, false)
	requirePresenceNotification(t, n, seat.Token, modern, &m, peer.Snapshot.You, 2, false)
	requirePresenceNotification(t, n, seat.Token, fullOnly, &f, peer.Snapshot.You, 2, true)
	var worker sim.Entity
	for _, e := range ma.snap.Game.Entities {
		if e.Owner == ma.snap.You && e.Kind == "worker" {
			worker = e
			break
		}
	}
	if worker.ID == 0 {
		t.Fatal("missing own worker")
	}
	x := worker.X + 8
	if x > float64(ma.snap.Game.W)-2 {
		x = worker.X - 8
	}
	n.cmd(seat.Token, fmt.Sprintf(`{"op":"move","ids":[%d],"x":%f,"y":%f}`, worker.ID, x, worker.Y), 200)
	timebase := time.Now()
	var count int
	for step := 1; step <= 20; step++ {
		n.h.advance(timebase.Add(time.Duration(step) * 100 * time.Millisecond))
		if step%2 != 0 {
			continue
		}
		want := n.get(seat.Token)
		// Read only if publication differs or crosses the one-second clock step.
		var d deltaScratch
		df, ok := d.build(l.snap, want, l.seq)
		if !ok {
			t.Fatal("unexpected gameplay phase change")
		}
		fa = fullOnly.readDelta(&f)
		if !fa.full || !reflect.DeepEqual(fa.snap, want) {
			t.Fatal("non-delta client did not receive the exact next full snapshot")
		}
		if df.canHoldClock(l.snap.Game) {
			continue
		}
		la, ma = legacy.readDelta(&l), modern.readDelta(&m)
		if la.full || ma.full || !reflect.DeepEqual(la.snap, want) || !reflect.DeepEqual(la.snap, ma.snap) {
			t.Fatal("new, legacy and independent full snapshots diverged")
		}
		count += ma.motions
		if count > 2 {
			break
		}
	}
	if count <= 2 {
		t.Fatal("fixture did not send real movement frames")
	}
	// Closing the HTTP client cancels its request, but the server handles
	// cancellation asynchronously. All three stream slots for this seat are
	// occupied, so wait for the exact closed stream to release its slot.
	var released <-chan struct{}
	n.h.mu.Lock()
	for f := range n.h.sessions[seat.Token].feeds {
		if f.lease == modern.lease {
			released = f.done
			break
		}
	}
	n.h.mu.Unlock()
	if released == nil {
		t.Fatal("modern stream lost its lease before the deliberate close")
	}
	modern.close()
	select {
	case <-released:
	case <-time.After(2 * time.Second):
		t.Fatal("server did not release the closed modern stream")
	}
	modern2 := n.readFeed(seat.Token, true, true, true, true)
	defer modern2.close()
	var r receivedFrame
	reopened := modern2.readDelta(&r)
	if !reopened.full || reopened.seq != 1 || !reflect.DeepEqual(reopened.snap.Game, n.get(seat.Token).Game) || reopened.snap.You != ma.snap.You || reopened.snap.Round != ma.snap.Round {
		t.Fatal("reconnected compact client did not get full own state in the same round")
	}
}

func TestPatrolKeepsMotionCompact(t *testing.T) {
	route := sim.PatrolRoute{AX: 2.1, AY: 3.9, BX: 7.1, BY: 8.9}
	start := snapshot{Code: "ABC789", Round: 1, Phase: "game", You: 1,
		Game: &sim.State{Tick: 1, W: 10, H: 10, Entities: []sim.Entity{
			{ID: 1, Owner: 1, Kind: "scout", Action: "patrol", X: 2.1, Y: 3.9, DX: route.BX, DY: route.BY, Patrol: &route},
		}}}
	next := start
	world := *start.Game
	next.Game = &world
	world.Tick++
	world.Entities = slices.Clone(world.Entities)
	distinct := route
	world.Entities[0].Patrol = &distinct
	world.Entities[0].Y = 4.01
	comp := deltaScratch{motion: true}
	frame, ok := comp.build(start, next, 1)
	if !ok || len(frame.Motion) != 1 || len(frame.Entities) != 0 {
		t.Fatalf("ordinary patrol movement should remain compact: %+v", frame)
	}
	world.Entities[0].DX, world.Entities[0].DY = route.AX, route.AY
	frame, ok = comp.build(start, next, 1)
	if !ok || len(frame.Motion) != 0 || len(frame.Entities) != 1 {
		t.Fatalf("patrol reversal needs a full private entity update: %+v", frame)
	}
}

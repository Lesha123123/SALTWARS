package main

import (
	"contour/sim"
	"fmt"
	"reflect"
	"strconv"
	"testing"
	"time"
)

func pauseCommand(n netTest, token string, s snapshot, direction string, status int) {
	n.t.Helper()
	if s.Pause == nil {
		n.t.Fatal("live pause state missing")
	}
	r := n.req("POST", "/api/cmd", token, fmt.Sprintf(`{"op":"pause-vote","kind":%q,"pauseRev":%d}`, direction, s.Pause.Rev))
	r.Header.Set("X-Contour-Round", strconv.FormatUint(s.Round, 10))
	n.check(r, status, nil)
}

func pauseAssert(t *testing.T, s snapshot, paused bool, votes, required int) {
	t.Helper()
	if s.Pause == nil || s.Pause.Paused != paused || s.Pause.Votes != votes || s.Pause.Required != required {
		t.Fatalf("pause=%+v want paused=%v votes=%d/%d", s.Pause, paused, votes, required)
	}
}

func waitPauseFrame(f streamReader, frame *receivedFrame, paused bool, votes, required int) snapshot {
	f.t.Helper()
	for {
		s := f.readDelta(frame).snap
		if s.Pause != nil && s.Pause.Paused == paused && s.Pause.Votes == votes && s.Pause.Required == required {
			return s
		}
	}
}

func TestLANPauseThresholdTable(t *testing.T) {
	for n, want := range []int{0, 1, 2, 2, 3, 4, 5, 6, 6} {
		if got := pauseRequired(n); got != want {
			t.Fatalf("%d: got %d instead of %d", n, got, want)
		}
	}
}

func TestLANPauseFourSeatsHTTPDeltaFreezeReconnect(t *testing.T) {
	n := newNetTest(t, false)
	a := n.enter("Alpha", "")
	b := n.enter("Bravo", a.Snapshot.Code)
	c := n.enter("Charlie", a.Snapshot.Code)
	d := n.enter("Delta", a.Snapshot.Code)
	seats := []sessionReply{a, b, c, d}
	for i, p := range seats {
		n.cmd(p.Token, fmt.Sprintf(`{"op":"self","faction":%q}`, []string{"forge", "drift", "prism", "bastion"}[i]), 200)
	}
	n.cmd(a.Token, `{"op":"settings","map":"dams","mode":"teams","objective":"elimination"}`, 200)
	n.cmd(a.Token, `{"op":"start"}`, 200)
	var feeds [4]streamReader
	var frames [4]receivedFrame
	for i, p := range seats {
		feeds[i] = n.readFeed(p.Token, false, false, true)
		defer feeds[i].close()
		if s := feeds[i].readDelta(&frames[i]); !s.full || s.snap.Phase != "game" {
			t.Fatal("no initial personal baseline", i)
		}
	}
	initial := n.get(a.Token)
	pauseAssert(t, initial, false, 0, 3)
	var hq, worker sim.Entity
	for _, e := range initial.Game.Entities {
		if e.Owner == initial.You {
			if e.Kind == "hq" {
				hq = e
			}
			if e.Kind == "worker" {
				worker = e
			}
		}
	}
	if hq.ID == 0 || worker.ID == 0 {
		t.Fatal("fixture roster")
	}
	n.cmd(a.Token, fmt.Sprintf(`{"op":"train","kind":"worker","ids":[%d]}`, hq.ID), 200)
	// The initial crews mine automatically in this real game. A paid queue
	// progresses while votes are pending, not after the threshold is met.
	pauseCommand(n, a.Token, initial, "pause", 200)
	duplicate := n.readFeed(a.Token, false, false, true)
	defer duplicate.close()
	var duplicateBase receivedFrame
	duplicate.readDelta(&duplicateBase)
	pauseCommand(n, a.Token, initial, "pause", 200) // same seat, extra tab
	pauseAssert(t, n.get(a.Token), false, 1, 3)
	pauseCommand(n, b.Token, n.get(b.Token), "pause", 200)
	pauseAssert(t, n.get(c.Token), false, 2, 3)
	for range 24 {
		n.h.advance(time.Now())
	}
	if s := n.get(a.Token); s.Game.Tick != 24 || s.Pause.Paused {
		t.Fatal("two votes stopped the match", s.Game.Tick)
	}
	pauseCommand(n, c.Token, n.get(c.Token), "pause", 200)
	var frozen [4]snapshot
	for i, p := range seats {
		s := waitPauseFrame(feeds[i], &frames[i], true, 0, 3)
		frozen[i] = n.get(p.Token)
		if s.Game.Tick != 24 || !reflect.DeepEqual(s.Game, frozen[i].Game) || frames[i].full {
			x, y := reflect.ValueOf(*s.Game), reflect.ValueOf(*frozen[i].Game)
			for k := range x.NumField() {
				if !reflect.DeepEqual(x.Field(k).Interface(), y.Field(k).Interface()) {
					t.Log("mismatch", x.Type().Field(k).Name)
					if x.Field(k).Kind() == reflect.Slice {
						t.Log("lengths", x.Field(k).Len(), y.Field(k).Len(), "nil", x.Field(k).IsNil(), y.Field(k).IsNil())
						if x.Field(k).Len() < 20 && y.Field(k).Len() < 20 {
							t.Log(x.Field(k).Interface(), y.Field(k).Interface())
						}
					}
				}
			}
			t.Fatal("pause was not delivered by same-tick delta", i, s.Game.Tick, frames[i].full)
		}
	}
	var queueFound bool
	for _, e := range frozen[0].Game.Entities {
		if e.ID == hq.ID && len(e.Orders) > 0 && e.Orders[0].Progress > 0 && e.Orders[0].Progress < 1 {
			queueFound = true
		}
	}
	if !queueFound || frozen[0].Game.Fog == frozen[1].Game.Fog && frozen[0].Game.Fog == frozen[2].Game.Fog {
		t.Fatal("need a live in-flight queue and distinct fog")
	}
	pauseCommand(n, a.Token, initial, "pause", 409) // delayed pause cannot resume
	for _, body := range []string{
		fmt.Sprintf(`{"op":"move","ids":[%d],"x":%f,"y":%f,"append":true}`, worker.ID, worker.X+1, worker.Y),
		fmt.Sprintf(`{"op":"train","kind":"worker","ids":[%d]}`, hq.ID),
		fmt.Sprintf(`{"op":"cancel","ids":[%d]}`, hq.ID),
		`{"op":"tech","kind":"field_repair"}`,
		fmt.Sprintf(`{"op":"ping","x":%f,"y":%f}`, hq.X, hq.Y),
		`{"op":"ping-ack","target":2,"signalTick":1}`,
		`{"op":"resign"}`,
	} {
		r := n.req("POST", "/api/cmd", a.Token, body)
		r.Header.Set("X-Contour-Round", strconv.FormatUint(initial.Round, 10))
		n.check(r, 409, nil)
	}
	n.check(n.req("POST", "/api/leave", a.Token, "{}"), 409, nil)
	// Controllable simulation clock: exactly 150 scheduled ticks over a
	// 15-second interval, plus an arbitrary overnight wall-clock jump.
	now := time.Now()
	for i := 1; i <= 150; i++ {
		n.h.advance(now.Add(time.Duration(i) * 100 * time.Millisecond))
	}
	n.h.advance(now.Add(10 * time.Hour))
	for i, p := range seats {
		if s := n.get(p.Token); !reflect.DeepEqual(s.Game, frozen[i].Game) {
			t.Fatal("paused simulation mutated", i)
		}
	}
	// Two manual resume votes cannot restart the four-human match.
	pauseCommand(n, a.Token, n.get(a.Token), "resume", 200)
	pauseCommand(n, b.Token, n.get(b.Token), "resume", 200)
	oldVote := n.get(a.Token)
	pauseAssert(t, oldVote, true, 2, 3)
	feeds[3].close()
	deadline := time.Now().Add(2 * time.Second)
	for n.get(a.Token).Pause.Required != 2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	pauseAssert(t, n.get(a.Token), true, 2, 2)
	pauseCommand(n, a.Token, oldVote, "resume", 409) // electorate changed
	pauseCommand(n, d.Token, n.get(d.Token), "resume", 403)
	// Reopen a real SSE connection as F5 does. Request a lease and keep it
	// alive during the pause. It sees the same game, not a new match.
	reopened := n.readFeed(d.Token, false, true, true)
	defer reopened.close()
	var reconnectBase receivedFrame
	res := reopened.readDelta(&reconnectBase)
	if !res.full || res.snap.Round != initial.Round || res.snap.You != frozen[3].You || !reflect.DeepEqual(res.snap.Game, frozen[3].Game) {
		t.Fatal("SSE reopening recovered wrong seat, queue or fog")
	}
	pauseAssert(t, res.snap, true, 2, 3)
	n.pulse(d.Token, reopened.lease, 204)
	// A paused client receives a transport heartbeat, not a new game tick.
	line, err := reopened.reader.ReadString('\n')
	if err != nil || line != ": keepalive\n" {
		t.Fatalf("keepalive during pause: %q, %v", line, err)
	}
	if line, err = reopened.reader.ReadString('\n'); err != nil || line != "\n" {
		t.Fatal("heartbeat delimiter", line, err)
	}
	n.pulse(d.Token, reopened.lease, 204)
	if s := n.get(d.Token); !reflect.DeepEqual(s.Game, frozen[3].Game) {
		t.Fatal("pulse advanced match")
	}
	pauseCommand(n, c.Token, n.get(c.Token), "resume", 200)
	for i, p := range seats {
		s := n.get(p.Token)
		pauseAssert(t, s, false, 0, 3)
		if !reflect.DeepEqual(s.Game, frozen[i].Game) {
			t.Fatal("resume applied catch-up", i)
		}
	}
	n.h.advance(time.Now())
	for _, p := range seats {
		if s := n.get(p.Token); s.Game.Tick != 25 {
			t.Fatal("resume not exactly next tick", s.Game.Tick)
		}
	}
	for i := 0; i < 3; i++ {
		pauseCommand(n, seats[i].Token, n.get(seats[i].Token), "pause", 200)
	}
	pauseAssert(t, n.get(a.Token), true, 0, 3)
	t.Log("4 real seats, all same-tick deltas, paid queue/fog/economy unchanged over 150 skipped ticks and 10h jump, signal/commands refused, duplicate tabs count once, 2 resume votes insufficient, disconnect no auto-resume, native SSE reopen + 4s heartbeat + lease preserve seat, 3 resume → tick25, repeat pause")
}

func TestLANPauseEligibilityAndControlMode(t *testing.T) {
	// A 1×1 against a bot may be paused by the only connected human.
	n := newNetTest(t, false)
	a := n.enter("Solo", "")
	n.cmd(a.Token, `{"op":"settings","map":"dams","mode":"teams","objective":"control","minutes":10}`, 200)
	n.cmd(a.Token, `{"op":"bot","kind":"add"}`, 200)
	n.cmd(a.Token, `{"op":"start"}`, 200)
	warm := n.get(a.Token)
	pauseAssert(t, warm, false, 0, 0)
	pauseCommand(n, a.Token, warm, "pause", 403)
	f := n.readFeed(a.Token, false)
	defer f.close()
	s := f.find(func(s snapshot) bool { return s.Phase == "game" })
	pauseAssert(t, s, false, 0, 1)
	pauseCommand(n, a.Token, s, "pause", 200)
	frozen := n.get(a.Token)
	pauseAssert(t, frozen, true, 0, 1)
	for range 20 {
		n.h.advance(time.Now())
	}
	if after := n.get(a.Token); !reflect.DeepEqual(after.Game, frozen.Game) || after.Game.EndTick != 6000 {
		t.Fatal("control clock, scores or bot progressed")
	}
	pauseCommand(n, a.Token, frozen, "resume", 200)
	n.h.advance(time.Now())
	if n.get(a.Token).Game.Tick != frozen.Game.Tick+1 {
		t.Fatal("control resumed incorrectly")
	}
}

func TestLANPauseTwoHumansAndDefeated(t *testing.T) {
	t.Run("1v1-both", func(t *testing.T) {
		n := newNetTest(t, false)
		a := n.enter("First", "")
		b := n.enter("Second", a.Snapshot.Code)
		n.cmd(a.Token, `{"op":"settings","map":"dams","mode":"teams","objective":"elimination"}`, 200)
		n.cmd(a.Token, `{"op":"start"}`, 200)
		af, bf := n.readFeed(a.Token, false), n.readFeed(b.Token, false)
		defer af.close()
		defer bf.close()
		s := n.get(a.Token)
		pauseAssert(t, s, false, 0, 2)
		pauseCommand(n, a.Token, s, "pause", 200)
		n.h.advance(time.Now())
		pauseAssert(t, n.get(b.Token), false, 1, 2)
		pauseCommand(n, b.Token, n.get(b.Token), "pause", 200)
		pauseAssert(t, n.get(a.Token), true, 0, 2)
		pauseCommand(n, a.Token, n.get(a.Token), "resume", 200)
		pauseAssert(t, n.get(b.Token), true, 1, 2)
		pauseCommand(n, b.Token, n.get(b.Token), "resume", 200)
		pauseAssert(t, n.get(a.Token), false, 0, 2)
	})
	t.Run("ffa-defeat-and-all-offline", func(t *testing.T) {
		n := newNetTest(t, false)
		a := n.enter("One", "")
		b := n.enter("Two", a.Snapshot.Code)
		c := n.enter("Three", a.Snapshot.Code)
		n.cmd(a.Token, `{"op":"settings","map":"ring","mode":"ffa","objective":"elimination"}`, 200)
		n.cmd(a.Token, `{"op":"start"}`, 200)
		af, bf, cf := n.readFeed(a.Token, false), n.readFeed(b.Token, false), n.readFeed(c.Token, false)
		defer af.close()
		defer bf.close()
		defer cf.close()
		n.cmd(c.Token, `{"op":"resign"}`, 200)
		gone := n.get(c.Token)
		if gone.Pause == nil || gone.Pause.Eligible || gone.Disposition != "defeated" {
			t.Fatal("defeated seat counted")
		}
		pauseCommand(n, c.Token, gone, "pause", 403)
		pauseAssert(t, n.get(a.Token), false, 0, 2)
		pauseCommand(n, a.Token, n.get(a.Token), "pause", 200)
		pauseCommand(n, b.Token, n.get(b.Token), "pause", 200)
		frozen := n.get(a.Token)
		af.close()
		bf.close()
		waitUntil(t, func() bool { return n.get(a.Token).Pause.Required == 0 })
		pauseAssert(t, n.get(a.Token), true, 0, 0)
		pauseCommand(n, c.Token, n.get(c.Token), "resume", 403)
		n.h.advance(time.Now().Add(48 * time.Hour))
		if s := n.get(a.Token); !reflect.DeepEqual(s.Game, frozen.Game) || !s.Pause.Paused {
			t.Fatal("zero voters auto-resumed")
		}
	})
}

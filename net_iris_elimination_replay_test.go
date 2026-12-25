package main

import (
	"contour/sim"
	"fmt"
	"testing"
	"time"
)

// New field must clear on elimination without destroying the owner's
// personal replay when surviving players remain in the native match.
func TestIndependentIrisEarlyEliminationReplay(t *testing.T) {
	n := replayNetTest(t, standardReplayLimits)
	a := n.enter("SurvivingSeat", "")
	b := n.enter("IrisEliminated", a.Snapshot.Code)
	c := n.enter("OtherSurvivor", a.Snapshot.Code)
	n.cmd(a.Token, `{"op":"self","faction":"forge"}`, 200)
	n.cmd(b.Token, `{"op":"self","faction":"prism"}`, 200)
	n.cmd(c.Token, `{"op":"self","faction":"drift"}`, 200)
	n.cmd(a.Token, `{"op":"settings","map":"ring","mode":"ffa","objective":"elimination"}`, 200)
	n.cmd(a.Token, `{"op":"start"}`, 200)
	before := n.get(b.Token)
	round := before.Round
	if before.Game == nil || before.Game.IrisConstruction == nil || *before.Game.IrisConstruction != (sim.IrisConstructionState{Workers: 3, Sites: 0}) {
		t.Fatal("fixture not a Standard Iris", before.Game)
	}
	if n.get(a.Token).Game.IrisConstruction != nil || n.get(c.Token).Game.IrisConstruction != nil {
		t.Fatal("foreign private count")
	}
	at := time.Now()
	driveReplay(n, &at, 4, nil)
	n.cmd(b.Token, `{"op":"resign"}`, 200)
	if s := n.get(b.Token); s.Game == nil || s.Game.Over || s.Game.IrisConstruction != nil {
		t.Fatal("resigned Iris still had private status or prematurely ended round")
	}
	driveReplay(n, &at, 4, nil)
	if n.get(a.Token).Game.Over {
		t.Fatal("remaining seats aren't playing")
	}
	n.cmd(c.Token, `{"op":"resign"}`, 200)
	// The two peers' independent replay tracks should remain sealed.
	for _, seat := range []sessionReply{a, c} {
		m := waitReplay(n, seat.Token, round)
		if m.Frames < 4 {
			t.Fatal("short peer replay")
		}
		for _, frame := range replayWhole(n, seat.Token, m) {
			if frame.Game.IrisConstruction != nil {
				t.Fatal("Iris counts leaked to peer replay")
			}
		}
	}
	var li replayIndex
	n.check(n.req("GET", "/api/replay", b.Token, ""), 200, &li)
	t.Logf("eliminated Iris replay index after round ended: status=%q message=%q recent=%v", li.Status, li.Message, li.Recent)
	if li.Status == "unavailable" {
		t.Fatal("owner replay invalidated when private status disappeared", li.Message)
	}
	m := waitReplay(n, b.Token, round)
	frames := replayWhole(n, b.Token, m)
	if frames[0].Game.IrisConstruction == nil || frames[len(frames)-1].Game.IrisConstruction != nil {
		t.Fatal("incorrect status transition in private archive")
	}
	for _, frame := range frames {
		if frame.Game.Tick <= 4 {
			if frame.Game.IrisConstruction == nil || *frame.Game.IrisConstruction != (sim.IrisConstructionState{Workers: 3, Sites: 0}) {
				t.Fatal("lost exact pre-elimination counts")
			}
		} else if frame.Game.IrisConstruction != nil {
			t.Fatal("private status resurrected after elimination")
		}
	}
	var rows []replayWireItem
	n.check(n.req("GET", fmt.Sprintf("/api/replay?round=%d&chunk=0", round), b.Token, ""), 200, &rows)
	clears := 0
	for _, row := range rows {
		if row.Delta != nil && row.Delta.IrisConstruction != nil {
			if row.Delta.Tick != 6 || string(row.Delta.IrisConstruction) != "null" {
				t.Fatalf("unexpected private delta %+v ic=%s", row.Delta, row.Delta.IrisConstruction)
			}
			clears++
		}
	}
	if clears != 1 {
		t.Fatalf("expected one explicit removal inside same block, got %d", clears)
	}
	t.Logf("three complete private archives; Iris frames=%d, tick6 ic:null once, prior counts3/0, later omitted, peers absent", len(frames))
}

package main

import (
	"bytes"
	"contour/sim"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"
)

func cmdWithRound(n netTest, token string, round uint64, jsonBody string, status int) {
	r := n.req(http.MethodPost, "/api/cmd", token, jsonBody)
	r.Header.Set("X-Contour-Round", fmt.Sprint(round))
	n.check(r, status, nil)
}

func TestSkirmishArenaAdmissionAndExactRestore(t *testing.T) {
	n := newNetTest(t, false)
	a := n.enter("Первый", "")
	b := n.enter("Второй", a.Snapshot.Code)
	n.cmd(a.Token, `{"op":"settings","map":"dams","mode":"teams","objective":"elimination"}`, 200)
	n.cmd(a.Token, `{"op":"swap","ids":[1,2]}`, 200)
	n.cmd(a.Token, `{"op":"self","faction":"bastion","team":2}`, 200)
	n.cmd(b.Token, `{"op":"self","faction":"drift","team":1}`, 200)
	before := n.get(a.Token)
	n.cmd(a.Token, `{"op":"settings","map":"dams","mode":"ffa","objective":"skirmish"}`, 400)
	n.cmd(a.Token, `{"op":"settings","map":"arena","mode":"ffa","objective":"skirmish"}`, 200)
	n.cmd(a.Token, `{"op":"bot","kind":"add"}`, 409)
	n.cmd(b.Token, `{"op":"self","faction":"prism"}`, 409)
	n.check(n.req("POST", "/api/session", "", fmt.Sprintf(`{"name":"Третий","code":%q}`, before.Code)), 409, nil)
	n.cmd(a.Token, `{"op":"settings"}`, 200)
	after := n.get(a.Token)
	if before.Config != after.Config || after.Config.Minutes != 0 || after.Skirmish != nil {
		t.Fatal("previous map/format/timer not restored", before.Config, after.Config)
	}
	for i, p := range after.Players {
		if p.Team != before.Players[i].Team || p.Faction != before.Players[i].Faction {
			t.Fatal("seat mutation", p)
		}
	}
	n.cmd(a.Token, `{"op":"start"}`, 200)
	if o := n.get(a.Token); o.Game == nil || o.Game.W != 130 || o.Skirmish != nil || o.Game.EndTick != 0 {
		t.Fatal("original Dams start affected")
	}
}

func arenaHTTP(t *testing.T) (netTest, sessionReply, sessionReply, time.Time) {
	t.Helper()
	n := newNetTest(t, false)
	a := n.enter("Север", "")
	b := n.enter("Юг", a.Snapshot.Code)
	n.cmd(a.Token, `{"op":"settings","map":"arena","mode":"ffa","objective":"skirmish"}`, 200)
	n.cmd(a.Token, `{"op":"start"}`, 200)
	at := time.Now()
	for _, p := range []sessionReply{a, b} {
		if _, err := n.h.watch(p.Token, at, false); err != nil {
			t.Fatal(err)
		}
	}
	return n, a, b, at
}

func TestSkirmishDraftClockPrivacyAndThreeDraws(t *testing.T) {
	n, a, b, at := arenaHTTP(t)
	start := n.get(a.Token)
	v := start.Skirmish
	if v == nil || v.Fight != 1 || v.PhaseRev == 0 || start.Game.EndTick != 500 || len(start.Game.Entities) != 3 {
		t.Fatal("bad arena initial state", v)
	}
	guard := start.Game.Entities[1].ID
	n.cmd(a.Token, fmt.Sprintf(`{"op":"move","ids":[%d],"x":6,"y":8}`, guard), 409)
	cmdWithRound(n, a.Token, start.Round, fmt.Sprintf(`{"op":"move","ids":[%d],"x":6,"y":8,"fight":1,"skirmishRev":%d}`, guard, v.PhaseRev-1), 409)
	cmdWithRound(n, a.Token, start.Round, fmt.Sprintf(`{"op":"build","ids":[%d],"x":6,"y":8,"kind":"depot","fight":1,"skirmishRev":%d}`, guard, v.PhaseRev), 409)
	for range 500 {
		at = at.Add(100 * time.Millisecond)
		n.h.advance(at)
	}
	choice := n.get(a.Token)
	if choice.Phase != skirmishPickPhase || choice.Game != nil || choice.Skirmish.History[0] != (skirmishFightResult{Fight: 1, Reason: "timeout", Tick: 500}) ||
		*choice.Skirmish.RemainingMS != 20000 {
		t.Fatal("not an exact neutral interval", choice.Skirmish)
	}
	expectedRound := choice.Round
	enemyBefore, _ := json.Marshal(n.get(b.Token))
	n.h.mu.Lock()
	room := n.h.rooms[a.Snapshot.Code]
	deadline := room.skirmish.deadline
	var spectator *feed
	for f := range n.h.sessions[b.Token].feeds {
		spectator = f
	}
	n.h.mu.Unlock()
	<-spectator.snapshots // There was a scheduled phase publication.
	makePick := func(draft string, rev uint64) wireCommand {
		f := 1
		v := choice.Skirmish.PhaseRev
		return wireCommand{Op: "skirmish-pick", Kind: draft, Fight: &f, SkirmishRev: &v, DraftRev: &rev}
	}
	if err := n.h.command(a.Token, makePick("recon", 1), at.Add(55*time.Millisecond), &expectedRound); err != nil {
		t.Fatal(err)
	}
	if err := n.h.command(a.Token, makePick("keep", 1), at.Add(60*time.Millisecond), &expectedRound); err == nil {
		t.Fatal("same-tick old choice overwrote confirmed new draft")
	}
	if err := n.h.command(a.Token, makePick("line", 2), at.Add(65*time.Millisecond), &expectedRound); err != nil {
		t.Fatal(err)
	}
	select {
	case <-spectator.snapshots:
		t.Fatal("pick emitted a public event")
	default:
	}
	enemyAfter, _ := json.Marshal(n.get(b.Token))
	if !bytes.Equal(enemyBefore, enemyAfter) || *n.get(b.Token).Skirmish.RemainingMS != 20000 {
		t.Fatal("private pick or its timing leaked through resume")
	}
	confirmed := n.get(a.Token).Skirmish
	if confirmed.Draft != "line" || confirmed.DraftRev != 3 || confirmed.Roster[1] != "guard" {
		t.Fatal("not a saved individual draft", confirmed)
	}
	if err := n.h.command(a.Token, makePick("keep", 3), deadline, &expectedRound); err == nil {
		t.Fatal("exact-deadline stale pick accepted")
	}
	n.h.advance(deadline.Add(-time.Millisecond))
	if s := n.get(a.Token); s.Phase != skirmishPickPhase || *s.Skirmish.RemainingMS != 1 {
		t.Fatal("started too early", s.Phase)
	}
	n.h.advance(deadline)
	second := n.get(a.Token)
	if second.Round != start.Round+1 || second.Game.Tick != 0 || second.Skirmish.Fight != 2 || second.Skirmish.Roster != nil ||
		!slices.ContainsFunc(second.Game.Entities, func(x sim.Entity) bool { return x.Kind == "interceptor" }) ||
		slices.ContainsFunc(second.Game.Entities, func(x sim.Entity) bool { return x.Kind == "pulse" || x.ID == guard }) {
		t.Fatal("did not apply precisely the last own replacement with new IDs")
	}
	cmdWithRound(n, a.Token, start.Round, fmt.Sprintf(`{"op":"stop","ids":[%d],"fight":1,"skirmishRev":%d}`, guard, v.PhaseRev), 409)
	at = deadline
	for range 500 {
		at = at.Add(100 * time.Millisecond)
		n.h.advance(at)
	}
	a2 := n.get(a.Token)
	enemy := n.get(b.Token)
	if a2.Skirmish.Roster[1] != "interceptor" || enemy.Skirmish.Roster[1] != "guard" || a2.Skirmish.Draft != "keep" {
		t.Fatal("pick replaced prior learning or propagated to opponent")
	}
	at = at.Add(20 * time.Second)
	n.h.advance(at)
	for range 500 {
		at = at.Add(100 * time.Millisecond)
		n.h.advance(at)
	}
	end := n.get(a.Token)
	if end.Phase != "over" || end.Skirmish.Winner != 0 || end.Skirmish.Reason != "series_draw" || len(end.Skirmish.History) != 3 {
		t.Fatal("three honest draws must end the series", end.Skirmish)
	}
	n.cmd(a.Token, `{"op":"again"}`, 200)
	if lobby := n.get(a.Token); lobby.Phase != "lobby" || lobby.Skirmish != nil || lobby.Config.Map != "arena" {
		t.Fatal("arena lobby/reset not isolated")
	}
}

func TestSkirmishResignationAndLeaveDifferentFromReconnect(t *testing.T) {
	for _, leaves := range []bool{false, true} {
		n, a, b, at := arenaHTTP(t)
		s := n.get(a.Token)
		f := fixedZipFeed(t, n, a.Token)
		var seen receivedFrame
		if !f.readDelta(&seen).full || seen.snap.Skirmish.PhaseRev != s.Skirmish.PhaseRev {
			t.Fatal("reconnect initial full is stale")
		}
		f.close()
		if n.get(b.Token).Phase != "game" {
			t.Fatal("loss of reader counts as surrender")
		}
		want := "resigned"
		if leaves {
			r := n.req("POST", "/api/leave", a.Token, "{}")
			r.Header.Set("X-Contour-Round", fmt.Sprint(s.Round))
			n.check(r, 200, nil)
			want = "left"
		} else {
			cmdWithRound(n, a.Token, s.Round, fmt.Sprintf(`{"op":"resign","fight":1,"skirmishRev":%d}`, s.Skirmish.PhaseRev), 200)
		}
		n.h.advance(at.Add(time.Millisecond))
		after := n.get(b.Token)
		if after.Phase != "over" || after.Skirmish.Winner != after.You || after.Skirmish.Reason != want {
			t.Fatal("incorrect series forfeit", want, after.Skirmish)
		}
	}
}

func TestSkirmishRealGzipOwnerPickFrames(t *testing.T) {
	n, a, b, at := arenaHTTP(t)
	owner := fixedZipFeed(t, n, a.Token)
	peer := fixedZipFeed(t, n, b.Token)
	var y, z receivedFrame
	left, right := owner.readDelta(&y), peer.readDelta(&z)
	if !left.full || !right.full || left.snap.Skirmish.Fight != 1 || left.snap.Game.Tick != 0 {
		t.Fatal("missing gzip full baseline")
	}
	e := left.snap.Game.Entities[0]
	x := e.X + 2
	if x > 23 {
		x = e.X - 2
	}
	cmdWithRound(n, a.Token, left.snap.Round, fmt.Sprintf(`{"op":"move","ids":[%d],"x":%f,"y":%f,"fight":1,"skirmishRev":%d}`, e.ID, x, e.Y, left.snap.Skirmish.PhaseRev), 200)
	n.h.advance(at)
	n.h.advance(at)
	actual := owner.readDelta(&y)
	expected := n.get(a.Token)
	u, _ := json.Marshal(actual.snap.Game)
	v, _ := json.Marshal(expected.Game)
	if actual.full || actual.snap.Game.Tick != 2 || !bytes.Equal(u, v) || actual.snap.Skirmish.PhaseRev != left.snap.Skirmish.PhaseRev {
		t.Fatal("codec disturbed actual phase/fog delta", actual.snap.Game.Tick, actual.full)
	}
	for range 498 {
		n.h.advance(at)
	}
	readPick := func(r streamReader, prev *receivedFrame) receivedFrame {
		t.Helper()
		for range 250 {
			q := r.readDelta(prev)
			if q.snap.Phase == skirmishPickPhase {
				return q
			}
		}
		t.Fatal("no choice boundary on negotiated stream")
		return receivedFrame{}
	}
	l, r := readPick(owner, &y), readPick(peer, &z)
	if !l.full || !r.full || l.snap.Skirmish.DraftRev != 1 || r.snap.Skirmish.DraftRev != 1 ||
		l.snap.Skirmish.PhaseRev <= left.snap.Skirmish.PhaseRev || l.snap.Game != nil || r.snap.Game != nil {
		t.Fatal("phase didn't force an exact full per seat", l.full, r.full)
	}
	pick := fmt.Sprintf(`{"op":"skirmish-pick","kind":"line","fight":1,"skirmishRev":%d,"draftRev":1}`, l.snap.Skirmish.PhaseRev)
	cmdWithRound(n, a.Token, l.snap.Round, pick, 200)
	received := owner.readDelta(&y)
	if !received.full || received.snap.Skirmish.DraftRev != 2 || received.snap.Skirmish.Draft != "line" ||
		received.snap.ViewRev <= l.snap.ViewRev || n.get(b.Token).ViewRev != r.snap.ViewRev {
		t.Fatal("private revision or per-stream baseline changed")
	}
}

func TestSkirmishTwoLegitimateExposuresFinishSeriesEarly(t *testing.T) {
	n, a, b, at := arenaHTTP(t)
	for battle := 1; battle <= 2; battle++ {
		mine, foe := n.get(a.Token), n.get(b.Token)
		if mine.Skirmish.Fight != battle || mine.Phase != "game" {
			t.Fatal("bad second fight", mine.Phase)
		}
		for _, k := range []string{"scout", "guard", "heavy"} {
			var e sim.Entity
			foe = n.get(b.Token)
			for _, u := range foe.Game.Entities {
				if u.Owner == foe.You && u.Kind == k {
					e = u
				}
			}
			if e.ID == 0 {
				t.Fatal("single controlled attacker missing", k)
			}
			x := mine.Game.Entities[0].X
			if x < 12.5 {
				x += 1.0
			} else {
				x -= 1.0
			}
			cmdWithRound(n, b.Token, foe.Round, fmt.Sprintf(`{"op":"move","ids":[%d],"x":%f,"y":12.5,"fight":%d,"skirmishRev":%d}`,
				e.ID, x, battle, foe.Skirmish.PhaseRev), 200)
			dead := false
			for range 240 {
				n.h.advance(at)
				s := n.get(b.Token)
				if s.Phase != "game" {
					dead = true
					break
				}
				if !slices.ContainsFunc(s.Game.Entities, func(y sim.Entity) bool { return y.ID == e.ID }) {
					dead = true
					break
				}
			}
			if !dead {
				t.Fatal("ordinary exposing move did not reach the opposing fire", k, battle, n.get(b.Token).Game)
			}
		}
		fin := n.get(a.Token)
		if fin.Skirmish.Wins != [2]int{battle, 0} || fin.Skirmish.History[battle-1].Reason != "eliminated" {
			t.Fatal("ordinary combat did not produce victory", fin.Skirmish)
		}
		if battle == 1 {
			if fin.Phase != skirmishPickPhase {
				t.Fatal("first win ended early", fin.Phase)
			}
			at = at.Add(20 * time.Second)
			n.h.advance(at)
		} else {
			if fin.Phase != "over" || fin.Skirmish.Reason != "series" || len(fin.Skirmish.History) != 2 || fin.Skirmish.Winner != fin.You {
				t.Fatal("already-undefeatable leader had an extra fight", fin.Skirmish)
			}
		}
	}
}

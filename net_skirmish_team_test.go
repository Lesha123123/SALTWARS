package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"
)

func teamArenaHTTP(t *testing.T) (netTest, [4]sessionReply, time.Time) {
	t.Helper()
	n := newNetTest(t, false)
	var p [4]sessionReply
	p[0] = n.enter("Капитан", "")
	for i := 1; i < 4; i++ {
		p[i] = n.enter(fmt.Sprintf("Пилот%d", i+1), p[0].Snapshot.Code)
	}
	n.cmd(p[0].Token, `{"op":"settings","map":"quarry","mode":"teams","objective":"control","minutes":15}`, 200)
	n.cmd(p[0].Token, `{"op":"swap","ids":[1,2]}`, 200)
	n.cmd(p[0].Token, `{"op":"self","faction":"bastion","team":2}`, 200)
	return n, p, time.Now()
}

func armTeams(t *testing.T, n netTest, p [4]sessionReply, at time.Time) {
	t.Helper()
	n.cmd(p[0].Token, `{"op":"settings","map":"arena-teams","mode":"teams","objective":"skirmish"}`, 200)
	// These seats were allies in the ordinary lobby, but are opponents on the arena.
	n.cmd(p[0].Token, `{"op":"swap","ids":[1,4]}`, 200)
	q := n.get(p[0].Token)
	if q.Players[0].Team != 2 || q.Players[3].Team != 1 {
		t.Fatal("arena exchange resolved saved normal team", q.Players)
	}
	n.cmd(p[0].Token, `{"op":"swap","ids":[1,4]}`, 200)
	n.cmd(p[0].Token, `{"op":"swap","ids":[3,4]}`, 200)
	n.cmd(p[0].Token, `{"op":"start"}`, 200)
	for _, s := range p {
		if _, err := n.h.watch(s.Token, at, false); err != nil {
			t.Fatal(err)
		}
	}
}

func squadCount(s snapshot, id int) int {
	found := 0
	if s.Game == nil {
		return 0
	}
	for _, e := range s.Game.Entities {
		if e.Owner == id {
			found++
		}
	}
	return found
}

func teamLeave(n netTest, token string, round uint64) {
	r := n.req(http.MethodPost, "/api/leave", token, "{}")
	r.Header.Set("X-Contour-Round", fmt.Sprint(round))
	n.check(r, 200, nil)
}

func TestTeamArenaHTTPPrivateDraftAndExactRestore(t *testing.T) {
	retiredArenaLaunchTest(t)
	n, p, at := teamArenaHTTP(t)
	base := n.get(p[0].Token)
	armTeams(t, n, p, at)
	initial := n.get(p[0].Token)
	if initial.Game.W != 33 || initial.Skirmish.Teams == nil || *initial.Skirmish.Teams != [2][2]int{{1, 4}, {2, 3}} ||
		initial.Skirmish.Winner != 0 || initial.Skirmish.WinnerTeam != 0 || squadCount(initial, 1) != 3 ||
		squadCount(initial, 4) != 3 || squadCount(initial, 2) != 0 {
		t.Fatal("not the four valid mirrored human squads", initial.Skirmish)
	}
	// Genuine deterministic simulation time, no trigger forcing the phase.
	for range 500 {
		at = at.Add(100 * time.Millisecond)
		n.h.advance(at)
	}
	pick := n.get(p[0].Token)
	if pick.Phase != skirmishPickPhase || *pick.Skirmish.RemainingMS != 20000 ||
		pick.Skirmish.History[0].Reason != "timeout" || pick.Skirmish.History[0].Tick != 500 {
		t.Fatal("wrong fixed pause", pick.Skirmish)
	}
	others := make([][]byte, 3)
	for i := 1; i < 4; i++ {
		others[i-1], _ = json.Marshal(n.get(p[i].Token))
	}
	change := func(kind string, rev uint64, status int) {
		cmdWithRound(n, p[0].Token, pick.Round, fmt.Sprintf(`{"op":"skirmish-pick","fight":1,"skirmishRev":%d,"draftRev":%d,"kind":%q}`, pick.Skirmish.PhaseRev, rev, kind), status)
	}
	change("line", 1, 200)
	change("recon", 1, 409)
	change("recon", 2, 200)
	for i := 1; i < 4; i++ {
		s := n.get(p[i].Token)
		data, _ := json.Marshal(s)
		if !bytes.Equal(others[i-1], data) || *s.Skirmish.RemainingMS != 20000 {
			t.Fatalf("real private draft changed outsider seat %d", i+1)
		}
	}
	f := fixedZipFeed(t, n, p[0].Token)
	var rx receivedFrame
	if !f.readDelta(&rx).full || rx.snap.Skirmish.Draft != "recon" || rx.snap.Skirmish.DraftRev != 3 {
		t.Fatal("reconnect draft was not own newest value")
	}
	f.close()
	at = at.Add(20 * time.Second)
	n.h.advance(at)
	second := n.get(p[0].Token)
	if second.Round != initial.Round+1 || second.Game.Tick != 0 || second.Skirmish.Fight != 2 || second.Skirmish.Roster != nil {
		t.Fatal("not one authoritative new fight", second.Skirmish)
	}
	for _, e := range second.Game.Entities {
		if e.Owner == 1 && e.Kind == "scout" {
			t.Fatal("private replacement was not applied")
		}
		if e.Owner == 4 && e.Kind == "pulse" {
			t.Fatal("private replacement was applied to ally")
		}
	}
	cmdWithRound(n, p[0].Token, pick.Round, fmt.Sprintf(`{"op":"stop","ids":[%d],"fight":1,"skirmishRev":%d}`, initial.Game.Entities[0].ID, pick.Skirmish.PhaseRev), 409)
	// Both opponents make an explicit departure. No extra encounter win.
	for _, i := range []int{1, 2} {
		teamLeave(n, p[i].Token, second.Round)
	}
	end := n.get(p[0].Token)
	if end.Phase != "over" || end.Skirmish.WinnerTeam != 1 || end.Skirmish.Reason != "team-left" || end.Skirmish.Wins != [2]int{} || len(end.Skirmish.History) != 1 {
		t.Fatal("departure manufactured a fight or victory count", end.Skirmish)
	}
	n.cmd(p[0].Token, `{"op":"again"}`, 200)
	n.cmd(p[0].Token, `{"op":"settings"}`, 200)
	back := n.get(p[0].Token)
	if back.Config != base.Config || back.Skirmish != nil || len(back.Players) != 2 {
		t.Fatal("wrong normal settings after arena", back)
	}
	for _, restored := range back.Players {
		old := base.Players[restored.ID-1]
		if restored.Player != old.Player {
			t.Fatal("permanent changes from arena placement", restored, old)
		}
	}
}

func TestTeamArenaOneDepartureStaysAbsentAndHostCanContinue(t *testing.T) {
	retiredArenaLaunchTest(t)
	n, p, at := teamArenaHTTP(t)
	armTeams(t, n, p, at)
	s := n.get(p[0].Token)
	teamLeave(n, p[0].Token, s.Round)
	room := n.get(p[3].Token)
	if room.Phase != "game" || room.Host == s.You || room.Round != s.Round || squadCount(room, 1) != 0 || squadCount(room, 4) != 3 ||
		room.Skirmish.Wins != [2]int{} {
		t.Fatal("departure terminated an allied battle or changed clock", room)
	}
	for range 500 {
		at = at.Add(100 * time.Millisecond)
		n.h.advance(at)
	}
	pick := n.get(p[3].Token)
	if pick.Phase != skirmishPickPhase || pick.Skirmish.Draft != "keep" || pick.Skirmish.Roster == nil {
		t.Fatal("the remaining ally cannot pick", pick.Skirmish)
	}
	n.h.advance(at.Add(20 * time.Second))
	again := n.get(p[3].Token)
	if again.Skirmish.Fight != 2 || squadCount(again, 1) != 0 || squadCount(again, 4) != 3 {
		t.Fatal("departed squad automatically replaced", again.Skirmish)
	}
	n.check(n.req(http.MethodPost, "/api/leave", p[0].Token, "{}"), 401, nil)
}

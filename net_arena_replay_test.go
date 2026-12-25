package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"testing"
	"time"
)

type arenaWireReplayItem struct {
	Full  *snapshot        `json:"full"`
	Delta *wireDelta       `json:"delta"`
	Mark  *arenaReplayMark `json:"a"`
}

func readArenaReplay(n netTest, token string, m replayManifest) (rows []arenaWireReplayItem) {
	n.t.Helper()
	for k, b := range m.Blocks {
		var page []arenaWireReplayItem
		n.check(n.req(http.MethodGet, fmt.Sprintf("/api/replay?round=%d&chunk=%d", m.Round, k), token, ""), 200, &page)
		if len(page) != b.Count || len(page) > 25 || b.First != len(rows) {
			n.t.Fatal("bad indexed blocks", b)
		}
		var last *snapshot
		for i, row := range page {
			if row.Delta != nil {
				if last == nil {
					n.t.Fatal("arena block needs previous chunk")
				}
				x, err := row.Delta.apply(*last, uint64(i))
				if err != nil {
					n.t.Fatal(err)
				}
				row.Full = &x
			}
			if row.Full != nil && (row.Full.Code != "" || row.Full.You != m.You || row.Full.Skirmish != nil) {
				n.t.Fatal("live or foreign metadata in sealed chunk", row.Full)
			}
			last = row.Full
			rows = append(rows, row)
		}
	}
	if len(rows) != m.Frames || len(rows) != len(m.Arena.Times) {
		n.t.Fatal("incomplete arena index", m)
	}
	return
}

func advanceArenaReplay(n netTest, at time.Time, ticks int) time.Time {
	for range ticks {
		for len(n.h.replay.jobs) > replayQueueSize/3 {
			time.Sleep(time.Millisecond)
		}
		at = at.Add(100 * time.Millisecond)
		n.h.advance(at)
	}
	return at
}

func submitArenaAt(n netTest, token string, at time.Time, op, kind string, draft uint64, status int) {
	n.t.Helper()
	v := n.get(token)
	c := wireCommand{Op: op, Kind: kind, Fight: &v.Skirmish.Fight, SkirmishRev: &v.Skirmish.PhaseRev}
	if op == "skirmish-pick" {
		c.DraftRev = &draft
	}
	err := n.h.command(token, c, at, &v.Round)
	if status == 200 && err != nil || status != 200 && err == nil {
		n.t.Fatalf("arena command %s %s unexpected error %v wanted %d", op, kind, err, status)
	}
	if status != 200 {
		if p, ok := err.(*problem); !ok || p.status != status {
			n.t.Fatalf("arena command got %#v wanted %d", err, status)
		}
	}
}

func TestArenaReplayOwnerDraftsFullTimelineAndMixedRetention(t *testing.T) {
	retiredArenaLaunchTest(t)
	n := replayNetTest(t, standardReplayLimits)
	var p [4]sessionReply
	p[0] = n.enter("Хозяин", "")
	for i := 1; i < 4; i++ {
		p[i] = n.enter(fmt.Sprintf("Пилот %d", i+1), p[0].Snapshot.Code)
	}
	host := p[0].Token
	n.cmd(host, `{"op":"start"}`, 200)
	before := n.get(host)
	for i := 1; i < 4; i++ {
		n.cmd(p[i].Token, `{"op":"resign"}`, 200)
	}
	old := waitReplay(n, host, before.Round)
	if old.Version != 1 || old.Kind != "" {
		t.Fatal("ordinary v1 changed at outset")
	}
	n.cmd(host, `{"op":"again"}`, 200)
	n.cmd(host, `{"op":"settings","map":"arena-teams","mode":"teams","objective":"skirmish"}`, 200)
	n.cmd(host, `{"op":"start"}`, 200)
	start := n.get(host)
	at := time.Now()
	for _, person := range p {
		if _, err := n.h.watch(person.Token, at, false); err != nil {
			t.Fatal(err)
		}
	}
	auth := func(s sessionReply, key uint64, status int) {
		n.check(n.req("GET", fmt.Sprintf("/api/replay?round=%d&chunk=0", key), s.Token, ""), status, nil)
	}
	auth(p[0], start.Round, 404)
	at = advanceArenaReplay(n, at, 500)
	phase := n.get(host)
	if phase.Phase != skirmishPickPhase {
		t.Fatal("waiting for genuine timeout", phase.Skirmish)
	}
	auth(p[0], start.Round, 404)
	friend := p[2].Token
	prior, _ := json.Marshal(n.get(friend))
	submitArenaAt(n, host, at.Add(2*time.Second), "skirmish-pick", "line", 1, 200)
	submitArenaAt(n, p[1].Token, at.Add(3500*time.Millisecond), "skirmish-pick", "recon", 1, 200)
	submitArenaAt(n, host, at.Add(4*time.Second), "skirmish-pick", "line", 2, 200)
	submitArenaAt(n, host, at.Add(5*time.Second), "skirmish-pick", "gibberish", 2, 400)
	submitArenaAt(n, host, at.Add(5500*time.Millisecond), "skirmish-pick", "keep", 1, 409)
	submitArenaAt(n, host, at.Add(6500*time.Millisecond), "skirmish-pick", "recon", 2, 200)
	submitArenaAt(n, host, at.Add(12*time.Second), "skirmish-pick", "keep", 3, 200)
	after, _ := json.Marshal(n.get(friend))
	if !slices.Equal(prior, after) {
		t.Fatal("foreign draft observable on live side")
	}
	f := fixedZipFeed(t, n, host)
	var rx receivedFrame
	if !f.readDelta(&rx).full || rx.snap.Skirmish.Draft != "keep" || rx.snap.Skirmish.DraftRev != 4 {
		t.Fatal("F5 lost own accepted pick", rx.snap.Skirmish)
	}
	f.close()
	at = at.Add(20 * time.Second)
	n.h.advance(at)
	second := n.get(host)
	if second.Round != start.Round+1 || second.Game.Tick != 0 {
		t.Fatal("no second chapter")
	}
	at = advanceArenaReplay(n, at, 500)
	at = at.Add(20 * time.Second)
	n.h.advance(at)
	advanceArenaReplay(n, at, 500)
	finished := n.get(host)
	if finished.Phase != "over" || finished.Skirmish.Reason != "series_draw" {
		t.Fatal("wanted genuine 3-fight draw", finished.Skirmish)
	}
	m := waitReplay(n, host, start.Round)
	if m.Version != 2 || m.Kind != "skirmish" || m.Arena.DurationMS != 190000 || len(m.Arena.Chapters) != 5 || m.Arena.Wins != [2]int{} || m.Winner != 0 {
		t.Fatal("invalid genuine series", m)
	}
	rows := readArenaReplay(n, host, m)
	var drafts []string
	var elapsed []int
	for i, item := range rows {
		if item.Mark != nil && item.Mark.Kind == "choice" {
			drafts = append(drafts, item.Mark.Draft)
			elapsed = append(elapsed, m.Arena.Times[i]-50000)
		}
		for _, ch := range m.Arena.Chapters {
			if ch.Frame == i && ch.Kind == "fight" {
				if item.Full == nil || item.Full.Game.Tick != 0 || item.Full.Game.Over {
					t.Fatal("chapter is not an independent zero tick", ch)
				}
			}
		}
	}
	if !reflect.DeepEqual(drafts, []string{"line", "recon", "keep"}) || !reflect.DeepEqual(elapsed, []int{2000, 6500, 12000}) {
		t.Fatal("private selection exact chronology", drafts, elapsed)
	}
	if !reflect.DeepEqual(rows[0].Full.Game, start.Game) || !reflect.DeepEqual(rows[m.Arena.Chapters[2].Frame].Full.Game, second.Game) {
		t.Fatal("replay departed from personal t0 views")
	}
	other := waitReplay(n, friend, start.Round)
	for _, item := range readArenaReplay(n, friend, other) {
		if item.Mark != nil && item.Mark.Kind == "choice" {
			t.Fatal("ally got someone else's choice")
		}
	}
	auth(p[0], second.Round, 404)
	teamLeave(n, p[2].Token, finished.Round)
	auth(p[2], start.Round, 401)
	n.cmd(host, `{"op":"again"}`, 200)
	n.cmd(host, `{"op":"settings"}`, 200)
	n.cmd(host, `{"op":"start"}`, 200)
	ordinary := n.get(host)
	auth(p[0], start.Round, 404)
	for _, i := range []int{1, 3} {
		n.cmd(p[i].Token, `{"op":"resign"}`, 200)
	}
	again := waitReplay(n, host, ordinary.Round)
	if again.Version != 1 {
		t.Fatal("subsequent ordinary replay version")
	}
	var list replayIndex
	n.check(n.req("GET", "/api/replay", host, ""), 200, &list)
	if len(list.Recent) != 2 || list.Recent[0].Round != ordinary.Round || list.Recent[1].Round != start.Round || list.Recent[1].Kind != "skirmish" {
		t.Fatal("mixed retention", list)
	}
	auth(p[0], before.Round, 404)
	auth(p[0], start.Round, 200)
	t.Logf("ordinary→arena→ordinary, full arena %d ms / %d frames / %d seek blocks, 3 owner-only choices at %v", m.Arena.DurationMS, m.Frames, len(m.Blocks), elapsed)
}

func TestArenaReplaySameTickStopAndEarlyPickExit(t *testing.T) {
	retiredArenaLaunchTest(t)
	n := replayNetTest(t, standardReplayLimits)
	a := n.enter("Хозяин", "")
	b := n.enter("Соперник", a.Snapshot.Code)
	n.cmd(a.Token, `{"op":"settings","map":"arena","mode":"ffa","objective":"skirmish"}`, 200)
	n.cmd(a.Token, `{"op":"start"}`, 200)
	start := n.get(a.Token)
	submitArenaAt(n, b.Token, time.Now(), "resign", "", 0, 200)
	m := waitReplay(n, a.Token, start.Round)
	frames := readArenaReplay(n, a.Token, m)
	if m.Frames != 3 || !slices.Equal(m.Arena.Times, []int{0, 0, 0}) || frames[0].Full == nil || frames[1].Mark.Kind != "stopped" ||
		frames[1].Full.Game.Over || frames[2].Mark.Kind != "result" || m.Arena.Wins != [2]int{} || m.Reason != "resigned" {
		t.Fatal("same tick t0/stop/result manufactured a victory", m, frames)
	}
	n.cmd(a.Token, `{"op":"again"}`, 200)
	n.cmd(a.Token, `{"op":"start"}`, 200)
	start = n.get(a.Token)
	at := time.Now()
	for _, person := range []sessionReply{a, b} {
		if _, err := n.h.watch(person.Token, at, false); err != nil {
			t.Fatal(err)
		}
	}
	at = advanceArenaReplay(n, at, 500)
	submitArenaAt(n, a.Token, at.Add(2*time.Second), "skirmish-pick", "line", 1, 200)
	submitArenaAt(n, b.Token, at.Add(3700*time.Millisecond), "resign", "", 0, 200)
	m = waitReplay(n, a.Token, start.Round)
	frames = readArenaReplay(n, a.Token, m)
	if m.Arena.DurationMS != 53700 || len(m.Arena.Chapters) != 2 || frames[len(frames)-2].Mark.Kind != "pick-end" || frames[len(frames)-2].Mark.Draft != "line" || m.Arena.Wins != [2]int{} || m.Reason != "resigned" {
		t.Fatal("left/referee decision padded the pause or gave extra score", m)
	}
	t.Log("same-tick 3 distinct ordinals; early pause ended at 3.7s, no extra point")
}

func TestArenaReplayBudgetFailureKeepsPreviousOrdinary(t *testing.T) {
	retiredArenaLaunchTest(t)
	limits := standardReplayLimits
	limits.perSeat = 8 << 10
	n := replayNetTest(t, limits)
	a := n.enter("Хозяин", "")
	b := n.enter("Соперник", a.Snapshot.Code)
	n.cmd(a.Token, `{"op":"start"}`, 200)
	ordinary := n.get(a.Token)
	n.cmd(b.Token, `{"op":"resign"}`, 200)
	waitReplay(n, a.Token, ordinary.Round)
	n.cmd(a.Token, `{"op":"again"}`, 200)
	n.cmd(a.Token, `{"op":"settings","map":"arena","mode":"ffa","objective":"skirmish"}`, 200)
	n.cmd(a.Token, `{"op":"start"}`, 200)
	arena := n.get(a.Token)
	submitArenaAt(n, b.Token, time.Now(), "resign", "", 0, 200)
	for i := 0; i < 300; i++ {
		var out replayIndex
		n.check(n.req("GET", "/api/replay", a.Token, ""), 200, &out)
		if out.Status == "unavailable" {
			if len(out.Recent) != 1 || out.Recent[0].Round != ordinary.Round {
				t.Fatal("failed recording evicted previous archival data", out)
			}
			n.check(n.req("GET", fmt.Sprintf("/api/replay?round=%d", arena.Round), a.Token, ""), 404, nil)
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("arena budget overflow not reported")
}

func TestArenaReplayQueueLossLeavesEarlierArchive(t *testing.T) {
	// Deterministic backpressure without spending simulation time on a race
	// against the real worker. The HTTP integration covers the same fate for
	// the actual budget limits.
	s := &replayStore{limits: standardReplayLimits, jobs: make(chan replayJob, replayQueueSize)}
	t0 := &replayTrack{store: s, round: 10}
	t0.sealed.Store(&replayArchive{size: 128})
	s.used.Store(128)
	a := &replayTrack{store: s, round: 11}
	p := &seat{replayLatest: a, replaySaved: []*replayTrack{t0}, replaySealing: []*replayTrack{a}}
	for range replayQueueSize {
		s.offer(replayJob{track: a})
	}
	s.offer(replayJob{track: a, final: true})
	p.reapReplays()
	if replayCause(a.cause.Load()) != replayBusy || a.sealed.Load() != nil || len(p.replaySealing) != 0 || len(p.replaySaved) != 1 || p.replaySaved[0] != t0 || s.used.Load() != 128 {
		t.Fatal("full arena recorder queue exposed a partial archive or lost prior replay")
	}
}

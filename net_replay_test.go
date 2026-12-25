package main

import (
	"compress/gzip"
	"contour/sim"
	"fmt"
	"io"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"
)

func replayNetTest(t *testing.T, lim replayLimits) netTest {
	n := newNetTest(t, false)
	n.h.replay = newReplayStore(lim)
	t.Cleanup(func() { n.h.close(); <-n.h.replay.stopped })
	return n
}

type replayWireItem struct {
	Full  *snapshot  `json:"full"`
	Delta *wireDelta `json:"delta"`
}

func replayWhole(n netTest, token string, m replayManifest) (flat []snapshot) {
	for k, b := range m.Blocks {
		var rows []replayWireItem
		n.check(n.req("GET", fmt.Sprintf("/api/replay?round=%d&chunk=%d", m.Round, k), token, ""), 200, &rows)
		if len(rows) != b.Count || b.Count > replayBlockFrames || b.First != len(flat) || rows[0].Full == nil {
			n.t.Fatal("wrong indexed block", b)
		}
		var old snapshot
		for i, w := range rows {
			if (w.Full == nil) == (w.Delta == nil) {
				n.t.Fatal("ambiguous replay item")
			}
			if w.Full != nil {
				if i != 0 && w.Full.Phase != "over" {
					n.t.Fatal("uneconomical interior full")
				}
				old = *w.Full
			} else {
				var err error
				old, err = w.Delta.apply(old, uint64(i))
				if err != nil {
					n.t.Fatal(err)
				}
			}
			if old.You != m.You || old.Round != m.Round || old.Code != "" || old.Skirmish != nil {
				n.t.Fatal("replay has invalid seat or session metadata")
			}
			flat = append(flat, old)
		}
	}
	if len(flat) != m.Frames || flat[0].Game.Tick != 0 || flat[0].Game.Over || !flat[len(flat)-1].Game.Over || flat[len(flat)-1].Game.Tick != m.Ticks {
		n.t.Fatal("not a complete timeline", m)
	}
	return
}
func waitReplay(n netTest, token string, round uint64) replayManifest {
	t := n.t
	until := time.Now().Add(4 * time.Second)
	for time.Now().Before(until) {
		var li replayIndex
		n.check(n.req("GET", "/api/replay", token, ""), 200, &li)
		if li.Status == "unavailable" {
			t.Fatal(li.Message)
		}
		for _, a := range li.Recent {
			if a.Round == round {
				var out replayManifest
				n.check(n.req("GET", fmt.Sprintf("/api/replay?round=%d", round), token, ""), 200, &out)
				return out
			}
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatal("archive never sealed")
	return replayManifest{}
}
func driveReplay(n netTest, at *time.Time, ticks int, after func(int)) {
	for i := 1; i <= ticks; i++ {
		*at = at.Add(100 * time.Millisecond)
		for len(n.h.replay.jobs) > 8 {
			time.Sleep(time.Millisecond)
		}
		n.h.advance(*at)
		if after != nil {
			after(i)
		}
	}
}
func echoReplayProjection(t *testing.T, want sim.State, got sim.State) {
	t.Helper()
	// The regular wire reconstructors may reuse nil for an empty list.
	if len(want.Events) == 0 && len(got.Events) == 0 {
		want.Events = nil
		got.Events = nil
	}
	if len(want.Entities) == 0 && len(got.Entities) == 0 {
		want.Entities = nil
		got.Entities = nil
	}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("authoritative view mismatch at tick %d: fog=%v terrain=%v entities=%v events=%v scores=%v", want.Tick, want.Fog == got.Fog, want.Terrain == got.Terrain, reflect.DeepEqual(want.Entities, got.Entities), reflect.DeepEqual(want.Events, got.Events), reflect.DeepEqual(want.Scores, got.Scores))
	}
}
func TestReplayHTTPSeatOnlyFogContinuityFinalAndTwoRounds(t *testing.T) {
	n := replayNetTest(t, standardReplayLimits)
	a := n.enter("Первый", "")
	b := n.enter("Второй", a.Snapshot.Code)
	c := n.enter("Третий", a.Snapshot.Code)
	stranger := n.enter("Другой", "")
	n.cmd(a.Token, `{"op":"settings","map":"ring","mode":"ffa","objective":"elimination"}`, 200)
	n.cmd(a.Token, `{"op":"start"}`, 200)
	at := time.Now()
	f, err := n.h.watch(a.Token, at, false)
	if err != nil {
		t.Fatal(err)
	}
	bf, err := n.h.watch(b.Token, at, false)
	if err != nil {
		t.Fatal(err)
	}
	round := n.get(a.Token).Round
	n.check(n.req("GET", "/api/replay", a.Token, ""), 404, nil)
	n.check(n.req("GET", "/api/replay?round=1&chunk=0", a.Token, ""), 404, nil)
	n.check(n.req("GET", "/api/replay", "", ""), 401, nil)
	n.check(n.req("POST", "/api/replay", a.Token, "{}"), 405, nil)
	want := map[int][]sim.State{}
	collect := func() {
		n.h.mu.Lock()
		defer n.h.mu.Unlock()
		r := n.h.rooms[a.Snapshot.Code]
		for _, p := range []sessionReply{a, b, c} {
			id := p.Snapshot.You
			want[id] = append(want[id], r.game.View(id))
		}
	}
	collect()
	// One reconnected stream and one true full-map FFA observer exercise
	// different paths into the same personal replay recorder.
	at = at.Add(130 * time.Millisecond)
	worker := ownUnit(n.get(a.Token), a.Snapshot.You, "worker")
	n.cmd(a.Token, fmt.Sprintf(`{"op":"move","ids":[%d],"x":%g,"y":%g}`, worker.ID, worker.X+4, worker.Y), 200)
	driveReplay(n, &at, 12, func(i int) {
		if i%2 == 0 {
			collect()
		}
	})
	n.cmd(b.Token, `{"op":"resign"}`, 200)
	n.check(n.req("POST", "/api/disposition", b.Token, fmt.Sprintf(`{"choice":"watch","round":%d}`, round)), 200, nil)
	if g := n.get(b.Token).Game; strings.ContainsAny(g.Fog, "01") {
		t.Fatal("fixture never saw whole FFA as an observer")
	}
	n.h.unwatch(a.Token, f, at)
	driveReplay(n, &at, 56, func(i int) {
		if i%2 == 0 {
			collect()
		}
	})
	if _, err = n.h.watch(a.Token, at, false); err != nil {
		t.Fatal(err)
	}
	n.h.unwatch(b.Token, bf, at)
	n.cmd(c.Token, `{"op":"resign"}`, 200)
	collect()
	var first replayManifest
	for _, seat := range []sessionReply{a, b, c} {
		m := waitReplay(n, seat.Token, round)
		if seat.Token == a.Token {
			first = m
		}
		views := replayWhole(n, seat.Token, m)
		if len(views) != len(want[seat.Snapshot.You]) || len(m.Blocks) < 2 {
			t.Fatal("missing offline samples", len(views), m)
		}
		for i, s := range views {
			echoReplayProjection(t, want[seat.Snapshot.You][i], *s.Game)
		}
		if seat.Token == b.Token && !strings.ContainsAny(views[len(views)-2].Game.Fog, "01") {
			t.Fatal("observer leaked into replay")
		}
	}
	if first.Ticks != 68 || first.Frames != 36 || first.Reason != "Последняя сторона со зданиями" {
		t.Fatal(first)
	}
	n.check(n.req("GET", fmt.Sprintf("/api/replay?round=%d&chunk=0", round), stranger.Token, ""), 404, nil)
	n.check(n.req("GET", fmt.Sprintf("/api/replay?round=%d&chunk=999", round), a.Token, ""), 404, nil)
	n.check(n.req("GET", "/api/replay?round=1&round=2", a.Token, ""), 400, nil)

	req := n.req("GET", fmt.Sprintf("/api/replay?round=%d&chunk=0", round), a.Token, "")
	req.Header.Set("Accept-Encoding", "gzip")
	res, err := n.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.Header.Get("Cache-Control") != "no-store" || res.Header.Get("Content-Encoding") != "gzip" {
		t.Fatal(res.Header)
	}
	z, err := gzip.NewReader(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(z)
	if err != nil {
		t.Fatal(err)
	}
	z.Close()
	for _, secret := range []string{a.Token, b.Token, c.Token, a.Snapshot.Code} {
		if strings.Contains(string(body), secret) {
			t.Fatal("credential or invitation leaked in block")
		}
	}

	// Retain the completed replay across Again -> next game -> final.
	n.cmd(replayLeader(n, a, b, c), `{"op":"again"}`, 200)
	n.check(n.req("GET", "/api/replay?round=1&chunk=0", a.Token, ""), 200, nil)
	for _, seat := range []sessionReply{b, c} {
		if _, err = n.h.watch(seat.Token, time.Now(), false); err != nil {
			t.Fatal(err)
		}
	}
	n.cmd(replayLeader(n, a, b, c), `{"op":"start"}`, 200)
	n.check(n.req("GET", "/api/replay?round=1&chunk=0", a.Token, ""), 404, nil)
	second := n.get(a.Token).Round
	n.cmd(b.Token, `{"op":"resign"}`, 200)
	n.cmd(c.Token, `{"op":"resign"}`, 200)
	same := waitReplay(n, a.Token, second)
	rows := replayWhole(n, a.Token, same)
	if len(rows) != 2 || !rows[1].Game.Over || rows[0].Game.Tick != 0 || rows[1].Game.Tick != 0 {
		t.Fatal("same-tick final not distinct", same)
	}
	var retained replayIndex
	n.check(n.req("GET", "/api/replay", a.Token, ""), 200, &retained)
	if len(retained.Recent) != 2 || retained.Recent[0].Round != second || retained.Recent[1].Round != round {
		t.Fatal(retained)
	}
	n.cmd(replayLeader(n, a, b, c), `{"op":"again"}`, 200)
	n.check(n.req("POST", "/api/leave", b.Token, "{}"), 200, nil)
	replacement := n.enter("Новый", a.Snapshot.Code)
	if replacement.Snapshot.You != b.Snapshot.You {
		t.Fatal("fixture did not reuse seat number")
	}
	n.check(n.req("GET", "/api/replay?round=1&chunk=0", b.Token, ""), 401, nil)
	n.check(n.req("GET", "/api/replay?round=1&chunk=0", replacement.Token, ""), 404, nil)
	t.Log("3 independent exact View tracks 0:2:68+final, observer never widened, reconnect gap intact, 2 sealed rounds, new/foreign tokens denied")
}

func replayLeader(n netTest, seats ...sessionReply) string {
	id := n.get(seats[0].Token).Host
	for _, p := range seats {
		if p.Snapshot.You == id {
			return p.Token
		}
	}
	n.t.Fatal("fixture has no host", id)
	return ""
}

func ownUnit(s snapshot, id int, kind string) sim.Entity {
	for _, e := range s.Game.Entities {
		if e.Owner == id && e.Kind == kind {
			return e
		}
	}
	return sim.Entity{}
}

func TestReplayOverflowNeverSealsPartialAndKeepsPrevious(t *testing.T) {
	lim := standardReplayLimits
	lim.ticks = 8
	n := replayNetTest(t, lim)
	a := n.enter("Первый", "")
	b := n.enter("Второй", a.Snapshot.Code)
	n.cmd(a.Token, `{"op":"settings","map":"ring","mode":"ffa","objective":"elimination"}`, 200)
	n.cmd(a.Token, `{"op":"start"}`, 200)
	n.cmd(b.Token, `{"op":"resign"}`, 200)
	previous := waitReplay(n, a.Token, 1)
	previousFrames := replayWhole(n, a.Token, previous)
	n.cmd(a.Token, `{"op":"again"}`, 200)
	n.cmd(a.Token, `{"op":"start"}`, 200)
	at := time.Now()
	driveReplay(n, &at, 12, nil)
	n.cmd(b.Token, `{"op":"resign"}`, 200)
	var index replayIndex
	n.check(n.req("GET", "/api/replay", a.Token, ""), 200, &index)
	if index.Status != "unavailable" || index.Round != 2 || len(index.Recent) != 1 || index.Recent[0] != previous.replaySummary || index.Message != "Повтор не сохранён: превышен допустимый размер или длительность записи." {
		t.Fatal(index)
	}
	n.check(n.req("GET", "/api/replay?round=2", a.Token, ""), 404, nil)
	n.check(n.req("GET", "/api/replay?round=2&chunk=0", a.Token, ""), 404, nil)
	var retained replayManifest
	n.check(n.req("GET", "/api/replay?round=1", a.Token, ""), 200, &retained)
	if !reflect.DeepEqual(retained, previous) || !reflect.DeepEqual(replayWhole(n, a.Token, retained), previousFrames) {
		t.Fatal("limit for round 2 changed the already sealed round 1")
	}

	r := &replayStore{jobs: make(chan replayJob, replayQueueSize), limits: standardReplayLimits}
	tap := &replayTrack{store: r}
	for i := range replayQueueSize {
		r.offer(replayJob{track: &replayTrack{store: r}, state: &sim.State{Tick: i * 2}})
	}
	r.offer(replayJob{track: tap, state: &sim.State{}})
	if replayCause(tap.cause.Load()) != replayBusy || len(r.jobs) != 48 || tap.sealed.Load() != nil {
		t.Fatal("blocking or partial overflow")
	}
}

func TestReplayWriterPackedAndPlainCaps(t *testing.T) {
	for _, clip := range []string{"packed", "plain", "global", "seat", "discontinuity"} {
		t.Run(clip, func(t *testing.T) {
			lim := standardReplayLimits
			switch clip {
			case "packed":
				lim.packed = 10
			case "plain":
				lim.staging = 512
			case "global":
				lim.total = 3
			case "seat":
				lim.perSeat = 3
			}
			s := &replayStore{limits: lim}
			w := replayWorker{s: s, active: make(map[*replayTrack]*replayAssembly)}
			track := &replayTrack{store: s}
			w.write(replayJob{track: track, state: &sim.State{W: 2, H: 2, Terrain: "..??", Fog: "2200"}})
			tick := 1
			if clip == "discontinuity" {
				tick = 7
			}
			w.write(replayJob{track: track, state: &sim.State{Tick: tick, Over: true}, final: true})
			if track.cause.Load() == 0 || track.sealed.Load() != nil || len(w.active) != 0 || w.staging != 0 || s.used.Load() != 0 {
				t.Fatal("partial archive or leaked memory", clip, track.cause.Load(), len(w.active), w.staging, s.used.Load())
			}
		})
	}
}

func replayP95(v []time.Duration) time.Duration {
	slices.Sort(v)
	return v[(len(v)-1)*95/100]
}
func medianReplay(v []int64) int64 {
	sort.Slice(v, func(i, j int) bool { return v[i] < v[j] })
	return v[len(v)/2]
}

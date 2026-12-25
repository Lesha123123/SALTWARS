package main

import (
	"bytes"
	"contour/sim"
	"fmt"
	"io"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestRecoveryStage4aPublicDurability(t *testing.T) {
	n := newNetTest(t, false)
	var rules sim.Rules
	n.check(n.req("GET", "/api/rules", "", ""), 200, &rules)
	h := n.enter("Stage4Host", "")
	seats := []sessionReply{h}
	fs := []string{"forge", "drift", "prism", "bastion"}
	for i := 1; i < 4; i++ {
		seats = append(seats, n.enter(fmt.Sprintf("Stage4Seat%d", i), h.Snapshot.Code))
	}
	for i, s := range seats {
		n.cmd(s.Token, fmt.Sprintf(`{"op":"self","faction":%q}`, fs[i]), 200)
	}
	n.cmd(h.Token, `{"op":"settings","map":"dams","mode":"teams","objective":"elimination"}`, 200)
	n.cmd(h.Token, `{"op":"start"}`, 200)
	for i, s := range seats {
		v := n.get(s.Token)
		if v.Game == nil || v.Game.W != 154 || len(v.Players) != 4 {
			t.Fatal("not real 2x2")
		}
		wh, ws := 2300, 0
		if fs[i] == "prism" {
			wh, ws = 1150, 1150
		}
		ok := false
		for _, e := range v.Game.Entities {
			if e.Owner == v.You && e.Kind == "hq" {
				if e.HP != wh || e.MaxHP != wh || e.Shield != ws || e.MaxShield != ws {
					t.Fatalf("%s actual initial HQ %+v", fs[i], e)
				}
				ok = true
			}
		}
		if !ok || rules.Sites[fs[i]]["hq"].HP != wh || rules.Sites[fs[i]]["hq"].Shield != ws {
			t.Fatal("rules and actual HQ diverge")
		}
	}
	t.Log("4 real human seats Dams: initial HQ Marten/Welts/Ostov2300 hull; Iris1150 hull+1150 shield; /api/rules matches")
}

// These obsolete live-launch cases are not a release gate for a deliberately
// removed mode. Internal sim tests and historical archive-reader tests remain.
func retiredArenaLaunchTest(t *testing.T) {
	t.Helper()
	t.Skip("New Skirmish launch intentionally removed; archived replay compatibility is tested by TestRecoveryHistoricalArenaArchiveRead")
}

func TestRecoveryRemovedSkirmishAndOrdinaryModes(t *testing.T) {
	for _, objective := range []string{"control", "elimination"} {
		t.Run(objective, func(t *testing.T) {
			n := newNetTest(t, false)
			h := n.enter("RemovedHost", "")
			a := n.enter("RemovedGuest", h.Snapshot.Code)
			before := n.get(h.Token)
			for _, cmd := range []string{
				`{"op":"settings","map":"arena","mode":"ffa","objective":"skirmish"}`,
				`{"op":"settings","map":"arena-teams","mode":"teams","objective":"skirmish"}`,
				`{"op":"settings","map":"dams","mode":"teams","objective":"skirmish"}`,
				`{"op":"settings","map":"arena","mode":"ffa","objective":"control","minutes":15}`,
			} {
				n.cmd(h.Token, cmd, 400)
			}
			n.cmd(h.Token, `{"op":"bot","kind":"fill-arena"}`, 409)
			rejected := n.get(h.Token)
			if !reflect.DeepEqual(before.Config, rejected.Config) || !reflect.DeepEqual(before.Players, rejected.Players) || before.Round != rejected.Round || rejected.Skirmish != nil || rejected.Game != nil {
				t.Fatal("rejected retired mode changed lobby")
			}
			// Even a stale retired config cannot sneak through public start.
			n.h.mu.Lock()
			room := n.h.sessions[h.Token].room
			prior := room.config
			priorTeams := room.arenaTeams
			room.config = lobbyConfig{Map: "arena", Mode: "ffa", Objective: "skirmish"}
			n.h.mu.Unlock()
			n.cmd(h.Token, `{"op":"start"}`, 400)
			invalid := n.get(h.Token)
			if invalid.Round != before.Round || invalid.Game != nil || invalid.Skirmish != nil {
				t.Fatal("stale config launched retired arena")
			}
			n.h.mu.Lock()
			room.config = lobbyConfig{Map: "arena-teams", Mode: "teams", Objective: "skirmish"}
			room.arenaTeams[h.Snapshot.You] = 1
			room.arenaTeams[a.Snapshot.You] = 2
			n.h.mu.Unlock()
			n.cmd(h.Token, `{"op":"bot","kind":"fill-arena"}`, 409)
			if got := n.get(h.Token); len(got.Players) != 2 || got.Round != before.Round || got.Game != nil || got.Skirmish != nil {
				t.Fatal("stale fill mutated retired room")
			}
			n.h.mu.Lock()
			room.config = lobbyConfig{Map: "arena", Mode: "ffa", Objective: "control", Minutes: 15}
			n.h.mu.Unlock()
			n.cmd(h.Token, `{"op":"start"}`, 400)
			if got := n.get(h.Token); got.Round != before.Round || got.Game != nil || got.Skirmish != nil {
				t.Fatal("stale arena map silently became ordinary game")
			}
			n.h.mu.Lock()
			room.arenaTeams = priorTeams
			room.config = prior
			n.h.mu.Unlock()
			n.cmd(h.Token, fmt.Sprintf(`{"op":"settings","map":"dams","mode":"teams","objective":%q,"minutes":15}`, objective), 200)
			n.cmd(h.Token, `{"op":"start"}`, 200)
			live := n.get(h.Token)
			if live.Game == nil || live.Skirmish != nil || live.Game.Objective != objective || live.Config.Objective != objective || len(live.Players) != 2 || n.get(a.Token).Round != live.Round {
				t.Fatal("ordinary mode damaged")
			}
			t.Logf("retired settings/maps/fill/start rejected with no side effects; new real %s started normally", objective)
		})
	}
}
func TestRecoveryHistoricalArenaArchiveRead(t *testing.T) {
	n := replayNetTest(t, standardReplayLimits)
	h := n.enter("ArchiveHost", "")
	other := n.enter("ArchiveGuest", h.Snapshot.Code)
	v := n.get(h.Token)
	// Generate only a tiny legacy v2 archive fixture, not a match. No new
	// Skirmish room or start request, no gameplay or historical files changed.
	track := &replayTrack{store: n.h.replay, round: 77, config: lobbyConfig{Map: "arena", Mode: "ffa", Objective: "skirmish"}, you: v.You, players: v.Players}
	n.h.mu.Lock()
	owner := n.h.sessions[h.Token]
	owner.replayLatest = track
	owner.replaySealing = append(owner.replaySealing, track)
	n.h.mu.Unlock()
	g := &sim.State{Tick: 0, EndTick: 500, W: 25, H: 25, Fog: strings.Repeat("2", 625), Terrain: strings.Repeat(".", 625), Objective: "skirmish", Entities: []sim.Entity{{ID: 1, Owner: v.You, Kind: "guard", X: 6, Y: 12, HP: 160, MaxHP: 160}}}
	stopped := *g
	stopped.Tick = 1
	n.h.replay.offer(replayJob{track: track, state: g, arena: arenaReplayMoment{round: 77, fight: 1, at: 0}})
	n.h.replay.offer(replayJob{track: track, state: &stopped, arena: arenaReplayMoment{round: 77, fight: 1, at: 100, kind: "stopped"}})
	n.h.replay.offer(replayJob{track: track, final: true, arena: arenaReplayMoment{round: 77, fight: 1, at: 100, kind: "result", reason: "resigned", winner: v.You}})
	m := waitReplay(n, h.Token, 77)
	if m.Version != 2 || m.Kind != "skirmish" || m.Frames != 3 || m.Arena == nil || m.Arena.DurationMS != 100 || m.Arena.Chapters[0].End != 1 {
		t.Fatalf("legacy manifest %+v", m)
	}
	rows := readArenaReplay(n, h.Token, m)
	if len(rows) != 3 || rows[0].Full.Game.Entities[0].ID != 1 || rows[1].Mark.Kind != "stopped" || rows[2].Mark.Kind != "result" {
		t.Fatal("legacy frames lost")
	}
	n.check(n.req("GET", "/api/replay?round=77", other.Token, ""), 404, nil)
	arc := track.sealed.Load()
	r := n.req("GET", "/api/replay?round=77&chunk=0", h.Token, "")
	r.Header.Set("Accept-Encoding", "gzip")
	res, err := n.client.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	got, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != 200 || res.Header.Get("Content-Encoding") != "gzip" || !bytes.Equal(got, arc.packed[0]) {
		t.Fatal("historical packed bytes changed in reader")
	}
	t.Log("historical v2 archive sealed/read exact gzip, three old frames, foreign seat denied; no legacy game launched")
}

func TestRecoveryMartenDismantleLiveSSE(t *testing.T) {
	n := newNetTest(t, false)
	h := n.enter("MartenHost", "")
	seats := []sessionReply{h}
	for i := 1; i < 4; i++ {
		seats = append(seats, n.enter(fmt.Sprintf("MartenSeat%d", i), h.Snapshot.Code))
	}
	for _, s := range seats {
		n.cmd(s.Token, `{"op":"self","faction":"forge"}`, 200)
	}
	n.cmd(h.Token, `{"op":"settings","map":"dams","mode":"teams","objective":"elimination"}`, 200)
	n.cmd(h.Token, `{"op":"start"}`, 200)
	v := n.get(h.Token)
	if v.Game == nil || v.Game.W != 154 || len(v.Players) != 4 {
		t.Fatal("not real 4-seat Dams")
	}
	var hq, w sim.Entity
	for _, e := range v.Game.Entities {
		if e.Owner != v.You {
			continue
		}
		if e.Kind == "hq" {
			hq = e
		}
		if e.Kind == "worker" {
			n.cmd(h.Token, fmt.Sprintf(`{"op":"stop","ids":[%d]}`, e.ID), 200)
			if w.ID == 0 {
				w = e
			}
		}
	}
	var rules sim.Rules
	n.check(n.req("GET", "/api/rules", "", ""), 200, &rules)
	spec := rules.Sites["forge"]["depot"]
	if spec.Cost != 80 || w.ID == 0 || hq.ID == 0 {
		t.Fatal("wrong fixture")
	}
	dismantle := func(id int, status int) {
		n.cmd(h.Token, fmt.Sprintf(`{"op":"dismantle","ids":[%d],"target":%d}`, w.ID, id), status)
	}
	before := n.get(h.Token).Game.Ore
	dismantle(hq.ID, 409)
	if n.get(h.Token).Game.Ore != before {
		t.Fatal("free HQ denial changed salt")
	}
	var x, y float64
	siteOK := func(x, y float64) bool {
		for j := int(y) - 3; j <= int(y)+3; j++ {
			for i := int(x) - 3; i <= int(x)+3; i++ {
				if i < 1 || j < 1 || i >= 154 || j >= 154 || v.Game.Fog[i+j*v.Game.W] != '2' || v.Game.Terrain[i+j*v.Game.W] != '.' {
					return false
				}
			}
		}
		for _, e := range v.Game.Entities {
			if e.HP > 0 && math.Hypot(x-e.X, y-e.Y) < spec.Radius+.18+rules.Kinds[e.Kind].Radius+.45 {
				return false
			}
		}
		return true
	}
	for dy := -6; dy <= 6 && x == 0; dy++ {
		for dx := -6; dx <= 6; dx++ {
			xx, yy := math.Floor(hq.X)+.5+float64(dx), math.Floor(hq.Y)+.5+float64(dy)
			if siteOK(xx, yy) {
				x, y = xx, yy
				break
			}
		}
	}
	if x == 0 {
		t.Fatal("no real depot site")
	}
	n.cmd(h.Token, fmt.Sprintf(`{"op":"build","kind":"depot","ids":[%d],"x":%g,"y":%g}`, w.ID, x, y), 200)
	if n.get(h.Token).Game.Ore != before-80 {
		t.Fatal("actual depot debit")
	}
	depot := func(s snapshot) sim.Entity {
		for _, e := range s.Game.Entities {
			if e.Owner == s.You && e.Kind == "depot" && e.X == x && e.Y == y {
				return e
			}
		}
		return sim.Entity{}
	}
	var b sim.Entity
	for i := 0; i < 300; i++ {
		n.h.advance(time.Now())
		b = depot(n.get(h.Token))
		if b.Build >= 1 {
			break
		}
	}
	if b.Build < 1 {
		t.Fatal("real paid depot not ready")
	}
	n.cmd(h.Token, fmt.Sprintf(`{"op":"stop","ids":[%d]}`, w.ID), 200)
	before = n.get(h.Token).Game.Ore
	dismantle(b.ID, 200)
	if n.get(h.Token).Game.Ore != before {
		t.Fatal("before physical tick credit")
	}
	for i := 0; i < 50; i++ {
		n.h.advance(time.Now())
		b = depot(n.get(h.Token))
		if b.DismantleProgress >= .25 {
			break
		}
	}
	active := n.get(h.Token)
	b = depot(active)
	work := int(math.Round(b.DismantleProgress * 120))
	earned := 80 * 40 * work / (100 * 120)
	if !b.Dismantling || earned <= 0 || active.Game.Ore != before+earned {
		t.Fatalf("bad partial live work %+v ore%d", b, active.Game.Ore)
	}
	f := n.readFeed(h.Token, false)
	resume := f.find(func(s snapshot) bool { return s.Phase == "game" })
	if resume.Code != v.Code || resume.You != v.You || resume.Round != v.Round || resume.Game.Ore != before+earned || depot(resume).DismantleProgress != b.DismantleProgress || !depot(resume).Dismantling {
		t.Fatal("reconnect lost private dismantle progress")
	}
	f.close()
	for _, s := range seats[1:] {
		view := n.get(s.Token)
		for _, e := range view.Game.Entities {
			if e.Owner != view.You && (e.Dismantling || e.DismantleProgress != 0) {
				t.Fatal("other seat saw private dismantle")
			}
		}
	}
	n.cmd(h.Token, fmt.Sprintf(`{"op":"stop","ids":[%d]}`, w.ID), 200)
	for i := 0; i < 8; i++ {
		n.h.advance(time.Now())
	}
	stopped := n.get(h.Token)
	if depot(stopped).Dismantling || depot(stopped).DismantleProgress != b.DismantleProgress || stopped.Game.Ore != before+earned {
		t.Fatal("live Stop changed payout or left lock")
	}
	dismantle(b.ID, 200)
	for i := 0; i < 160; i++ {
		n.h.advance(time.Now())
		if depot(n.get(h.Token)).ID == 0 {
			break
		}
	}
	end := n.get(h.Token)
	if depot(end).ID != 0 || end.Game.Ore != before+32 {
		t.Fatalf("live resumed refund %d expected%d", end.Game.Ore, before+32)
	}
	dismantle(b.ID, 409)
	if n.get(h.Token).Game.Ore != end.Game.Ore {
		t.Fatal("destroyed target repeat paid")
	}
	t.Logf("4 real seats Dams depot80; partial %d ticks +%d, private SSE reconnect, Stop, resume complete +32 once; free HQ rejected", work, earned)
}

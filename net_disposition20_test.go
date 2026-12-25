package main

import (
	"bytes"
	"contour/sim"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func (n netTest) choose20(token string, round uint64, choice string, status int) dispositionReply {
	n.t.Helper()
	var ack dispositionReply
	r := n.req("POST", "/api/disposition", token, fmt.Sprintf(`{"choice":%q,"round":%d}`, choice, round))
	if status != 200 {
		n.check(r, status, nil)
		return ack
	}
	n.check(r, 200, &ack)
	if !ack.OK || ack.Round != round || ack.ViewRev == 0 {
		n.t.Fatal("invalid choice receipt")
	}
	return ack
}

func lobby20(t *testing.T, mode, objective string) (netTest, [4]sessionReply) {
	t.Helper()
	n := newNetTest(t, false)
	seats := [4]sessionReply{n.enter("Альфа", "")}
	for i, nick := range []string{"Бета", "Гамма", "Дельта"} {
		seats[i+1] = n.enter(nick, seats[0].Snapshot.Code)
	}
	cfg := n.get(seats[0].Token).Config
	if cfg.Objective != "control" || cfg.Minutes != 15 {
		t.Fatalf("wrong default objective: %+v", cfg)
	}
	n.cmd(seats[0].Token, fmt.Sprintf(`{"op":"settings","map":"ring","mode":%q,"objective":%q,"minutes":20}`, mode, objective), 200)
	n.cmd(seats[0].Token, `{"op":"start"}`, 200)
	return n, seats
}

func assertPublicObserver20(t *testing.T, s snapshot) {
	t.Helper()
	g := s.Game
	if g == nil || strings.ContainsAny(g.Fog, "01") || strings.Contains(g.Terrain, "?") ||
		g.Ore != 0 || g.Pop != 0 || g.Cap != 0 || len(g.Technologies) != 0 || len(g.Events) != 0 {
		t.Fatal("wanted a full world without any private account, research or events")
	}
	for _, e := range g.Entities {
		raw, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(raw, &fields); err != nil {
			t.Fatal(err)
		}
		for k := range fields {
			switch k {
			case "id", "owner", "kind", "x", "y", "hp", "maxHp", "build":
			case "progress":
				if e.Kind == "relay" {
					continue
				}
				t.Fatal("non-station progress in observer view")
			default:
				t.Fatalf("private or not allowlisted field in observer wire: %s", k)
			}
		}
	}
	for _, score := range g.Scores {
		if score.Kills != 0 || score.Mined != 0 || score.Made != 0 {
			t.Fatal("observer saw private score breakdown")
		}
	}
}

func assertNoOpponentPrivate20(t *testing.T, s snapshot) {
	t.Helper()
	for _, e := range s.Game.Entities {
		if e.Owner == s.You {
			continue
		}
		raw, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		for _, k := range []string{"queue", "orders", "nextOrders", "rally", "produces", "action", "dx", "dy", "target", "reserve", "reserveSec", "holding"} {
			if bytes.Contains(raw, []byte(`"`+k+`":`)) {
				t.Fatalf("foreign view leaked %s", k)
			}
		}
	}
}

func untilDisposition(f streamReader, base *receivedFrame, match func(snapshot) bool) receivedFrame {
	for {
		r := f.readDelta(base)
		if match(r.snap) {
			return r
		}
	}
}

func TestDisposition20FFARecoveryAndHostExit(t *testing.T) {
	n, seats := lobby20(t, "ffa", "elimination")
	first, peer := seats[0].Token, seats[1].Token
	legacy := n.get(first)
	if legacy.Config.Objective != "elimination" || legacy.Config.Minutes != 0 ||
		legacy.Game.EndTick != 0 || legacy.Game.Goal != 0 || legacy.Game.Objective != "elimination" {
		t.Fatal("elimination accepted a timer or point goal")
	}
	n.choose20(first, legacy.Round, "watch", 409)
	n.check(n.req("POST", "/api/disposition", first, `{"choice":"watch"}`), 400, nil)
	n.check(n.req("POST", "/api/disposition", "", `{"choice":"watch","round":1}`), 401, nil)
	forgedResume := n.req("GET", "/api/resume?choice=watch&disposition=watching", first, "")
	var probe snapshot
	n.check(forgedResume, 200, &probe)
	if !reflect.DeepEqual(probe, legacy) {
		t.Fatal("resume honored a client-side perspective override")
	}
	// The other seat receives only its own stream, never the first seat's
	// much broader choice. Its full snapshot is a separate HTTP reference.
	other := n.readFeed(peer, true, true, true)
	defer other.close()
	var otherBase receivedFrame
	otherFrame := other.readDelta(&otherBase)
	old := n.readFeed(first, true, true, true)
	defer old.close()
	var local receivedFrame
	start := old.readDelta(&local)
	if !start.full || !otherFrame.full || start.snap.Disposition != "" {
		t.Fatal("bad original full")
	}
	n.cmd(first, `{"op":"resign"}`, 200)
	n.choose20(first, legacy.Round-1, "watch", 409)
	dead := untilDisposition(old, &local, func(s snapshot) bool { return s.Disposition == "defeated" })
	if !dead.full || dead.seq != 1 || dead.snap.ViewRev <= start.snap.ViewRev ||
		dead.snap.Phase != "game" || !strings.Contains(dead.snap.Game.Fog, "0") {
		t.Fatal("defeat did not reset to a same-player narrow perspective")
	}
	n.check(n.req("GET", "/api/resume?choice=watch", first, ""), 200, &probe)
	if probe.Disposition != "defeated" || !reflect.DeepEqual(probe.Game, dead.snap.Game) {
		t.Fatal("reconnect before choice upgraded the field of view")
	}
	ack := n.choose20(first, legacy.Round, "watch", 200)
	watch := untilDisposition(old, &local, func(s snapshot) bool { return s.Disposition == "watching" })
	if !watch.full || watch.seq != 1 || watch.snap.ViewRev != ack.ViewRev || watch.snap.ViewRev <= dead.snap.ViewRev {
		t.Fatal("new watcher perspective did not force its own full base")
	}
	assertPublicObserver20(t, watch.snap)
	// Even a full legacy subscriber cannot ask for another seat's view.
	withoutDelta := n.readFeed(peer, true)
	defer withoutDelta.close()
	seen := withoutDelta.find(func(s snapshot) bool { return s.Phase == "game" })
	if seen.You != 2 || seen.Disposition != "" || !strings.Contains(seen.Game.Fog, "0") {
		t.Fatal("watch was reflected in unrelated feed")
	}
	assertNoOpponentPrivate20(t, seen)

	old.close()
	again := n.readFeed(first, true, true, true) // Actual stream closed and a new connection opens.
	defer again.close()
	var newBase receivedFrame
	newWatch := again.readDelta(&newBase)
	if !newWatch.full || newWatch.seq != 1 || newWatch.snap.Round != watch.snap.Round ||
		newWatch.snap.You != watch.snap.You || newWatch.snap.ViewRev != watch.snap.ViewRev || again.lease == old.lease {
		t.Fatal("transport reconnect did not restore exactly the same scope")
	}
	assertPublicObserver20(t, newWatch.snap)
	n.pulse(first, again.lease, 204)
	for range 10 {
		n.h.advance(time.Now())
	}
	next := again.readDelta(&newBase)
	if next.full || next.seq != 2 {
		t.Fatal("restored full baseline did not accept a delta in the same scope")
	}
	assertPublicObserver20(t, next.snap)
	wait := n.choose20(first, legacy.Round, "lobby", 200)
	lobby := untilDisposition(again, &newBase, func(s snapshot) bool { return s.Disposition == "waiting" })
	if !lobby.full || lobby.seq != 1 || lobby.snap.ViewRev != wait.ViewRev ||
		lobby.snap.Game != nil || lobby.snap.Phase != "lobby" {
		t.Fatal("waiting exposed a live game instead of a lobby")
	}
	n.cmd(first, `{"op":"again"}`, 409)
	n.cmd(first, `{"op":"start"}`, 409)
	n.cmd(first, `{"op":"settings","map":"ring","mode":"teams","minutes":15}`, 409)
	again.close()
	waitStream := n.readFeed(first, true, true, true)
	defer waitStream.close()
	var waitBase receivedFrame
	w := waitStream.readDelta(&waitBase)
	if w.snap.Phase != "lobby" || w.snap.Disposition != "waiting" || w.snap.Game != nil || w.snap.ViewRev != wait.ViewRev {
		t.Fatal("reconnect upgraded a waiting seat")
	}

	before := n.get(peer)
	n.choose20(first, legacy.Round, "leave", 200)
	n.check(n.req("GET", "/api/resume", first, ""), 401, nil)
	n.pulse(first, waitStream.lease, 401)
	after := n.get(peer)
	if after.Phase != "game" || after.Host != 2 || after.Round != before.Round || !reflect.DeepEqual(after.Game, before.Game) {
		t.Fatal("a defeated host departure changed or stopped the ongoing match")
	}
	n.cmd(peer, `{"op":"again"}`, 400)
	n.cmd(seats[2].Token, `{"op":"resign"}`, 200)
	n.cmd(seats[3].Token, `{"op":"resign"}`, 200)
	if n.get(peer).Phase != "over" {
		t.Fatal("remaining players did not get natural ending")
	}
	n.cmd(peer, `{"op":"again"}`, 200)
	after = n.get(peer)
	if after.Phase != "lobby" || after.Disposition != "" || after.Game != nil || slices.ContainsFunc(after.Players, func(p publicSeat) bool { return p.ID == 1 }) {
		t.Fatal("next lobby did not release departed seat")
	}
}

func TestDisposition20TeamsRemainPersonalAtEnd(t *testing.T) {
	n, seats := lobby20(t, "teams", "control")
	me, ally, foe, foe2 := seats[0].Token, seats[2].Token, seats[1].Token, seats[3].Token
	n.cmd(me, `{"op":"resign"}`, 200)
	before := n.get(me)
	if before.Disposition != "defeated" || len(before.Game.Entities) == 0 || !strings.Contains(before.Game.Fog, "0") {
		t.Fatal("missing allied but bounded view")
	}
	n.choose20(me, before.Round, "watch", 200)
	w := n.get(me)
	assertNoOpponentPrivate20(t, w)
	if w.Disposition != "watching" || !reflect.DeepEqual(w.Game, before.Game) {
		t.Fatal("team spectator was granted a wider projection")
	}
	n.cmd(foe, `{"op":"resign"}`, 200)
	n.cmd(foe2, `{"op":"resign"}`, 200)
	w = n.get(me)
	if w.Phase != "over" || !strings.Contains(w.Game.Fog, "0") || w.Game.Winner != 1 {
		t.Fatal("team spectator got the full world or incorrect end")
	}
	assertNoOpponentPrivate20(t, w)
	n.cmd(me, `{"op":"again"}`, 200)
	act := n.get(ally)
	if act.Phase != "lobby" || act.Disposition != "" || act.Game != nil {
		t.Fatal("spectator mode carried into new real lobby")
	}
}

func TestDelta20PersonalFieldsAndViewFence(t *testing.T) {
	base := snapshot{Code: "ABC789", Round: 4, ViewRev: 11, Phase: "game", You: 1,
		Game: &sim.State{Tick: 0, EndTick: 0, W: 1, H: 1, Fog: "2", Terrain: ".", Objective: "elimination",
			Deposits: []sim.Objective{{X: 1, Y: 2}}, Stations: []sim.Station{{X: 3, Y: 4}},
			Technologies: []sim.TechState{{ID: "test", State: "open", Progress: .25}},
			Scores:       []sim.Score{}, Events: []sim.Event{},
			Entities: []sim.Entity{{ID: 1, Owner: 1, Kind: "hq", Target: 2, Queue: []string{"worker"},
				Produces: []string{"worker"}, Orders: []sim.QueueOrder{{ID: 4, Kind: "worker", Progress: .1}},
				Rally: &sim.RallyPoint{X: 4, Y: 5}, NextOrders: []sim.PlannedOrder{{Op: "move", X: 5, Y: 6}}}}}}
	var scratch deltaScratch
	edits := []func(*sim.Entity){
		func(e *sim.Entity) { e.Produces = []string{"worker", "scout"} },
		func(e *sim.Entity) { e.Orders = []sim.QueueOrder{{ID: 8, Kind: "worker", Progress: .1}} },
		func(e *sim.Entity) { e.Rally = &sim.RallyPoint{X: 4, Y: 5, Target: 7} },
		func(e *sim.Entity) { e.NextOrders = nil },
		func(e *sim.Entity) { e.Cover = "near" },
		func(e *sim.Entity) { e.Patrol = &sim.PatrolRoute{AX: 1.5, AY: 2.5, BX: 3.5, BY: 4.5} },
	}
	for _, edit := range edits {
		cur := base
		st := *base.Game
		cur.Game = &st
		st.Entities = slices.Clone(st.Entities)
		edit(&st.Entities[0])
		d, ok := scratch.build(base, cur, 1)
		if !ok || d.ViewRev != base.ViewRev || len(d.Entities) != 1 {
			t.Fatal("entity-level private edit not captured in prior scope")
		}
	}
	next := base
	st := *base.Game
	next.Game = &st
	st.Stations = []sim.Station{{X: 3, Y: 4, Owner: 2}}
	st.Technologies = nil
	d, ok := scratch.build(base, next, 1)
	if !ok || d.clockOnly() || d.Technologies == nil || len(*d.Technologies) != 0 || d.Stations == nil {
		t.Fatal("same-tick station/tech changes were dropped or coalesced")
	}
	raw, _ := json.Marshal(d)
	var w wireDelta
	if err := json.Unmarshal(raw, &w); err != nil {
		t.Fatal(err)
	}
	rebuilt, err := w.apply(base, 1)
	actual, _ := json.Marshal(rebuilt)
	want, _ := json.Marshal(next)
	if err != nil || !bytes.Equal(actual, want) {
		t.Fatal("serialized delta reconstruction differs from exact full")
	}
	next.ViewRev++
	if _, ok := scratch.build(base, next, 1); ok {
		t.Fatal("delta across perspective change")
	}
	next.ViewRev = base.ViewRev
	next.Disposition = "watching"
	if _, ok := scratch.build(base, next, 1); ok {
		t.Fatal("delta across spectator permission change")
	}
}

func TestDisposition20FFAPublicHistoryAtOver(t *testing.T) {
	n, seats := lobby20(t, "ffa", "elimination")
	first, peer := seats[0].Token, seats[1].Token
	alive := n.get(peer)
	i := slices.IndexFunc(alive.Game.Entities, func(e sim.Entity) bool { return e.Owner == alive.You && e.Kind == "hq" })
	if i < 0 {
		t.Fatal("no producer for the earned ledger fixture")
	}
	// The scoreboard tests earned mining and production, not scout access.
	// Standard Marten HQ produces workers; scouts now require a ready Roddom.
	n.cmd(peer, fmt.Sprintf(`{"op":"train","kind":"worker","ids":[%d]}`, alive.Game.Entities[i].ID), 200)
	if got := n.get(peer); got.Game.Ore != alive.Game.Ore-sim.StandardRules().Rosters["forge"]["worker"].Cost || len(ownUnit(got, got.You, "hq").Orders) != 1 {
		t.Fatal("earned ledger fixture did not pay for its worker")
	}
	for range 160 {
		n.h.advance(time.Now())
	}
	if !slices.ContainsFunc(n.get(peer).Game.Scores, func(s sim.Score) bool {
		return s.ID == 2 && s.Made > 0 && s.Mined > 0
	}) {
		t.Fatal("fixture did not generate actual mining and production")
	}
	n.cmd(first, `{"op":"resign"}`, 200)
	dead := n.get(first)
	if dead.Phase != "game" || dead.Disposition != "defeated" {
		t.Fatal("own defeat ended the match")
	}
	n.choose20(first, dead.Round, "watch", 200)
	stream := n.readFeed(first, true, true, true)
	defer stream.close()
	var base receivedFrame
	w := stream.readDelta(&base)
	if !w.full || w.snap.Disposition != "watching" || w.snap.Game.Over {
		t.Fatal("bad live observer baseline")
	}
	assertPublicObserver20(t, w.snap)
	n.cmd(seats[2].Token, `{"op":"resign"}`, 200)
	n.cmd(seats[3].Token, `{"op":"resign"}`, 200)
	over := untilDisposition(stream, &base, func(s snapshot) bool { return s.Phase == "over" })
	regular := n.get(peer)
	if !over.full || over.seq != 1 || over.snap.ViewRev <= w.snap.ViewRev ||
		!over.snap.Game.Over || over.snap.Game.Winner != 2 || !regular.Game.Over ||
		!reflect.DeepEqual(over.snap.Game.Scores, regular.Game.Scores) {
		t.Fatal("finished match did not show the same public scoreboard to its FFA observer")
	}
	if !slices.ContainsFunc(over.snap.Game.Scores, func(s sim.Score) bool {
		return s.ID == 2 && s.Made > 0 && s.Mined > 0
	}) {
		t.Fatal("real public totals disappeared after over")
	}
	if len(over.snap.Game.Technologies)+len(over.snap.Game.Events) > 0 {
		t.Fatal("end made private technology or events public to the FFA observer")
	}
	assertNoOpponentPrivate20(t, over.snap)
}

func eliminationBots20(t *testing.T, humans, bots int) (netTest, []sessionReply) {
	t.Helper()
	n := newNetTest(t, false)
	seats := []sessionReply{n.enter("Первый", "")}
	if humans == 2 {
		seats = append(seats, n.enter("Второй", seats[0].Snapshot.Code))
	}
	host := seats[0].Token
	n.cmd(host, `{"op":"settings","map":"ring","mode":"ffa","objective":"elimination"}`, 200)
	for range bots {
		n.cmd(host, `{"op":"bot","kind":"add"}`, 200)
	}
	n.cmd(host, `{"op":"start"}`, 200)
	return n, seats
}

func TestDisposition20LastHumanLeaves(t *testing.T) {
	n, seats := eliminationBots20(t, 1, 3)
	host := seats[0].Token
	stream := n.readFeed(host, false, true, true)
	defer stream.close()
	var base receivedFrame
	start := stream.readDelta(&base)
	n.cmd(host, `{"op":"resign"}`, 200)
	if s := n.get(host); s.Phase != "game" || s.Disposition != "defeated" {
		t.Fatal("three live bots must not be a finished match at human defeat")
	}
	n.choose20(host, start.snap.Round, "watch", 200)
	n.choose20(host, start.snap.Round, "leave", 200)
	n.check(n.req("GET", "/api/resume", host, ""), 401, nil)
	n.h.mu.Lock()
	defer n.h.mu.Unlock()
	if len(n.h.rooms) != 0 || len(n.h.sessions) != 0 || n.h.feeds != 0 {
		t.Fatal("last human's explicit departure left a bot-only running room or lingering lease")
	}
}

func TestDisposition20OfflineHumanPreservedAndWakesMatch(t *testing.T) {
	n, seats := eliminationBots20(t, 2, 1)
	host, peer := seats[0].Token, seats[1].Token
	session := n.readFeed(host, false, true, true)
	defer session.close()
	var base receivedFrame
	initial := session.readDelta(&base).snap
	n.h.advance(time.Now().Add(warmPeriod + time.Millisecond)) // Peer did not open a feed.
	n.cmd(host, `{"op":"resign"}`, 200)
	n.choose20(host, initial.Round, "leave", 200)
	n.check(n.req("GET", "/api/resume", host, ""), 401, nil)
	idle := time.Now().Add(warmPeriod + time.Second)
	n.h.advance(idle)
	before := n.get(peer)
	if before.Phase != "game" || before.Game == nil || before.Game.Over ||
		before.You != seats[1].Snapshot.You || before.Round != initial.Round || before.Host != before.You ||
		slices.ContainsFunc(before.Players, func(p publicSeat) bool { return !p.Bot && p.Connected }) {
		t.Fatal("explicit departure removed the round or changed the offline survivor's seat")
	}
	n.h.advance(idle.Add(idleMatchGrace - time.Millisecond))
	nearly := n.get(peer)
	if nearly.Game.Tick != before.Game.Tick+1 {
		t.Fatal("the connection grace paused a short disconnect")
	}
	n.h.advance(idle.Add(idleMatchGrace))
	n.h.advance(idle.Add(24 * time.Hour))
	n.cmd(peer, `{"op":"resign"}`, 409) // HTTP is not the wake signal.
	still := n.get(peer)
	if !reflect.DeepEqual(still, nearly) {
		t.Fatal("no-timer offline room must freeze without new tick or result")
	}
	resumed := n.readFeed(peer, false, true, true)
	defer resumed.close()
	var resumedBase receivedFrame
	full := resumed.readDelta(&resumedBase)
	if !full.full || full.seq != 1 || full.snap.Game.Tick != nearly.Game.Tick ||
		full.snap.Round != initial.Round || full.snap.You != before.You || full.snap.ViewRev != before.ViewRev {
		t.Fatal("valid lease did not restore the last game tick with a full personal base")
	}
	n.h.advance(time.Now().Add(100 * time.Millisecond))
	if next := n.get(peer); next.Game.Tick != full.snap.Game.Tick+1 || next.Game.Over {
		t.Fatal("reconnected round did not step once on the next scheduled tick")
	}
}

func TestRallyClearWire20(t *testing.T) {
	n, seats := lobby20(t, "teams", "control")
	my := seats[0]
	findHQ := func() sim.Entity {
		t.Helper()
		for _, e := range n.get(my.Token).Game.Entities {
			if e.Owner == my.Snapshot.You && e.Kind == "hq" {
				return e
			}
		}
		t.Fatal("missing own HQ")
		return sim.Entity{}
	}
	hq := findHQ()
	rally := fmt.Sprintf(`{"op":"rally","ids":[%d],"x":%f,"y":%f}`, hq.ID, hq.X, hq.Y)
	n.cmd(my.Token, rally, 200)
	if findHQ().Rally == nil {
		t.Fatal("ordinary point was not accepted")
	}
	for _, suffix := range []string{`,"target":1`, `,"target":-1`, `,"x":0`, `,"y":0`} {
		n.cmd(my.Token, fmt.Sprintf(`{"op":"rally","kind":"clear","ids":[%d]%s}`, hq.ID, suffix), 400)
	}
	for _, suffix := range []string{"", `,"x":2`, `,"y":2`, `,"x":-1,"y":2`, `,"x":2,"y":2,"target":-1`} {
		n.cmd(my.Token, fmt.Sprintf(`{"op":"rally","ids":[%d]%s}`, hq.ID, suffix), 400)
	}
	if findHQ().Rally == nil {
		t.Fatal("rejected clear mutated rally")
	}
	clear := fmt.Sprintf(`{"op":"rally","kind":"clear","ids":[%d]}`, hq.ID)
	for range 2 {
		n.cmd(my.Token, clear, 200)
		if findHQ().Rally != nil {
			t.Fatal("clear without XY was not idempotent")
		}
	}
}

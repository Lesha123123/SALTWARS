package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"testing"
	"time"

	"contour/sim"
)

func bastionSeat(s snapshot) sim.Player {
	i := slices.IndexFunc(s.Players, func(p publicSeat) bool { return p.ID == s.You })
	if i < 0 {
		return sim.Player{}
	}
	return s.Players[i].Player
}
func bastionEntity(s snapshot, seat int, kind string) sim.Entity {
	if s.Game == nil {
		return sim.Entity{}
	}
	i := slices.IndexFunc(s.Game.Entities, func(e sim.Entity) bool { return e.Owner == seat && e.Kind == kind })
	if i < 0 {
		return sim.Entity{}
	}
	return s.Game.Entities[i]
}

func TestBastionExplicitFactionAndLegacyBotsHTTP(t *testing.T) {
	n := newNetTest(t, false)
	s := n.enter("Ведущий", "")
	if bastionSeat(s.Snapshot).Faction != "forge" {
		t.Fatal("default must stay forge")
	}
	for range 7 {
		n.cmd(s.Token, `{"op":"bot","kind":"add"}`, 200)
	}
	before := n.get(s.Token)
	for _, p := range before.Players[1:] {
		if p.Faction != "" {
			t.Fatal("bot pick exposed", p)
		}
	}
	n.h.mu.Lock()
	actual := n.h.sessions[s.Token].room.players()
	n.h.mu.Unlock()
	for i, p := range actual {
		if p.Faction != []string{"forge", "drift", "prism", "forge", "drift", "prism", "forge", "drift"}[i] || (i > 0) != p.Bot {
			t.Fatal("automatic fallback or tie-break changed", before.Players)
		}
	}
	n.cmd(s.Token, `{"op":"self","faction":"bastion"}`, 200)
	n.cmd(s.Token, `{"op":"start"}`, 200)
	in := n.get(s.Token)
	if len(in.Players) != 8 || in.Game == nil || bastionSeat(in).Faction != "bastion" || in.Config.Mode != "ffa" {
		t.Fatal("explicit selection changed the standard 8 seat game", in.Config)
	}
	if h := bastionEntity(in, in.You, "hq"); !slices.Equal(h.Produces, []string{"worker"}) {
		t.Fatal("wrong private production", h.Produces)
	}
	for _, p := range in.Players[1:] {
		if p.Faction == "bastion" {
			t.Fatal("not an explicit human choice", p)
		}
	}
}

func TestBastionCoverPersonalGzipDeltaAndReturn(t *testing.T) {
	n := newNetTest(t, false)
	h := n.enter("Бастион", "")
	seats := []sessionReply{h}
	for i := 1; i < 4; i++ {
		seats = append(seats, n.enter(fmt.Sprintf("Пилот%d", i), h.Snapshot.Code))
		if bastionSeat(seats[i].Snapshot).Faction != "forge" {
			t.Fatal("legacy default changed", i)
		}
	}
	n.cmd(h.Token, `{"op":"settings","map":"quarry","mode":"teams","objective":"control","minutes":10}`, 200)
	n.cmd(h.Token, `{"op":"self","faction":"bastion","team":1}`, 200)
	n.cmd(h.Token, `{"op":"start"}`, 200)
	start := n.get(h.Token)
	headquarters := bastionEntity(start, start.You, "hq")
	// The approved Standard tech tree requires a real paid Yard and a
	// completed Symbiosis research to unlock the pair in the Matka.
	trainPair := fmt.Sprintf(`{"op":"train","ids":[%d],"kind":"bastion_pair"}`, headquarters.ID)
	n.cmd(h.Token, trainPair, 409)
	if blocked := n.get(h.Token); blocked.Game.Ore != start.Game.Ore || !slices.Equal(bastionEntity(blocked, start.You, "hq").Produces, []string{"worker"}) {
		t.Fatal("locked pair changed the starting treasury or producer")
	}
	rules := sim.StandardRules()
	siteSpec := rules.Sites["bastion"]["yard"]
	var worker sim.Entity
	for _, e := range start.Game.Entities {
		if e.Owner == start.You && e.Kind == "worker" && (worker.ID == 0 || e.Cargo < worker.Cargo) {
			worker = e
		}
	}
	// Choose a visible free starting plot well away from the mineral lane.
	// No injected assets, currency, research or units; the real path and
	// footprint admission remain authoritative at the chosen site.
	var bx, by float64
	rowScore := -1.0
	for dy := -6; dy <= 6; dy++ {
		for dx := -6; dx <= 6; dx++ {
			x, y := math.Floor(headquarters.X)+.5+float64(dx), math.Floor(headquarters.Y)+.5+float64(dy)
			if math.Hypot(float64(dx), float64(dy)) > 6.5 {
				continue
			}
			clear := true
			for j := int(y) - 3; j <= int(y)+3; j++ {
				for i := int(x) - 3; i <= int(x)+3; i++ {
					if i < 1 || j < 1 || i >= start.Game.W-1 || j >= start.Game.H-1 || start.Game.Fog[i+j*start.Game.W] != '2' || start.Game.Terrain[i+j*start.Game.W] != '.' {
						clear = false
					}
				}
			}
			score := 100.0
			for _, e := range start.Game.Entities {
				d := math.Hypot(x-e.X, y-e.Y)
				if e.HP > 0 && d < siteSpec.Radius+.18+rules.Kinds[e.Kind].Radius+.4 {
					clear = false
				}
				if e.Kind == "ore" {
					score = min(score, d)
				}
			}
			if clear && score > rowScore {
				bx, by, rowScore = x, y, score
			}
		}
	}
	if worker.ID == 0 || rowScore < 0 {
		t.Fatal("no real construction worker or legal plot")
	}
	n.cmd(h.Token, fmt.Sprintf(`{"op":"build","ids":[%d],"kind":"yard","x":%g,"y":%g}`, worker.ID, bx, by), 200)
	if got := n.get(h.Token); got.Game.Ore != start.Game.Ore-siteSpec.Cost {
		t.Fatal("Yard reservation did not debit the real price")
	}
	advanceUntil := func(maxTicks int, why string, ready func(snapshot) bool) snapshot {
		t.Helper()
		for i := 0; i < maxTicks; i++ {
			if i%10 == 0 {
				if s := n.get(h.Token); ready(s) {
					return s
				}
			}
			n.h.advance(time.Now())
		}
		if s := n.get(h.Token); ready(s) {
			return s
		}
		t.Fatal("legal setup did not complete:", why)
		return snapshot{}
	}
	techID := "bastion_symbiosis"
	ti := slices.IndexFunc(rules.Technologies, func(q sim.Technology) bool { return q.ID == techID && q.Building == "yard" })
	if ti < 0 {
		t.Fatal("approved research missing from the rule source")
	}
	tech := rules.Technologies[ti]
	ready := advanceUntil(450, "paid Yard and earned research funds", func(s snapshot) bool {
		y := bastionEntity(s, start.You, "yard")
		return y.ID != 0 && y.Build == 1 && y.X == bx && y.Y == by && s.Game.Ore >= tech.Cost
	})
	yard := bastionEntity(ready, start.You, "yard")
	n.cmd(h.Token, fmt.Sprintf(`{"op":"tech","ids":[%d],"kind":%q}`, yard.ID, techID), 200)
	if got := n.get(h.Token); got.Game.Ore != ready.Game.Ore-tech.Cost || slices.Contains(bastionEntity(got, start.You, "hq").Produces, "bastion_pair") {
		t.Fatal("research debit missing or pair unlocked before completion")
	}
	for range tech.Seconds * sim.Hz {
		n.h.advance(time.Now())
	}
	if s := n.get(h.Token); !slices.ContainsFunc(s.Game.Technologies, func(q sim.TechState) bool { return q.ID == techID && q.State == "complete" }) || !slices.Contains(bastionEntity(s, start.You, "hq").Produces, "bastion_pair") {
		t.Fatal("completed Symbiosis did not permanently unlock the pair")
	}
	pair := rules.Rosters["bastion"]["bastion_pair"]
	funded := advanceUntil(900, "earned pair funds and one free larva", func(s snapshot) bool {
		return s.Game.Ore >= pair.Cost && bastionEntity(s, start.You, "hq").Larvae > 0
	})
	n.cmd(h.Token, trainPair, 200)
	if got := n.get(h.Token); got.Game.Ore != funded.Game.Ore-pair.Cost || got.Game.Pop != funded.Game.Pop+pair.Pop || bastionEntity(got, start.You, "hq").Larvae != bastionEntity(funded, start.You, "hq").Larvae-1 {
		t.Fatal("pair did not spend the real resources, supply and one larva")
	}
	for range int(pair.Seconds * sim.Hz) {
		n.h.advance(time.Now())
	}
	t.Logf("real paid setup: Yard %g,%g; %d reserve; Symbiosis %d/%ds; pair %d/%gs", bx, by, siteSpec.Cost, tech.Cost, tech.Seconds, pair.Cost, pair.Seconds)
	var feeds [4]streamReader
	var prev [4]receivedFrame
	for i, s := range seats {
		feeds[i] = fixedZipFeed(t, n, s.Token)
		defer feeds[i].close()
		if !feeds[i].readDelta(&prev[i]).full {
			t.Fatal("initial full missing")
		}
		for j := 0; j < i; j++ {
			requirePresenceNotification(t, n, seats[j].Token, feeds[j], &prev[j], s.Snapshot.You, i+1, false)
		}
	}
	guard := bastionEntity(prev[0].snap, start.You, "guard")
	shield := bastionEntity(prev[0].snap, start.You, "shield")
	if guard.ID == 0 || shield.ID == 0 || guard.Cover != "near" || shield.Cover != "near" || guard.CoverPool != 80 || shield.CoverPool != 80 || guard.CoverPoolMax != 80 || shield.CoverPoolMax != 80 || shield.HP != 260 {
		t.Fatal("paid pair does not start covered", guard, shield)
	}
	if ally := bastionEntity(prev[2].snap, start.You, "shield"); ally.ID != shield.ID || ally.Cover != "" || ally.CoverPoolMax != 0 || ally.CoverPool != 0 {
		t.Fatal("same team saw a relationship or the ally fixture is in fog", ally)
	}
	for _, i := range []int{1, 3} {
		if e := bastionEntity(prev[i].snap, start.You, "shield"); e.ID != 0 {
			t.Fatal("enemy got unseen model", e)
		}
	}
	fullGame := prev[0].snap.Game
	// Actual movement to the furthest visible free-looking square (the server
	// and path planner remain authoritative). A maintained own status should
	// need an upsert even when motion of the same IDs stays compressed.
	target := [2]float64{}
	var score float64
	for y := 2; y < fullGame.H-2; y++ {
		for x := 2; x < fullGame.W-2; x++ {
			i := x + y*fullGame.W
			if fullGame.Terrain[i] != '.' || fullGame.Fog[i] != '2' {
				continue
			}
			q := [2]float64{float64(x) + .5, float64(y) + .5}
			d := math.Hypot(guard.X-q[0], guard.Y-q[1])
			if d <= score || d > 6.2 {
				continue
			}
			open := true
			for _, e := range fullGame.Entities {
				if e.ID != shield.ID && math.Hypot(e.X-q[0], e.Y-q[1]) < .95 {
					open = false
					break
				}
			}
			if open {
				target, score = q, d
			}
		}
	}
	if score < 3.8 {
		t.Fatal("no separable visible ground")
	}
	n.cmd(h.Token, fmt.Sprintf(`{"op":"move","ids":[%d],"x":%.1f,"y":%.1f}`, shield.ID, target[0], target[1]), 200)
	split := false
	for i := 0; i < 46 && !split; i++ {
		n.h.advance(time.Now())
		n.h.advance(time.Now())
		for j, f := range feeds {
			full := n.get(seats[j].Token)
			if !newMapPrivateView(full) {
				t.Fatal("a hidden actor entered the personal view", i, j)
			}
			for _, e := range full.Game.Entities {
				if e.Owner != full.You && (e.Cover != "" || e.CoverPool != 0 || e.CoverPoolMax != 0) {
					t.Fatal("mixed audience got cover", e)
				}
			}
			if j == 1 || j == 3 {
				// Enemies don't need to receive a delta for something that
				// happened outside their fog. Their initial SSE and full
				// controls are sufficient and don't impose a new cadence.
				continue
			}
			d := f.readDelta(&prev[j])
			x, _ := json.Marshal(d.snap.Game)
			y, _ := json.Marshal(full.Game)
			if d.full || !bytes.Equal(x, y) {
				t.Fatal("personal compressed delta mismatch", i, j)
			}
		}

		split = bastionEntity(prev[0].snap, start.You, "shield").Cover == "apart"
	}
	if !split || bastionEntity(prev[0].snap, start.You, "guard").Cover != "apart" {
		t.Fatal("motion did not deliver both cover changes")
	}
	feeds[0].close()
	f := fixedZipFeed(t, n, h.Token)
	defer f.close()
	var fresh receivedFrame
	if got := f.readDelta(&fresh); !got.full || bastionSeat(got.snap).Faction != "bastion" ||
		bastionEntity(got.snap, start.You, "shield").Cover != "apart" || bastionEntity(got.snap, start.You, "shield").CoverPoolMax != 80 || bastionEntity(got.snap, start.You, "shield").CoverPool != 80 || got.snap.Round != start.Round {
		t.Fatal("reconnect missed same seat or real cover")
	}
	n.cmd(seats[1].Token, `{"op":"resign"}`, 200)
	n.cmd(seats[3].Token, `{"op":"resign"}`, 200)
	if over := n.get(h.Token); over.Phase != "over" || over.Game.Winner != 1 {
		t.Fatal("short test must end by team resignation")
	}
	n.cmd(h.Token, `{"op":"again"}`, 200)
	if lobby := n.get(h.Token); lobby.Phase != "lobby" || bastionSeat(lobby).Faction != "bastion" {
		t.Fatal("new round forgot explicit faction")
	}
	n.cmd(h.Token, `{"op":"start"}`, 200)
	if round := n.get(h.Token); round.Round != start.Round+1 || bastionSeat(round).Faction != "bastion" ||
		!slices.Equal(bastionEntity(round, round.You, "hq").Produces, []string{"worker"}) {
		t.Fatal("same lobby retry did not preserve faction")
	}
}

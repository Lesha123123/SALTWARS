package main

import (
	"contour/sim"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func colorOfSeat(s snapshot, id int) string {
	for _, p := range s.Players {
		if p.ID == id {
			return p.Color
		}
	}
	return ""
}
func validUniqueColors(t *testing.T, s snapshot, n int) {
	t.Helper()
	if len(s.Players) != n {
		t.Fatalf("expected %d seats, got %d", n, len(s.Players))
	}
	used := map[string]bool{}
	for _, p := range s.Players {
		if used[p.Color] || !sim.PlayerColorValid(p.Color) {
			t.Fatalf("duplicate/missing colour %+v", p)
		}
		used[p.Color] = true
	}
}
func TestRecoveryPlayerColorsPaletteAndLobby(t *testing.T) {
	n := newNetTest(t, false)
	var rules sim.Rules
	n.check(n.req("GET", "/api/rules", "", ""), 200, &rules)
	if len(rules.PlayerColors) != 10 {
		t.Fatal("not ten swatches")
	}
	used := map[string]bool{}
	for _, p := range rules.PlayerColors {
		if used[p.Hex] || !sim.PlayerColorValid(p.Hex) || p.Name == "" {
			t.Fatal("bad palette", p)
		}
		used[p.Hex] = true
	}
	h := n.enter("ColorHost", "")
	pick := func(s sessionReply, c string, code int) {
		n.cmd(s.Token, fmt.Sprintf(`{"op":"color","color":%q}`, c), code)
	}
	// The host can claim the next arriving seat's ordinary default.
	chosen := rules.PlayerColors[1].Hex
	pick(h, chosen, 200)
	b := n.enter("ColorGuest", h.Snapshot.Code)
	validUniqueColors(t, n.get(h.Token), 2)
	if colorOfSeat(n.get(h.Token), h.Snapshot.You) != chosen {
		t.Fatal("host lost selected colour")
	}
	pick(b, chosen, 409)
	pick(b, "#123456", 400)
	oldGuest := colorOfSeat(n.get(b.Token), b.Snapshot.You)
	// Even a forged target cannot paint somebody else or alter their seat.
	n.cmd(b.Token, fmt.Sprintf(`{"op":"color","color":%q,"target":%d}`, rules.PlayerColors[9].Hex, h.Snapshot.You), 400)
	if colorOfSeat(n.get(b.Token), b.Snapshot.You) != oldGuest {
		t.Fatal("rejected colour changed state")
	}
	pick(b, rules.PlayerColors[9].Hex, 200)
	n.cmd(h.Token, `{"op":"self","faction":"bastion"}`, 200)
	n.cmd(b.Token, `{"op":"self","faction":"bastion"}`, 200)
	if colorOfSeat(n.get(h.Token), h.Snapshot.You) != chosen || colorOfSeat(n.get(b.Token), b.Snapshot.You) != rules.PlayerColors[9].Hex {
		t.Fatal("race switch changed colour")
	}
	for i := 0; i < 6; i++ {
		n.cmd(h.Token, `{"op":"bot","kind":"add"}`, 200)
	}
	full := n.get(b.Token)
	validUniqueColors(t, full, 8)
	bot := full.Players[2]
	if !bot.Bot {
		t.Fatal("fixture expected bot")
	}
	pick(b, bot.Color, 409)
	n.cmd(h.Token, fmt.Sprintf(`{"op":"bot","kind":"remove","target":%d}`, bot.ID), 200)
	pick(b, bot.Color, 200)
	n.cmd(h.Token, `{"op":"bot","kind":"add"}`, 200)
	validUniqueColors(t, n.get(h.Token), 8)
	if colorOfSeat(n.get(h.Token), b.Snapshot.You) != bot.Color {
		t.Fatal("bot allocation stole colour")
	}
	for _, p := range n.get(h.Token).Players {
		if p.ID != h.Snapshot.You && p.Faction != "" {
			t.Fatal("exposed race in lobby")
		}
	}
	t.Log("10 swatches, 8 seats including six bots, occupied/unknown/foreign requests rejected, released color reused, races hidden and independent")
}

func TestRecoveryPlayerColorsTeamResumeReplay(t *testing.T) {
	n := replayNetTest(t, standardReplayLimits)
	a := n.enter("ColorTeamHost", "")
	b := n.enter("ColorTeamGuest", a.Snapshot.Code)
	c := n.enter("ColorTeamOther", a.Snapshot.Code)
	d := n.enter("ColorTeamFourth", a.Snapshot.Code)
	seats := []sessionReply{a, b, c, d}
	for _, s := range seats {
		n.cmd(s.Token, `{"op":"self","faction":"bastion"}`, 200)
	}
	n.cmd(a.Token, `{"op":"color","color":"#f5f5ee"}`, 200)
	n.cmd(c.Token, `{"op":"color","color":"#5276da"}`, 200)
	n.cmd(a.Token, `{"op":"settings","map":"dams","mode":"teams","objective":"elimination"}`, 200)
	before := n.get(a.Token)
	validUniqueColors(t, before, 4)
	colors := map[int]string{}
	for _, p := range before.Players {
		colors[p.ID] = p.Color
	}
	check := func(s snapshot) {
		t.Helper()
		validUniqueColors(t, s, 4)
		for _, p := range s.Players {
			if p.Color != colors[p.ID] {
				t.Fatalf("owner color changed: %+v", p)
			}
		}
	}
	n.cmd(a.Token, `{"op":"start"}`, 200)
	start := n.get(a.Token)
	if start.Game == nil || start.Game.W != 154 {
		t.Fatal("not real 2x2")
	}
	for _, s := range seats {
		v := n.get(s.Token)
		check(v)
		for _, entity := range v.Game.Entities {
			if entity.Owner > 0 && entity.Kind == "hq" && colorOfSeat(v, entity.Owner) == "" {
				t.Fatal("building lacks owner color")
			}
		}
	}
	// Reconnection to the seat returns the same saved colour. No browser claim.
	at := time.Now()
	f := n.readFeed(a.Token, false)
	check(f.find(func(s snapshot) bool { return s.Game != nil && s.Round == start.Round }))
	f.close()
	reconnected := n.readFeed(a.Token, true)
	check(reconnected.find(func(s snapshot) bool { return s.Game != nil && s.Round == start.Round }))
	defer reconnected.close()
	check(n.get(a.Token))
	n.cmd(a.Token, `{"op":"color","color":"#ff785e"}`, 409)
	check(n.get(a.Token))
	// Both enemy seats resign; drive a few samples then seal archive and change
	// the host's live lobby colour, which must not rewrite historic frames.
	driveReplay(n, &at, 4, nil)
	for _, p := range before.Players {
		if p.Team != before.Players[0].Team {
			for _, s := range seats {
				if s.Snapshot.You == p.ID {
					n.cmd(s.Token, `{"op":"resign"}`, 200)
				}
			}
		}
	}
	ended := n.get(a.Token)
	if ended.Game == nil || !ended.Game.Over {
		t.Fatal("not over")
	}
	m := waitReplay(n, a.Token, start.Round)
	n.cmd(a.Token, `{"op":"again"}`, 200)
	n.cmd(a.Token, `{"op":"color","color":"#59dfc6"}`, 200)
	if colorOfSeat(n.get(a.Token), a.Snapshot.You) == colors[a.Snapshot.You] {
		t.Fatal("did not change current lobby")
	}
	for _, frame := range replayWhole(n, a.Token, m) {
		check(frame)
	}
	t.Log("same-race 2x2: unique persistent colors across teams, personal HQ ownership, server stream detach/reattach, resume, game lock and sealed historical playback after lobby color change")
}

func TestRecoveryPlayerColorsLegacyDecode(t *testing.T) {
	var p sim.Player
	if err := json.Unmarshal([]byte(`{"id":2,"name":"old","faction":"forge","team":1,"bot":false}`), &p); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(p)
	if err != nil || p.Color != "" || strings.Contains(string(data), `"color"`) {
		t.Fatal("legacy snapshot changed", string(data), err)
	}
}

package main

import (
	"contour/sim"
	"testing"
)

func TestSecretFactionRound(t *testing.T) {
	n := newNetTest(t, false)
	h := n.enter("Первый", "")
	b := n.enter("Второй", h.Snapshot.Code)
	n.cmd(h.Token, `{"op":"self","faction":"random"}`, 200)
	n.cmd(b.Token, `{"op":"self","faction":"bastion"}`, 200)
	for _, s := range []sessionReply{h, b} {
		v := n.get(s.Token)
		for _, p := range v.Players {
			if p.ID != v.You && p.Faction != "" {
				t.Fatal("lobby leak", p)
			}
		}
	}
	n.cmd(h.Token, `{"op":"start"}`, 200)
	a := n.get(h.Token)
	enemy := n.get(b.Token)
	roll := bastionSeat(a).Faction
	if !hasOption(n.h.rules.Factions, roll) || bastionSeat(n.get(h.Token)).Faction != roll || bastionSeat(enemy).Faction != "bastion" {
		t.Fatal("invalid roll")
	}
	if a.Players[1].Faction != "" || enemy.Players[0].Faction != "" {
		t.Fatal("early reveal")
	}
	n.h.mu.Lock()
	defer n.h.mu.Unlock()
	p := n.h.sessions[h.Token]
	r := p.room
	view := func(kind string) string {
		s := snapshot{You: p.player.ID, Phase: "game", Players: r.players(), Game: &sim.State{Entities: []sim.Entity{{Kind: kind, Owner: 2}}}}
		r.privateRoster(&s, p)
		return s.Players[1].Faction
	}
	if view("relay") != "" || view("worker") != "bastion" || view("relay") != "bastion" {
		t.Fatal("scouting or memory")
	}
	if r.forPlayer(2, r.players()).Players[0].Faction != "" {
		t.Fatal("shared intelligence")
	}
	r.phase = "lobby"
	r.game = nil
	l := r.forPlayer(1, r.players())
	if bastionSeat(l).Faction != "random" || l.Players[1].Faction != "" {
		t.Fatal("lobby reset")
	}
}

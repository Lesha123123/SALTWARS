package main

import (
	"fmt"
	"testing"
	"time"
)

const fillArenaOrder = `{"op":"bot","kind":"fill-arena"}`

func TestArenaExplicitFillKeepsPeopleAndRestoresOldRules(t *testing.T) {
	retiredArenaLaunchTest(t)
	for humans := 1; humans <= 3; humans++ {
		t.Run(fmt.Sprint(humans), func(t *testing.T) {
			n := newNetTest(t, false)
			p := []sessionReply{n.enter("Хозяин", "")}
			for len(p) < humans {
				p = append(p, n.enter(fmt.Sprintf("Друг%d", len(p)), p[0].Snapshot.Code))
			}
			host := p[0].Token
			base := n.get(host)
			n.cmd(host, fillArenaOrder, 409)
			n.cmd(host, `{"op":"settings","map":"arena-teams","mode":"teams","objective":"skirmish"}`, 200)
			n.cmd(host, `{"op":"start"}`, 409)
			if humans > 1 {
				n.cmd(p[1].Token, fillArenaOrder, 403)
				// An actual feed removal makes this person's seat offline, not vacant.
				at := time.Now()
				f, err := n.h.watch(p[1].Token, at, false)
				if err != nil {
					t.Fatal(err)
				}
				n.h.unwatch(p[1].Token, f, at)
				if n.get(host).Players[1].Connected {
					t.Fatal("seat is still online")
				}
				n.cmd(host, fillArenaOrder, 409)
				q := n.get(host)
				if len(q.Players) != humans || q.Players[1].Bot {
					t.Fatal("partial fill or stolen human seat", q)
				}
				if _, err := n.h.watch(p[1].Token, at, false); err != nil {
					t.Fatal(err)
				}
			}
			n.cmd(host, fillArenaOrder, 200)
			n.cmd(host, fillArenaOrder, 409)
			q := n.get(host)
			var num [3]int
			bots := 0
			for i, x := range q.Players {
				num[x.Team]++
				if x.Bot {
					bots++
				}
				if i < humans && (x.ID != base.Players[i].ID || x.Name != base.Players[i].Name || x.Bot) {
					t.Fatal("person overwritten", x)
				}
			}
			if q.Phase != "lobby" || bots != 4-humans || num[1] != 2 || num[2] != 2 {
				t.Fatal("wrong fill", q)
			}
			n.cmd(host, `{"op":"bot","kind":"remove","target":4}`, 200)
			guest := n.enter("ВошёлДруг", base.Code)
			if len(guest.Snapshot.Players) != 4 || guest.Snapshot.Players[3].Bot {
				t.Fatal("freed spot not available to a person")
			}
			n.cmd(host, `{"op":"settings"}`, 200)
			restored := n.get(host)
			if len(restored.Players) != humans+1 || restored.Config != base.Config {
				t.Fatal("restore did not clear only arena bots", restored)
			}
			for i := 0; i < humans; i++ {
				if restored.Players[i].Player != base.Players[i].Player {
					t.Fatal("normal seat changed")
				}
			}
			n.cmd(host, `{"op":"bot","kind":"add"}`, 200)
			n.cmd(host, `{"op":"settings","map":"arena-teams","mode":"teams","objective":"skirmish"}`, 409)
			if len(n.get(host).Players) != humans+2 {
				t.Fatal("an ordinary bot got removed by trying to enter arena")
			}
		})
	}
}

func TestArenaFillStartsWithThreePeopleAndKeepsBotAcrossRound(t *testing.T) {
	retiredArenaLaunchTest(t)
	n := newNetTest(t, false)
	p := [3]sessionReply{n.enter("Хост", "")}
	for i := 1; i < 3; i++ {
		p[i] = n.enter(fmt.Sprintf("Пилот%d", i), p[0].Snapshot.Code)
	}
	n.cmd(p[0].Token, `{"op":"settings","map":"arena-teams","mode":"teams","objective":"skirmish"}`, 200)
	n.cmd(p[0].Token, fillArenaOrder, 200)
	n.cmd(p[0].Token, `{"op":"start"}`, 200)
	at := time.Now()
	for _, s := range p {
		if _, err := n.h.watch(s.Token, at, false); err != nil {
			t.Fatal(err)
		}
	}
	first := n.get(p[0].Token)
	teamLeave(n, p[1].Token, first.Round)
	after := n.get(p[2].Token)
	if len(after.Players) != 4 || after.Players[1].Connected || after.Players[1].Bot || !n.h.rooms[after.Code].game.IsOut(2) || after.Skirmish.Teams == nil || after.Skirmish.Teams[1][1] != 4 || after.Skirmish.Wins != [2]int{} {
		t.Fatal("losing a human changed an existing bot or awarded a free win", after)
	}
	for i := 0; i < 550 && n.get(p[0].Token).Phase == "game"; i++ {
		at = at.Add(100 * time.Millisecond)
		n.h.advance(at)
	}
	if q := n.get(p[0].Token); q.Phase != skirmishPickPhase {
		t.Fatal("first fight did not end", q.Skirmish)
	}
	at = at.Add(20 * time.Second)
	n.h.advance(at)
	second := n.get(p[2].Token)
	if second.Phase != "game" || second.Skirmish.Fight != 2 || len(second.Players) != 4 || second.Players[1].Connected || second.Players[1].Bot || !second.Players[3].Bot || second.Players[3].ID != 4 {
		t.Fatal("bots or people changed automatically during arena reset", second)
	}
	r := n.h.rooms[second.Code]
	if r.skirmish.rosters[3][0] != "scout" || r.skirmish.rosters[3][1] != "guard" || r.skirmish.rosters[3][2] != "heavy" {
		t.Fatal("bot did not keep its original roster", r.skirmish.rosters[3])
	}
}

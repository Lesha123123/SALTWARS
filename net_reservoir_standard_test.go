package main

import (
	"contour/sim"
	"fmt"
	"math"
	"reflect"
	"testing"
	"time"
)

func TestReservoir154NativePaidExpansions(t *testing.T) {
	n := newNetTest(t, false)
	a := n.enter("Marten", "")
	b := n.enter("Iris", a.Snapshot.Code)
	c := n.enter("Welts", a.Snapshot.Code)
	d := n.enter("Brood", a.Snapshot.Code)
	for i, p := range []sessionReply{a, b, c, d} {
		n.cmd(p.Token, fmt.Sprintf(`{"op":"self","faction":%q}`, []string{"forge", "prism", "drift", "bastion"}[i]), 200)
	}
	n.cmd(a.Token, `{"op":"settings","map":"reservoir","mode":"teams","objective":"elimination"}`, 200)
	n.cmd(a.Token, `{"op":"start"}`, 200)
	f := n.readFeed(a.Token, false, false, true)
	var baseline receivedFrame
	first := f.readDelta(&baseline).snap
	f.close()
	if first.Game.W != 154 || len(first.Game.BaseSites) != 16 || len(first.Game.Deposits) != 60 {
		t.Fatal("live geometry not published")
	}
	initial := []snapshot{n.get(a.Token), n.get(b.Token)}
	rules := sim.StandardRules()
	var goals [2]sim.Objective
	var stand [2]sim.Objective
	var workers [2]sim.Entity
	cost := [2]int{rules.Sites["forge"]["hq"].Cost, rules.Sites["prism"]["hq"].Cost}
	for i, s := range initial {
		h, goal, near := damsExpansion(s)
		goals[i], stand[i] = goal, near
		workers[i] = damsOwn(s, "worker", -1, 0, true)
		if h.ID == 0 || goal.X == 0 || workers[i].ID == 0 {
			t.Fatal("no authored paid site", i)
		}
	}
	players := []sessionReply{a, b}
	// Small targeted native scenario: earn the actual HQ price from the real
	// finite starting deposits, instead of giving either race debug currency.
	advanceUntil := func(limit int, scenario string, ok func() bool) {
		t.Helper()
		for tick := 0; tick < limit; tick++ {
			if tick%5 == 0 && ok() {
				return
			}
			n.h.advance(time.Now())
		}
		if !ok() {
			t.Fatal("native gate timed out", scenario)
		}
	}
	advanceUntil(600, "earn two HQs", func() bool { return n.get(a.Token).Game.Ore >= cost[0] && n.get(b.Token).Game.Ore >= cost[1] })
	for i, p := range players {
		n.cmd(p.Token, fmt.Sprintf(`{"op":"move","ids":[%d],"x":%f,"y":%f}`, workers[i].ID, stand[i].X, stand[i].Y), 200)
	}
	advanceUntil(250, "reach expansion approaches", func() bool {
		for i, p := range players {
			s := n.get(p.Token)
			near := false
			for _, e := range s.Game.Entities {
				if e.ID == workers[i].ID && math.Hypot(e.X-stand[i].X, e.Y-stand[i].Y) < .18 {
					near = true
				}
			}
			if !near {
				return false
			}
		}
		return true
	})
	for i, p := range players {
		before := n.get(p.Token)
		n.cmd(p.Token, fmt.Sprintf(`{"op":"build","kind":"hq","ids":[%d],"x":%f,"y":%f}`, workers[i].ID, goals[i].X, goals[i].Y), 200)
		if after := n.get(p.Token); after.Game.Ore != before.Game.Ore-cost[i] {
			t.Fatal("HQ not paid exact", i, before.Game.Ore, after.Game.Ore)
		}
	}
	advanceUntil(150, "both exact foundations", func() bool {
		for i, p := range players {
			q := damsOwn(n.get(p.Token), "hq", goals[i].X, goals[i].Y, false)
			if q.ID == 0 || q.Build >= 1 {
				return false
			}
		}
		return true
	})
	advanceUntil(650, "both paid HQs finish", func() bool {
		for i, p := range players {
			if damsOwn(n.get(p.Token), "hq", goals[i].X, goals[i].Y, true).ID == 0 {
				return false
			}
		}
		return true
	})
	newHQ := damsOwn(n.get(a.Token), "hq", goals[0].X, goals[0].Y, true)
	// The new Iris base automatically installs one local free Siphon. The
	// previous Siphon and neutral sites remain; no opponent hidden HQ leaked.
	var localSiphon, prismVein sim.Entity
	s := n.get(b.Token)
	for _, e := range s.Game.Entities {
		if e.Owner == s.You && e.Kind == "siphon" && math.Hypot(e.X-goals[1].X, e.Y-goals[1].Y) < 7 {
			localSiphon = e
		}
	}
	if localSiphon.ID == 0 || localSiphon.Build >= 1 {
		t.Fatal("Iris missing fresh local grant", localSiphon)
	}
	for _, e := range s.Game.Entities {
		if e.Kind == "ore" && math.Hypot(e.X-localSiphon.X, e.Y-localSiphon.Y) < .02 {
			prismVein = e
		}
	}
	if prismVein.ID == 0 {
		t.Fatal("Iris grant not on a local vein")
	}
	// Send the Marten builder to an actual adjacent vein. The delivery must
	// use the paid new HQ, not the old or an allied structure.
	var vein sim.Entity
	s = n.get(a.Token)
	delivered := 0
	for _, e := range s.Game.Entities {
		if e.Kind == "ore" && math.Hypot(e.X-goals[0].X, e.Y-goals[0].Y) < 7 && vein.ID == 0 {
			vein = e
		}
		if e.ID == workers[0].ID {
			delivered = e.Delivered
		}
	}
	if vein.ID == 0 {
		t.Fatal("new site no visible vein")
	}
	n.cmd(a.Token, fmt.Sprintf(`{"op":"mine","ids":[%d],"target":%d}`, workers[0].ID, vein.ID), 200)
	advanceUntil(270, "new HQ first delivery and new Siphon first extraction", func() bool {
		fa, pr := n.get(a.Token), n.get(b.Token)
		validDelivery, validExtraction := false, false
		for _, e := range fa.Game.Entities {
			if e.ID == workers[0].ID && e.Delivered > delivered && e.Receiver == newHQ.ID {
				validDelivery = true
			}
		}
		for _, e := range pr.Game.Entities {
			if e.ID == prismVein.ID && e.HP < prismVein.HP {
				validExtraction = true
			}
		}
		return validDelivery && validExtraction
	})
	for _, p := range []sessionReply{a, b, c, d} {
		s := n.get(p.Token)
		if !reflect.DeepEqual(s.Game.BaseSites, first.Game.BaseSites) || !reflect.DeepEqual(s.Game.Deposits, first.Game.Deposits) {
			t.Fatal("live occupation changed public descriptor")
		}
	}
	enemy := n.get(b.Token)
	for _, e := range enemy.Game.Entities {
		if e.ID == newHQ.ID {
			t.Fatal("neutral marker exposed enemy paid building")
		}
	}
	reopened := n.readFeed(a.Token, false, false, true)
	defer reopened.close()
	var base receivedFrame
	last := reopened.readDelta(&base).snap
	if last.Round != first.Round || !reflect.DeepEqual(last.Game.BaseSites, first.Game.BaseSites) || damsOwn(last, "hq", goals[0].X, goals[0].Y, true).ID != newHQ.ID {
		t.Fatal("native reconnect did not preserve new site")
	}
	t.Log("4-human real HTTP/SSE Reservoir154: natural salt earned, exact paid HQs built on 2 authored markers, new Marten HQ delivery, new local Iris Siphon and finite extraction, no enemy marker disclosure, native SSE reopen preserved round")
}

func TestReservoir154AdmissionHTTP(t *testing.T) {
	for _, mode := range []string{"teams", "ffa"} {
		for n := 2; n <= 8; n++ {
			t.Run(fmt.Sprintf("%s/%d", mode, n), func(t *testing.T) {
				test := newNetTest(t, false)
				host := test.enter("Ведущий", "")
				for i := 1; i < n; i++ {
					test.enter(fmt.Sprintf("Пилот%d", i), host.Snapshot.Code)
				}
				test.cmd(host.Token, fmt.Sprintf(`{"op":"settings","map":"reservoir","mode":%q,"objective":"control","minutes":10}`, mode), 200)
				before := test.get(host.Token)
				req := test.req("POST", "/api/cmd", host.Token, `{"op":"start"}`)
				if mode == "teams" && n%2 != 0 {
					var bad map[string]any
					test.check(req, 409, &bad)
					after := test.get(host.Token)
					if bad["error"] != "«Резервуар»: нужны две равные команды от 1×1 до 4×4." || before.Phase != after.Phase || before.Round != after.Round || before.Config != after.Config || after.Game != nil {
						t.Fatal("wrong denial or room changed", bad)
					}
					return
				}
				test.check(req, 200, nil)
				after := test.get(host.Token)
				if after.Phase != "game" || after.Game == nil || after.Config != before.Config || after.Round != before.Round+1 || after.Game.W != 154 || len(after.Game.BaseSites) != 16 || len(after.Game.Deposits) != 60 || len(after.Game.Stations) != 1 {
					t.Fatal("wrong admitted geometry", n, mode)
				}
			})
		}
	}
	t.Run("unequal-even", func(t *testing.T) {
		test := newNetTest(t, false)
		host := test.enter("Ведущий", "")
		a := test.enter("Союзник", host.Snapshot.Code)
		test.enter("Пилот3", host.Snapshot.Code)
		test.enter("Пилот4", host.Snapshot.Code)
		test.cmd(host.Token, `{"op":"settings","map":"reservoir","mode":"teams","objective":"elimination"}`, 200)
		test.cmd(a.Token, `{"op":"self","team":1,"faction":"forge"}`, 200)
		before := test.get(host.Token)
		var bad map[string]any
		test.check(test.req("POST", "/api/cmd", host.Token, `{"op":"start"}`), 409, &bad)
		after := test.get(host.Token)
		if bad["error"] != "«Резервуар»: нужны две равные команды от 1×1 до 4×4." || before.Phase != after.Phase || before.Round != after.Round || after.Game != nil {
			t.Fatal("unequal denial", bad)
		}
	})
	t.Run("public-rules-guide", func(t *testing.T) {
		test := newNetTest(t, false)
		var rules sim.Rules
		test.check(test.req("GET", "/api/rules", "", ""), 200, &rules)
		var desc sim.Option
		for _, m := range rules.Maps {
			if m.ID == "reservoir" {
				desc = m
			}
		}
		want := []sim.MapFormat{{Mode: "teams", Players: []int{2, 4, 6, 8}}, {Mode: "ffa", Players: []int{2, 3, 4, 5, 6, 7, 8}}}
		if desc.Size != 154 || !reflect.DeepEqual(desc.Formats, want) {
			t.Fatal("server Rules disagreement", desc)
		}
		var guide sim.EncyclopediaDocument
		test.check(test.req("GET", "/api/encyclopedia", "", ""), 200, &guide)
		found := false
		for _, m := range guide.Maps {
			if m.ID == "reservoir" {
				found = true
				if m.Stats["size"] != float64(154) || m.Stats["pointCount"] != float64(1) || !reflect.DeepEqual(m.Formats, want) {
					t.Fatal("server guide disagreement", m)
				}
			}
		}
		if !found {
			t.Fatal("guide omitted reservoir")
		}
	})
}

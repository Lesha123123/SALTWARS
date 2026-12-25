package main

import (
	"contour/sim"
	"fmt"
	"math"
	"reflect"
	"testing"
	"time"
)

func ringOwn(s snapshot, kind string, x, y float64, ready bool) sim.Entity {
	for _, e := range s.Game.Entities {
		if e.Kind == kind && e.Owner == s.You && (!ready || e.Build >= 1) && (x < 0 || math.Hypot(e.X-x, e.Y-y) < .01) {
			return e
		}
	}
	return sim.Entity{}
}
func ringExpansion(s snapshot) (sim.Entity, sim.Objective, sim.Objective) {
	h := ringOwn(s, "hq", -1, 0, true)
	for i := 0; i < 8; i++ {
		p := s.Game.BaseSites[i]
		if math.Hypot(p.X-h.X, p.Y-h.Y) < .01 {
			exp := s.Game.BaseSites[i+8]
			d := math.Hypot(h.X-exp.X, h.Y-exp.Y)
			return h, exp, sim.Objective{X: exp.X + (h.X-exp.X)*2.5/d, Y: exp.Y + (h.Y-exp.Y)*2.5/d}
		}
	}
	return h, sim.Objective{}, sim.Objective{}
}

func TestRing154NativePaidExpansions(t *testing.T) {
	n := newNetTest(t, false)
	a := n.enter("Marten", "")
	b := n.enter("Iris", a.Snapshot.Code)
	c := n.enter("Welts", a.Snapshot.Code)
	d := n.enter("Brood", a.Snapshot.Code)
	for i, p := range []sessionReply{a, b, c, d} {
		n.cmd(p.Token, fmt.Sprintf(`{"op":"self","faction":%q}`, []string{"forge", "prism", "drift", "bastion"}[i]), 200)
	}
	n.cmd(a.Token, `{"op":"settings","map":"ring","mode":"teams","objective":"elimination"}`, 200)
	n.cmd(a.Token, `{"op":"start"}`, 200)
	f := n.readFeed(a.Token, false, false, true)
	var baseline receivedFrame
	first := f.readDelta(&baseline).snap
	f.close()
	if first.Game.W != 154 || len(first.Game.BaseSites) != 16 || len(first.Game.Deposits) != 60 || len(first.Game.Stations) != 3 || first.Game.EndTick != 0 || first.Game.Goal != 0 {
		t.Fatal("live geometry not published")
	}
	initial := []snapshot{n.get(a.Token), n.get(b.Token)}
	rules := sim.StandardRules()
	var goals [2]sim.Objective
	var stand [2]sim.Objective
	var workers [2]sim.Entity
	cost := [2]int{rules.Sites["forge"]["hq"].Cost, rules.Sites["prism"]["hq"].Cost}
	for i, s := range initial {
		h, goal, near := ringExpansion(s)
		goals[i], stand[i] = goal, near
		workers[i] = ringOwn(s, "worker", -1, 0, true)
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
			q := ringOwn(n.get(p.Token), "hq", goals[i].X, goals[i].Y, false)
			if q.ID == 0 || q.Build >= 1 {
				return false
			}
		}
		return true
	})
	advanceUntil(650, "both paid HQs finish", func() bool {
		for i, p := range players {
			if ringOwn(n.get(p.Token), "hq", goals[i].X, goals[i].Y, true).ID == 0 {
				return false
			}
		}
		return true
	})
	newHQ := ringOwn(n.get(a.Token), "hq", goals[0].X, goals[0].Y, true)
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
	if last.Round != first.Round || !reflect.DeepEqual(last.Game.BaseSites, first.Game.BaseSites) || ringOwn(last, "hq", goals[0].X, goals[0].Y, true).ID != newHQ.ID {
		t.Fatal("native reconnect did not preserve new site")
	}
	t.Log("4-human real HTTP/SSE Ring154: natural salt earned, exact paid HQs built on 2 authored markers, new Marten HQ delivery, new local Iris Siphon and finite extraction, no enemy marker disclosure, native SSE reopen preserved round")
}

func TestRing154UnequalTeamsAndCatalogHTTP(t *testing.T) {
	n := newNetTest(t, false)
	h := n.enter("Ведущий", "")
	seats := []sessionReply{h}
	for i := 1; i < 4; i++ {
		seats = append(seats, n.enter(fmt.Sprintf("Пилот%d", i), h.Snapshot.Code))
	}
	n.cmd(h.Token, `{"op":"settings","map":"ring","mode":"teams","objective":"control","minutes":10}`, 200)
	n.cmd(seats[1].Token, `{"op":"self","faction":"forge","team":1}`, 200)
	before := n.get(h.Token)
	var err map[string]any
	n.check(n.req("POST", "/api/cmd", h.Token, `{"op":"start"}`), 409, &err)
	after := n.get(h.Token)
	if err["error"] != "«Перевал»: нужны две равные команды от 1×1 до 4×4." || after.Phase != before.Phase || after.Round != before.Round || after.Config != before.Config || after.Game != nil || !reflect.DeepEqual(after.Players, before.Players) {
		t.Fatal("unequal refusal mutated room", err)
	}
	var rules sim.Rules
	n.check(n.req("GET", "/api/rules", "", ""), 200, &rules)
	var doc sim.EncyclopediaDocument
	n.check(n.req("GET", "/api/encyclopedia", "", ""), 200, &doc)
	formats := []sim.MapFormat{{Mode: "teams", Players: []int{2, 4, 6, 8}}, {Mode: "ffa", Players: []int{2, 3, 4, 5, 6, 7, 8}}}
	var ruleOK, guideOK bool
	for _, m := range rules.Maps {
		if m.ID == "ring" {
			ruleOK = m.Size == 154 && reflect.DeepEqual(m.Formats, formats)
		}
	}
	for _, m := range doc.Maps {
		if m.ID == "ring" {
			guideOK = m.Stats["size"] == float64(154) && m.Stats["pointCount"] == float64(3) && reflect.DeepEqual(m.Formats, formats)
		}
	}
	if !ruleOK || !guideOK {
		t.Fatal("HTTP map rules/guide discrepancy", ruleOK, guideOK)
	}
	t.Log("unequal actual 3:1 room refused without mutation; Rules and Encyclopedia fixed size/formats identical")
}

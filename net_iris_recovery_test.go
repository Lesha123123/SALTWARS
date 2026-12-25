package main

import (
	"contour/sim"
	"fmt"
	"math"
	"slices"
	"testing"
	"time"
)

func TestIrisPublicHTTPAndSSE(t *testing.T) {
	n := newNetTest(t, false)
	a := n.enter("IrisHost", "")
	b := n.enter("ForgeGuest", a.Snapshot.Code)
	n.cmd(a.Token, `{"op":"self","faction":"prism"}`, 200)
	n.cmd(b.Token, `{"op":"self","faction":"forge"}`, 200)
	n.cmd(a.Token, `{"op":"settings","map":"dams","mode":"teams","objective":"elimination"}`, 200)
	n.cmd(a.Token, `{"op":"start"}`, 200)
	var r sim.Rules
	n.check(n.req("GET", "/api/rules", "", ""), 200, &r)
	if s := r.Sites["prism"]["siphon"]; s.Cost != 100 || s.Seconds != 14 || s.Sight != 0 || s.HP != 155 || s.Shield != 155 {
		t.Fatal("rules differ", s)
	}
	var doc sim.EncyclopediaDocument
	n.check(n.req("GET", "/api/encyclopedia", "", ""), 200, &doc)
	found := false
	for _, e := range doc.Entries {
		if e.ID == "prism:siphon" {
			found = true
			if !slices.Equal(e.Producers, []string{"prism:hq"}) {
				t.Fatal(e.Producers)
			}
			for k, w := range map[string]float64{"cost": 100, "time": 14, "hp": 155, "shield": 155, "mining": 3.4, "richMining": 2.5, "extractBatch": 18, "sourceRange": 15, "buildingShieldRecovery": 7, "foundationHP": 31, "foundationShield": 31} {
				if got := e.Stats[k]; got != w {
					t.Fatalf("%s=%v != %g", k, got, w)
				}
			}
		}
	}
	if !found {
		t.Fatal("catalog not exported")
	}
	f := n.readFeed(a.Token, false)
	start := f.find(func(s snapshot) bool { return s.Phase == "game" })
	f.close()
	find := func(s snapshot, id int) sim.Entity {
		for _, e := range s.Game.Entities {
			if e.ID == id {
				return e
			}
		}
		return sim.Entity{}
	}
	var source, hq, worker, vein, occupied sim.Entity
	for _, e := range start.Game.Entities {
		if e.Owner != start.You {
			continue
		}
		switch e.Kind {
		case "siphon":
			if source.ID != 0 {
				t.Fatal("two free siphons")
			}
			source = e
		case "hq":
			hq = e
		case "worker":
			worker = e
		}
	}
	for _, e := range start.Game.Entities {
		if e.Kind == "ore" {
			if math.Hypot(e.X-source.X, e.Y-source.Y) < .01 {
				occupied = e
			} else if vein.ID == 0 && math.Hypot(e.X-hq.X, e.Y-hq.Y) < 6 {
				vein = e
			}
		}
	}
	if source.ID == 0 || hq.ID == 0 || worker.ID == 0 || vein.ID == 0 || occupied.ID == 0 || source.Build != 1 || worker.Action == "mine" || start.Game.Ore != 180 {
		t.Fatal("bad starting roster")
	}
	if !slices.Contains(hq.Produces, "siphon") || find(n.get(b.Token), source.ID).ID != 0 {
		t.Fatal("hidden under enemy fog or missing own HUD")
	}
	n.cmd(a.Token, fmt.Sprintf(`{"op":"mine","ids":[%d],"target":%d,"append":true}`, worker.ID, vein.ID), 409)
	cmd := fmt.Sprintf(`{"op":"train","kind":"siphon","ids":[%d],"target":%d}`, hq.ID, vein.ID)
	n.cmd(a.Token, cmd, 200)
	n.cmd(a.Token, cmd, 409)
	second := n.get(a.Token)
	var paid sim.Entity
	for _, e := range second.Game.Entities {
		if e.Owner == second.You && e.Kind == "siphon" && e.ID != source.ID {
			paid = e
		}
	}
	if paid.ID == 0 || paid.Build != 0 || paid.HP != 31 || paid.Shield != 31 || second.Game.Ore != 80 || start.Game.Pop != second.Game.Pop {
		t.Fatal("paid foundation or supply", paid, second.Game)
	}
	reopened := n.readFeed(a.Token, false)
	defer reopened.close()
	again := reopened.find(func(s snapshot) bool { return s.Phase == "game" })
	if again.Round != start.Round || again.Game.Ore != 80 || find(again, paid.ID).ID == 0 || find(n.get(b.Token), paid.ID).ID != 0 {
		t.Fatal("private SSE reconnect")
	}
	for range 140 {
		n.h.advance(time.Now())
	}
	at := n.get(a.Token)
	final := find(at, paid.ID)
	if final.Build != 1 || final.HP != 155 || at.Game.Ore != 152 || find(at, vein.ID).HP != vein.HP || find(at, occupied.ID).HP != occupied.HP-72 {
		t.Fatal("income during construction", final, at.Game.Ore)
	}
	for range 34 {
		n.h.advance(time.Now())
	}
	at = n.get(a.Token)
	if at.Game.Ore != 188 || find(at, vein.ID).HP != vein.HP-18 || find(at, occupied.ID).HP != occupied.HP-90 {
		t.Fatal("both ready incomes", at.Game.Ore)
	}
	t.Log("2 human Dams; Rules/catalog agree; own free+paid only; hostile fog clean; real public HUD command, duplicate reject, reconnect kept same ID and salt; 180→80→152→188, both real veins debited; population unchanged")
}

package main

import (
	"contour/sim"
	"fmt"
	"math"
	"slices"
	"testing"
	"time"
)

func TestRecoveryBroodPublicHTTPAndSSE(t *testing.T) {
	n := newNetTest(t, false)
	a := n.enter("OstovHost", "")
	b := n.enter("ForgeGuest", a.Snapshot.Code)
	n.cmd(a.Token, `{"op":"self","faction":"bastion"}`, 200)
	n.cmd(b.Token, `{"op":"self","faction":"forge"}`, 200)
	n.cmd(a.Token, `{"op":"settings","map":"dams","mode":"teams","objective":"elimination"}`, 200)
	n.cmd(a.Token, `{"op":"start"}`, 200)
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
	var h sim.Entity
	for _, e := range start.Game.Entities {
		if e.Owner == start.You && e.Kind == "hq" {
			h = e
		}
	}
	if h.ID == 0 || h.Larvae != 2 || h.LarvaCapacity != 3 || !slices.Equal(h.Produces, []string{"worker"}) {
		t.Fatal(h)
	}
	var larvae []int
	for _, e := range start.Game.Entities {
		if e.Owner == start.You && e.Kind == "bastion_larva" {
			larvae = append(larvae, e.ID)
		}
	}
	if len(larvae) != 2 {
		t.Fatal("missing real selectable bodies", larvae)
	}
	cmd := fmt.Sprintf(`{"op":"train","kind":"worker","ids":[%d]}`, h.ID)
	n.cmd(a.Token, fmt.Sprintf(`{"op":"train","kind":"worker","ids":[%d,%d],"count":3}`, h.ID, larvae[0]), 409)
	n.cmd(a.Token, fmt.Sprintf(`{"op":"train","kind":"worker","ids":[%d]}`, larvae[0]), 200)
	n.cmd(a.Token, cmd, 200)
	n.cmd(a.Token, cmd, 409)
	for range 1 {
		n.h.advance(time.Now())
	}
	s := n.get(a.Token)
	own := find(s, h.ID)
	if s.Game.Ore != 80 || own.Larvae != 0 || len(own.Orders) != 2 || own.Orders[0].Progress != .01 || own.Orders[1].Progress != .01 || s.Game.Pop != start.Game.Pop+2 {
		t.Fatal("concurrent", s.Game.Ore, own)
	}
	first, second := find(s, larvae[0]), find(s, larvae[1])
	if first.Kind != "bastion_cocoon" || second.Kind != "bastion_cocoon" || first.BroodOrderID != own.Orders[0].ID || second.BroodOrderID != own.Orders[1].ID || first.BroodKind != "worker" || first.Progress != .01 {
		t.Fatal("same physical identities/owner projects", first, second)
	}
	n.cmd(a.Token, fmt.Sprintf(`{"op":"cancel","ids":[%d],"target":%d}`, first.ID, first.BroodOrderID), 200)
	f = n.readFeed(a.Token, false)
	defer f.close()
	again := f.find(func(s snapshot) bool { return s.Phase == "game" })
	got := find(again, h.ID)
	if again.Round != start.Round || again.Game.Ore != 130 || got.Larvae != 0 || len(got.Orders) != 1 || got.Orders[0].ID != own.Orders[1].ID || find(again, second.ID).BroodOrderID != second.BroodOrderID || find(again, first.ID).ID != 0 || find(n.get(b.Token), h.ID).ID != 0 || find(n.get(b.Token), second.ID).ID != 0 {
		t.Fatal("native SSE resume/refund/privacy", got)
	}
	for range 109 {
		n.h.advance(time.Now())
	}
	after := find(n.get(a.Token), h.ID)
	if after.Larvae != 1 || len(after.Orders) != 0 {
		t.Fatal("birth and release", after)
	}
	t.Log("Real 2-human Dams commands, two actual selectable starting bodies; direct+Matka paid180→80→130, deduplicated mixed-series reject, same stable cocoon IDs/1% progress, direct full50 cancel, retained physical project native SSE identity; no hidden hostile ID, birth +1 at110 ticks")
}

func TestRecoveryMorphB1PublicHTTPAndSSE(t *testing.T) {
	n := newNetTest(t, false)
	a := n.enter("EvoOstov", "")
	b := n.enter("EvoForge", a.Snapshot.Code)
	n.cmd(a.Token, `{"op":"self","faction":"bastion"}`, 200)
	n.cmd(b.Token, `{"op":"self","faction":"forge"}`, 200)
	n.cmd(a.Token, `{"op":"settings","map":"dams","mode":"teams","objective":"elimination"}`, 200)
	n.cmd(a.Token, `{"op":"start"}`, 200)
	start := n.get(a.Token)
	rules := sim.StandardRules()
	find := func(s snapshot, id int) sim.Entity {
		for _, e := range s.Game.Entities {
			if e.ID == id {
				return e
			}
		}
		return sim.Entity{}
	}
	var home sim.Entity
	for _, e := range start.Game.Entities {
		if e.Owner == start.You && e.Kind == "hq" {
			home = e
		}
	}
	if home.ID == 0 {
		t.Fatal("missing real HQ")
	}
	build := func(kind string) sim.Entity {
		s := n.get(a.Token)
		spec := rules.Sites["bastion"][kind]
		var worker sim.Entity
		for _, e := range s.Game.Entities {
			if e.Owner == s.You && e.Kind == "worker" && (worker.ID == 0 || e.Cargo < worker.Cargo) {
				worker = e
			}
		}
		if worker.ID == 0 {
			t.Fatal("no living actual worker")
		}
		var x, y float64
		fits := func(x, y float64) bool {
			for j := int(y) - 3; j <= int(y)+3; j++ {
				for i := int(x) - 3; i <= int(x)+3; i++ {
					if i < 1 || j < 1 || i >= s.Game.W-1 || j >= s.Game.H-1 || s.Game.Fog[i+j*s.Game.W] != '2' || s.Game.Terrain[i+j*s.Game.W] != '.' {
						return false
					}
				}
			}
			for _, e := range s.Game.Entities {
				if e.HP > 0 && math.Hypot(x-e.X, y-e.Y) < spec.Radius+.18+rules.Kinds[e.Kind].Radius+.4 {
					return false
				}
			}
			return true
		}
		for dy := -6; dy <= 6 && x == 0; dy++ {
			for dx := -6; dx <= 6; dx++ {
				xx, yy := math.Floor(home.X)+.5+float64(dx), math.Floor(home.Y)+.5+float64(dy)
				if fits(xx, yy) {
					x, y = xx, yy
					break
				}
			}
		}
		if x == 0 {
			t.Fatal("no legal build site", kind)
		}
		n.cmd(a.Token, fmt.Sprintf(`{"op":"build","kind":%q,"ids":[%d],"x":%g,"y":%g}`, kind, worker.ID, x, y), 200)
		if n.get(a.Token).Game.Ore != s.Game.Ore-spec.Cost {
			t.Fatal("paid upfront")
		}
		for i := 0; i < 450; i++ {
			n.h.advance(time.Now())
			if i%10 == 9 {
				for _, e := range n.get(a.Token).Game.Entities {
					if e.Owner == s.You && e.Kind == kind && e.X == x && e.Y == y && e.Build >= 1 {
						return e
					}
				}
			}
		}
		t.Fatal("real paid build did not complete", kind)
		return sim.Entity{}
	}
	_ = build("lab")
	depot := build("depot")
	afford := func() {
		for i := 0; i < 900; i++ {
			if i%10 == 0 && n.get(a.Token).Game.Ore >= 100 {
				return
			}
			n.h.advance(time.Now())
		}
		t.Fatal("insufficient salt from real surviving worker")
	}
	afford()
	cmd := fmt.Sprintf(`{"op":"special","kind":"carrier","ids":[%d]}`, depot.ID)
	before := n.get(a.Token).Game.Ore
	n.cmd(a.Token, cmd, 200)
	if n.get(a.Token).Game.Ore != before-100 || find(n.get(a.Token), depot.ID).Morph != 18 || find(n.get(a.Token), depot.ID).MorphTotal != 18 {
		t.Fatal("full actual price/duration")
	}
	for range 20 {
		n.h.advance(time.Now())
	}
	before = n.get(a.Token).Game.Ore
	oldMorph := find(n.get(a.Token), depot.ID).MorphOrderID
	if oldMorph <= 0 {
		t.Fatal("missing private morph generation")
	}
	cancel := fmt.Sprintf(`{"op":"cancel","kind":"morph","ids":[%d],"target":%d}`, depot.ID, oldMorph)
	n.cmd(a.Token, cancel, 200)
	n.cmd(a.Token, cancel, 409)
	snap := n.get(a.Token)
	if snap.Game.Ore != before+70 || find(snap, depot.ID).Kind != "depot" || find(snap, depot.ID).Mod != "" {
		t.Fatal("native cancel")
	}
	afford()
	cap0 := n.get(a.Token).Game.Cap
	n.cmd(a.Token, cmd, 200)
	n.cmd(a.Token, cancel, 409)
	for range 179 {
		n.h.advance(time.Now())
	}
	if e := find(n.get(a.Token), depot.ID); e.Kind != "depot" || e.Morph != 1 {
		t.Fatal("early hatch", e)
	}
	n.h.advance(time.Now())
	f := n.readFeed(a.Token, false)
	defer f.close()
	again := f.find(func(s snapshot) bool { return s.Phase == "game" })
	carrier := find(again, depot.ID)
	if carrier.Kind != "bastion_carrier" || carrier.MaxHP != 310 || again.Game.Cap != cap0 || again.Round != start.Round || find(n.get(b.Token), depot.ID).ID != 0 {
		t.Fatal("stable ID, supply, native SSE resume or hostile leak", carrier)
	}
	goX := carrier.X + 2.4
	if carrier.X > float64(again.Game.W)/2 {
		goX = carrier.X - 2.4
	}
	n.cmd(a.Token, fmt.Sprintf(`{"op":"move","ids":[%d],"x":%g,"y":%g}`, carrier.ID, goX, carrier.Y), 200)
	for range 40 {
		n.h.advance(time.Now())
	}
	moved := find(n.get(a.Token), depot.ID)
	if math.Abs(moved.X-goX) > .021 {
		t.Fatal("real flight movement", carrier, moved, goX)
	}
	t.Log("Real 2-human Dams: two prior paid build plans, actual workers and mined salary, 100/18 morph +70 cancel, stable carrier ID at180 ticks, cap8 preserved, native SSE reconnect, legal public movement .6m/s and no hostile fog leak")
}

func TestRecoverySlimeB2PublicTumorHTTPAndSSE(t *testing.T) {
	n := newNetTest(t, false)
	a := n.enter("TumorHost", "")
	b := n.enter("TumorGuest", a.Snapshot.Code)
	n.cmd(a.Token, `{"op":"self","faction":"bastion"}`, 200)
	n.cmd(b.Token, `{"op":"self","faction":"forge"}`, 200)
	n.cmd(a.Token, `{"op":"settings","map":"dams","mode":"teams","objective":"elimination"}`, 200)
	n.cmd(a.Token, `{"op":"start"}`, 200)
	start := n.get(a.Token)
	rules := sim.StandardRules()
	var home sim.Entity
	for _, e := range start.Game.Entities {
		if e.Owner == start.You && e.Kind == "hq" {
			home = e
		}
	}
	if home.ID == 0 {
		t.Fatal("no real HQ")
	}
	build := func(kind string) sim.Entity {
		s := n.get(a.Token)
		spec := rules.Sites["bastion"][kind]
		var worker sim.Entity
		for _, e := range s.Game.Entities {
			if e.Owner == s.You && e.Kind == "worker" && (worker.ID == 0 || e.Cargo < worker.Cargo) {
				worker = e
			}
		}
		if worker.ID == 0 {
			t.Fatal("no worker")
		}
		var x, y float64
		fits := func(x, y float64) bool {
			for j := int(y) - 3; j <= int(y)+3; j++ {
				for i := int(x) - 3; i <= int(x)+3; i++ {
					if i < 1 || j < 1 || i >= s.Game.W-1 || j >= s.Game.H-1 || s.Game.Fog[i+j*s.Game.W] != '2' || s.Game.Terrain[i+j*s.Game.W] != '.' {
						return false
					}
				}
			}
			for _, e := range s.Game.Entities {
				if e.HP > 0 && math.Hypot(x-e.X, y-e.Y) < spec.Radius+.18+rules.Kinds[e.Kind].Radius+.4 {
					return false
				}
			}
			return true
		}
		for dy := -6; dy <= 6 && x == 0; dy++ {
			for dx := -6; dx <= 6; dx++ {
				xx, yy := math.Floor(home.X)+.5+float64(dx), math.Floor(home.Y)+.5+float64(dy)
				if fits(xx, yy) {
					x, y = xx, yy
					break
				}
			}
		}
		if x == 0 {
			t.Fatal("no legal build site", kind)
		}
		n.cmd(a.Token, fmt.Sprintf(`{"op":"build","kind":%q,"ids":[%d],"x":%g,"y":%g}`, kind, worker.ID, x, y), 200)
		if n.get(a.Token).Game.Ore != s.Game.Ore-spec.Cost {
			t.Fatal("real paid build")
		}
		for i := 0; i < 450; i++ {
			n.h.advance(time.Now())
			if i%10 == 9 {
				for _, e := range n.get(a.Token).Game.Entities {
					if e.Owner == s.You && e.Kind == kind && e.X == x && e.Y == y && e.Build >= 1 {
						return e
					}
				}
			}
		}
		t.Fatal("real build didn't finish", kind)
		return sim.Entity{}
	}
	_ = build("lab")
	node := build("node")
	for i := 0; n.get(a.Token).Game.Ore < 100; i++ {
		if i >= 90 {
			t.Fatal("real income insufficient")
		}
		for range 10 {
			n.h.advance(time.Now())
		}
	}
	before := n.get(a.Token).Game.Ore
	n.cmd(a.Token, fmt.Sprintf(`{"op":"special","kind":"tumors","ids":[%d]}`, node.ID), 200)
	if n.get(a.Token).Game.Ore != before-100 {
		t.Fatal("real morph debit")
	}
	count := func(s snapshot) []sim.Entity {
		var out []sim.Entity
		for _, e := range s.Game.Entities {
			if e.Owner == s.You && e.Kind == "bastion_tumor" {
				out = append(out, e)
			}
		}
		return out
	}
	for range 359 {
		n.h.advance(time.Now())
	}
	if len(count(n.get(a.Token))) != 0 {
		t.Fatal("early tumor")
	}
	n.h.advance(time.Now())
	first := count(n.get(a.Token))
	if len(first) != 1 || first[0].HP != 90 || first[0].Build != 1 {
		t.Fatal("first exact public tumor cycle", first)
	}
	f := n.readFeed(a.Token, false)
	again := f.find(func(s snapshot) bool { return s.Phase == "game" })
	f.close()
	resumed := count(again)
	if len(resumed) != 1 || resumed[0].ID != first[0].ID || again.Round != start.Round || again.Game.Field == "" || again.Game.ForbiddenBuild != "" {
		t.Fatal("private resume and legal field")
	}
	for _, e := range n.get(b.Token).Game.Entities {
		if e.ID == first[0].ID {
			t.Fatal("hostile tumor leaked before legal sight")
		}
	}
	for range 360 {
		n.h.advance(time.Now())
	}
	if len(count(n.get(a.Token))) != 2 {
		t.Fatal("two not cap2")
	}
	t.Log("Real Dams /api/cmd paid Lab and Root, legal mined salt -> paid tumors100, none at359 ticks and one ready90 at360, same native SSE tumor ID with ordinary slime and no hostile leak; only two after next two cycles")
}

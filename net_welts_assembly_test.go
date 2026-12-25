package main

import (
	"contour/sim"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"
)

// No injected units, resources, terrain, or server-side game access: POST the
// normal lobby and field commands, advance the deterministic room clock and
// inspect owner/foreign GET /api/resume, the same state recovered after F5.
func TestWeltsAssemblyHTTPOwnerAndResume(t *testing.T) {
	n := newNetTest(t, false)
	h := n.enter("WeltsHost", "")
	seats := []sessionReply{h}
	for i := 1; i < 4; i++ {
		seats = append(seats, n.enter(fmt.Sprintf("WeltsSeat%d", i), h.Snapshot.Code))
	}
	n.cmd(h.Token, `{"op":"self","faction":"drift"}`, 200)
	n.cmd(h.Token, `{"op":"settings","map":"dams","mode":"teams","objective":"elimination"}`, 200)
	n.cmd(h.Token, `{"op":"start"}`, 200)
	v := n.get(h.Token)
	if v.Game == nil || v.Game.W != 154 {
		t.Fatal("not real 2x2")
	}
	own := func(s snapshot, k string) sim.Entity {
		for _, e := range s.Game.Entities {
			if e.Owner == s.You && e.Kind == k {
				return e
			}
		}
		return sim.Entity{}
	}
	hq, w := own(v, "hq"), own(v, "worker")
	rules := sim.StandardRules()
	spec := rules.Sites["drift"]["yard"]
	var x, y float64
	clear := func(a, b float64) bool {
		for yy := int(b) - 3; yy <= int(b)+3; yy++ {
			for xx := int(a) - 3; xx <= int(a)+3; xx++ {
				if xx < 1 || yy < 1 || xx >= v.Game.W-1 || yy >= v.Game.H-1 {
					return false
				}
				i := yy*v.Game.W + xx
				if v.Game.Fog[i] != '2' || v.Game.Terrain[i] != '.' {
					return false
				}
			}
		}
		for _, e := range v.Game.Entities {
			if math.Hypot(e.X-a, e.Y-b) < spec.Radius+.18+rules.Kinds[e.Kind].Radius+.45 {
				return false
			}
		}
		return true
	}
	for dy := -6; dy <= 6 && x == 0; dy++ {
		for dx := -6; dx <= 6; dx++ {
			a, b := math.Floor(hq.X)+.5+float64(dx), math.Floor(hq.Y)+.5+float64(dy)
			if clear(a, b) {
				x, y = a, b
				break
			}
		}
	}
	if x == 0 || w.ID == 0 {
		t.Fatal("could not find build site")
	}
	n.cmd(h.Token, fmt.Sprintf(`{"op":"train","kind":"scout","ids":[%d]}`, hq.ID), 409)
	n.cmd(h.Token, fmt.Sprintf(`{"op":"build","kind":"yard","ids":[%d],"x":%g,"y":%g}`, w.ID, x, y), 200)
	advance := func(k int) {
		for i := 0; i < k; i++ {
			n.h.advance(time.Now())
		}
	}
	var b sim.Entity
	for i := 0; i < 80; i++ {
		advance(10)
		v = n.get(h.Token)
		b = own(v, "yard")
		if b.ID != 0 && b.Build == 1 && v.Game.Ore >= 120 {
			break
		}
	}
	if b.ID == 0 || b.Build < 1 || v.Game.Ore < 120 {
		t.Fatalf("yard/stock: %d/%f %d", b.ID, b.Build, v.Game.Ore)
	}
	for _, a := range v.Game.Entities {
		if a.Owner == v.You && a.Kind == "worker" {
			n.cmd(h.Token, fmt.Sprintf(`{"op":"stop","ids":[%d]}`, a.ID), 200)
		}
	}
	ore, pop := v.Game.Ore, v.Game.Pop
	n.cmd(h.Token, fmt.Sprintf(`{"op":"rally","ids":[%d],"x":%g,"y":%g}`, b.ID, float64(v.Game.W)/2+.5, float64(v.Game.H)/2+.5), 200)
	for i := 0; i < 2; i++ {
		n.cmd(h.Token, fmt.Sprintf(`{"op":"train","kind":"scout","ids":[%d]}`, b.ID), 200)
	}
	advance(1)
	v = n.get(h.Token)
	u := own(v, "scout")
	b = own(v, "yard")
	if u.ID == 0 || u.Build <= 0 || u.Build >= 1 || len(b.Orders) != 2 || b.Orders[0].Progress != u.Build || b.Orders[1].Progress != 0 || v.Game.Ore != ore-120 || v.Game.Pop != pop+2 {
		t.Fatalf("paid mobile head/queue/money %+v %+v", u, b)
	}
	if again := own(n.get(h.Token), "scout"); again.ID != u.ID || again.Build != u.Build {
		t.Fatal("resume lost paid shell")
	}
	var opposing sessionReply
	for i := 1; i < len(seats); i++ {
		s := n.get(seats[i].Token)
		same := false
		for _, p := range s.Players {
			if p.ID == s.You {
				for _, host := range s.Players {
					if host.ID == v.You && host.Team == p.Team {
						same = true
					}
				}
			}
		}
		if !same {
			opposing = seats[i]
			break
		}
	}
	if opposing.Token == "" {
		t.Fatal("no opponent")
	}
	for _, e := range n.get(opposing.Token).Game.Entities {
		if e.ID == u.ID {
			t.Fatal("opponent saw unscouted roll-out")
		}
	}
	n.cmd(h.Token, fmt.Sprintf(`{"op":"move","ids":[%d],"x":%g,"y":%g}`, u.ID, x, y), 409)
	advance(15)
	after := own(n.get(h.Token), "scout")
	if after.ID != u.ID || after.Build <= u.Build || math.Hypot(after.X-u.X, after.Y-u.Y) < .15 {
		t.Fatalf("field shell failed to advance: %+v -> %+v", u, after)
	}
	n.cmd(h.Token, fmt.Sprintf(`{"op":"cancel","ids":[%d],"target":%d}`, b.ID, b.Orders[0].ID), 200)
	v = n.get(h.Token)
	if own(v, "scout").ID != 0 || v.Game.Pop != pop+1 || v.Game.Ore != ore-120+45 {
		t.Fatalf("cancel ghost/refund: pop%d salt%d want%d", v.Game.Pop, v.Game.Ore, ore-120+45)
	}
	advance(1)
	v = n.get(h.Token)
	u2 := own(v, "scout")
	if u2.ID == 0 || u2.ID == u.ID || u2.Build != u.Build || len(own(v, "yard").Orders) != 1 {
		t.Fatalf("replacement missing: %+v", u2)
	}
	var doc sim.EncyclopediaDocument
	n.check(n.req("GET", encyclopediaPath, "", ""), 200, &doc)
	found := false
	for _, entry := range doc.Entries {
		if entry.ID == "drift:yard" {
			for _, m := range entry.Mechanics {
				if m.Title == "Сборка в пути" && strings.Contains(m.Desc, "соль не вернётся") {
					found = true
				}
			}
		}
	}
	if !found {
		t.Fatal("real guide missing field assembly")
	}
	t.Logf("HTTP 4 human seats; two real paid scouts at yard; personal head %.3f->%.3f and moved %.2fm, F5 same ID; enemy hidden; manual move rejected; cancellation45; second head %.3f starts next tick", u.Build, after.Build, math.Hypot(after.X-u.X, after.Y-u.Y), u2.Build)
}

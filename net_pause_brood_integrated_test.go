package main

import (
	"contour/sim"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Actual public two-seat game, no direct mutation of simulator internals.
// A paid Puzo keeps capacity and a ready Thorn can force-fire its own
// Matka; orphan and cocoon then represent the two independent clocks.
func TestLANPausePhysicalBroodOrphanAndCocoon(t *testing.T) {
	n := newNetTest(t, false)
	a := n.enter("BroodPause", "")
	b := n.enter("Opponent", a.Snapshot.Code)
	n.cmd(a.Token, `{"op":"self","faction":"bastion"}`, 200)
	n.cmd(b.Token, `{"op":"self","faction":"forge"}`, 200)
	n.cmd(a.Token, `{"op":"settings","map":"dams","mode":"teams","objective":"elimination"}`, 200)
	n.cmd(a.Token, `{"op":"start"}`, 200)
	fa := n.readFeed(a.Token, false, false, true)
	defer fa.close()
	fb := n.readFeed(b.Token, false, false, true)
	defer fb.close()
	var frame, bframe receivedFrame
	fa.readDelta(&frame)
	fb.readDelta(&bframe)

	find := func(s snapshot, id int) sim.Entity {
		for _, e := range s.Game.Entities {
			if e.ID == id {
				return e
			}
		}
		return sim.Entity{}
	}
	start := n.get(a.Token)
	var home sim.Entity
	for _, e := range start.Game.Entities {
		if e.Owner == start.You && e.Kind == "hq" {
			home = e
		}
	}
	if home.ID == 0 {
		t.Fatal("no real Matka")
	}
	rs := sim.StandardRules()
	build := func(kind string) sim.Entity {
		s := n.get(a.Token)
		spec := rs.Sites["bastion"][kind]
		var worker sim.Entity
		for _, e := range s.Game.Entities {
			if e.Owner == s.You && e.Kind == "worker" && (worker.ID == 0 || e.Cargo < worker.Cargo) {
				worker = e
			}
		}
		if worker.ID == 0 {
			t.Fatal("no worker to build")
		}
		var x, y float64
		// The public Standard build mask reserves every touched square,
		// including the corner cells of a neighbouring building or ore.
		// Do not choose an old circle-only placement which the new rule
		// correctly rejects. Keep this a black-box, seat-private witness.
		blocked := make([]bool, s.Game.W*s.Game.W)
		for _, run := range strings.Split(s.Game.BuildBlocked, ";") {
			if run == "" {
				continue
			}
			var offset, length int
			if _, err := fmt.Sscanf(run, "%d,%d", &offset, &length); err != nil ||
				offset < 0 || length <= 0 || offset > len(blocked)-length {
				t.Fatal("invalid public reserved-cell run", run)
			}
			for i := offset; i < offset+length; i++ {
				blocked[i] = true
			}
		}
		// Prefer sites 4-6 cells away in a visible and clear corridor. This is
		// deliberately a small placement search, not a balance/map benchmark.
		fits := func(x, y float64) bool {
			dist := math.Hypot(x-home.X, y-home.Y)
			if dist < 3.6 || dist > 5.9 {
				return false
			}
			for j := int(y) - 2; j <= int(y)+2; j++ {
				for i := int(x) - 2; i <= int(x)+2; i++ {
					if i < 1 || j < 1 || i >= s.Game.W-1 || j >= s.Game.H-1 || s.Game.Fog[i+j*s.Game.W] != '2' || s.Game.Terrain[i+j*s.Game.W] != '.' {
						return false
					}
				}
			}
			r := spec.Radius + .18
			for j := int(math.Floor(y - r)); j <= int(math.Floor(y+r)); j++ {
				for i := int(math.Floor(x - r)); i <= int(math.Floor(x+r)); i++ {
					dx := math.Max(0, math.Max(float64(i)-x, x-float64(i+1)))
					dy := math.Max(0, math.Max(float64(j)-y, y-float64(j+1)))
					if dx*dx+dy*dy < r*r && blocked[i+j*s.Game.W] {
						return false
					}
				}
			}
			for _, e := range s.Game.Entities {
				if e.HP > 0 && math.Hypot(x-e.X, y-e.Y) < spec.Radius+.18+rs.Kinds[e.Kind].Radius+.4 {
					return false
				}
			}
			for n := 0; n <= 20; n++ {
				f := float64(n) / 20
				i := int(home.X + f*(x-home.X))
				j := int(home.Y + f*(y-home.Y))
				if s.Game.Terrain[i+j*s.Game.W] != '.' {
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
			t.Fatal("no legal local site", kind)
		}
		t.Logf("public-mask legal %s destination %.1f,%.1f", kind, x, y)
		n.cmd(a.Token, fmt.Sprintf(`{"op":"build","kind":%q,"ids":[%d],"x":%g,"y":%g}`, kind, worker.ID, x, y), 200)
		if n.get(a.Token).Game.Ore != s.Game.Ore-spec.Cost {
			t.Fatal("site not paid", kind)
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
		t.Fatal("no real ready site", kind)
		return sim.Entity{}
	}
	depot := build("depot")
	tower := build("tower")
	n.cmd(a.Token, fmt.Sprintf(`{"op":"force-fire","ids":[%d],"target":%d}`, tower.ID, home.ID), 200)
	var lost snapshot
	for i := 0; i < 1500; i++ {
		n.h.advance(time.Now())
		if i%10 == 9 {
			s := n.get(a.Token)
			if find(s, home.ID).ID == 0 {
				lost = s
				break
			}
		}
	}
	if lost.Game == nil || lost.Game.Over || find(lost, depot.ID).ID == 0 || find(lost, tower.ID).ID == 0 {
		t.Fatal("real parent not lost while true buildings remain")
	}
	var free []sim.Entity
	for _, e := range lost.Game.Entities {
		if e.Owner == lost.You && e.Kind == "bastion_larva" && e.OrphanSec > 0 {
			free = append(free, e)
		}
	}
	if len(free) < 2 {
		t.Fatal("parent loss didn't leave two real orphan bodies", free)
	}
	n.cmd(a.Token, fmt.Sprintf(`{"op":"train","kind":"worker","ids":[%d]}`, free[0].ID), 200)
	for range 24 {
		n.h.advance(time.Now())
	}
	before := n.get(a.Token)
	cocoon, orphan := find(before, free[0].ID), find(before, free[1].ID)
	if cocoon.Kind != "bastion_cocoon" || cocoon.Progress != .24 || cocoon.BroodOrderID <= 0 || orphan.Kind != "bastion_larva" || orphan.OrphanSec <= 0 || before.Game.Ore != lost.Game.Ore-50 {
		t.Fatal("live paid body and free orphan", cocoon, orphan, before.Game.Ore, lost.Game.Ore)
	}
	pauseAssert(t, before, false, 0, 2)
	pauseCommand(n, a.Token, before, "pause", 200)
	pauseAssert(t, n.get(a.Token), false, 1, 2)
	pauseCommand(n, b.Token, n.get(b.Token), "pause", 200)
	frozen := n.get(a.Token)
	sse := waitPauseFrame(fa, &frame, true, 0, 2)
	if !reflect.DeepEqual(sse.Game, frozen.Game) || !reflect.DeepEqual(before.Game, frozen.Game) {
		t.Fatal("pause changed actual body state or same-tick delta")
	}
	for _, body := range []string{
		fmt.Sprintf(`{"op":"train","kind":"worker","ids":[%d]}`, orphan.ID),
		fmt.Sprintf(`{"op":"cancel","ids":[%d],"target":%d}`, cocoon.ID, cocoon.BroodOrderID),
	} {
		n.cmd(a.Token, body, 409)
	}
	now := time.Now()
	for i := 1; i <= 150; i++ {
		n.h.advance(now.Add(time.Duration(i) * 100 * time.Millisecond))
	}
	if after := n.get(a.Token); !reflect.DeepEqual(after.Game, frozen.Game) {
		t.Fatal("paid growth, free orphan expiry, economy or fog advanced during pause")
	}
	// Reopen the authorized native stream and reconstruct the exact paused
	// personal snapshot with original body/order IDs. No physical browser F5.
	reopened := n.readFeed(a.Token, false, false, true)
	defer reopened.close()
	var rb receivedFrame
	got := reopened.readDelta(&rb)
	if !got.full || got.snap.Round != frozen.Round || got.snap.You != frozen.You || !reflect.DeepEqual(got.snap.Game, frozen.Game) {
		t.Fatal("paused native SSE identity")
	}
	pauseCommand(n, a.Token, n.get(a.Token), "resume", 200)
	pauseAssert(t, n.get(a.Token), true, 1, 2)
	pauseCommand(n, b.Token, n.get(b.Token), "resume", 200)
	if after := n.get(a.Token); !reflect.DeepEqual(after.Game, frozen.Game) {
		t.Fatal("resume caught up")
	}
	n.h.advance(time.Now())
	next := n.get(a.Token)
	if next.Game.Tick != frozen.Game.Tick+1 || math.Abs(find(next, cocoon.ID).Progress-.25) > 1e-8 || find(next, orphan.ID).Kind != "bastion_larva" || find(next, orphan.ID).OrphanSec <= 0 {
		t.Fatal("exact next tick of paid growth and orphan after resume", next.Game.Tick, find(next, cocoon.ID), find(next, orphan.ID))
	}
	t.Logf("Real two-human Dams parent force-fired; stable orphan %d (%ds) + cocoon %d(%d) 24%%; t%d native SSE pause/150 skipped ticks/order refusals/reconnect; both votes resume t%d→%d, progress25%%; preserved private state, capacity and economy", orphan.ID, orphan.OrphanSec, cocoon.ID, cocoon.BroodOrderID, frozen.Game.Tick, frozen.Game.Tick, next.Game.Tick)
}

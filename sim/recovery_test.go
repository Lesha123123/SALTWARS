package sim

import "testing"

func ownHQView(t *testing.T, g *Game, id int) Entity {
	t.Helper()
	for _, e := range g.View(id).Entities {
		if e.Owner == id && e.Kind == "hq" {
			return e
		}
	}
	t.Fatalf("no HQ for %d", id)
	return Entity{}
}
func stranded(g *Game, p *playerState, ore int) {
	for _, id := range mineWorkers(g, p.ID) {
		g.alive(id).HP = 0
	}
	p.ore = ore
	g.removeDead()
	g.reveal()
}
func TestReserveOnceOnlyAndPrivate(t *testing.T) {
	for _, stock := range []int{0, 1, 39} {
		g := newDuels(0)
		p := g.byPlayer[2]
		stranded(g, p, stock)
		if e := ownHQView(t, g, p.ID); e.Reserve != "ready" {
			t.Fatal(e)
		}
		steps(g, 1)
		if e := ownHQView(t, g, p.ID); e.Reserve != "charging" || e.ReserveSec != 25 {
			t.Fatal(e)
		}
		steps(g, reserveWait-2)
		if e := ownHQView(t, g, p.ID); e.ReserveSec != 1 || p.ore != stock || p.reserveGrant != 0 {
			t.Fatal("early grant", e)
		}
		scout := fixtureScout(g, 7)
		scout.X, scout.Y = p.home.x+4, p.home.y
		g.reveal()
		g.Step()
		if h := ownHQView(t, g, p.ID); h.Reserve != "spent" || h.ReserveSec != 0 || p.ore != baseSpecs["worker"].Cost || p.reserveGrant != 40-stock || p.mined != 0 || p.made != 0 || p.reserveAt != reserveWait {
			t.Fatal("bad grant", h, p)
		}
		otherSawHQ := false
		for _, e := range g.View(7).Entities {
			if e.Owner == 2 && e.Kind == "hq" {
				otherSawHQ = true
				if e.Reserve != "" || e.ReserveSec != 0 {
					t.Fatal("reserve information disclosed")
				}
			}
		}
		if !otherSawHQ {
			t.Fatal("missing visible enemy test fixture")
		}
		for _, id := range []int{2, 7} {
			seen := 0
			for _, msg := range g.View(id).Events {
				if msg.Kind == "reserve" {
					seen++
				}
			}
			if (id == 2 && seen != 1) || (id == 7 && seen > 0) {
				t.Fatal("incorrect private alert", id, seen)
			}
		}
		scout.X, scout.Y = 32.5, 55
		if err := g.Command(p.ID, Command{Op: "train", IDs: []int{p.hq}, Kind: "worker"}); err != nil {
			t.Fatal(err)
		}
		if p.ore != 0 {
			t.Fatal("free worker")
		}
		steps(g, 80)
		if len(mineWorkers(g, 2)) != 1 || p.made != 1 {
			t.Fatal("worker missing")
		}
		stranded(g, p, 0)
		steps(g, reserveWait+20)
		if p.ore != 0 || p.reserveAt != reserveWait {
			t.Fatal("repeated grant")
		}
	}
}
func TestReserveRestartsAfterRecoveryAndPausesForQueue(t *testing.T) {
	g := newDuels(0)
	p := g.byPlayer[2]
	stranded(g, p, 0)
	steps(g, reserveWait-1)
	p.ore = 40
	steps(g, 1)
	if p.reserveTicks != 0 || p.reserveGrant != 0 {
		t.Fatal("countdown not cancelled by normal funds")
	}
	if err := g.Command(p.ID, Command{Op: "train", IDs: []int{p.hq}, Kind: "worker"}); err != nil {
		t.Fatal(err)
	}
	steps(g, 79)
	if p.reserveTicks != 0 || p.ore != 0 || p.reserveGrant != 0 {
		t.Fatal("countdown advanced during queue")
	}
	steps(g, 1)
	if len(mineWorkers(g, p.ID)) != 1 || p.reserveTicks != 0 {
		t.Fatal("did not recover normally")
	}
	stranded(g, p, 0)
	steps(g, reserveWait-1)
	if p.ore != 0 || p.reserveTicks != reserveWait-1 {
		t.Fatal("recovery left stale clock")
	}
	g.Step()
	if p.ore != 40 {
		t.Fatal("unspent reserve not available")
	}
}
func TestReserveDoesNotOverrideCapOrResurrectLostBase(t *testing.T) {
	g := newDuels(0)
	p := g.byPlayer[2]
	stranded(g, p, 0)
	for i := 0; i < 12; i++ {
		g.createAt(2, "scout", p.home.add(vec{float64(i%4) - 1.5, 3.8 + float64(i/4)}), true)
	}
	steps(g, reserveWait)
	if p.ore != 40 {
		t.Fatal("grant missing")
	}
	if err := g.Command(2, Command{Op: "train", IDs: []int{p.hq}, Kind: "worker"}); err == nil {
		t.Fatal("reserve bypassed cap")
	}
	if p.ore != 40 || p.made != 0 || len(mineWorkers(g, 2)) > 0 {
		t.Fatal("cap denial mutated resources")
	}
	g = New(Config{Players: []Player{{ID: 2}, {ID: 5}, {ID: 7}}})
	p = g.byPlayer[2]
	stranded(g, p, 0)
	steps(g, reserveWait-1)
	g.alive(p.hq).HP = 0
	steps(g, 5)
	if !p.out || p.reserveGrant != 0 || p.ore != 0 || g.over {
		t.Fatal("eliminated HQ received assistance")
	}
}
func TestMovementIsNotCombat(t *testing.T) {
	g := newDuels(0)
	sc := fixtureScout(g, 2)
	r := firstActor(g, 0, "relay")
	witness := func(want string, holding bool) {
		t.Helper()
		for _, e := range g.View(2).Entities {
			if e.ID == sc.ID {
				if e.Action != want || e.Holding != holding {
					t.Fatalf("want %s holding=%t, got %+v", want, holding, e)
				}
				return
			}
		}
		t.Fatal("missing scout")
	}
	if err := g.Command(2, Command{Op: "assault", IDs: []int{sc.ID}, X: r.X, Y: r.Y}); err != nil {
		t.Fatal(err)
	}
	g.Step()
	witness("assault", false)
	steps(g, 320)
	witness("idle", true)
	enemy := fixtureScout(g, 7)
	enemy.X, enemy.Y = r.X+4, r.Y
	g.reveal()
	if err := g.Command(2, Command{Op: "attack", IDs: []int{sc.ID}, Target: enemy.ID}); err != nil {
		t.Fatal(err)
	}
	witness("attack", true)
	enemy.X = r.X + 1.4
	g.Step()
	witness("engage", true)
	for _, e := range g.View(7).Entities {
		if e.ID == sc.ID && (e.Holding || e.Action != "") {
			t.Fatal("private combat order exposed")
		}
	}
}

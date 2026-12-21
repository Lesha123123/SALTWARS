package sim

import (
	"fmt"
	"slices"
	"testing"
)

func bastionMatch(seed int64) *Game {
	return New(Config{Map: "delta", Objective: "elimination", Seed: seed,
		Players: []Player{{ID: 1, Faction: BastionFaction}, {ID: 2, Faction: "forge"}}})
}

func bastionOwn(g *Game, owner int, kind string) *actor {
	for _, e := range g.actors {
		if e.Owner == owner && e.Kind == kind && e.HP > 0 {
			return e
		}
	}
	return nil
}

func bastionWait(t *testing.T, g *Game, n int, test func() bool, phase string) {
	t.Helper()
	for deadline := g.tick + n; !test() && g.tick < deadline; {
		g.Step()
	}
	if !test() {
		t.Fatalf("%s at tick %d (ore %d)", phase, g.tick, g.byPlayer[1].ore)
	}
}

func bastionCommand(t *testing.T, g *Game, id int, c Command) {
	t.Helper()
	if err := g.Command(id, c); err != nil {
		t.Fatalf("player %d: %v, %v", id, c, err)
	}
}

func TestBastionPaidPairFIFOAndOwnerPrivacy(t *testing.T) {
	for _, seed := range []int64{0, 4} {
		t.Run(fmt.Sprintf("seed/%d", seed), func(t *testing.T) {
			g := bastionMatch(seed)
			hq := g.alive(g.byPlayer[1].hq)
			good := Command{Op: "train", IDs: []int{hq.ID}, Kind: bastionPair}
			for _, reject := range []Command{
				{Op: "train", IDs: []int{g.byPlayer[2].hq}, Kind: bastionPair},
				{Op: "train", IDs: []int{hq.ID}, Kind: "guard"},
				{Op: "train", IDs: []int{hq.ID}, Kind: bastionShield},
			} {
				if err := g.Command(1, reject); err == nil || len(hq.queue) != 0 || g.byPlayer[1].ore != 180 {
					t.Fatalf("illegal partial order: %+v (%v)", reject, err)
				}
			}
			bastionCommand(t, g, 1, Command{Op: "train", IDs: []int{hq.ID}, Kind: "worker"})
			bastionCommand(t, g, 1, good)
			if q := hq.queue; len(q) != 2 || q[0].kind != "worker" || q[1].kind != bastionPair || q[1].ticks != 200 ||
				q[1].cost != 138 || g.byPlayer[1].spent != 178 || g.byPlayer[1].ore != 2 {
				t.Fatal("one FIFO item and full paid reserve", q)
			}
			if used, cap := g.used(1); used != 7 || cap != 12 {
				t.Fatal("population not reserved as 2+1", used, cap)
			}
			bastionWait(t, g, 82, func() bool { return g.byPlayer[1].made > 0 }, "worker first")
			if g.tick != 80 || len(hq.queue) != 1 || bastionOwn(g, 1, bastionShield) != nil {
				t.Fatal("pair jumped over worker")
			}
			bastionWait(t, g, 205, func() bool { return bastionOwn(g, 1, bastionShield) != nil }, "atomic pair")
			shield, guard := bastionOwn(g, 1, bastionShield), bastionOwn(g, 1, "guard")
			if g.tick != 280 || g.byPlayer[1].made != 3 || len(hq.queue) != 0 || guard == nil || shield.partner != guard.ID ||
				guard.partner != shield.ID || guard.spec.HP != 160 || shield.spec.HP != 125 || !g.coverInReach(guard, shield) {
				t.Fatal("release must create both unchanged physical bodies")
			}
			if g.canSee(g.byPlayer[2], guard) || g.canSee(g.byPlayer[2], shield) {
				t.Fatal("the home fixture unexpectedly sees the opponent")
			}
			var own Entity
			for _, v := range g.View(1).Entities {
				if v.ID == shield.ID {
					own = v
				}
			}
			if own.Cover != "near" {
				t.Fatal("incorrect own cover display", own)
			}
			for _, e := range g.View(2).Entities {
				if e.ID == shield.ID || e.ID == guard.ID || e.Cover != "" {
					t.Fatal("enemy got a hidden actor or cover state")
				}
			}
			g.byPlayer[2].out = true
			s, ok := g.SpectatorView(2)
			if !ok {
				t.Fatal("ordinary FFA spectator gate")
			}
			for _, e := range s.Entities {
				if e.Cover != "" || len(e.Orders) != 0 {
					t.Fatal("open spectator got a relationship or queue", e)
				}
			}
			t.Logf("matched seed %d; worker 80, pair %d, bodies g=%d hp=%d / s=%d hp=%d", seed, g.tick, guard.ID, guard.HP, shield.ID, shield.HP)
		})
	}
}

func TestBastionAtomicRejectAndCancel(t *testing.T) {
	g := bastionMatch(0)
	if g.canTrain(g.byPlayer[2], "hq", bastionPair) {
		t.Fatal("legacy faction can train the new pair")
	}
	p := g.byPlayer[1]
	hq := g.alive(p.hq)
	tr := Command{Op: "train", IDs: []int{hq.ID}, Kind: bastionPair}
	triple := tr
	triple.Count = 3
	if err := g.Command(1, triple); err == nil || p.ore != 180 || len(hq.queue) != 0 {
		t.Fatal("a series must fail atomically without the full budget")
	}
	var extras []*actor
	for range 7 {
		extras = append(extras, g.createAt(1, "worker", p.home.add(vec{4, 4}), true))
	}
	if err := g.Command(1, tr); err == nil || p.ore != 180 || len(hq.queue) != 0 {
		t.Fatal("need all 3 places before paying for the pair")
	}
	extras[0].HP = 0
	g.removeDead()
	bastionCommand(t, g, 1, tr)
	bastionCommand(t, g, 1, Command{Op: "cancel", IDs: []int{hq.ID}, Target: hq.queue[0].id})
	if p.ore != 180 || len(hq.queue) != 0 || p.refunded != 138 || p.made != 0 {
		t.Fatal("one normal cancellation must clear the entire order")
	}
	bastionCommand(t, g, 1, tr)
	g.Step()
	bastionCommand(t, g, 1, Command{Op: "cancel", IDs: []int{hq.ID}, Target: hq.queue[0].id})
	if p.refunded != 138+103 || len(hq.queue) != 0 || p.made != 0 {
		t.Fatal("begun order uses standard partial refund")
	}
}

func bastionClearSquare(t *testing.T, g *Game) vec {
	t.Helper()
	for y := 18; y < 45; y++ {
		for x := 18; x < 45; x++ {
			q := vec{float64(x) + .5, float64(y) + .5}
			if g.clearAt(q, 4., 0, true) {
				return q
			}
		}
	}
	t.Fatal("fixture needs clear terrain")
	return vec{}
}

func TestBastionFixedPartnerAndSimultaneousDamage(t *testing.T) {
	for _, row := range []struct {
		label                       string
		shieldHP, direct            int
		far, unlink, guardFirstDies bool
		wantG, wantS                int
	}{
		{"B simultaneous direct reserve", 20, 11, false, false, false, 115, 0},
		{"direct lethal leaves no cover", 20, 20, false, false, false, 106, 0},
		{"far after movement", 20, 11, true, false, false, 106, 9},
		{"lost mate ignores other shield", 20, 11, false, true, false, 106, 9},
		{"lethal overkill still invariant", 20, 11, false, false, true, 0, 0},
	} {
		for _, reverse := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/%v", row.label, reverse), func(t *testing.T) {
				g := bastionMatch(0)
				q := bastionClearSquare(t, g)
				guard := g.createAt(1, "guard", q, true)
				s := g.createAt(1, bastionShield, q.add(vec{1, 0}), true)
				guard.partner, s.partner = s.ID, guard.ID
				other := g.createAt(1, bastionShield, q.add(vec{-.9, 0}), true)
				s.HP = row.shieldHP
				if row.far {
					s.X += 1.5
				}
				if row.unlink {
					gone := g.createAt(1, bastionShield, q.add(vec{0, 1}), true)
					guard.partner, gone.partner = gone.ID, guard.ID
					gone.HP = 0
				}
				if row.guardFirstDies {
					guard.HP = 3
				}
				a := g.createAt(2, "guard", q.add(vec{0, 3.8}), true)
				b := g.createAt(2, "guard", q.add(vec{0, -3.8}), true)
				c := g.createAt(2, "guard", q.add(vec{3, 1}), true)
				g.hits = []hit{{source: a, target: guard, damage: 23, slowUntil: 12}, {source: b, target: guard, damage: 31}, {source: c, target: s, damage: row.direct}}
				if reverse {
					slices.Reverse(g.hits)
				}
				g.applyHits()
				if guard.HP != row.wantG || s.HP != row.wantS || other.HP != 125 || s.slowUntil != 0 {
					t.Fatal("bad damage conservation or partner assignment", guard.HP, s.HP, other.HP, s.slowUntil)
				}
				if guard.HP > 0 && guard.slowUntil != 12 {
					t.Fatal("slow should remain on originally hit guard", guard.slowUntil)
				}
				dead := 0
				if guard.HP == 0 {
					dead++
				}
				if s.HP == 0 {
					dead++
				}
				if len(g.deaths) != dead || g.byPlayer[2].kills != dead {
					t.Fatal("double or missing death / kill attribution", dead, len(g.deaths), g.byPlayer[2].kills)
				}
			})
		}
	}
}

func TestBastionPairOnBlockedLaunch(t *testing.T) {
	g := bastionMatch(0)
	p := g.byPlayer[1]
	h := g.alive(p.hq)
	bastionCommand(t, g, 1, Command{Op: "train", IDs: []int{h.ID}, Kind: bastionPair})
	priorTerrain := append([]byte(nil), g.world.terrain...)
	for i := range g.world.terrain {
		g.world.terrain[i] = '#'
	}
	h.queue[0].done = h.queue[0].ticks - 1
	g.stepTraining(h)
	if len(h.queue) != 1 || h.queue[0].done != 200 || p.made != 0 || p.spent != 138 ||
		bastionOwn(g, 1, "guard") != nil || bastionOwn(g, 1, bastionShield) != nil {
		t.Fatal("obstruction created a body or silently consumed a paid item")
	}
	copy(g.world.terrain, priorTerrain)
	g.stepTraining(h)
	if len(h.queue) != 0 || p.spent != 138 || p.made != 2 {
		t.Fatal("a waiting paid item must complete together without paying again")
	}
}

func TestBastionCoverBehindRock(t *testing.T) {
	g := bastionMatch(0)
	q := bastionClearSquare(t, g)
	guard := g.createAt(1, "guard", q, true)
	shield := g.createAt(1, bastionShield, q.add(vec{2, 0}), true)
	guard.partner, shield.partner = shield.ID, guard.ID
	if !g.coverInReach(guard, shield) {
		t.Fatal("fixture must begin with clear ray")
	}
	g.world.terrain[g.world.cell(q.add(vec{1, 0}))] = '#'
	if g.coverInReach(guard, shield) || g.bastionCoverState(guard) != "apart" {
		t.Fatal("cover cannot cross one rock even within the distance limit")
	}
}

func TestBastionPaidTaranEndsDams(t *testing.T) {
	g := New(Config{Map: "dams", Mode: "teams", Objective: "elimination", Players: []Player{
		{ID: 1, Team: 1, Faction: BastionFaction}, {ID: 2, Team: 2, Faction: "forge"},
	}})
	p := g.byPlayer[1]
	h := g.alive(p.hq)
	if !slices.Equal(g.produces(p, "hq"), []string{"worker", "scout", bastionPair}) ||
		!slices.Equal(g.produces(p, "yard"), []string{"heavy", "borer", "nurse"}) {
		t.Fatal("incorrect private production", g.produces(p, "hq"), g.produces(p, "yard"))
	}
	if g.Command(1, Command{Op: "tech", Kind: "field_repair"}) == nil ||
		g.Command(1, Command{Op: "train", IDs: []int{h.ID}, Kind: "heavy"}) == nil {
		t.Fatal("interchangeable first-tier building or чужая tech")
	}
	worker := fixedActor(g, 1, "worker")
	dir := g.world.middle().sub(p.home).unit()
	yard := fixedBuild(t, g, worker, "yard", p.home.add(dir.scale(3.5)), 3)
	fixedUntil(t, g, 600, "paid yard and mined ore", func() bool { return yard.Build == 1 && p.ore >= 142 })
	stock := p.ore
	for _, k := range []string{"guard", bastionPair, bastionShield} {
		if g.Command(1, Command{Op: "train", IDs: []int{yard.ID}, Kind: k}) == nil ||
			p.ore != stock || len(yard.queue) != 0 {
			t.Fatal("forbidden yard order modified state", k)
		}
	}
	fixedIssue(t, g, 1, Command{Op: "train", IDs: []int{yard.ID}, Kind: "heavy"})
	buy := g.tick
	steps(g, 179)
	if fixedActor(g, 1, "heavy") != nil || len(yard.queue) != 1 || yard.queue[0].cost != 142 ||
		yard.queue[0].ticks != 180 || g.spec(p, "heavy").Pop != 3 {
		t.Fatal("Taran is not the original 142/18/3 recipe")
	}
	g.Step()
	u := fixedActor(g, 1, "heavy")
	if u == nil || u.MaxHP != 335 || g.tick != buy+180 {
		t.Fatal("wrong Taran production", u)
	}
	c := g.world.middle()
	sgn := 1.
	if p.home.x < c.x {
		sgn = -1
	}
	fixedDrive(t, g, u, "paid Bastion Taran, north", c.add(vec{20 * sgn, -14}), c.add(vec{8 * sgn, -14}), c.add(vec{-8 * sgn, -14}), c.add(vec{-20 * sgn, -14}))
	enemy := g.alive(g.byPlayer[2].hq)
	near := pos(enemy).add(vec{0, -3})
	fixedDrive(t, g, u, "approach the real HQ", near)
	if !g.canSee(p, enemy) {
		t.Fatal("enemy HQ not visible")
	}
	fixedIssue(t, g, 1, Command{Op: "attack", IDs: []int{u.ID}, Target: enemy.ID})
	fixedUntil(t, g, 650, "real HQ destruction", func() bool { return g.over })
	if !g.byPlayer[2].out || enemy.HP > 0 || g.winner != 1 || g.reason != "Последний действующий штаб" {
		t.Fatal("no actual elimination", g.winner, g.reason, enemy.HP)
	}
	t.Logf("paid Taran 142/18s/3, bought t%d, Battle won by HQ destruction t%d", buy, g.tick)
}

func TestBastionSeriesThreePaidPairsNoPartialOrExtraSlots(t *testing.T) {
	g := bastionMatch(0)
	p := g.byPlayer[1]
	h := g.alive(p.hq)
	p.ore = 414 // targeted affordability fixture, not a match outcome
	c := Command{Op: "train", IDs: []int{h.ID}, Kind: bastionPair, Count: 3}
	bastionCommand(t, g, 1, c)
	if used, cap := g.used(1); used != 12 || cap != 12 || p.ore != 0 || p.spent != 414 || p.made != 0 ||
		len(h.queue) != 3 {
		t.Fatal("series did not reserve exactly three paid FIFO orders", used, cap, p.ore, p.spent)
	}
	if h.queue[0].id == h.queue[1].id || h.queue[0].id == h.queue[2].id || h.queue[1].id == h.queue[2].id {
		t.Fatal("pair cancellations need distinct order IDs")
	}
	for _, q := range h.queue {
		if q.kind != bastionPair || q.cost != 138 || q.ticks != 200 {
			t.Fatal("discounted or fractional recipe", q)
		}
	}
	middle := h.queue[1].id
	bastionCommand(t, g, 1, Command{Op: "cancel", IDs: []int{h.ID}, Target: middle})
	if used, cap := g.used(1); used != 9 || cap != 12 || p.ore != 138 || p.refunded != 138 || len(h.queue) != 2 ||
		h.queue[0].id == middle || h.queue[1].id == middle {
		t.Fatal("single cancellation altered a sibling order", used, cap, p.ore)
	}
}

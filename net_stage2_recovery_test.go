package main

import (
	"contour/sim"
	"fmt"
	"math"
	"testing"
	"time"
)

// Real public HTTP commands and SSE reconnection on a four-seat Dams match.
// No injected resources/actors; advancing the same live server avoids sleeps.
func TestRecoveryStage2DamsPaidGroup(t *testing.T) {
	t.Run("actual-room-start", func(t *testing.T) { recoveryStage2DamsPaidGroup(t, nil) })
	// The native room starts use a random seed. Probe the four authored
	// sides/rows deterministically as fresh constructor fixtures as well;
	// all subsequent movement, economy and reconnection are actual HTTP/SSE.
	for seed := int64(0); seed < 4; seed++ {
		t.Run(fmt.Sprintf("authored-rotation-%d", seed), func(t *testing.T) { recoveryStage2DamsPaidGroup(t, &seed) })
	}
}

func recoveryStage2DamsPaidGroup(t *testing.T, seed *int64) {
	t.Helper()
	n := newNetTest(t, false)
	h := n.enter("Stage2Host", "")
	seats := []sessionReply{h}
	for i := 1; i < 4; i++ {
		seats = append(seats, n.enter(fmt.Sprintf("Stage2Seat%d", i), h.Snapshot.Code))
	}
	for _, s := range seats {
		n.cmd(s.Token, `{"op":"self","faction":"forge"}`, 200)
	}
	n.cmd(h.Token, `{"op":"settings","map":"dams","mode":"teams","objective":"elimination"}`, 200)
	n.cmd(h.Token, `{"op":"start"}`, 200)
	if seed != nil {
		n.h.mu.Lock()
		rm := n.h.rooms[h.Snapshot.Code]
		var roster []sim.Player
		for _, seat := range rm.seats {
			if seat != nil {
				roster = append(roster, seat.player)
			}
		}
		// No injected salt, actors or movement. Same normal constructor
		// selected by the native room; only the random fixture seed is fixed.
		rm.game = sim.New(sim.Config{Expanded: true, Map: "dams", Mode: "teams", Objective: "elimination", Seed: *seed, Players: roster})
		n.h.mu.Unlock()
	}
	f := n.readFeed(h.Token, false)
	v := f.find(func(s snapshot) bool { return s.Phase == "game" })
	if v.Game == nil || len(v.Players) != 4 || v.Game.W != 154 {
		t.Fatal("not 4-seat Dams")
	}
	var workers []sim.Entity
	var hq sim.Entity
	for _, e := range v.Game.Entities {
		if e.Owner == v.You {
			switch e.Kind {
			case "worker":
				workers = append(workers, e)
			case "hq":
				hq = e
			}
		}
	}
	if len(workers) < 2 || hq.ID == 0 {
		t.Fatal("missing initial workers/HQ")
	}
	for _, w := range workers {
		n.cmd(h.Token, fmt.Sprintf(`{"op":"stop","ids":[%d]}`, w.ID), 200)
	}
	a, b := workers[0], workers[1]
	initial := n.get(h.Token).Game.Ore
	rules := sim.StandardRules()
	spec := rules.Sites["forge"]["depot"]
	command := func(op, kind string, x, y float64, appendOrder bool, ids string, status int) {
		if op == "undo-step" || op == "cancel" {
			n.cmd(h.Token, fmt.Sprintf(`{"op":%q,"ids":[%s]}`, op, ids), status)
			return
		}
		n.cmd(h.Token, fmt.Sprintf(`{"op":%q,"kind":%q,"ids":[%s],"x":%g,"y":%g,"append":%t}`, op, kind, ids, x, y, appendOrder), status)
	}
	group := fmt.Sprintf("%d,%d", a.ID, b.ID)
	one := fmt.Sprint(a.ID)
	two := fmt.Sprint(b.ID)
	command("build", "depot", hq.X, hq.Y, false, group, 409)
	command("build", "depot", float64(v.Game.W)/2+.5, float64(v.Game.H)/2+.5, false, group, 409)
	if n.get(h.Token).Game.Ore != initial {
		t.Fatal("invalid group charged salt")
	}
	radius := func(e sim.Entity) float64 {
		if s, ok := rules.Kinds[e.Kind]; ok {
			return s.Radius
		}
		return 1.25
	}
	siteOK := func(x, y float64) bool {
		for j := int(y) - 3; j <= int(y)+3; j++ {
			for i := int(x) - 3; i <= int(x)+3; i++ {
				if i < 1 || j < 1 || i >= v.Game.W-1 || j >= v.Game.H-1 || v.Game.Fog[i+j*v.Game.W] != '2' || v.Game.Terrain[i+j*v.Game.W] != '.' {
					return false
				}
			}
		}
		for _, e := range v.Game.Entities {
			if e.HP > 0 && math.Hypot(x-e.X, y-e.Y) < spec.Radius+.18+radius(e)+.45 {
				return false
			}
		}
		return true
	}
	var x, y float64
	for dy := -6; dy <= 6 && x == 0; dy++ {
		for dx := -6; dx <= 6; dx++ {
			xx := math.Floor(hq.X) + .5 + float64(dx)
			yy := math.Floor(hq.Y) + .5 + float64(dy)
			if siteOK(xx, yy) {
				x, y = xx, yy
				break
			}
		}
	}
	if x == 0 {
		t.Fatal("no roomy site")
	}
	getEnt := func(s snapshot, id int) sim.Entity {
		for _, e := range s.Game.Entities {
			if e.ID == id {
				return e
			}
		}
		return sim.Entity{}
	}
	depot := func(s snapshot) sim.Entity {
		for _, e := range s.Game.Entities {
			if e.Owner == s.You && e.Kind == "depot" && e.X == x && e.Y == y {
				return e
			}
		}
		return sim.Entity{}
	}
	queued := func(s snapshot, id int) bool {
		e := getEnt(s, id)
		return len(e.NextOrders) == 1 && e.NextOrders[0].Op == "build" && e.NextOrders[0].Kind == "depot" && e.NextOrders[0].X == x && e.NextOrders[0].Y == y
	}
	command("move", "", x, y, false, group, 200)
	command("build", "depot", x, y, true, group, 200)
	command("build", "depot", x, y, true, group, 200)
	paid := n.get(h.Token)
	if paid.Game.Ore != initial-spec.Cost || depot(paid).ID != 0 || !queued(paid, a.ID) || !queued(paid, b.ID) {
		t.Fatalf("shared ghost wrong: salt %d -> %d cost%d A=%+v B=%+v", initial, paid.Game.Ore, spec.Cost, getEnt(paid, a.ID), getEnt(paid, b.ID))
	}
	for _, s := range seats[1:] {
		view := n.get(s.Token)
		for _, e := range view.Game.Entities {
			if e.Owner != view.You && (e.Plan != nil || len(e.NextOrders) > 0) {
				t.Fatal("another seat received private plan/orders")
			}
		}
	}
	f.close()
	f = n.readFeed(h.Token, false)
	defer f.close()
	resumed := f.find(func(s snapshot) bool { return s.Phase == "game" })
	if resumed.Code != v.Code || resumed.You != v.You || resumed.Round != v.Round || resumed.Game.Ore != paid.Game.Ore || depot(resumed).ID != 0 || !queued(resumed, a.ID) || !queued(resumed, b.ID) {
		t.Fatal("SSE reconnect lost private paid group")
	}
	command("undo-step", "", 0, 0, false, one, 200)
	if n.get(h.Token).Game.Ore != initial-spec.Cost {
		t.Fatal("first undo refunded shared plan")
	}
	command("undo-step", "", 0, 0, false, two, 200)
	command("undo-step", "", 0, 0, false, two, 200)
	if n.get(h.Token).Game.Ore != initial {
		t.Fatal("last undo did not refund exactly once")
	}
	// Undo removed the paid tails, not the active move of either worker.
	// On the mirrored eastern start B would otherwise reach this footprint
	// first and legitimately block a new build while still busy. End B's
	// independent move before testing the single-worker reservation.
	moving := getEnt(n.get(h.Token), b.ID)
	if moving.Action != "move" || len(moving.NextOrders) != 0 {
		t.Fatalf("undo changed active move or kept a tail: %+v", moving)
	}
	n.cmd(h.Token, fmt.Sprintf(`{"op":"stop","ids":[%d]}`, b.ID), 200)
	stoppedView := n.get(h.Token)
	stopped := getEnt(stoppedView, b.ID)
	if stopped.Action != "idle" || stopped.X != moving.X || stopped.Y != moving.Y || stopped.Plan != nil || len(stopped.NextOrders) != 0 || stoppedView.Game.Ore != initial || math.Hypot(stopped.X-x, stopped.Y-y) < spec.Radius+.18+radius(stopped) {
		t.Fatalf("Stop must not move, refund or leave the former worker occupying the paid footprint: %+v", stopped)
	}
	command("build", "depot", x, y, false, one, 200)
	active := n.get(h.Token)
	if e := getEnt(active, a.ID); e.Plan == nil || e.Plan.Kind != "depot" || depot(active).ID != 0 {
		t.Fatalf("missing active ghost %+v", e)
	}
	f.close()
	f = n.readFeed(h.Token, false)
	defer f.close()
	re := f.find(func(s snapshot) bool { return s.Phase == "game" })
	if re.Game.Ore != initial-spec.Cost || getEnt(re, a.ID).Plan == nil || depot(re).ID != 0 {
		t.Fatal("active plan lost on reconnect")
	}
	var started sim.Entity
	for i := 0; i < 200; i++ {
		n.h.advance(time.Now())
		started = depot(n.get(h.Token))
		if started.ID != 0 {
			break
		}
	}
	if started.ID == 0 || started.Build >= 1 {
		t.Fatalf("paid route never became real foundation %+v", started)
	}
	before := n.get(h.Token).Game.Ore
	command("cancel", "", 0, 0, false, fmt.Sprint(started.ID), 200)
	after := n.get(h.Token).Game.Ore
	refund := (7*spec.Cost + 5) / 10
	if after-before != refund {
		t.Fatalf("started cancellation %d -> %d want +%d", before, after, refund)
	}
	command("cancel", "", 0, 0, false, fmt.Sprint(started.ID), 409)
	if n.get(h.Token).Game.Ore != after {
		t.Fatal("duplicate cancelled real foundation refunded twice")
	}
	t.Logf("4 seats Dams %dx%d, occupied+black group rejected/no debit; same site %.1f,%.1f shared −%d once; undo last +%d exactly once; two SSE reconnects preserve seat %d round %d tail/active plan; real foundation %d, cancellation +%d exactly once; private owner only", v.Game.W, v.Game.H, x, y, spec.Cost, spec.Cost, re.You, re.Round, started.ID, refund)
}

func TestRecoveryStage4bRulesAndPaidYardScout(t *testing.T) {
	n := newNetTest(t, false)
	var rules sim.Rules
	n.check(n.req("GET", "/api/rules", "", ""), 200, &rules)
	if rules.Rosters["forge"]["scout"].StandardSight != 12 || rules.Rosters["prism"]["scout"].StandardSight != 14 || rules.Sites["drift"]["lab"].StandardSight != 10 || rules.Sites["forge"]["hq"].StandardSight != 10 {
		t.Fatal("HUD rules sight differs from oracle")
	}
	h := n.enter("Stage3Host", "")
	seats := []sessionReply{h}
	for i := 1; i < 4; i++ {
		seats = append(seats, n.enter(fmt.Sprintf("Stage3Seat%d", i), h.Snapshot.Code))
	}
	for _, s := range seats {
		n.cmd(s.Token, `{"op":"self","faction":"forge"}`, 200)
	}
	n.cmd(h.Token, `{"op":"settings","map":"dams","mode":"teams","objective":"elimination"}`, 200)
	n.cmd(h.Token, `{"op":"start"}`, 200)
	v := n.get(h.Token)
	if v.Game == nil || v.Game.W != 154 || len(v.Players) != 4 {
		t.Fatal("not real 2x2 Dams")
	}
	own := func(s snapshot, k string) sim.Entity {
		for _, e := range s.Game.Entities {
			if e.Owner == s.You && e.Kind == k {
				return e
			}
		}
		return sim.Entity{}
	}
	hq := own(v, "hq")
	var worker sim.Entity
	for _, e := range v.Game.Entities {
		if e.Owner == v.You && e.Kind == "worker" {
			n.cmd(h.Token, fmt.Sprintf(`{"op":"stop","ids":[%d]}`, e.ID), 200)
			if worker.ID == 0 {
				worker = e
			}
		}
	}
	before := n.get(h.Token).Game.Ore
	n.cmd(h.Token, fmt.Sprintf(`{"op":"train","kind":"scout","ids":[%d]}`, hq.ID), 409)
	if n.get(h.Token).Game.Ore != before {
		t.Fatal("HQ combat order charged")
	}
	spec := rules.Sites["forge"]["yard"]
	var bx, by float64
	siteOK := func(x, y float64) bool {
		for j := int(y) - 3; j <= int(y)+3; j++ {
			for i := int(x) - 3; i <= int(x)+3; i++ {
				if i < 1 || j < 1 || i >= v.Game.W-1 || j >= v.Game.H-1 || v.Game.Fog[i+j*v.Game.W] != '2' || v.Game.Terrain[i+j*v.Game.W] != '.' {
					return false
				}
			}
		}
		for _, e := range v.Game.Entities {
			if e.HP <= 0 {
				continue
			}
			r := rules.Kinds[e.Kind].Radius
			if math.Hypot(x-e.X, y-e.Y) < spec.Radius+.18+r+.45 {
				return false
			}
		}
		return true
	}
	for dy := -6; dy <= 6 && bx == 0; dy++ {
		for dx := -6; dx <= 6; dx++ {
			x := math.Floor(hq.X) + .5 + float64(dx)
			y := math.Floor(hq.Y) + .5 + float64(dy)
			if siteOK(x, y) {
				bx, by = x, y
				break
			}
		}
	}
	if bx == 0 || worker.ID == 0 {
		t.Fatal("no legal test Yard placement")
	}
	n.cmd(h.Token, fmt.Sprintf(`{"op":"build","kind":"yard","ids":[%d],"x":%g,"y":%g}`, worker.ID, bx, by), 200)
	if n.get(h.Token).Game.Ore != before-spec.Cost {
		t.Fatal("yard debit wrong")
	}
	var yard sim.Entity
	for i := 0; i < 350; i++ {
		n.h.advance(time.Now())
		yard = own(n.get(h.Token), "yard")
		if yard.ID != 0 && yard.Build >= 1 {
			break
		}
	}
	if yard.Build < 1 {
		t.Fatal("paid yard not ready")
	}
	before = n.get(h.Token).Game.Ore
	n.cmd(h.Token, fmt.Sprintf(`{"op":"train","kind":"heavy","ids":[%d]}`, yard.ID), 409)
	if n.get(h.Token).Game.Ore != before {
		t.Fatal("gated heavy charged")
	}
	n.cmd(h.Token, fmt.Sprintf(`{"op":"train","kind":"scout","ids":[%d]}`, yard.ID), 200)
	cost := rules.Rosters["forge"]["scout"].Cost
	if n.get(h.Token).Game.Ore != before-cost {
		t.Fatal("scout purchase debit")
	}
	var a sim.Entity
	for i := 0; i < 180; i++ {
		n.h.advance(time.Now())
		a = own(n.get(h.Token), "scout")
		if a.ID != 0 {
			break
		}
	}
	if a.ID == 0 {
		t.Fatal("paid scout did not produce")
	}
	v = n.get(h.Token)
	var x, y float64
	for dy := -8; dy <= 8 && x == 0; dy++ {
		for dx := -8; dx <= 8; dx++ {
			xx, yy := math.Floor(a.X)+.5+float64(dx), math.Floor(a.Y)+.5+float64(dy)
			if xx < 1 || yy < 1 || xx >= 153 || yy >= 153 || math.Hypot(xx-a.X, yy-a.Y) < 4 {
				continue
			}
			i := int(yy)*v.Game.W + int(xx)
			if v.Game.Terrain[i] == '.' && v.Game.Fog[i] == '2' {
				x, y = xx, yy
				break
			}
		}
	}
	if x == 0 {
		t.Fatal("no known destination")
	}
	n.cmd(h.Token, fmt.Sprintf(`{"op":"move","ids":[%d],"x":%g,"y":%g}`, a.ID, x, y), 200)
	for i := 0; i < 30; i++ {
		n.h.advance(time.Now())
	}
	moved := own(n.get(h.Token), "scout")
	if math.Hypot(moved.X-a.X, moved.Y-a.Y) < .5 {
		t.Fatal("paid scout didn't move")
	}
	n.cmd(h.Token, fmt.Sprintf(`{"op":"hold","ids":[%d]}`, a.ID), 200)
	for i := 0; i < 12; i++ {
		n.h.advance(time.Now())
	}
	held := own(n.get(h.Token), "scout")
	if held.X != moved.X || held.Y != moved.Y || held.Action != "hold" {
		t.Fatalf("hold mismatch %+v", held)
	}
	t.Logf("4 real seats Dams; HQ combat and missing-lab heavy reject no debit; true Yard scout −%d salt %d, move (%.2f,%.2f)->(%.2f,%.2f), hold stable", cost, a.ID, a.X, a.Y, moved.X, moved.Y)
}

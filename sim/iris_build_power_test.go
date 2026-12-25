package sim

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"
)

func irisTestWorkers(g *Game, id int) []*actor {
	var out []*actor
	for _, e := range g.actors {
		if e.Owner == id && irisConstructionWorker(e) {
			out = append(out, e)
		}
	}
	return out
}

func irisTestClose(t *testing.T, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-10 {
		t.Fatalf("progress/share %.12f != %.12f", got, want)
	}
}

// Synthetic setup of physical foundations isolates the allocation arithmetic.
// A separate test below goes through actual paid commands, real production,
// cancellation and recovery. No complete-match or duration experiment.
func TestIrisBuildPowerExactShares(t *testing.T) {
	for _, c := range []struct{ workers, sites int }{{3, 1}, {1, 1}, {1, 2}, {1, 3}, {2, 3}, {3, 3}, {0, 3}} {
		t.Run(fmt.Sprintf("%dworkers_%dsites", c.workers, c.sites), func(t *testing.T) {
			g := irisMatch(t)
			p := g.byPlayer[1]
			ws := irisTestWorkers(g, p.ID)
			for _, w := range ws[c.workers:] {
				w.HP = 0
			}
			var founders []*actor
			var positions []vec
			for range c.sites {
				q := fieldSite(t, g, p, "depot", positions...)
				positions = append(positions, q)
				e := g.createAt(p.ID, "depot", q, false)
				e.started = true
				founders = append(founders, e)
			}
			// A moving worker contributes exactly the same share as an idle one.
			if c.workers > 0 {
				w := ws[0]
				fieldCmd(t, g, p.ID, fieldMove(pos(w).add(vec{0, .8}), false, w.ID))
			}
			want := IrisConstructionState{Workers: c.workers, Sites: c.sites}
			if got := g.View(p.ID).IrisConstruction; got == nil || *got != want {
				t.Fatal("private exact counts", got, want)
			}
			if got := g.irisConstructionSnapshot()[p.ID]; got != want {
				t.Fatal("authoritative allocation counts", got, want)
			}
			share := math.Min(1, float64(c.workers)/float64(c.sites))
			for range 9 {
				g.Step()
			}
			for _, e := range founders {
				progress := 9 * share / (e.spec.Seconds * Hz)
				irisTestClose(t, e.Build, progress)
				if e.HP != e.MaxHP/5+int(progress*float64(e.MaxHP-e.MaxHP/5)+1e-8) || e.Shield != e.spec.Shield/5+int(progress*float64(e.spec.Shield-e.spec.Shield/5)+1e-8) {
					t.Fatal("fractional progress lost HP or shield remainder", e.Build, e.HP, e.Shield)
				}
			}
			t.Logf("%d/%d share %.9f, nine increments %.9f per foundation, exact HP/shield", c.workers, c.sites, share, founders[0].Build)
		})
	}
}

// Place the test worker at a legal observed interaction-ring point before
// sending a real build command. Position setup is not a travel measurement.
func irisPlacePaidFoundation(t *testing.T, g *Game, p *playerState, w *actor, q vec, kind string) *actor {
	t.Helper()
	s := g.spec(p, kind)
	// reserveBuild has always snapped the requested point to its cell
	// centre. Authored homes are already half-cell centres, so fieldSite's
	// legacy +.5 offsets no longer land on the actual paid foundation.
	// Align the position-only fixture BEFORE placing its worker and keep the
	// real command's placement/price, release and ledger assertions unchanged.
	requested := q
	q = g.world.center(g.world.cell(q))
	r := s.Radius + .18
	if !g.siteInSight(p, q, r) || !g.clearAt(q, r, 0, true) ||
		!g.world.flatFoundation(q, r) || !g.world.buildTerrainFits(q, r) ||
		g.openKnownApproaches(p, q, s.Radius) < 2 {
		t.Fatal("snapped fixture must still be a legal observed foundation", requested, q)
	}
	t.Logf("paid fixture requested %v, authoritative grid centre %v", requested, q)
	inner := s.Radius + .18 + w.spec.Radius
	outer := interactionRange(w, &actor{spec: s})
	found := false
	for j := range 24 {
		a := float64(j) * 2 * math.Pi / 24
		stand := q.add(vec{math.Cos(a), math.Sin(a)}.scale((inner + outer) / 2))
		if !g.clearAt(stand, w.spec.Radius, w.ID, false) || !g.world.clearRay(g.world.cell(stand), g.world.cell(q)) {
			continue
		}
		w.X, w.Y = stand.x, stand.y
		found = true
		break
	}
	if !found {
		t.Fatal("fixture needs legal interaction ring", q)
	}
	g.fillBuckets()
	g.reveal()
	before, spent := p.ore, p.spent
	cmd := fieldBuild(kind, q, false, w.ID)
	fieldCmd(t, g, p.ID, cmd)
	plan := g.buildPlans[w.ord.target]
	if plan == nil || plan.site != q {
		t.Fatal("real paid plan did not use authoritative grid centre", plan, q)
	}
	if p.ore != before-s.Cost || p.spent != spent+s.Cost || findOwnedSite(g, p.ID, kind, q) != nil {
		t.Fatal("reservation must pay once without creating a physical site")
	}
	// Repeated request cannot increase demand until actual foundation and
	// cannot charge twice. No simulated time passes between commands.
	reserved := g.View(p.ID).IrisConstruction.Sites
	fieldCmd(t, g, p.ID, cmd)
	if p.ore != before-s.Cost || g.View(p.ID).IrisConstruction.Sites != reserved {
		t.Fatal("duplicate plan debited/consumed power")
	}
	g.stepBuildPlan(w)
	e := findOwnedSite(g, p.ID, kind, q)
	if e == nil || !e.paidFoundation || e.paidBuildCost != s.Cost || e.Build != 0 || w.ord.kind == "build" || w.ord.kind == "build-plan" || g.alive(w.ID) == nil || g.View(p.ID).IrisConstruction.Sites != reserved+1 {
		t.Fatal("physical placement or release incorrect", e, w.ord.kind)
	}
	return e
}

func TestIrisBuildPowerPaidCancellationAndRecovery(t *testing.T) {
	g := irisMatch(t)
	p := g.byPlayer[1]
	ws := irisTestWorkers(g, p.ID)
	w := ws[0]
	// Earn the three actual deposits and later replacement from the ordinary
	// starting Siphon; no resource injection, no full-match timing claim.
	if !fieldAdvance(g, 350, func() bool { return p.ore >= 3*g.spec(p, "depot").Cost+g.spec(p, "worker").Cost }) {
		t.Fatal("real start did not earn paid fixtures")
	}
	var sites []*actor
	var positions []vec
	for range 3 {
		q := fieldSite(t, g, p, "depot", positions...)
		positions = append(positions, q)
		sites = append(sites, irisPlacePaidFoundation(t, g, p, w, q, "depot"))
	}
	// Explicit death fixture leaves one actual paid builder alive.
	ws[1].HP, ws[2].HP = 0, 0
	g.removeDead()
	// The first site's final fraction is smaller than its 1/3 share. The
	// other projects must not re-divide the unused share during that tick.
	first, second, third := sites[0], sites[1], sites[2]
	first.Build = 1 - 1/(6*first.spec.Seconds*Hz)
	g.Step()
	if first.Build != 1 {
		t.Fatal("first paid site did not finish in one shared tick")
	}
	irisTestClose(t, second.Build, 1/(3*second.spec.Seconds*Hz))
	irisTestClose(t, third.Build, 1/(3*third.spec.Seconds*Hz))
	prev := second.Build
	g.Step()
	irisTestClose(t, second.Build-prev, 1/(2*second.spec.Seconds*Hz))
	before := p.ore
	fieldCmd(t, g, p.ID, Command{Op: "cancel", IDs: []int{third.ID}})
	if p.ore != before+56 || g.View(p.ID).IrisConstruction.Sites != 1 {
		t.Fatal("paid cancellation changed price/refund or retained demand")
	}
	prev = second.Build
	g.Step()
	irisTestClose(t, second.Build-prev, 1/(second.spec.Seconds*Hz))
	// No more workers: that same paid site pauses exactly, retaining all
	// progress and HP/Shield remainders. A normal HQ queue replaces one.
	w.HP = 0
	g.removeDead()
	h := g.alive(p.hq)
	progress, hp, shield, hpf, sf := second.Build, second.HP, second.Shield, second.buildHP, second.buildShield
	for range 3 {
		g.Step()
	}
	if second.Build != progress || second.HP != hp || second.Shield != shield || second.buildHP != hpf || second.buildShield != sf {
		t.Fatal("zero-worker construction advanced or lost progress")
	}
	if c := g.View(p.ID).IrisConstruction; c == nil || *c != (IrisConstructionState{Workers: 0, Sites: 1}) {
		t.Fatal("zero status", c)
	}
	before = p.ore
	fieldCmd(t, g, p.ID, Command{Op: "train", IDs: []int{h.ID}, Kind: "worker"})
	if p.ore != before-50 {
		t.Fatal("normal replacement must pay 50")
	}
	// Old exact ten-second training rule: no completion before maximal
	// queue step, no paid-site progress until a real worker exists.
	for range 99 {
		g.Step()
		if second.Build != progress {
			t.Fatal("queued worker counted before it exists")
		}
	}
	g.Step()
	if len(irisTestWorkers(g, p.ID)) != 1 {
		t.Fatal("real replacement worker not produced")
	}
	irisTestClose(t, second.Build-progress, 1/(second.spec.Seconds*Hz))
	if p.ore != 180+p.mined-p.spent+p.refunded+p.reserveGrant {
		t.Fatal("paid ledger mismatch")
	}
	t.Log("actual earned salt, same Tkach three paid foundations and releases, 1/3 held through completion tick then 1/2, refund56 then full share; death freezes exact HP/shield and fractional progress; normal paid50 worker resumes on completion")
}

func TestIrisBuildPowerSiphonAndPrivateCounts(t *testing.T) {
	g := New(Config{Seed: 17, Expanded: true, Map: "dams", Mode: "teams", Objective: "elimination", Players: []Player{{ID: 1, Team: 1, Faction: "prism"}, {ID: 2, Team: 1, Faction: "prism"}, {ID: 3, Team: 2, Faction: "forge"}, {ID: 4, Team: 2, Faction: "drift"}}})
	p := g.byPlayer[1]
	h := g.alive(p.hq)
	// A paid Siphon is a separate actual local order, not a physical
	// ordinary construction load. Freeze an ordinary site without workers.
	v := g.nearestSiphon(p, h, g.localCluster(h))
	if v == nil {
		t.Fatal("fixture requires local free vein")
	}
	fieldCmd(t, g, p.ID, Command{Op: "train", IDs: []int{h.ID}, Kind: siphonKind, Target: v.ID})
	var siphon *actor
	for _, e := range irisStructures(g, p.ID, siphonKind) {
		if e.Build < 1 {
			siphon = e
		}
	}
	if siphon == nil || siphon.paidBuildCost != 100 || g.View(p.ID).IrisConstruction.Sites != 0 {
		t.Fatal("Siphon counted as regular site")
	}
	w := firstActor(g, p.ID, "worker")
	q := fieldSite(t, g, p, "depot")
	b := irisPlacePaidFoundation(t, g, p, w, q, "depot")
	foeBefore := g.View(3)
	for _, w := range irisTestWorkers(g, p.ID) {
		w.HP = 0
	}
	// No fresh reveal/tick: counterfactual hidden owner workers changed,
	// opposing private view remains exactly the same.
	if !reflect.DeepEqual(foeBefore, g.View(3)) {
		t.Fatal("hidden Iris capacity leaked to enemy")
	}
	if own, ally := g.View(1).IrisConstruction, g.View(2).IrisConstruction; own == nil || *own != (IrisConstructionState{Workers: 0, Sites: 1}) || ally == nil || *ally != (IrisConstructionState{Workers: 3, Sites: 0}) {
		t.Fatal("owner/allied Iris counts mixed", own, ally)
	}
	for _, id := range []int{0, 3, 4} {
		state := g.View(id)
		raw, _ := json.Marshal(state)
		if state.IrisConstruction != nil || strings.Contains(string(raw), "irisConstruction") {
			t.Fatal("non-Iris/spectator status leaked", id)
		}
	}
	g.Step()
	if b.Build != 0 {
		t.Fatal("ordinary paid site should be frozen")
	}
	irisTestClose(t, siphon.Build, 1.0/(14*Hz))
	// Near-finished frozen physical site must remain cancelable/unfinished
	// in the existing .999 HUD and command gate, not rounded to ready.
	b.Build = .9995
	view := g.View(p.ID)
	var shown Entity
	for _, e := range view.Entities {
		if e.ID == b.ID {
			shown = e
		}
	}
	if shown.Build >= .999 || view.IrisConstruction.Sites != 1 {
		t.Fatal("frozen nearly-complete site appeared ready", shown.Build, view.IrisConstruction)
	}
	// Separate synthetic restoration for the exact wire boundary. The
	// real paid HQ restoration is already covered by the preceding test.
	g.createAt(p.ID, "worker", g.freeSpot(p.home.add(vec{0, 2}), "worker", 0, false), true)
	g.Step()
	view = g.View(p.ID)
	for _, e := range view.Entities {
		if e.ID == b.ID {
			shown = e
		}
	}
	if b.Build != 1 || shown.Build != 1 || view.IrisConstruction.Sites != 0 {
		t.Fatal("actual completion transition not visible", b.Build, shown.Build, view.IrisConstruction)
	}
	irisTestClose(t, siphon.Build, 2.0/(14*Hz))
	classic := New(Config{Seed: 17, Map: "dams", Mode: "teams", Players: []Player{{ID: 1, Team: 1, Faction: "prism"}, {ID: 2, Team: 2, Faction: "forge"}}})
	if classic.View(1).IrisConstruction != nil {
		t.Fatal("Classic published new data")
	}
	p.out = true
	if g.View(1).IrisConstruction != nil {
		t.Fatal("eliminated spectator retains operational status")
	}
	t.Log("paid Siphon unaffected even at zero live Tkach; same-race ally has only own counts, hidden counterfactual opponent View exact, Classic/spectator omit field")
}

func TestIrisBuildPowerHomeTowerException(t *testing.T) {
	g := irisMatch(t)
	p := g.byPlayer[1]
	home := pos(g.alive(p.hq))
	q := g.world.center(g.world.cell(home.add(vec{0, 4})))
	fixtureOpenPatch(g, q, 8)
	// Hypothetical combat scene, not a match: visible enemy near home and
	// two physical ordinary foundations; one live Tkach supplies half each.
	g.createAt(2, "scout", home.add(vec{2, 3}), true)
	tower := g.createAt(p.ID, "tower", q, false)
	tower.started = true
	depot := g.createAt(p.ID, "depot", q.add(vec{3, 0}), false)
	depot.started = true
	ws := irisTestWorkers(g, p.ID)
	ws[1].HP, ws[2].HP = 0, 0
	g.tick++
	g.fillBuckets()
	g.reveal()
	if !g.localDefenceBuild(tower) {
		t.Fatal("fixture did not establish old visible home threat")
	}
	power := g.irisConstructionSnapshot()[p.ID].share()
	irisTestClose(t, power, .5)
	g.stepBuildWithPower(tower, power)
	g.stepBuildWithPower(depot, power)
	irisTestClose(t, tower.Build, homeTowerWorkRate*.5/(tower.spec.Seconds*Hz))
	irisTestClose(t, depot.Build, .5/(depot.spec.Seconds*Hz))
	t.Log("old home threat 3.2 multiplier preserved, Iris power independently .5 for both sites")
}

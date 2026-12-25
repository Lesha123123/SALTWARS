package sim

import (
	"math"
	"testing"
)

func stage3Scene(t *testing.T) (*Game, vec) {
	t.Helper()
	g := New(liveBoard("dams", 4))
	// Known flat synthetic fixture away from bases; no actual paid match claim.
	q := g.world.middle().add(vec{0, -18})
	fixtureOpenPatch(g, q, 16)
	for _, e := range g.actors {
		if e.Kind == "worker" {
			setOrder(e, "hold", pos(e), 0)
		}
	}
	return g, q
}
func stage3Refresh(g *Game) { g.fillBuckets(); g.reveal() }
func TestStage3SightOracle(t *testing.T) {
	g, q := stage3Scene(t)
	rules := StandardRules()
	for i, f := range []string{"forge", "drift", "prism", "bastion"} {
		p := g.byPlayer[i+1]
		for _, kind := range []string{"worker", "hq", "yard", "depot", "tower", "guard", "heavy", "scout", "lab"} {
			a := g.createAt(p.ID, kind, q, true)
			want := 10
			if kind == "scout" {
				want = 12
				if f == "prism" {
					want = 14
				}
			}
			if got := g.sightRadius(p, a, -1); got != want {
				t.Fatalf("%s:%s got %d want%d", f, kind, got, want)
			}
			s, ok := rules.Rosters[f][kind]
			if !ok {
				s = rules.Sites[f][kind]
			}
			if s.StandardSight != want {
				t.Fatalf("HUD API %s:%s got %d want%d", f, kind, s.StandardSight, want)
			}
			a.Build = .3
			unfinished := constructionSight
			if a.spec.Speed > 0 {
				unfinished = 0
			}
			if got := g.sightRadius(p, a, 0); got != unfinished {
				t.Fatalf("unfinished %s sight %d", kind, got)
			}
		}
	}
	p := g.byPlayer[3]
	a := g.createAt(p.ID, "observer", q, true)
	if g.sightRadius(p, a, -1) != 10 {
		t.Fatal("moving Eye")
	}
	a.still = 2 * Hz
	if g.sightRadius(p, a, -1) != 13 {
		t.Fatal("stationary Eye")
	}
	p.research.complete = true
	if g.sightRadius(p, a, -1) != 15 {
		t.Fatal("researched stationary Eye")
	}
	a.still = 0
	if g.sightRadius(p, a, -1) != 11 {
		t.Fatal("researched moving Eye")
	}
	lab := g.createAt(2, "lab", q, true)
	if g.sightRadius(g.byPlayer[2], lab, -1) != 10 || g.sightRadius(g.byPlayer[2], lab, 0) != 13 {
		t.Fatal("Podslushka pulse")
	}
	lab.Moving = true
	if g.sightRadius(g.byPlayer[2], lab, 0) != 10 {
		t.Fatal("moving lab pulsed")
	}
	cfg := liveBoard("dams", 4)
	cfg.Expanded = false
	classic := New(cfg)
	cp := classic.byPlayer[1]
	a = classic.createAt(cp.ID, "worker", cp.home, true)
	if classic.sightRadius(cp, a, -1) != int(a.spec.Sight) {
		t.Fatal("Classic sight changed")
	}
}
func TestStage3AutoThresholdNoRadiusOrTeamSightLeak(t *testing.T) {
	g, q := stage3Scene(t)
	e := g.createAt(1, "scout", q, true)
	target := g.createAt(2, "hq", q.add(vec{2.46, 0}), true)
	stage3Refresh(g)
	if got := g.autoPursuitRadius(e); math.Abs(got-2.45) > 1e-8 {
		t.Fatalf("scout cap%g", got)
	}
	if g.autoEligible(e, target) || g.autoTarget(e, 0, false) == target {
		t.Fatal("big foundation radius expands automatic pursuit")
	}
	target.X = q.x + 2.44
	stage3Refresh(g)
	if g.autoTarget(e, 0, false) != target {
		t.Fatal("within scout cap not acquired")
	}
	for _, c := range []struct {
		owner int
		kind  string
		cap   float64
	}{{1, "heavy", 5}, {1, "bulwark", 5}, {2, "interceptor", 5}, {4, "borer", 5}, {2, "rocket", 6}, {3, "pulse", 3.8}, {3, "star", 4.3}, {2, "guard", 4.73}} {
		a := g.createAt(c.owner, c.kind, q, true)
		if math.Abs(g.autoPursuitRadius(a)-c.cap) > 1e-8 {
			t.Fatalf("%s cap %g want%g", c.kind, g.autoPursuitRadius(a), c.cap)
		}
		victimOwner := 2
		if g.team(c.owner) == g.team(2) {
			victimOwner = 1
		}
		victim := g.createAt(victimOwner, "hq", q.add(vec{c.cap + .01, 0}), true)
		stage3Refresh(g)
		if g.autoEligible(a, victim) {
			t.Fatalf("%s beyond %g acquired", c.kind, c.cap)
		}
		victim.X = q.x + c.cap - .01
		stage3Refresh(g)
		if !g.autoEligible(a, victim) {
			t.Fatalf("%s below%g rejected", c.kind, c.cap)
		}
		victim.HP = 0
		g.removeDead()
	}
	for _, kind := range []string{"worker", "suppressor", "tower"} {
		a := g.createAt(1, kind, q, true)
		if g.autoPursuitRadius(a) != 0 {
			t.Fatalf("%s pursuit", kind)
		}
	}
	// Strength of allied sight is not an acquisition radius extension.
	target.X = q.x + 8
	g.createAt(3, "scout", q.add(vec{7, 0}), true)
	stage3Refresh(g)
	if !g.canSee(g.byPlayer[1], target) || g.autoEligible(e, target) {
		t.Fatal("team sight leaked through own cap")
	}
	// Enemy center behind an actual known obstruction, visible by ally on other bank.
	target.X = q.x + 2.2
	cell := g.world.cell(q.add(vec{1, 0}))
	g.world.terrain[cell] = '#'
	clear(g.world.sightCache)
	g.createAt(3, "scout", q.add(vec{3, 0}), true)
	stage3Refresh(g)
	if !g.canSee(g.byPlayer[1], target) || g.autoEligible(e, target) {
		t.Fatal("team visibility ignored own line of sight")
	}
}
func TestStage3IdleMeleeHitsFromFiveAndReturns(t *testing.T) {
	g, q := stage3Scene(t)
	e := g.createAt(1, "heavy", q, true)
	b := g.createAt(2, "hq", q.add(vec{4.95, 0}), true)
	hp := b.HP
	stage3Refresh(g)
	if !fieldAdvance(g, 90, func() bool { return b.HP < hp }) {
		t.Fatalf("melee never reached target from 4.95; actual %g", distance(pos(e), pos(b)))
	}
	b.X = q.x + 12
	stage3Refresh(g)
	if !fieldAdvance(g, 120, func() bool { return distance(pos(e), q) < .2 && e.ord.watch == 0 && !e.ord.guardReturning }) {
		t.Fatalf("lost target did not return to guard anchor: %+v dist%g", e.ord, distance(pos(e), q))
	}
}
func TestStage3MoveHoldAssaultAndIdleOnlyHelp(t *testing.T) {
	g, q := stage3Scene(t)
	a := g.createAt(1, "guard", q, true)
	b := g.createAt(2, "hq", q.add(vec{4.1, 0}), true)
	helper := g.createAt(1, "guard", q.add(vec{.8, 1.3}), true)
	busy := g.createAt(1, "guard", q.add(vec{.8, -1.3}), true)
	held := g.createAt(1, "guard", q.add(vec{0, -2.5}), true)
	// Simulate explicit actual orders; source uses pre-movement attack.
	setOrder(a, "attack", pos(b), b.ID)
	setOrder(busy, "move", q.add(vec{-5, -1.3}), 0)
	setOrder(held, "hold", pos(held), 0)
	stage3Refresh(g)
	g.prepareIdleGuards(g.actors)
	if a.guardSeed != b.ID || helper.guardTarget != b.ID || busy.guardTarget != 0 || held.guardTarget != 0 {
		t.Fatal("not idle-only direct assistance")
	}
	// Busy ally normal Move remains no-auto shooting; Hold does not chase.
	g2, q2 := stage3Scene(t)
	mover := g2.createAt(1, "guard", q2, true)
	victim := g2.createAt(2, "hq", q2.add(vec{2.1, 0}), true)
	hp := victim.HP
	setOrder(mover, "move", q2.add(vec{-5, 0}), 0)
	stage3Refresh(g2)
	for i := 0; i < 8; i++ {
		g2.Step()
	}
	if victim.HP != hp {
		t.Fatal("ordinary movement fired")
	}
	setOrder(mover, "hold", pos(mover), 0)
	stand := pos(mover)
	for i := 0; i < 10; i++ {
		g2.Step()
	}
	if pos(mover) != stand {
		t.Fatal("hold chased")
	}
	// Separate assault must pause to engage and continue its original goal.
	g3, q3 := stage3Scene(t)
	scout := g3.createAt(1, "scout", q3, true)
	enemy := g3.createAt(2, "worker", q3.add(vec{2.3, 0}), true)
	enemy.spec.Damage = 0
	setOrder(enemy, "hold", pos(enemy), 0)
	goal := q3.add(vec{8, 0})
	setOrder(scout, "assault", goal, 0)
	stage3Refresh(g3)
	if !fieldAdvance(g3, 120, func() bool { return enemy.HP < enemy.MaxHP }) {
		t.Fatal("attack-move ignored acquired enemy")
	}
	enemy.HP = 0
	g3.removeDead()
	g3.reveal()
	if !fieldAdvance(g3, 150, func() bool { return distance(pos(scout), goal) < .25 }) {
		t.Fatal("assault failed to resume original destination")
	}
}

func TestStage3HelpSnapshotNoChain(t *testing.T) {
	g, q := stage3Scene(t)
	source := g.createAt(1, "guard", q, true)
	helper := g.createAt(1, "guard", q.add(vec{2, 0}), true)
	distant := g.createAt(1, "guard", q.add(vec{4.8, 0}), true)
	targetB := g.createAt(2, "hq", q.add(vec{2, 3}), true)
	targetA := g.createAt(2, "hq", q.add(vec{3.4, .4}), true)
	setOrder(source, "attack", pos(targetB), targetB.ID)
	stage3Refresh(g)
	if !g.autoEligible(distant, targetB) || g.autoTarget(helper, 0, false) != targetA || g.autoTarget(distant, 0, false) != targetA {
		t.Fatal("invalid chain fixture")
	}
	g.prepareIdleGuards(g.actors)
	// Direct helper changes to source's B, but distant helper (out of source
	// neighborhood) sees the intermediary's original A, not newly adopted B.
	if source.guardSeed != targetB.ID || helper.guardSeed != targetA.ID || helper.guardTarget != targetB.ID || distant.guardTarget != targetA.ID {
		t.Fatalf("transitive choice source%d helper%d/%d distant%d", source.guardSeed, helper.guardSeed, helper.guardTarget, distant.guardTarget)
	}
	old := helper.guardPoint
	targetB.X += 10
	if helper.guardPoint != old {
		t.Fatal("pre-movement coordinate not frozen")
	}
	stage3Refresh(g)
	g.prepareIdleGuards(g.actors)
	if helper.guardTarget == targetB.ID || source.guardSeed != 0 {
		t.Fatal("old contact persisted out of cap")
	}
}

func TestStage3ExportOracle(t *testing.T) {
	doc := Encyclopedia("stage3")
	rules := StandardRules()
	// Preserved accepted pre-loss data, checked independently of the helper.
	expected := map[string]float64{
		"forge:bulwark": 5, "forge:guard": 4.63, "forge:heavy": 5, "forge:scout": 2.45,
		"drift:guard": 4.73, "drift:heavy": 5, "drift:interceptor": 5, "drift:rocket": 6, "drift:scout": 2.45,
		"prism:guard": 4.6, "prism:heavy": 5, "prism:pulse": 3.8, "prism:scout": 2.45, "prism:star": 4.3,
		"bastion:borer": 5, "bastion:guard": 4.6, "bastion:heavy": 5, "bastion:scout": 2.45,
	}
	count := 0
	for _, e := range doc.Entries {
		if e.Faction == nil || e.Category != "unit" && e.Category != "building" {
			continue
		}
		f := *e.Faction
		s, ok := rules.Rosters[f][e.Key]
		if !ok {
			s = rules.Sites[f][e.Key]
		}
		cap := autoPursuit(e.Key, s, float64(s.StandardSight))
		if s.StandardSight > 0 && e.Stats["specSight"] != s.StandardSight {
			t.Fatalf("%s stale specSight %+v", e.ID, e.Stats)
		}
		if want, yes := expected[e.ID]; yes {
			count++
			actual, good := e.Stats["autoAggro"].(float64)
			if !good || math.Abs(actual-want) > 1e-8 || math.Abs(cap-want) > 1e-8 {
				t.Fatalf("%s pursuit oracle got%v want%g", e.ID, e.Stats["autoAggro"], want)
			}
		} else if e.Stats["autoAggro"] != nil {
			t.Fatalf("%s spurious pursuit", e.ID)
		}
	}
	if count != len(expected) {
		t.Fatalf("missing oracle records %d/%d", count, len(expected))
	}
}

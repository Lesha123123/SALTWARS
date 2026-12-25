package sim

import "testing"

func TestIntegratedIrisGrantAfterUnfinishedWeltsHullMoves(t *testing.T) {
	g, h, v, k := irisHiddenExpansion(t)
	p := g.byPlayer[1]
	// A ready allied observer supplies the legal existing sight only; the
	// unfinished mobile hull is the physical blocker, not a sight source.
	light := g.createAt(2, "observer", pos(v).add(vec{0, 4}), true)
	_ = light
	yard := g.createAt(2, "yard", pos(v).add(vec{6, 0}), true)
	r := siphonSpec.Radius + g.actorSpec(g.byPlayer[2], "scout").Radius
	near := pos(v).add(vec{r - .01, 0})
	goal := pos(v).add(vec{r + 1.25, 0})
	hull := g.createAt(2, "scout", near, false)
	hull.assemblyYard = yard.ID
	yard.queue = []training{{id: 1, kind: "scout", cost: 60, done: 1, ticks: 130, hullID: hull.ID, assemblyGoal: &goal}}
	setOrder(hull, "move", goal, 0)
	g.reveal()
	g.irisHQReady(h, false)
	g.reveal()
	if !g.iris.pending[k] || g.iris.granted[k] || g.iris.dirty {
		t.Fatal("blocked entitlement incorrectly resolved or polled")
	}
	if g.sightRadius(g.byPlayer[2], hull, g.tick) != 0 || !g.canSee(p, v) {
		t.Fatal("fixture vision not isolated")
	}
	// A non-crossing cell movement must never masquerade as this incomplete
	// allied hull providing new vision.
	g.wakeSiphonsMoved(hull, pos(v).add(vec{3, 0}), pos(v).add(vec{4, 0}), false)
	if g.iris.dirty {
		t.Fatal("unfinished hull supplied phantom sight wake")
	}
	before := len(irisStructures(g, 1, siphonKind))
	for i := 0; i < 20 && !g.iris.granted[k]; i++ {
		g.Step()
	}
	if !g.iris.granted[k] || g.iris.pending[k] || len(irisStructures(g, 1, siphonKind)) != before+1 || hull.Build >= 1 {
		t.Fatalf("moving unfinished hull did not free the pending entitlement; distance %.3f radius %.3f progress%.3f", distance(pos(hull), pos(v)), r, hull.Build)
	}
	if g.sightRadius(g.byPlayer[2], hull, g.tick) != 0 {
		t.Fatal("grant credited hull with sight")
	}
	t.Log("actual unfinished hull moved out of footprint; existing legal allied view granted exactly one new Siphon; no phantom sight")
}

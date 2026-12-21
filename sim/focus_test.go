package sim

import "testing"

func TestAutoFocusKeepsCloseThreat(t *testing.T) {
	g := newDuels(3)
	q := g.world.middle()
	fixtureOpenPatch(g, q, 8)
	e := g.createAt(2, "guard", q, true)
	a := g.createAt(7, "guard", q.add(vec{2, 0}), true)
	b := g.createAt(7, "guard", q.add(vec{0, 2.1}), true)
	g.fillBuckets()
	g.reveal()
	if !g.idleFire(e) || e.autoFocus != a.ID {
		t.Fatal("wrong first target")
	}
	b.Y -= .2
	g.fillBuckets()
	g.refreshSight()
	if g.bestEnemy(e, e.spec.Range) != a {
		t.Fatal("small distance change broke lock")
	}
	a.X += 3
	g.fillBuckets()
	g.refreshSight()
	if g.bestEnemy(e, e.spec.Range) != b {
		t.Fatal("followed target out of reach")
	}
	a.X -= 3
	g.fillBuckets()
	g.refreshSight()
	setOrder(e, "hold", vec{}, 0)
	if g.bestEnemy(e, e.spec.Range) != b {
		t.Fatal("fresh order kept stale preference")
	}
}
func TestAssaultDropsRetreatingThreat(t *testing.T) {
	g := newDuels(7)
	q := g.world.middle()
	fixtureOpenPatch(g, q, 8)
	e := g.createAt(2, "guard", q, true)
	far := g.createAt(7, "guard", q.add(vec{4.3, 0}), true)
	near := g.createAt(7, "guard", q.add(vec{0, 2}), true)
	g.fillBuckets()
	g.reveal()
	setOrder(e, "assault", q.add(vec{6, 0}), 0)
	e.ord.watch = far.ID
	e.ord.anchor = q
	e.ord.chaseTicks = 2
	g.prepareAssault(e)
	if e.ord.watch != near.ID || !e.contactReady {
		t.Fatal("assault missed visible threat in range")
	}
}

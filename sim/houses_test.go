package sim

import "testing"

func houseGame(f string) (*Game, *playerState, vec) {
	g := New(Config{Players: []Player{{ID: 1, Team: 1, Faction: f}, {ID: 2, Team: 2, Faction: "forge"}}, Map: "ring", Minutes: 10, Seed: 23})
	p := g.byPlayer[1]
	p.ore = 7000
	m := g.world.middle().add(vec{6, 4})
	fixtureOpenPatch(g, m, 10)
	return g, p, m
}
func TestSites350(t *testing.T) {
	for f, ls := range labels {
		g, p, q := houseGame(f)
		for i, k := range sites {
			if g.spec(p, k).Name != ls[i] {
				t.Fatal(f, k)
			}
		}
		yard := g.createAt(1, "yard", q, true)
		g.createAt(1, "lab", q.add(vec{0, 3}), true)
		g.reveal()
		for _, k := range recruits[f] {
			if err := g.Command(1, Command{Op: "train", Kind: k, IDs: []int{yard.ID}}); err != nil {
				t.Fatal(k, err)
			}
		}
		if len(recruits[f]) > 0 {
			steps(g, 340)
			for _, k := range recruits[f] {
				if firstActor(g, 1, k) == nil {
					t.Fatal(k)
				}
			}
		}
		if g.Command(2, Command{Op: "special", IDs: []int{yard.ID}, Kind: "line"}) == nil {
			t.Fatal("foreign upgrade")
		}
	}
}
func TestEvolve350(t *testing.T) {
	for k, options := range choices {
		for _, mod := range options {
			g, p, q := houseGame("bastion")
			target := g.createAt(1, k, q, true)
			cmd := Command{Op: "special", IDs: []int{target.ID}, Kind: mod}
			if g.Command(1, cmd) == nil {
				t.Fatal("no lab")
			}
			g.createAt(1, "lab", q.add(vec{3, 0}), true)
			if g.Command(1, cmd) != nil || target.Morph != 12 || p.ore != 6915 || g.Command(1, cmd) == nil {
				t.Fatal(mod)
			}
			steps(g, 119)
			if target.Morph != 1 {
				t.Fatal(mod, "early")
			}
			g.Step()
			if target.Morph != 0 || target.Mod != mod || g.Command(1, cmd) == nil {
				t.Fatal(mod, "not final")
			}
		}
	}
}
func TestGrow350(t *testing.T) {
	g, p, q := houseGame("bastion")
	b := g.createAt(1, "node", q, true)
	block := g.world.cell(q.add(vec{1, 0}))
	g.world.terrain[block] = '#'
	for i := 0; i < 30; i++ {
		g.grow(p)
	}
	if p.slime[block] != 0 || !g.slimy(p, q.add(vec{6, 0})) {
		t.Fatal("flood")
	}
	b.HP = 0
	for i := 0; i < 14; i++ {
		g.grow(p)
	}
	if g.slimy(p, q) {
		t.Fatal("orphaned")
	}
}
func TestMove350(t *testing.T) {
	g, _, q := houseGame("drift")
	b := g.createAt(1, "node", q, true)
	g.reveal()
	goal := q.add(vec{2, 0})
	cmd := Command{Op: "relocate", IDs: []int{b.ID}, X: goal.x, Y: goal.y}
	if err := g.Command(1, cmd); err != nil {
		t.Fatal(err)
	}
	steps(g, 16)
	if b.Moving || distance(goal, pos(b)) > .01 {
		t.Fatal("move")
	}
}
func TestPerks350(t *testing.T) {
	for _, f := range []string{"forge", "prism", "bastion", "drift"} {
		g, _, q := houseGame(f)
		b := g.createAt(1, "node", q, false)
		w := firstActor(g, 1, "worker")
		w.X, w.Y = q.x-1, q.y
		w.ord = order{kind: "build", target: b.ID}
		hp := w.HP
		g.stepBuild(b)
		if b.Build == 0 || (w.ord.kind == "build") != (f == "forge") {
			t.Fatal(f, "construction")
		}
		if f == "bastion" && hp-w.HP != 16 {
			t.Fatal("cost")
		}
		b.Build = 1
		w.HP -= 15
		w.Shield = 0
		lab := g.createAt(1, "lab", q.add(vec{3, 0}), true)
		g.tick = 10
		g.stepSites()
		if f == "drift" && w.haste <= g.tick || f == "prism" && (!lab.Linked || w.Shield == 0) || f == "forge" && w.HP != hp-12 {
			t.Fatal(f, "bonus")
		}
	}
}
func TestRemains350(t *testing.T) {
	for _, k := range sites {
		g, _, q := houseGame("bastion")
		b := g.createAt(1, k, q, true)
		b.queue = []training{{kind: "heavy"}}
		w := g.createAt(1, "guard", q.add(vec{1, 0}), true)
		w.HP = 10
		g.resolveDamage(firstActor(g, 2, "hq"), b, 5000)
		switch k {
		case "hq", "depot", "tower":
			if len(g.zones) == 0 {
				t.Fatal(k)
			}
		case "lab":
			if w.fury == 0 {
				t.Fatal(k)
			}
		case "node":
			if w.HP == 10 {
				t.Fatal(k)
			}
		case "yard":
			if firstActor(g, 1, "heavy") == nil {
				t.Fatal(k)
			}
		}
	}
}
func TestManufacturing350(t *testing.T) {
	for _, f := range []string{"forge", "prism"} {
		g, p, q := houseGame(f)
		y := g.createAt(1, "yard", q, true)
		lab := g.createAt(1, "lab", q.add(vec{5, 0}), true)
		g.reveal()
		target, k := y, "armor"
		if f == "prism" {
			target = lab
			k = "gate"
		}
		err := g.Command(1, Command{Op: "special", Kind: k, IDs: []int{target.ID}})
		if err != nil {
			t.Fatal(err)
		}
		if err := g.Command(1, Command{Op: "train", IDs: []int{y.ID}, Kind: "guard"}); err != nil {
			t.Fatal(err)
		}
		steps(g, 100)
		u := firstActor(g, 1, "guard")
		if u == nil {
			t.Fatal(f, "missing guard")
		}
		if f == "forge" && u.MaxHP <= g.spec(p, "guard").HP {
			t.Fatal("no armor")
		}
		if f == "prism" && distance(pos(u), pos(lab)) > 2.5 {
			t.Fatal("gate not used")
		}
	}
}
func TestHiddenSlime350(t *testing.T) {
	g, p, _ := houseGame("bastion")
	g.grow(p)
	g.reveal()
	if g.View(1).Field == "" || g.View(2).Field != "" {
		t.Fatal("fog leaked or missing")
	}
}

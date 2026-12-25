package sim

import "testing"

func TestMineAgainstBots(t *testing.T) {
	for _, id := range []string{"ring", "delta", "dams", "quarry", "reservoir"} {
		for i, f := range []string{"forge", "drift", "prism", "bastion"} {
			c := liveBoard(id, 2)
			c.Players[0].Faction = f
			c.Players[1].Bot = true
			c.Seed = int64(i)
			g := New(c)
			for _, e := range g.solids {
				if e.Kind == "ore" && !g.world.terrainFits(pos(e), e.spec.Radius) {
					t.Fatalf("%s bad vein %v", id, pos(e))
				}
			}
			steps(g, 450)
			for _, p := range g.players {
				if p.mined < 36 {
					t.Errorf("%s %s seat %d: mined %d", id, f, p.ID, p.mined)
				}
			}
			if f == "prism" {
				// Standard Iris works with a real Siphon; Tkach workers must
				// never mine or deliver even when their opponent is a bot.
				var credited bool
				for _, u := range g.actors {
					if u.Owner != 1 {
						continue
					}
					if u.Kind == siphonKind && u.delivered > 0 {
						credited = true
					}
					if u.Kind == "worker" && (u.delivered != 0 || u.cargo != 0 || u.ord.kind == "mine" || u.ord.kind == "mine-once" || u.ord.kind == "deliver") {
						t.Errorf("%s Iris worker used retired mining route", id)
					}
				}
				if !credited {
					t.Errorf("%s Iris did not credit salt from a Siphon", id)
				}
			} else {
				for _, u := range g.actors {
					if u.Kind == "worker" && u.Owner == 1 && u.delivered == 0 {
						t.Errorf("%s %s stuck %v %v", id, f, pos(u), u.ord)
					}
				}
			}
		}
	}
}
func TestNewHQ(t *testing.T) {
	g := New(liveBoard("ring", 2))
	p := g.byPlayer[1]
	p.ore = 1000
	cmd := Command{Op: "build", IDs: mineWorkers(g, 1), Kind: "hq", X: p.home.x - 4, Y: p.home.y - 3}
	if err := g.Command(1, cmd); err != nil {
		t.Fatal(err)
	}
	// Standard pays 300 once but creates no physical building until
	// an actual worker reaches the selected cell. Preserve the test of
	// surviving an HQ loss while its replacement is only a foundation.
	if p.ore != 700 {
		t.Fatal(p.ore)
	}
	q := g.world.center(g.world.cell(vec{cmd.X, cmd.Y}))
	if findOwnedSite(g, p.ID, "hq", q) != nil {
		t.Fatal("instant foundation")
	}
	if !fieldAdvance(g, 240, func() bool { return findOwnedSite(g, p.ID, "hq", q) != nil }) {
		t.Fatal("replacement never became a real foundation")
	}
	b := findOwnedSite(g, p.ID, "hq", q)
	if b.Build >= 1 || b.paidBuildCost != 300 {
		t.Fatal("not a paid unfinished replacement", b.Build, b.paidBuildCost)
	}
	g.alive(p.hq).HP = 0
	g.Step()
	if p.out || p.exposeAt == 0 {
		t.Fatal("foundation should keep seat alive")
	}
	steps(g, 450)
	if p.hq != b.ID || b.Build != 1 || p.exposeAt != 0 || p.out {
		t.Fatal("new HQ", b.Build, p.hq, b.ID)
	}
}
func TestSquad(t *testing.T) {
	g := New(liveBoard("ring", 2))
	h := g.byPlayer[1].home
	for i := range g.world.terrain {
		g.world.terrain[i] = '.'
	}
	u := g.createAt(1, "bulwark", h.add(vec{0, 3}), true)
	r := g.createAt(1, "guard", h.add(vec{-1, 3}), true)
	m := g.createAt(1, "repairer", h.add(vec{-2, 3}), true)
	u.HP -= 30
	if err := g.Command(1, Command{Op: "assault", IDs: []int{r.ID, u.ID, m.ID}, X: h.x + 20, Y: h.y + 3}); err != nil {
		t.Fatal(err)
	}
	steps(g, 45)
	if m.X >= u.X || r.X >= u.X || u.X < h.x+4 || u.HP <= u.MaxHP-30 {
		t.Fatal(pos(u), pos(r), pos(m), u.HP)
	}
	tower := g.createAt(1, "tower", pos(u).add(vec{0, 3}), true)
	g.reveal()
	hp := r.HP
	for _, op := range []string{"attack", "force-fire"} {
		err := g.Command(1, Command{Op: op, IDs: []int{tower.ID}, Target: r.ID})
		if (op == "attack") != (err != nil) {
			t.Fatal(op, err)
		}
	}
	g.Step()
	if r.HP >= hp {
		t.Fatal("tower failed")
	}
	if err := g.Command(1, Command{Op: "stop", IDs: []int{tower.ID}}); err != nil {
		t.Fatal(err)
	}
}
func TestAutoEngage(t *testing.T) {
	g := New(liveBoard("ring", 2))
	p := g.byPlayer[1].home
	for i := range g.world.terrain {
		g.world.terrain[i] = '.'
	}
	a := g.createAt(1, "guard", p.add(vec{0, 4}), true)
	v := g.createAt(2, "worker", pos(a).add(vec{a.spec.Range + 1, 0}), true)
	g.reveal()
	steps(g, 14)
	if v.HP >= v.MaxHP {
		t.Fatal("idle guard did not engage")
	}
}

func TestCombatSupport(t *testing.T) {
	c := liveBoard("ring", 2)
	c.Players[0].Faction = "bastion"
	g := New(c)
	h := g.byPlayer[1].home
	for i := range g.world.terrain {
		g.world.terrain[i] = '.'
	}
	lead := g.createAt(1, "guard", h.add(vec{0, 4}), true)
	medic := g.createAt(1, "nurse", h.add(vec{-1, 4}), true)
	lead.HP -= 30
	lead.lastHit = 9
	if err := g.Command(1, Command{Op: "assault", IDs: []int{lead.ID, medic.ID}, X: h.x + 14, Y: h.y + 4}); err != nil {
		t.Fatal(err)
	}
	steps(g, 10)
	if medic.X >= lead.X || lead.HP < lead.MaxHP-26 {
		t.Fatal("combat healing", pos(lead), pos(medic), lead.HP)
	}
	threat := g.createAt(2, "guard", pos(lead).add(vec{2, 0}), true)
	tank := g.createAt(1, "heavy", pos(lead).add(vec{-.8, 0}), true)
	g.fillBuckets()
	g.reveal()
	if g.bestEnemy(threat, threat.spec.Range) != tank {
		t.Fatal("tank priority")
	}
}

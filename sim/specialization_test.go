package sim

import "testing"

func TestExpansionNeedsThirdDeposit(t *testing.T) {
	g := newDuels(0)
	p := g.byPlayer[2]
	p.Bot = true
	p.bot.strategy = "expand"
	p.bot.training = false
	g.tick = 310
	g.createAt(p.ID, "yard", vec{29.5, 8.5}, true)
	for i := 0; i < 3; i++ {
		g.createAt(p.ID, "worker", vec{29.5 + float64(i), 10.5}, true)
	}
	p.ore = 800
	g.reveal()
	g.botStep(p)
	h := g.alive(p.hq)
	for _, q := range h.queue {
		if q.kind == "worker" {
			t.Fatal("unproductive seventh worker ordered")
		}
	}
	var target *actor
	best := 21.
	for _, q := range g.solids {
		if q.Kind != "ore" {
			continue
		}
		d := distance(pos(q), p.home)
		if d > 10 && d < best {
			best = d
			target = q
		}
	}
	if target == nil || g.canSee(p, target) {
		t.Fatal("unexpected visibility of third source")
	}
	depot := g.createAt(p.ID, "depot", pos(target).add(vec{0, -2.5}), true)
	g.reveal()
	if !g.canSee(p, target) || depot.Build < 1 {
		t.Fatal("expansion fixture")
	}
	g.alive(p.hq).queue = nil // release the opening-scout fixture slot
	g.tick += 12
	g.botStep(p)
	trained := false
	for _, q := range h.queue {
		if q.kind == "worker" {
			trained = true
		}
	}
	if !trained {
		t.Fatal("did not expand after actual third drop-off")
	}
	n := 0
	for _, w := range mineWorkers(g, p.ID) {
		if g.alive(w).ord.target == target.ID {
			n++
		}
	}
	if n < 1 || n > 3 {
		t.Fatal("no controlled third-site transfer", n)
	}
}
func TestSharedProductionUsesActualDuration(t *testing.T) {
	for _, f := range Catalog().Factions {
		kinds := []string{"guard", "heavy"}
		if f.ID == BastionFaction {
			kinds = []string{"heavy"} // Bastion's regular yard is siege-only.
		}
		for _, kind := range kinds {
			g := New(Config{Players: []Player{{ID: 1, Faction: f.ID}, {ID: 8}}})
			h := g.createAt(1, "yard", vec{29.5, 8.5}, true)
			if err := g.Command(1, Command{Op: "train", IDs: []int{h.ID}, Kind: kind}); err != nil {
				t.Fatal(err)
			}
			ticks := int(baseSpecs[kind].Seconds * Hz)
			steps(g, ticks-1)
			if firstActor(g, 1, kind) != nil {
				t.Fatal("early training")
			}
			g.Step()
			if firstActor(g, 1, kind) == nil {
				t.Fatal("late training", kind, f.ID)
			}
			t.Logf("%s %s %.1fs", f.ID, kind, float64(ticks)/Hz)
		}
	}
}

package sim

import "testing"

func TestLateForwardSiteWithTwoHomeDepots(t *testing.T) {
	for _, visible := range []bool{false, true} {
		for _, style := range []string{"balance", "fortify", "expand"} {
			g := newDuels(0)
			p := g.byPlayer[2]
			p.bot.strategy = style
			p.ore = 280
			g.tick = 1800
			g.createAt(p.ID, "yard", p.home.add(vec{-3, 1}), true)
			g.createAt(p.ID, "depot", p.home.add(vec{3, 0}), true)
			g.createAt(p.ID, "depot", p.home.add(vec{-3, -2}), true)
			g.createAt(p.ID, "guard", p.home.add(vec{-2, 3}), true)
			g.createAt(p.ID, "guard", p.home.add(vec{2, 3}), true)
			for i := 0; i < 3; i++ {
				g.createAt(p.ID, "worker", p.home.add(vec{float64(i), -2}), true)
			}
			var target *actor
			best := 21.
			for _, e := range g.solids {
				if e.Kind != "ore" {
					continue
				}
				d := distance(pos(e), p.home)
				if d < 10 {
					e.HP = 120
					continue
				}
				if d < best {
					target = e
					best = d
				}
			}
			if target == nil {
				t.Fatal("missing distant deposit")
			}
			sc := fixtureScout(g, p.ID)
			if visible {
				sc.X, sc.Y = target.X+1.5, target.Y
			}
			g.reveal()
			if g.canSee(p, target) != visible {
				t.Fatal("bad fixture")
			}
			g.botStep(p)
			var o macroObserver
			o.onTick(g)
			started := o.metrics[p.ID].farStart
			if (started > 0) != visible || visible && o.metrics[p.ID].priorHome != 2 {
				for _, e := range g.solids {
					if e.Owner == p.ID {
						t.Logf("site %s at %v ready %.2f dist %.2f", e.Kind, pos(e), e.Build, distance(pos(e), p.home))
					}
				}
				t.Logf("target %v / %.2f remaining %d ticks=%d bot lastBuild=%d", pos(target), distance(pos(target), p.home), target.HP, g.tick, p.bot.lastBuild)
				t.Fatal("wrong response to known deposit", style, visible, started, o.metrics[p.ID].priorHome)
			}
			if visible {
				steps(g, 450)
				o.onTick(g)
				if o.metrics[p.ID].farReady == 0 {
					t.Fatal("builder failed to deliver", style)
				}
			}
		}
	}
}

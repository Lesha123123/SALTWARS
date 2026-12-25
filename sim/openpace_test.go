package sim

import "testing"

func TestStandardOpening(t *testing.T) {
	r := StandardRules()
	for _, f := range []string{"forge", "drift", "bastion", "prism"} {
		c := liveBoard("ring", 2)
		c.Players[0].Faction = f
		g := New(c)
		p := g.byPlayer[1]
		for _, set := range []map[string]Spec{r.Rosters[f], r.Sites[f]} {
			for kind, s := range set {
				if s.Cost != g.spec(p, kind).Cost {
					t.Errorf("%s %s price mismatch", f, kind)
				}
			}
		}
		// The old three-Scout-at-HQ opening was explicitly removed from
		// Standard. Verify the actual rejected order, then one real paid
		// opening through the race's approved producer. No duration target.
		before := p.ore
		if err := g.Command(1, Command{Op: "train", IDs: []int{p.hq}, Kind: "scout"}); err == nil || p.ore != before {
			t.Fatal(f, "Scout unlocked at initial HQ")
		}
		var workers []*actor
		for _, e := range g.actors {
			if e.Owner == p.ID && e.Kind == "worker" {
				workers = append(workers, e)
			}
		}
		g.botPlace(p, workers, "yard", p.home, g.world.middle().sub(p.home).unit())
		if p.ore != before-g.spec(p, "yard").Cost {
			t.Fatal(f, "producer not actually paid", p.ore)
		}
		var yard *actor
		if !fieldAdvance(g, 600, func() bool {
			for _, e := range g.solids {
				if e.Owner == 1 && e.Kind == "yard" && e.Build >= 1 {
					yard = e
					return true
				}
			}
			return false
		}) {
			t.Fatal(f, "producer did not complete")
		}
		if !fieldAdvance(g, 300, func() bool { return p.ore >= g.spec(p, "scout").Cost }) {
			t.Fatal(f, "no legal Scout funds")
		}
		producer := yard.ID
		if f == "bastion" {
			producer = p.hq
		}
		stock, made := p.ore, p.made
		if err := g.Command(p.ID, Command{Op: "train", IDs: []int{producer}, Kind: "scout"}); err != nil || p.ore != stock-g.spec(p, "scout").Cost {
			t.Fatal(f, "legal paid Scout", err, p.ore)
		}
		if !fieldAdvance(g, 300, func() bool {
			u := firstActor(g, p.ID, "scout")
			return u != nil && u.Build >= 1 && p.made == made+1
		}) || p.mined < 36 {
			t.Fatal(f, "completed Scout/delivery not realized", p.mined, p.made-made)
		}
	}
}

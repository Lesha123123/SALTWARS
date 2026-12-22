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
		if err := g.Command(1, Command{Op: "train", IDs: []int{p.hq}, Kind: "scout", Count: 3}); err != nil {
			t.Fatal(f, err)
		}
		steps(g, 300)
		count := 0
		for _, e := range g.actors {
			if e.Owner == 1 && e.Kind == "scout" {
				count++
			}
		}
		if count < 2 || p.mined < 36 {
			t.Fatal(f, count, p.mined)
		}
	}
}

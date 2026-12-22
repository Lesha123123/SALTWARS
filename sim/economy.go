package sim

// Standard LAN matches use the same price list for the server, HUD and bots.
// The fixed-budget skirmish draft keeps its own rules.
var prices = map[string]int{
	"worker": 45, "scout": 60, "guard": 85, "heavy": 180, "bulwark": 75,
	"repairer": 75, "guide": 65, "pulse": 72, "observer": 85, "interceptor": 105,
	"suppressor": 135, "rocket": 155, "star": 125, "borer": 90, "nurse": 100,
	bastionShield: 65,
	"hq":          275, "yard": 110, "depot": 85, "tower": 125, "node": 110, "lab": 145,
}

func standardSpec(kind string, s Spec) Spec {
	if kind == bastionPair {
		s.Cost = prices["guard"] + prices[bastionShield]
	} else if cost, ok := prices[kind]; ok {
		s.Cost = cost
	}
	if s.Salvage > 0 {
		s.Salvage = s.Cost / 10
	}
	return s
}
func StandardRules() Rules {
	r := Catalog()
	update := func(set map[string]Spec) {
		for k, s := range set {
			set[k] = standardSpec(k, s)
		}
	}
	update(r.Kinds)
	for _, set := range r.Rosters {
		update(set)
	}
	for _, set := range r.Sites {
		update(set)
	}
	for i := range r.Technologies {
		r.Technologies[i].Cost += 15
	}
	return r
}
func (g *Game) techFor(f string) (Technology, bool) {
	t, ok := factionTech(f)
	if g.standard && ok {
		t.Cost += 15
	}
	return t, ok
}

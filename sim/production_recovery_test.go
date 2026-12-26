package sim

import (
	"math"
	"slices"
	"testing"
)

func TestStage4bPricesTimesOracle(t *testing.T) {
	g, q := stage3Scene(t)
	rules := StandardRules()
	doc := Encyclopedia("stage4b")
	entries := map[string]*EncyclopediaEntry{}
	for _, e := range doc.Entries {
		entries[e.ID] = e
	}
	cases := []struct {
		f, k    string
		cost    int
		seconds float64
		pop     int
	}{
		{"forge", "hq", 300, 40, 0},
		{"forge", "yard", 110, 15.2, 0},
		{"forge", "depot", 80, 11.200000000000001, 0},
		{"forge", "tower", 180, 16, 0},
		{"forge", "node", 110, 13.600000000000001, 0},
		{"forge", "lab", 150, 16.8, 0},
		{"forge", "bulwark", 110, 16, 2},
		{"forge", "guard", 90, 14, 2},
		{"forge", "heavy", 230, 25, 3},
		{"forge", "repairer", 110, 14, 1},
		{"forge", "scout", 60, 13, 1},
		{"forge", "suppressor", 150, 21, 2},
		{"forge", "worker", 50, 10, 1},
		{"drift", "hq", 320, 50, 0},
		{"drift", "yard", 110, 19, 0},
		{"drift", "depot", 80, 14, 0},
		{"drift", "tower", 180, 20, 0},
		{"drift", "node", 110, 17, 0},
		{"drift", "lab", 150, 21, 0},
		{"drift", "guard", 90, 14, 2},
		{"drift", "guide", 90, 13, 1},
		{"drift", "heavy", 230, 25, 3},
		{"drift", "interceptor", 140, 16, 2},
		{"drift", "rocket", 190, 23, 3},
		{"drift", "scout", 60, 13, 1},
		{"drift", "worker", 50, 10, 1},
		{"prism", "hq", 340, 50, 0},
		{"prism", "yard", 110, 19, 0},
		{"prism", "depot", 80, 14, 0},
		{"prism", "tower", 180, 20, 0},
		{"prism", "node", 110, 17, 0},
		{"prism", "lab", 150, 21, 0},
		{"prism", "guard", 90, 14, 2},
		{"prism", "heavy", 250, 25, 3},
		{"prism", "observer", 110, 16, 1},
		{"prism", "pulse", 120, 14, 1},
		{"prism", "scout", 60, 13, 1},
		{"prism", "star", 180, 18, 2},
		{"prism", "worker", 50, 10, 1},
		{"bastion", "hq", 230, 50, 0},
		{"bastion", "yard", 60, 19, 0},
		{"bastion", "depot", 30, 14, 0},
		{"bastion", "tower", 130, 20, 0},
		{"bastion", "node", 60, 17, 0},
		{"bastion", "lab", 100, 21, 0},
		{"bastion", "bastion_pair", 210, 28, 3},
		{"bastion", "borer", 120, 13, 2},
		{"bastion", "heavy", 230, 25, 3},
		{"bastion", "nurse", 120, 16, 2},
		{"bastion", "scout", 60, 13, 1},
		{"bastion", "worker", 50, 10, 1},
	}
	for _, c := range cases {
		var p *playerState
		for _, v := range g.players {
			if v.Faction == c.f {
				p = v
				break
			}
		}
		runtime := g.spec(p, c.k)
		spec, ok := rules.Rosters[c.f][c.k]
		if !ok {
			spec = rules.Sites[c.f][c.k]
		}
		for _, s := range []Spec{runtime, spec} {
			if s.Cost != c.cost || math.Abs(s.Seconds-c.seconds) > 1e-8 || s.Pop != c.pop {
				t.Fatalf("%s:%s %+v expected %+v", c.f, c.k, s, c)
			}
		}
		e := entries[c.f+":"+c.k]
		if e.Stats["cost"] != c.cost || math.Abs(e.Stats["time"].(float64)-c.seconds) > 1e-8 {
			t.Fatalf("guide %s:%s mismatch %+v", c.f, c.k, e.Stats)
		}
	}
	if hardQueue != 5 || standardTailLimit != 10 {
		t.Fatal("queue caps changed")
	}
	if rules.BastionEvolutionCost != 100 || rules.BastionEvolutionSeconds != 18 {
		t.Fatal("morph numeric config")
	}
	p := g.byPlayer[4]
	p.ore = 1000
	lab := g.createAt(p.ID, "lab", q, true)
	_ = lab
	site := g.createAt(p.ID, "depot", q.add(vec{3, 0}), true)
	fieldCmd(t, g, p.ID, Command{Op: "special", Kind: "uterus", IDs: []int{site.ID}})
	if p.ore != 900 || site.Morph != 18 || site.until-g.tick != 18*Hz {
		t.Fatal("existing morph price/time")
	}
	t.Logf("%d restored cost/time/pop actor/site/order records, shared actual spec and Rules/guide; evolution numeric100/18, queue5, tail10", len(cases))
}

func TestStage4bOrdinaryGateAndExport(t *testing.T) {
	g, q := stage3Scene(t)
	rules := StandardRules()
	doc := Encyclopedia("stage4b")
	byID := map[string]*EncyclopediaEntry{}
	for _, e := range doc.Entries {
		byID[e.ID] = e
	}
	for _, f := range []string{"forge", "drift", "prism"} {
		var p *playerState
		for _, v := range g.players {
			if v.Faction == f {
				p = v
				break
			}
		}
		wantHQ := []string{"worker"}
		if f == "prism" {
			wantHQ = append(wantHQ, "siphon")
		}
		if !slices.Equal(g.produces(p, "hq"), wantHQ) {
			t.Fatal("HQ combat production", f)
		}
		initial := []string{"scout", "guard"}
		if f == "prism" {
			initial = append(initial, "heavy")
		}
		if !slices.Equal(g.produces(p, "yard"), initial) {
			t.Fatalf("%s initial yard %v", f, g.produces(p, "yard"))
		}
		// A finished allied/enemy site must not unlock an order. Definitions
		// are exported independently of whether a real player has built them.
		for _, r := range rules.Production[f]["yard"] {
			e := byID[f+":"+r.Kind]
			if e == nil || !slices.Equal(e.Producers, []string{f + ":yard"}) {
				t.Fatalf("bad potential producer %s:%s", f, r.Kind)
			}
			need := r.Site
			if need == "" {
				need = r.Research
			}
			if need != "" {
				found := false
				for _, req := range e.Requirements {
					if req.EntryID == f+":"+need {
						found = true
					}
				}
				if !found {
					t.Fatalf("missing gate requirement %s:%s %s", f, r.Kind, need)
				}
				if g.canTrain(p, "yard", r.Kind) {
					t.Fatal("unbuilt required gate accepted")
				}
			}
		}
		g.createAt(p.ID, "node", q, true)
		lab := g.createAt(p.ID, "lab", q.add(vec{3, 0}), true)
		lab.Moving = true
		for _, r := range rules.Production[f]["yard"] {
			if r.Site == "lab" && g.canTrain(p, "yard", r.Kind) {
				t.Fatal("moving required site counted as ready")
			}
		}
		lab.Moving = false
		if f == "prism" {
			if g.canTrain(p, "yard", "observer") {
				t.Fatal("Щель must not unlock Око")
			}
			g.createAt(p.ID, "tower", q.add(vec{0, 4}), true)
		}
		p.research.complete = true
		for _, r := range rules.Production[f]["yard"] {
			if !g.canTrain(p, "yard", r.Kind) {
				t.Fatalf("ready gate %s:%s rejected", f, r.Kind)
			}
		}
	}
}

func TestStage4bPaidHeavyPersistsAndAtomicQueue(t *testing.T) {
	g, q := stage3Scene(t)
	p := g.byPlayer[1]
	p.ore = 1000
	yard := g.createAt(p.ID, "yard", q, true)
	// Allied lab does not satisfy this player's gate.
	g.createAt(3, "lab", q.add(vec{4, 0}), true)
	lab := g.createAt(p.ID, "lab", q.add(vec{-4, 0}), false)
	train := Command{Op: "train", IDs: []int{yard.ID}, Kind: "heavy"}
	pop0, _ := g.used(p.ID)
	if g.Command(p.ID, train) == nil || p.ore != 1000 || len(yard.queue) != 0 {
		t.Fatal("allied/unready lab unlocked or debited heavy")
	}
	lab.Build = 1
	fieldCmd(t, g, p.ID, train)
	pop1, _ := g.used(p.ID)
	if p.ore != 770 || pop1 != pop0+3 || len(yard.queue) != 1 || yard.queue[0].ticks != 25*Hz {
		t.Fatal("paid heavy accounting")
	}
	lab.HP = 0
	g.removeDead()
	if g.canTrain(p, "yard", "heavy") || len(yard.queue) != 1 {
		t.Fatal("gate loss changed already-paid queue")
	}
	for i := 0; i < 260 && len(yard.queue) > 0; i++ {
		g.stepTraining(yard)
	}
	if len(yard.queue) != 0 || firstActor(g, p.ID, "heavy") == nil || p.ore != 770 {
		t.Fatal("paid heavy failed after gate loss")
	}
	// Isolated ordinary queue still accepts exactly five orders, no debit
	// or capacity changes on sixth, with existing 100%/75% unit cancellation.
	p.ore = 1000
	g.createAt(p.ID, "depot", q.add(vec{-7, 0}), true)
	order := Command{Op: "train", IDs: []int{yard.ID}, Kind: "scout", Count: 3}
	fieldCmd(t, g, p.ID, order)
	order.Count = 1
	fieldCmd(t, g, p.ID, order)
	fieldCmd(t, g, p.ID, order)
	prior := p.ore
	used, _ := g.used(p.ID)
	if len(yard.queue) != 5 || prior != 700 {
		t.Fatal("five orders not charged")
	}
	if g.Command(p.ID, order) == nil || p.ore != prior {
		t.Fatal("sixth order charged")
	}
	after, _ := g.used(p.ID)
	if after != used {
		t.Fatal("sixth order reserved pop")
	}
	fieldCmd(t, g, p.ID, Command{Op: "cancel", IDs: []int{yard.ID}, Target: yard.queue[4].id})
	if p.ore != prior+60 {
		t.Fatal("unstarted cancellation not 100%")
	}
	g.stepTraining(yard)
	fieldCmd(t, g, p.ID, Command{Op: "cancel", IDs: []int{yard.ID}, Target: yard.queue[0].id})
	if p.ore != prior+60+45 {
		t.Fatal("started cancellation not existing 75%")
	}
	t.Log("own ready War Office required; heavy −230, 25s,3 pop, still completes after gate lost; five accepted/scout sixth atomic reject, full60/started45 refunds")
}

func TestStage4bExactOrdinaryTreeOracle(t *testing.T) {
	// Independently preserved pre-loss producer/dependency list, including the placed Siphon.
	expected := map[string]struct{ producer, dep string }{
		"forge:worker": {"hq", ""}, "forge:scout": {"yard", ""}, "forge:guard": {"yard", ""}, "forge:heavy": {"yard", "lab"}, "forge:repairer": {"yard", "node"}, "forge:bulwark": {"yard", "node"}, "forge:suppressor": {"yard", "field_repair"},
		"drift:worker": {"hq", ""}, "drift:scout": {"yard", ""}, "drift:guard": {"yard", ""}, "drift:interceptor": {"yard", "node"}, "drift:guide": {"yard", "node"}, "drift:rocket": {"yard", "lab"}, "drift:heavy": {"yard", "lab"},
		"prism:siphon": {"hq", ""}, "prism:worker": {"hq", ""}, "prism:scout": {"yard", ""}, "prism:guard": {"yard", ""}, "prism:heavy": {"yard", ""}, "prism:star": {"yard", "node"}, "prism:pulse": {"yard", "node"}, "prism:observer": {"yard", "tower"},
	}
	doc := Encyclopedia("stage4b")
	byID := map[string]*EncyclopediaEntry{}
	for _, e := range doc.Entries {
		byID[e.ID] = e
	}
	count := 0
	for faction, producers := range StandardRules().Production {
		if faction == BastionFaction {
			continue
		}
		for producer, defs := range producers {
			for _, d := range defs {
				id := faction + ":" + d.Kind
				want, ok := expected[id]
				if !ok {
					t.Fatalf("unapproved producer %s", id)
				}
				dep := d.Site
				if dep == "" {
					dep = d.Research
				}
				if producer != want.producer || dep != want.dep {
					t.Fatalf("%s got %s/%s want %+v", id, producer, dep, want)
				}
				e := byID[id]
				if e == nil || !slices.Equal(e.Producers, []string{faction + ":" + want.producer}) {
					t.Fatalf("guide producer %s", id)
				}
				var actualDeps []string
				for _, r := range e.Requirements {
					if r.EntryID != "" && r.EntryID != faction+":"+want.producer {
						actualDeps = append(actualDeps, r.EntryID)
					}
				}
				if want.dep == "" {
					if len(actualDeps) != 0 {
						t.Fatalf("unapproved extra gate %s %v", id, actualDeps)
					}
				} else if !slices.Equal(actualDeps, []string{faction + ":" + want.dep}) {
					t.Fatalf("guide gate %s %v", id, actualDeps)
				}
				count++
			}
		}
	}
	if count != len(expected) {
		t.Fatalf("missing production rules %d/%d", count, len(expected))
	}
	t.Logf("%d independent ordinary producer/dependency records match, including Iris Eye needs Projector tower", count)
}

package sim

import (
	"math"
	"testing"
)

func TestStage4aDurabilityOracle(t *testing.T) {
	g, q := stage3Scene(t)
	rules := StandardRules()
	doc := Encyclopedia("stage4a")
	entries := map[string]*EncyclopediaEntry{}
	for _, e := range doc.Entries {
		entries[e.ID] = e
	}
	// Independently preserved pre-loss fixture: all existing normal actor
	// chassis/building records. Not read by production or the API.
	cases := []struct {
		f, k                      string
		hp, shield, armor, damage int
		distance, speed           float64
	}{
		{"forge", "hq", 2300, 0, 1, 0, 0, 0},
		{"forge", "yard", 450, 0, 0, 0, 0, 0},
		{"forge", "depot", 310, 0, 0, 0, 0, 0},
		{"forge", "tower", 390, 0, 1, 34, 6.4, 0},
		{"forge", "node", 340, 0, 0, 0, 0, 0},
		{"forge", "lab", 370, 0, 0, 0, 0, 0},
		{"forge", "bulwark", 200, 0, 1, 12, 1.3, 1.96},
		{"forge", "guard", 151, 0, 0, 22, 3.63, 2.24},
		{"forge", "heavy", 360, 0, 1, 45, 1.7, 1.62},
		{"forge", "repairer", 130, 0, 0, 0, 0, 2.05},
		{"forge", "scout", 97, 0, 0, 13, 1.45, 3.28},
		{"forge", "suppressor", 140, 0, 0, 21, 6, 1.86},
		{"forge", "worker", 81, 0, 0, 5, 1.1, 2.34},
		{"drift", "hq", 2300, 0, 0, 0, 0, 0},
		{"drift", "yard", 450, 0, 0, 0, 0, 0},
		{"drift", "depot", 310, 0, 0, 0, 0, 0},
		{"drift", "tower", 390, 0, 0, 34, 6.4, 0},
		{"drift", "node", 340, 0, 0, 0, 0, 0},
		{"drift", "lab", 370, 0, 0, 0, 0, 0},
		{"drift", "guard", 153, 0, 0, 23, 3.73, 2.64},
		{"drift", "guide", 90, 0, 0, 0, 0, 3.38},
		{"drift", "heavy", 340, 0, 0, 44, 1.7, 2.01},
		{"drift", "interceptor", 100, 0, 0, 19, 1.4, 4.03},
		{"drift", "rocket", 140, 0, 0, 26, 5, 2.7},
		{"drift", "scout", 93, 0, 0, 13, 1.45, 3.81},
		{"drift", "worker", 69, 0, 0, 5, 1.1, 2.8175},
		{"prism", "hq", 1150, 1150, 0, 0, 0, 0},
		{"prism", "yard", 225, 225, 0, 0, 0, 0},
		{"prism", "depot", 155, 155, 0, 0, 0, 0},
		{"prism", "tower", 195, 195, 0, 34, 6.4, 0},
		{"prism", "node", 170, 170, 0, 0, 0, 0},
		{"prism", "lab", 185, 185, 0, 0, 0, 0},
		{"prism", "guard", 110, 36, 0, 22, 3.6, 2.32},
		{"prism", "heavy", 260, 80, 0, 45, 1.7, 1.71},
		{"prism", "observer", 60, 30, 0, 0, 0, 2.12},
		{"prism", "pulse", 75, 35, 0, 10, 2.8, 2.26},
		{"prism", "scout", 68, 22, 0, 12, 1.45, 3.43},
		{"prism", "star", 100, 45, 0, 17, 3.3, 2.25},
		{"prism", "worker", 55, 20, 0, 5, 1.1, 2.45},
		{"bastion", "hq", 2300, 0, 0, 0, 0, 0},
		{"bastion", "yard", 450, 0, 0, 0, 0, 0},
		{"bastion", "depot", 310, 0, 0, 0, 0, 0},
		{"bastion", "tower", 390, 0, 0, 34, 6.4, 0},
		{"bastion", "node", 340, 0, 0, 0, 0, 0},
		{"bastion", "lab", 370, 0, 0, 0, 0, 0},
		{"bastion", "borer", 150, 0, 1, 12, 1.15, 2.7},
		{"bastion", "guard", 160, 0, 1, 23, 3.6, 2.44},
		{"bastion", "heavy", 380, 0, 1, 44, 1.7, 1.72},
		{"bastion", "nurse", 120, 0, 1, 0, 0, 2.3},
		{"bastion", "scout", 101, 0, 1, 13, 1.45, 3.32},
		{"bastion", "shield", 260, 0, 1, 0, 0, 2.44},
		{"bastion", "worker", 78, 0, 1, 5, 1.1, 2.38},
	}
	for _, c := range cases {
		var p *playerState
		for _, v := range g.players {
			if v.Faction == c.f {
				p = v
				break
			}
		}
		a := g.createAt(p.ID, c.k, q, true)
		spec, ok := rules.Rosters[c.f][c.k]
		if !ok {
			spec = rules.Sites[c.f][c.k]
		}
		for _, s := range []Spec{a.spec, spec} {
			if s.HP != c.hp || s.Shield != c.shield || s.Armor != c.armor || s.Damage != c.damage || math.Abs(s.Range-c.distance) > 1e-8 || math.Abs(s.Speed-c.speed) > 1e-8 {
				t.Fatalf("%s:%s mismatch %+v expected %+v", c.f, c.k, s, c)
			}
		}
		m := entries[c.f+":"+c.k].Stats
		if m["hp"] != c.hp || m["shield"] != c.shield || m["armor"] != c.armor {
			t.Fatalf("export %s:%s mismatch %+v", c.f, c.k, m)
		}
	}
	t.Logf("%d actual actor and Rules/export chassis/structure records", len(cases))
	classic := New(Config{Players: []Player{{ID: 1, Faction: "forge"}, {ID: 2, Faction: "prism"}}})
	if classic.actorSpec(classic.byPlayer[1], "hq").HP != 1150 || classic.actorSpec(classic.byPlayer[2], "hq").Shield != 0 || classic.actorSpec(classic.byPlayer[1], "tower").Damage != 22 {
		t.Fatal("historical classic durability changed")
	}
}

func TestStage4aIrisFoundationDamageAndRegen(t *testing.T) {
	g, q := stage3Scene(t)
	p := g.byPlayer[3]
	enemy := g.createAt(2, "guard", q.add(vec{2, 0}), true)
	b := g.createAt(p.ID, "yard", q, false)
	b.started = true
	if b.HP != 45 || b.Shield != 45 || b.MaxHP != 225 || b.spec.Shield != 225 {
		t.Fatalf("foundation initial %+v", b.Entity)
	}
	g.tick = 1
	g.resolveDamage(enemy, b, 60)
	if b.HP != 30 || b.Shield != 0 {
		t.Fatal("first shield then hull")
	}
	g.tick = 1 + buildingShieldPause + 1
	g.rechargeBuilding(b)
	if b.Shield != 0 {
		t.Fatal("unfinished foundation recharged")
	}
	for i := 0; i < 600 && b.Build < 1; i++ {
		g.stepBuild(b)
	}
	if b.Build != 1 || b.HP != 210 || b.Shield != 180 {
		t.Fatalf("progress healed inflicted damage: build %.6f HP%d shield%d", b.Build, b.HP, b.Shield)
	}
	// Incoming damage resets the 10s recovery pause independently from build.
	g.tick = 400
	g.resolveDamage(enemy, b, 12)
	if b.Shield != 168 {
		t.Fatal("incoming shield damage")
	}
	g.tick = 499
	g.rechargeBuilding(b)
	if b.Shield != 168 {
		t.Fatal("recovered before ten seconds")
	}
	g.tick = 500
	g.rechargeBuilding(b)
	if b.Shield != 177 || b.HP != 210 {
		t.Fatal("wrong 4% ceil or repaired hull")
	}
	g.tick = 509
	g.rechargeBuilding(b)
	if b.Shield != 177 {
		t.Fatal("more than one charge per second")
	}
	g.tick = 510
	g.rechargeBuilding(b)
	if b.Shield != 186 || b.HP != 210 {
		t.Fatal("wrong next recovery")
	}
	// A new hit just before threshold postpones it, as does a building's shot.
	tower := g.createAt(p.ID, "tower", q.add(vec{0, 3}), true)
	tower.Shield = 100
	g.tick = 600
	g.fire(tower, enemy)
	g.applyHits()
	g.tick = 699
	g.rechargeBuilding(tower)
	if tower.Shield != 100 {
		t.Fatal("own shot didn't pause shield")
	}
	g.tick = 700
	g.rechargeBuilding(tower)
	if tower.Shield != 108 {
		t.Fatal("wrong tower recovery")
	}
	g.tick = 701
	g.resolveDamage(enemy, tower, 10)
	g.tick = 800
	g.resolveDamage(enemy, tower, 10)
	g.rechargeBuilding(tower)
	if tower.Shield != 88 {
		t.Fatal("continuous fire allowed recharge")
	}
	g.tick = 900
	g.rechargeBuilding(tower)
	if tower.Shield != 96 {
		t.Fatal("recovery after incoming fire")
	}
	for _, c := range []struct {
		k    string
		rate int
	}{{"hq", 46}, {"yard", 9}, {"depot", 7}, {"tower", 8}, {"node", 7}, {"lab", 8}} {
		a := g.createAt(p.ID, c.k, q, true)
		if buildingShieldRecovery(a.spec.Shield) != c.rate {
			t.Fatalf("%s recovery%v", c.k, a.spec.Shield)
		}
	}
	t.Log("foundation 45/45, hit60 ->30/0, finish210/180; 10s boundary, 9/s yard, 8/s tower, no hull heal; tower shot and repeated hit reset delay")
}
func TestStage4aArmorRealShot(t *testing.T) {
	g, q := stage3Scene(t)
	tower := g.createAt(1, "tower", q, true)
	target := g.createAt(4, "scout", q.add(vec{3, 0}), true)
	hp := target.HP
	g.fire(tower, target)
	g.applyHits()
	if hp-target.HP != 33 {
		t.Fatalf("34 damage minus 1 armor = %d", hp-target.HP)
	}
	hq := g.createAt(1, "hq", q, true)
	if hq.spec.Armor != 1 || hq.MaxHP != 2300 {
		t.Fatal("Marten HQ")
	}
}

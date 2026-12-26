package sim

import (
	"encoding/json"
	"slices"

	"testing"
)

func TestEncyclopediaCoverage(t *testing.T) {
	doc := Encyclopedia("test")
	rules := StandardRules()
	byID, stat, mode := map[string]*EncyclopediaEntry{}, map[string]bool{}, map[string]bool{}
	for _, e := range doc.Stats {
		if stat[e.Key] || e.Label == "" {
			t.Fatalf("duplicate/missing stat %q", e.Key)
		}
		stat[e.Key] = true
	}
	for _, m := range doc.Modes {
		if mode[m.ID] || m.Desc == "" {
			t.Fatalf("invalid mode %q", m.ID)
		}
		mode[m.ID] = true
		for k := range m.Stats {
			if !stat[k] {
				t.Errorf("unknown mode stat %q", k)
			}
		}
	}
	for _, e := range doc.Entries {
		if byID[e.ID] != nil || e.Name == "" || e.Role == "" || e.Desc == "" || len(e.Modes) == 0 {
			t.Fatalf("missing/duplicate entry %q", e.ID)
		}
		byID[e.ID] = e
		for k := range e.Stats {
			if !stat[k] {
				t.Errorf("%s unknown stat %s", e.ID, k)
			}
		}
		for _, k := range e.Modes {
			if !mode[k] {
				t.Errorf("%s unknown mode %s", e.ID, k)
			}
		}
		if armed, _ := e.Stats["armed"].(bool); armed {
			if v, good := e.Stats["interval"].(float64); !good || v <= 0 {
				t.Errorf("%s has no attack interval", e.ID)
			}
		} else if _, ok := e.Stats["damage"]; ok {
			t.Errorf("%s publishes weapon damage on unarmed or order-only entry", e.ID)
		}
	}
	for _, e := range doc.Entries {
		ensure := func(ref string) {
			if byID[ref] == nil {
				t.Errorf("%s points to missing %s", e.ID, ref)
			}
		}
		for _, ref := range e.Producers {
			ensure(ref)
			if p := byID[ref]; p != nil && !slices.Contains(p.Produces, e.ID) {
				t.Errorf("%s is not listed by %s", e.ID, ref)
			}
		}
		for _, ref := range e.Produces {
			ensure(ref)
		}
		for _, r := range e.Requirements {
			if r.EntryID != "" {
				ensure(r.EntryID)
			}
		}
	}
	for k := range baseSpecs {
		known := false
		for _, e := range doc.Entries {
			known = known || e.Key == k
		}
		if !known {
			t.Errorf("new baseSpecs entry %q missing", k)
		}
	}
	for k := range rules.Kinds {
		known := false
		for _, e := range doc.Entries {
			known = known || e.Key == k
		}
		if !known {
			t.Errorf("new catalog entry %q missing", k)
		}
	}
	if len(doc.Factions) != len(rules.Factions) {
		t.Fatal("faction count mismatch")
	}
	for i, f := range rules.Factions {
		if doc.Factions[i].ID != f.ID || doc.Factions[i].Desc == "" || len(doc.Factions[i].Mechanics) == 0 {
			t.Fatalf("undocumented faction %s", f.ID)
		}
		for _, k := range sites {
			if e := byID[guideScope(f.ID, k)]; e == nil || e.Category != "building" {
				t.Errorf("missing building %s:%s", f.ID, k)
			}
		}
		for k := range roster[f.ID] {
			if e := byID[guideScope(f.ID, k)]; e == nil || e.Category != "unit" {
				t.Errorf("missing unit %s:%s", f.ID, k)
			}
		}
		p := &playerState{Player: Player{ID: 1, Faction: f.ID}}
		g := &Game{standard: true}
		for _, producer := range sites {
			for _, done := range []bool{false, true} {
				p.research.complete = done
				for _, k := range g.produces(p, producer) {
					id := guideScope(f.ID, k)
					if e := byID[id]; e == nil || !slices.Contains(e.Producers, guideScope(f.ID, producer)) {
						t.Errorf("missing production %s → %s", producer, id)
					}
				}
			}
		}
	}
	for _, tech := range technologyCatalog {
		if e := byID[guideScope(tech.Faction, tech.ID)]; e == nil || e.Category != "research" || len(e.Producers) == 0 {
			t.Errorf("missing technology %s", tech.ID)
		}
	}
	// New standard games use the approved branches. Classic's retired choices
	// are still internal for old archives, not new encyclopedia entries.
	for _, options := range standardChoices {
		for _, k := range options {
			e := byID[guideScope(BastionFaction, k)]
			if e == nil || e.Category != "research" || e.Stats["cost"] == nil || e.Stats["time"] == nil {
				t.Errorf("missing live evolution %s", k)
			}
		}
	}
	for _, options := range choices {
		for _, k := range options {
			if k != "mother" && k != "queen" && k != "hatch" && k != "flesh" && byID[guideScope(BastionFaction, k)] != nil {
				t.Errorf("retired Classic evolution %s in active guide", k)
			}
		}
	}
	if byID["forge:line"].Stats["cost"] == nil || byID["forge:armor"].Stats["cost"] == nil || byID["prism:gate"].Stats["cost"] == nil {
		t.Fatal("missing specialization command result")
	}
	if len(doc.Modes) != 2 || doc.Modes[0].ID != "control" || doc.Modes[1].ID != "elimination" {
		t.Fatal("retired mode in current guide")
	}
	for _, e := range doc.Entries {
		for _, m := range e.Modes {
			if m != "control" && m != "elimination" {
				t.Fatalf("retired mode entry %s", e.ID)
			}
		}
	}
	if len(doc.Maps) != len(rules.Maps) {
		t.Fatal("missing map")
	}
	for i, m := range doc.Maps {
		if m.ID != rules.Maps[i].ID || m.Desc == "" || len(m.Formats) == 0 {
			t.Errorf("undocumented map %s", m.ID)
		}
		for k := range m.Stats {
			if !stat[k] {
				t.Errorf("unlabelled map stat %s", k)
			}
		}
		for _, f := range m.Formats {
			for _, n := range f.Players {
				if MapStartProblem(m.ID, f.Mode, "control", n, n/2, n/2) != "" {
					t.Errorf("illegal format %+v", f)
				}
			}
		}
	}
	raw, _ := json.Marshal(doc)
	next, _ := json.Marshal(Encyclopedia("test"))
	if string(raw) != string(next) {
		t.Fatal("catalog output not deterministic")
	}
}

func TestEncyclopediaLiveRules(t *testing.T) {
	doc := Encyclopedia("test")
	byID := map[string]*EncyclopediaEntry{}
	for _, e := range doc.Entries {
		byID[e.ID] = e
	}
	start := func(f string) *Game {
		g := New(Config{Expanded: true, Map: "dams", Mode: "teams", Objective: "control", Players: []Player{{ID: 1, Team: 1, Faction: f}, {ID: 2, Team: 2, Faction: "forge"}}})
		if g == nil {
			t.Fatal("failed to start Standard LAN fixture")
		}
		return g
	}
	for _, f := range []string{"forge", "drift", "prism", BastionFaction} {
		g := start(f)
		p := g.byPlayer[1]
		for _, k := range []string{"hq", "worker", "tower", "guard", "scout", "lab"} {
			var a *actor
			for _, v := range g.actors {
				if v.Owner == 1 && v.Kind == k {
					a = v
					break
				}
			}
			if a == nil {
				a = g.createAt(1, k, p.home, true)
			}
			m := byID[guideScope(f, k)].Stats
			if m["hp"] != a.MaxHP || m["shield"] != a.Shield || m["armor"] != a.spec.Armor ||
				m["sight"] != g.sightRadius(p, a, -1) {
				t.Fatalf("%s:%s encyclopedia does not match live actor", f, k)
			}
			if a.spec.Damage > 0 {
				enemy := g.createAt(2, "scout", p.home, true)
				g.fire(a, enemy)
				if m["damage"] != a.spec.Damage || m["range"] != a.spec.Range || m["interval"] != guideSeconds(a.cooldown) {
					t.Fatalf("%s:%s encyclopedia does not match live attack", f, k)
				}
			} else if m["range"] != nil || m["interval"] != nil {
				t.Fatalf("%s:%s assigned fictitious weapon range", f, k)
			}
		}
	}
	// 3.10 ordinary actors have overrides not present in legacy /api/rules.
	if e := byID["forge:worker"]; e.Stats["damage"] != 5 || e.Stats["range"] != 1.1 {
		t.Fatalf("stock worker %+v", e.Stats)
	}
	if e := byID["forge:tower"]; e.Stats["hp"] != 390 || e.Stats["damage"] != 34 || e.Stats["range"] != 6.4 {
		t.Fatalf("stock tower %+v", e.Stats)
	}
	if e := byID["drift:lab"]; e.Stats["sight"] != 10 || e.Stats["pulseSight"] != 13 {
		t.Fatalf("drift lab %+v", e.Stats)
	}
	if e := byID["prism:observer"]; e.Stats["sight"] != 10 || e.Stats["stationarySight"] != 13 || e.Stats["afterSight"] != 11 || e.Stats["afterStationarySight"] != 15 {
		t.Fatalf("prism observer %+v", e.Stats)
	}
	if e := byID["bastion:guard"]; !slices.Equal(e.Producers, []string{"bastion:bastion_pair"}) || e.Stats["cost"] != nil {
		t.Fatal("Bastion guard must not be a standalone purchase")
	}
	if e := byID["bastion:shield"]; e.Stats["armed"] != false || e.Stats["range"] != nil || !slices.Equal(e.Producers, []string{"bastion:bastion_pair"}) {
		t.Fatal("shield statistics must reflect the pair and lack of an attack")
	}
	g := start("forge")
	p := g.byPlayer[1]
	hq := g.alive(p.hq)
	// The approved ordinary production tree moved scout/guard from HQ
	// to a real ready Yard. Test the actual paid entry, not obsolete HQ
	// recruitment or a free synthetic building.
	startOre := p.ore
	if err := g.Command(1, Command{Op: "train", IDs: []int{hq.ID}, Kind: "scout"}); err == nil || p.ore != startOre {
		t.Fatal("HQ combat gate")
	}
	if err := g.Command(1, Command{Op: "train", IDs: []int{hq.ID}, Kind: "bulwark"}); err == nil || p.ore != startOre {
		t.Fatal("HQ combat gate for Bulwark")
	}
	// The fixed Dams starting salt lane crosses the old direction-based
	// Opening20 fixture. A later-arriving miner legitimately blocks that
	// foundation. Use surveyed grid centres outside the mining lane and
	// ordinary player commands, rather than a free synthetic structure.
	place := func(kind string, offset vec) {
		t.Helper()
		at := p.home.add(offset)
		builder := firstActor(g, p.ID, "worker")
		before := p.ore
		if err := g.Command(p.ID, Command{Op: "build", IDs: []int{builder.ID}, Kind: kind, X: at.x, Y: at.y}); err != nil {
			t.Fatalf("paid %s at %v: %v", kind, at, err)
		}
		if paid := before - p.ore; paid != g.spec(p, kind).Cost || paid <= 0 {
			t.Fatalf("%s investment: got %d", kind, paid)
		}
	}
	place("yard", vec{0, -5})
	var yard *actor
	for range 450 {
		g.Step()
		for _, e := range g.actors {
			if e.Owner == p.ID && e.Kind == "yard" && e.Build >= 1 {
				yard = e
				break
			}
		}
		if yard != nil && p.ore >= g.spec(p, "scout").Cost {
			break
		}
	}
	if yard == nil {
		t.Fatal("real paid yard not ready")
	}
	cost := p.ore
	if err := g.Command(1, Command{Op: "train", IDs: []int{yard.ID}, Kind: "scout"}); err != nil {
		t.Fatal(err)
	}
	if stats := byID["forge:scout"].Stats; stats["cost"] != cost-p.ore || stats["time"] != guideSeconds(yard.queue[0].ticks) {
		t.Fatal("encyclopedia should match paid live queue")
	}
	// Also retain the original Bulwark oracle, now through the approved
	// ready own Node prerequisite and the actual Yard queue.
	bulwark := g.spec(p, "bulwark").Cost
	for i := 0; i < 400 && p.ore < max(bulwark, g.spec(p, "node").Cost); i++ {
		g.Step()
	}
	cost = p.ore
	if cost < bulwark || g.Command(1, Command{Op: "train", IDs: []int{yard.ID}, Kind: "bulwark"}) == nil || p.ore != cost {
		t.Fatal("missing Node gate charged or accepted")
	}
	place("node", vec{-5, 0})
	for i := 0; i < 450 && (!g.readyGateSite(p, "node") || p.ore < bulwark); i++ {
		g.Step()
	}
	if !g.readyGateSite(p, "node") || p.ore < bulwark {
		t.Fatal("actual Node not ready and funded")
	}
	cost = p.ore
	if err := g.Command(1, Command{Op: "train", IDs: []int{yard.ID}, Kind: "bulwark"}); err != nil {
		t.Fatal(err)
	}
	job := yard.queue[len(yard.queue)-1]
	if stats := byID["forge:bulwark"].Stats; stats["cost"] != cost-p.ore || stats["time"] != guideSeconds(job.ticks) {
		t.Fatal("actual gated Bulwark queue differs from guide")
	}

}

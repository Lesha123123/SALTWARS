package sim

import (
	"math"
	"slices"
	"strings"
	"testing"
)

// Compare every physical encyclopedia entry with the real Standard spawn
// path, not the guideActorStats helper which could reproduce its own bug.
func TestAtlasAuditAllActors(t *testing.T) {
	doc := Encyclopedia("audit")
	byID := map[string]*EncyclopediaEntry{}
	for _, e := range doc.Entries {
		byID[e.ID] = e
	}
	if len(byID) != 78 || len(doc.Factions) != 4 || len(doc.Modes) != 2 {
		t.Fatalf("guide population: %d IDs, %d races, %d modes", len(byID), len(doc.Factions), len(doc.Modes))
	}
	total := 0
	for _, f := range doc.Factions {
		g := New(Config{Expanded: true, Map: "dams", Mode: "teams", Objective: "control", Players: []Player{{ID: 1, Team: 1, Faction: f.ID}, {ID: 2, Team: 2, Faction: "forge"}}})
		if g == nil {
			t.Fatalf("race %s failed start", f.ID)
		}
		p := g.byPlayer[1]
		for _, e := range doc.Entries {
			if e.Faction == nil || *e.Faction != f.ID || (e.Category != "unit" && e.Category != "building") || e.Key == bastionPair || e.Key == spiderPair {
				continue
			}
			total++
			a := g.createAt(1, e.Key, p.home, true)
			m := e.Stats
			expect := func(k string, v any) {
				t.Helper()
				if m[k] != v {
					t.Errorf("%s %s %v != live %v", e.ID, k, m[k], v)
				}
			}
			expect("hp", a.MaxHP)
			expect("shield", a.Shield)
			expect("armor", a.spec.Armor)
			expect("radius", a.spec.Radius)
			expect("armed", a.spec.Damage > 0)
			if a.spec.Sight > 0 {
				expect("sight", g.sightRadius(p, a, -1))
				if a.Kind == "observer" {
					a.still = 2 * Hz
					expect("stationarySight", g.sightRadius(p, a, -1))
					a.still = 0
				}
				if v := g.sightRadius(p, a, 0); v != g.sightRadius(p, a, -1) {
					expect("pulseSight", v)
				} else if _, ok := m["pulseSight"]; ok {
					t.Errorf("%s has fictitious pulse", e.ID)
				}
			} else if m["sight"] != nil {
				t.Errorf("%s no physical sight", e.ID)
			}
			if a.spec.Speed > 0 {
				expect("speed", a.spec.Speed)
			} else if m["speed"] != nil {
				t.Errorf("%s not mobile", e.ID)
			}
			if a.spec.Damage > 0 {
				expect("damage", a.spec.Damage)
				expect("range", a.spec.Range)
				expect("interval", float64(attackInterval(a.Kind, ""))/Hz)
				if a.spec.MinRange > 0 {
					expect("minRange", a.spec.MinRange)
				}
			} else if m["damage"] != nil || m["range"] != nil || m["interval"] != nil {
				t.Errorf("%s fictitious weapon", e.ID)
			}
			if _, ok := m["cost"]; ok {
				expect("cost", a.spec.Cost)
				if e.Category == "unit" {
					expect("time", float64(max(1, int(a.spec.Seconds*Hz+.5)))/Hz)
				} else {
					expect("time", a.spec.Seconds)
				}
			}
			if _, ok := m["pop"]; ok {
				expect("pop", a.spec.Pop)
			}
		}
	}
	if total < 55 {
		t.Fatalf("physical entry coverage only %d", total)
	}
	g := New(Config{Expanded: true, Map: "dams", Mode: "teams", Objective: "control", Players: []Player{{ID: 1, Team: 1, Faction: BastionFaction}, {ID: 2, Team: 2, Faction: "forge"}}})
	p := g.byPlayer[1]
	queen := g.createAt(1, "hq", p.home, true)
	queen.Mod = "queen"
	g.completeBroodMorph(queen)
	m := byID[BastionFaction+":queen"].Stats
	if m["hp"] != queen.MaxHP || m["damage"] != queen.spec.Damage || m["range"] != queen.spec.Range || m["interval"] != float64(attackInterval("hq", "queen"))/Hz || m["armed"] != true {
		t.Fatalf("Queen evolution: %+v", m)
	}
	t.Logf("checked %d physical units/buildings in 4 real Standard fixtures plus Queen evolution", total)
}

// User-facing text for the current fog and command policy must not reintroduce
// the obsolete requirement of prior exploration; no pretend mask or stat.
func TestAtlasAuditFogDirections(t *testing.T) {
	doc := Encyclopedia("audit")
	for _, m := range doc.Modes {
		text := map[string]string{}
		for _, part := range m.Mechanics {
			text[part.Title] = part.Desc
		}
		if !strings.Contains(text["Приказы под туманом"], "до разведки") || !strings.Contains(text["Потеря главного здания"], "60 с") ||
			!strings.Contains(text["Туман войны"], "последние разведанные") {
			t.Errorf("%s fog instructions incomplete", m.ID)
		}
	}
	for _, m := range doc.Maps {
		for _, part := range m.Mechanics {
			if strings.Contains(part.Desc, "Разведайте местность перед строительством.") {
				t.Errorf("%s obsolete exploration requirement", m.ID)
			}
		}
	}
	for _, e := range doc.Entries {
		if e.Key == "worker" && *e.Faction != "prism" {
			ok := false
			for _, part := range e.Mechanics {
				ok = ok || strings.Contains(part.Desc, "вручную даже под туманом")
			}
			if !ok {
				t.Errorf("%s no manual blind mining instruction", e.ID)
			}
		}
	}
}

// Numeric class multipliers in the Atlas correspond to actual direct damage
// before armor. Use a single ordinary match and live fire path.
func TestAtlasAuditCombatFacts(t *testing.T) {
	g := New(Config{Expanded: true, Map: "dams", Mode: "teams", Objective: "control", Players: []Player{{ID: 1, Team: 1, Faction: "forge"}, {ID: 2, Team: 2, Faction: "drift"}}})
	p := g.byPlayer[1]
	cases := []struct {
		key, target string
		multiplier  float64
	}{
		{"scout", "worker", 1.35}, {"scout", "hq", .43}, {"scout", "heavy", .45}, {"guard", "scout", 1.35}, {"guard", "interceptor", 1.35}, {"guard", "hq", .47}, {"guard", "heavy", .68},
		{"heavy", "hq", 1.5}, {"heavy", "heavy", .8}, {"tower", "heavy", .60}, {"interceptor", "worker", 1.22}, {"interceptor", "guard", .72}, {"interceptor", "heavy", .38},
		{"suppressor", "hq", .30}, {"bulwark", "hq", .37}, {"pulse", "hq", .40}, {"pulse", "heavy", .40}, {"borer", "hq", 4},
	}
	for _, c := range cases {
		a := g.createAt(1, c.key, p.home, true)
		b := g.createAt(2, c.target, p.home.add(vec{1, 0}), true)
		if a.spec.Damage <= 0 {
			t.Fatalf("invalid attack fixture %s", c.key)
		}
		g.hits = nil
		g.fire(a, b)
		want := max(1, int(math.Round(float64(a.spec.Damage)*c.multiplier-float64(b.spec.Armor))))
		got := -1
		for _, h := range g.hits {
			if h.target == b {
				got = h.damage
			}
		}
		if got != want {
			t.Errorf("%s versus %s %d != %d", c.key, c.target, got, want)
		}
	}
}

// Check the released map records against real instance dimensions and neutral
// actors. Validate every canonical production link and prerequisite from the
// shared live admission definitions, including optional branches.
func TestAtlasAuditMapsAndRequirements(t *testing.T) {
	doc := Encyclopedia("audit")
	byID := map[string]*EncyclopediaEntry{}
	for _, e := range doc.Entries {
		byID[e.ID] = e
	}
	for race, producers := range ordinaryProduction {
		for producer, gates := range producers {
			for _, r := range gates {
				e := byID[guideScope(race, r.Kind)]
				if e == nil {
					t.Fatalf("missing %s:%s", race, r.Kind)
				}
				prod := guideScope(race, producer)
				if !slices.Contains(e.Producers, prod) {
					t.Errorf("%s missing producer %s", e.ID, prod)
				}
				for _, needed := range []string{r.Site, r.Research, r.Mod} {
					if needed == "" {
						continue
					}
					ok := false
					for _, req := range e.Requirements {
						ok = ok || req.EntryID == guideScope(race, needed)
					}
					if !ok {
						t.Errorf("%s missing actual requirement %s", e.ID, needed)
					}
				}
			}
		}
	}
	for _, m := range doc.Maps {
		g := New(Config{Expanded: true, Map: m.ID, Mode: "ffa", Objective: "control", Players: []Player{{ID: 1, Faction: "forge"}, {ID: 2, Faction: "drift"}}})
		if g == nil {
			t.Errorf("map %s failed runtime admission", m.ID)
			continue
		}
		n := 0
		for _, a := range g.actors {
			if a.Kind == "relay" {
				n++
			}
		}
		if m.Stats["size"] != g.world.width() || m.Stats["pointCount"] != n {
			t.Errorf("%s doc size/points %v, runtime %d/%d", m.ID, m.Stats, g.world.width(), n)
		}
	}
	for _, mode := range doc.Modes {
		g := New(Config{Expanded: true, Map: "dams", Mode: "teams", Objective: mode.ID, Players: []Player{{ID: 1, Team: 1, Faction: "forge"}, {ID: 2, Team: 2, Faction: "drift"}}})
		if g == nil {
			t.Fatalf("invalid mode %s", mode.ID)
		}
		if mode.Stats["startSalt"] != g.byPlayer[1].ore || mode.Stats["capacity"] != maxCap {
			t.Errorf("%s economy values not live", mode.ID)
		}
	}
}

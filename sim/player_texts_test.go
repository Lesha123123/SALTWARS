package sim

import (
	"strings"
	"testing"
)

func TestRecoveryPlayerReadableText(t *testing.T) {
	rules := StandardRules()
	doc := Encyclopedia("test")
	g := &Game{standard: true}
	expected := []string{"Мартен", "Вельты", "Ирис", "Остов"}
	for i, name := range expected {
		if i >= len(doc.Factions) || doc.Factions[i].Name != name || rules.Factions[i].Name != name {
			t.Fatalf("wrong visible race %d", i)
		}
	}
	seen := map[string]string{}
	checked := 0
	for _, e := range doc.Entries {
		if strings.Contains(strings.ToLower(e.Desc), "фракци") {
			t.Fatalf("old terminology: %s", e.ID)
		}
		if e.Faction == nil || (e.Category != "building" && e.Category != "unit") {
			continue
		}
		p := &playerState{Player: Player{ID: 1, Faction: *e.Faction}}
		s := g.actorSpec(p, e.Key)
		if e.Desc == "" || s.Desc != e.Desc {
			t.Fatalf("%s stale HUD/guide text: %q vs %q", e.ID, s.Desc, e.Desc)
		}
		if other, yes := seen[e.Desc]; yes {
			t.Errorf("%s copied description of %s", e.ID, other)
		}
		seen[e.Desc] = e.ID
		var catalog Spec
		if e.Category == "building" {
			catalog = rules.Sites[*e.Faction][e.Key]
		} else {
			catalog = rules.Rosters[*e.Faction][e.Key]
		}
		if catalog.Desc != e.Desc {
			t.Errorf("%s stale rules text: %q vs %q", e.ID, catalog.Desc, e.Desc)
		}
		checked++
	}
	if checked < 50 {
		t.Fatalf("too few race-specific objects checked: %d", checked)
	}
	t.Logf("%d race-specific unit/building descriptions tied to live standard spec and public Rules/encyclopedia", checked)
}

func TestRecoveryPlayerTextSpecificFacts(t *testing.T) {
	doc := Encyclopedia("test")
	entries := make(map[string]*EncyclopediaEntry)
	for _, e := range doc.Entries {
		entries[e.ID] = e
	}
	siphon := entries["prism:siphon"]
	for _, text := range []string{"один свой готовый Исток", "неистощённую видимую жилу его скопления", "видна и свободна для строительства"} {
		if !strings.Contains(siphon.Availability, text) {
			t.Errorf("Siphon availability lost condition %q", text)
		}
	}
	larva := entries["bastion:bastion_larva"]
	if !strings.Contains(larva.Desc, "15 с") || strings.Contains(larva.Availability, "15") {
		t.Error("larva orphan explanation missing or repeated")
	}
	cocoon := entries["bastion:bastion_cocoon"]
	if !strings.Contains(cocoon.Desc, "Ручная отмена возвращает всю уплаченную соль") || !strings.Contains(cocoon.Desc, "соль не возвращается") || !strings.Contains(cocoon.Availability, "продолжает") && !strings.Contains(cocoon.Availability, "растёт") {
		t.Error("cocoon lifecycle text missing")
	}
	for _, m := range cocoon.Mechanics {
		if strings.Contains(m.Desc, "возвращ") || strings.Contains(m.Desc, "вернёт") {
			t.Error("cocoon return duplicated in mechanics")
		}
	}
	tech, ok := (&Game{standard: true}).techFor("drift")
	if !ok || !strings.Contains(tech.Desc, "м/с") {
		t.Error("speed research text uses old units")
	}
	if !strings.Contains(doc.Factions[0].Mechanics[0].Desc, "на 20% меньше времени") {
		t.Error("Marten build time described as speed")
	}
}

func TestExistingResearchTextMatchesStandardRules(t *testing.T) {
	doc := Encyclopedia("test")
	rules := StandardRules()
	entries := make(map[string]*EncyclopediaEntry)
	for _, e := range doc.Entries {
		entries[e.ID] = e
	}
	for _, technology := range rules.Technologies {
		switch technology.ID {
		case "field_repair", "interception":
		default:
			continue
		}
		entry := entries[guideScope(technology.Faction, technology.ID)]
		if entry == nil || entry.Desc != technology.Desc {
			t.Fatalf("%s guide and HUD descriptions disagree: %+v vs %q", technology.ID, entry, technology.Desc)
		}
		p := &playerState{Player: Player{ID: 1, Faction: technology.Faction}}
		g := &Game{standard: true}
		live, ok := g.techFor(p.Faction)
		if !ok || live.Desc != entry.Desc || entry.Stats["cost"] != live.Cost || entry.Stats["time"] != live.Seconds {
			t.Fatalf("%s live and guide technology disagree", technology.ID)
		}
		if technology.ID == "interception" {
			base := g.spec(p, "interceptor").Speed
			p.research.complete = true
			after := g.spec(p, "interceptor").Speed
			if base != 4.03 || after != 4.25 || !strings.Contains(entry.Desc, "4,03") || !strings.Contains(entry.Desc, "4,25") {
				t.Fatalf("Sokol speed text no longer matches actual speed: %v -> %v", base, after)
			}
		} else if !strings.Contains(entry.Desc, "7 здоровья") || !strings.Contains(entry.Desc, "вместо 4") || !strings.Contains(entry.Desc, "Залп в Роддоме") {
			t.Fatal("repair upgrade lacks approved effects", entry.Desc)
		}
	}
}

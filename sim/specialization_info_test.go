package sim

import (
	"slices"
	"strings"
	"testing"
)

func TestExistingStandardTooltipMetadata(t *testing.T) {
	r := StandardRules()
	if len(r.Specializations) != 13 || len(r.Technologies) != 4 {
		t.Fatal("only existing 13 specializations and 4 researches expected")
	}
	known := make(map[string]SpecializationInfo)
	for _, s := range r.Specializations {
		key := s.Faction + ":" + s.ID
		if _, dup := known[key]; dup || s.Name == "" || s.Desc == "" || len(s.Affected) == 0 {
			t.Fatal("incomplete/duplicate specialization", s)
		}
		known[key] = s
		for _, a := range s.Affected {
			if r.Rosters[s.Faction][a.Kind].Name == "" && r.Sites[s.Faction][a.Kind].Name == "" {
				t.Fatal("non-catalog affected object", s.ID, a)
			}
		}
	}
	for _, f := range []string{"forge", "drift", "prism", BastionFaction} {
		for _, opt := range guideSpecializations(f) {
			s := known[f+":"+opt.id]
			stats := guideSpecializationStats(f, opt)
			if s.Building != opt.site || s.Desc != opt.desc || s.Availability != opt.availability || s.Cost != stats["cost"] {
				t.Fatal("HUD metadata disagrees with existing guide", s, opt, stats)
			}
			if f == BastionFaction && s.Seconds != standardEvolutionSeconds || f != BastionFaction && s.Seconds != 0 {
				t.Fatal("wrong specialization time", s)
			}
		}
	}
	for _, tinfo := range r.Technologies {
		if tinfo.ID == "field_repair" {
			actual, ok := (&Game{standard: true}).techFor(tinfo.Faction)
			if !ok || actual.Desc != tinfo.Desc || !strings.Contains(tinfo.Desc, "в Роддоме") {
				t.Fatal("mismatched Standard Field Engineering text", tinfo, actual)
			}
		}
		if tinfo.ID == symbiosis.ID && !slices.Equal(tinfo.Affected, []AffectedObject{{Kind: "guard"}, {Kind: bastionShield}}) {
			t.Fatal("Symbiosis must show both paired units")
		}
		if len(tinfo.Affected) == 0 {
			t.Fatal("missing affected technology", tinfo)
		}
	}
	c := Catalog()
	if len(c.Specializations) != 0 {
		t.Fatal("historical Classic gained specializations")
	}
	for _, tinfo := range c.Technologies {
		if len(tinfo.Affected) != 0 {
			t.Fatal("historical Classic gained tooltip metadata")
		}
	}
}

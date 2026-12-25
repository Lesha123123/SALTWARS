package sim

// Only existing effects. This presentation mapping reads the same production
// gates and specialization definitions as the live rules and encyclopedia;
// it neither creates new technologies nor changes any authoritative command.
func technologyAffected(t Technology) []AffectedObject {
	if t.ID == symbiosis.ID {
		return []AffectedObject{{Kind: "guard"}, {Kind: bastionShield}}
	}
	var out []AffectedObject
	if t.Upgrade != "" {
		out = append(out, AffectedObject{Kind: t.Upgrade})
	}
	if t.Unlock != "" && t.Unlock != t.Upgrade {
		out = append(out, AffectedObject{Kind: t.Unlock})
	}
	return out
}

func specializationAffected(f string, opt guideSpecialization) []AffectedObject {
	site := AffectedObject{Kind: opt.site, Mod: opt.id}
	out := []AffectedObject{site}
	switch opt.id {
	case "armor", "line", "gate":
		// Both modules directly affect these future production orders, and
		// the existing gate can redirect every non-worker order from Lono.
		for _, gate := range ordinaryProduction[f]["yard"] {
			if gate.Kind != "worker" {
				out = append(out, AffectedObject{Kind: gate.Kind})
			}
		}
	case "mother":
		out = append(out, AffectedObject{Kind: larvaKind})
	case "hatch":
		out = append(out, AffectedObject{Kind: "scout"})
	case "flesh":
		out = append(out, AffectedObject{Kind: "borer"})
	case "carrier":
		out = []AffectedObject{{Kind: carrierKind}}
	case "tumors":
		out = append(out, AffectedObject{Kind: tumorKind})
	}
	return out
}

func standardSpecializationInfo() []SpecializationInfo {
	var out []SpecializationInfo
	for _, f := range []string{"forge", "drift", "prism", BastionFaction} {
		for _, opt := range guideSpecializations(f) {
			stats := guideSpecializationStats(f, opt)
			cost, ok := stats["cost"].(int)
			if !ok {
				continue // regression tests require every existing specialization
			}
			var seconds float64
			switch v := stats["time"].(type) {
			case int:
				seconds = float64(v)
			case float64:
				seconds = v
			default:
				continue
			}
			out = append(out, SpecializationInfo{
				ID: opt.id, Faction: f, Building: opt.site, Name: opt.name,
				Desc: opt.desc, Cost: cost, Seconds: seconds, Availability: opt.availability,
				Affected: specializationAffected(f, opt),
			})
		}
	}
	return out
}

package main

import (
	"contour/sim"
	"testing"
)

func TestRoundedPricePublicRulesAndGuide(t *testing.T) {
	n := newNetTest(t, false)
	var rules sim.Rules
	var doc sim.EncyclopediaDocument
	n.check(n.req("GET", "/api/rules", "", ""), 200, &rules)
	n.check(n.req("GET", encyclopediaPath, "", ""), 200, &doc)
	by := map[string]*sim.EncyclopediaEntry{}
	for _, e := range doc.Entries {
		by[e.ID] = e
	}
	for faction, sets := range map[string][]map[string]sim.Spec{
		"forge":   {rules.Rosters["forge"], rules.Sites["forge"]},
		"drift":   {rules.Rosters["drift"], rules.Sites["drift"]},
		"prism":   {rules.Rosters["prism"], rules.Sites["prism"]},
		"bastion": {rules.Rosters["bastion"], rules.Sites["bastion"]},
	} {
		for _, specs := range sets {
			for k, s := range specs {
				// Components Bogomol/Scarab are not separately purchasable.
				if s.Cost == 0 || faction == "bastion" && (k == "guard" || k == "shield") {
					continue
				}
				e := by[faction+":"+k]
				if e == nil || e.Stats["cost"] != float64(s.Cost) {
					t.Fatalf("public rules/guide disagree: %s %s %+v", faction, k, e)
				}
				if s.Cost%10 != 0 {
					t.Fatalf("non-rounded public purchase: %s %s %d", faction, k, s.Cost)
				}
			}
		}
	}
	for faction, price := range map[string]int{"forge": 300, "drift": 320, "prism": 340, "bastion": 230} {
		if rules.Sites[faction]["hq"].Cost != price || by[faction+":hq"].Stats["cost"] != float64(price) {
			t.Fatalf("HQ price mismatch: %s %d", faction, price)
		}
	}
	for _, tech := range rules.Technologies {
		e := by[tech.Faction+":"+tech.ID]
		if e == nil || e.Stats["cost"] != float64(tech.Cost) || tech.Cost%10 != 0 {
			t.Fatal("research rules/guide mismatch", tech.ID)
		}
	}
	if rules.MartenModuleCost != 80 || rules.BastionEvolutionCost != 100 {
		t.Fatal("module/evolution price publication")
	}
	for id, price := range map[string]int{
		"forge:line": 80, "forge:armor": 80, "bastion:mother": 100, "bastion:queen": 100,
		"bastion:hatch": 100, "bastion:flesh": 100, "bastion:carrier": 100, "bastion:uterus": 100,
		"bastion:ridge": 100, "bastion:stinger": 100, "bastion:tumors": 100, "bastion:overgrowth": 100,
		"prism:gate": 0, "prism:pulse": 120, "bastion:bastion_pair": 210, "bastion:spider_pair": 110,
	} {
		e := by[id]
		if e == nil || e.Stats["cost"] != float64(price) {
			t.Fatalf("public special/explicit price mismatch: %s %+v", id, e)
		}
	}
}

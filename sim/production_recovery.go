package sim

import "fmt"

// Pure tree definition shared by Runtime, public Rules/HUD and encyclopedia.
// New race-specific mechanics add their own rules later; Bastion's existing
// production remains untouched here. Siphon uses a targeted site order, not a queued unit.
type ProductionGate struct {
	Kind     string `json:"kind"`
	Site     string `json:"site,omitempty"`
	Research string `json:"research,omitempty"`
	Mod      string `json:"mod,omitempty"`
}

var ordinaryProduction = map[string]map[string][]ProductionGate{
	BastionFaction: {
		"hq":   {{Kind: "worker"}, {Kind: "scout", Site: "yard"}, {Kind: "borer", Site: "yard"}, {Kind: bastionPair, Research: "bastion_symbiosis"}, {Kind: "nurse", Site: "node"}, {Kind: "heavy", Site: "lab"}, {Kind: spiderPair, Site: "yard", Mod: "hatch"}},
		"yard": nil,
	},

	"forge": {
		"hq":   {{Kind: "worker"}},
		"yard": {{Kind: "scout"}, {Kind: "guard"}, {Kind: "heavy", Site: "lab"}, {Kind: "repairer", Site: "node"}, {Kind: "bulwark", Site: "node"}, {Kind: "suppressor", Research: "field_repair"}},
	},
	"drift": {
		"hq":   {{Kind: "worker"}},
		"yard": {{Kind: "scout"}, {Kind: "guard"}, {Kind: "interceptor", Site: "node"}, {Kind: "guide", Site: "node"}, {Kind: "rocket", Site: "lab"}, {Kind: "heavy", Site: "lab"}},
	},
	"prism": {
		"hq":   {{Kind: "worker"}, {Kind: siphonKind}},
		"yard": {{Kind: "scout"}, {Kind: "guard"}, {Kind: "heavy"}, {Kind: "star", Site: "node"}, {Kind: "pulse", Site: "node"}, {Kind: "observer", Site: "tower"}},
	},
}

func (g *Game) ordinaryGates(p *playerState, producer string) ([]ProductionGate, bool) {
	if !g.standard || p == nil {
		return nil, false
	}
	defs, ok := ordinaryProduction[p.Faction]
	if !ok {
		return nil, false
	}
	return defs[producer], true
}
func (g *Game) readyGateSite(p *playerState, kind string) bool {
	for _, e := range g.solids {
		if e.Owner == p.ID && e.Kind == kind && e.HP > 0 && e.Build >= 1 && !e.Moving && e.Morph == 0 {
			return true
		}
	}
	return false
}
func (g *Game) gateAllowed(p *playerState, r ProductionGate) bool {
	if r.Site != "" && !g.readyGateSite(p, r.Site) {
		return false
	}
	if r.Mod != "" {
		ready := false
		for _, e := range g.solids {
			if e.Owner == p.ID && e.Kind == r.Site && e.HP > 0 && e.Build >= 1 && !e.Moving && e.Morph == 0 && e.Mod == r.Mod {
				ready = true
				break
			}
		}
		if !ready {
			return false
		}
	}
	if r.Research != "" {
		t, ok := g.techFor(p.Faction)
		if !ok || t.ID != r.Research || !p.research.complete {
			return false
		}
	}
	return true
}
func (g *Game) gateReason(p *playerState, producer, kind string) error {
	defs, ok := g.ordinaryGates(p, producer)
	if !ok {
		return nil
	}
	for _, r := range defs {
		if r.Kind == kind && !g.gateAllowed(p, r) {
			if r.Site != "" && !g.readyGateSite(p, r.Site) {
				return fmt.Errorf("Постройте своё здание «%s»", g.spec(p, r.Site).Name)
			}
			if r.Mod == "hatch" {
				return fmt.Errorf("Нужен готовый Яйцеклад с завершённым Рассадником")
			}
			if t, ok := g.techFor(p.Faction); ok && r.Research == t.ID {
				return fmt.Errorf("Завершите исследование «%s»", t.Name)
			}
		}
	}
	return nil
}

package sim

// Authoritative Standard durability override. The faction's normal roster
// (hull, speed, weapon) is already applied; Standard rules, live orders and
// encyclopedia call the same override. Historical Classic/arena do not.
func standardDurability(faction, kind string, s Spec) Spec {
	switch kind {
	case "hq":
		s.HP = 2300
	case "tower":
		s.HP, s.Damage, s.Range = 390, 34, 6.4
	case "worker":
		s.Damage, s.Range = 5, 1.1
	}
	// Retune only existing Standard roles. The same spec path is used
	// for orders, spawned actors, the public Rules and Atlas.
	balanceFaction := faction
	if faction == "" {
		// A uniquely owned combatant has the same neutral catalog fallback;
		// common scouts/guards/heavies remain generic until an owner is known.
		for _, f := range []string{"forge", "drift", "prism", BastionFaction} {
			if kind != "heavy" {
				if _, ok := standardUnitBalance[f][kind]; ok {
					balanceFaction = f
					break
				}
			}
		}
	}
	if values, ok := standardUnitBalance[balanceFaction][kind]; ok {
		s.HP, s.Shield, s.Damage = values.hp, values.shield, values.damage
	}
	if faction == "forge" {
		switch kind {
		case "hq", "tower", "heavy", "bulwark":
			s.Armor = 1
		}
	}
	if faction == "prism" && s.Speed == 0 {
		for _, k := range sites {
			if k == kind {
				s.Shield = s.HP / 2
				s.HP -= s.Shield
				break
			}
		}
	}
	return s
}

type balancedBody struct{ hp, shield, damage int }

var standardUnitBalance = map[string]map[string]balancedBody{
	"forge": {
		"repairer": {130, 0, 0}, "bulwark": {200, 0, 12},
		"suppressor": {140, 0, 21}, "heavy": {360, 0, 45},
	},
	"drift": {
		"guide": {90, 0, 0}, "interceptor": {100, 0, 19},
		"rocket": {140, 0, 26}, "heavy": {340, 0, 44},
	},
	"prism": {
		"pulse": {75, 35, 10}, "observer": {60, 30, 0},
		"star": {100, 45, 17}, "heavy": {260, 80, 45},
	},
	BastionFaction: {
		"borer": {150, 0, 12}, "nurse": {120, 0, 0},
		bastionShield: {260, 0, 0}, "heavy": {380, 0, 44},
	},
}

const buildingShieldPause = 10 * Hz

func buildingShieldRecovery(total int) int { return (total*4 + 99) / 100 }

func (g *Game) prismBuilding(e *actor) bool {
	if !g.standard || e.Owner <= 0 || e.spec.Speed > 0 || e.spec.Shield <= 0 {
		return false
	}
	p := g.byPlayer[e.Owner]
	return p != nil && p.Faction == "prism"
}
func (g *Game) delayBuildingShield(e *actor) {
	if g.prismBuilding(e) {
		e.nextShield = max(e.nextShield, g.tick+buildingShieldPause)
	}
}
func (g *Game) rechargeBuilding(e *actor) {
	if e.HP <= 0 || e.Build < 1 || !g.prismBuilding(e) || e.Shield >= e.spec.Shield || g.tick < e.nextShield {
		return
	}
	e.Shield = min(e.spec.Shield, e.Shield+buildingShieldRecovery(e.spec.Shield))
	g.emitSupport("support-shield-self", nil, e)
	e.nextShield = g.tick + Hz
}

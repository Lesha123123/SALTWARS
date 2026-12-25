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

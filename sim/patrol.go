package sim

import "fmt"

const patrolMinLength = .65

// Fixed endpoints, an ordinary walker and no targets. The leg timer is a
// last-resort cap for partial paths that circle indefinitely without failing.
type patrolPlan struct {
	a, b    vec
	until   int
	toStart bool
}

func (g *Game) commandPatrol(p *playerState, selected []*actor, requested vec) error {
	var slots [maxCap + 12]formationSlot
	n := 0
	foundScout := false
	for _, e := range selected {
		if e.Kind != "scout" || e.Build < 1 {
			continue
		}
		foundScout = true
		a := pos(e)
		// Goal placement can depend only on remembered terrain and visible
		// solids. Resolve uncharted real obstructions during normal movement.
		if !g.knownFormationFit(p, requested, e.spec.Radius, e.ID) || distance(a, requested) < patrolMinLength {
			continue
		}
		b := g.spaceFormationSlot(p, e, g.formationGoal(p, e, requested, n), slots[:n])
		if distance(a, b) < patrolMinLength || !g.knownFormationFit(p, b, e.spec.Radius, e.ID) {
			continue
		}
		slots[n] = formationSlot{b, e.spec.Radius}
		n++
		g.applyManual(e, false, "patrol", b, 0)
		e.ord.patrol = patrolPlan{a: a, b: b, until: g.tick + 180*Hz}
	}
	if n == 0 {
		if !foundScout {
			return fmt.Errorf("Для патруля выберите разведчиков")
		}
		return fmt.Errorf("Укажите свободную точку подальше от разведчика")
	}
	return nil
}

func (g *Game) stepPatrol(e *actor) {
	o := &e.ord
	if g.walk(e, o.goal) {
		o.patrol.toStart = !o.patrol.toStart
		if o.patrol.toStart {
			o.goal = o.patrol.a
		} else {
			o.goal = o.patrol.b
		}
		o.patrol.until = g.tick + 180*Hz
		resetRoute(o)
	} else if o.failed >= maxPlanRetries || g.tick >= o.patrol.until {
		setOrder(e, "", vec{}, 0)
	}
}

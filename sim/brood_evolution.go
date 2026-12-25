package sim

import (
	"cmp"
	"fmt"
	"math"
	"slices"
)

const carrierKind = "bastion_carrier"
const (
	carrierCap     = 8
	carrierSight   = 10
	uterusCap      = 12
	uterusHP       = 410
	fleshRange     = 2.15
	organHealTicks = 10 * Hz
	ridgeDamage    = 18
	ridgeHalfWidth = .45
	ridgeCount     = 3
	stingerRange   = 8.
	stingerDamage  = 52
	stingerPierce  = 50
)

var carrierSpec = Spec{Name: "Носитель", Desc: "Медленно летит над скалами, открывает туман независимо от высоты и даёт 8 мест. Не атакует, не добывает соль и не занимает точки.", HP: 310, Radius: .69, Speed: .6, Sight: carrierSight}

// Standard evolution choices are authoritative; Classic retains its old table.
var standardChoices = map[string][2]string{"hq": {"mother", "queen"}, "yard": {"hatch", "flesh"}, "depot": {"carrier", "uterus"}, "tower": {"ridge", "stinger"}, "node": {"tumors", "overgrowth"}}

func (g *Game) evolutionChoices(kind string) ([2]string, bool) {
	if g.standard {
		v, ok := standardChoices[kind]
		return v, ok
	}
	v, ok := choices[kind]
	return v, ok
}
func airborne(e *actor) bool { return e != nil && e.Kind == carrierKind }
func (g *Game) actorProvidedCap(e *actor) int {
	if airborne(e) {
		return carrierCap
	}
	if g.standard && e.Kind == "depot" && e.Mod == "uterus" && e.Morph == 0 {
		return uterusCap
	}
	return providedCap(e.Kind)
}
func (g *Game) cancelBroodMorph(p *playerState, b *actor, target int) error {
	if !g.broodRace(p) || target <= 0 || b.morphID != target || b.Morph <= 0 || b.morphPaid <= 0 {
		return fmt.Errorf("Эта эволюция уже завершена или отменена")
	}
	p.refund((7*b.morphPaid + 5) / 10)
	b.Mod, b.Morph, b.until, b.morphPaid, b.morphID = "", 0, 0, 0, 0
	return nil
}
func (g *Game) completeBroodMorph(e *actor) {
	e.morphPaid, e.morphID = 0, 0
	switch e.Mod {
	case "queen":
		// Existing mechanic is a temporary baseline, not a new balance decision.
		e.MaxHP += 240
		e.HP += 240
		e.spec.Damage = 21
		e.spec.Range = 5
	case "flesh":
		g.refreshFlesh(g.byPlayer[e.Owner])
	case "carrier":
		damage := e.MaxHP - e.HP
		e.Kind, e.spec = carrierKind, carrierSpec
		e.MaxHP = carrierSpec.HP
		e.HP = max(1, e.MaxHP-damage)
		e.Mod = ""
		e.irisSightRadius = 0
		g.grid.dirty = true
		if len(g.iris.pending) > 0 {
			g.wakeSiphonsNear(pos(e), pos(e))
		}
		g.emit("ready", "Носитель: готово", pos(e), 0, e.ID, 1<<e.Owner)
	case "uterus":
		damage := e.MaxHP - e.HP
		e.MaxHP = uterusHP
		e.HP = max(1, e.MaxHP-damage)
		e.spec.HP = uterusHP
	case "ridge":
		// Base attack unchanged; each shot's extra line is resolved separately.
	case "stinger":
		e.spec.Damage = stingerDamage
		e.spec.Range = stingerRange
	case "tumors":
		e.tumorNext = g.tick + tumorTicks
	}
}
func (g *Game) refreshFlesh(p *playerState) {
	if !g.broodRace(p) {
		return
	}
	live := false
	for _, b := range g.solids {
		if b.Owner == p.ID && b.Kind == "yard" && b.HP > 0 && b.Build >= 1 && b.Morph == 0 && b.Mod == "flesh" {
			live = true
			break
		}
	}
	if live == p.fleshActive {
		return
	}
	p.fleshActive = live
	r := baseSpecs["borer"].Range
	if live {
		r = fleshRange
	}
	for _, u := range g.actors {
		if u.Owner == p.ID && u.Kind == "borer" && u.HP > 0 {
			u.spec.Range = r
		}
	}
}
func (g *Game) regenerateOrgan(e *actor) {
	if e.HP <= 0 || e.HP >= e.MaxHP || e.Build < 1 || e.Morph > 0 || e.spec.Speed > 0 || broodBody(e) || !g.broodRace(g.byPlayer[e.Owner]) || g.tick < max(e.lastHit, e.lastShot)+organHealTicks || g.tick < e.nextOrganHeal {
		return
	}
	e.HP++
	g.emitSupport("support-heal-self", nil, e)
	e.nextOrganHeal = g.tick + Hz
}

// Existing melee/short-range roles are already explicit in autoPursuit.
// No new anti-air unit, arbitrary weapon-distance cutoff, or extra reach.
func canTargetActor(e, t *actor) bool {
	if !airborne(t) {
		return true
	}
	if e.Mod == "ridge" && e.Morph == 0 {
		return false
	}
	switch e.Kind {
	case "worker", "heavy", "bulwark", "interceptor", "borer":
		return false
	}
	return e.spec.Damage > 0
}
func (g *Game) flyCarrier(e *actor, goal vec) bool {
	delta := goal.sub(pos(e))
	d := math.Sqrt(delta.len2())
	if d <= carrierSpec.Speed/Hz {
		e.X, e.Y = goal.x, goal.y
		return true
	}
	v := pos(e).add(delta.scale((carrierSpec.Speed / Hz) / d))
	if g.world.cell(v) < 0 {
		return false
	}
	e.X, e.Y = v.x, v.y
	return false
}

// Query mobiles from local buckets. Ground buildings may receive incidental
// damage under the existing rules, but never attract the automatic attack.
type ridgeContact struct {
	a  *actor
	z  vec
	d2 float64
}

func (g *Game) ridgeContacts(e *actor) []ridgeContact {
	origin := pos(e)
	out := make([]ridgeContact, 0, 8)
	consider := func(a *actor) {
		if a.HP <= 0 || a.Kind == "relay" || airborne(a) || !g.enemy(e, a) || !g.canFireAt(e, a) || !g.canSee(g.byPlayer[e.Owner], a) {
			return
		}
		z := pos(a).sub(origin)
		out = append(out, ridgeContact{a, z, z.len2()})
	}
	g.neighbors(origin, e.spec.Range+1, consider)
	for _, b := range g.solids {
		if structureTarget(b) {
			consider(b)
		}
	}
	// Equal contact counts prefer a nearer primary, then a stable ID.
	slices.SortFunc(out, func(a, b ridgeContact) int {
		if c := cmp.Compare(a.d2, b.d2); c != 0 {
			return c
		}
		return cmp.Compare(a.a.ID, b.a.ID)
	})
	return out
}

type ridgeLine struct {
	hits [ridgeCount]*actor
	at   [ridgeCount]float64
	n    int
}

func (g *Game) ridgeLine(e, primary *actor, visible []ridgeContact) ridgeLine {
	var line ridgeLine
	d := pos(primary).sub(pos(e))
	if d.len2() < 1e-8 {
		return line
	}
	u := d.unit()
	for _, v := range visible {
		if v.a == primary {
			continue
		}
		at := v.z.x*u.x + v.z.y*u.y
		// Clip against the centre part of the footprint rather than one point.
		if at <= 0 || at > e.spec.Range || math.Abs(v.z.x*u.y-v.z.y*u.x) > ridgeHalfWidth+.4*v.a.spec.Radius {
			continue
		}
		if line.n == ridgeCount && (at > line.at[ridgeCount-1] || at == line.at[ridgeCount-1] && v.a.ID >= line.hits[ridgeCount-1].ID) {
			continue
		}
		projected := g.world.cell(pos(e).add(u.scale(at)))
		if projected != g.world.cell(pos(v.a)) && !g.world.fireRay(g.world.cell(pos(e)), projected) {
			continue
		}
		i := min(line.n, ridgeCount-1)
		for i > 0 && (at < line.at[i-1] || at == line.at[i-1] && v.a.ID < line.hits[i-1].ID) {
			line.hits[i], line.at[i] = line.hits[i-1], line.at[i-1]
			i--
		}
		line.hits[i], line.at[i] = v.a, at
		line.n = min(ridgeCount, line.n+1)
	}
	return line
}
func (g *Game) ridgeAutoFire(e *actor) bool {
	targets := g.ridgeContacts(e)
	var primary *actor
	var best ridgeLine
	bestScore := -1
	for _, candidate := range targets {
		if structureTarget(candidate.a) {
			continue
		}
		line := g.ridgeLine(e, candidate.a, targets)
		score := 0
		for _, hit := range line.hits[:line.n] {
			if !structureTarget(hit) {
				score++
			}
		}
		if score > bestScore {
			primary, best, bestScore = candidate.a, line, score
			if score == ridgeCount {
				break
			}
		}
	}
	if primary == nil {
		return false
	}
	g.fireWithLine(e, primary, best)
	e.autoFocus, e.focusUntil = primary.ID, g.tick+e.cooldown+Hz
	return true
}

// One shot per recipient ending at their last visible contact. Never send
// another seat the position of a hidden hit or a hidden shooter's bearing.
func (g *Game) emitRidgeShot(e, t *actor, line ridgeLine) {
	origin := pos(e)
	axis := pos(t).sub(origin).unit()
	for _, p := range g.players {
		var end *actor
		var furthest float64
		if g.canSee(p, t) {
			end, furthest = t, distance(pos(t), origin)
		}
		for i := 0; i < line.n; i++ {
			a := line.hits[i]
			if (end == nil || line.at[i] > furthest) && g.canSee(p, a) {
				end, furthest = a, line.at[i]
			}
		}
		if end == nil {
			continue
		}
		q := pos(end)
		projected := origin.add(axis.scale(furthest))
		if g.canSee(p, e) && g.audienceAt(projected)&(1<<p.ID) != 0 {
			q = projected
		}
		g.emit("shot", "", q, e.ID, end.ID, 1<<p.ID)
	}
}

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

var carrierSpec = Spec{Name: "Носитель", Desc: "Медленно летит над скалами и даёт 8 мест. Не атакует, не добывает соль, не ведёт разведку и не занимает точки.", HP: 310, Radius: .69, Speed: .6}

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
func (g *Game) ridgeHits(e, t *actor) {
	origin := pos(e)
	d := pos(t).sub(origin)
	if d.len2() < 1e-8 {
		return
	}
	u := d.unit()
	type lineContact struct {
		a  *actor
		at float64
	}
	var out []lineContact
	for _, v := range g.actors {
		if v == t || v.HP <= 0 || v.Owner == 0 || v.Kind == "relay" || airborne(v) || !g.enemy(e, v) || !g.canSee(g.byPlayer[e.Owner], v) || !g.canFireAt(e, v) {
			continue
		}
		z := pos(v).sub(origin)
		at := z.x*u.x + z.y*u.y
		if at <= 0 || at > e.spec.Range || math.Abs(z.x*u.y-z.y*u.x) > ridgeHalfWidth {
			continue
		}
		out = append(out, lineContact{v, at})
	}
	slices.SortFunc(out, func(a, b lineContact) int {
		if c := cmp.Compare(a.at, b.at); c != 0 {
			return c
		}
		return cmp.Compare(a.a.ID, b.a.ID)
	})
	for _, v := range out[:min(ridgeCount, len(out))] {
		g.hits = append(g.hits, hit{source: e, target: v.a, damage: max(1, ridgeDamage-v.a.spec.Armor)})
	}
}

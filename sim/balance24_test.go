package sim

import (
	"cmp"
	"fmt"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Scripts see exactly the private State a normal participant receives. The
// underlying actors and accounting are measured after the commands, never
// used to give either script a hidden position, item, balance, or timing.
type balanceSide24 struct {
	id                                                                        int
	faction                                                                   string
	state                                                                     State
	home                                                                      vec
	bought                                                                    map[string]int
	military, responsePaid                                                    int
	firstResponse, ready, launch                                              int
	assigned                                                                  int
	lastAim                                                                   vec
	lastThreat, firstSeen, oreAtSight                                         int
	firstDamage, firstWorkerLoss, lowWorkers, mineTicks, armyDamage, armyLost int
	madeAtLaunch                                                              int
}
type balanceTrial24 struct{ phase, atk, def string }

func oneSide24(id int, faction string, s State) *balanceSide24 {
	b := &balanceSide24{id: id, faction: faction, state: s, bought: map[string]int{}, lowWorkers: 100}
	for _, e := range s.Entities {
		if e.Owner == id && e.Kind == "hq" {
			b.home = vec{e.X, e.Y}
			break
		}
	}
	return b
}
func (b *balanceSide24) own(k string, ready bool) []Entity {
	es := make([]Entity, 0, 8)
	for _, e := range b.state.Entities {
		if e.Owner == b.id && (k == "" || e.Kind == k) && (!ready || e.Build >= 1) {
			es = append(es, e)
		}
	}
	return es
}
func bIDs24(a []Entity) []int {
	out := make([]int, 0, len(a))
	for _, e := range a {
		out = append(out, e.ID)
	}
	return out
}
func (b *balanceSide24) form(g *Game, op string, a []Entity, q vec, target int) bool {
	return len(a) > 0 && g.Command(b.id, Command{Op: op, IDs: bIDs24(a), X: q.x, Y: q.y, Target: target}) == nil
}
func (b *balanceSide24) train(g *Game, k string, maxOrder int, response bool) bool {
	if b.bought[k] >= maxOrder {
		return false
	}
	producer := "yard"
	if k == "worker" || k == "scout" || k == headquartersChoice(b.faction) {
		producer = "hq"
	}
	current := b.own(producer, true)
	spec := specFor(b.faction, k)
	// At most one waiting unit per building: no advance payment that artificially
	// stops the paired script financing its ordinary production and economy.
	queued := 0
	for _, e := range current {
		queued += len(e.Queue)
	}
	if queued >= len(current)*2 || b.state.Ore < spec.Cost || b.state.Pop+spec.Pop > b.state.Cap {
		return false
	}
	if g.Command(b.id, Command{Op: "train", IDs: bIDs24(current), Kind: k}) != nil {
		return false
	}
	b.bought[k]++
	if k != "worker" {
		b.military += spec.Cost
		if response {
			b.responsePaid += spec.Cost
			if b.firstResponse == 0 {
				b.firstResponse = g.tick
			}
		}
	}
	return true
}
func (b *balanceSide24) building(g *Game, k string, dir vec, limit int, reactive bool) bool {
	if len(b.own(k, false)) >= limit || b.state.Ore < specFor(b.faction, k).Cost {
		return false
	}
	var w []int
	for _, e := range b.own("worker", true) {
		if e.Action != "build" && len(w) < 2 {
			w = append(w, e.ID)
		}
	}
	if len(w) == 0 {
		return false
	}
	forward := math.Atan2(dir.y, dir.x)
	for _, r := range [...]float64{4.4, 3.8, 5.1, 3.1, 5.7} {
		for _, a := range [...]float64{0, .45, -.45, .9, -.9, 1.5, -1.5, 2.1, -2.1, math.Pi} {
			q := b.home.add(vec{math.Cos(a + forward), math.Sin(a + forward)}.scale(r))
			if g.Command(b.id, Command{Op: "build", IDs: w, Kind: k, X: q.x, Y: q.y}) == nil {
				b.bought[k]++
				if reactive {
					b.responsePaid += specFor(b.faction, k).Cost
					if b.firstResponse == 0 {
						b.firstResponse = g.tick
					}
				}
				return true
			}
		}
	}
	return false
}

// A short manual placement alternative: put the tower to the side of
// the incoming file and assign the closest reachable pair, rather than
// sending the first two old miners through the enemy approach.
func (b *balanceSide24) defenceSite(g *Game, from vec) bool {
	if len(b.own("tower", false)) > 0 || b.state.Ore < specFor(b.faction, "tower").Cost {
		return false
	}
	dir := from.sub(b.home).unit()
	if dir == (vec{}) {
		dir = vec{1, 0}
	}
	side := vec{-dir.y, dir.x}
	type candidate struct {
		q       vec
		workers []Entity
		burden  float64
	}
	var options []candidate
	for _, front := range [...]float64{1.35, .2, -.8, 2.4} {
		for _, lateral := range [...]float64{3.1, -3.1, 3.8, -3.8, 2.6, -2.6} {
			q := b.home.add(dir.scale(front)).add(side.scale(lateral))
			var near []Entity
			for _, w := range b.own("worker", true) {
				if w.Action != "build" {
					near = append(near, w)
				}
			}
			if len(near) == 0 {
				return false
			}
			slices.SortStableFunc(near, func(a, b Entity) int {
				return cmp.Compare(distance(vec{a.X, a.Y}, q), distance(vec{b.X, b.Y}, q))
			})
			near = near[:min(2, len(near))]
			score := 0.0
			for _, w := range near {
				score += distance(vec{w.X, w.Y}, q)
			}
			options = append(options, candidate{q, near, score})
		}
	}
	slices.SortStableFunc(options, func(a, b candidate) int { return cmp.Compare(a.burden, b.burden) })
	for _, c := range options {
		err := g.Command(b.id, Command{Op: "build", IDs: bIDs24(c.workers), Kind: "tower", X: c.q.x, Y: c.q.y})
		if err == nil {
			b.bought["tower"]++
			b.responsePaid += specFor(b.faction, "tower").Cost
			if b.firstResponse == 0 {
				b.firstResponse = g.tick
			}
			return true
		}
	}
	return false
}

func (b *balanceSide24) enemy(close float64, phase string) (bool, vec) {
	best := close * close
	var pos vec
	for _, e := range b.state.Entities {
		if e.Owner <= 0 || e.Owner == b.id || (phase == "early" && e.Kind != "scout" && e.Kind != "bulwark" && e.Kind != "pulse") ||
			(phase == "late" && e.Kind != "guard" && e.Kind != "heavy" && e.Kind != "interceptor") {
			continue
		}
		q := vec{e.X, e.Y}
		if d := q.sub(b.home).len2(); d < best {
			best, pos = d, q
		}
	}
	return pos != (vec{}), pos
}
func (b *balanceSide24) armed() []Entity {
	var es []Entity
	for _, e := range b.state.Entities {
		s := baseSpecs[e.Kind]
		if e.Owner == b.id && e.Build >= 1 && s.Speed > 0 && s.Damage > 0 {
			es = append(es, e)
		}
	}
	return es
}
func aim24(b *balanceSide24, army []Entity, early, react bool) (int, vec) {
	if len(army) == 0 {
		return 0, vec{}
	}
	center := vec{}
	for _, e := range army {
		center = center.add(vec{e.X, e.Y})
	}
	center = center.scale(1 / float64(len(army)))
	best := math.Inf(1)
	var chosen Entity
	for _, e := range b.state.Entities {
		if e.Owner <= 0 || e.Owner == b.id || e.Kind == "relay" || e.HP <= 0 {
			continue
		}
		q := vec{e.X, e.Y}
		if react && distance(q, b.home) > 12 {
			continue
		}
		s := baseSpecs[e.Kind]
		d := distance(q, center)
		if d > 9.5 {
			continue
		}
		if early && !react && e.Kind == "worker" {
			d -= 4
		}
		if !early && s.Damage > 0 {
			d -= 2.2
		}
		if e.HP < e.MaxHP/3 {
			d -= 1.4
		}
		if e.ID == b.assigned {
			d -= 1.2
		}
		if e.Kind == "hq" {
			d += 2.5
		}
		if d < best {
			best, chosen = d, e
		}
	}
	return chosen.ID, vec{chosen.X, chosen.Y}
}
func (b *balanceSide24) fight(g *Game, a []Entity, goal vec, early, react bool, split bool) {
	if len(a) == 0 {
		return
	}
	// Mixed armies take the same approach as mass armies until a real contact;
	// then the fast wing takes a different flank rather than all chasing one ID.
	if split && !early && len(a) >= 4 {
		var close, far []Entity
		for _, e := range a {
			if e.Kind == "heavy" {
				close = append(close, e)
			} else {
				far = append(far, e)
			}
		}
		if len(close) > 0 && len(far) > 0 {
			side := goal.sub(b.home).unit()
			side = vec{-side.y, side.x}
			for i, group := range [][]Entity{close, far} {
				t, _ := aim24(b, group, early, react)
				if t != 0 {
					for _, e := range group {
						if e.Target != t {
							b.form(g, "attack", []Entity{e}, vec{}, t)
						}
					}
					continue
				}
				q := goal.add(side.scale((float64(i) - .5) * 3))
				var fresh []Entity
				for _, e := range group {
					if e.Action == "idle" || e.Action == "hold" {
						fresh = append(fresh, e)
					}
				}
				b.form(g, "assault", fresh, q, 0)
			}
			return
		}
	}
	t, _ := aim24(b, a, early, react)
	if t != 0 {
		b.assigned = t
		var fresh []Entity
		for _, e := range a {
			if e.Target != t {
				fresh = append(fresh, e)
			}
		}
		b.form(g, "attack", fresh, vec{}, t)
		return
	}
	b.assigned = 0
	var fresh []Entity
	for _, e := range a {
		if b.launch == g.tick || e.Action == "idle" || e.Action == "hold" {
			fresh = append(fresh, e)
		}
	}
	if len(fresh) > 0 {
		b.form(g, "assault", fresh, goal, 0)
	}
}
func (b *balanceSide24) eco(g *Game, want int) {
	for range 4 {
		if !b.train(g, "worker", want-3, false) {
			break
		}
	}
}
func (b *balanceSide24) nominate(g *Game, plan string, react bool) {
	switch plan {
	case "scouts":
		for range 3 {
			if !b.train(g, "scout", 4, react) {
				break
			}
		}
	case "roles":
		k := headquartersChoice(b.faction)
		// 3 scouts and the HQ faction's alternative, roughly the same outlay as 4 scouts.
		if b.bought["scout"] >= 1 {
			b.train(g, k, 1, react)
		}
		for range 3 {
			if !b.train(g, "scout", 3, react) {
				break
			}
		}
	case "guards":
		for range 4 {
			if !b.train(g, "guard", 8, react) {
				break
			}
		}
	case "lean_mix":
		if b.bought["guard"] < 2 {
			b.train(g, "guard", 2, react)
			return
		}
		if b.bought["heavy"] < 1 {
			b.train(g, "heavy", 1, react)
			return
		}
		b.train(g, "guard", 4, react)
		b.train(g, "heavy", 2, react)
	case "heavy_first":
		if b.bought["heavy"] == 0 {
			b.train(g, "heavy", 1, react)
			return
		}
		if b.bought["guard"] < 2 {
			b.train(g, "guard", 2, react)
			return
		}
		if b.bought["heavy"] < 2 {
			b.train(g, "heavy", 2, react)
			return
		}
		b.train(g, "guard", 4, react)
	case "mix", "split", "retreat":
		// Interleave orders across available yards at the same stage, rather than
		// train guards first and leave both counters behind the timed attack.
		b.train(g, "guard", 4, react)
		b.train(g, "heavy", 2, react)
	}
}
func observeDamage24(g *Game, b *balanceSide24, prev map[int][2]int, meta map[int]string) {
	// Book-keeping only. From an actor's damage without revealing the source.
	for _, e := range g.actors {
		if e.Owner != b.id {
			continue
		}
		p, ok := prev[e.ID]
		if b.firstDamage == 0 && ok && e.HP < p[0] {
			b.firstDamage = g.tick
		}
		if baseSpecs[e.Kind].Damage > 0 && baseSpecs[e.Kind].Speed > 0 && ok {
			b.armyDamage += max(0, p[0]-e.HP)
		}
		prev[e.ID] = [2]int{e.HP, g.tick}
		meta[e.ID] = e.Kind
	}
	for id, p := range prev {
		if p[1] == g.tick {
			continue
		}
		k := meta[id]
		s := baseSpecs[k]
		if k == "worker" && b.firstWorkerLoss == 0 {
			b.firstWorkerLoss = g.tick
		}
		if s.Damage > 0 && s.Speed > 0 {
			b.armyLost += s.Cost
			b.armyDamage += p[0]
		}
		delete(prev, id)
		delete(meta, id)
	}
	workers, mine := 0, 0
	for _, e := range g.actors {
		if e.Owner == b.id && e.Kind == "worker" {
			workers++
			if e.ord.kind == "mine" {
				mine++
			}
		}
	}
	if b.firstSeen != 0 {
		b.lowWorkers = min(b.lowWorkers, workers)
		if mine >= 3 {
			b.mineTicks++
		}
	}
}
func filterBalance24(es []Entity, kind string) []Entity {
	out := es[:0]
	for _, e := range es {
		if e.Kind != kind {
			out = append(out, e)
		}
	}
	return out
}

func (b *balanceSide24) scoutScreen(g *Game, mid vec, seen bool) {
	b.train(g, "scout", 1, false)
	for _, sc := range b.own("scout", true) {
		ahead := mid.sub(b.home).unit()
		q := b.home.add(ahead.scale(12))
		if seen {
			q = b.home.add(ahead.scale(2.4))
		}
		if sc.Action != "move" && distance(vec{sc.X, sc.Y}, q) > .6 ||
			sc.Action == "move" && distance(vec{sc.DX, sc.DY}, q) > .8 {
			b.form(g, "move", []Entity{sc}, q, 0)
		}
	}
}

func runBalanceTrial24(t *testing.T, m, f string, seed int64, aid int, tr balanceTrial24) []string {
	t.Helper()
	did := 3 - aid
	g := New(Config{Players: []Player{{ID: 1, Faction: f}, {ID: 2, Faction: f}}, Map: m, Objective: "elimination", Seed: seed})
	a, d := oneSide24(aid, f, g.View(aid)), oneSide24(did, f, g.View(did))
	middle := vec{float64(a.state.W) / 2, float64(a.state.H) / 2}
	direction := middle.sub(a.home).unit()
	publicOpposite := middle.scale(2).sub(a.home)
	ap := publicOpposite.sub(direction.scale(3.2))
	dp := d.home.add(middle.sub(d.home).unit().scale(3))
	var firstFront, heldAway, mined120, atkMined120, atkArmy120, defArmy120, aGuardAt, aHeavyAt, dGuardAt, dHeavyAt, firstDefFront int
	var dTowerReady, dHeavyReady, aSpentAt, dSpentAt, aMinesAt, dMinesAt, aYardsAt, dYardsAt, arrivalArmy int
	var beforeFight, atRaid bool
	prevA, prevD := map[int][2]int{}, map[int][2]int{}
	metaA, metaD := map[int]string{}, map[int]string{}
	early := tr.phase == "early"
	cutoff := 300 * Hz
	if early {
		cutoff = 120 * Hz
	}
	for g.tick < cutoff && !g.over {
		if g.tick%5 == 0 {
			a.state, d.state = g.View(aid), g.View(did)
			af, df := a.armed(), d.armed()
			st := g.tick / Hz
			screen := tr.def == "scout_screen" || tr.def == "react_mix_scout"
			hear := 13.0
			if screen {
				hear = 27
			}
			seen, from := d.enemy(hear, tr.phase)
			if screen && (early || st >= 68) {
				d.scoutScreen(g, middle, seen)
				// Its role is information; don't retask the scout into the combat
				// stack with a different order each frame.
				df = filterBalance24(df, "scout")
			}
			if seen {
				if d.firstSeen == 0 {
					d.firstSeen, d.oreAtSight = g.tick, d.state.Ore
				}
				d.lastThreat = g.tick
			}
			if early {
				a.nominate(g, tr.atk, false)
				if g.tick >= 30*Hz && len(af) >= 2 && a.launch == 0 {
					a.launch = g.tick
					a.madeAtLaunch = len(af)
				}
				react := tr.def != "eco" && d.firstSeen > 0 && g.tick >= d.firstSeen+Hz
				if tr.def == "tower_prebuilt" {
					d.building(g, "tower", middle.sub(d.home), 1, false)
				}
				if !react && g.tick < 52*Hz {
					d.eco(g, 6)
				}
				if react {
					bearing := from.sub(d.home)
					if from == (vec{}) {
						bearing = middle.sub(d.home)
					}
					switch tr.def {
					case "tower", "tower_evac", "tower_prebuilt", "scout_screen":
						if d.building(g, "tower", bearing, 1, true) {
							// The next command must respect the builders selected just now.
							d.state = g.View(did)
						}
					case "tower_tactical":
						if d.defenceSite(g, from) {
							d.state = g.View(did)
						}
					case "hq_react":
						d.nominate(g, "roles", true)
					}
					if tr.def == "tower_evac" || tr.def == "evac" || tr.def == "scout_screen" || tr.def == "tower_tactical" {
						evac := seen && distance(from, d.home) < 9
						if evac && heldAway == 0 {
							q := d.home.sub(bearing.unit().scale(2.6))
							var endangered []Entity
							for _, w := range d.own("worker", true) {
								if w.Action != "build" {
									endangered = append(endangered, w)
								}
							}
							if d.form(g, "move", endangered, q, 0) {
								heldAway = g.tick
							}
						}
						if heldAway > 0 && !seen && g.tick-d.lastThreat >= 25 {
							var ore, work []Entity
							for _, e := range d.state.Entities {
								if e.Kind == "ore" && distance(vec{e.X, e.Y}, d.home) < 9 {
									ore = append(ore, e)
								}
							}
							for _, e := range d.own("worker", true) {
								if e.Action != "build" {
									work = append(work, e)
								}
							}
							if len(ore) > 0 {
								for i, w := range work {
									d.form(g, "mine", []Entity{w}, vec{}, ore[i%len(ore)].ID)
								}
							}
							heldAway = 0
						}
					}
					d.fight(g, df, dp, true, true, false)
				}
				if a.launch > 0 {
					a.fight(g, af, ap, true, false, false)
				}
			} else {
				a.eco(g, 6)
				d.eco(g, 6)
				react := d.firstSeen > 0 && g.tick >= d.firstSeen+Hz
				armedPlan := tr.def == "ready_guards" || tr.def == "ready_mix" || tr.def == "split" || tr.def == "retreat" ||
					tr.def == "mix120" || tr.def == "guard120" || tr.def == "heavy_first" || tr.def == "fortified" || tr.def == "short_mix" || tr.def == "short_guard" || tr.def == "lean_mix" || tr.def == "lean_mix165"
				for _, b := range []*balanceSide24{a, d} {
					makeArmy := b == a || armedPlan || tr.def != "eco"
					lean := b == d && (tr.def == "lean_mix" || tr.def == "lean_mix165")
					reserve := b == d && tr.def == "react_muster"
					if makeArmy && st >= 10 {
						b.building(g, "yard", middle.sub(b.home), 1, false)
						if st >= 40 && (!lean || b.bought["heavy"] >= 1 && st >= 115) {
							b.building(g, "yard", middle.sub(b.home).scale(-1), 2, false)
						}
					}
					limit, wantCap := 2, 28
					if lean || reserve {
						limit, wantCap = 1, 20
					}
					if makeArmy && st >= 35 && len(b.own("yard", true)) > 0 && b.state.Cap < wantCap &&
						(b.state.Pop+5 >= b.state.Cap || st >= 70) {
						b.building(g, "depot", middle.sub(b.home).scale(-1), limit, false)
					}
				}
				if st >= 28 {
					a.nominate(g, tr.atk, false)
				}
				if tr.def == "fortified" && st >= 58 && len(d.own("yard", true)) > 0 {
					d.building(g, "tower", middle.sub(d.home), 1, false)
				}
				if armedPlan && st >= 28 {
					recipe := "mix"
					if tr.def == "ready_guards" || tr.def == "guard120" || tr.def == "short_guard" {
						recipe = "guards"
					}
					if tr.def == "heavy_first" {
						recipe = "heavy_first"
					}
					if tr.def == "lean_mix" || tr.def == "lean_mix165" {
						recipe = "lean_mix"
					}
					d.nominate(g, recipe, false)
				}
				release := 120
				if armedPlan && tr.def != "mix120" && tr.def != "guard120" && tr.def != "heavy_first" && tr.def != "lean_mix" {
					release = 165
				} // common declared window; not keyed to enemy roster
				attackPoint, defPoint := ap, dp
				if tr.def == "short_mix" || tr.def == "short_guard" {
					if st >= 110 && st < release {
						for _, b := range []*balanceSide24{a, d} {
							in := middle.sub(b.home).unit()
							flank := b.home.add(in.scale(15))
							var fresh []Entity
							for _, e := range b.armed() {
								if e.Action == "idle" && distance(vec{e.X, e.Y}, flank) > .7 {
									fresh = append(fresh, e)
								}
							}
							b.form(g, "move", fresh, flank, 0)
						}
					}
					attackPoint = middle.add(direction.scale(12.5))
					defPoint = attackPoint
				}
				if st >= release && len(af) >= 4 && a.launch == 0 {
					a.launch = g.tick
					a.madeAtLaunch = len(af)
					aGuardAt, aHeavyAt = len(a.own("guard", true)), len(a.own("heavy", true))
					dGuardAt, dHeavyAt = len(d.own("guard", true)), len(d.own("heavy", true))
					aSpentAt, dSpentAt = g.byPlayer[aid].spent, g.byPlayer[did].spent
					aMinesAt, dMinesAt = g.byPlayer[aid].mined, g.byPlayer[did].mined
					aYardsAt, dYardsAt = len(a.own("yard", true)), len(d.own("yard", true))
				}
				if a.launch > 0 {
					a.fight(g, af, attackPoint, false, false, tr.atk == "split")
				}
				if react && tr.def == "react_muster" {
					if heldAway == 0 && seen {
						back := d.home.sub(from.sub(d.home).unit().scale(2.6))
						if d.form(g, "move", d.own("worker", true), back, 0) {
							heldAway = g.tick
							d.form(g, "rally", d.own("yard", true), back, 0)
						}
					}
					d.nominate(g, "heavy_first", true)
				}
				if react && !armedPlan {
					if tr.def == "react_guard" {
						d.nominate(g, "guards", true)
					}
					if tr.def == "react_mix" || tr.def == "react_tower" || tr.def == "react_mix_scout" {
						d.nominate(g, "mix", true)
						if tr.def == "react_tower" && d.state.Ore >= specFor(f, "tower").Cost {
							bearing := from.sub(d.home)
							if from == (vec{}) {
								bearing = middle.sub(d.home)
							}
							d.building(g, "tower", bearing, 1, true)
						}
					}
				}
				if armedPlan || react && (tr.def != "react_muster" || len(df) >= 3 || d.launch != 0) {
					if st >= release && d.launch == 0 && len(df) > 0 {
						d.launch = g.tick
					}
					if d.launch > 0 {
						if tr.def == "retreat" && seen && distance(from, d.home) > 5.2 {
							q := d.home.add(from.sub(d.home).unit().scale(1.7))
							if d.lastAim != q && (d.lastAim == (vec{}) || g.tick%20 == 0) {
								d.form(g, "move", df, q, 0)
								d.lastAim = q
							}
						} else {
							d.fight(g, df, defPoint, false, tr.def != "short_mix" && tr.def != "short_guard", tr.def == "split" || tr.def == "retreat")
						}
					}
				}
				if !beforeFight && st >= 120 {
					beforeFight = true
					mined120 = g.byPlayer[did].mined
					atkMined120 = g.byPlayer[aid].mined
					atkArmy120, defArmy120 = len(af), len(df)
				}
			}
			if firstDefFront == 0 {
				for _, e := range df {
					if distance(vec{e.X, e.Y}, d.home) > 5 {
						firstDefFront = g.tick
						break
					}
				}
			}
			if firstFront == 0 {
				for _, e := range a.state.Entities {
					if e.Owner == aid && baseSpecs[e.Kind].Damage > 0 && baseSpecs[e.Kind].Speed > 0 && distance(vec{e.X, e.Y}, publicOpposite) < 9 {
						firstFront = g.tick
						arrivalArmy = len(af)
						break
					}
				}
			}
			if dTowerReady == 0 && len(d.own("tower", true)) > 0 {
				dTowerReady = g.tick
			}
			if dHeavyReady == 0 && len(d.own("heavy", true)) > 0 {
				dHeavyReady = g.tick
			}
			if d.firstSeen > 0 && !atRaid {
				for _, e := range d.state.Entities {
					if e.Owner == did && e.Build >= 1 && (e.Kind == "tower" || baseSpecs[e.Kind].Damage > 0 && baseSpecs[e.Kind].Speed > 0) {
						d.ready = g.tick
						atRaid = true
						break
					}
				}
			}
		}
		g.Step()
		observeDamage24(g, a, prevA, metaA)
		observeDamage24(g, d, prevD, metaD)
	}
	for _, p := range g.players {
		if startOre+p.mined+p.reserveGrant+p.refunded-p.spent != p.ore {
			t.Fatalf("unbalanced ore: seed=%d id=%d start=180 %+v", seed, p.ID, p)
		}
	}
	if tr.atk != "none" && (a.launch == 0 || a.military == 0) {
		t.Fatalf("attack not issued: %s %s %s %d", m, f, tr.atk, seed)
	}
	if a.bought["guard"] > 0 && early {
		t.Fatal("late plan in early window")
	}
	if d.firstResponse != 0 && (d.firstSeen == 0 || d.firstResponse < d.firstSeen+Hz) {
		t.Fatal("defender reacted to hidden knowledge")
	}
	a.state, d.state = g.View(aid), g.View(did)
	dhp, dworkers := 0, len(d.own("worker", true))
	for _, e := range d.own("hq", false) {
		dhp = e.HP
	}
	u := []int{aid, g.tick, a.launch, a.madeAtLaunch, firstFront, d.firstSeen, d.oreAtSight, d.firstResponse, d.ready, d.firstDamage, d.firstWorkerLoss,
		dhp, dworkers, d.lowWorkers, d.mineTicks, g.byPlayer[did].mined, g.byPlayer[aid].mined, mined120, atkMined120, atkArmy120, defArmy120,
		a.military, d.military, d.responsePaid, a.armyLost, d.armyLost, a.armyDamage, d.armyDamage,
		a.bought["scout"], a.bought["guard"], a.bought["heavy"], d.bought["scout"], d.bought["guard"], d.bought["heavy"], d.bought["tower"],
		g.byPlayer[aid].ore, g.byPlayer[did].ore, g.byPlayer[aid].spent, g.byPlayer[did].spent, g.winner, aGuardAt, aHeavyAt, dGuardAt, dHeavyAt, firstDefFront, dTowerReady, dHeavyReady, aSpentAt, dSpentAt, aMinesAt, dMinesAt, aYardsAt, dYardsAt, arrivalArmy}
	row := []string{m, f, fmt.Sprint(seed), tr.phase, tr.atk, tr.def}
	for _, n := range u {
		row = append(row, strconv.Itoa(n))
	}
	return row
}

func TestBalance24Discovery(t *testing.T) {
	out, done := scenario21Writer(t, "SIM24_CSV", strings.Fields("map faction seed phase atk def attacker tick launch launched first_front first_seen ore_at_sight first_response ready first_damage first_worker_loss hq_hp workers min_workers mine_ticks d_mined a_mined d_mined120 a_mined120 a_army120 d_army120 a_military d_military response_paid a_military_lost d_military_lost a_army_damage d_army_damage a_paid_scout a_paid_guard a_paid_heavy d_paid_scout d_paid_guard d_paid_heavy d_paid_tower a_ore d_ore a_spent d_spent winner a_guards_at_launch a_heavies_at_launch d_guards_at_launch d_heavies_at_launch first_def_front d_tower_ready d_heavy_ready a_spent_launch d_spent_launch a_mined_launch d_mined_launch a_yards_launch d_yards_launch a_army_at_arrival"))
	defer done()
	trials := []balanceTrial24{
		{"early", "scouts", "eco"}, {"early", "scouts", "tower"}, {"early", "scouts", "tower_evac"}, {"early", "scouts", "hq_react"}, {"early", "roles", "tower_evac"}, {"early", "scouts", "evac"}, {"early", "scouts", "tower_prebuilt"}, {"early", "scouts", "scout_screen"}, {"early", "scouts", "tower_tactical"}, {"early", "none", "eco"}, {"early", "none", "tower_prebuilt"},
		{"late", "guards", "eco"}, {"late", "guards", "react_guard"}, {"late", "guards", "react_mix"}, {"late", "guards", "react_tower"},
		{"late", "guards", "ready_guards"}, {"late", "guards", "ready_mix"}, {"late", "guards", "split"}, {"late", "guards", "retreat"}, {"late", "guards", "react_mix_scout"}, {"late", "guards", "mix120"}, {"late", "guards", "guard120"}, {"late", "guards", "heavy_first"},
		{"late", "guards", "short_mix"}, {"late", "guards", "short_guard"},
		{"late", "guards", "fortified"}, {"late", "split", "fortified"}, {"late", "guards", "lean_mix"}, {"late", "guards", "lean_mix165"}, {"late", "guards", "react_muster"},
	}
	for _, m := range []string{"ring", "delta"} {
		for _, f := range []string{"forge", "drift", "prism"} {
			for _, seed := range []int64{240110, 240213} {
				for _, aid := range []int{1, 2} {
					for _, tr := range trials {
						if s := os.Getenv("SIM24_PHASE"); s != "" && tr.phase != s {
							continue
						}
						if s := os.Getenv("SIM24_PLANS"); s != "" && !strings.Contains(","+s+",", ","+tr.def+",") {
							continue
						}
						if err := out.Write(runBalanceTrial24(t, m, f, seed, aid, tr)); err != nil {
							t.Fatal(err)
						}
					}
				}
			}
		}
	}
}

package sim

import (
	"math"
	"sort"
)

const constructionSight = 4

// A transient firing-phase sight does not mark terrain explored in a
// client's durable memory. Only the completed tick is reported to clients.
func (g *Game) refreshSight() {
	for _, s := range g.teamSight {
		clear(s)
	}
	for _, e := range g.actors {
		if e.HP <= 0 || e.Owner <= 0 || e.Kind == "relay" || e.spec.Sight <= 0 {
			continue
		}
		r := g.sightRadius(g.byPlayer[e.Owner], e, g.tick)
		// Radius growth can expose a vein without any movement: an ally's
		// pulse, a halted observer or completed research. Observe it inside
		// the existing sight pass. Only reveal retries grants, using the
		// completed frame; the firing-phase pass merely marks an event.
		if g.iris.granted != nil && e.irisSightRadius != r {
			if r > e.irisSightRadius && len(g.iris.pending) > 0 {
				g.wakeSiphonsMoved(e, pos(e), pos(e), true)
			}
			e.irisSightRadius = r
		}
		if r == 0 {
			continue
		} // even the centre cell must remain dark
		s := g.teamSight[g.team(e.Owner)]
		from := g.world.cell(pos(e))
		if g.standard && airborne(e) {
			g.world.revealAir(from, r, s)
			continue
		}
		for _, i := range g.world.visibleFrom(from, r) {
			s[i] = 2
		}
	}
}

// sightRadius is the radius used for cell visibility, before terrain occlusion.
func standardSight(kind, faction string, raw float64, researched, stationary, pulse bool) int {
	if raw <= 0 {
		return 0
	}
	switch kind {
	case carrierKind:
		return carrierSight
	case "scout":
		if faction == "prism" {
			return 14
		}
		return 12
	case "observer":
		if stationary {
			if researched {
				return 15
			}
			return 13
		}
		if researched {
			return 11
		}
	case "lab":
		if faction == "drift" && pulse {
			return 13
		}
	}
	return 10
}

func (g *Game) sightRadius(p *playerState, e *actor, tick int) int {
	if e.assemblyYard != 0 {
		return 0
	}
	r := int(e.spec.Sight)
	if g.standard {
		r = standardSight(e.Kind, p.Faction, e.spec.Sight, p.research.complete, e.still >= 2*Hz,
			e.Build >= 1 && !e.Moving && tick >= 0 && tick%(8*Hz) < 2*Hz)
	} else {
		if e.Kind == "lab" && e.Build >= 1 && !e.Moving && p.Faction == "drift" && tick >= 0 && tick%(8*Hz) < 2*Hz {
			r = 11
		}
		if e.Kind == "observer" && e.still >= 2*Hz {
			r = 11
			if p.research.complete {
				r = 13
			}
		}
	}
	if e.Build < 1 {
		if g.standard {
			// Paid field plans are not actors. A real foundation still needs
			// the builder to have arrived (or physical work to have begun).
			// Assembly hulls and zero-sight creatures never provide vision.
			if e.spec.Speed > 0 || !e.started && e.Build <= 0 {
				return 0
			}
			return min(constructionSight, r)
		}
		r = min(2, r)
	}
	return r
}

func (g *Game) reveal() {
	g.refreshSight()
	g.retryIrisGrants()
	if g.standard {
		g.rememberFogObjects()
		g.rememberPlacementBlocks()
	}
	// Only completed visible frames update active and queued intent.
	for _, e := range g.actors {
		if e.ord.kind != "attack" && len(e.nextOrders) == 0 {
			continue
		}
		p := g.byPlayer[e.Owner]
		if e.ord.kind == "attack" {
			if t := g.alive(e.ord.target); g.canSee(p, t) {
				if g.standard && !canTargetActor(e, t) {
					g.finishField(e, false)
				} else if e.Kind != "tower" || g.canFireAt(e, t) {
					e.ord.goal = pos(t)
				} else {
					g.loseFocus(e)
				}
			} else {
				g.loseFocus(e)
			}
		}
		keep := 0
		for _, n := range e.nextOrders {
			if n.op == "attack" {
				if g.sawDeath(p.ID, n.target) {
					if !g.standard {
						continue
					}
					n.target = 0
				}
				if t := g.alive(n.target); g.canSee(p, t) {
					if g.standard && !canTargetActor(e, t) {
						n.target = 0
					} else {
						n.goal = pos(t)
					}
				}
			}
			e.nextOrders[keep] = n
			keep++
		}
		e.nextOrders = e.nextOrders[:keep]
	}
	for _, p := range g.players {
		for i, s := range g.teamSight[p.Team] {
			if s == 2 {
				p.memory[i] = g.world.terrain[i]
			}
		}
	}
}
func (g *Game) sawDeath(observer, target int) bool {
	for _, d := range g.deaths {
		if d.id == target && d.audience&(1<<observer) != 0 {
			return true
		}
	}
	return false
}

func (g *Game) loseFocus(e *actor) {
	if g.standard && g.sawDeath(e.Owner, e.ord.target) {
		g.finishField(e, true)
		return
	}
	if e.Kind == "tower" || g.sawDeath(e.Owner, e.ord.target) || e.Kind == "suppressor" {
		setOrder(e, "", vec{}, 0)
	} else {
		setOrder(e, "assault", e.ord.goal, 0)
		e.ord.suspect = true
	}
}

func (g *Game) terrainKnown(p *playerState, i int) byte {
	if i < 0 || i >= len(p.memory) {
		return '?'
	}
	if g.teamSight[p.Team][i] == 2 {
		return g.world.terrain[i]
	}
	if v := p.memory[i]; v == '.' || v == '#' {
		return v
	}
	return '?'
}

func (g *Game) canSee(p *playerState, target *actor) bool {
	if target == nil || target.HP <= 0 {
		return false
	}
	// Ownership of a relay does not give sight. Its fixed public waypoint is
	// in Catalog; capture progress and occupants require actual vision.
	if g.exposed(target) {
		return true
	}
	if target.Owner == p.ID && target.Kind != "relay" {
		return true
	}
	i := g.world.cell(pos(target))
	return i >= 0 && g.teamSight[p.Team][i] == 2
}

// audienceAt is sampled when the message occurs, so moving a unit later never
// discloses an event which happened out of view.
func (g *Game) audienceAt(p vec) uint16 {
	i := g.world.cell(p)
	if i < 0 {
		return 0
	}
	var mask uint16
	for _, u := range g.players {
		if g.teamSight[u.Team][i] == 2 {
			mask |= 1 << u.ID
		}
	}
	return mask
}
func (g *Game) emit(kind, text string, point vec, from, target int, mask uint16) {
	g.emitReport(kind, text, point, from, target, mask, Event{})
}

func (g *Game) emitReport(kind, text string, point vec, from, target int, mask uint16, meta Event) {
	for _, p := range g.players {
		if mask&(1<<p.ID) == 0 {
			continue
		}
		// Reports are local to the recipient. An unseen battle must never
		// evict a player's alarm, and cosmetic shot bursts yield to alerts.
		if len(p.events) >= maxEvents {
			drop := -1
			for i, old := range p.events {
				if old.Kind == "shot" {
					drop = i
					break
				}
			}
			if drop < 0 && kind == "shot" {
				continue
			}
			drop = max(0, drop)
			copy(p.events[drop:], p.events[drop+1:])
			p.events = p.events[:maxEvents-1]
		}
		g.nextEvent[p.ID]++
		ev := meta
		ev.ID, ev.Tick, ev.Kind, ev.Text, ev.X, ev.Y = g.nextEvent[p.ID], g.tick, kind, text, point.x, point.y
		if g.canSee(p, g.alive(from)) {
			ev.From = from
		}
		if g.canSee(p, g.alive(target)) {
			ev.Target = target
		}
		p.events = append(p.events, ev)
	}
}

// Position stays in the same tile after truncation. One hundredth of a tile
// is finer than the rendered scene needs and avoids shipping arbitrary 64-bit
// float mantissas in each of hundreds of entities every snapshot.
func wirePos(x float64) float64      { return math.Floor(x*100) / 100 }
func wireProgress(x float64) float64 { return math.Round(x*1000) / 1000 }

func (g *Game) View(id int) State {
	s := State{Tick: g.tick, EndTick: g.end, W: g.world.width(), H: g.world.width(),
		Objective: g.objective, Elevation: g.world.elevation, Deposits: append([]Objective(nil), g.deposits...), BaseSites: append([]Objective(nil), g.baseSites...), Stations: make([]Station, 0, len(g.stations)),
		Entities: []Entity{}, Scores: []Score{}, Events: []Event{},
		Over: g.over, Winner: g.winner, Reason: g.reason}
	if g.objective == "control" {
		s.Goal = relayGoal
	}
	for _, e := range g.stations {
		s.Stations = append(s.Stations, Station{X: wirePos(e.X), Y: wirePos(e.Y), Owner: e.Owner})
	}
	if id < 1 || id > 8 || g.byPlayer[id] == nil {
		return s
	}
	p := g.byPlayer[id]
	s.Ore = p.ore
	if g.irisRace(p) && !p.out {
		s.IrisConstruction = &IrisConstructionState{}
	}
	if g.standard {
		s.PlacementBlocks = g.hiddenKnownBlocks(p)
		s.BuildBlocked = g.blockedBuildView(p, s.PlacementBlocks)
		s.PublicTerrain = g.publicTerrain
		s.OreMemory = append([]int(nil), p.oreMemory...)
		s.RememberedBuildings = g.hiddenBuildingMemory(p)
	}
	s.Technologies = g.technologyView(p)
	s.Pop, s.Cap = g.used(id)
	// Reserve slices for this player's visible objects only. Growing a
	// large []Entity repeatedly used to copy an entire army several times
	// per snapshot. No storage is shared with a previous or another view.
	visible := 0
	relays := make([]*actor, 0, 5)
	for _, e := range g.actors {
		if !g.canSee(p, e) {
			continue
		}
		visible++
		if e.Kind == "relay" {
			relays = append(relays, e)
		}
	}
	s.Entities = make([]Entity, 0, visible)
	s.Events = make([]Event, 0, len(p.events)+len(p.supportEvents))
	s.Scores = make([]Score, 0, len(g.players))
	fog := make([]byte, g.world.width()*g.world.width())
	terrain := make([]byte, len(fog))
	for i, v := range g.teamSight[p.Team] {
		switch {
		case v == 2:
			fog[i] = '2'
			terrain[i] = g.world.terrain[i]
		case p.memory[i] == '.' || p.memory[i] == '#':
			fog[i] = '1'
			terrain[i] = p.memory[i]
		default:
			fog[i] = '0'
			terrain[i] = '?'
		}
	}

	s.Field = g.fieldView(p)
	s.ForbiddenBuild = g.forbiddenSlimeView(p)

	for _, e := range g.actors {
		if !g.canSee(p, e) {
			continue
		}
		if g.exposed(e) {
			i := g.world.cell(pos(e))
			if i >= 0 && fog[i] != '2' {
				fog[i] = '1'
				terrain[i] = g.world.terrain[i]

			}
		}
		v := e.Entity
		if g.standard && e.Morph > 0 {
			v.MorphTotal = standardEvolutionSeconds
		}
		if g.standard {
			v.MaxShield = e.spec.Shield
		}
		v.X, v.Y = wirePos(v.X), wirePos(v.Y)
		v.Build = wireProgress(v.Build)
		// A nearly complete support building still has no active field.
		// Keep the last fractional tick distinct from completion for all
		// visible clients, including observers of a stalled Iris node.
		if g.standard && e.Kind == "node" && e.Build < 1 && v.Build == 1 {
			if owner := g.byPlayer[e.Owner]; owner != nil && nodeSupportRadius(owner.Faction) > 0 {
				v.Build = .999
			}
		}
		switch e.Kind {
		case "relay":
			n := captureTicks
			if e.Owner != 0 {
				n = stealTicks
			}
			v.Progress = float64(e.claim) / float64(n)
		default:
			if e.Owner == id {
				// Count exact live own state before relying on rounded wire Build.
				if s.IrisConstruction != nil {
					if irisConstructionWorker(e) {
						s.IrisConstruction.Workers++
					}
					if g.irisConstructionSite(e) {
						s.IrisConstruction.Sites++
						// Rounding an unfinished, potentially frozen foundation
						// to .999 or 1 would enable ready-only owner UI and hide
						// cancellation. Preserve the existing .999 boundary.
						v.Build = min(v.Build, .998)
					}
				}
				if g.broodRace(p) && e.Morph > 0 {
					v.MorphOrderID = e.morphID
				}
				if g.broodRace(p) && (e.Kind == "borer" && p.fleshActive || e.Morph == 0 && (e.Mod == "queen" || e.Mod == "stinger")) {
					v.AttackRangeOverride, v.AttackDamageOverride = e.spec.Range, e.spec.Damage
				}
				if g.standard && p.Faction == "forge" && e.dismantleWork > 0 {
					v.DismantleProgress = wireProgress(float64(e.dismantleWork) / martenDismantleTicks)
				}
				if g.standard && p.Faction == "forge" {
					v.Dismantling = e.dismantler != 0
				}
				if !p.out && e.partner > 0 {
					g.writeBastionCover(e, &v)
				}
				v.Produces = g.produces(p, e.Kind)
				v.Action = e.ord.kind
				if e.Kind == "worker" {
					v.Cargo = e.cargo
					v.Extracting = (e.ord.kind == "mine" || e.ord.kind == "mine-once") && e.work > 0 && e.cargo == 0
					v.Delivered = e.delivered
					if e.receiver != 0 && g.canSee(p, g.alive(e.receiver)) {
						v.Receiver = e.receiver
					}
				} else if g.irisRace(p) && e.Kind == siphonKind {
					g.writeSiphonActivity(e, &v)
				}
				if e.cooldown > 0 && e.spec.Damage > 0 && (v.Action == "" || v.Action == "attack" || v.Action == "assault") {
					v.Action = "engage"
				} else if g.standard && e.Kind == "suppressor" && e.ord.kind == "assault" && e.contactReady {
					// The order and its point/queue do not change; show the
					// owner's actual deliberate stationary preparation.
					v.Action = "deploying"
					if e.still >= suppressorSettleTicks {
						v.Action = "deployed"
					}
				}
				if e.Kind == "hq" {
					v.Reserve = "ready"
					if p.reserveGrant > 0 {
						v.Reserve = "spent"
					} else if p.reserveTicks > 0 {
						v.Reserve = "charging"
						v.ReserveSec = (reserveWait - p.reserveTicks + Hz - 1) / Hz
					}
				}
				if fighter(e) {
					for _, r := range relays {
						if pos(e).sub(pos(r)).len2() <= captureRadius*captureRadius && g.world.clearRay(g.world.cell(pos(e)), g.world.cell(pos(r))) {
							v.Holding = true
							break
						}
					}
				}
				if v.Action == "" {
					v.Action = "idle"
				}
				if o := &e.ord; o.kind == "patrol" {
					a, b := o.patrol.a, o.patrol.b
					v.Patrol = &PatrolRoute{AX: wirePos(a.x), AY: wirePos(a.y), BX: wirePos(b.x), BY: wirePos(b.y)}
				}
				if e.ord.kind == "move" || e.ord.kind == "assault" || e.ord.kind == "patrol" || e.ord.kind == "build-plan" || e.ord.kind == "mine-once" || e.ord.kind == "mine-site" || e.ord.kind == "mine-site-once" || e.ord.kind == "deliver" {
					v.DX = wirePos(e.ord.goal.x)
					v.DY = wirePos(e.ord.goal.y)
				}
				if e.ord.kind == "mine" && e.cargo == 0 {
					if i, ok := g.depositIndex[e.ord.target]; ok && !g.seesDeposit(p, i) {
						d := g.deposits[i]
						v.DX, v.DY = d.X, d.Y
					}
				}
				if e.ord.kind != "build-plan" {
					if t := g.alive(e.ord.target); g.canSee(p, t) {
						v.Target = t.ID
					}
				}
				g.writeProductionView(p, e, &v)
				g.writeBroodView(p, e, &v)
			}
		}
		v.Progress = wireProgress(v.Progress)
		s.Entities = append(s.Entities, v)
	}
	for _, q := range g.players {
		t := Score{ID: q.ID, Out: q.out, Score: q.score}
		if q.ID == id || g.over {
			t.Kills = q.kills
			t.Mined = q.mined
			t.Made = q.made
		}
		s.Scores = append(s.Scores, t)
	}
	for _, e := range p.events {
		e.X, e.Y = wirePos(e.X), wirePos(e.Y)
		if !g.canSee(p, g.alive(e.From)) {
			e.From = 0
		}
		if !g.canSee(p, g.alive(e.Target)) {
			e.Target = 0
		}
		s.Events = append(s.Events, e)
	}
	for _, e := range p.supportEvents {
		if e.ID > 0 && g.currentSupport(p, e) {
			e.X, e.Y = wirePos(e.X), wirePos(e.Y)
			s.Events = append(s.Events, e)
		}
	}
	if len(p.supportEvents) > 0 {
		sort.Slice(s.Events, func(i, j int) bool { return s.Events[i].ID < s.Events[j].ID })
	}
	s.Fog, s.Terrain = string(fog), string(terrain)
	return s
}

func (g *Game) rememberPlacementBlocks() {
	for _, p := range g.players {
		for id, m := range p.placementMemory {
			i := g.world.cell(vec{m.X, m.Y})
			if i >= 0 && g.teamSight[p.Team][i] == 2 {
				delete(p.placementMemory, id)
			}
		}
		for _, e := range g.solids {
			if e.Owner == p.ID || e.HP <= 0 || e.Kind == "relay" || !g.canSee(p, e) {
				continue
			}
			if p.placementMemory == nil {
				p.placementMemory = make(map[int]KnownBlock)
			}
			m := KnownBlock{X: e.X, Y: e.Y, Radius: e.spec.Radius}
			if ordinary := siteFootprintRadius(e.Kind, e.spec.Radius); ordinary != e.spec.Radius {
				m.BuildRadius = ordinary
			}
			p.placementMemory[e.ID] = m
			if g.publicTerrain != "" && e.Owner > 0 && g.team(e.Owner) != p.Team && structureTarget(e) {
				if p.enemyMemory == nil {
					p.enemyMemory = make(map[int]RememberedBuilding)
				}
				p.enemyMemory[e.ID] = RememberedBuilding{X: wirePos(e.X), Y: wirePos(e.Y), Owner: e.Owner, Kind: e.Kind, Mod: e.Mod}
			}
		}
	}
}
func (g *Game) hiddenKnownBlocks(p *playerState) []KnownBlock {
	var out []KnownBlock
	for _, m := range p.placementMemory {
		i := g.world.cell(vec{m.X, m.Y})
		if i >= 0 && g.teamSight[p.Team][i] != 2 {
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.X != b.X {
			return a.X < b.X
		}
		if a.Y != b.Y {
			return a.Y < b.Y
		}
		return a.Radius < b.Radius
	})
	return out
}

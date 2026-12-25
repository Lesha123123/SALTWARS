package sim

// The ordinary completion gate is shared with home production. Newly destroyed
// depots must not bypass the existing finished-unit cap.
func (g *Game) hasReleaseCapacity(owner int, kind string) bool {
	live, cap := 0, 0
	for _, u := range g.actors {
		if u.HP > 0 && u.Owner == owner && u.Build >= 1 {
			live += u.spec.Pop
			cap += g.actorProvidedCap(u)
		}
	}
	return live+g.spec(g.byPlayer[owner], kind).Pop <= min(cap, g.supplyLimit())
}

// The producer owns the only clock, reservation and order ID. The hull is a
// physical target, not a second order. No progress is allowed on the tail.
func (g *Game) stepMovingAssembly(b *actor) bool {
	if !g.standard || b.Kind != "yard" || g.byPlayer[b.Owner].Faction != "drift" {
		return false
	}
	q := &b.queue[0]
	if q.done == 0 && q.assemblyGoal == nil && b.rally.enabled && b.rally.vein == 0 && q.kind != "worker" {
		goal := b.rally.goal
		q.assemblyGoal = &goal
	}
	if q.assemblyGoal == nil {
		return false
	}
	u := g.alive(q.hullID)
	// A battlefield kill earlier in this step is committed during removeDead.
	// The next head, if any, gets its first tick on the following simulation step.
	if q.hullID != 0 && u == nil {
		return true
	}
	q.done = min(q.ticks, q.done+1)
	if u == nil {
		in := g.world.middle().sub(g.byPlayer[b.Owner].home).unit()
		spot := g.freeSpotRelative(pos(b).add(in.scale(b.spec.Radius+.65)), q.kind, b.ID, true, in)
		if g.world.cell(spot) < 0 {
			return true
		}
		u = g.createAt(b.Owner, q.kind, spot, false)
		u.assemblyYard, q.hullID = b.ID, u.ID
		goal := g.formationGoal(g.byPlayer[b.Owner], u, *q.assemblyGoal, b.rally.released%9)
		b.rally.released++
		setOrder(u, "move", goal, 0)
	}
	// Keep the physical chassis unfinished while capacity blocks completion,
	// even if the order's work is already at 100%.
	done := q.done
	if done == q.ticks && !g.hasReleaseCapacity(b.Owner, q.kind) {
		done--
	}
	progress := float64(done) / float64(q.ticks)
	// Only add newly assembled HP. Getting hit must never reset accrued damage.
	old := int(u.buildHP)
	base := max(1, u.MaxHP/5)
	built := (u.MaxHP - base) * done / q.ticks
	u.HP = min(u.MaxHP, u.HP+built-old)
	u.buildHP = float64(built)
	u.Build = progress
	if done < q.ticks {
		return true
	}
	u.assemblyYard, u.buildHP = 0, 0
	g.byPlayer[b.Owner].made++
	g.emit("ready", u.spec.Name+": готово", pos(u), 0, u.ID, 1<<b.Owner)
	dropAssemblyHead(b)
	return true
}
func (g *Game) moveAssemblyHull(u *actor) {
	if u.assemblyYard == 0 || u.ord.kind != "move" {
		return
	}
	if g.walk(u, u.ord.goal) || u.ord.failed >= maxPlanRetries {
		setOrder(u, "", vec{}, 0)
	}
}

func dropAssemblyHead(b *actor) {
	b.queue[0] = training{}
	b.queue = b.queue[1:]
}

func (g *Game) discardDeadAssembly(e *actor) {
	// Producer is always allocated before its own hull. On producer loss
	// discard the unfinished hull with its paid queue, without refund.
	if len(e.queue) > 0 && e.queue[0].hullID != 0 {
		if u := g.alive(e.queue[0].hullID); u != nil {
			u.HP = 0
		}
	}
	if b := g.alive(e.assemblyYard); b != nil && len(b.queue) > 0 && b.queue[0].hullID == e.ID {
		dropAssemblyHead(b)
	}
}

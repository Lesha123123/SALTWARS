package sim

import "math"

// Keep map artwork, shutters and collision cells in one coordinate system.
func (g *Game) expandBoard(id string) {
	w := &g.world
	n := w.width()
	old := w.terrain
	children := func(i int) [4]int { j := 4*n*(i/n) + 2*(i%n); return [4]int{j, j + 1, j + 2*n, j + 2*n + 1} }
	w.size = 2 * n
	w.terrain = make([]byte, 4*n*n)
	for i, b := range old {
		for _, j := range children(i) {
			w.terrain[j] = b
		}
	}
	gates := w.passCells
	w.passCells = nil
	for _, i := range gates {
		for _, j := range children(i) {
			w.passCells = append(w.passCells, j)
		}
	}
	for i, h := range w.starts {
		w.starts[i] = h.scale(2)
	}
	for _, p := range g.players {
		p.memory = make([]byte, len(w.terrain))
		g.teamSight[p.Team] = make([]byte, len(w.terrain))
	}
	for _, e := range g.actors {
		e.X *= 2
		e.Y *= 2
	}
	g.grid.dirty = true
	g.deposits = nil
	var ore []*actor
	for _, e := range g.actors {
		if e.Kind == "ore" {
			ore = append(ore, e)
			e.HP *= 3
			e.MaxHP = e.HP
		}
	}
	// Reuse each map's deposit values. Place the home group in a shallow arc
	// with its open side facing the HQ. Vacant starts have identical deposits.
	count, stride := 2, 2
	if fixedBoard(id) {
		count, stride = 3, 3
	}
	if id == reservoirMap {
		stride = 6
	}
	for i, h := range w.publicStarts() {
		group := ore[i*stride : i*stride+count]
		axis := pos(group[0]).sub(h).unit()
		if count == 3 {
			axis = pos(group[1]).sub(h).unit()
		}
		for j := 0; j <= count; j++ {
			angle := (float64(j) - float64(count)/2) * .49
			v := vec{axis.x*math.Cos(angle) - axis.y*math.Sin(angle), axis.y*math.Cos(angle) + axis.x*math.Sin(angle)}
			q := h.add(v.scale(5.2))
			if j == count {
				g.addDeposit(q, group[0].HP, false)
				g.solids[len(g.solids)-1].oreCluster = group[0].ID
			} else {
				group[j].X, group[j].Y = q.x, q.y
				group[j].oreCluster = group[0].ID
			}
		}
	}
	g.deposits = nil
	for _, e := range g.solids {
		if e.Kind == "ore" {
			g.deposits = append(g.deposits, Objective{X: wirePos(e.X), Y: wirePos(e.Y)})
		}
	}
}

func (g *Game) updateHQ(p *playerState) bool {
	h := g.alive(p.hq)
	if h == nil || h.Build < 1 {
		for _, b := range g.solids {
			if b.Owner == p.ID && b.Kind == "hq" && b.HP > 0 && b.Build >= 1 {
				p.hq, p.home = b.ID, pos(b)
				if p.exposeAt > 0 {
					g.emit("ready", "Штаб восстановлен. Постройки снова скрывает туман войны.", p.home, 0, 0, 1<<p.ID)
				}
				p.exposeAt = 0
				return true
			}
		}
		return false
	}
	return true
}

func (g *Game) checkBases() {
	for _, p := range g.players {
		if p.out || g.updateHQ(p) {
			continue
		}
		left := false
		for _, b := range g.solids {
			if b.Owner == p.ID && b.HP > 0 && b.Kind != "relay" {
				left = true
				break
			}
		}
		if !left {
			g.eliminate(p)
			continue
		}
		if p.exposeAt == 0 {
			p.exposeAt = g.tick + 60*Hz
			g.emit("alarm", "Штаб уничтожен! Через 60 с противник увидит ваши постройки.", p.home, 0, 0, 1<<p.ID)
		} else if g.tick == p.exposeAt-10*Hz {
			g.emit("alarm", "До раскрытия построек 10 с!", p.home, 0, 0, 1<<p.ID)
		} else if g.tick == p.exposeAt {
			g.emit("alarm", "Ваши постройки видны противнику", p.home, 0, 0, 1<<p.ID)
		}
	}
}
func (g *Game) exposed(e *actor) bool {
	if e == nil || e.Owner <= 0 || e.Kind == "relay" || e.spec.Speed > 0 || broodBody(e) {
		return false
	}
	p := g.byPlayer[e.Owner]
	return p != nil && !p.out && p.exposeAt > 0 && g.tick >= p.exposeAt
}

// Both endpoints already fit. Between them only a convex rock corner
// can intrude into the swept disk on a single (sub-cell) movement step.
func (w *world) clearStep(a, b vec, r float64) bool {
	if w.contact != nil {
		return w.contactClearStep(a, b, r) && w.gateClearStep(a, b, r, nil)
	}
	d := b.sub(a)
	for y := int(min(a.y, b.y) - r); y <= int(max(a.y, b.y)+r); y++ {
		for x := int(min(a.x, b.x) - r); x <= int(max(a.x, b.x)+r); x++ {
			if w.ground(w.idx(x, y)) {
				continue
			}
			for j := y; j <= y+1; j++ {
				for i := x; i <= x+1; i++ {
					v := vec{float64(i), float64(j)}.sub(a)
					dot := v.x*d.x + v.y*d.y
					if dot > 0 && dot < d.len2() && v.len2()-dot*dot/d.len2() < r*r {
						return false
					}
				}
			}
		}
	}
	return true
}

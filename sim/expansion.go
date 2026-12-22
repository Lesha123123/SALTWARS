package sim

import "math"

// Keep map artwork, shutters and collision cells in one coordinate system.
func (g *Game) expandBoard() {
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
			g.deposits = append(g.deposits, Objective{X: wirePos(e.X), Y: wirePos(e.Y)})
		}
	}
	// Keep the start of each mining route short and leave passage between deposits.
	for _, e := range ore {
		axis := w.middle().sub(pos(e)).unit()
		if axis.len2() < .1 {
			axis = vec{1, 0}
		}
		for _, side := range []float64{-1, 1} {
			found := false
			for ring := 0; ring < 18 && !found; ring++ {
				for j := 0; j < 24; j++ {
					a := side * (math.Pi/2 + float64((j+1)/2)*math.Pi/12*(1-2*float64(j%2)))
					v := vec{axis.x*math.Cos(a) - axis.y*math.Sin(a), axis.x*math.Sin(a) + axis.y*math.Cos(a)}
					q := pos(e).add(v.scale(3.3 + float64(ring)))
					if !w.terrainFits(q, 1.23) || !w.clearRay(w.cell(pos(e)), w.cell(q)) {
						continue
					}
					free := true
					for _, h := range w.publicStarts() {
						if distance(h, q) < 3.15 {
							free = false
							break
						}
					}
					for _, s := range g.actors {
						if distance(pos(s), q) < s.spec.Radius+2.35 {
							free = false
							break
						}
					}
					if free {
						g.addDeposit(q, e.HP, e.rich)
						found = true
						break
					}
				}
			}
		}
	}
}

func (g *Game) checkBases() {
	for _, p := range g.players {
		if p.out || g.alive(p.hq) != nil {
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
	if e == nil || e.Owner <= 0 || e.Kind == "relay" || e.spec.Speed > 0 {
		return false
	}
	p := g.byPlayer[e.Owner]
	return p != nil && !p.out && p.exposeAt > 0 && g.tick >= p.exposeAt
}

// Both endpoints already fit. Between them only a convex rock corner
// can intrude into the swept disk on a single (sub-cell) movement step.
func (w *world) clearStep(a, b vec, r float64) bool {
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

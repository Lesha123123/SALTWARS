package sim

// Only initiative is paced. This mixer never consumes the RNG used to place buildings.
func botScheduleSlot(seed uint64, id int) int {
	z := seed + 0x9e3779b97f4a7c15
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return (int((z^(z>>31))&3) + id - 1) & 3
}

func botAvailable(e *actor) bool {
	return e.Build >= 1 && (e.ord.kind == "" || e.ord.kind == "hold")
}

type botHomeContact struct{ id, since int }

// Recheck at each completed visibility update, not from the next 12-tick AI pass.
// Only two already observed IDs can be pending; unknown geometry is not queried.
func (g *Game) botCheckHomeContacts() {
	for _, p := range g.players {
		if !p.Bot {
			continue
		}
		for i, c := range p.bot.homeContacts {
			if c.id == 0 {
				continue
			}
			e := g.alive(c.id)
			if !g.canSee(p, e) || distance(pos(e), p.home) >= 10 {
				p.bot.homeContacts[i] = botHomeContact{}
			}
		}
	}
}

func (g *Game) botHomeDefense(p *playerState, units, threats []*actor) {
	b := &p.bot
	for _, e := range threats {
		if !g.canSee(p, e) {
			continue
		}
		if b.homeContacts[0].id == e.ID || b.homeContacts[1].id == e.ID {
			continue
		}
		for i, c := range b.homeContacts {
			if c.id == 0 {
				b.homeContacts[i] = botHomeContact{e.ID, g.tick}
				break
			}
		}
	}
	if g.tick < b.nextHomeDefense {
		return
	}
	var selected [2]int
	n := 0
	for _, c := range b.homeContacts {
		t := g.alive(c.id)
		if c.id == 0 || g.tick-c.since < 12 || !g.canSee(p, t) || distance(pos(t), p.home) >= 10 {
			continue
		}
		var choice *actor
		best := 11.
		for _, e := range units {
			// A defender is drawn from the nearby reserve, not recalled from the front.
			if !botAvailable(e) || distance(pos(e), p.home) > 7 || e.ID == selected[0] {
				continue
			}
			if d := distance(pos(e), pos(t)); d < best {
				choice, best = e, d
			}
		}
		if choice == nil {
			continue
		}
		ray := pos(t).sub(p.home)
		q := p.home.add(ray.unit().scale(min(6.85, distance(pos(t), p.home))))
		goal := g.formationGoal(p, choice, q, 0)
		if distance(goal, p.home) > 7 {
			q = pos(choice)
			goal = g.formationGoal(p, choice, q, 0)
		}
		if distance(goal, p.home) > 7 {
			continue
		}
		// An ordinary assault drops unseen contacts and resumes toward the
		// fixed home waypoint; unlike the old explicit attack, it never
		// pursues a last-known enemy across the board.
		if g.Command(p.ID, Command{Op: "assault", IDs: []int{choice.ID}, X: q.x, Y: q.y}) == nil {
			selected[n] = choice.ID
			n++
		}
	}
	if n > 0 {
		b.nextHomeDefense = g.tick + 100
	}
}

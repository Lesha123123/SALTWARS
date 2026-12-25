package sim

import "math"

// An idle bot on its last stock can regain sight without receiving a free
// scout, resources or information. A survey is not a new player-facing order.
const (
	oreSurveyStart     = 165 * Hz
	oreSurveyTrip      = 16 * Hz
	oreSurveyRetry     = 12 * Hz
	oreSurveyMineLease = 40 * Hz
	oreSurveyDanger    = 7.
)

type oreSurvey struct {
	unit, next, until, lastMined    int
	helper, helperVein, receiptVein int
	receipts, expectedCargo         int
	helperGoal                      vec
	goal                            vec
	returning, trial, restricted    bool
	tried                           [8]uint16 // tile+1; a bounded number of visits per dry period
	n                               int
}

func (a *oreSurvey) close(tick int) {
	a.unit, a.until = 0, 0
	a.returning, a.trial = false, false
	a.next = tick + oreSurveyRetry
}
func (a *oreSurvey) visited(i int) bool {
	for _, tile := range a.tried[:a.n] {
		if int(tile) == i+1 {
			return true
		}
	}
	return false
}

func (g *Game) oreSurveyEnemies(p *playerState) []vec {
	var seen []vec
	for _, e := range g.actors {
		if e.HP > 0 && e.Owner > 0 && e.spec.Damage > 0 &&
			g.team(e.Owner) != p.Team && g.canSee(p, e) {
			seen = append(seen, pos(e))
		}
	}
	return seen
}
func oreSurveyThreat(seen []vec, q vec, d float64) bool {
	for _, e := range seen {
		if e.sub(q).len2() <= d*d {
			return true
		}
	}
	return false
}

func (g *Game) surveyWaypoint(p *playerState, worker *actor, seen []vec) (vec, int) {
	a := &p.bot.survey
	// The game's five station centres are public, even if a station has
	// never been seen. Read only their fixed coordinates, not occupancy.
	best, cellID := math.Inf(-1), -1
	var goal vec
	for _, e := range g.actors {
		if e.Kind != "relay" {
			continue
		}
		forward := pos(e).sub(p.home).unit()
		side := vec{-forward.y, forward.x}
		for _, d := range [...]float64{8, 11, 14, 17, 21, 25} {
			for _, ang := range [...]float64{0, .42, -.42, .76, -.76} {
				q := p.home.add(forward.scale(d * math.Cos(ang)).add(side.scale(d * math.Sin(ang))))
				i := g.world.cell(q)
				if i < 0 || a.visited(i) {
					continue
				}
				x, y := g.world.xy(i)
				if x < 2 || y < 2 || x >= g.world.width()-2 || y >= g.world.width()-2 {
					continue
				}
				q = g.world.center(i)
				// Do not reject obstacles the bot has never observed.
				if g.terrainKnown(p, i) == '#' || g.alliedReserveAt(p, q) ||
					oreSurveyThreat(seen, q, oreSurveyDanger+1) {
					continue
				}
				// Rank rough local edges of explored terrain. This evaluates
				// memory only, not the hidden type or ore content of any tile.
				open := 0
				for dy := -4; dy <= 4; dy += 2 {
					for dx := -4; dx <= 4; dx += 2 {
						if dx*dx+dy*dy > 25 || x+dx < 1 || y+dy < 1 ||
							x+dx >= g.world.width()-1 || y+dy >= g.world.width()-1 {
							continue
						}
						if p.memory[g.world.idx(x+dx, y+dy)] == 0 {
							open++
						}
					}
				}
				if open < 3 {
					continue
				}
				if v := float64(open) - .30*distance(pos(worker), q); v > best {
					best, goal, cellID = v, q, i
				}
			}
		}
	}
	return goal, cellID
}

// A moving ally may reveal good local ore during a retreat. Keep normal
// idle mining there, but don't send the entire crew after one speculative
// expedition. A lone newly trained drone isn't proof the route is safe.
func (g *Game) surveyIdleOre(p *playerState, w *actor, seen []vec) *actor {
	if !p.bot.survey.restricted {
		return g.nearestOre(w, true)
	}
	return g.nearestOreWhere(w, true, func(q *actor) bool {
		return pos(q).sub(p.home).len2() <= 100 && !oreSurveyThreat(seen, pos(q), oreSurveyDanger)
	})
}

func (g *Game) surveyReturn(p *playerState, w *actor, a *oreSurvey) bool {
	in := g.world.middle().sub(p.home).unit()
	home := p.home.sub(in.scale(3.3))
	if g.Command(p.ID, Command{Op: "move", IDs: []int{w.ID}, X: home.x, Y: home.y}) != nil {
		return false
	}
	a.goal, a.until, a.returning, a.trial = w.ord.goal, g.tick+oreSurveyTrip, true, false
	return true
}

func (g *Game) enterTrialMine(p *playerState, w, ore *actor, a *oreSurvey) bool {
	if g.Command(p.ID, Command{Op: "mine", IDs: []int{w.ID}, Target: ore.ID}) != nil {
		return false
	}
	a.unit, a.trial, a.restricted = w.ID, true, true
	a.goal, a.until, a.lastMined = pos(ore), g.tick+oreSurveyMineLease, p.mined
	a.receiptVein, a.receipts, a.expectedCargo = ore.ID, 0, 0
	return true
}

// Returns the one worker temporarily excluded from ordinary idle assignment.
// Assume only observations available to the player, issue only normal orders.
func (g *Game) botOreSurvey(p *playerState, workers []*actor, combat, queued int) int {
	if g.irisRace(p) || !p.Bot || p.bot.training {
		return 0
	}
	a := &p.bot.survey
	g.checkSurveyHelper(p, a)
	if a.unit != 0 {
		w := g.alive(a.unit)
		if w == nil || w.Owner != p.ID || w.ord.kind != "" &&
			(!a.trial || w.ord.kind != "mine") && (w.ord.kind != "move" || w.ord.goal != a.goal) {
			// A new job, particularly a build order, takes priority.
			a.close(g.tick)
			return 0
		}
		if a.returning {
			if w.ord.kind == "" || g.tick >= a.until {
				if w.ord.kind == "move" {
					_ = g.Command(p.ID, Command{Op: "stop", IDs: []int{w.ID}})
				}
				a.close(g.tick)
			}
			return w.ID
		}
		seen := g.oreSurveyEnemies(p)
		var ore *actor
		if a.trial && w.ord.kind == "mine" {
			if q := g.alive(w.ord.target); q != nil && g.canSee(p, q) {
				a.goal, ore = pos(q), q
			}
			if a.receiptVein != w.ord.target {
				a.receiptVein, a.receipts = w.ord.target, 0
			} else if a.expectedCargo > 0 && w.cargo == 0 && p.mined > a.lastMined {
				a.receipts++
			}
			a.expectedCargo = w.cargo
			if p.mined != a.lastMined {
				a.until, a.lastMined, a.n = g.tick+oreSurveyMineLease, p.mined, 0
			}
			// Normal mining is already a return to our drop-off if
			// carrying. Don't cancel a delivery and strand its cargo.
			if w.cargo > 0 {
				return w.ID
			}
		} else {
			ore = g.nearestOre(w, true)
		}
		if oreSurveyThreat(seen, pos(w), oreSurveyDanger) || oreSurveyThreat(seen, a.goal, oreSurveyDanger) ||
			ore != nil && oreSurveyThreat(seen, pos(ore), oreSurveyDanger) {
			if g.surveyReturn(p, w, a) {
				return w.ID
			}
		} else if a.trial && w.ord.kind == "mine" {
			if g.tick >= a.until {
				g.surveyReturn(p, w, a)
			} else if a.helper == 0 && a.receipts >= 2 && ore != nil && ore.ID == a.receiptVein && ore.HP >= 100 {
				g.inviteSurveyHelper(p, a, w, workers, ore, seen)
			}
			return w.ID
		} else if ore != nil {
			if pos(ore).sub(p.home).len2() <= 100 {
				if g.Command(p.ID, Command{Op: "mine", IDs: []int{w.ID}, Target: ore.ID}) == nil {
					a.close(g.tick)
				}
			} else {
				g.enterTrialMine(p, w, ore, a)
			}
			return w.ID
		}
		if w.ord.kind == "" || g.tick >= a.until {
			if w.ord.kind == "move" {
				_ = g.Command(p.ID, Command{Op: "stop", IDs: []int{w.ID}})
			}
			a.close(g.tick)
		}
		return w.ID
	}

	// A last resort, not an opening harassment or an alternative build.
	// An army or incoming unit can provide safer vision as it moves.
	if g.tick < oreSurveyStart || g.tick < a.next || (combat != 0 || queued != 0) && !a.restricted ||
		p.ore >= g.spec(p, "scout").Cost || len(workers) == 0 {
		return 0
	}
	a.next = g.tick + oreSurveyRetry
	if p.mined != a.lastMined {
		a.n, a.lastMined = 0, p.mined
	}
	var scout *actor
	var seen []vec
	if a.restricted {
		seen = g.oreSurveyEnemies(p)
	}
	for _, w := range workers {
		if w.ord.kind == "mine" || w.ord.kind == "mine-once" || w.ord.kind == "move" || w.ord.kind == "build-plan" || w.cargo > 0 {
			return 0
		}
		if w.ord.kind == "" {
			// The ordinary idle pass will keep working any safe local ore.
			if g.surveyIdleOre(p, w, seen) != nil {
				return 0
			}
			if scout == nil || w.HP > scout.HP {
				scout = w
			}
		}
	}
	if scout == nil {
		return 0
	}
	if !a.restricted {
		seen = g.oreSurveyEnemies(p)
	}
	if oreSurveyThreat(seen, p.home, oreSurveyDanger+2) || oreSurveyThreat(seen, pos(scout), oreSurveyDanger) {
		return 0
	}
	if a.restricted {
		if ore := g.nearestOre(scout, true); ore != nil && !oreSurveyThreat(seen, pos(ore), oreSurveyDanger) &&
			g.enterTrialMine(p, scout, ore, a) {
			return scout.ID
		}
	}
	if a.n >= len(a.tried) {
		return 0
	}
	goal, i := g.surveyWaypoint(p, scout, seen)
	if i < 0 {
		return 0
	}
	a.tried[a.n] = uint16(i + 1)
	a.n++
	if g.Command(p.ID, Command{Op: "move", IDs: []int{scout.ID}, X: goal.x, Y: goal.y}) != nil {
		return 0
	}
	a.unit, a.goal, a.until = scout.ID, scout.ord.goal, g.tick+oreSurveyTrip
	a.returning, a.trial, a.restricted = false, false, true
	return scout.ID
}

func (g *Game) nearestAutomaticOre(worker *actor) *actor {
	p := g.byPlayer[worker.Owner]
	if p.Bot && p.bot.survey.restricted && worker.ID != p.bot.survey.unit {
		return g.surveyIdleOre(p, worker, g.oreSurveyEnemies(p))
	}
	o := g.nearestOre(worker, true)
	if o == nil && g.standard && !p.Bot {
		o = g.nearestOreWhere(worker, false, func(t *actor) bool {
			i := g.world.cell(pos(t))
			return i >= 0 && p.memory[i] == '.' && !g.alliedReserve(p, t)
		})
	}
	return o
}

// The second worker is allowed only on this individually verified vein.
// It never receives a general remote-mining exemption.
func (g *Game) inviteSurveyHelper(p *playerState, a *oreSurvey, lead *actor, workers []*actor, ore *actor, seen []vec) {
	if len(workers) < 3 {
		return
	} // retain at least one worker away from this trial
	var helper *actor
	for _, w := range workers {
		if w == lead || w.ord.kind != "" || w.cargo != 0 || distance(pos(w), p.home) > 8 ||
			oreSurveyThreat(seen, pos(w), oreSurveyDanger) {
			continue
		}
		if helper == nil || w.HP > helper.HP {
			helper = w
		}
	}
	if helper != nil && g.Command(p.ID, Command{Op: "mine", IDs: []int{helper.ID}, Target: ore.ID}) == nil {
		a.helper, a.helperVein, a.helperGoal = helper.ID, ore.ID, pos(ore)
		// Another helper would require fresh receipts, even if this one
		// was later killed, reassigned or recalled.
		a.receipts = 0
	}
}

func (g *Game) checkSurveyHelper(p *playerState, a *oreSurvey) {
	if a.helper == 0 {
		return
	}
	w := g.alive(a.helper)
	if w == nil || w.Owner != p.ID || w.ord.kind != "mine" || w.ord.target != a.helperVein {
		a.helper, a.helperVein, a.receipts = 0, 0, 0
		return
	}
	if w.cargo > 0 {
		return
	} // normal delivery first
	seen := g.oreSurveyEnemies(p)
	if !a.returning && !oreSurveyThreat(seen, pos(w), oreSurveyDanger) &&
		!oreSurveyThreat(seen, a.helperGoal, oreSurveyDanger) {
		return
	}
	in := g.world.middle().sub(p.home).unit()
	home := p.home.sub(in.scale(3.3))
	if g.Command(p.ID, Command{Op: "move", IDs: []int{w.ID}, X: home.x, Y: home.y}) == nil {
		a.helper, a.helperVein, a.receipts = 0, 0, 0
	}
}

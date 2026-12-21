// Package muster reaches the mobile limit by playing an ordinary economic
// opening, with no simulation internals, hidden state or free production.
// It is used only by release tests and the independent performance tool.
package muster

import (
	"contour/sim"
	"fmt"
	"math"
	"sort"
	"strconv"
)

const Seats = 8
const Full = 36
const expiry = 600 * sim.Hz

var benchmarkPrices = func() map[string]int {
	r := sim.Catalog()
	return map[string]int{"scout": r.Kinds["scout"].Cost, "worker": r.Kinds["worker"].Cost}
}()

type Policy struct {
	RotateStandby bool
	StayHome      bool
}
type Checkpoint struct {
	Tick    int
	Players [Seats]Status
}
type Status struct {
	Player, Workers, Scouts, Depots, Cap, Pop, InTraining int
	Ore, Mined, Made, Lost, Idle, Builders                int
	Remaining, Collecting                                 [2]int
	Sites                                                 [3][2]float64
}
type Record struct {
	Seed                int64
	Mode                string
	Policy              Policy
	Steps               int
	FirstFull, Commands [Seats]int
	Timeline            []Checkpoint
}
type plan struct {
	hq                            sim.Entity
	ores                          [2]sim.Entity
	split                         bool
	starting, expansion, explorer int
	expandSite                    sim.Objective
	parked, commands              int
}

func Config(seed int64) sim.Config {
	c := sim.Config{Seed: seed, Map: "ring", Mode: "teams", Minutes: 15}
	for i := 0; i < Seats; i++ {
		c.Players = append(c.Players, sim.Player{ID: i + 1, Name: "Пилот " + strconv.Itoa(i+1), Team: 1 + i/4, Faction: "forge"})
	}
	return c
}

func dist(a, b sim.Entity) float64 { return math.Hypot(a.X-b.X, a.Y-b.Y) }
func own(s sim.State, id int, kind string) []sim.Entity {
	var a []sim.Entity
	for _, e := range s.Entities {
		if e.Owner == id && e.Kind == kind {
			a = append(a, e)
		}
	}
	return a
}
func ids(u []sim.Entity) []int {
	a := make([]int, len(u))
	for j, e := range u {
		a[j] = e.ID
	}
	return a
}
func (p *plan) init(s sim.State, id int) error {
	hq := own(s, id, "hq")
	if len(hq) != 1 {
		return fmt.Errorf("player %d: unexpected headquarters", id)
	}
	p.hq = hq[0]
	p.starting = len(own(s, id, "worker")) + len(own(s, id, "scout"))
	ores := own(s, 0, "ore")
	sort.SliceStable(ores, func(i, j int) bool { return dist(p.hq, ores[i]) < dist(p.hq, ores[j]) })
	if len(ores) < 2 || dist(ores[1], p.hq) > 11 {
		return fmt.Errorf("player %d: two visible deposits required", id)
	}
	p.ores = [2]sim.Entity{ores[0], ores[1]}
	return nil
}
func (p *plan) count(s sim.State, id int) Status {
	z := Status{Player: id, Cap: s.Cap, Pop: s.Pop, Ore: s.Ore}
	for _, sc := range s.Scores {
		if sc.ID == id {
			z.Mined = sc.Mined
			z.Made = sc.Made
		}
	}
	for _, e := range s.Entities {
		if e.Kind == "ore" {
			for i, v := range p.ores {
				if e.ID == v.ID {
					z.Remaining[i] = e.HP
				}
			}
		}
		if e.Owner != id {
			continue
		}
		switch e.Kind {
		case "hq":
			z.InTraining = len(e.Queue)
		case "worker":
			z.Workers++
			if e.Action == "idle" {
				z.Idle++
			}
			if e.Action == "build" {
				z.Builders++
			}
			if e.Action == "mine" {
				for i, v := range p.ores {
					if e.Target == v.ID {
						z.Collecting[i]++
					}
				}
			}
		case "scout":
			z.Scouts++
		case "depot":
			if e.Build >= 1 {
				if z.Depots < len(z.Sites) {
					z.Sites[z.Depots] = [2]float64{e.X, e.Y}
				}
				z.Depots++
			}
		}
	}
	z.Lost = p.starting + z.Made - z.Workers - z.Scouts
	return z
}
func (p *plan) issue(g *sim.Game, id int, c sim.Command) error {
	if err := g.Command(id, c); err != nil {
		return err
	}
	p.commands++
	return nil
}

func (p *plan) build(g *sim.Game, s sim.State, id, index int) error {
	// Legal sites are selected only from the player's already seen cells.
	var sites []sim.Entity
	for i, v := range s.Fog {
		if v != '2' || s.Terrain[i] != '.' {
			continue
		}
		site := sim.Entity{X: float64(i%s.W) + .5, Y: float64(i/s.W) + .5}
		d := dist(site, p.hq)
		if d < 3.1 || d > 10 {
			continue
		}
		if index == 2 && d > 6.5 {
			continue
		}
		if dist(site, p.ores[0]) < 1.88 || dist(site, p.ores[1]) < 1.88 {
			continue
		}
		sites = append(sites, site)
	}
	rank := func(site sim.Entity) float64 {
		if index == 2 {
			return dist(site, p.hq)
		}
		return math.Abs(dist(site, p.ores[index])-2.25) + .04*dist(site, p.hq)
	}
	sort.SliceStable(sites, func(i, j int) bool { return rank(sites[i]) < rank(sites[j]) })
	crew := own(s, id, "worker")
	for _, site := range sites {
		if p.issue(g, id, sim.Command{Op: "build", IDs: ids(crew), Kind: "depot", X: site.X, Y: site.Y}) == nil {
			return nil
		}
	}
	return fmt.Errorf("no legal depot site for player %d", id)
}
func (p *plan) step(g *sim.Game, s sim.State, z Status, policy Policy) error {
	id := z.Player
	if z.Lost > 0 {
		return fmt.Errorf("premature losses for player %d: %d", id, z.Lost)
	}
	if policy.StayHome {
		var away []int
		for _, w := range own(s, id, "worker") {
			if w.Action == "mine" && w.Target != 0 && w.Target != p.ores[0].ID && w.Target != p.ores[1].ID && w.Target != p.expansion {
				away = append(away, w.ID)
			}
		}
		if len(away) > 0 {
			if err := p.issue(g, id, sim.Command{Op: "stop", IDs: away}); err != nil {
				return err
			}
		}
	}
	if z.Workers >= 8 && z.Depots < 3 {
		if len(own(s, id, "depot")) > z.Depots || s.Ore < 75 {
			return nil
		}
		return p.build(g, s, id, z.Depots)
	}
	if z.Workers == 12 && !p.split {
		workers := own(s, id, "worker")
		for i, v := range p.ores {
			group := ids(workers[i*6 : (i+1)*6])
			if err := p.issue(g, id, sim.Command{Op: "mine", IDs: group, Target: v.ID}); err != nil {
				return err
			}
		}
		p.split = true
	}
	// A third deposit near the expansion route makes the last wave viable
	// without borrowing another seat's economy. Orders remain public moves
	// to a marker, and mining starts only after actual exploration.
	if z.Scouts >= 8 && p.expansion == 0 && p.split {
		var visible sim.Entity
		for _, v := range own(s, 0, "ore") {
			d := dist(v, p.hq)
			if d < 9.5 || d > 16 || v.HP < 90 {
				continue
			}
			if visible.ID == 0 || d < dist(visible, p.hq) {
				visible = v
			}
		}
		if visible.ID != 0 {
			crew := own(s, id, "worker")
			// Leave at least four miners on each home deposit.
			if len(crew) < 12 {
				return fmt.Errorf("player %d: expansion requires 12 workers", id)
			}
			chosen := append(ids(crew[4:6]), ids(crew[10:12])...)
			if err := p.issue(g, id, sim.Command{Op: "mine", IDs: chosen, Target: visible.ID}); err != nil {
				return err
			}
			p.expansion, p.explorer = visible.ID, 0
		} else if p.explorer == 0 {
			best := 16.
			for _, m := range s.Deposits {
				if d := math.Hypot(m.X-p.hq.X, m.Y-p.hq.Y); d >= 9.5 && d < best {
					best, p.expandSite = d, m
				}
			}
			if p.expandSite.X > 0 {
				scout := own(s, id, "scout")[0]
				if err := p.issue(g, id, sim.Command{Op: "move", IDs: []int{scout.ID}, X: p.expandSite.X, Y: p.expandSite.Y}); err != nil {
					return err
				}
				p.explorer = scout.ID
			}
		}
	}
	if policy.RotateStandby && z.Scouts >= 8 && (z.Scouts-p.parked) >= 6 {
		group := ids(own(s, id, "scout"))
		for i := 0; i < len(group); i++ {
			if group[i] == p.explorer {
				group = append(group[:i], group[i+1:]...)
				break
			}
		}
		vx, vy := float64(s.W)/2-p.hq.X, float64(s.H)/2-p.hq.Y
		d := math.Hypot(vx, vy)
		x, y := p.hq.X+6.6*vx/d, p.hq.Y+6.6*vy/d
		if err := p.issue(g, id, sim.Command{Op: "move", IDs: group, X: x, Y: y}); err != nil {
			return err
		}
		p.parked = z.Scouts
	}
	if z.InTraining >= 3 || s.Pop >= s.Cap {
		return nil
	}
	unit := "scout"
	if z.Workers < 8 {
		if z.InTraining > 0 {
			return nil
		}
		unit = "worker"
	} else if z.Workers+z.InTraining < 12 {
		unit = "worker"
	}
	if s.Ore < benchmarkPrices[unit] {
		return nil
	}
	return p.issue(g, id, sim.Command{Op: "train", IDs: []int{p.hq.ID}, Kind: unit})
}

// Prepare executes only normal sim.Command and Step operations. No state is
// edited directly. The resulting Game retains the actual clock and orders.
func Prepare(c sim.Config, policy Policy) (*sim.Game, Record, error) {
	rec := Record{Seed: c.Seed, Policy: policy, Mode: c.Mode}
	if c.Map != "ring" || (c.Mode != "teams" && c.Mode != "ffa") || len(c.Players) != Seats || c.Minutes < 15 {
		return nil, rec, fmt.Errorf("expected 8 active seats, ring, teams or ffa, 15+ minutes")
	}
	for _, p := range c.Players {
		if p.Bot {
			return nil, rec, fmt.Errorf("scenario owns all eight normal command streams")
		}
	}
	g := sim.New(c)
	var plans [Seats]plan
	for i := range plans {
		if err := plans[i].init(g.View(i+1), i+1); err != nil {
			return nil, rec, err
		}
	}
	for tick := 0; tick <= expiry; tick++ {
		rec.Steps = tick
		if tick%(sim.Hz/2) == 0 {
			full := true
			cp := Checkpoint{Tick: tick}
			var problem error
			for i := range plans {
				id := i + 1
				s := g.View(id)
				z := plans[i].count(s, id)
				cp.Players[i] = z
				if s.Over || s.Tick != tick {
					problem = fmt.Errorf("ended or unexpected tick %d", s.Tick)
					break
				}
				if z.Workers == 12 && z.Scouts == 24 && z.Pop == Full && z.Cap == Full && z.InTraining == 0 && z.Depots == 3 {
					if rec.FirstFull[i] == 0 {
						rec.FirstFull[i] = tick
					}
				} else {
					full = false
					if err := plans[i].step(g, s, z, policy); err != nil {
						problem = fmt.Errorf("tick %d, player %d: %w", tick, id, err)
						break
					}
				}
				rec.Commands[i] = plans[i].commands
			}
			if tick%(30*sim.Hz) == 0 || full || problem != nil {
				rec.Timeline = append(rec.Timeline, cp)
			}
			if problem != nil {
				return nil, rec, problem
			}
			if full {
				return g, rec, nil
			}
		}
		if tick < expiry {
			g.Step()
		}
	}
	return nil, rec, fmt.Errorf("did not reach eight full armies by %.1f s", float64(expiry)/sim.Hz)
}

// BattleOrders returns IDs from this seat's view. Workers stay home.
func BattleOrders(g *sim.Game, id int) sim.Command {
	s := g.View(id)
	return sim.Command{Op: "assault", IDs: ids(own(s, id, "scout")), X: float64(s.W) / 2, Y: float64(s.H) / 2}
}

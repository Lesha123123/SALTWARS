package sim

import (
	"reflect"
	"testing"
)

var frontierDirs = [...]vec{{1, 0}, {-1, 0}, {0, 1}, {0, -1}}

func frontierGame(mapID, mode string) *Game {
	g := New(Config{Map: mapID, Mode: mode, Minutes: 10, Players: []Player{
		{ID: 1, Team: 1}, {ID: 2, Team: 2}, {ID: 3, Team: 1}, {ID: 4, Team: 2},
	}})
	for _, p := range g.players {
		fixtureScout(g, p.ID)
	}
	return g
}

func frontierActor(g *Game, id int, kind string) *actor {
	for _, a := range g.actors {
		if a.Owner == id && a.Kind == kind {
			return a
		}
	}
	panic("incomplete formation fixture")
}

type frontierFixture struct {
	goal, hidden, spy vec
}

func findFrontier(t *testing.T, mapID, mode string, build bool) frontierFixture {
	t.Helper()
	g := frontierGame(mapID, mode)
	start := g.View(1)
	u, spy := frontierActor(g, 1, "scout"), frontierActor(g, 2, "scout")
	for i, f := range start.Fog {
		if f != '2' {
			continue
		}
		for _, v := range frontierDirs {
			q, h := g.world.center(i).add(v.scale(.47)), g.world.center(i).add(v)
			j := g.world.cell(h)
			if j < 0 || !g.world.ground(j) || start.Fog[j] != '0' ||
				distance(pos(u), q) <= 4 || !g.clearAt(q, u.spec.Radius, u.ID, false) {
				continue
			}
			if !build {
				// Changing an unseen tile can legitimately occlude a different
				// ray. Keep only a witness whose whole prior View is unchanged.
				a := frontierGame(mapID, mode)
				a.world.terrain[j] = '#'
				clear(a.world.sightCache)
				a.reveal()
				if reflect.DeepEqual(start, a.View(1)) {
					return frontierFixture{goal: q, hidden: h}
				}
				continue
			}
			// The witness uses a normal legal depot at a tile centre. Scout 2
			// observes the site from beyond the red frontier in both copies.
			z := h.add(v.scale(3))
			if g.world.cell(z) < 0 || start.Fog[g.world.cell(z)] != '0' ||
				!g.clearAt(z, spy.spec.Radius, spy.ID, true) ||
				!g.clearAt(h, baseSpecs["depot"].Radius+.18, 0, true) {
				continue
			}
			a := frontierGame(mapID, mode)
			as := frontierActor(a, 2, "scout")
			as.X, as.Y = z.x, z.y
			a.reveal()
			worker := frontierActor(a, 2, "worker")
			err := a.Command(2, Command{Op: "build", Kind: "depot", X: h.x, Y: h.y, IDs: []int{worker.ID}})
			if err == nil {
				return frontierFixture{goal: q, hidden: h, spy: z}
			}
		}
	}
	t.Fatal("no legal point along the visible frontier")
	return frontierFixture{}
}

func frontierGoalSignal(s State, id int) (a Entity, found bool) {
	for _, e := range s.Entities {
		if e.ID == id {
			return e, true
		}
	}
	return Entity{}, false
}

func sameFrontierView(t *testing.T, stage string, a, b *Game, scout int, tile int) bool {
	t.Helper()
	as, bs := a.View(1), b.View(1)
	if as.Fog[tile] != '0' || bs.Fog[tile] != '0' || as.Terrain[tile] != '?' || bs.Terrain[tile] != '?' {
		t.Fatalf("%s: witness must keep the neighbor unrevealed", stage)
	}
	if reflect.DeepEqual(as, bs) {
		return true
	}
	x, _ := frontierGoalSignal(as, scout)
	y, _ := frontierGoalSignal(bs, scout)
	t.Errorf("%s tick=%d: own wire goal divergence %.4f, motion divergence %.4f, state otherwise equal=%t",
		stage, as.Tick, distance(vec{x.DX, x.DY}, vec{y.DX, y.DY}), distance(vec{x.X, x.Y}, vec{y.X, y.Y}),
		reflect.DeepEqual(withoutFrontierGoal(as, scout), withoutFrontierGoal(bs, scout)))
	return false
}

func withoutFrontierGoal(s State, id int) State {
	s.Entities = append([]Entity(nil), s.Entities...)
	for i := range s.Entities {
		if s.Entities[i].ID == id {
			s.Entities[i].DX, s.Entities[i].DY = 0, 0
		}
	}
	return s
}

func testKnownFormationGoal(t *testing.T, mapID, mode, kind, op string) {
	withBuild := kind == "depot"
	f := findFrontier(t, mapID, mode, withBuild)
	base, other := frontierGame(mapID, mode), frontierGame(mapID, mode)
	tile := base.world.cell(f.hidden)
	u, v := frontierActor(base, 1, "scout"), frontierActor(other, 1, "scout")
	var obstacle *actor
	if withBuild {
		for _, g := range []*Game{base, other} {
			p := frontierActor(g, 2, "scout")
			p.X, p.Y = f.spy.x, f.spy.y
			g.reveal()
		}
		builder := frontierActor(other, 2, "worker")
		if err := other.Command(2, Command{Op: "build", Kind: "depot", X: f.hidden.x, Y: f.hidden.y, IDs: []int{builder.ID}}); err != nil {
			t.Fatal("centered depot was not a legal build:", err)
		}
		obstacle = other.alive(builder.ord.target)
		if obstacle == nil || obstacle.Build >= 1 || pos(obstacle) != base.world.center(tile) || other.canSee(other.byPlayer[1], obstacle) {
			t.Fatal("expected a legally placed, strictly centred and hidden depot foundation")
		}
	} else {
		other.world.terrain[tile] = '#'
		clear(other.world.sightCache)
		other.reveal()
	}
	if !base.clearAt(f.goal, u.spec.Radius, u.ID, false) || other.clearAt(f.goal, v.spec.Radius, v.ID, false) {
		t.Fatal("true collision must distinguish the two physical scenes")
	}
	if !sameFrontierView(t, "before_command", base, other, u.ID, tile) {
		t.Fatal("test scenes are publicly distinguishable before the command")
	}
	c := Command{Op: op, X: f.goal.x, Y: f.goal.y, IDs: []int{u.ID}}
	for _, g := range []*Game{base, other} {
		if err := g.Command(1, c); err != nil {
			t.Fatal(err)
		}
	}
	if x, ok := frontierGoalSignal(other.View(1), v.ID); !ok || x.Action != op || x.Target != 0 ||
		x.DX != wirePos(v.ord.goal.x) || x.DY != wirePos(v.ord.goal.y) {
		t.Fatal("own View must expose the same rounded goal as the accepted order")
	}
	sameFrontierView(t, "command", base, other, u.ID, tile)
	if u.ord.goal != f.goal || v.ord.goal != f.goal {
		t.Errorf("a fully hidden obstacle redirected the order by %.6f tiles", distance(u.ord.goal, v.ord.goal))
	}
	base.Step()
	other.Step()
	sameFrontierView(t, "next_tick", base, other, u.ID, tile)

	// A previously unknown wall still affects real collision. Once the tile is
	// remembered it may also steer the order. A building instead needs sight.
	if withBuild {
		if _, ok := frontierGoalSignal(other.View(1), obstacle.ID); ok {
			t.Fatal("client received the concealed building")
		}
		stand := false
		for i := range other.world.terrain {
			z := other.world.center(i)
			if distance(z, f.hidden) > 3 || !other.world.clearRay(i, tile) ||
				!other.clearAt(z, v.spec.Radius, v.ID, true) {
				continue
			}
			v.X, v.Y = z.x, z.y
			other.reveal()
			stand = true
			break
		}
		if _, ok := frontierGoalSignal(other.View(1), obstacle.ID); !stand || !ok {
			t.Fatal("once visible, the depot must appear normally")
		}
	} else {
		// Record a legitimate remembered tile without involving motion in the
		// point-selection check; the previous assertion used an unvisited tile.
		other.byPlayer[1].memory[tile] = other.world.terrain[tile]
		s := other.View(1)
		if s.Fog[tile] != '1' || s.Terrain[tile] != '#' {
			t.Fatal("known but not currently visible wall must be in View")
		}
	}
	if err := other.Command(1, c); err != nil {
		t.Fatal(err)
	}
	if v.ord.goal == f.goal || !other.clearAt(v.ord.goal, v.spec.Radius, v.ID, false) {
		t.Fatal("known obstruction must steer to an actually clear nearby goal")
	}
}

func TestFormationGoalUsesOnlyKnownScene(t *testing.T) {
	for _, mapID := range []string{"ring", "delta"} {
		for _, mode := range []string{"teams", "ffa"} {
			for _, kind := range []string{"depot", "terrain"} {
				for _, op := range []string{"move", "assault"} {
					t.Run(mapID+"/"+mode+"/"+kind+"/"+op, func(t *testing.T) {
						testKnownFormationGoal(t, mapID, mode, kind, op)
					})
				}
			}
		}
	}
}

func TestFormationKnowledgeDoesNotRelaxMovementOrMining(t *testing.T) {
	g := frontierGame("ring", "teams")
	w, scout := frontierActor(g, 1, "worker"), frontierActor(g, 1, "scout")
	w.X, w.Y = 31.27, 31.27
	scout.X, scout.Y = 28.80, 29.80
	ore := g.createAt(0, "ore", vec{30.28, 30.28}, true)

	// A corner where the worker and ore are within interaction range, but
	// diagonally opposing walls seal the route between their centres.
	g.world.terrain[g.world.idx(31, 30)] = '#'
	g.world.terrain[g.world.idx(30, 31)] = '#'
	clear(g.world.sightCache)
	g.reveal()
	if !g.clearAt(pos(w), w.spec.Radius, w.ID, false) ||
		!g.clearAt(pos(ore), ore.spec.Radius, ore.ID, false) ||
		!g.canSee(g.byPlayer[1], ore) ||
		distance(pos(w), pos(ore)) > interactionRange(w, ore) ||
		g.world.clearRay(g.world.cell(pos(w)), g.world.cell(pos(ore))) {
		t.Fatal("corner fixture must have valid positions, shared sight and blocked interaction")
	}
	if g.directFit(w, vec{30.4, 32}) {
		t.Fatal("movement would pass through real rock")
	}
	if err := g.Command(1, Command{Op: "mine", IDs: []int{w.ID}, Target: ore.ID}); err != nil {
		t.Fatal(err)
	}
	hp := ore.HP
	w.work = mineTicks(1) - 1
	g.mineStep(w)
	if ore.HP != hp || w.cargo != 0 || w.work != 0 {
		t.Fatal("worker harvested through a real rock corner")
	}
}

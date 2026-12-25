package sim

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"
)

func newDuels(seed int64) *Game {
	return New(Config{Seed: seed, Map: "ring", Minutes: 10, Players: []Player{{ID: 2, Name: "Альфа", Faction: "forge"}, {ID: 7, Name: "Бета", Faction: "prism"}}})
}
func steps(g *Game, n int) {
	for i := 0; i < n && !g.over; i++ {
		g.Step()
	}
}
func mineWorkers(g *Game, id int) []int {
	var s []int
	for _, e := range g.actors {
		if e.Owner == id && e.Kind == "worker" && e.HP > 0 {
			s = append(s, e.ID)
		}
	}
	return s
}
func firstActor(g *Game, id int, kind string) *actor {
	for _, e := range g.actors {
		if e.Owner == id && e.Kind == kind && e.HP > 0 {
			return e
		}
	}
	return nil
}

// A paid scout is covered through public production in the opening
// tests. These orthogonal privacy, path and combat tests stage one military
// piece without assuming that New grants any at game start.
func fixtureScout(g *Game, id int) *actor {
	if e := firstActor(g, id, "scout"); e != nil {
		return e
	}
	p := g.byPlayer[id]
	q := p.home.add(g.world.middle().sub(p.home).unit().scale(3.25))
	e := g.createAt(id, "scout", g.freeSpot(q, "scout", 0, false), true)
	g.reveal()
	return e
}

// Focused line-of-sight fixtures should not use whichever decorative ridge
// happens to cross their hard-coded observation boundary.
func fixtureOpenPatch(g *Game, q vec, r float64) {
	// These targeted synthetic fixtures explicitly replace authored rock
	// geometry and may add their own walls/tags next. They are not real-map
	// contour tests. Do not mutate the shared immutable contact profile.
	g.world.contact = nil
	if len(g.world.elevation) > 0 {
		g.world.setElevation("")
	}
	for i := range g.world.terrain {
		if distance(g.world.center(i), q) <= r {
			g.world.terrain[i] = '.'
		}
	}
	for _, e := range g.solids {
		if e.Kind == "ore" && distance(pos(e), q) <= r {
			e.HP = 0
		}
	}
	g.removeDead()
	clear(g.world.sightCache)
}
func TestStartEconomy(t *testing.T) {
	for seed := int64(0); seed < 8; seed++ {
		g := newDuels(seed)
		for _, p := range g.players {
			s := g.View(p.ID)
			if s.Ore != 180 || s.Pop != 3 || s.Cap != 12 || len(mineWorkers(g, p.ID)) != 3 {
				t.Fatal("unexpected opening", p.ID, s.Ore, s.Pop, s.Cap)
			}
		}
		steps(g, 600)
		for _, p := range g.players {
			t.Logf("seed=%d id=%d first minute mined=%d", seed, p.ID, p.mined)
			if p.mined < 155 || p.mined > 285 {
				t.Errorf("%d: player %d mine=%d", seed, p.ID, p.mined)
			}
		}
	}
}
func TestConstructAndTrain(t *testing.T) {
	g := newDuels(0)
	p := g.byPlayer[2]
	w := mineWorkers(g, 2)
	c := Command{Op: "build", IDs: w[:2], Kind: "yard", X: p.home.x + 3, Y: p.home.y}
	if err := g.Command(p.ID, c); err != nil {
		t.Fatal(err)
	}
	y := firstActor(g, 2, "yard")
	if y.Build != 0 || p.ore != 80 {
		t.Fatalf("invalid foundation: %v ore %d", y, p.ore)
	}
	if err := g.Command(2, Command{Op: "train", IDs: []int{y.ID}, Kind: "guard"}); err == nil {
		t.Fatal("trained in incomplete building")
	}
	steps(g, 250)
	if y.Build != 1 || y.HP != y.MaxHP {
		t.Fatalf("not built: %+v", y)
	}
	if err := g.Command(2, Command{Op: "train", IDs: []int{y.ID}, Kind: "guard"}); err != nil {
		t.Fatal(err)
	}
	s := g.View(2)
	if s.Pop != 5 {
		t.Fatalf("training not reserved: %d", s.Pop)
	}
	steps(g, 130)
	if e := firstActor(g, 2, "guard"); e == nil {
		t.Fatal("not trained")
	}
	if p.made != 1 {
		t.Fatalf("wrong stats %+v", p)
	}
}
func TestInvalidOrdersAreAtomic(t *testing.T) {
	g := newDuels(0)
	p := g.byPlayer[2]
	w := mineWorkers(g, 2)
	e := g.alive(w[0])
	foreign := g.byPlayer[7].hq
	bad := []Command{
		{Op: "move", IDs: []int{w[0], foreign}, X: 9, Y: 9},
		{Op: "move", IDs: w, X: math.NaN(), Y: 9},
		{Op: "move", IDs: w, X: 9, Y: math.Inf(1)},
		{Op: "stop", IDs: []int{1 << 29}},
		{Op: "attack", IDs: w, Target: g.byPlayer[7].hq},
		{Op: "build", IDs: w, Kind: "hq", X: 9, Y: 9},
		{Op: "build", IDs: w, Kind: "tower", X: 32.5, Y: 57.5},
		{Op: "mine", IDs: w, Target: foreign},
		{Op: "train", IDs: []int{p.hq}, Kind: "heavy"},
		{Op: "resign", IDs: make([]int, 200)},
		{Op: "foo", IDs: w},
	}
	for i, cmd := range bad {
		if err := g.Command(2, cmd); err == nil {
			t.Fatalf("%d accepted", i)
		}
	}
	if !reflect.DeepEqual(e.ord, order{kind: "mine", target: e.ord.target}) || g.View(2).Ore != 180 || g.over {
		t.Fatal("invalid command had side effects")
	}
	if err := g.Command(7, Command{Op: "resign"}); err != nil {
		t.Fatal(err)
	}
	if !g.Ended() || g.View(2).Winner != 2 {
		t.Fatal("ending after surrender failed")
	}
	if err := g.Command(2, Command{Op: "stop", IDs: w}); err == nil {
		t.Fatal("accepted after win")
	}
}
func TestFogDoesNotLeak(t *testing.T) {
	g := newDuels(0)
	if s := g.View(0); len(s.Entities) != 0 || s.Terrain != "" || s.Ore != 0 {
		t.Fatal("unknown player's snapshot leaked")
	}
	h := g.alive(g.byPlayer[7].hq)
	if g.canSee(g.byPlayer[2], h) {
		t.Fatal("opposing HQ visible at spawn")
	}
	w := fixtureScout(g, 2)
	w.X, w.Y = h.X-3, h.Y
	g.reveal()
	if !g.canSee(g.byPlayer[2], h) {
		t.Fatal("scout did not reveal enemy")
	}
	if err := g.Command(7, Command{Op: "train", IDs: []int{h.ID}, Kind: "scout"}); err != nil {
		t.Fatal(err)
	}
	s1 := g.View(2)
	i := cell(pos(h))
	if s1.Fog[i] != '2' {
		t.Fatal("wanted visible HQ tile")
	}
	for _, e := range s1.Entities {
		if e.Owner == 7 && (len(e.Queue) > 0 || e.Action != "" || e.Target != 0 || e.DX != 0 || e.DY != 0 || e.Progress != 0) {
			t.Fatal("leaked foreign orders/production", e)
		}
	}
	g.emit("shot", "", pos(h), w.ID, h.ID, g.audienceAt(pos(h)))
	w.X, w.Y = 32.5, 7.5
	g.reveal()
	g.emit("shot", "", pos(h), w.ID, h.ID, g.audienceAt(pos(h)))
	s2 := g.View(2)
	if s2.Fog[i] != '1' || s2.Terrain[i] != '.' {
		t.Fatal("memory not correct")
	}
	for _, e := range s2.Entities {
		if e.Owner == 7 {
			t.Fatal("leaked enemy through explored fog")
		}
	}
	if len(s2.Events) != 1 || s2.Events[0].Target != 0 {
		t.Fatal("hidden event or reference found")
	}
	if s1.Fog[i] != '2' || s1.Entities == nil {
		t.Fatal("a prior view was modified")
	}
	for i, known := range s2.Fog {
		if known == '0' && s2.Terrain[i] != '?' {
			t.Fatal("unknown terrain disclosed")
		}
	}
}
func TestAlliedVisionAndPrivateState(t *testing.T) {
	g := New(Config{Mode: "teams", Players: []Player{{ID: 6, Team: 1}, {ID: 8, Team: 2}, {ID: 3, Team: 1}, {ID: 1, Team: 2}}})
	a, b := g.byPlayer[6], g.byPlayer[3]
	e := g.alive(b.hq)
	if !g.canSee(a, e) || !g.canSee(b, g.alive(a.hq)) {
		t.Fatal("allied intel missing")
	}
	if g.Command(6, Command{Op: "train", IDs: []int{e.ID}, Kind: "scout"}) == nil {
		t.Fatal("ally commandeering")
	}
	if g.Command(6, Command{Op: "attack", IDs: []int{fixtureScout(g, 6).ID}, Target: e.ID}) == nil {
		t.Fatal("friendly attack")
	}
	if err := g.Command(6, Command{Op: "ping", X: 10, Y: 10}); err != nil {
		t.Fatal(err)
	}
	if len(g.View(3).Events) != 1 || len(g.View(8).Events) > 0 {
		t.Fatal("team signal visibility incorrect")
	}
	g.eliminate(a)
	g.removeDead()
	g.decide()
	if g.over || !g.View(3).Scores[0].Out {
		t.Fatal("eliminating ally should not end teams")
	}
}
func TestRelaysContestAndComeback(t *testing.T) {
	g := newDuels(0)
	a, b := fixtureScout(g, 2), fixtureScout(g, 7)
	r := firstActor(g, 0, "relay")
	a.X, a.Y = r.X-1.6, r.Y
	steps(g, 100)
	if r.Owner != 2 || g.byPlayer[2].score == 0 {
		t.Fatal("presence did not capture or score")
	}
	score := g.byPlayer[2].score
	a.X = 41.5
	steps(g, 80)
	if g.byPlayer[2].score != score {
		t.Fatal("empty point gave unearned score")
	}
	a.X, a.Y = r.X-1.6, r.Y
	b.X, b.Y = r.X+1.6, r.Y
	steps(g, 80)
	if g.byPlayer[2].score != score || r.Owner != 2 {
		t.Fatal("contested point scored or automatically changed hands")
	}
	a.X = 41.5
	steps(g, 65)
	if r.Owner != 7 || g.byPlayer[7].score == 0 {
		t.Fatal("retake or comeback gain failed")
	}
	g.end = g.tick + 1
	steps(g, 3)
	if g.View(7).Winner != 2 {
		t.Fatal("remaining scores not applied at timeout")
	}
}
func TestGroupMoveThroughKnownAndUnknownObstacles(t *testing.T) {
	g := newDuels(0)
	p := g.byPlayer[2]
	ids := []int{fixtureScout(g, 2).ID}
	for _, e := range g.actors {
		if e.Owner == p.ID && e.Kind == "worker" {
			ids = append(ids, e.ID)
		}
	}
	dest := vec{49.5, 41.5}
	if err := g.Command(p.ID, Command{Op: "move", IDs: ids, X: dest.x, Y: dest.y}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 580; i++ {
		last := make(map[int]vec)
		for _, id := range ids {
			if a := g.alive(id); a != nil {
				last[id] = pos(a)
			}
		}
		g.Step()
		for _, id := range ids {
			if e := g.alive(id); e == nil || !g.world.terrainFits(pos(e), e.spec.Radius) {
				t.Fatalf("loss/terrain clipping at tick %d id %d from %v", i, id, last[id])
			}
		}
	}
	for _, id := range ids {
		e := g.alive(id)
		if distance(pos(e), dest) > 4 {
			t.Errorf("path fails: id %d at %v, path step %d/%d, failed %d", id, pos(e), e.ord.at, len(e.ord.path), e.ord.failed)
		}
	}
}
func TestDeterministicSnapshots(t *testing.T) {
	cfg := Config{Players: []Player{{ID: 1, Bot: true}, {ID: 8, Bot: true}}, Minutes: 10, Seed: 731}
	a, b := New(cfg), New(cfg)
	for i := 0; i < 600; i++ {
		a.Step()
		b.Step()
		if i%30 == 0 {
			x, _ := json.Marshal(a.View(1))
			y, _ := json.Marshal(b.View(1))
			if string(x) != string(y) {
				t.Fatalf("same seed diverges at %d", i)
			}
		}
	}
}

func TestCostsAndStockDontAllowOutOfCapSpawn(t *testing.T) {
	g := newDuels(0)
	p := g.byPlayer[2]
	p.ore = 1200
	steps(g, 400)
	if p.ore != 1200+p.mined || p.mined <= 0 {
		t.Fatal("mining must continue past 1200 with exact accounting")
	}
	depot := g.createAt(2, "depot", vec{26.5, 9.5}, true)
	for i := 0; i < 9; i++ {
		v := vec{27.5 + float64(i%4)*1.5, 4.5 + float64(i/4)*1.5}
		g.createAt(2, "worker", v, true)
	}
	h := g.alive(p.hq)
	if err := g.Command(2, Command{Op: "train", IDs: []int{h.ID}, Kind: "scout"}); err != nil {
		t.Fatal(err)
	}
	p.ore = 0
	if err := g.Command(2, Command{Op: "train", IDs: []int{h.ID}, Kind: "worker"}); err == nil {
		t.Fatal("overspent ore")
	}
	depot.HP = 0
	steps(g, 110)
	if p.made != 0 || len(h.queue) != 1 {
		t.Fatal("spawn sneaked past lost population limit")
	}
	g.createAt(2, "depot", vec{26.5, 9.5}, true)
	steps(g, 3)
	if p.made != 1 || len(h.queue) != 0 {
		t.Fatal("queued unit did not resume after restored population limit")
	}
}

func TestResumeOwnFoundationForFree(t *testing.T) {
	g := newDuels(0)
	p := g.byPlayer[2]
	w := mineWorkers(g, p.ID)
	p.home = vec{32.5, 7.5}
	b := Command{Op: "build", IDs: w[:1], Kind: "yard", X: p.home.x + 3, Y: p.home.y}
	if err := g.Command(p.ID, b); err != nil {
		t.Fatal(err)
	}
	foundation := firstActor(g, 2, "yard")
	steps(g, 35)
	before := foundation.Build
	if before <= 0 || before >= 1 {
		t.Fatal("did not capture partial foundation")
	}
	if err := g.Command(2, Command{Op: "stop", IDs: w[:1]}); err != nil {
		t.Fatal(err)
	}
	steps(g, 25)
	if foundation.Build != before {
		t.Fatal("construction continued after stopping builder")
	}
	p.ore = 0
	outsider := b
	outsider.IDs = mineWorkers(g, 7)[:1]
	if err := g.Command(7, outsider); err == nil {
		t.Fatal("foreign foundation accepted")
	}
	b.IDs = w[1:2]
	if err := g.Command(2, b); err != nil {
		t.Fatal(err)
	}
	if p.ore != 0 || firstActor(g, 2, "yard").ID != foundation.ID {
		t.Fatal("resume mistook foundation for a new build")
	}
	steps(g, 170)
	if foundation.Build != 1 || foundation.HP != foundation.MaxHP {
		t.Fatalf("resume did not finish: %+v", foundation)
	}
}

func TestSimultaneousCombatDoesntFavorEarlierPlayer(t *testing.T) {
	g := newDuels(0)
	a, b := fixtureScout(g, 2), fixtureScout(g, 7)
	a.X, a.Y = 31.9, 32.5
	b.X, b.Y = 33.1, 32.5
	a.HP, b.HP = 12, 12
	a.Shield, b.Shield = 0, 0 // Both must be in lethal range.
	a.nextShield, b.nextShield = 5*Hz, 5*Hz
	g.reveal()
	g.Step()
	if g.alive(a.ID) != nil || g.alive(b.ID) != nil {
		t.Fatalf("same-tick shots weren't resolved simultaneously: %d / %d", a.HP, b.HP)
	}
	if g.byPlayer[2].kills != 1 || g.byPlayer[7].kills != 1 {
		t.Fatal("kill attribution lost")
	}
}
func TestCounterUnitsAndSiege(t *testing.T) {
	t.Run("guards stop comparable scout spend", func(t *testing.T) {
		g := newDuels(3)
		var a, b []int
		for i := 0; i < 3; i++ {
			u := g.createAt(2, "guard", vec{31.7, 30.9 + float64(i)*1.6}, true)
			a = append(a, u.ID)
		}
		for i := 0; i < 4; i++ {
			u := g.createAt(7, "scout", vec{37.2, 30.1 + float64(i)*1.6}, true)
			b = append(b, u.ID)
		}
		g.reveal()
		for _, c := range []struct {
			id  int
			ids []int
			x   float64
		}{{2, a, 37.2}, {7, b, 31.7}} {
			if err := g.Command(c.id, Command{Op: "assault", IDs: c.ids, X: c.x, Y: 32.5}); err != nil {
				t.Fatal(err)
			}
		}
		steps(g, 280)
		live := func(ids []int) int {
			n := 0
			for _, id := range ids {
				if g.alive(id) != nil {
					n++
				}
			}
			return n
		}
		if x, y := live(a), live(b); x < 2 || y != 0 {
			t.Errorf("scout combat counter failed: guards %d, scouts %d", x, y)
		}
	})
	t.Run("heavy overcomes an isolated tower", func(t *testing.T) {
		g := newDuels(4)
		h := g.createAt(2, "heavy", vec{29.5, 32.5}, true)
		to := g.createAt(7, "tower", vec{35.5, 32.5}, true)
		g.reveal()
		if err := g.Command(2, Command{Op: "assault", IDs: []int{h.ID}, X: to.X, Y: to.Y}); err != nil {
			t.Fatal(err)
		}
		steps(g, 280)
		if g.alive(to.ID) != nil || g.alive(h.ID) == nil {
			t.Fatalf("siege did not break isolated fortification: heavy HP %d, tower HP %d", h.HP, to.HP)
		}
	})
}

func TestHiddenProductionAndReportsDontCreateSequenceGaps(t *testing.T) {
	a, b := newDuels(3), newDuels(3)
	hidden := b.byPlayer[7].home
	for i := 0; i < 5; i++ {
		u := b.createAt(7, "scout", hidden, true)
		b.emit("ready", "Скрытое событие", hidden, 0, u.ID, 1<<7)
	}
	for _, g := range []*Game{a, b} {
		p := g.byPlayer[2].home
		e := g.createAt(2, "scout", p, true)
		g.emit("ready", "Ваше событие", p, 0, e.ID, 1<<2)
		g.reveal()
	}
	x, _ := json.Marshal(a.View(2))
	y, _ := json.Marshal(b.View(2))
	if !reflect.DeepEqual(x, y) {
		t.Fatal("hidden activity changed the opponent's snapshot")
	}
}

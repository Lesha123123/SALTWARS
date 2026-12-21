package sim

import (
	"reflect"
	"testing"
)

func rally21Game(t testing.TB) (*Game, Entity, []int) {
	t.Helper()
	g := New(Config{Map: "ring", Objective: "control", Minutes: 10, Seed: 3200000, Players: []Player{{ID: 1, Faction: "forge"}, {ID: 2, Faction: "prism"}}})
	var h Entity
	var workers []int
	for _, e := range g.View(1).Entities {
		if e.Owner != 1 {
			continue
		}
		if e.Kind == "hq" {
			h = e
		}
		if e.Kind == "worker" {
			workers = append(workers, e.ID)
		}
	}
	if h.ID == 0 || len(workers) != 3 {
		t.Fatalf("invalid normal opening: HQ %d, workers %v", h.ID, workers)
	}
	if err := g.Command(1, Command{Op: "stop", IDs: workers}); err != nil {
		t.Fatal(err)
	}
	return g, h, workers
}

func rally21Ore(t *testing.T, g *Game, h Entity) Entity {
	t.Helper()
	var ore Entity
	big := 0.
	for _, e := range g.View(1).Entities {
		if e.Kind != "ore" {
			continue
		}
		d := distance(vec{h.X, h.Y}, vec{e.X, e.Y})
		if d > big {
			big, ore = d, e
		}
	}
	if ore.ID == 0 {
		t.Fatal("no visible home ore")
	}
	return ore
}

func rally21Worker(t *testing.T, g *Game, h Entity, existing []int) Entity {
	t.Helper()
	for range 15 * Hz {
		g.Step()
		for _, e := range g.View(1).Entities {
			if e.Owner != 1 || e.Kind != "worker" {
				continue
			}
			fresh := true
			for _, id := range existing {
				if e.ID == id {
					fresh = false
					break
				}
			}
			if fresh {
				return e
			}
		}
	}
	t.Fatalf("paid worker never produced after order at HQ %d", h.ID)
	return Entity{}
}

func TestRally21PaidWorkerArrivesMinesAndDelivers(t *testing.T) {
	g, h, old := rally21Game(t)
	ore := rally21Ore(t, g, h)
	if err := g.Command(1, Command{Op: "rally", IDs: []int{h.ID}, X: ore.X, Y: ore.Y, Target: ore.ID}); err != nil {
		t.Fatal(err)
	}
	if err := g.Command(1, Command{Op: "train", IDs: []int{h.ID}, Kind: "worker"}); err != nil {
		t.Fatal(err)
	}
	balance := g.View(1).Ore
	u := rally21Worker(t, g, h, old)
	if u.Action != "mine" || u.Target != ore.ID {
		t.Fatalf("paid worker did not automatically select exact visible vein (unit=%+v vein=%+v)", u, ore)
	}
	for i := 0; i < 30*Hz && g.View(1).Ore == balance; i++ {
		g.Step()
	}
	actual := g.View(1)
	if actual.Ore != balance+6 || actual.Scores[0].Mined != 6 {
		t.Fatalf("a flag alone is insufficient: initial stock %d, final %d, mined %d", balance, actual.Ore, actual.Scores[0].Mined)
	}
	mined := false
	for _, e := range actual.Entities {
		if e.ID == ore.ID {
			mined = e.HP == ore.HP-6
		}
	}
	if !mined {
		t.Fatal("rally delivery came from a different vein")
	}
	for _, e := range g.View(2).Entities {
		if e.ID == h.ID && e.Rally != nil {
			t.Fatal("private rally leaked")
		}
	}
	t.Logf("HQ %d released worker %d to vein %d; tick %d yielded first 6 ore", h.ID, u.ID, ore.ID, g.tick)
}

func TestRally21GroundAssemblyAndClearAreDifferent(t *testing.T) {
	g, h, old := rally21Game(t)
	p := vec{h.X - 4, h.Y}
	if err := g.Command(1, Command{Op: "rally", IDs: []int{h.ID}, X: p.x, Y: p.y}); err != nil {
		t.Fatal(err)
	}
	if err := g.Command(1, Command{Op: "train", IDs: []int{h.ID}, Kind: "worker"}); err != nil {
		t.Fatal(err)
	}
	u := rally21Worker(t, g, h, old)
	if u.Action != "move" || u.Target != 0 {
		t.Fatalf("ordinary point became mining order: %+v", u)
	}
	steps(g, 200)
	if g.View(1).Scores[0].Mined != 0 {
		t.Fatal("ground rally unexpectedly mined")
	}
	if err := g.Command(1, Command{Op: "rally", IDs: []int{h.ID}, Kind: "clear"}); err != nil {
		t.Fatal(err)
	}
	if err := g.Command(1, Command{Op: "train", IDs: []int{h.ID}, Kind: "worker"}); err != nil {
		t.Fatal(err)
	}
	v := rally21Worker(t, g, h, append(old, u.ID))
	if v.Action != "mine" || v.Target == 0 {
		t.Fatalf("cleared flag suppressed default mining: %+v", v)
	}
	for i := 0; i < 300 && g.View(1).Scores[0].Mined == 0; i++ {
		g.Step()
	}
	if g.View(1).Scores[0].Mined != 6 {
		t.Fatal("worker without a flag did not deliver normal automatic ore")
	}
}

func TestRally21HiddenDepletionPreservesDeparture(t *testing.T) {
	build := func(deplete bool) (*Game, Entity, []int, Objective) {
		g, h, old := rally21Game(t)
		marker := g.View(1).Deposits[16]
		q := vec{marker.X, marker.Y}
		var ore *actor
		for _, e := range g.solids {
			if e.Kind == "ore" && distance(pos(e), q) < .02 {
				ore = e
				break
			}
		}
		if ore == nil {
			t.Fatal("fixture deposit is not real")
		}
		p := g.byPlayer[1]
		if g.canSee(p, ore) {
			t.Fatal("need initially unknown midpoint ore")
		}
		scout := g.createAt(1, "scout", g.freeSpot(q.add(vec{0, -2}), "scout", 0, false), true)
		g.reveal()
		if !g.canSee(p, ore) {
			t.Fatal("ordinary scout should reveal midpoint ore")
		}
		if err := g.Command(1, Command{Op: "rally", IDs: []int{h.ID}, X: marker.X, Y: marker.Y, Target: ore.ID}); err != nil {
			t.Fatal(err)
		}
		scout.HP = 0
		if deplete {
			ore.HP = 0
		}
		g.removeDead()
		g.reveal()
		if g.canSee(p, ore) {
			t.Fatal("ore should be under fog at departure")
		}
		if err := g.Command(1, Command{Op: "train", IDs: []int{h.ID}, Kind: "worker"}); err != nil {
			t.Fatal(err)
		}
		return g, h, old, marker
	}
	a, ah, aw, mark := build(false)
	b, bh, bw, _ := build(true)
	u, v := rally21Worker(t, a, ah, aw), rally21Worker(t, b, bh, bw)
	if u.Action != "move" || u.Target != 0 || u.DX != mark.X || u.DY != mark.Y || !reflect.DeepEqual(u, v) {
		t.Fatalf("hidden ore altered visible departure: present %+v depleted %+v", u, v)
	}
	for i := 0; i < 350 && a.View(1).Scores[0].Mined == 0; i++ {
		a.Step()
	}
	if a.View(1).Scores[0].Mined != 6 {
		t.Fatal("worker did not resume extraction after reaching its live marked vein")
	}
}

func TestRally21LatestFlagAndConfirmedDepletion(t *testing.T) {
	g, h, old := rally21Game(t)
	a := rally21Ore(t, g, h)
	var b Entity
	for _, e := range g.View(1).Entities {
		if e.Kind == "ore" && e.ID != a.ID {
			b = e
			break
		}
	}
	if b.ID == 0 {
		t.Fatal("need a second visible starting vein")
	}
	set := func(e Entity) {
		if err := g.Command(1, Command{Op: "rally", IDs: []int{h.ID}, X: e.X, Y: e.Y, Target: e.ID}); err != nil {
			t.Fatal(err)
		}
	}
	set(a)
	if err := g.Command(1, Command{Op: "train", IDs: []int{h.ID}, Kind: "worker"}); err != nil {
		t.Fatal(err)
	}
	steps(g, 3*Hz)
	set(b) // A paid, already-incubating worker reads the latest flag at release.
	u := rally21Worker(t, g, h, old)
	if u.Action != "mine" || u.Target != b.ID {
		t.Fatalf("used a stale flag assigned before production: %+v", u)
	}
	steps(g, 60)
	g.alive(b.ID).HP = 0
	g.removeDead()
	g.reveal()
	if err := g.Command(1, Command{Op: "train", IDs: []int{h.ID}, Kind: "worker"}); err != nil {
		t.Fatal(err)
	}
	miners := append(append([]int(nil), old...), u.ID)
	v := rally21Worker(t, g, h, miners)
	if v.Action != "mine" || v.Target != a.ID {
		t.Fatalf("confirmed exhausted flag stranded a new worker despite visible ore: %+v", v)
	}
}

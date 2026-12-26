package sim

import (
	"reflect"
	"strings"
	"testing"
)

// Initial data are map metadata, not secretly copied team sight. Mutation of
// a hidden mineral, new enemy building, or dynamic gate is not a memory event.
func TestFogPublicStaticAndLastSeenMemory(t *testing.T) {
	g := New(liveBoard("ring", 4))
	p := g.byPlayer[1]
	init := g.View(p.ID)
	if len(init.PublicTerrain) != init.W*init.H || !strings.Contains(init.Fog, "0") || !strings.Contains(init.Terrain, "?") || len(init.OreMemory) != len(init.Deposits) {
		t.Fatal("expected static map beside private unscouted fog")
	}
	i := -1
	for n, v := range init.OreMemory {
		if v == -1 {
			i = n
			break
		}
	}
	if i < 0 {
		t.Fatal("no undiscovered deposits")
	}
	d := g.deposits[i]
	ore := g.alive(g.depositActors[i])
	foe := 3
	if g.team(foe) == p.Team {
		foe = 2
	}
	q := vec{d.X + 1, d.Y}
	if g.teamSight[p.Team][g.world.cell(q)] == 2 {
		q = vec{d.X - 1, d.Y}
	}
	h := g.createAt(foe, "depot", q, true)
	ore.HP -= 17
	g.reveal()
	hidden := g.View(p.ID)
	if hidden.PublicTerrain != init.PublicTerrain || hidden.OreMemory[i] != -1 || len(hidden.RememberedBuildings) != 0 || viewContains(g, p.ID, h.ID) {
		t.Fatal("new hidden activity exposed")
	}
	// Reveal on an allied completed view, then lose that visibility. The
	// actual memory packets carry recent observed amounts and no live body.
	scout := firstActor(g, p.ID, "worker")
	old := pos(scout)
	scout.X, scout.Y = d.X, d.Y
	g.reveal()
	seen := g.View(p.ID)
	if seen.OreMemory[i] != ore.HP || !viewContains(g, p.ID, h.ID) {
		t.Fatal("resource/building not observed")
	}
	scout.X, scout.Y = old.x, old.y
	g.reveal()
	last := g.View(p.ID)
	if last.OreMemory[i] != seen.OreMemory[i] || len(last.RememberedBuildings) == 0 || viewContains(g, p.ID, h.ID) {
		t.Fatal("missing last-seen memory")
	}
	h.HP = 0
	ore.HP = 0
	hiddenNew := g.createAt(foe, "yard", q, true)
	g.removeDead()
	g.reveal()
	mutated := g.View(p.ID)
	if mutated.OreMemory[i] != last.OreMemory[i] || !reflect.DeepEqual(mutated.RememberedBuildings, last.RememberedBuildings) || viewContains(g, p.ID, hiddenNew.ID) {
		t.Fatal("hidden depletion, death, or new structure changed memory")
	}
	scout.X, scout.Y = d.X, d.Y
	g.reveal()
	updated := g.View(p.ID)
	if updated.OreMemory[i] != 0 || !viewContains(g, p.ID, hiddenNew.ID) {
		t.Fatal("re-scout did not update exhaustion/live body")
	}
	for _, m := range updated.RememberedBuildings {
		if m.X == wirePos(q.x) && m.Y == wirePos(q.y) {
			t.Fatal("obsolete silhouette remained in sight")
		}
	}
	// Dynamic closed-cell data are private; never modify public string.
	if len(g.world.passCells) == 0 {
		t.Fatal("missing dynamic gate")
	}
	gate := g.world.passCells[0]
	g.world.terrain[gate] = '.'
	g.reveal()
	if g.View(p.ID).PublicTerrain != init.PublicTerrain {
		t.Fatal("live gate changed public initial map")
	}
}

func fogBuildFixture(t *testing.T, owner int) (*Game, *playerState, *actor, vec) {
	t.Helper()
	g, q := stage3Scene(t)
	fixtureOpenPatch(g, q, 22)
	g.publicTerrain = string(g.world.terrain)
	p := g.byPlayer[owner]
	p.ore = 2000
	w := firstActor(g, owner, "worker")
	// Keep the actual public map deposit geometry, even if the isolated
	// fixture has cleared live central deposits. Select a genuinely free tile.
	q = g.world.center(g.world.cell(q))
	var at vec
	for dy := -4; dy <= 4 && at == (vec{}); dy++ {
		for dx := -4; dx <= 4; dx++ {
			a := q.add(vec{float64(dx), float64(dy)})
			if g.clearAt(a, 1.8, 0, true) && !g.knownOreFootprint(p, a, 1.1) && g.world.buildTerrainFits(a, 1.1) {
				at = a
				break
			}
		}
	}
	if at == (vec{}) {
		t.Fatal("fixture site not clear")
	}
	w.X, w.Y = at.x-14, at.y
	for i := range p.memory {
		p.memory[i] = 0
	}
	g.grid.dirty = true
	g.reveal()
	if g.View(owner).Fog[g.world.cell(at)] != '0' {
		t.Fatal("fixture must be never observed")
	}
	return g, p, w, at
}

func TestFogBlindBuildChargesOnceAndChecksOnArrival(t *testing.T) {
	for owner := 1; owner <= 4; owner++ {
		for _, blocked := range []bool{false, true} {
			g, p, w, q := fogBuildFixture(t, owner)
			if blocked {
				enemy := 1
				for enemy == owner || g.team(enemy) == p.Team {
					enemy++
				}
				g.createAt(enemy, "depot", q, true)
				g.reveal()
			}
			initial := p.ore
			cost := g.spec(p, "depot").Cost
			spent, refunded := p.spent, p.refunded
			if e := g.Command(owner, fieldBuild("depot", q, false, w.ID)); e != nil {
				t.Fatalf("%s blocked=%v hidden order rejected: %v", p.Faction, blocked, e)
			}
			if p.ore != initial-cost || len(g.buildPlans) != 1 || findOwnedSite(g, owner, "depot", q) != nil || g.View(owner).Fog[g.world.cell(q)] != '0' {
				t.Fatalf("%s preliminary order immediately built/revealed", p.Faction)
			}
			if !fieldAdvance(g, 400, func() bool { return len(g.buildPlans) == 0 || findOwnedSite(g, owner, "depot", q) != nil }) {
				t.Fatalf("%s plan stuck", p.Faction)
			}
			building := findOwnedSite(g, owner, "depot", q)
			if blocked {
				if p.refunded != refunded+cost || p.spent != spent+cost || building != nil {
					t.Fatalf("%s hidden occupied site not safely cancelled/refunded: spent/refunded %d/%d", p.Faction, p.spent-spent, p.refunded-refunded)
				}
			} else {
				if building == nil || p.spent != spent+cost || p.refunded != refunded {
					t.Fatalf("%s legal remote building didn't start: building=%v spent/refunded=%d/%d ord=%+v events=%v", p.Faction, building != nil, p.spent-spent, p.refunded-refunded, w.ord, p.events)
				}
			}
		}
	}
}

func TestFogPublicMineOrderNeverProbesHiddenActor(t *testing.T) {
	for _, depleted := range []bool{false, true} {
		for _, once := range []bool{false, true} {
			g, p, w, at := fogBuildFixture(t, 1)
			g.addDeposit(at, 120, false)
			i := len(g.deposits) - 1
			d := g.deposits[i]
			ore := g.alive(g.depositActors[i])
			if depleted {
				ore.HP = 0
				g.removeDead()
			}
			g.reveal()
			if g.View(p.ID).OreMemory[i] != -1 {
				t.Fatal("fixture exposed vein")
			}
			c := Command{Op: "mine", IDs: []int{w.ID}, X: d.X, Y: d.Y, Append: once}
			if err := g.Command(p.ID, c); err != nil {
				t.Fatal("hidden public vein command", err)
			}
			if w.ord.target != 0 || w.ord.kind != "mine-site" && w.ord.kind != "mine-site-once" || g.View(p.ID).OreMemory[i] != -1 {
				t.Fatal("hidden live ID or inventory disclosed at click")
			}
			if !fieldAdvance(g, 350, func() bool { return w.cargo > 0 || w.ord.kind == "" }) {
				t.Fatal("worker never resolved public vein")
			}
			if depleted {
				if w.cargo != 0 || g.View(p.ID).OreMemory[i] != 0 {
					t.Fatal("depleted command didn't fail only after scout")
				}
			} else {
				if w.cargo != workerLoad || g.View(p.ID).OreMemory[i] != 120-workerLoad {
					t.Fatal("mining did not start at confirmed vein")
				}
				if once && w.ord.kind != "" {
					t.Fatal("Shift didn't preserve one portion")
				}
			}
		}
	}
	g, p, w, _ := fogBuildFixture(t, 3) // Iris
	d := g.deposits[0]
	if g.Command(p.ID, Command{Op: "mine", IDs: []int{w.ID}, X: d.X, Y: d.Y}) == nil {
		t.Fatal("Iris got worker mining")
	}
}

func TestFogPublicDepositBindingAllMaps(t *testing.T) {
	for _, id := range []string{"ring", "dams", "quarry", "reservoir", "delta"} {
		for _, n := range []int{2, 4, 8} {
			g := New(liveBoard(id, n))
			if g == nil || len(g.depositActors) != len(g.deposits) || len(g.depositIndex) != len(g.deposits) {
				t.Fatalf("%s/%d: incomplete public deposit index", id, n)
			}
			for i, actorID := range g.depositActors {
				a := g.alive(actorID)
				d := g.deposits[i]
				if a == nil || a.Kind != "ore" || wirePos(a.X) != d.X || wirePos(a.Y) != d.Y {
					t.Fatalf("%s/%d: mismatched deposit %d", id, n, i)
				}
			}
			p := g.players[0]
			v := g.View(p.ID)
			for i, x := range v.OreMemory {
				if g.seesDeposit(p, i) && x != g.alive(g.depositActors[i]).HP || !g.seesDeposit(p, i) && x != -1 {
					t.Fatalf("%s/%d: bad initial visibility of vein %d", id, n, i)
				}
			}
		}
	}
}

package sim

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"slices"
	"testing"
)

func elevationFixtureWorld() world {
	const n = 11
	w := world{size: n, terrain: bytes.Repeat([]byte{'.'}, n*n), sightCache: make(map[int][]uint16)}
	tags := bytes.Repeat([]byte{elevLow}, n*n)
	for y := 0; y < n; y++ {
		for x := 5; x < n; x++ {
			i := w.idx(x, y)
			if x == 5 && y != 5 {
				tags[i] = elevCliff
				w.terrain[i] = '#'
			} else if x == 5 {
				tags[i] = elevRamp
			} else {
				tags[i] = elevHigh
			}
		}
	}
	// This ordinary low rock must retain opacity even for high observers.
	w.terrain[w.idx(2, 2)] = '#'
	w.setElevation(string(tags))
	return w
}
func seesCell(w *world, a, b, r int) bool { return slices.Contains(w.visibleFrom(a, r), uint16(b)) }
func TestHeightOpticalMasks(t *testing.T) {
	w := elevationFixtureWorld()
	low, high, ramp := w.idx(4, 4), w.idx(6, 4), w.idx(5, 5)
	if !seesCell(&w, high, low, 3) || seesCell(&w, low, high, 3) || seesCell(&w, ramp, high, 3) {
		t.Fatal("not asymmetric or ramp grants upper sight before reaching plateau")
	}
	if seesCell(&w, high, low, 1) || !seesCell(&w, low, w.idx(3, 4), 1) || !seesCell(&w, high, w.idx(7, 4), 1) {
		t.Fatal("ordinary radius or same level changed")
	}
	if seesCell(&w, w.idx(6, 2), w.idx(1, 2), 6) || w.fireRay(w.idx(6, 2), w.idx(1, 2)) {
		t.Fatal("ordinary rock became transparent")
	}
	if w.clearRay(high, low) || !w.fireRay(high, low) || !w.fireRay(low, high) {
		t.Fatal("cliff physical ray or combat geometry incorrect")
	}
	a := w.visibleFrom(high, 3)
	b := w.visibleFrom(high, 3)
	if len(a) == 0 || &a[0] != &b[0] {
		t.Fatal("hot sight cache not reused")
	}
	if w.flatFoundation(w.center(ramp), .25) || !w.flatFoundation(w.center(low), .25) || !w.flatFoundation(w.center(high), .25) {
		t.Fatal("foundation ramp/flat mismatch")
	}
	if w.flatFoundation(vec{4.9, 5.5}, .101) || !w.flatFoundation(vec{4.9, 5.5}, .099) {
		t.Fatal("exact ramp footprint overlap mismatch")
	}
	if !w.terrainFits(w.center(ramp), .25) || w.terrainFits(w.center(w.idx(5, 4)), .25) {
		t.Fatal("navigation terrain changed")
	}
}
func TestHeightQuarryStaticTopology(t *testing.T) {
	oldMask := newFixedWorld(quarryMap, 77)
	coarse := quarryStandardCoarseWorld()
	for i, tile := range coarse.terrain {
		x, y := coarse.xy(i)
		if tile != oldMask.terrain[oldMask.idx(x/2, y/2)] {
			t.Fatal("accepted coarse geometry changed", x, y)
		}
	}
	var stable string
	for _, mode := range []string{"teams", "ffa"} {
		for n := 2; n <= 8; n++ {
			if mode == "teams" && n%2 != 0 {
				continue
			}
			for _, seed := range []int64{0, 7, 512} {
				g := quarryMatch(n, mode, seed, "forge")
				if g == nil || g.world.width() != 154 {
					t.Fatal("fixed Standard map", mode, n, seed)
				}
				w := &g.world
				if stable == "" {
					stable = w.elevation
				}
				if len(stable) != len(w.terrain) || w.elevation != stable {
					t.Fatal("roster-dependent tags", mode, n, seed)
				}
				for _, p := range g.players {
					v := g.View(p.ID)
					if v.Elevation != stable || !reflect.DeepEqual(v.BaseSites, g.baseSites) || !reflect.DeepEqual(v.Deposits, g.deposits) {
						t.Fatal("public map not identical", mode, n, seed, p.ID)
					}
				}
			}
		}
	}
	g := quarryMatch(4, "teams", 42, "forge")
	w := &g.world
	counts := map[byte]int{}
	for i, tag := range []byte(w.elevation) {
		counts[tag]++
		x, y := w.xy(i)
		interior := x >= 2 && x < w.width()-2 && y >= 2 && y < w.width()-2
		if (tag == elevCliff) != (interior && !w.ground(i)) {
			t.Fatal("actual ring cliff or ordinary border mistagged", x, y, tag)
		}
		if !interior && w.elevHighOpen[i] {
			t.Fatal("ordinary outer rock transparent", x, y)
		}
		if tag == elevRamp && !w.ground(i) || tag == elevCliff && w.ground(i) {
			t.Fatal("invalid tag", x, y, tag)
		}
		if tag != elevLow || !w.ground(i) {
			continue
		}
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				if dx == 0 && dy == 0 {
					continue
				}
				j := w.idx(x+dx, y+dy)
				if w.ground(j) && w.elevation[j] == elevHigh {
					t.Fatal("unmarked direct transition", x, y, dx, dy)
				}
			}
		}
	}
	if counts[elevLow] != 1263 || counts[elevHigh] != 21236 || counts[elevRamp] != 131 || counts[elevCliff] != 1086 || fmt.Sprintf("%x", sha256.Sum256(w.terrain)) != "1b1c2a5fb0013b8bd55a5b3392d7ab79f40f38845dd55e82edcc64eaea553093" || fmt.Sprintf("%x", sha256.Sum256([]byte(stable))) != "61dd9c53bf978ee5cf89b24015b8792a4033058e80f5bd615c48de0244eb0b62" {
		t.Fatal("tag geometry changed", counts)
	}
	for _, id := range []string{"quarry", "dams", "delta", "reservoir", "ring"} {
		for _, expanded := range []bool{false, true} {
			cfg := liveBoard(id, 4)
			cfg.Expanded = expanded
			other := New(cfg)
			if other == nil {
				t.Fatal("board lost", id, expanded)
			}
			field := other.View(1).Elevation
			if (field != "") != (expanded && (id == "quarry" || id == ringMap)) {
				t.Fatal("legacy or Standard scope", id, expanded)
			}
			if field == "" {
				wire, _ := json.Marshal(other.View(1))
				if bytes.Contains(wire, []byte(`"elevation"`)) {
					t.Fatal("old profile shouldn't encode field", id, expanded)
				}
			}
		}
	}
	t.Logf("Quarry154 all 33 roster/seed cases; tags SHA256 %x; low=%d high=%d ramp=%d cliff=%d; %d coarse cells and independent actual contour hash exact; no open-cell edge bypass; Quarry and Ring Standard heights; other maps/Classic omitted", sha256.Sum256([]byte(stable)), counts[elevLow], counts[elevHigh], counts[elevRamp], counts[elevCliff], len(w.terrain))
}

// The accepted map placement guarantees must remain legal after height
// introduces a stricter foundation rule. Do not silently relocate a marker
// or a single finite vein just to satisfy this proof.
func TestHeightAllFixedQuarrySitesAndVeins(t *testing.T) {
	for _, race := range []string{"forge", "drift", "prism", BastionFaction} {
		g := quarryMatch(8, "teams", 42, race)
		if g == nil || len(g.baseSites) != 16 || len(g.deposits) != 59 {
			t.Fatal("map data lost", race)
		}
		p := g.byPlayer[1]
		r := g.spec(p, "hq").Radius + .18
		for _, s := range g.baseSites {
			q := vec{s.X, s.Y}
			if !g.world.terrainFits(q, r) || !g.world.buildTerrainFits(q, r) || !g.world.flatFoundation(q, r) || !g.world.highCell(g.world.cell(q)) {
				t.Errorf("%s HQ pad %v radius %.2f intersects slope or non-ground", race, q, r)
			}
		}
		for _, side := range g.players {
			hq := g.alive(side.hq)
			if hq == nil || !g.world.flatFoundation(pos(hq), hq.spec.Radius+.18) {
				t.Fatal("starting HQ not flat", race, side.ID)
			}
		}
		for _, v := range g.solids {
			if v.Kind == "ore" && (!g.world.flatFoundation(pos(v), siphonSpec.Radius) || !g.world.buildTerrainFits(pos(v), siphonSpec.Radius)) {
				t.Errorf("%s ore %d at %v not eligible for height-safe Siphon radius %.2f", race, v.ID, pos(v), siphonSpec.Radius)
			}
		}
	}
	t.Log("all 16 actual HQ markers × four race footprints; all 59 exact ore centres checked for height-safe Siphon geometry")
}
func heightQuarryFixture(t *testing.T) *Game {
	t.Helper()
	cfg := liveBoard("quarry", 4)
	cfg.Objective = "elimination"
	g := New(cfg)
	for _, e := range g.actors {
		if e.Kind == "worker" {
			setOrder(e, "hold", pos(e), 0)
		}
	}
	return g
}
func heightCombatPair(t *testing.T, g *Game, lowR, highR float64) (vec, vec) {
	t.Helper()
	w := &g.world
	m := w.middle()
	for y := int(m.y) - 23; y < int(m.y)+24; y++ {
		for x := int(m.x) - 25; x < int(m.x)+26; x++ {
			l := w.idx(x, y)
			low := w.center(l)
			if w.elevation[l] != elevLow || !w.flatFoundation(low, lowR) || !g.clearAt(low, lowR, 0, true) {
				continue
			}
			for dy := -8; dy <= 8; dy++ {
				for dx := -8; dx <= 8; dx++ {
					d := dx*dx + dy*dy
					if d > 65 || d < 9 {
						continue
					}
					h := w.idx(x+dx, y+dy)
					high := w.center(h)
					if w.highCell(h) && w.flatFoundation(high, highR) && g.clearAt(high, highR, 0, true) && !w.clearRay(l, h) && w.fireRay(l, h) && seesCell(w, h, l, 10) {
						return low, high
					}
				}
			}
		}
	}
	t.Fatal("no real pair across existing cliff within ordinary range")
	return vec{}, vec{}
}
func heightEntityMissing(t *testing.T, s State, id int) {
	t.Helper()
	for _, e := range s.Entities {
		if e.ID == id || e.Target == id {
			t.Fatal("hidden upper actor leaked", e)
		}
	}
	for _, e := range s.Events {
		if e.From == id || e.Target == id {
			t.Fatal("hidden upper actor event leaked", e)
		}
	}
}
func TestHeightActualQuarryCombatVisibility(t *testing.T) {
	g := heightQuarryFixture(t)
	w := &g.world
	low, high := heightCombatPair(t, g, .84, .30)
	// Real server actors in the existing map; no paid-match claim for the staged
	// tower and scout. Ordinary accepted attack spec and normal command/Step.
	shooter := g.createAt(4, "tower", low, true)
	shooter.Mod = "stinger"
	g.completeBroodMorph(shooter)
	target := g.createAt(1, "scout", high, true)
	setOrder(target, "hold", high, 0)
	target.cooldown = 100
	refresh := func() { g.fillBuckets(); g.reveal() }
	refresh()
	p := g.byPlayer[4]
	enemy := g.byPlayer[1]
	a, b := w.cell(low), w.cell(high)
	if g.canSee(p, target) || !g.canSee(enemy, shooter) || g.View(p.ID).Fog[b] == '2' || g.View(p.ID).Terrain[b] != '?' || g.View(enemy.ID).Fog[a] != '2' {
		t.Fatal("wrong personal asymmetry", low, high)
	}
	hp := target.HP
	cmd := Command{Op: "attack", IDs: []int{shooter.ID}, Target: target.ID}
	if g.Command(p.ID, cmd) == nil || g.bestEnemy(shooter, shooter.spec.Range) == target {
		t.Fatal("blind uphill targeting")
	}
	heightEntityMissing(t, g.View(p.ID), target.ID)
	g.Step()
	if target.HP != hp {
		t.Fatal("blind shot hit")
	}
	// Enforce actual ally vision, not a local fixture assignment to teamSight.
	// A same-team drone placed in a legal adjacent high cell.
	var mate *actor
	for _, d := range []vec{{2, 0}, {-2, 0}, {0, 2}, {0, -2}, {2, 2}, {-2, -2}} {
		q := high.add(d)
		if w.highCell(w.cell(q)) && g.clearAt(q, .3, 0, true) && w.fireRay(w.cell(q), b) {
			mate = g.createAt(2, "scout", q, true)
			setOrder(mate, "hold", q, 0)
			mate.cooldown = 100
			break
		}
	}
	if mate == nil {
		t.Fatal("no actual allied high spot")
	}
	refresh()
	if !g.canSee(p, target) || !g.canFireAt(shooter, target) || g.View(p.ID).Fog[b] != '2' {
		t.Fatal("allied high sight not enabling ordinary shot")
	}
	if err := g.Command(p.ID, cmd); err != nil {
		t.Fatal(err)
	}
	g.Step()
	want := max(1, int(math.Round(float64(stingerDamage)-float64(target.spec.Armor)*.5)))
	if target.HP != hp-want {
		t.Fatalf("ordinary damage mismatch %d want %d", hp-target.HP, want)
	}
	// Remove the observer from the sight area, leaving the enemy on the same
	// height coordinate. Ordinary last-observed memory persists without ID.
	mate.X, mate.Y = g.byPlayer[2].home.x, g.byPlayer[2].home.y
	shooter.cooldown = 0
	refresh()
	if g.canSee(p, target) || g.View(p.ID).Fog[b] != '1' || g.Command(p.ID, cmd) == nil {
		t.Fatal("lost allied vision didn't close upper target")
	}
	heightEntityMissing(t, g.View(p.ID), target.ID)
	hp = target.HP
	g.Step()
	if target.HP != hp {
		t.Fatal("lost contact fired")
	}
	t.Logf("Quarry actual low %v/high %v distance %.2f; ally opens high; ordinary damage %d; on loss memory remains, target and damage disappear", low, high, distance(low, high), want)
}
func TestHeightActualRampMoveAndBuild(t *testing.T) {
	g := heightQuarryFixture(t)
	w := &g.world
	m := w.middle()
	// Side gap centre line existing Quarry ring. Both endpoints remain ordinary
	// unclipped flat cells with enough clearance for the worker and heavy.
	hi := vec{m.x - 33.5, m.y + 2.5}
	lo := vec{m.x - 20.5, m.y + 2.5}
	ramp := vec{m.x - 27.5, m.y + 2.5}
	if !w.highCell(w.cell(hi)) || w.elevation[w.cell(lo)] != elevLow || w.elevation[w.cell(ramp)] != elevRamp {
		t.Fatal("wrong real ramp points", hi, lo, ramp)
	}
	u := firstActor(g, 1, "worker")
	u.X, u.Y = hi.x, hi.y
	u.ord = order{}
	for _, q := range []vec{lo, hi, ramp} {
		if !w.terrainFits(q, u.spec.Radius) {
			t.Fatal("point no longer fits", q)
		}
	}
	// With identical remembered terrain, move A* path equals the ordinary
	// legacy algorithm even on the real map: no alternate geometry edge.
	p := g.byPlayer[1]
	copy(p.memory, w.terrain)
	g.fillBuckets()
	g.reveal()
	original := g.path(u, lo)
	tags := w.elevation
	w.setElevation("")
	without := g.path(u, lo)
	w.setElevation(tags)
	if !reflect.DeepEqual(original, without) || len(original) == 0 {
		t.Fatal("movement planning changed", original, without)
	}
	for _, q := range []vec{lo, hi} {
		fieldCmd(t, g, 1, fieldMove(q, false, u.ID))
		sawRamp := false
		if !fieldAdvance(g, 260, func() bool {
			at := w.cell(pos(u))
			if w.elevation[at] == elevRamp {
				sawRamp = true
			}
			if !w.terrainFits(pos(u), u.spec.Radius) {
				t.Fatal("worker crossed physical cliff")
			}
			return distance(pos(u), q) < .2 && u.ord.kind == ""
		}) || !sawRamp {
			t.Fatal("actual move failed or bypassed ramp", pos(u), q, sawRamp)
		}
	}
	// Valid flat site (near ordinary observer), rejected slope including
	// a build whose centre is flat but footprint touches the slope.
	u.X, u.Y = ramp.x, ramp.y
	g.fillBuckets()
	g.reveal()
	balance := p.ore
	if g.Command(1, fieldBuild("depot", ramp, false, u.ID)) == nil || p.ore != balance || len(g.buildPlans) != 0 {
		t.Fatal("ramp charged or accepted")
	}
	u.X, u.Y = hi.x, hi.y
	g.fillBuckets()
	g.reveal()
	site := hi.add(vec{-4, 0})
	r := g.spec(p, "depot").Radius + .18
	if !w.flatFoundation(site, r) || !g.clearAt(site, r, 0, true) || !g.siteInSight(p, site, r) {
		t.Fatal("bad upper test site", site)
	}
	fieldCmd(t, g, 1, fieldBuild("depot", site, false, u.ID))
	if p.ore != balance-g.spec(p, "depot").Cost {
		t.Fatal("upper ordinary debit")
	}
	if !fieldAdvance(g, 300, func() bool { e := findOwnedSite(g, 1, "depot", site); return e != nil && e.Build >= 1 }) {
		t.Fatal("upper flat building failed")
	}
	t.Logf("existing ramps traversed both directions; path exact %d nodes; red ramp rejected atomically; upper paid build complete", len(original))
}

func TestHeightActualDownhillShotAndBlindEvent(t *testing.T) {
	g := heightQuarryFixture(t)
	w := &g.world
	low, high := heightCombatPair(t, g, .30, .84)
	if !w.flatFoundation(high, .84) || !g.clearAt(high, .84, 0, true) {
		t.Fatal("no high legal site")
	}
	tower := g.createAt(4, "tower", high, true)
	tower.Mod = "stinger"
	g.completeBroodMorph(tower)
	victim := g.createAt(1, "scout", low, true)
	setOrder(victim, "hold", low, 0)
	victim.cooldown = 100
	g.fillBuckets()
	g.reveal()
	if !g.canSee(g.byPlayer[4], victim) || g.canSee(g.byPlayer[1], tower) || !g.canFireAt(tower, victim) {
		t.Fatal("downhill legal sight/range")
	}
	if err := g.Command(4, Command{Op: "attack", IDs: []int{tower.ID}, Target: victim.ID}); err != nil {
		t.Fatal(err)
	}
	hp := victim.HP
	g.Step()
	want := max(1, int(math.Round(float64(stingerDamage)-float64(victim.spec.Armor)*.5)))
	if hp-victim.HP != want {
		t.Fatal("downhill ordinary damage mismatch", hp-victim.HP, want)
	}
	s := g.View(1)
	heightEntityMissing(t, s, tower.ID)
	event := false
	for _, e := range s.Events {
		if e.Kind == "shot" && e.Target == victim.ID && e.From == 0 && (vec{e.X, e.Y}) == low {
			event = true
		}
	}
	if !event {
		t.Fatal("victim didn't receive anonymised shot event")
	}
	t.Logf("downhill ordinary damage %d; blind victim gets anonymised shot at own position only", want)
}

func TestHeightActualAutoAndOwnScoutReveal(t *testing.T) {
	g := heightQuarryFixture(t)
	w := &g.world
	m := w.middle()
	low, high := vec{m.x - 30.5, m.y + 2.5}, vec{m.x - 31.5, m.y + 2.5}
	// Discover exact adjacent ramp/high cells along this existing west gap.
	ok := false
	for x := int(m.x) - 36; x < int(m.x)-19; x++ {
		y := int(m.y) + 2
		a, b := w.idx(x, y), w.idx(x+1, y)
		if w.elevation[a] == elevHigh && w.elevation[b] == elevRamp && g.clearAt(w.center(a), .3, 0, true) && g.clearAt(w.center(b), .3, 0, true) {
			high, low = w.center(a), w.center(b)
			ok = true
			break
		}
	}
	if !ok {
		t.Fatal("no adjacent actual ramp/upper")
	}
	watcher := g.createAt(1, "scout", low, true)
	target := g.createAt(2, "scout", high, true)
	setOrder(watcher, "hold", low, 0)
	setOrder(target, "hold", high, 0)
	target.cooldown = 100
	refresh := func() { g.fillBuckets(); g.reveal() }
	refresh()
	if g.autoEligible(watcher, target) || g.bestEnemy(watcher, watcher.spec.Range) == target || !g.autoEligible(target, watcher) {
		t.Fatal("auto sight/range bypass or downhill unavailable")
	}
	// Own scout above unlocks ordinary contact even while watcher is still
	// down on the ramp. No widening of the automatic acquisition threshold.
	q := high.add(vec{-2, 0})
	if !w.highCell(w.cell(q)) || !g.clearAt(q, .30, 0, true) {
		t.Fatal("bad own scout location")
	}
	scout := g.createAt(1, "scout", q, true)
	setOrder(scout, "hold", q, 0)
	scout.cooldown = 100
	refresh()
	if !g.canSee(g.byPlayer[1], target) || !g.autoEligible(watcher, target) || g.autoTarget(watcher, 0, true) != target {
		t.Fatal("own high scout did not allow normal auto attack")
	}
	before := watcher.spec.Range
	dmg := watcher.spec.Damage
	target.X, target.Y = high.x-5, high.y
	refresh()
	if !g.canSee(g.byPlayer[1], target) || g.autoEligible(watcher, target) || watcher.spec.Range != before || watcher.spec.Damage != dmg {
		t.Fatal("visibility extended auto/range")
	}
}

func TestHeightHeavyUsesExistingRamp(t *testing.T) {
	g := heightQuarryFixture(t)
	w := &g.world
	m := w.middle()
	hi := vec{m.x - 33.5, m.y + 2.5}
	lo := vec{m.x - 20.5, m.y + 2.5}
	u := g.createAt(1, "heavy", hi, true)
	g.fillBuckets()
	g.reveal()
	for _, q := range []vec{lo, hi} {
		fieldCmd(t, g, 1, fieldMove(q, false, u.ID))
		sawRamp := false
		if !fieldAdvance(g, 260, func() bool {
			at := w.cell(pos(u))
			if w.elevation[at] == elevRamp {
				sawRamp = true
			}
			if !w.terrainFits(pos(u), u.spec.Radius) {
				t.Fatal("heavy crossed physical cliff")
			}
			return distance(pos(u), q) < .2 && u.ord.kind == ""
		}) || !sawRamp {
			t.Fatal("heavy failed or bypassed ramp", pos(u), q, sawRamp)
		}
	}
}

func TestHeightSpecialSiteSlopeRule(t *testing.T) {
	g := heightQuarryFixture(t)
	w := &g.world
	m := w.middle()
	high := vec{m.x - 33.5, m.y + 2.5}
	ramp := vec{m.x - 27.5, m.y + 2.5}
	// Actual old map, staged valid actors (not a paid match). A moveable
	// Welts building is allowed a clear flat destination, not a ramp.
	d := g.createAt(2, "depot", high.add(vec{-2, 0}), true)
	g.fillBuckets()
	g.reveal()
	if err := g.Command(2, Command{Op: "relocate", IDs: []int{d.ID}, X: ramp.x, Y: ramp.y}); err == nil || d.Moving {
		t.Fatal("relocation settled on a slope")
	}
	// Even a hypothetical authored vein on the slope cannot grant a free
	// siphon or debit a paid one. The current map's real veins stay unchanged.
	p := g.byPlayer[3]
	hq := g.alive(p.hq)
	hq.X, hq.Y = high.x, high.y
	g.grid.dirty = true
	v := g.createAt(0, "ore", ramp, true)
	v.oreCluster = v.ID
	g.iris.veins = append(g.iris.veins, v)
	g.fillBuckets()
	g.reveal()
	if !g.canSee(p, v) || !g.siteInSight(p, ramp, siphonSpec.Radius) || !g.clearAt(ramp, siphonSpec.Radius, v.ID, true) || g.localCluster(hq) != v.ID {
		t.Fatal("siphon fixture not otherwise legal")
	}
	before := p.ore
	if g.legalSiphon(p, hq, v, v.ID) || g.Command(p.ID, Command{Op: "siphon", IDs: []int{hq.ID}, Target: v.ID}) == nil || p.ore != before {
		t.Fatal("slope siphon accepted/charged")
	}
	// Restrict only this synthetic tumor cycle's cover to the slope; all
	// other legality checks see the actor, its own slime and an empty cell.
	p4 := g.byPlayer[4]
	root := g.createAt(4, "node", high.add(vec{0, 2}), true)
	root.Mod = "tumors"
	root.growth = 18
	root.tumorNext = 1
	g.tick = 1
	g.fillBuckets()
	g.reveal()
	near := ramp.add(vec{0, 2})
	i := w.cell(near)
	if w.elevation[i] != elevRamp || !g.siteInSight(p4, near, tumorSpec.Radius) || !g.clearAt(near, tumorSpec.Radius, 0, true) {
		t.Fatal("tumor fixture not otherwise legal")
	}
	p4.slime = make([]byte, len(w.terrain))
	p4.slime[i] = 10
	g.tryTumor(root)
	for _, e := range g.solids {
		if e.Kind == tumorKind && e.tumorParent == root.ID {
			t.Fatal("automatic tumor created on slope")
		}
	}
}

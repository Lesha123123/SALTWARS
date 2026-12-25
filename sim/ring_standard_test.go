package sim

import (
	"crypto/sha256"
	"encoding/json"
	"math"
	"reflect"
	"slices"
	"testing"
)

func ringMatch(n int, mode string, seed int64, allRace string) *Game {
	players := make([]Player, n)
	for i := range players {
		race := allRace
		if race == "" {
			race = []string{"forge", "drift", "prism", BastionFaction}[i%4]
		}
		players[i] = Player{ID: i + 1, Team: i%2 + 1, Faction: race}
	}
	return New(Config{Expanded: true, Map: ringMap, Mode: mode, Objective: "control", Seed: seed, Players: players})
}

type ringNeutral struct {
	at     vec
	amount int
	group  vec
}

func ringGeometry(g *Game) []ringNeutral {
	first := map[int]vec{}
	var out []ringNeutral
	for _, v := range g.solids {
		if v.Kind != "ore" {
			continue
		}
		if _, ok := first[v.oreCluster]; !ok {
			first[v.oreCluster] = pos(v)
		}
		out = append(out, ringNeutral{pos(v), v.HP, first[v.oreCluster]})
	}
	return out
}
func TestRing154StaticLayoutsAndRoster(t *testing.T) {
	base := ringMatch(4, "teams", 42, "")
	if base == nil || base.world.width() != 154 || len(base.baseSites) != 16 || len(base.deposits) != 60 || len(base.world.publicStarts()) != 8 {
		t.Fatal("static baseline")
	}
	coarse := ringStandardWorld().terrain // untouched historical cells; live contour tested independently
	old := newWorld(ringMap, 77, 0)
	var gates []int
	children := func(i int) [4]int { j := 2*(i/77)*154 + 2*(i%77); return [4]int{j, j + 1, j + 154, j + 155} }
	for i, v := range old.terrain {
		for _, j := range children(i) {
			if coarse[j] != v {
				t.Fatal("old rock changed", i, j)
			}
		}
	}
	for _, i := range old.passCells {
		for _, j := range children(i) {
			gates = append(gates, j)
		}
	}
	if !reflect.DeepEqual(gates, base.world.passCells) || len(gates) != 144 {
		t.Fatal("old gate mask changed", len(gates))
	}
	l := mapOf(ringMap, 77, 0)
	if len(base.stations) != 3 || base.View(1).Goal != relayGoal || base.equalRelayPoints != 0 {
		t.Fatal("old points missing")
	}
	for i, o := range l.objectives {
		if pos(base.stations[i]) != o.scale(2) {
			t.Fatal("relay moved", i)
		}
	}
	for i, h := range old.starts {
		if distance(h.scale(2), ringBases[i].home) > .71 {
			t.Fatal("home shifted farther than grid snap", i)
		}
	}
	c := liveBoard(ringMap, 4)
	c.Objective = "elimination"
	g0 := New(c)
	if g0 == nil || g0.end != 0 || g0.View(1).Goal != 0 || len(g0.stations) != 3 || !reflect.DeepEqual(g0.baseSites, base.baseSites) || !reflect.DeepEqual(ringGeometry(g0), ringGeometry(base)) {
		t.Fatal("elimination altered original gate/clock or geometry")
	}
	total := 0
	for _, v := range ringGeometry(base) {
		total += v.amount
	}
	oldTotal := (8*(780+900+780) + 8*600 + 4*570) * 3
	if total != oldTotal || total != 80280 {
		t.Fatal("old total salt", total, oldTotal)
	}
	hash := sha256.Sum256(base.world.terrain)
	want := ringGeometry(base)
	for _, mode := range []string{"teams", "ffa"} {
		for n := 2; n <= 8; n++ {
			if mode == "teams" && n%2 != 0 {
				continue
			}
			for _, seed := range []int64{0, 1, 2, 3, 4, 5, 6, 7, 512} {
				g := ringMatch(n, mode, seed, "")
				if g == nil || g.world.width() != 154 || sha256.Sum256(g.world.terrain) != hash || !reflect.DeepEqual(g.world.passCells, gates) || !reflect.DeepEqual(g.baseSites, base.baseSites) || !reflect.DeepEqual(g.deposits, base.deposits) || !reflect.DeepEqual(ringGeometry(g), want) {
					t.Fatal("seed/roster altered geometry", mode, n, seed)
				}
				slots := map[int]int{}
				for _, p := range g.players {
					k := slices.Index(g.world.starts[:], p.home)
					if k < 0 || slots[k] != 0 || pos(g.alive(p.hq)) != p.home {
						t.Fatal("duplicate/relocated home", p.ID, p.home)
					}
					slots[k] = p.Team
					v := g.View(p.ID)
					if !reflect.DeepEqual(v.BaseSites, base.baseSites) || !reflect.DeepEqual(v.Deposits, base.deposits) {
						t.Fatal("marker leak by recipient")
					}
				}
				if mode == "teams" {
					for k, team := range slots {
						if slots[(k+4)%8] != 3-team {
							t.Fatal("no opposite matched team seat", n, seed, k, team)
						}
					}
					// All occupied allied slots lie in one contiguous arc, never mixed
					// around the enemy when there are fewer than four seats.
					for _, team := range []int{1, 2} {
						found := false
						for start := 0; start < 8; start++ {
							ok := true
							for j := 0; j < n/2; j++ {
								if slots[(start+j)%8] != team {
									ok = false
								}
							}
							if ok {
								found = true
							}
						}
						if !found {
							t.Fatal("allies not contiguous", n, seed, team, slots)
						}
					}
				} else {
					var ordered []int
					for k := range slots {
						ordered = append(ordered, k)
					}
					slices.Sort(ordered)
					minGap, maxGap := 8, 0
					for i, k := range ordered {
						d := (ordered[(i+1)%n] + 8 - k) % 8
						minGap = min(minGap, d)
						maxGap = max(maxGap, d)
					}
					if maxGap-minGap > 1 {
						t.Fatal("uneven FFA distribution", n, seed, ordered)
					}
					if n%2 == 0 {
						for k := range slots {
							if slots[(k+4)%8] == 0 {
								t.Fatal("FFA missing opposite", n, seed, k)
							}
						}
					}
				}
			}
		}
	}
	raw, _ := json.Marshal(base.View(1).BaseSites)
	var public []map[string]any
	if json.Unmarshal(raw, &public) != nil || len(public) != 16 {
		t.Fatal("marker schema")
	}
	for _, q := range public {
		if len(q) != 2 || q["x"] == nil || q["y"] == nil {
			t.Fatal("private marker field", q)
		}
	}
	t.Logf("Static Ring154 SHA256 %x, 60 veins/20 groups, 16 markers, stock=%d; old 144 gate cells and three relays preserved, 11 rosters ×9 seeds invariant", hash, total)
}
func TestRing154AuthoredFootprintsAndClusters(t *testing.T) {
	g := ringMatch(2, "teams", 42, "forge")
	if g == nil {
		t.Fatal("pilot failed")
	}
	var veins []*actor
	groups := map[int][]*actor{}
	for _, v := range g.solids {
		if v.Kind == "ore" {
			if v.rich || v.HP <= 0 || v.oreCluster == 0 || !g.world.terrainFits(pos(v), v.spec.Radius) || snapToGround(&g.world, pos(v), v.spec.Radius) != pos(v) {
				t.Fatal("invalid authored vein", pos(v), v.HP, v.oreCluster)
			}
			for _, prev := range veins {
				if distance(pos(v), pos(prev)) <= v.spec.Radius+prev.spec.Radius {
					t.Fatal("overlapping ore", pos(v), pos(prev))
				}
			}
			veins = append(veins, v)
			groups[v.oreCluster] = append(groups[v.oreCluster], v)
		}
	}
	if len(groups) != 20 {
		t.Fatal("cluster count", len(groups))
	}
	seenSites := map[vec]bool{}
	const hqR = 1.25
	const heavyR = .47
	for _, b := range ringBases {
		for _, site := range []struct {
			q          vec
			count, sum int
		}{{b.home, 4, 7380}, {b.expansion, 3, 1800}} {
			q := site.q
			if seenSites[q] || g.world.center(g.world.cell(q)) != q || !g.world.terrainFits(q, hqR+.18) {
				t.Fatal("illegal HQ footprint", q)
			}
			seenSites[q] = true
			var nearest *actor
			for _, v := range veins {
				if distance(q, pos(v)) < hqR+.18+v.spec.Radius {
					t.Fatal("ore on marked foundation", q, pos(v))
				}
				if nearest == nil || distance(q, pos(v)) < distance(q, pos(nearest)) {
					nearest = v
				}
			}
			for _, r := range g.stations {
				if distance(q, pos(r)) < hqR+.18+r.spec.Radius+.85 {
					t.Fatal("HQ blocks station", q, pos(r))
				}
			}
			group := groups[nearest.oreCluster]
			sum := 0
			for _, v := range group {
				sum += v.HP
				if distance(q, pos(v)) > 6 || distance(q, pos(v)) > siphonSourceRadius {
					t.Fatal("distant site ore", q, pos(v))
				}
			}
			if len(group) != site.count || sum != site.sum {
				t.Fatal("wrong nearby group", q, len(group), sum)
			}
			// Two actual opposite approach corridors with the larger ground
			// unit radius. Sample their entire straight segments; neither can
			// intersect rock or a salt collider or the future HQ footprint.
			for _, sgn := range []float64{-1, 1} {
				for d := hqR + .18 + heavyR + .05; d <= 4.2; d += .1 {
					in := b.inward()
					p := q.add(vec{-in.y, in.x}.scale(d * sgn))
					if !g.world.terrainFits(p, heavyR) {
						t.Fatal("blocked side approach", q, p)
					}
					for _, v := range veins {
						if distance(p, pos(v)) < heavyR+v.spec.Radius {
							t.Fatal("ore obstructs approach", q, p, pos(v))
						}
					}
				}
			}
		}
	}
	for _, race := range []string{"forge", "drift", "prism", BastionFaction} {
		g := ringMatch(8, "teams", 42, race)
		if g == nil {
			t.Fatal(race)
		}
		for _, p := range g.players {
			h := g.alive(p.hq)
			if h == nil || !g.world.terrainFits(pos(h), h.spec.Radius+.18) {
				t.Fatal("start footprint", race, p.ID)
			}
			workers := 0
			for _, u := range g.actors {
				if u.Owner == p.ID && u.Kind == "worker" {
					workers++
					if !g.clearAt(pos(u), u.spec.Radius, u.ID, true) {
						t.Fatal("start worker collision", race, p.ID, pos(u))
					}
				}
			}
			if workers != 3 {
				t.Fatal("wrong worker stock", race, p.ID)
			}
			if race == "prism" {
				ss := irisStructures(g, p.ID, siphonKind)
				if len(ss) != 1 || ss[0].Build != 1 || p.ore != 180 {
					t.Fatal("Iris start", p.ID, ss)
				}
				v := g.alive(ss[0].siphonOre)
				if v == nil || v.oreCluster != g.localCluster(h) || distance(pos(v), pos(h)) > 6 {
					t.Fatal("Iris wrong cluster", p.ID)
				}
				// No genuinely nearer legal vein should have been skipped.
				for _, other := range g.iris.veins {
					if g.legalSiphon(p, h, other, v.oreCluster) && distance(pos(h), pos(other))+1e-8 < distance(pos(h), pos(v)) {
						t.Fatal("missed closer eligible vein", p.ID)
					}
				}
			}
			if race == BastionFaction {
				if g.freeBroodCount(h) != 2 {
					t.Fatal("start eggs", p.ID)
				}
				for _, u := range g.broodChildren[h.ID] {
					if !g.world.terrainFits(pos(u), cocoonSpec.Radius) {
						t.Fatal("brood body invalid", p.ID)
					}
				}
			}
		}
	}
	t.Log("16 HQ markers exact grid centres, 20 distinct vein clusters, no ore/rock/relay overlap, two unobstructed heavy-radius approaches, all 8 starts × four races, Iris nearest held, Ostov 2 bodies")
}

func TestRing154AdmissionAndClassic(t *testing.T) {
	for _, mode := range []string{"teams", "ffa"} {
		for n := 1; n <= 9; n++ {
			good := n >= 2 && n <= 8 && (mode == "ffa" || n%2 == 0)
			if got := MapStartProblem(ringMap, mode, "control", n, n/2, n-n/2) == ""; got != good {
				t.Fatal(mode, n, got)
			}
		}
	}
	if MapStartProblem(ringMap, "teams", "elimination", 4, 3, 1) == "" {
		t.Fatal("unequal teams")
	}
	for _, n := range []int{2, 4, 6, 8} {
		cfg := liveBoard(ringMap, n)
		cfg.Expanded = false
		cfg.Seed = 512
		g := New(cfg)
		old := newWorld(ringMap, worldSizeFor(n), 1)
		if g == nil || g.world.width() != old.width() || !reflect.DeepEqual(g.world.terrain, old.terrain) || len(g.baseSites) != 0 || len(g.deposits) != 28 {
			t.Fatal("Classic Ring changed", n)
		}
		layout := mapOf(ringMap, worldSizeFor(n), 1)
		for i, q := range layout.objectives {
			if pos(g.stations[i]) != q {
				t.Fatal("Classic seed axis changed", i)
			}
		}
	}
	if classicMapStartProblem(ringMap, "teams", "control", 3, 2, 1) != "" {
		t.Fatal("Classic admission changed")
	}
	var opt Option
	for _, m := range StandardRules().Maps {
		if m.ID == ringMap {
			opt = m
		}
	}
	if opt.Size != 154 || !reflect.DeepEqual(opt.Formats, ringStandardFormats()) || opt.Desc == "" {
		t.Fatal("catalog not authoritative")
	}
	for _, m := range Encyclopedia("test").Maps {
		if m.ID == ringMap {
			if m.Stats["size"] != 154 || m.Stats["pointCount"] != 3 || !reflect.DeepEqual(m.Formats, opt.Formats) || m.Desc != ringStandardDesc {
				t.Fatal("guide discrepancy", m)
			}
			for _, mech := range m.Mechanics {
				if mech.Title == "Размер от 2 мест" {
					t.Fatal("dynamic guide size")
				}
			}
		}
	}
	if MapStartProblem(damsMap, "teams", "control", 8, 4, 4) != "" || classicMapStartProblem(quarryMap, "ffa", "control", 2, 1, 1) == "" {
		t.Fatal("other map changed")
	}
}
func TestRing154GroundRoutes(t *testing.T) {
	g := ringMatch(4, "teams", 42, "forge")
	if g == nil {
		t.Fatal("pilot failed")
	}
	p := g.byPlayer[1]
	// Static route fixture with fully known authored geometry. The real
	// match only learns terrain through normal sight; this cannot affect wire.
	copy(p.memory, g.world.terrain)
	for i := range g.teamSight[p.Team] {
		g.teamSight[p.Team][i] = 2
	}
	worst := 0.
	for i, b := range ringBases {
		for _, kind := range []string{"worker", "heavy"} {
			a := b.home.add(b.inward().scale(2.65))
			z := b.expansion.sub(b.inward().scale(2.65))
			u := g.createAt(p.ID, kind, a, true)
			for _, route := range [][2]vec{{a, z}, {z, a}} {
				u.X, u.Y = route[0].x, route[0].y
				// Straight swept corridor is admissible, so its Euclidean length is
				// the actual shortest legal route, not a guessed unobstructed baseline.
				if !g.directFit(u, route[1]) {
					t.Fatal("cluster obstructed direct corridor", i, kind, route)
				}
				way := g.path(u, route[1])
				if len(way) == 0 || distance(way[len(way)-1], route[1]) > .13 {
					t.Fatal("path fails reachable expansion", i, kind, route)
				}
				total := 0.
				prev := route[0]
				for _, q := range way {
					d := distance(prev, q)
					total += d
					for j := 0; j <= int(math.Ceil(d/.18)); j++ {
						n := max(1, int(math.Ceil(d/.18)))
						pt := prev.add(q.sub(prev).scale(float64(j) / float64(n)))
						if !g.clearAt(pt, u.spec.Radius, u.ID, false) {
							t.Fatal("planned path intersects actual geometry", i, kind, pt)
						}
					}
					prev = q
				}
				ratio := total / distance(route[0], route[1])
				worst = max(worst, ratio)
				if ratio > 1.25 {
					t.Fatal("expansion path too long", i, kind, ratio, route, way)
				}
			}
			u.HP = 0
			g.removeDead()
		}
	}

	// Real diagonal approach and return with the closed shutters, before
	// any central capture. Geometry is actual, actors are test-inserted.
	c := struct{ from, to vec }{vec{96.5, 57.5}, vec{85.5, 68.5}}
	for _, kind := range []string{"worker", "heavy"} {
		u := g.createAt(p.ID, kind, c.from, true)
		if !g.clearAt(c.from, u.spec.Radius, u.ID, false) || !g.directFit(u, c.to) {
			t.Fatal("diagonal bypass obstructed", kind)
		}
		for _, point := range []vec{c.to, c.from} {
			if err := g.Command(p.ID, Command{Op: "move", IDs: []int{u.ID}, X: point.x, Y: point.y}); err != nil {
				t.Fatal(err)
			}
			for j := 0; j < 180 && distance(pos(u), point) > .15; j++ {
				before := pos(u)
				g.Step()
				if !g.world.terrainFits(pos(u), u.spec.Radius) || !g.world.clearStep(before, pos(u), u.spec.Radius) {
					t.Fatal("physical rock crossed")
				}
			}
			if distance(pos(u), point) > .15 || g.world.passOpen {
				t.Fatal("closed-gate diagonal bypass/return failed", kind, pos(u), point)
			}
		}
		u.HP = 0
		g.removeDead()
	}
	t.Logf("32 real worker/heavy planner routes home↔expansion, max ratio %.3f; actual closed-gate diagonal bypass/returns", worst)
}
func TestRing154ActualCaptureAndFog(t *testing.T) {
	cfg := liveBoard(ringMap, 2)
	cfg.Objective = "elimination"
	g := New(cfg)
	w := &g.world
	m := w.middle()
	s := g.createAt(1, "scout", m.add(vec{.5, 29.5}), true)
	enemy := g.createAt(2, "scout", m.add(vec{1.8, 0}), true)
	tag := w.cell(m.add(vec{.5, 24.5}))
	if w.ground(tag) || g.directFit(s, m.add(vec{.5, 3.5})) {
		t.Fatal("shutter not initially closed")
	}
	g.reveal()
	if g.View(1).Terrain[tag] != '#' || g.View(1).Fog[tag] != '2' {
		t.Fatal("closed gate observation")
	}
	s.X, s.Y = g.byPlayer[1].home.x, g.byPlayer[1].home.y
	g.reveal()
	if g.View(1).Fog[tag] != '1' {
		t.Fatal("shutter not concealed")
	}
	for range captureTicks - 1 {
		g.Step()
	}
	if w.passOpen || g.View(1).Stations[0].Owner != 0 {
		t.Fatal("partial capture opened gate")
	}
	g.Step()
	v := g.View(1)
	if !w.passOpen || !w.ground(tag) || v.Stations[0].Owner != 2 || v.Terrain[tag] != '#' || v.Fog[tag] != '1' || v.Goal != 0 || v.EndTick != 0 {
		t.Fatal("capture or memory/clock wrong", w.passOpen, v.Terrain[tag], v.Fog[tag])
	}
	s.X, s.Y = m.x+.5, m.y+29.5
	g.reveal()
	if !g.directFit(s, m.add(vec{.5, 3.5})) || g.View(1).Terrain[tag] != '.' {
		t.Fatal("new gate physically or visually closed")
	}
	enemy.HP = 0
	g.Step()
	if !w.passOpen {
		t.Fatal("gate reclosed")
	}
	t.Log("actual capture opens 144 shutter cells in elimination without point goal/timer; remembered terrain remains closed until observed")
}

// A fixed-seed native simulation complements the live HTTP test's room
// random seed. No debug salt, injected builder, or instant completion.
func TestRing154FixedSeedPaidExpansion(t *testing.T) {
	g := New(Config{Expanded: true, Map: ringMap, Mode: "teams", Objective: "elimination", Seed: 42, Players: []Player{
		{ID: 1, Team: 1, Faction: "forge"}, {ID: 2, Team: 2, Faction: "prism"},
		{ID: 3, Team: 1, Faction: "drift"}, {ID: 4, Team: 2, Faction: BastionFaction},
	}})
	var workers [2]*actor
	var goals [2]vec
	var near [2]vec
	var cost [2]int
	for i := range workers {
		p := g.byPlayer[i+1]
		workers[i] = firstActor(g, p.ID, "worker")
		k := slices.Index(g.world.starts[:], p.home)
		b := ringBases[k]
		goals[i] = b.expansion
		near[i] = b.expansion.sub(b.inward().scale(2.5))
		cost[i] = g.spec(p, "hq").Cost
	}
	if !fieldAdvance(g, 600, func() bool { return g.byPlayer[1].ore >= cost[0] && g.byPlayer[2].ore >= cost[1] }) {
		t.Fatal("ordinary extraction didn't earn expansion", g.byPlayer[1].ore, g.byPlayer[2].ore)
	}
	for i, u := range workers {
		fieldCmd(t, g, i+1, fieldMove(near[i], false, u.ID))
	}
	if !fieldAdvance(g, 250, func() bool {
		return distance(pos(workers[0]), near[0]) < .18 && distance(pos(workers[1]), near[1]) < .18
	}) {
		t.Fatal("ordinary worker route did not reach legal approach")
	}
	for i, u := range workers {
		p := g.byPlayer[i+1]
		before, spent := p.ore, p.spent
		fieldCmd(t, g, p.ID, fieldBuild("hq", goals[i], false, u.ID))
		if p.ore != before-cost[i] || p.spent != spent+cost[i] {
			t.Fatal("expansion cost not reserved exactly", p.ID, p.ore, p.spent)
		}
	}
	if !fieldAdvance(g, 650, func() bool {
		for i, q := range goals {
			h := findOwnedSite(g, i+1, "hq", q)
			if h == nil || h.Build < 1 {
				return false
			}
		}
		return true
	}) {
		t.Fatal("actual paid expansion did not finish")
	}
	h := findOwnedSite(g, 2, "hq", goals[1])
	var local *actor
	for _, s := range irisStructures(g, 2, siphonKind) {
		if distance(pos(s), goals[1]) < 7 {
			local = s
		}
	}
	if local == nil || g.alive(local.siphonOre) == nil || g.alive(local.siphonOre).oreCluster != g.localCluster(h) {
		t.Fatal("actual Iris expansion grant not local")
	}
	h1 := findOwnedSite(g, 1, "hq", goals[0])
	if g.canSee(g.byPlayer[2], h1) || !reflect.DeepEqual(g.View(1).BaseSites, g.View(2).BaseSites) {
		t.Fatal("public marker leaked hidden new HQ")
	}
	t.Logf("seed42 natural extraction, exact paid ready HQs at MarTen %v and Iris %v; local grant and fog intact, tick%d", goals[0], goals[1], g.tick)
}

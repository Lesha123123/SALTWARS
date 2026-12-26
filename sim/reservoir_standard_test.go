package sim

import (
	"crypto/sha256"
	"math"
	"reflect"
	"slices"
	"testing"
)

func reservoirMatch(n int, mode string, seed int64, allRace string) *Game {
	players := make([]Player, n)
	for i := range players {
		r := allRace
		if r == "" {
			r = []string{"forge", "drift", "prism", BastionFaction}[i%4]
		}
		players[i] = Player{ID: i + 1, Team: i%2 + 1, Faction: r}
	}
	return New(Config{Expanded: true, Map: reservoirMap, Mode: mode, Objective: "control", Seed: seed, Players: players})
}

func TestReservoir154AuthoredFootprintsAndClusters(t *testing.T) {
	g := reservoirMatch(2, "teams", 42, "forge")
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
	for _, b := range reservoirBases {
		for _, site := range []struct {
			q          vec
			count, sum int
		}{{b.home, 4, 6900}, {b.expansion, 3, 3780}} {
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
					p := q.add(vec{d * sgn, 0})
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
		g := reservoirMatch(8, "teams", 42, race)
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

func TestReservoir154GroundRoutes(t *testing.T) {
	g := reservoirMatch(4, "teams", 42, "forge")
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
	for i, b := range reservoirBases {
		for _, kind := range []string{"worker", "heavy"} {
			a := b.home.add(b.inward.scale(2.65))
			z := b.expansion.sub(b.inward.scale(2.65))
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
					t.Fatal("expansion path too long", i, kind, ratio)
				}
			}
			u.HP = 0
			g.removeDead()
		}
	}
	t.Logf("32 home-to-expansion planner paths, worker/heavy, max ratio %.3f against straight legal shortest", worst)
}

func TestReservoir154StaticLayoutsAndRoster(t *testing.T) {
	baseline := reservoirMatch(4, "teams", 42, "")
	if baseline == nil || baseline.world.width() != 154 || len(baseline.deposits) != 60 || len(baseline.baseSites) != 16 || len(baseline.world.publicStarts()) != 8 {
		t.Fatal("wrong fixed map")
	}
	coarse := reservoirStandardWorld().terrain // untouched historical cells; live contour tested independently
	old := newReservoir(77)
	for i, c := range old.terrain {
		j := 2*(i/77)*154 + 2*(i%77)
		for _, k := range []int{j, j + 1, j + 154, j + 155} {
			if coarse[k] != c {
				t.Fatal("old shoreline changed", i, k)
			}
		}
	}
	if len(baseline.stations) != 1 || pos(baseline.stations[0]) != old.middle().scale(2) || baseline.View(1).Goal != relayGoal {
		t.Fatal("central objective changed")
	}
	c := liveBoard(reservoirMap, 4)
	c.Objective = "elimination"
	elimination := New(c)
	if elimination == nil || len(elimination.stations) != 0 || elimination.end != 0 || elimination.View(1).Goal != 0 ||
		!reflect.DeepEqual(elimination.baseSites, baseline.baseSites) || !reflect.DeepEqual(damsGeometry(elimination), damsGeometry(baseline)) {
		t.Fatal("elimination geometry/timer mismatch")
	}
	terrainHash := sha256.Sum256(baseline.world.terrain)
	geometry := damsGeometry(baseline)
	totalStock := 0
	for _, v := range geometry {
		totalStock += v.Salt
	}
	if totalStock != 95520 {
		t.Fatal("stock mismatch", totalStock)
	}
	for _, mode := range []string{"teams", "ffa"} {
		for n := 2; n <= 8; n++ {
			if mode == "teams" && n%2 != 0 {
				continue
			}
			for _, seed := range []int64{0, 1, 2, 3, 4, 5, 6, 7, 512} {
				g := reservoirMatch(n, mode, seed, "")
				if g == nil || g.world.width() != 154 || sha256.Sum256(g.world.terrain) != terrainHash ||
					!reflect.DeepEqual(g.baseSites, baseline.baseSites) || !reflect.DeepEqual(g.deposits, baseline.deposits) || !reflect.DeepEqual(damsGeometry(g), geometry) {
					t.Fatal("roster-dependent public geometry", mode, n, seed)
				}
				present := map[vec]bool{}
				left := 0
				var countQuadrant [4]int
				for _, p := range g.players {
					h := p.home
					if present[h] || !slices.Contains(g.world.publicStarts(), h) || pos(g.alive(p.hq)) != h {
						t.Fatal("home duplicated or relocated", mode, n, seed, h)
					}
					present[h] = true
					q := 0
					if h.x < 77 {
						left++
					} else {
						q |= 2
					}
					if h.y >= 77 {
						q |= 1
					}
					countQuadrant[q]++
					if mode == "teams" && ((h.x < 77) != (p.Team == 1) != (seed&1 == 1)) {
						t.Fatal("bank assignment", h, p.Team, seed)
					}
					view := g.View(p.ID)
					if !reflect.DeepEqual(view.BaseSites, baseline.baseSites) || !reflect.DeepEqual(view.Deposits, baseline.deposits) {
						t.Fatal("private marker leak", p.ID)
					}
				}
				if absInt(n-2*left) > 1 {
					t.Fatal("unbalanced banks", mode, n, seed, left)
				}
				if n%2 == 0 {
					for q := range present {
						if !present[vec{154 - q.x, 154 - q.y}] {
							t.Fatal("odd 180 counterpart", mode, n, seed, q)
						}
					}
				}
				if mode == "ffa" && n == 4 {
					for _, k := range countQuadrant {
						if k != 1 {
							t.Fatal("four-player quadrant imbalance", seed, countQuadrant)
						}
					}
				}
			}
		}
	}
	t.Logf("Fixed old 77→154 mirrored shoreline SHA256 %x; 60 veins, 20 clusters, 16 markers, stock=%d; 11 rosters × 9 seeds geometry exact", terrainHash, totalStock)
}

func TestReservoir154AdmissionAndClassic(t *testing.T) {
	for _, mode := range []string{"teams", "ffa"} {
		for n := 1; n <= 9; n++ {
			good := n >= 2 && n <= 8 && (mode == "ffa" || n%2 == 0)
			if got := MapStartProblem(reservoirMap, mode, "elimination", n, n/2, n-n/2) == ""; got != good {
				t.Fatal(mode, n, got)
			}
		}
	}
	if MapStartProblem(reservoirMap, "teams", "control", 6, 4, 2) == "" {
		t.Fatal("unequal teams")
	}
	for _, n := range []int{2, 4, 6, 8} {
		g := fixedGame(reservoirMap, "elimination", n, 42)
		if n > 4 {
			if g != nil {
				t.Fatal("classic admitted new counts", n)
			}
			continue
		}
		if g == nil || g.world.width() != worldSizeFor(n) || len(g.baseSites) != 0 || len(g.world.publicStarts()) != 4 {
			t.Fatal("classic changed", n)
		}
	}
	var opt Option
	for _, m := range StandardRules().Maps {
		if m.ID == reservoirMap {
			opt = m
		}
	}
	if opt.Size != 154 || !reflect.DeepEqual(opt.Formats, reservoirStandardFormats()) {
		t.Fatal("catalogue", opt)
	}
	for _, m := range Encyclopedia("test").Maps {
		if m.ID == reservoirMap {
			if m.Stats["size"] != 154 || m.Stats["pointCount"] != 1 || !reflect.DeepEqual(m.Formats, opt.Formats) {
				t.Fatal("guide", m)
			}
			for _, mech := range m.Mechanics {
				if mech.Title == "Размер от 2 мест" {
					t.Fatal("dynamic guide dimensions")
				}
			}
		}
	}
	if classicMapStartProblem(quarryMap, "ffa", "elimination", 2, 1, 1) == "" {
		t.Fatal("Classic quarry changed")
	}
}

// Proves that the authored salt/home sites don't obstruct the original
// perimeter crossings or the central route. Unlike the old terrain-only
// witness, sample the actual swept circle against the real ore/buildings.
func TestReservoir154BridgeRoutes(t *testing.T) {
	g := reservoirMatch(4, "teams", 42, "forge")
	if g == nil {
		t.Fatal("missing board")
	}
	const r = .47
	n := g.world.width()
	valid := make([]bool, n*n)
	for i := range valid {
		valid[i] = g.clearAt(g.world.center(i), r, 0, false)
	}
	anchor := func(i int) vec {
		return g.world.center(g.world.cell(reservoirBases[i].home.add(reservoirBases[i].inward.scale(2.65))))
	}
	swept := func(a, b vec) bool {
		count := max(1, int(math.Ceil(distance(a, b)/.16)))
		for j := 0; j <= count; j++ {
			q := a.add(b.sub(a).scale(float64(j) / float64(count)))
			if !g.clearAt(q, r, 0, false) {
				return false
			}
		}
		return true
	}
	walk := func(a, b vec, region func(vec) bool) []vec {
		from, to := g.world.cell(a), g.world.cell(b)
		if from < 0 || to < 0 || !valid[from] || !valid[to] {
			t.Fatal("bridge endpoints", a, b)
		}
		prev := make([]int, n*n)
		for i := range prev {
			prev[i] = -1
		}
		prev[from] = from
		todo := []int{from}
		for j := 0; j < len(todo) && prev[to] < 0; j++ {
			c := todo[j]
			x, y := g.world.xy(c)
			for _, d := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
				nx, ny := x+d[0], y+d[1]
				if nx < 1 || ny < 1 || nx >= n-1 || ny >= n-1 {
					continue
				}
				k := g.world.idx(nx, ny)
				if prev[k] >= 0 || !valid[k] || (region != nil && !region(g.world.center(k))) || !swept(g.world.center(c), g.world.center(k)) {
					continue
				}
				prev[k] = c
				todo = append(todo, k)
			}
		}
		if prev[to] < 0 {
			return nil
		}
		var reversed []vec
		for k := to; ; k = prev[k] {
			reversed = append(reversed, g.world.center(k))
			if k == from {
				break
			}
		}
		slices.Reverse(reversed)
		return reversed
	}
	mustWalk := func(a, b vec, region func(vec) bool) []vec {
		p := walk(a, b, region)
		if len(p) == 0 {
			t.Fatal("actual bridge approach unavailable", a, b)
		}
		return p
	}
	cases := []struct {
		name   string
		a, b   int
		region func(vec) bool
	}{
		{"north", 0, 4, func(p vec) bool { return p.y < 154*.21 }},
		{"south", 3, 7, func(p vec) bool { return p.y > 154*.79 }},
	}
	routes := map[string][]vec{}
	for _, c := range cases {
		p := mustWalk(anchor(c.a), anchor(c.b), c.region)
		routes[c.name] = p
		t.Logf("%s unchanged perimeter route %d one-meter steps", c.name, len(p)-1)
	}
	// The former restricted western/eastern bank route was possible by
	// passing through the painted cliff shoulder. The bridge itself is
	// NOT blocked or narrowed by the fix. Require the false rear passage
	// to be gone; force each real new route THROUGH the original bridge
	// using the two existing clear bridge mouths around the legal side.
	for _, c := range []struct {
		name      string
		a, b      int
		x         float64
		old, half func(vec) bool
	}{
		{"west", 0, 3, 26.5, func(p vec) bool { return p.x < 154*.21 }, func(p vec) bool { return p.x < 77 }},
		{"east", 4, 7, 127.5, func(p vec) bool { return p.x > 154*.79 }, func(p vec) bool { return p.x > 77 }},
	} {
		if walk(anchor(c.a), anchor(c.b), c.old) != nil {
			t.Fatal(c.name, "false cliff bank shortcut retained")
		}
		a, b := vec{c.x, 72.5}, vec{c.x, 81.5}
		if !swept(a, b) || !g.world.clearStep(a, b, r) {
			t.Fatal(c.name, "bridge itself blocked", a, b)
		}
		left := mustWalk(anchor(c.a), a, func(p vec) bool { return c.half(p) && p.y < 77 })
		right := mustWalk(b, anchor(c.b), func(p vec) bool { return c.half(p) && p.y > 77 })
		p := append(left, b)
		p = append(p, right[1:]...)
		routes[c.name] = p
		t.Logf("%s old restricted rear route intentionally closed; legitimate bridge approach %d + 9m crossing + %d steps", c.name, len(left)-1, len(right)-1)
	}
	for _, i := range []int{0, 3, 4, 7} {
		mustWalk(anchor(i), vec{77.5, 77.5}, nil)
	}
	// Use normal player move on a real heavy across EVERY bridge, with
	// short, swept-safe waypoints including the actual bridge span.
	for _, name := range []string{"north", "south", "west", "east"} {
		route := routes[name]
		var waypoints []vec
		for i := 0; i < len(route)-1; {
			j := i + 1
			for k := i + 2; k < len(route) && k <= i+15; k++ {
				if distance(route[i], route[k]) <= 15 && swept(route[i], route[k]) {
					j = k
				}
			}
			waypoints = append(waypoints, route[j])
			i = j
		}
		u := g.createAt(1, "heavy", route[0], true)
		before := g.tick
		fixedDrive(t, g, u, "real "+name+" bridge", waypoints...)
		if distance(pos(u), route[len(route)-1]) > .78 {
			t.Fatal("bridge traversal incomplete", name, pos(u))
		}
		t.Logf("%s: ordinary move through bridge via %d actual safe waypoints, ticks=%d", name, len(waypoints), g.tick-before)
		u.HP = 0
		g.removeDead()
	}
}

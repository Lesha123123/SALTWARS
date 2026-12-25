package sim

import (
	"crypto/sha256"
	"fmt"
	"math"
	"reflect"
	"slices"
	"testing"
)

func quarryMatch(n int, mode string, seed int64, allRace string) *Game {
	players := make([]Player, n)
	for i := range players {
		r := allRace
		if r == "" {
			r = []string{"forge", "drift", "prism", BastionFaction}[i%4]
		}
		players[i] = Player{ID: i + 1, Team: i%2 + 1, Faction: r}
	}
	return New(Config{Expanded: true, Map: quarryMap, Mode: mode, Objective: "elimination", Seed: seed, Players: players})
}

type quarryNeutral struct {
	X, Y  float64
	Salt  int
	Group vec
}

func quarryGeometry(g *Game) []quarryNeutral {
	known := map[int]vec{}
	var result []quarryNeutral
	for _, v := range g.solids {
		if v.Kind == "ore" {
			if _, ok := known[v.oreCluster]; !ok {
				known[v.oreCluster] = pos(v)
			}
		}
	}
	for _, v := range g.solids {
		if v.Kind == "ore" {
			result = append(result, quarryNeutral{v.X, v.Y, v.HP, known[v.oreCluster]})
		}
	}
	return result
}

func TestQuarry154StaticLayoutsAndRoster(t *testing.T) {
	baseline := quarryMatch(4, "teams", 42, "")
	if baseline == nil {
		t.Fatal("4 seat pilot inadmissible")
	}
	if baseline.world.width() != 154 || len(baseline.deposits) != 59 || len(baseline.baseSites) != 16 || len(baseline.world.publicStarts()) != 8 {
		t.Fatal("static roster/size mismatch", baseline.world.width(), len(baseline.deposits), len(baseline.baseSites))
	}
	old := newFixedWorld(quarryMap, 77)
	coarse := quarryStandardCoarseWorld()
	if baseline.world.contact == nil {
		t.Fatal("missing authored contact")
	}
	for i, v := range old.terrain {
		j := 2*(i/77)*154 + 2*(i%77)
		for _, child := range []int{j, j + 1, j + 154, j + 155} {
			if coarse.terrain[child] != v {
				t.Fatal("older ramps/contour changed", i, child)
			}
		}
	}
	oldLayout := fixedObjectives(quarryMap, old.middle())
	for i, o := range baseline.stations {
		if pos(o) != oldLayout.objectives[i].scale(2) {
			t.Fatal("changed old objective", i, pos(o))
		}
	}
	want := quarryGeometry(baseline)
	terrainHash := sha256.Sum256(baseline.world.terrain)
	for _, mode := range []string{"teams", "ffa"} {
		for n := 2; n <= 8; n++ {
			if mode == "teams" && n%2 != 0 {
				continue
			}
			for _, seed := range []int64{0, 7, 512} {
				g := quarryMatch(n, mode, seed, "")
				if g == nil || g.world.width() != 154 {
					t.Fatal(mode, n, seed, "failed roster")
				}
				if sha256.Sum256(g.world.terrain) != terrainHash || !reflect.DeepEqual(g.baseSites, baseline.baseSites) || !reflect.DeepEqual(g.deposits, baseline.deposits) || !reflect.DeepEqual(quarryGeometry(g), want) {
					t.Fatal("non-static geometry", mode, n, seed)
				}
				seen := map[vec]bool{}
				for _, p := range g.players {
					if seen[p.home] || !slices.Contains(g.world.publicStarts(), p.home) || pos(g.alive(p.hq)) != p.home {
						t.Fatal("duplicate/relocated home", mode, n, seed, p.ID)
					}
					seen[p.home] = true
					if mode == "teams" && ((p.home.x < 77) != (p.Team == 1) != (seed&1 == 1)) {
						t.Fatal("bank assignment", p.home, p.Team, seed)
					}
					v := g.View(p.ID)
					if !reflect.DeepEqual(v.BaseSites, baseline.baseSites) || !reflect.DeepEqual(v.Deposits, baseline.deposits) {
						t.Fatal("private marker leak", p.ID)
					}
				}
				if mode == "teams" {
					for at := range seen {
						if !seen[vec{154 - at.x, at.y}] {
							t.Fatal("not mirrored", n, seed, at)
						}
					}
				}
			}
		}
	}
	t.Logf("Static terrain SHA256 %x, 59 veins / 16 HQ sites, original exact 77→154 mask, contact profile + three objectives; all counts and seeds identical", terrainHash)
}

func TestQuarry154AuthoredFootprintsAndClusters(t *testing.T) {
	g := quarryMatch(2, "teams", 42, "forge")
	if g == nil {
		t.Fatal("pilot failed")
	}
	var veins []*actor
	groups := map[int][]*actor{}
	for _, v := range g.solids {
		if v.Kind == "ore" {
			if v.rich || v.HP <= 0 || v.oreCluster == 0 || !g.world.terrainFits(pos(v), v.spec.Radius) || !g.world.buildTerrainFits(pos(v), siphonSpec.Radius) || snapToGround(&g.world, pos(v), v.spec.Radius) != pos(v) {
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
	if len(groups) != 19 {
		t.Fatal("cluster count", len(groups))
	}
	for _, relay := range g.stations {
		if !g.world.terrainFits(pos(relay), relay.spec.Radius) {
			t.Fatal("authored relay/contour conflict", pos(relay))
		}
	}

	seenSites := map[vec]bool{}
	const hqR = 1.25
	const heavyR = .47
	for _, b := range quarryBases {
		for _, site := range []struct {
			q          vec
			count, sum int
		}{{b.home, 4, 6900}, {b.expansion, 3, 3240}} {
			q := site.q
			if seenSites[q] || g.world.center(g.world.cell(q)) != q || !g.world.terrainFits(q, hqR+.18) || !g.world.buildTerrainFits(q, hqR+.18) {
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
				near := q.add(b.lateral.scale((hqR + .18 + heavyR + .05) * sgn))
				far := q.add(b.lateral.scale(4.2 * sgn))
				if !g.world.terrainFits(near, heavyR) || !g.world.terrainFits(far, heavyR) || !g.world.clearStep(near, far, heavyR) {
					t.Fatal("actual swept side approach conflict", q, near, far)
				}
				for d := hqR + .18 + heavyR + .05; d <= 4.2; d += .1 {
					p := q.add(b.lateral.scale(d * sgn))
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
		g := quarryMatch(8, "teams", 42, race)
		if g == nil {
			t.Fatal(race)
		}
		for _, p := range g.players {
			h := g.alive(p.hq)
			if h == nil || !g.world.terrainFits(pos(h), h.spec.Radius+.18) || !g.world.buildTerrainFits(pos(h), h.spec.Radius+.18) {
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
	t.Log("16 HQ markers exact grid centres, 19 distinct vein clusters, no ore/rock/relay overlap, two unobstructed heavy-radius approaches, all 8 starts × four races, Iris nearest held, Ostov 2 bodies")
}

func TestQuarry154AdmissionAndClassic(t *testing.T) {
	for _, mode := range []string{"teams", "ffa"} {
		for n := 1; n <= 9; n++ {
			good := n >= 2 && n <= 8 && (mode == "ffa" || n%2 == 0)
			if got := MapStartProblem(quarryMap, mode, "elimination", n, n/2, n-n/2) == ""; got != good {
				t.Fatal(mode, n, got)
			}
		}
	}
	if MapStartProblem(quarryMap, "teams", "control", 6, 4, 2) == "" {
		t.Fatal("unequal teams")
	}
	for _, n := range []int{2, 4} {
		g := fixedGame(quarryMap, "elimination", n, 42)
		if g == nil || g.world.contact != nil || g.world.width() != worldSizeFor(n) || len(g.baseSites) != 0 || len(g.world.publicStarts()) != n {
			t.Fatal("Classic changed", n)
		}
	}
	if fixedGame(quarryMap, "elimination", 6, 42) != nil {
		t.Fatal("Classic admitted new roster")
	}
	if MapStartProblem(damsMap, "ffa", "elimination", 2, 1, 1) != "" || classicMapStartProblem(damsMap, "ffa", "elimination", 2, 1, 1) == "" {
		t.Fatal("Dams Standard or Classic admission regressed")
	}
	var opt Option
	for _, m := range StandardRules().Maps {
		if m.ID == quarryMap {
			opt = m
		}
	}
	if opt.Size != 154 || !reflect.DeepEqual(opt.Formats, quarryStandardFormats()) {
		t.Fatal("server catalogue not updated", opt)
	}
	for _, m := range Encyclopedia("test").Maps {
		if m.ID == quarryMap {
			if m.Stats["size"] != 154 || !reflect.DeepEqual(m.Formats, opt.Formats) {
				t.Fatal("guide discrepancy", m)
			}
			for _, mech := range m.Mechanics {
				if mech.Title == "Размер от 2 мест" {
					t.Fatal("dynamic size in guide")
				}
			}
		}
	}
}

func TestQuarry154GroundRoutes(t *testing.T) {
	g := quarryMatch(4, "teams", 42, "forge")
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
	for i, b := range quarryBases {
		for _, kind := range []string{"worker", "heavy"} {
			a := b.home.add(b.in.scale(2.2))
			z := b.expansion.sub(b.in.scale(2.2))
			u := g.createAt(p.ID, kind, a, true)
			for _, route := range [][2]vec{{a, z}, {z, a}} {
				u.X, u.Y = route[0].x, route[0].y
				// Straight swept corridor is admissible, so its Euclidean length is
				// the actual shortest legal route, not a guessed unobstructed baseline.
				if !g.directFit(u, route[1]) || !g.world.terrainFits(route[0], u.spec.Radius) || !g.world.terrainFits(route[1], u.spec.Radius) || !g.world.clearStep(route[0], route[1], u.spec.Radius) {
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
					if !g.world.clearStep(prev, q, u.spec.Radius) {
						t.Fatal("planner segment crosses actual contour", i, kind, prev, q)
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
	// Real move commands through both unchanged openings, not just a grid
	// reachability claim. Two test actors are inserted only to exercise motion.
	cases := []struct {
		k        string
		from, to vec
	}{{"worker", vec{43.5, 77.5}, vec{64.5, 77.5}}, {"heavy", vec{110.5, 81.5}, vec{89.5, 81.5}}}
	for _, c := range cases {
		u := g.createAt(p.ID, c.k, c.from, true)
		if !g.directFit(u, c.to) {
			t.Fatal("authored ramp not physically open", c.k)
		}
		if err := g.Command(p.ID, Command{Op: "move", IDs: []int{u.ID}, X: c.to.x, Y: c.to.y}); err != nil {
			t.Fatal(err)
		}
		length := 0.
		for range 180 {
			before := pos(u)
			g.Step()
			if !g.world.terrainFits(pos(u), u.spec.Radius) || !g.world.clearStep(before, pos(u), u.spec.Radius) {
				t.Fatal("actual ramp movement crosses contour", c.k, before, pos(u))
			}
			length += distance(before, pos(u))
			if distance(pos(u), c.to) < .15 {
				break
			}
		}
		ratio := length / distance(c.from, c.to)
		worst = max(worst, ratio)
		if distance(pos(u), c.to) > .15 || ratio > 1.25 {
			t.Fatal("actual ramp crossing failed", c.k, pos(u), ratio)
		}
		// Return over the same physical opening (it never dynamically closes).
		if err := g.Command(p.ID, Command{Op: "move", IDs: []int{u.ID}, X: c.from.x, Y: c.from.y}); err != nil {
			t.Fatal(err)
		}
		length = 0.
		for range 180 {
			before := pos(u)
			g.Step()
			if !g.world.terrainFits(pos(u), u.spec.Radius) || !g.world.clearStep(before, pos(u), u.spec.Radius) {
				t.Fatal("actual ramp movement crosses contour", c.k, before, pos(u))
			}
			length += distance(before, pos(u))
			if distance(pos(u), c.from) < .15 {
				break
			}
		}
		ratio = length / distance(c.to, c.from)
		worst = max(worst, ratio)
		if distance(pos(u), c.from) > .15 || ratio > 1.25 {
			t.Fatal("actual ramp return failed", c.k, pos(u), ratio)
		}
		u.HP = 0
		g.removeDead()
	}
	t.Log(fmt.Sprintf("32 home↔expansion actual planner paths (worker/heavy, straight proven legal shortest), two real ramp crossings+returns; maximum ratio %.3f", worst))
}

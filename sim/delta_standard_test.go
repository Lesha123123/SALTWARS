package sim

import (
	"crypto/sha256"
	"math"
	"reflect"
	"slices"
	"testing"
)

func deltaMatch(n int, mode string, seed int64, allRace string) *Game {
	players := make([]Player, n)
	for i := range players {
		race := allRace
		if race == "" {
			race = []string{"forge", "drift", "prism", BastionFaction}[i%4]
		}
		players[i] = Player{ID: i + 1, Team: i%2 + 1, Faction: race}
	}
	return New(Config{Expanded: true, Map: "delta", Mode: mode, Objective: "control", Seed: seed, Players: players})
}

type deltaNeutral struct {
	at     vec
	amount int
	rich   bool
	anchor vec
}

func deltaGeometry(g *Game) []deltaNeutral {
	group := map[int]vec{}
	var result []deltaNeutral
	for _, a := range g.solids {
		if a.Kind != "ore" {
			continue
		}
		if _, ok := group[a.oreCluster]; !ok {
			group[a.oreCluster] = pos(a)
		}
		result = append(result, deltaNeutral{pos(a), a.HP, a.rich, group[a.oreCluster]})
	}
	return result
}
func TestDelta178StaticLayoutsAndRoster(t *testing.T) {
	base := deltaMatch(4, "teams", 42, "")
	if base == nil || base.world.width() != 178 || len(base.baseSites) != 16 || len(base.deposits) != 56 || len(base.world.publicStarts()) != 8 {
		t.Fatal("fixed size/site mismatch")
	}
	coarse := deltaStandardWorld().terrain // untouched historical cells; live contour tested independently
	old := newWorld("delta", 89, 0)
	for i, tile := range old.terrain {
		j := (i/89)*2*178 + 2*(i%89)
		for _, at := range []int{j, j + 1, j + 178, j + 179} {
			if coarse[at] != tile {
				t.Fatal("old rock mask changed", i, at)
			}
		}
	}
	for i, h := range old.starts {
		if distance(base.world.starts[i], h.scale(2)) > math.Sqrt(.5)+1e-8 {
			t.Fatal("excessive home displacement")
		}
	}
	layout := mapOf("delta", 89, 0)
	if len(base.stations) != 3 || base.equalRelayPoints != 0 || base.View(1).Goal != relayGoal {
		t.Fatal("old central+flank control identity changed")
	}
	for i, o := range base.stations {
		if pos(o) != layout.objectives[i].scale(2) {
			t.Fatal("old objective drift")
		}
	}
	// Classic Delta always kept neutral station actors in elimination. Keep
	// that public geometry but the authoritative mode continues to score zero.
	cfg := liveBoard("delta", 4)
	cfg.Objective = "elimination"
	elim := New(cfg)
	if elim == nil || len(elim.stations) != 3 || elim.end != 0 || elim.View(1).Goal != 0 || !reflect.DeepEqual(elim.baseSites, base.baseSites) || !reflect.DeepEqual(deltaGeometry(elim), deltaGeometry(base)) {
		t.Fatal("elimination geometry/timer mismatch")
	}
	for _, p := range elim.players {
		if p.score != 0 {
			t.Fatal("elimination starts with score")
		}
	}
	want := deltaGeometry(base)
	hash := sha256.Sum256(base.world.terrain)
	for _, mode := range []string{"teams", "ffa"} {
		for n := 2; n <= 8; n++ {
			if mode == "teams" && n%2 != 0 {
				continue
			}
			for _, seed := range []int64{0, 1, 2, 3, 4, 5, 6, 7, 512} {
				g := deltaMatch(n, mode, seed, "")
				if g == nil || g.world.width() != 178 || sha256.Sum256(g.world.terrain) != hash || !reflect.DeepEqual(g.baseSites, base.baseSites) || !reflect.DeepEqual(g.deposits, base.deposits) || !reflect.DeepEqual(deltaGeometry(g), want) {
					t.Fatal("non-static geometry", mode, n, seed)
				}
				for i, o := range g.stations {
					if pos(o) != pos(base.stations[i]) {
						t.Fatal("seed changed objectives")
					}
				}
				seen := map[int]int{}
				for _, p := range g.players {
					slot := slices.Index(g.world.publicStarts(), p.home)
					if _, ok := seen[slot]; ok || slot < 0 || pos(g.alive(p.hq)) != p.home {
						t.Fatal("duplicate/relocated home", mode, n, seed)
					}
					seen[slot] = p.Team
					v := g.View(p.ID)
					if !reflect.DeepEqual(v.BaseSites, base.baseSites) || !reflect.DeepEqual(v.Deposits, base.deposits) {
						t.Fatal("seat marker leak")
					}
				}
				if mode == "teams" {
					for slot, team := range seen {
						if mate := seen[(slot+4)%8]; mate != 3-team {
							t.Fatal("opposite slot not opposite team", seed, n, slot, team, mate)
						}
					}
				} else {
					var order []int
					for slot := range seen {
						order = append(order, slot)
					}
					slices.Sort(order)
					lo, hi := 8, 0
					for i, slot := range order {
						gap := (order[(i+1)%len(order)] - slot + 8) % 8
						lo = min(lo, gap)
						hi = max(hi, gap)
						if n%2 == 0 {
							if _, paired := seen[(slot+4)%8]; !paired {
								t.Fatal("even roster not opposite paired")
							}
						}
					}
					if hi-lo > 1 {
						t.Fatal("FFA distribution", n, order, lo, hi)
					}
				}
			}
		}
	}
	t.Logf("Static Delta terrain SHA256 %x, all 31,684 old rock cells exact, 56 veins and 16 markers; all eligible rosters/seeds identical", hash)
}
func TestDelta178AuthoredSitesAndRichClusters(t *testing.T) {
	g := deltaMatch(2, "teams", 42, "forge")
	if g == nil {
		t.Fatal("pilot failed")
	}
	var veins []*actor
	groups := map[int][]*actor{}
	totals := 0
	rich := 0
	for _, v := range g.solids {
		if v.Kind != "ore" {
			continue
		}
		totals += v.HP
		if v.rich {
			rich++
		}
		if v.HP <= 0 || v.oreCluster == 0 || !g.world.terrainFits(pos(v), v.spec.Radius) || snapToGround(&g.world, pos(v), v.spec.Radius) != pos(v) {
			t.Fatal("invalid authored vein", pos(v), v.HP, v.oreCluster)
		}
		for _, p := range veins {
			if distance(pos(v), pos(p)) <= v.spec.Radius+p.spec.Radius {
				t.Fatal("ore overlap", pos(v), pos(p))
			}
		}
		for _, s := range g.stations {
			if distance(pos(v), pos(s)) <= v.spec.Radius+s.spec.Radius {
				t.Fatal("ore/relay overlap", pos(v), pos(s))
			}
		}
		veins = append(veins, v)
		groups[v.oreCluster] = append(groups[v.oreCluster], v)
	}
	if len(groups) != 24 || len(veins) != 56 || totals != 97320 || rich != 8 {
		t.Fatal("wrong finite stock", len(groups), len(veins), totals, rich)
	}
	// Old rich core actor coordinates and rich amounts survive exactly.
	cfg := liveBoard("delta", 8)
	cfg.Expanded = false
	cfg.Seed = 0
	legacy := New(cfg)
	var oldRich, newRich []vec
	for _, v := range legacy.solids {
		if v.Kind == "ore" && v.rich {
			oldRich = append(oldRich, pos(v).scale(2))
			if v.HP != 485 {
				t.Fatal("old core stock")
			}
		}
	}
	for _, v := range veins {
		if v.rich {
			newRich = append(newRich, pos(v))
			if v.HP != 1455 || len(groups[v.oreCluster]) != 1 {
				t.Fatal("rich core drift")
			}
		}
	}
	if !reflect.DeepEqual(oldRich, newRich) {
		t.Fatal("old rich positions changed", oldRich, newRich)
	}
	seen := map[vec]bool{}
	const hqR = 1.25
	const heavyR = .47
	for _, b := range deltaBases {
		inward := b.expansion.sub(b.home).unit()
		side := vec{-inward.y, inward.x}
		for _, site := range []struct {
			q          vec
			count, sum int
		}{{b.home, 3, 5670}, {b.expansion, 3, 5040}} {
			q := site.q
			if seen[q] || g.world.center(g.world.cell(q)) != q || !g.world.terrainFits(q, hqR+.18) {
				t.Fatal("bad HQ site", q)
			}
			seen[q] = true
			var nearest *actor
			for _, v := range veins {
				if distance(q, pos(v)) < hqR+.18+v.spec.Radius {
					t.Fatal("ore overlaps HQ footprint", q, pos(v))
				}
				if nearest == nil || distance(q, pos(v)) < distance(q, pos(nearest)) {
					nearest = v
				}
			}
			for _, r := range g.stations {
				if distance(q, pos(r)) < hqR+.18+r.spec.Radius+.85 {
					t.Fatal("HQ blocks objective", q, pos(r))
				}
			}
			group := groups[nearest.oreCluster]
			sum := 0
			for _, v := range group {
				sum += v.HP
				if v.rich || distance(q, pos(v)) > 6 || distance(q, pos(v)) > siphonSourceRadius {
					t.Fatal("wrong local cluster", q, pos(v))
				}
			}
			if len(group) != site.count || sum != site.sum {
				t.Fatal("site cluster budget", q, len(group), sum)
			}
			// Two open lateral approaches; same no-ore/rock checks for heavier unit.
			for _, sgn := range []float64{-1, 1} {
				for d := hqR + .18 + heavyR + .05; d <= 4.2; d += .1 {
					at := q.add(side.scale(d * sgn))
					if !g.world.terrainFits(at, heavyR) {
						t.Fatal("blocked lateral approach", q, at)
					}
					for _, v := range veins {
						if distance(at, pos(v)) < heavyR+v.spec.Radius {
							t.Fatal("lateral ore blockage", q, at, pos(v))
						}
					}
				}
			}
		}
	}
	for _, race := range []string{"forge", "drift", "prism", BastionFaction} {
		g := deltaMatch(8, "teams", 42, race)
		for _, p := range g.players {
			h := g.alive(p.hq)
			if h == nil || !g.world.terrainFits(pos(h), h.spec.Radius+.18) {
				t.Fatal("unfit start", race, p.ID)
			}
			n := 0
			for _, u := range g.actors {
				if u.Owner == p.ID && u.Kind == "worker" {
					n++
					if !g.clearAt(pos(u), u.spec.Radius, u.ID, true) {
						t.Fatal("worker start collision", race, p.ID, pos(u))
					}
				}
			}
			if n != 3 {
				t.Fatal("wrong starts")
			}
			if race == "prism" {
				ss := irisStructures(g, p.ID, siphonKind)
				if len(ss) != 1 || ss[0].Build != 1 || p.ore != 180 {
					t.Fatal("Iris start", p.ID)
				}
				v := g.alive(ss[0].siphonOre)
				if v == nil || v.oreCluster != g.localCluster(h) || distance(pos(v), pos(h)) > 6 {
					t.Fatal("wrong home Siphon")
				}
				for _, u := range g.iris.veins {
					if g.legalSiphon(p, h, u, v.oreCluster) && distance(pos(u), pos(h))+1e-8 < distance(pos(v), pos(h)) {
						t.Fatal("wrong nearest free source")
					}
				}
			}
			if race == BastionFaction && g.freeBroodCount(h) != 2 {
				t.Fatal("two starting larva missing")
			}
		}
	}
	t.Log("16 clear HQ grid centres, 24 independent clusters, 56 legal finite veins (8 rich old exact), no overlaps, 32 open approach corridors, all starts×4 races")
}
func TestDelta178AdmissionCatalogueAndClassic(t *testing.T) {
	for _, mode := range []string{"teams", "ffa"} {
		for n := 1; n <= 9; n++ {
			expected := n >= 2 && n <= 8 && (mode == "ffa" || n%2 == 0)
			if got := MapStartProblem("delta", mode, "elimination", n, n/2, n-n/2) == ""; got != expected {
				t.Fatal("map admission", mode, n)
			}
		}
	}
	if MapStartProblem("delta", "teams", "control", 6, 4, 2) == "" {
		t.Fatal("unequal teams accepted")
	}
	for _, n := range []int{2, 4, 8} {
		cfg := liveBoard("delta", n)
		cfg.Expanded = false
		old := New(cfg)
		if old == nil || old.world.width() != worldSizeFor(n) || len(old.baseSites) != 0 || len(old.world.publicStarts()) != 8 {
			t.Fatal("Classic changed", n)
		}
	}
	var rule Option
	for _, m := range StandardRules().Maps {
		if m.ID == "delta" {
			rule = m
		}
	}
	if rule.Size != 178 || !reflect.DeepEqual(rule.Formats, deltaStandardFormats()) {
		t.Fatal("rule metadata mismatch", rule)
	}
	for _, m := range Encyclopedia("test").Maps {
		if m.ID == "delta" {
			if m.Stats["size"] != 178 || !reflect.DeepEqual(m.Formats, rule.Formats) {
				t.Fatal("guide metadata mismatch", m)
			}
			for _, mech := range m.Mechanics {
				if mech.Title == "Размер от 2 мест" {
					t.Fatal("dynamic size in guide")
				}
			}
		}
	}
	for _, m := range StandardRules().Maps {
		if m.ID == damsMap && (m.Size != damsStandardSize || !reflect.DeepEqual(m.Formats, damsStandardFormats())) {
			t.Fatal("Dams descriptor changed")
		}
	}
	if classicMapStartProblem(quarryMap, "ffa", "control", 2, 1, 1) == "" {
		t.Fatal("Quarry scope widened")
	}
}
func TestDelta178GroundRoutes(t *testing.T) {
	g := deltaMatch(4, "teams", 42, "forge")
	p := g.byPlayer[1]
	copy(p.memory, g.world.terrain)
	for i := range g.teamSight[p.Team] {
		g.teamSight[p.Team][i] = 2
	}
	worst := 0.
	for i, b := range deltaBases {
		inward := b.expansion.sub(b.home).unit()
		a := b.home.add(inward.scale(2.65))
		z := b.expansion.sub(inward.scale(2.65))
		for _, kind := range []string{"worker", "heavy"} {
			u := g.createAt(p.ID, kind, a, true)
			for _, route := range [][2]vec{{a, z}, {z, a}} {
				u.X, u.Y = route[0].x, route[0].y
				if !g.directFit(u, route[1]) {
					t.Fatal("authored corridor physically blocked", i, kind, route)
				}
				// The existing bounded planner returns real tile-center paths without
				// any new special-case route rules.
				trail := g.path(u, route[1])
				if len(trail) == 0 || distance(trail[len(trail)-1], route[1]) > .13 {
					t.Fatal("expansion route incomplete", i, kind, trail)
				}
				total := 0.
				prev := route[0]
				for _, q := range trail {
					d := distance(prev, q)
					total += d
					n := max(1, int(math.Ceil(d/.18)))
					for j := 0; j <= n; j++ {
						at := prev.add(q.sub(prev).scale(float64(j) / float64(n)))
						if !g.clearAt(at, u.spec.Radius, u.ID, false) {
							t.Fatal("route intersects actual geometry", i, kind, at)
						}
					}
					prev = q
				}
				ratio := total / distance(route[0], route[1])
				worst = max(worst, ratio)
				if ratio > 1.25 {
					t.Fatal("expansion path limit", i, kind, ratio)
				}
			}
			u.HP = 0
			g.removeDead()
		}
	}
	t.Logf("32 home→expansion+return actual worker/heavy planner paths; exact swept open direct corridors; max ratio %.3f", worst)
}

func TestDelta178RealOuterToInnerRoutes(t *testing.T) {
	g := deltaMatch(4, "teams", 42, "forge")
	p := g.byPlayer[1]
	m := g.world.middle()
	// Current map terrain/public neutral sites are real; actor placement is
	// staged to isolate the old terrain and new resource layout from income.
	// Each expansion has two accessible bypass approaches around its group
	// toward the center, not just legal HQ footprint on a static bitmap.
	for i, b := range deltaBases {
		inward := b.expansion.sub(b.home).unit()
		side := vec{-inward.y, inward.x}
		u := g.createAt(p.ID, "heavy", b.expansion.add(side.scale(4.5)), true)
		for _, sign := range []float64{-1, 1} {
			a := b.expansion.add(side.scale(4.5 * sign))
			v := b.expansion.add(inward.scale(8)).add(side.scale(4.5 * sign))
			core := m.sub(inward.scale(29))
			u.X, u.Y = a.x, a.y
			if !g.clearAt(a, u.spec.Radius, u.ID, false) || !g.directFit(u, v) {
				t.Fatal("outer route blocked before expansion ore", i, sign, a, v)
			}
			u.X, u.Y = v.x, v.y
			if !g.directFit(u, core) {
				t.Fatal("old ridge blocks interior approach", i, sign, v, core)
			}
		}
		u.HP = 0
		g.removeDead()
	}
	// Actual movement over one cardinal and diagonal inward bypass. These
	// are waypoint commands only; no new path budget or terrain tuning.
	for _, k := range []struct {
		slot int
		kind string
	}{{0, "worker"}, {1, "heavy"}} {
		b := deltaBases[k.slot]
		in := b.expansion.sub(b.home).unit()
		side := vec{-in.y, in.x}
		start := b.expansion.add(side.scale(4.5))
		way := start.add(in.scale(8))
		core := m.sub(in.scale(29))
		u := g.createAt(p.ID, k.kind, start, true)
		fixedDrive(t, g, u, "real old Delta access around expansion ore", way, core)
		fixedDrive(t, g, u, "return along same actual route", way, start)
		u.HP = 0
		g.removeDead()
	}
	t.Log("16 clear side bypasses from expansion around ore toward old contested center, actual worker+heavy cardinal/diagonal there and back")
}

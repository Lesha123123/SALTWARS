package sim

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"
)

func botExpansionOwn(g *Game, p *playerState) map[string][]*actor {
	u := map[string][]*actor{}
	for _, a := range g.actors {
		if a.Owner == p.ID && a.HP > 0 && a.assemblyYard == 0 {
			u[a.Kind] = append(u[a.Kind], a)
		}
	}
	return u
}

func botExpansionMatch(race string, expanded bool) *Game {
	return New(Config{Seed: 17, Map: "dams", Mode: "teams", Objective: "elimination", Expanded: expanded,
		Players: []Player{{ID: 1, Team: 1, Faction: race}, {ID: 2, Team: 2, Faction: "forge"}}})
}

func botExpansionUntil(t *testing.T, g *Game, maxTicks int, label string, done func() bool) {
	t.Helper()
	for i := 0; i < maxTicks && !done(); i++ {
		g.Step()
	}
	if !done() {
		for _, b := range g.buildPlans {
			t.Logf("plan %+v", b)
		}
		for _, w := range botExpansionOwn(g, g.byPlayer[1])["worker"] {
			t.Logf("worker%d pos%v ord%+v cargo%d", w.ID, pos(w), w.ord, w.cargo)
		}
		for _, a := range botExpansionOwn(g, g.byPlayer[1])["yard"] {
			t.Logf("yard%d build%v pos%v", a.ID, a.Build, pos(a))
		}
		t.Fatalf("%s: did not reach condition at tick%d ore%d mined%d spent%d", label, g.tick, g.byPlayer[1].ore, g.byPlayer[1].mined, g.byPlayer[1].spent)
	}
}

func TestBotMiningPaidHQExpansion(t *testing.T) {
	for _, race := range []string{"forge", "drift", BastionFaction} {
		t.Run(race, func(t *testing.T) {
			g := botExpansionMatch(race, true)
			p := g.byPlayer[1]
			// Real starting stocks and workers. A scripted opening establishes
			// the yard and two fighting units; it is not a full autonomous match.
			// All subsequent funds are normal mining receipts, not an injection.
			oldHQ := g.alive(p.hq)
			if race == "drift" {
				// Avoid the starting workers' mining corridor for the kit.
				at := g.world.center(g.world.cell(p.home.add(p.home.sub(g.world.middle()).unit().scale(4.5))))
				fieldCmd(t, g, p.ID, Command{Op: "build", Kind: "yard", IDs: []int{firstActor(g, p.ID, "worker").ID}, X: at.x, Y: at.y})
			} else {
				g.botPlace(p, botExpansionOwn(g, p)["worker"], "yard", p.home, g.world.middle().sub(p.home).unit())
			}
			botExpansionUntil(t, g, 650, "paid yard", func() bool { return g.readyGateSite(p, "yard") })
			yard := firstActor(g, p.ID, "yard")
			producer := yard.ID
			kind := "scout"
			count := 2
			if g.broodRace(p) {
				producer = oldHQ.ID
			}
			for range count {
				botExpansionUntil(t, g, 500, "earned scouts", func() bool { return p.ore >= g.spec(p, kind).Cost })
				fieldCmd(t, g, p.ID, Command{Op: "train", IDs: []int{producer}, Kind: kind})
			}
			botExpansionUntil(t, g, 600, "actual combat troops", func() bool { return len(botExpansionOwn(g, p)["scout"]) >= 2 })
			// Move a paid scout using only static public deposit coordinates.
			// No world mutation, extra visibility, teleport or free scouting.
			var target vec
			near := 1e9
			for _, v := range g.deposits {
				q := vec{v.X, v.Y}
				if d := distance(q, p.home); d > 11 && d < near {
					target, near = q, d
				}
			}
			if near == 1e9 {
				t.Fatal("no public remote salt")
			}
			scout := firstActor(g, p.ID, "scout")
			q := target.add(p.home.sub(target).unit().scale(5))
			fieldCmd(t, g, p.ID, Command{Op: "move", IDs: []int{scout.ID}, X: q.x, Y: q.y})
			botExpansionUntil(t, g, 800, "observed remote and earned HQ", func() bool {
				if g.tick <= 750 || p.ore < g.spec(p, "hq").Cost {
					return false
				}
				for _, v := range g.botVisibleMiningOre(p) {
					if botOreHQ([]*actor{oldHQ}, pos(v)) == nil && v.HP >= 180 {
						if _, ok := g.botFindHQSite(p, botExpansionOwn(g, p)["worker"], []*actor{oldHQ}, v); ok {
							return true
						}
					}
				}
				return false
			})
			b0, s0, m0, r0 := p.ore, p.spent, p.mined, p.refunded
			if b0 != 180+m0-s0+r0 {
				t.Fatal("unearned starting bank", b0, m0, s0, r0)
			}
			p.Bot, p.bot.training, p.bot.strategy = true, false, "expand"
			cost := g.spec(p, "hq").Cost
			g.botStep(p)
			var plan *buildPlan
			for _, b := range g.buildPlans {
				if b.owner == p.ID && b.kind == "hq" && !b.failed && b.foundation == 0 {
					plan = b
				}
			}
			if plan == nil || plan.cost != cost || p.ore != b0-cost || p.spent != s0+cost {
				t.Fatal("not a single actual paid bot HQ plan", plan, p.ore, p.spent, b0, s0, cost)
			}
			if markers := g.botExpansionMarkers(); len(markers) > 0 {
				found := false
				for _, m := range markers {
					found = found || plan.site == (vec{m.X, m.Y})
				}
				if !found {
					t.Fatal("ignored authored pads", plan.site)
				}
			}
			if _, reserve := g.botMiningExpansion(p, botExpansionOwn(g, p), false, 5); reserve || p.spent != s0+cost {
				t.Fatal("duplicate plan or repeat debit")
			}
			// After the actual bot-issued command, stop unrelated shopping and
			// marching. Let the server execute ordinary physical arrival and
			// completion, no mocked build progress.
			p.Bot = false
			picked := false
			var foundation *actor
			botExpansionUntil(t, g, 900, "paid HQ foundation and completion", func() bool {
				if plan.kit.loaded && plan.kit.source == oldHQ.ID {
					picked = true
				}
				if plan.foundation != 0 {
					foundation = g.alive(plan.foundation)
				}
				return foundation != nil && foundation.Build >= 1
			})
			if foundation.paidBuildCost != cost || p.spent != s0+cost || p.refunded != r0 || p.ore != b0+(p.mined-m0)-cost {
				t.Fatal("duplicate or unearned HQ payment", p.spent, p.refunded, p.ore, foundation.paidBuildCost)
			}
			if race == "drift" && !picked {
				t.Fatal("Brain built without physical paid kit")
			}
			workers := botExpansionOwn(g, p)["worker"]
			if g.broodRace(p) && len(workers) != 1 || !g.broodRace(p) && len(workers) != 3 {
				// Ostov spent one worker on each of the two paid buildings.
				t.Fatal("incorrect physical worker sacrifice", len(workers))
			}
			var newVein *actor
			for _, v := range g.botVisibleMiningOre(p) {
				if botOreHQ([]*actor{oldHQ, foundation}, pos(v)) == foundation {
					newVein = v
					break
				}
			}
			if newVein == nil {
				t.Fatal("no productive ready expansion", pos(foundation))
			}
			// A separate staffing fixture below verifies the explicit crew
			// allocation. Here ensure the server's real drop-off is this HQ.
			probe := &actor{Entity: Entity{Owner: p.ID, X: newVein.X, Y: newVein.Y}}
			if g.nearestDrop(probe) != foundation {
				t.Fatal("paid HQ not true new drop-off")
			}
			t.Logf("scripted real paid opening %s: bank%d (180+%d mined-%d spent+%d refund), actual bot HQ cost%d, site%.1f,%.1f id%d, tick%d ready, physical kit=%v, workers%d, final ledger=%d", race, b0, m0, s0, r0, cost, foundation.X, foundation.Y, foundation.ID, g.tick, picked, len(workers), p.ore)
		})
	}
}

// Deliberately staged visibility/stock/ready actors for small orthogonal
// policy assertions. The paid expansion test above provides real economics.
func TestBotMiningReserveVisibilityAndStaff(t *testing.T) {
	g := botExpansionMatch("forge", true)
	p := g.byPlayer[1]
	p.Bot, p.bot.strategy, p.bot.training = true, "expand", false
	g.tick = 800
	h := g.alive(p.hq)
	g.createAt(p.ID, "yard", p.home.add(p.home.sub(g.world.middle()).unit().scale(4)), true)
	var remote *actor
	for _, v := range g.solids {
		if v.Kind != "ore" || distance(pos(v), p.home) <= 11 {
			continue
		}
		if remote == nil || distance(pos(v), p.home) < distance(pos(remote), p.home) {
			remote = v
		}
	}
	if remote == nil {
		t.Fatal("no remote fixture")
	}
	observer := g.createAt(p.ID, "scout", p.home, true)
	g.createAt(p.ID, "scout", p.home.add(vec{0, 3}), true)
	p.ore = g.spec(p, "hq").Cost - 10
	stage3Refresh(g)
	if g.canSee(p, remote) {
		t.Fatal("fixture target not hidden")
	}
	if _, hold := g.botMiningExpansion(p, botExpansionOwn(g, p), false, 5); hold || p.bot.expansion.vein != 0 || p.spent != 0 {
		t.Fatal("reserved hidden ore")
	}
	at := pos(remote).add(p.home.sub(pos(remote)).unit().scale(5))
	observer.X, observer.Y = at.x, at.y
	stage3Refresh(g)
	if _, hold := g.botMiningExpansion(p, botExpansionOwn(g, p), false, 5); !hold || p.bot.expansion.vein == 0 || p.spent != 0 {
		t.Fatal("did not reserve actual bank", p.bot.expansion)
	}
	intent := p.bot.expansion
	g.tick += 12
	if _, hold := g.botMiningExpansion(p, botExpansionOwn(g, p), false, 5); !hold || p.bot.expansion.site != intent.site || p.spent != 0 {
		t.Fatal("lost persistent reservation", p.bot.expansion)
	}
	// Verify the same no-debit decision when last sight is lost, even if a
	// previously unseen blocker appears. No fake knowledge of occupancy.
	observer.X, observer.Y = p.home.x, p.home.y
	stage3Refresh(g)
	// A fixture blocker is placed at the formerly observed candidate.
	block := g.createAt(2, "tower", intent.site, true)
	stage3Refresh(g)
	if g.canSee(p, block) {
		t.Fatal("fixture blocker visible")
	}
	p.ore = g.spec(p, "hq").Cost
	g.tick += 12
	if _, hold := g.botMiningExpansion(p, botExpansionOwn(g, p), false, 5); !hold || p.spent != 0 || p.bot.expansion.site != intent.site {
		t.Fatal("acted on a hidden obstacle or site", p.bot.expansion, p.spent)
	}
	observer.X, observer.Y = at.x, at.y
	stage3Refresh(g)
	if !g.canSee(p, block) || g.botHQSite(p, intent.site, botExpansionOwn(g, p)["worker"]) {
		t.Fatal("visible occupied pad accepted")
	}
	if len(g.botExpansionMarkers()) > 0 {
		if _, ok := g.botFindHQSite(p, botExpansionOwn(g, p)["worker"], []*actor{h}, g.alive(intent.vein)); ok {
			t.Fatal("fallback beside an occupied authored pad")
		}
	}
	p.bot.expansion = botHQIntent{}
	block.HP = 0
	g.removeDead()
	stage3Refresh(g)
	v := g.alive(intent.vein)
	if v == nil || !g.canSee(p, v) {
		t.Fatal("no visible ore after blocker removed")
	}
	// A warehouse close to the observed salt is neither a drop-off nor
	// permission to send the dedicated expansion crew. After the HQ is
	// complete, the same three available people can be reassigned.
	depotAt := intent.site.add(vec{0, 4})
	depot := g.createAt(p.ID, "depot", depotAt, true)
	foundation := g.createAt(p.ID, "hq", intent.site, false)
	workers := botExpansionOwn(g, p)["worker"]
	for len(workers) < 5 {
		workers = append(workers, g.createAt(p.ID, "worker", p.home.add(vec{0, float64(len(workers))}), true))
	}
	for _, w := range workers {
		w.ord = order{}
		w.cargo = 0
	}
	stage3Refresh(g)
	ready := botReadyHQs([]*actor{h, foundation})
	veins := g.botVisibleMiningOre(p)
	if g.botStaffHQ(p, workers, ready, veins) {
		t.Fatal("allocated expansion crew to warehouse/unfinished HQ")
	}
	probe := &actor{Entity: Entity{Owner: p.ID, X: v.X, Y: v.Y}}
	if g.nearestDrop(probe) != h {
		t.Fatal("warehouse/unfinished HQ accepted for deposit")
	}
	foundation.Build = 1
	ready = botReadyHQs([]*actor{h, foundation})
	if !g.botStaffHQ(p, workers, ready, veins) {
		t.Fatal("did not staff ready HQ")
	}
	n := 0
	for _, w := range workers {
		if w.ord.kind == "mine" {
			q := g.alive(w.ord.target)
			if q == nil || botOreHQ(ready, pos(q)) != foundation {
				t.Fatal("wrong mining target")
			}
			n++
		}
	}
	if n != 3 || g.nearestDrop(probe) != foundation || g.nearestDrop(probe) == depot {
		t.Fatal("wrong crew/drop", n, g.nearestDrop(probe))
	}
	t.Logf("reserve retained without debit; hidden obstacle did not commit; same site rejected after observation; ready HQ crews %d (warehouse/unfinished0)", n)
}

// Byte-exact baseline witness from stable996d15f (same staged Classic decision).
func TestBotHQExpansionClassicWitness(t *testing.T) {
	g := New(Config{Seed: 17, Map: "dams", Mode: "teams", Objective: "elimination", Players: []Player{{ID: 1, Team: 1, Faction: "forge"}, {ID: 2, Team: 2, Faction: "forge"}}})
	p := g.byPlayer[1]
	p.Bot = true
	p.bot.training = false
	p.bot.strategy = "expand"
	g.tick = 800
	g.createAt(p.ID, "yard", p.home.add(vec{0, 4}), true)
	g.createAt(p.ID, "depot", p.home.add(vec{0, -4}), true)
	g.createAt(p.ID, "guard", p.home.add(vec{-4, 2}), true)
	g.createAt(p.ID, "guard", p.home.add(vec{-4, -2}), true)
	var v *actor
	for _, a := range g.solids {
		if a.Kind == "ore" && distance(pos(a), p.home) > 10 && (v == nil || distance(pos(a), p.home) < distance(pos(v), p.home)) {
			v = a
		}
	}
	at := pos(v).add(p.home.sub(pos(v)).unit().scale(3))
	g.createAt(p.ID, "scout", at, true)
	stage3Refresh(g)
	p.ore = 500
	g.botStep(p)
	raw, e := json.Marshal(g.View(1))
	if e != nil {
		t.Fatal(e)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(raw))
	if digest != "1ba62cf47568c47829fb4060231213dbd5f7d11a162faa1248ec99c0ef24e7dc" || p.spent != 183 || p.ore != 317 {
		t.Fatal("Classic changed", digest, p.spent, p.ore)
	}
	t.Logf("Classic same staged expansion decision View SHA256=%s spent=%d ore=%d", digest, p.spent, p.ore)
}

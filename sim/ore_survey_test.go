package sim

import (
	"slices"
	"testing"
)

func surveyDryFixture(t *testing.T, mode string) (*Game, *playerState) {
	t.Helper()
	players := []Player{{ID: 1, Name: "A", Faction: "forge", Team: 1, Bot: true}, {ID: 2, Name: "B", Faction: "forge", Team: 2}}
	if mode == "teams" {
		players = append(players, Player{ID: 3, Name: "C", Faction: "forge", Team: 1})
	}
	// Two humans ensure this models the ordinary policy, not training.
	if mode != "teams" {
		players = append(players, Player{ID: 3, Name: "C", Faction: "forge", Team: 3})
	}
	g := New(Config{Map: "delta", Mode: mode, Seed: 14, Players: players})
	p := g.byPlayer[1]
	for _, e := range g.actors {
		if e.Owner == 1 && e.spec.Speed > 0 {
			if e.Kind == "worker" {
				setOrder(e, "", vec{}, 0)
			} else {
				e.HP = 0
			}
		}
		if e.Kind == "ore" {
			e.HP = 0 // deliberately dry fixture, not part of the bot policy
		}
	}
	g.removeDead()
	g.reveal()
	g.tick, p.ore = 240*Hz, 21
	p.bot.strategy = "balance"
	return g, p
}
func surveyMoving(g *Game, id int) []*actor {
	var active []*actor
	for _, w := range g.actors {
		if w.Owner == id && w.Kind == "worker" && w.HP > 0 && w.ord.kind == "move" {
			active = append(active, w)
		}
	}
	return active
}

func TestDryBotSendsOneFreeWorker(t *testing.T) {
	g, p := surveyDryFixture(t, "ffa")
	// One worker is already building. The survey must leave its paid
	// project and command intact instead of repurposing the whole crew.
	y := g.createAt(1, "depot", p.home.add(vec{3.5, .0}), false)
	var builder *actor
	for _, w := range g.actors {
		if w.Owner == 1 && w.Kind == "worker" {
			builder = w
			break
		}
	}
	setOrder(builder, "build", pos(y), y.ID)
	g.reveal()
	ore, spent, reserve := p.ore, p.spent, p.reserveGrant
	g.botStep(p)
	active := surveyMoving(g, 1)
	if len(active) != 1 || active[0] == builder || builder.ord.kind != "build" || builder.ord.target != y.ID {
		t.Fatal("dry policy must send exactly one idle worker and leave the builder alone")
	}
	if p.ore != ore || p.spent != spent || p.reserveGrant != reserve {
		t.Fatal("a survey changed the economic ledger")
	}
	// A failed or finished navigation attempt must not start another
	// worker walking during the cooldown. Use the ordinary stop order.
	if err := g.Command(1, Command{Op: "stop", IDs: []int{active[0].ID}}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 6; i++ {
		g.tick += 12
		g.botStep(p)
	}
	if len(surveyMoving(g, 1)) != 0 {
		t.Fatal("scout spam during the retry interval")
	}
}

func TestOreSurveyDoesNotReadHiddenOreOrEnemies(t *testing.T) {
	a, pa := surveyDryFixture(t, "ffa")
	b, pb := surveyDryFixture(t, "ffa")
	q := pa.home.add(vec{12.5, -9.0})
	h := b.createAt(2, "heavy", q, true)
	o := b.createAt(0, "ore", q.add(vec{-1.5, 0}), true)
	if b.canSee(pb, h) || b.canSee(pb, o) {
		t.Fatal("probe fixture is not outside the actor's view")
	}
	if !slices.Equal(a.View(1).Scores, b.View(1).Scores) || a.View(1).Fog != b.View(1).Fog {
		t.Fatal("visible evidence changed in hidden-only perturbation")
	}
	a.botStep(pa)
	b.botStep(pb)
	aa, bb := surveyMoving(a, 1), surveyMoving(b, 1)
	if len(aa) != 1 || len(bb) != 1 || aa[0].ID != bb[0].ID || aa[0].ord.goal != bb[0].ord.goal {
		t.Fatal("hidden ore or troops changed exploration choices")
	}
}

func TestOreSurveyKeepsVisibleNormalMining(t *testing.T) {
	g, p := surveyDryFixture(t, "ffa")
	vein := g.createAt(0, "ore", p.home.add(vec{5, 0}), true)
	g.reveal()
	if !g.canSee(p, vein) {
		t.Fatal("fixture has no visible vein")
	}
	g.botStep(p)
	if len(surveyMoving(g, 1)) != 0 {
		t.Fatal("a free worker explored instead of taking visible ore")
	}
	for _, w := range g.actors {
		if w.Owner == 1 && w.Kind == "worker" && (w.ord.kind != "mine" || w.ord.target != vein.ID) {
			t.Fatal("normal idle mining was not preserved")
		}
	}
}

func TestOreSurveyAvoidsAlliedReserve(t *testing.T) {
	g, p := surveyDryFixture(t, "teams")
	mate := g.byPlayer[3]
	allyHQ := g.alive(mate.hq)
	q := p.home.add(vec{8.5, 0})
	allyHQ.X, allyHQ.Y, mate.home = q.x, q.y, q
	vein := g.createAt(0, "ore", q.sub(vec{3.3, 0}), true)
	g.grid.dirty = true
	g.reveal()
	if !g.canSee(p, vein) || !g.alliedReserve(p, vein) {
		t.Fatal("fixture needs a visible allied deposit")
	}
	g.botStep(p)
	aa := surveyMoving(g, 1)
	if len(aa) != 1 || distance(aa[0].ord.goal, pos(allyHQ)) <= 10 {
		t.Fatal("survey failed to pick a waypoint outside the known allied reserve")
	}
	for _, w := range g.actors {
		if w.Owner == 1 && w.Kind == "worker" && w.ord.target == vein.ID {
			t.Fatal("bot auto-mined an allied deposit")
		}
	}
}

func TestOreSurveyRetreatsFromVisibleThreat(t *testing.T) {
	g, p := surveyDryFixture(t, "ffa")
	g.botStep(p)
	aa := surveyMoving(g, 1)
	if len(aa) != 1 {
		t.Fatal("initial survey never started")
	}
	w := aa[0]
	first := w.ord.goal
	g.createAt(2, "scout", pos(w).add(vec{0, 1.1}), true)
	g.reveal()
	g.tick += 12
	g.botStep(p)
	aa = surveyMoving(g, 1)
	if len(aa) != 1 || aa[0] != w || w.ord.goal == first ||
		distance(w.ord.goal, p.home) >= distance(first, p.home) {
		t.Fatal("visible danger did not return the lone surveyor towards home")
	}
	if p.ore != 21 || p.reserveGrant != 0 {
		t.Fatal("retreat changed resources or granted reserves")
	}
}

func TestOreSurveyOrdinaryDelivery(t *testing.T) {
	g, p := surveyDryFixture(t, "ffa")
	g.botStep(p)
	active := surveyMoving(g, 1)
	if len(active) != 1 {
		t.Fatal("missing lone scout")
	}
	w := active[0]
	front := w.ord.goal
	// In the miniature test the only deposit is around the announced
	// waypoint. Select a legal and initially concealed nearby position,
	// then let an unmodified Game.Step reveal, mine and deliver it.
	var vein *actor
	for _, d := range []vec{{0, 1.2}, {0, -1.2}, {-1.2, 0}, {1.2, 0}, {2.2, 0}, {0, 2.2}, {0, -2.2}} {
		q := front.add(d)
		if i := cell(q); i >= 0 && g.teamSight[1][i] != 2 && g.clearAt(q, baseSpecs["ore"].Radius, 0, true) {
			vein = g.createAt(0, "ore", q, true)
			break
		}
	}
	if vein == nil || g.canSee(p, vein) {
		t.Fatal("no initially hidden test deposit")
	}
	if g.Command(1, Command{Op: "mine", IDs: []int{w.ID}, Target: vein.ID}) == nil {
		t.Fatal("ordinary Fog admitted a hidden target")
	}
	before, stock, spent := p.mined, p.ore, p.spent
	for i := 0; i < 45*Hz && !g.over; i++ {
		g.Step()
		if p.mined > before {
			if p.reserveGrant != 0 || stock+(p.mined-before)-(p.spent-spent) != p.ore {
				t.Fatal("windfall outside ordinary mining")
			}
			t.Logf("first paid delivery from a scouted deposit after %d ticks", i+1)
			return
		}
	}
	t.Fatal("the lone survey did not turn a visible discovery into ordinary mining")
}

func TestOreSurveyKeepsEarlyOpening(t *testing.T) {
	g, p := surveyDryFixture(t, "ffa")
	g.tick = 60 * Hz
	g.botStep(p)
	if len(surveyMoving(g, 1)) != 0 {
		t.Fatal("early exploration unexpectedly replaced opening")
	}
}

func TestSurveyDoesNotSendWholeCrewToNewRemoteOre(t *testing.T) {
	g, p := surveyDryFixture(t, "ffa")
	g.botStep(p)
	active := surveyMoving(g, 1)
	if len(active) != 1 {
		t.Fatal("missing survey")
	}
	w := active[0]
	in := vec{32.5, 32.5}.sub(p.home).unit()
	posProbe := p.home.add(in.scale(9.5))
	w.X, w.Y = posProbe.x, posProbe.y
	q := p.home.add(in.scale(13))
	vein := g.createAt(0, "ore", q, true)
	g.reveal()
	if !g.canSee(p, vein) {
		t.Fatal("remote vein is not visible in fixture")
	}
	g.tick += 12
	g.botStep(p)
	for _, e := range g.actors {
		if e.Owner != p.ID || e.Kind != "worker" {
			continue
		}
		if e == w && (e.ord.kind != "mine" || e.ord.target != vein.ID) {
			t.Fatal("surveyor did not take the newly seen vein")
		}
		if e != w && e.ord.kind != "idle" && e.ord.kind != "" {
			t.Fatal("survey ordered the whole idle crew away")
		}
	}
	// At the next decision a scout appears near the remote vein; at the
	// same time safe visible ore exists on the other side of our HQ.
	g.createAt(2, "scout", q.add(in.scale(1.1)), true)
	local := g.createAt(0, "ore", p.home.add(vec{-in.y, in.x}.scale(5)), true)
	g.reveal()
	if !g.canSee(p, local) {
		t.Fatal("safe local alternative not visible")
	}
	g.tick += 12
	g.botStep(p)
	if w.ord.kind != "move" || distance(w.ord.goal, p.home) > 4 {
		t.Fatal("new ore was unsafe but the trial miner did not leave")
	}
	for _, e := range g.actors {
		if e.Owner == p.ID && e.Kind == "worker" && e != w && (e.ord.kind != "mine" || e.ord.target != local.ID) {
			t.Fatal("withdrawing one worker blocked an unrelated safe deposit")
		}
	}
}

func TestSurveyDoesNotTreatOneScoutAsAnEscort(t *testing.T) {
	g, p := surveyDryFixture(t, "ffa")
	g.botStep(p)
	active := surveyMoving(g, 1)
	if len(active) != 1 {
		t.Fatal("missing survey")
	}
	w := active[0]
	in := vec{32.5, 32.5}.sub(p.home).unit()
	probe := p.home.add(in.scale(9.5))
	w.X, w.Y = probe.x, probe.y
	vein := g.createAt(0, "ore", p.home.add(in.scale(13)), true)
	g.reveal()
	g.tick += 12
	g.botStep(p)
	if w.ord.kind != "mine" || w.ord.target != vein.ID {
		t.Fatal("trial mining did not start")
	}
	// The recovered reserve was enough to build a scout. Its presence
	// does not protect an entire crew on the outer deposit.
	g.createAt(p.ID, "scout", p.home.add(vec{-in.y, in.x}.scale(-3.2)), true)
	g.reveal()
	g.tick += 12
	g.botStep(p)
	n := 0
	for _, e := range g.actors {
		if e.Owner == p.ID && e.Kind == "worker" && e.ord.target == vein.ID {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("one fragile scout released %d workers down the unprotected route", n)
	}
}

func TestSurveyRecoveryCoversAutomaticFallbackAndNewWorkers(t *testing.T) {
	g, p := surveyDryFixture(t, "ffa")
	g.botStep(p)
	probes := surveyMoving(g, 1)
	if len(probes) != 1 {
		t.Fatal("missing survey")
	}
	w := probes[0]
	in := vec{32.5, 32.5}.sub(p.home).unit()
	at := p.home.add(in.scale(9.5))
	w.X, w.Y = at.x, at.y
	far := g.createAt(0, "ore", p.home.add(in.scale(13)), true)
	g.reveal()
	g.tick += 12
	g.botStep(p)
	if w.ord.target != far.ID {
		t.Fatal("missing trial mine")
	}
	near := g.createAt(0, "ore", p.home.add(vec{-in.y, in.x}.scale(5)), true)
	g.reveal()
	g.tick += 12
	g.botStep(p)
	var worker *actor
	for _, e := range g.actors {
		if e.Owner == p.ID && e.Kind == "worker" && e.ID != w.ID && e.ord.target == near.ID {
			worker = e
			break
		}
	}
	if worker == nil {
		t.Fatal("missing normal local miner")
	}
	near.HP = 0
	g.mineStep(worker)
	if worker.ord.kind == "mine" && worker.ord.target == far.ID {
		t.Error("an automatic retarget bypassed the one-worker trial")
	}
	p.ore = 40 // an ordinary training order below pays the full worker price.
	hq := g.alive(p.hq)
	if err := g.Command(p.ID, Command{Op: "train", IDs: []int{hq.ID}, Kind: "worker"}); err != nil {
		t.Fatal(err)
	}
	hq.queue[0].done = hq.queue[0].ticks - 1
	g.stepTraining(hq)
	last := g.actors[len(g.actors)-1]
	if last.Kind != "worker" || last.Owner != p.ID || last.ID == w.ID {
		t.Fatal("normal paid worker did not complete")
	}
	if last.ord.kind == "mine" && last.ord.target == far.ID {
		t.Error("a new worker bypassed the one-worker trial")
	}
	site := g.createAt(p.ID, "depot", p.home.sub(in.scale(3)), false)
	site.Build = .999
	buildPos := pos(site).add(vec{-in.y, in.x}.scale(.7))
	worker.X, worker.Y = buildPos.x, buildPos.y
	setOrder(worker, "build", pos(site), site.ID)
	g.stepBuild(site)
	if site.Build != 1 {
		t.Fatal("finishing the ordinary project was interrupted")
	}
	if worker.ord.kind == "mine" && worker.ord.target == far.ID {
		t.Error("a released builder bypassed the one-worker trial")
	}
	if err := g.Command(p.ID, Command{Op: "mine", IDs: []int{last.ID}, Target: far.ID}); err != nil {
		t.Fatal("the recovery policy must not forbid explicit mining", err)
	}
}

func TestSurveyInvitesSecondWorkerOnlyAfterTwoDeliveries(t *testing.T) {
	g, p := surveyDryFixture(t, "ffa")
	g.botStep(p)
	active := surveyMoving(g, 1)
	if len(active) != 1 {
		t.Fatal("missing surveyor")
	}
	w := active[0]
	in := vec{32.5, 32.5}.sub(p.home).unit()
	at := p.home.add(in.scale(9.5))
	w.X, w.Y = at.x, at.y
	q := p.home.add(in.scale(13))
	ore := g.createAt(0, "ore", q, true)
	g.reveal()
	ticks := 0
	for i := 0; i < 70*Hz; i++ {
		g.Step()
		n := 0
		for _, e := range g.actors {
			if e.Owner == p.ID && e.Kind == "worker" && e.ord.kind == "mine" && e.ord.target == ore.ID {
				n++
			}
		}
		if n > 2 || n == 2 && p.mined < 12 {
			t.Fatal("more workers sent before two normal deliveries")
		}
		if n == 2 {
			ticks = i + 1
			break
		}
	}
	if ticks == 0 {
		t.Fatal("two paid deliveries never authorized exactly one extra miner")
	}
	t.Logf("second miner after %d ticks, %d ore credited", ticks, p.mined)
	// Make the now visible frontline unsafe. Both test workers are
	// allowed to finish any loaded return, but cannot stay exposed.
	g.createAt(2, "scout", q.add(in.scale(1.1)), true)
	g.reveal()
	if !g.canSee(p, g.actors[len(g.actors)-1]) {
		t.Fatal("danger fixture is not visible")
	}
	g.tick += 12
	g.botStep(p)
	for _, e := range g.actors {
		if e.Owner == p.ID && e.Kind == "worker" && e.ord.kind == "mine" && e.ord.target == ore.ID && e.cargo == 0 {
			t.Fatal("known danger didn't recall an empty trial miner")
		}
	}
}

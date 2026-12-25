package sim

import "math"

type botState struct {
	rng                              uint64
	strategy                         string
	training                         bool
	phase                            int
	nextManeuver                     int
	nextSupport                      int
	sentFirstWave                    bool
	homeContacts                     [2]botHomeContact
	nextHomeDefense                  int
	nextRecon, reconUntil, reconUnit int
	known                            [9]vec
	knownAt                          [9]bool
	lastBuild                        int
	routeSide, routeCheck            int
	survey                           oreSurvey
	expansion                        botHQIntent
	expansionRetry                   int
}

var botProfiles = [...]string{"balance", "rush", "expand", "fortify"}

func (b *botState) init(seed uint64, id int) {
	b.rng = seed*0x9e3779b97f4a7c15 + uint64(id)*0xbfa142793e318b3f
	b.strategy = "balance"
	// Use independent high bits. The seed's low three bits rotate the map;
	// using their parity here tied each sweep to cardinal/diagonal seats.
	schedule := *b
	b.phase = int(schedule.random() * 12)
	b.routeSide = 1
	if schedule.random() < .5 {
		b.routeSide = -1
	}
}
func (b *botState) random() float64 {
	b.rng ^= b.rng << 13
	b.rng ^= b.rng >> 7
	b.rng ^= b.rng << 17
	return float64(b.rng>>11) * (1. / (1 << 53))
}
func (g *Game) botStep(p *playerState) {
	if g.tick < 17 {
		return
	}
	b := &p.bot
	u := make(map[string][]*actor, 8)
	queued := make(map[string]int, 4)
	var threats []*actor
	var forwardDepot *actor
	for _, e := range g.actors {
		if e.HP <= 0 {
			continue
		}
		if e.Owner != p.ID {
			if e.Owner != 0 && g.team(e.Owner) != p.Team && g.canSee(p, e) {
				if e.Kind == "hq" {
					b.known[e.Owner] = pos(e)
					b.knownAt[e.Owner] = true
				}
				if e.spec.Damage > 0 && distance(pos(e), p.home) < 10 {
					threats = append(threats, e)
				}
				if e.Kind == "depot" && distance(pos(e), g.world.middle()) < 15 {
					forwardDepot = e
				}
			}
			continue
		}
		if e.assemblyYard != 0 {
			continue
		} // already counted as the yard’s paid head, not a ready soldier
		u[e.Kind] = append(u[e.Kind], e)
		if e.Kind == cocoonKind && e.broodProject.id > 0 {
			queued[e.broodProject.kind]++
		}
		for _, q := range e.queue {
			queued[q.kind]++
		}
	}
	if g.standard {
		for _, plan := range g.buildPlans {
			if plan.owner == p.ID && !plan.failed && plan.foundation == 0 && !plan.settled {
				queued[plan.kind]++
			}
		}
	}
	surveyor := g.botOreSurvey(p, u["worker"], len(u["scout"])+len(u["guard"])+len(u["heavy"])+len(u["interceptor"])+len(u["bulwark"])+len(u["pulse"]),
		queued["worker"]+queued["scout"]+queued["guard"]+queued["heavy"]+queued["interceptor"]+queued["bulwark"]+queued["pulse"])
	var surveyThreats []vec
	if p.bot.survey.restricted {
		surveyThreats = g.oreSurveyEnemies(p)
	}
	for _, e := range u["worker"] {
		if !g.irisRace(p) && e.ID != surveyor && e.ord.kind == "" {
			if t := g.surveyIdleOre(p, e, surveyThreats); t != nil {
				_ = g.Command(p.ID, Command{Op: "mine", IDs: []int{e.ID}, Target: t.ID})
			}
		}
	}
	// If a builder was lost, finish the original foundation. Reusing the
	// public build command is free only for our own matching building.
	resumeSites := []string{"yard", "depot", "tower", "node", "lab"}
	if g.irisRace(p) || g.standard && p.Faction == "forge" {
		resumeSites = append(resumeSites, "hq")
	}
	for _, kind := range resumeSites {
		for _, site := range u[kind] {
			if site.Build >= 1 || site.started && (!g.standard || p.Faction != "forge") {
				continue
			}
			assigned := false
			var spare *actor
			for _, w := range u["worker"] {
				if w.ord.kind == "build" {
					if w.ord.target == site.ID {
						assigned = true
						break
					}
				} else if w.ord.kind != "build-plan" && w.cargo == 0 && (spare == nil || distance(pos(w), pos(site)) < distance(pos(spare), pos(site))) {
					spare = w
				}
			}
			if !assigned && spare != nil {
				_ = g.Command(p.ID, Command{Op: "build", IDs: []int{spare.ID}, Kind: kind, X: site.X, Y: site.Y})
			}
		}
	}

	wantWorkers := 5
	if b.strategy == "fortify" {
		wantWorkers = 6 // keep collecting when a builder leaves the base
	}
	var expansion *actor
	if b.strategy == "expand" {
		wantWorkers = 6
	}
	// A non-expansion opening still needs an answer to a depleted base.
	// Only adapt to local ore currently in sight, not hidden global stocks.
	lowOre := false
	if !b.training && b.strategy != "expand" && g.tick >= 95*Hz {
		remaining := 0
		for _, q := range g.solids {
			if q.Kind == "ore" && distance(pos(q), p.home) < 10 && g.canSee(p, q) {
				remaining += q.HP
			}
		}
		lowOre = remaining < 750 || forwardDepot != nil
	}
	mayExpand := false
	if !g.standard && !g.irisRace(p) && (b.strategy == "expand" || lowOre) {
		// Seven workers are not economical on two veins. Only staff a
		// scouted third deposit after a nearby drop-off is actually in place.
		best := 21. + float64(g.world.width()-65)*.34
		for _, q := range g.solids {
			if q.Kind != "ore" || !g.canSee(p, q) || q.HP < 60 || g.alliedReserve(p, q) {
				continue
			}
			if d := distance(pos(q), p.home); d > 10 && d < best {
				expansion = q
				best = d
			}
		}
		if expansion != nil {
			// A second home warehouse must not permanently bar the way to
			// a scouted deposit. Avoid another remote site if one is active.
			mayExpand = len(u["depot"]) >= 1 && len(u["depot"]) <= 3
			for _, d := range u["depot"] {
				if d.Build < 1 || distance(pos(d), p.home) > 11.5 || distance(pos(d), pos(expansion)) <= 5 {
					mayExpand = false
				}
				if d.Build < 1 || distance(pos(d), pos(expansion)) > 5 {
					continue
				}
				if b.strategy == "expand" {
					wantWorkers = 7
				} else if b.strategy == "balance" {
					wantWorkers = 6
				}
				n := 0
				for _, w := range u["worker"] {
					if w.ord.kind == "mine" && w.ord.target == expansion.ID {
						n++
					}
				}
				for _, w := range u["worker"] {
					if n >= min(3, len(u["worker"])-2) {
						break
					}
					if w.cargo > 0 || (w.ord.kind == "build" || w.ord.kind == "build-plan") || w.ord.target == expansion.ID {
						continue
					}
					if g.Command(p.ID, Command{Op: "mine", IDs: []int{w.ID}, Target: expansion.ID}) == nil {
						n++
					}
				}
				break
			}
		}
	}
	if g.standard && !g.irisRace(p) {
		var reserveHQ bool
		wantWorkers, reserveHQ = g.botMiningExpansion(p, u, len(threats) != 0, wantWorkers)
		if reserveHQ {
			g.botManeuver(p, u, threats, forwardDepot)
			return
		}
	}
	if b.strategy == "rush" {
		wantWorkers = 4
	}
	if b.training {
		wantWorkers = 5
	}
	pop, cap := g.used(p.ID)
	hq := g.alive(p.hq)
	welts := g.standard && p.Faction == "drift"
	if welts && !weltsReadySource(hq, p.ID, "hq") {
		hq, _ = g.weltsSource(p, "yard", p.home, nil)
	}
	if g.irisRace(p) {
		wantWorkers = 3
		// After expansion, the original home may no longer exist. Ordinary
		// paid worker orders use an actually ready owned Исток instead.
		if hq == nil || hq.Build < 1 {
			for _, q := range u["hq"] {
				if q.Build >= 1 {
					hq = q
					break
				}
			}
		}
		if g.botIrisEconomy(p, u["hq"], u[siphonKind], u["worker"], len(u["yard"]) > 0, len(threats) > 0) {
			// Reserve the normal paid HQ cost while a depleted economy
			// knows a candidate (or is observing a public deposit). Units
			// can still defend/scout; no worker mining or resource grants.
			g.botManeuver(p, u, threats, forwardDepot)
			return
		}
	}
	if hq != nil && len(u["worker"]) == 0 && queued["worker"] == 0 {
		// In particular, a reserve is not restricted to players who still
		// have a production yard. The normal supply and ore rules apply.
		_ = g.Command(p.ID, Command{Op: "train", IDs: []int{hq.ID}, Kind: "worker"})
	}
	guardFirst := len(threats) > 0 && len(u["guard"]) == 0 && queued["guard"] == 0 && len(u["yard"]) > 0 && len(u["worker"]) > 0
	if hq != nil && g.producerOrderCount(hq) < 1 && !guardFirst {
		if g.canTrain(p, "hq", "scout") && b.strategy == "rush" && len(g.players) == 2 && g.tick < 240 && len(u["scout"])+queued["scout"] < 2 {
			_ = g.Command(p.ID, Command{Op: "train", IDs: []int{hq.ID}, Kind: "scout"})
		}
		if len(u["worker"])+queued["worker"] < wantWorkers && (g.tick > 185 || p.ore >= 155) && len(u["yard"]) > 0 {
			_ = g.Command(p.ID, Command{Op: "train", IDs: []int{hq.ID}, Kind: "worker"})
		}
		g.botHQChoice(p, hq, u, queued, threats)
		if g.canTrain(p, "hq", "scout") && g.producerOrderCount(hq) == 0 && len(u["scout"])+queued["scout"] < 1 && g.tick > 46 {
			_ = g.Command(p.ID, Command{Op: "train", IDs: []int{hq.ID}, Kind: "scout"})
		}
	}

	if isBastion(p) && !g.broodRace(p) && hq != nil && g.producerOrderCount(hq) == 0 && len(u["worker"]) > 0 && len(u["yard"]) > 0 && pop+3 <= cap {
		_ = g.Command(p.ID, Command{Op: "train", IDs: []int{hq.ID}, Kind: bastionPair})
	}
	var site string
	anchor := p.home
	towardCenter := g.world.middle().sub(p.home).unit()
	if welts && hq == nil {
		// Rebuild the paid Brain instead of repeatedly ordering a kit
		// that cannot be issued. An unfinished Brain already on the map
		// must be allowed to finish; use the normal real build command.
		if len(u["hq"]) == 0 && len(u["worker"]) > 0 && !g.pendingBuild(p.ID, "hq") {
			site, anchor = "hq", pos(u["worker"][0])
		}
	} else if len(u["yard"]) == 0 && g.tick > 75 {
		site = "yard"
	} else if b.strategy == "expand" && len(u["depot"]) == 0 && g.tick > 300 && len(u["yard"]) > 0 && u["yard"][0].Build >= 1 {
		site = "depot"
		anchor = anchor.add(towardCenter.scale(4.5))
	} else if mayExpand && (len(u["guard"]) >= 2 || lowOre && len(u["guard"]) >= 1 && len(threats) == 0) && g.tick > 750 && expansion.HP >= 180 {
		site = "depot"
		anchor = pos(expansion)
	} else if (g.standard || len(u["depot"]) < 3) && pop+4 >= cap && cap < g.supplyLimit() && (!g.standard || !g.pendingBuild(p.ID, "depot")) &&
		(len(u["depot"]) == 0 || u["depot"][len(u["depot"])-1].Build >= 1) {
		site = "depot"
	} else if b.strategy == "fortify" && g.tick > 500 && len(u["tower"]) == 0 && len(u["yard"]) > 0 {
		// Defend a scouted relay rather than spending on an empty back line.
		// Never reserve money indefinitely if the front is lost or obscured.
		best := 19. + float64(g.world.width()-65)*.30
		for _, r := range g.actors {
			if r.Kind != "relay" || !g.canSee(p, r) || g.team(r.Owner) != p.Team {
				continue
			}
			if d := distance(pos(r), p.home); d < best {
				best = d
				site = "tower"
				anchor = pos(r)
			}
		}
	} else if len(u["yard"]) < 2 && g.tick > 850 && p.ore > 275 && len(u["yard"]) > 0 && u["yard"][0].Build >= 1 {
		site = "yard"
	}
	if !b.training && (!welts || hq != nil) && site == "" && g.tick > 100*Hz && p.ore > 205 && len(u["yard"]) > 0 {
		if len(u["node"]) == 0 {
			site = "node"
		} else if len(u["lab"]) == 0 {
			site = "lab"
		} else if u["lab"][0].Build >= 1 {
			switch p.Faction {
			case "forge":
				if u["yard"][0].Mod == "" {
					_ = g.Command(p.ID, Command{Op: "special", Kind: "line", IDs: []int{u["yard"][0].ID}})
				}
			case "prism":
				if u["lab"][0].Mod == "" {
					_ = g.Command(p.ID, Command{Op: "special", IDs: []int{u["lab"][0].ID}})
				}
			case "bastion":
				for _, k := range []string{"tower", "node", "yard", "depot", "hq"} {
					if len(u[k]) > 0 && u[k][0].Mod == "" {
						opts, _ := g.evolutionChoices(k)
						_ = g.Command(p.ID, Command{Op: "special", Kind: opts[p.ID%2], IDs: []int{u[k][0].ID}})
						break
					}
				}
			}
		}
	}
	if guardFirst && site != "hq" && pop+baseSpecs["guard"].Pop <= cap {
		site = ""
	}
	if site != "" && p.ore >= g.spec(p, site).Cost && g.tick-b.lastBuild >= 24 {
		b.lastBuild = g.tick
		g.botPlace(p, u["worker"], site, anchor, towardCenter)
	}

	t, hasTech := g.techFor(p.Faction)
	if hasTech && !b.training && len(threats) == 0 && g.tick > 75*Hz && len(u[t.Upgrade]) > 0 && p.ore >= t.Cost+g.spec(p, "guard").Cost+30 && len(u["guard"])+len(u["heavy"]) >= 2 {
		_ = g.Command(p.ID, Command{Op: "tech", Kind: t.ID})
	}
	if g.broodRace(p) && hq != nil && hq.Build >= 1 && hq.Morph == 0 {
		if len(u["yard"]) > 0 && u["yard"][0].Build >= 1 && !p.research.complete && p.research.source == 0 &&
			len(u["scout"])+queued["scout"] >= 2 && p.ore >= symbiosis.Cost {
			_ = g.Command(p.ID, Command{Op: "tech", Kind: symbiosis.ID, IDs: []int{u["yard"][0].ID}})
		}
		if g.freeBroodCount(hq) > 0 {
			want := "scout"
			if len(u["worker"])+queued["worker"] < wantWorkers && p.ore >= 155 {
				want = "worker"
			} else if p.research.complete && len(u["guard"])+queued[bastionPair] < 2 {
				want = bastionPair
			} else if g.canTrain(p, "hq", "heavy") && len(u["heavy"])+queued["heavy"] < 2 {
				want = "heavy"
			} else if g.canTrain(p, "hq", "borer") && len(u["scout"])+queued["scout"] >= 2 {
				want = "borer"
			}
			_ = g.Command(p.ID, Command{Op: "train", IDs: []int{hq.ID}, Kind: want})
		}
	}
	for _, yard := range u["yard"] {
		if g.broodRace(p) {
			break
		}
		if yard.Build < 1 || len(yard.queue) > 1 {
			continue
		}
		want := "guard"
		guard := len(u["guard"]) + queued["guard"]
		heavy := len(u["heavy"]) + queued["heavy"]
		if guard >= 2 && ((b.strategy == "rush" && heavy < guard) || heavy+1 < guard || p.ore > 300) {
			want = "heavy"
		}
		if len(threats) == 0 && guard >= 1 && hasTech && len(u[t.Upgrade])+queued[t.Upgrade] < 1 &&
			g.tick > 30*Hz && p.ore >= g.spec(p, t.Upgrade).Cost+36 && (t.Upgrade != "observer" || guard >= 2) {
			want = t.Upgrade
		}
		if isBastion(p) {
			want = "heavy"
		}
		if !b.training && g.tick > 90*Hz && guard >= 2 && p.ore > 190 {
			for _, k := range recruits[p.Faction] {
				if len(u[k])+queued[k] == 0 {
					want = k
					break
				}
			}
		}
		if _, ok := g.ordinaryGates(p, "yard"); ok {
			if !guardFirst && len(u["scout"])+queued["scout"] < 1 {
				want = "scout"
			}
			if !g.canTrain(p, "yard", want) {
				want = "guard"
			}
		}
		if site == "depot" && pop+baseSpecs[want].Pop >= cap && p.ore < g.spec(p, site).Cost+g.spec(p, want).Cost {
			continue
		}
		if site == "tower" && len(u["guard"]) >= 2 && p.ore < g.spec(p, site).Cost {
			continue
		}
		if g.Command(p.ID, Command{Op: "train", IDs: []int{yard.ID}, Kind: want}) == nil {
			queued[want]++
		}
	}
	g.botManeuver(p, u, threats, forwardDepot)
}

// Distinctive early orders still leave cash for the first shared yard
// or a defender. A noncombat guide never replaces the only scout.
func (g *Game) botHQChoice(p *playerState, hq *actor, u map[string][]*actor, queued map[string]int, threats []*actor) {
	k := headquartersChoice(p.Faction)
	if _, ok := g.ordinaryGates(p, "hq"); ok {
		return
	}
	if k == "" || g.producerOrderCount(hq) > 0 || len(u[k])+queued[k] > 0 || g.tick < 25 {
		return
	}
	b := &p.bot
	price := g.spec(p, k).Cost
	reserve := 36
	if len(u["yard"]) == 0 {
		reserve = g.spec(p, "yard").Cost
	}
	if p.ore < price+reserve {
		return
	}
	switch k {
	case "bulwark":
		if b.strategy != "fortify" && len(threats) == 0 && len(u["scout"]) == 0 {
			return
		}
	case "pulse":
		if b.strategy == "rush" && len(threats) == 0 || b.strategy == "expand" && len(u["scout"]) == 0 {
			return
		}
	case "guide":
		if len(u["scout"]) == 0 || len(u["worker"]) < 4 || len(threats) > 0 {
			return
		}
	}
	_ = g.Command(p.ID, Command{Op: "train", IDs: []int{hq.ID}, Kind: k})
}

func (g *Game) botPlace(p *playerState, workers []*actor, kind string, anchor, in vec) {
	if g.standard && g.pendingBuild(p.ID, kind) {
		return
	}
	// If there is no ready Brain, salt already carried by a Courier
	// cannot be delivered. A paid Brain recovery is the only construction
	// choice allowed to divert a loaded worker. Its old salt remains cargo.
	emergencyWeltsHQ := false
	if g.weltsLargePlan(p, kind) && kind == "hq" {
		_, ready := g.weltsSource(p, "yard", p.home, nil)
		emergencyWeltsHQ = !ready
	}
	baseAngle := math.Atan2(in.y, in.x)
	shift := p.bot.random() * 2. * math.Pi
	for i := 0; i < 34; i++ {
		d := 2.8 + float64(i/12)*1.5
		a := baseAngle + shift + float64(i)*2.39996323
		if kind == "tower" || (kind == "depot" && distance(anchor, p.home) > 10) {
			// Start at the safe side; the server checks the entire footprint.
			dir := p.home.sub(anchor)
			a = math.Atan2(dir.y, dir.x) + float64((i+1)/2)*.24*float64(1-2*(i%2))
			d = 3.0 + float64(i/12)*.55
		}
		q := anchor.add(vec{math.Cos(a) * d, math.Sin(a) * d})
		if kind == "depot" && distance(anchor, p.home) > 10 {
			i := g.world.cell(q)
			if i < 0 || distance(g.world.center(i), p.home) <= 11.5 {
				continue
			}
		}
		var nearest *actor
		best := math.Inf(1)
		for _, e := range workers {
			if (e.ord.kind == "build" || e.ord.kind == "build-plan") || e.cargo > 0 && !emergencyWeltsHQ {
				continue
			}
			if d2 := pos(e).sub(q).len2(); d2 < best {
				nearest = e
				best = d2
			}
		}
		if nearest == nil {
			return
		}
		ids := []int{nearest.ID}
		// In the guarded opening, trade early mining for a quicker first
		// guard. This requires two real workers and the normal build order.
		if kind == "yard" && !g.weltsLargePlan(p, kind) && g.tick < 300 && (p.bot.strategy == "balance" || p.bot.strategy == "fortify") && !p.bot.training {
			for _, w := range workers {
				if w != nearest && w.ord.kind != "build" && w.ord.kind != "build-plan" && w.cargo == 0 {
					ids = append(ids, w.ID)
					break
				}
			}
		}
		if g.Command(p.ID, Command{Op: "build", IDs: ids, Kind: kind, X: q.x, Y: q.y}) == nil {
			return
		}
	}
}
func (g *Game) botManeuver(p *playerState, u map[string][]*actor, threats []*actor, forwardDepot *actor) {
	for _, s := range u[bastionShield] {
		if guard := g.coverPartner(s); guard != nil && distance(pos(s), pos(guard)) > 1.3 {
			_ = g.Command(p.ID, Command{Op: "move", IDs: []int{s.ID}, X: guard.X, Y: guard.Y})
		}
	}
	v := append([]*actor(nil), u["scout"]...)
	v = append(v, u["guard"]...)
	v = append(v, u["heavy"]...)
	for _, k := range []string{"rocket", "star", "borer"} {
		v = append(v, u[k]...)
	}
	for _, n := range u["nurse"] {
		if len(u["guard"]) > 0 {
			a := u["guard"][0]
			if distance(pos(n), pos(a)) > 3 {
				_ = g.Command(p.ID, Command{Op: "move", IDs: []int{n.ID}, X: a.X, Y: a.Y})
			}
		}
	}
	v = append(v, u["interceptor"]...)
	v = append(v, u["bulwark"]...)
	v = append(v, u["pulse"]...)
	b := &p.bot
	relays := g.stations
	// Support is not an offensive wave. Keep its earlier economic cadence.
	if len(threats) > 0 {
		b.nextSupport = g.tick + 60
		g.botHomeDefense(p, v, threats)
		return
	}
	if g.tick >= b.nextSupport {
		b.nextSupport = g.tick + 60
		if len(v) > 0 {
			g.botSupport(p, u, relays)
		}
	}
	if len(v) == 0 || g.tick < 275+16*botScheduleSlot(g.seed, p.ID) || g.tick < b.nextManeuver {
		return
	}
	cap := 2
	if !b.sentFirstWave {
		cap = 1
	}
	var launched int
	march := func(e *actor, op string, goal vec) bool {
		if launched >= cap || !botAvailable(e) {
			return false
		}
		if g.Command(p.ID, Command{Op: op, IDs: []int{e.ID}, X: goal.x, Y: goal.y}) != nil {
			return false
		}
		launched++
		return true
	}
	defer func() {
		if launched > 0 {
			b.sentFirstWave = true
			b.nextManeuver = g.tick + 100
		}
	}()
	sent := make([]int, len(relays))
	knownHQ := -1
	hqDist := math.Inf(1)
	for id, ok := range b.knownAt {
		if !ok || g.byPlayer[id] == nil || g.byPlayer[id].out {
			continue
		}
		if d := distance(b.known[id], p.home); d < hqDist {
			hqDist = d
			knownHQ = id
		}
	}
	attackReady := b.sentFirstWave && g.botHQPressureReady(p, knownHQ, len(v))
	duelRaid := attackReady && b.strategy == "rush" && len(g.players) == 2 && len(u["scout"]) >= 2
	if duelRaid {
		// A close approach is a late raid, never a substitute for opening at the front.
		q := b.known[knownHQ]
		destination := q.add(g.world.middle().sub(q).unit().scale(3))
		for _, sc := range u["scout"] {
			march(sc, "assault", destination)
		}
	}
	exploring := 0
	if b.sentFirstWave {
		exploring = g.botShortRecon(p, u, knownHQ, duelRaid, march)
	}
	if b.sentFirstWave && b.strategy == "rush" && len(g.players) > 2 && knownHQ < 0 && len(u["scout"]) > 0 && g.tick > 310 && g.tick < 1700 {
		scout := u["scout"][0]
		seat := 0
		sites := g.world.publicStarts()
		for i, st := range sites {
			if st == p.home {
				seat = i
				break
			}
		}
		n := len(sites)
		for attempt := 0; attempt < n-1; attempt++ {
			// Read the outer approach, not the ore line. Neither the
			// destination nor an enemy ID comes from a hidden actor.
			t := sites[(seat+b.routeSide*(1+b.routeCheck%(n-1))+n)%n]
			c := t.add(g.world.middle().sub(t).unit().scale(12))
			if i := g.world.cell(c); i >= 0 && p.memory[i] != 0 {
				b.routeCheck++
				continue
			}
			if march(scout, "move", c) {
				exploring = scout.ID
			}
			break
		}
	}
	busy := 0
	var attackers []*actor
	for _, e := range v {
		if e.ID == exploring || duelRaid && e.Kind == "scout" {
			continue
		}
		if e.ord.kind == "attack" && g.canSee(p, g.alive(e.ord.target)) {
			continue
		}
		if b.sentFirstWave && forwardDepot != nil && !b.training && (b.strategy == "balance" || b.strategy == "fortify") && e.Kind == "heavy" && distance(pos(e), pos(forwardDepot)) < 13 {
			if march(e, "assault", pos(forwardDepot)) {
				continue
			}
		}
		jBest := -1
		best := math.Inf(1)
		for j, r := range relays {
			d := distance(pos(e), pos(r))
			if e.Kind == "scout" && sent[j] > 0 {
				d += 19
			}
			if sent[j] > 0 {
				d += float64(sent[j]) * 11
			}
			if g.canSee(p, r) && r.Owner > 0 && g.team(r.Owner) == p.Team {
				d += 3
			}
			if b.strategy == "expand" && j == 0 {
				d -= 5
			}
			if b.strategy == "fortify" && g.tick < 1600 {
				d += distance(p.home, pos(r)) * .2
			}
			if d < best {
				best = d
				jBest = j
			}
		}
		// A tower cannot score or stop a siege by itself. Keep a guard
		// with it rather than sending all reinforcements to other fronts.
		// The tower is ours; the relay position is a public waypoint.
		if !b.training && b.strategy == "fortify" && len(u["tower"]) > 0 && e.Kind == "guard" && e == u["guard"][0] {
			jBest = nearestRelay(pos(u["tower"][0]), relays)
		}
		limit := 5
		if b.training && g.tick < 3000 {
			limit = 2
		}
		if e.Kind != "scout" && attackReady && busy >= 3 {
			attackers = append(attackers, e)
			continue
		}
		if b.training && busy >= limit && g.tick < 3000 {
			if busy%2 == 0 {
				jBest = nearestRelay(p.home, relays)
			} else {
				jBest = -1
			}
		}
		busy++
		var desired vec
		if jBest < 0 {
			desired = p.home.add(g.world.middle().sub(p.home).unit().scale(5.5))
		} else {
			r := relays[jBest]
			sent[jBest]++
			dir := p.home.sub(pos(r)).unit()
			angle := math.Atan2(dir.y, dir.x) + float64(sent[jBest]-1)*.92
			desired = pos(r).add(vec{math.Cos(angle) * 1.7, math.Sin(angle) * 1.7})
			if distance(pos(e), pos(r)) < captureRadius*.85 && e.ord.kind == "" {
				continue
			}
		}
		march(e, "assault", desired)
	}
	if knownHQ > 0 {
		for _, e := range attackers {
			march(e, "assault", b.known[knownHQ])
		}
	}
}

// The existing readiness rule is shared by closing scouts and full attacks;
// the early reconnaissance path cannot use it as an unearned shortcut.
func (g *Game) botHQPressureReady(p *playerState, knownHQ, army int) bool {
	b := &p.bot
	attackReady := army >= 7 && knownHQ >= 0 && g.tick >= 1500
	if g.objective == "elimination" && army >= 6 && knownHQ >= 0 && g.tick >= 1050 {
		attackReady = true
	}
	if b.strategy == "rush" && army >= 4 && g.tick >= 650 && knownHQ >= 0 {
		attackReady = true
	}
	// Attack the HQ as a response to losing objectives, or when
	// the rush has kept a real visible contact and has reserves.
	if g.objective == "control" {
		var points [9]int
		for _, mate := range g.players {
			points[mate.Team] += mate.score
		}
		best := 0
		for i, score := range points {
			if i != p.Team {
				best = max(best, score)
			}
		}
		attackReady = knownHQ >= 0 && army >= 7 && g.tick >= 240*Hz && best-points[p.Team] >= 100
		if b.strategy == "rush" && knownHQ >= 0 && army >= 7 && g.tick >= 150*Hz && g.canSee(p, g.alive(g.byPlayer[knownHQ].hq)) {
			attackReady = true
		}
	}
	if b.training && g.tick < 2700 {
		attackReady = false
	}
	return attackReady
}

// A short information-only expedition does not replace the first defender.
func (g *Game) botShortRecon(p *playerState, u map[string][]*actor, knownHQ int, raid bool, march func(*actor, string, vec) bool) int {
	b := &p.bot
	if b.reconUnit != 0 {
		sc := g.alive(b.reconUnit)
		if sc == nil || g.tick >= b.reconUntil || knownHQ >= 0 || g.bestEnemy(sc, 5) != nil {
			if sc != nil {
				q := p.home.add(g.world.middle().sub(p.home).unit().scale(5))
				_ = g.Command(p.ID, Command{Op: "move", IDs: []int{sc.ID}, X: q.x, Y: q.y})
			}
			b.reconUnit = 0
			b.nextRecon = g.tick + 55*Hz
			if sc != nil {
				return sc.ID
			}
			return 0
		}
		return sc.ID
	}
	if b.training || raid || len(g.players) != 2 || knownHQ >= 0 || len(u["guard"]) < 2 || len(u["scout"]) < 1 || g.tick < max(120*Hz, b.nextRecon) {
		return 0
	}
	cover := 0
	for _, e := range u["guard"] {
		if distance(pos(e), p.home) < 11 {
			cover++
		}
	}
	if cover == 0 {
		return 0
	}
	sc := u["scout"][0]
	if g.bestEnemy(sc, 5) != nil {
		return 0
	}
	approach := 6.
	if b.strategy == "rush" {
		approach = 12
	}
	q := g.world.middle().scale(2).sub(p.home).add(p.home.sub(g.world.middle()).unit().scale(approach))
	if march(sc, "move", q) {
		b.reconUnit, b.reconUntil = sc.ID, g.tick+18*Hz
		return sc.ID
	}
	b.nextRecon = g.tick + 55*Hz
	return 0
}

func (g *Game) botSupport(p *playerState, u map[string][]*actor, relays []*actor) {
	for _, e := range u["guide"] {
		if e.ord.kind != "" && e.ord.kind != "hold" {
			continue
		}
		var anchor *actor
		best := math.Inf(1)
		for _, w := range u["worker"] {
			if w.ord.kind != "mine" {
				continue
			}
			v := g.alive(w.ord.target)
			if v == nil || !g.canSee(p, v) {
				continue
			}
			if d := distance(pos(v), p.home); d < best {
				best, anchor = d, v
			}
		}
		if anchor == nil {
			continue
		}
		drop := g.nearestDrop(e)
		if drop == nil {
			continue
		}
		q := pos(anchor).add(pos(drop)).scale(.5)
		side := vec{-(anchor.Y - drop.Y), anchor.X - drop.X}.unit()
		q = q.add(side.scale(1.0))
		if distance(pos(e), q) > 1.0 {
			_ = g.Command(p.ID, Command{Op: "move", IDs: []int{e.ID}, X: q.x, Y: q.y})
		}
	}
	for _, e := range u["repairer"] {
		if e.ord.kind != "" && e.ord.kind != "hold" {
			continue
		}
		best := math.Inf(1)
		var repair *actor
		for _, k := range [...]string{"hq", "yard", "tower", "guard", "heavy", "interceptor"} {
			for _, t := range u[k] {
				if t.HP >= t.MaxHP || t.Build < 1 {
					continue
				}
				if d := distance(pos(e), pos(t)); d < best {
					best, repair = d, t
				}
			}
		}
		if repair != nil && best >= 2.4 {
			q := pos(repair).add(pos(e).sub(pos(repair)).unit().scale(1.9))
			_ = g.Command(p.ID, Command{Op: "move", IDs: []int{e.ID}, X: q.x, Y: q.y})
		}
	}
	for _, e := range u["observer"] {
		if e.ord.kind != "" && e.ord.kind != "hold" {
			continue
		}
		q := p.home.add(g.world.middle().sub(p.home).unit().scale(6))
		if i := nearestRelay(p.home, relays); i >= 0 && len(u["guard"]) >= 2 {
			q = pos(relays[i]).add(p.home.sub(pos(relays[i])).unit().scale(5.5))
		}
		if g.bestEnemy(e, 5) != nil {
			q = p.home
		}
		if distance(pos(e), q) > 1.25 {
			_ = g.Command(p.ID, Command{Op: "move", IDs: []int{e.ID}, X: q.x, Y: q.y})
		}
	}
}

func nearestRelay(p vec, rs []*actor) int {
	b := math.Inf(1)
	j := -1
	for i, r := range rs {
		if s := pos(r).sub(p).len2(); s < b {
			b = s
			j = i
		}
	}
	return j
}

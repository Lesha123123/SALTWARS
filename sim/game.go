package sim

import "math"

const (
	captureRadius   = 2.85
	captureTicks    = 45
	stealTicks      = 55
	viewReportTicks = 25
	maxEvents       = 96
	reserveWait     = 25 * Hz
)

type playerState struct {
	placementMemory   map[int]KnownBlock
	enemyMemory       map[int]RememberedBuilding
	oreMemory         []int
	exposeAt          int
	slime, overgrowth []byte
	nextProductionID  int
	fleshActive       bool
	Player
	ore, score, kills, mined, made        int
	reserveTicks, reserveGrant, reserveAt int
	spent, refunded                       int
	out                                   bool
	hq                                    int
	memory                                []byte // last observed terrain byte
	research                              researchState
	lastPing                              int
	lastTactical                          tacticalMark
	lastThreat, lastBaseThreat            int
	home                                  vec
	bot                                   botState
	events, supportEvents                 []Event
}
type training struct {
	assemblyGoal      *vec // sampled only when this job first reaches the head
	hullID            int  // server-private link to one fielded, unfinished unit
	id                int
	kind              string
	done, ticks, cost int
}
type order struct {
	guardReturning bool
	buildInspectAt int  // wait for completed shared sight after physically approaching a plan
	buildEngaged   bool // latched until the specific started Marten build ends
	facing         vec
	arrivalOre     int
	kind           string
	goal           vec
	target         int
	path           []vec
	at             int
	lastPlan       int
	planned        vec
	failed         int
	focusAnchor    vec
	focusBest      float64
	focusTries     int
	chaseTicks     int
	watch          int // current temporary assault contact
	anchor         vec
	ignoredContact int
	alternative    vec
	patrol         patrolPlan
	resumeAt       int  // do not reacquire a moving target during disengagement
	suspect        bool // last-known search: no target ID or radius to derive from fog
}
type actor struct {
	broodParent, orphanUntil                     int
	broodProject                                 training
	rootReadyAt, tumorParent, tumorNext          int
	morphPaid, morphID, lastShot, nextOrganHeal  int
	broodProgress, nextBroodTry                  int
	dismantler, dismantleWork, dismantlePaid     int
	assemblyYard                                 int // nonzero only during field assembly; never sent to observers
	oreCluster, siphonOre                        int
	irisSightRadius                              int // cached effective radius, not a second sight pass
	started                                      bool
	paidFoundation, consumedBuilder              bool
	paidBuildCost, fieldFailures                 int
	growth, until, haste, lastHit, fury, expires int
	dest                                         vec
	nextShield                                   int
	partner                                      int // exact pair, reciprocal and never reassigned
	coverReserve, coverSpentAt                   int // Standard Scarab only; separate from health
	rally                                        producerRally
	nextOrders                                   []pendingOrder
	Entity
	spec                       Spec
	ord                        order
	cargo, work, cooldown      int
	autoFocus, focusUntil      int // Server-only preference, never a movement target.
	delivered, receiver        int
	returnTrip                 cargoTrip
	marching                   bool
	contactPoint               vec
	contactRadius              float64
	contactReady               bool
	lineEngage                 int // transient Standard assault contact, local to this battle frame
	lineFlank                  vec // optional pre-movement side waypoint around a known own frontline
	guardSeed, guardTarget     int
	guardPoint                 vec
	guardFireRange             float64
	guardCanFire               bool
	miners                     [9]uint8
	blocked, blockedUntil      int
	buildHP, buildShield       float64
	queue                      []training
	candidate, claim, presence int
	rich                       bool
	slowUntil                  int
	still                      int
}
type hit struct {
	source, target    *actor
	damage, slowUntil int
}

type seenDeath struct {
	id       int
	audience uint16
}

type Game struct {
	broodChildren    map[int][]*actor
	iris             irisEconomy
	standard         bool
	buildPlans       map[int]*buildPlan
	dismantles       map[int]int
	nextBuildPlan    int
	zones            []residue
	hasBastion       bool
	deaths           []seenDeath
	hits             []hit
	solids           []*actor
	world            world
	players          []*playerState
	byPlayer         [9]*playerState
	actors           []*actor
	byID             map[int]*actor
	tick, end        int
	nextID           [9]uint32
	guidePosts       [9][]vec
	localBuildAt     [9]int
	localBuildThreat [9]bool
	pathPlans        int
	pathRetryDelay   int
	depotPlans       int
	nextEvent        [9]int
	teamSight        [9][]byte
	winner           int
	reason           string
	over             bool
	seed             uint64
	mode, objective  string
	equalRelayPoints int
	deposits         []Objective
	publicTerrain    string // immutable authored ground before any dynamic changes
	depositActors    []int
	depositIndex     map[int]int
	depositPoints    map[vec]int
	baseSites        []Objective
	stations         []*actor
	spaceBuckets     [bucketsPerSide * bucketsPerSide][]*actor
	grid             pathGrid
}

func New(cfg Config) *Game {
	if cfg.Objective == "elimination" {
		cfg.Minutes = 0
	} else {
		cfg.Objective = "control"
		if cfg.Minutes != 10 && cfg.Minutes != 15 && cfg.Minutes != 20 {
			cfg.Minutes = 15
		}
	}
	if cfg.Mode != "teams" {
		cfg.Mode = "ffa"
	}
	active := 0
	var seen [9]bool
	var teams [3]int
	for _, p := range cfg.Players {
		if p.ID >= 1 && p.ID <= 8 && !seen[p.ID] {
			seen[p.ID] = true
			active++
			if p.Team == 1 || p.Team == 2 {
				teams[p.Team]++
			}
		}
	}
	// Normalize the historical default before Standard map admission.
	authored, authoredPilot := authoredBoard(cfg.Map)
	authoredPilot = authoredPilot && cfg.Expanded
	if cfg.Map != "delta" && !fixedBoard(cfg.Map) && !authoredPilot {
		cfg.Map = ringMap
	}
	startProblem := classicMapStartProblem
	if cfg.Expanded {
		startProblem = MapStartProblem
	}
	if startProblem(cfg.Map, cfg.Mode, cfg.Objective, active, teams[1], teams[2]) != "" {
		return nil
	}
	damsPilot := cfg.Expanded && cfg.Map == damsMap
	quarryPilot := cfg.Expanded && cfg.Map == quarryMap
	reservoirPilot := cfg.Expanded && cfg.Map == reservoirMap
	deltaPilot := cfg.Expanded && cfg.Map == "delta"
	ringPilot := cfg.Expanded && cfg.Map == ringMap
	staticPilot := damsPilot || quarryPilot || reservoirPilot || deltaPilot || ringPilot || authoredPilot
	size := worldSizeFor(active)
	// A separate seed bit changes which axis the flank stations occupy.
	// Opposite starts still see the same geography under a 180° rotation.
	axis := int((uint64(cfg.Seed) >> 9) & 3)
	layout := mapOf(cfg.Map, size, axis)
	var w world
	if authoredPilot {
		size = authored.size()
		w = authoredWorld(authored)
		layout = authored.layout()
	} else if damsPilot {
		size = damsStandardSize
		w = damsStandardWorld()
		layout = damsStandardLayout()
	} else if quarryPilot {
		size = quarryStandardSize
		w = quarryStandardWorld()
		w.quarryElevation() // fixed authored 77→154 Standard geometry only
		layout = quarryStandardLayout()
	} else if reservoirPilot {
		size = reservoirStandardSize
		w = reservoirStandardWorld()
		layout = reservoirStandardLayout()
	} else if deltaPilot {
		size = deltaStandardSize
		w = deltaStandardWorld()
		layout = deltaStandardLayout()
	} else if ringPilot {
		size = ringStandardSize
		w = ringStandardWorld()
		layout = ringStandardLayout()
	} else {
		w = newWorld(cfg.Map, size, axis)
	}
	if staticPilot && !quarryPilot && !authoredPilot {
		w.installContact(cfg.Map)
	}
	if ringPilot {
		w.ringContactElevation()
	}
	g := &Game{world: w, standard: staticPilot, byID: make(map[int]*actor), seed: uint64(cfg.Seed),
		end: cfg.Minutes * 60 * Hz, mode: cfg.Mode, objective: cfg.Objective, equalRelayPoints: layout.equalRelayPoints}
	for _, p := range cfg.Players {
		if p.ID < 1 || p.ID > 8 || g.byPlayer[p.ID] != nil {
			continue
		}
		if cfg.Mode != "teams" || p.Team < 1 || p.Team > 2 {
			p.Team = p.ID
		}
		switch p.Faction {
		case BastionFaction:
			g.hasBastion = true
		case "prism", "drift", "forge":
		default:
			p.Faction = "forge"
		}
		a := &playerState{Player: p, ore: startOre, memory: make([]byte, size*size), lastPing: -50}
		g.players = append(g.players, a)
		g.byPlayer[a.ID] = a
		if g.teamSight[p.Team] == nil {
			g.teamSight[p.Team] = make([]byte, size*size)
		}
	}

	middle := g.world.middle()
	if authoredPilot {
		g.addAuthoredResources(authored)
		if cfg.Objective == "control" {
			for _, q := range layout.objectives {
				g.stations = append(g.stations, g.createAt(0, "relay", q, true))
			}
		}
	} else if damsPilot {
		g.addDamsStandardResources()
		if cfg.Objective == "control" {
			for _, q := range layout.objectives {
				g.stations = append(g.stations, g.createAt(0, "relay", q, true))
			}
		}
	} else if quarryPilot {
		g.addQuarryStandardResources()
		for _, pos := range layout.objectives {
			g.stations = append(g.stations, g.createAt(0, "relay", pos, true))
		}
	} else if reservoirPilot {
		g.addReservoirStandardResources()
		if cfg.Objective == "control" {
			for _, q := range layout.objectives {
				g.stations = append(g.stations, g.createAt(0, "relay", q, true))
			}
		}
	} else if deltaPilot {
		g.addDeltaStandardResources()
		// Delta retains the neutral relay actors in elimination, without
		// capture/scoring/timer, as on the previous board.
		for _, q := range layout.objectives {
			g.stations = append(g.stations, g.createAt(0, "relay", q, true))
		}
	} else if ringPilot {
		g.addRingStandardResources()
		// The original central capture opens the four shutters even in
		// elimination. No score goal or timer is introduced in that mode.
		for _, q := range layout.objectives {
			g.stations = append(g.stations, g.createAt(0, "relay", q, true))
		}
	} else if fixedBoard(cfg.Map) {
		g.addFixedResources(cfg.Map)
		if layout.equalRelayPoints == 0 || cfg.Objective == "control" {
			for _, pos := range layout.objectives {
				g.stations = append(g.stations, g.createAt(0, "relay", pos, true))
			}
		}
	} else {
		// Deposit coordinates are public, including those near vacant starts;
		// observing this static list can never identify occupied positions.
		for _, h := range g.world.starts {
			for j, pos := range homeOreAt(h, middle, cfg.Map) {
				n := layout.localOre
				if j == 1 {
					n = layout.spareOre
				}
				g.addDeposit(pos, n, false)
			}
		}
		n := 600
		if cfg.Map == "delta" {
			n = 560
		}
		for _, h := range g.world.starts {
			g.addDeposit(midfieldOre(h, middle, cfg.Map), n, false)
		}
		for _, pos := range layout.objectives {
			g.stations = append(g.stations, g.createAt(0, "relay", pos, true))
		}
		for i := 0; i < layout.coreCount; i++ {
			phase := 1.
			if cfg.Map == "ring" {
				phase = .5
			} // keep both diagonal paths and initially closed axial shutters clear
			a := (float64(2*i) + phase) * math.Pi / float64(layout.coreCount)
			pos := middle.add(vec{math.Cos(a), math.Sin(a)}.scale(layout.centerRadius))
			g.addDeposit(pos, layout.coreOre, cfg.Map == "delta")
		}
	}

	if cfg.Expanded && !staticPilot {
		g.standard = true
		g.expandBoard(cfg.Map)
		middle = g.world.middle()
	}
	if g.standard {
		g.publicTerrain = string(g.world.terrain)
		g.bindPublicDeposits()
	}
	rotation := int(g.seed & 7)
	humans := 0
	for _, p := range g.players {
		if !p.Bot {
			humans++
		}
	}
	botNumber := 0
	var fixedUsed [3]int
	for i, p := range g.players {
		slot := (rotation + (i*8+len(g.players)/2)/len(g.players)) % 8
		if staticPilot {
			used := 0
			if cfg.Mode == "teams" {
				used = fixedUsed[p.Team]
				fixedUsed[p.Team]++
			}
			switch {
			case authoredPilot:
				slot = authoredSlot(authored, cfg.Mode, len(g.players), i, p.Team, used, rotation)
			case damsPilot:
				slot = damsStandardSlot(cfg.Mode, len(g.players), i, p.Team, used, rotation)
			case quarryPilot:
				slot = quarryStandardSlot(cfg.Mode, len(g.players), i, p.Team, used, rotation)
			case reservoirPilot:
				slot = reservoirStandardSlot(cfg.Mode, len(g.players), i, p.Team, used, rotation)
			case deltaPilot:
				slot = deltaStandardSlot(cfg.Mode, len(g.players), i, p.Team, used, rotation)
			case ringPilot:
				slot = ringStandardSlot(cfg.Mode, len(g.players), i, p.Team, used, rotation)
			}
		} else if cfg.Map == reservoirMap && (cfg.Mode != "teams" || len(g.players) == 2) {
			slot = [4]int{0, 3, 1, 2}[i] ^ (rotation & 3)
		} else if g.world.fixedStarts > 0 {
			n := g.world.fixedStarts / 2
			side := (p.Team - 1) ^ (rotation & 1)
			row := (fixedUsed[p.Team] + ((rotation >> 1) & 1)) % n
			slot = side*n + row
			fixedUsed[p.Team]++
		}
		h := g.world.starts[slot]
		p.home = h
		in := middle.sub(h).unit()
		side := vec{-in.y, in.x}
		p.hq = g.createAt(p.ID, "hq", h, true).ID
		for j := 0; j < 3; j++ {
			ideal := h.add(in.scale(1.95)).add(side.scale(float64(j-1) * .86))
			w := g.createAt(p.ID, "worker", g.freeSpot(ideal, "worker", 0, false), true)
			if o := g.nearestOre(w, false); o != nil {
				w.ord = order{kind: "mine", target: o.ID}
			}
		}
		p.bot.init(g.seed, p.ID)
		p.bot.training = humans == 1
		if p.Bot {
			// A solo introductory duel always gets the gentler default. In
			// larger rooms, vary styles by seed, not by player ID or faction.
			if !(p.bot.training && len(g.players) == 2) {
				p.bot.strategy = botProfiles[(int((g.seed>>3)&3)+botNumber)%len(botProfiles)]
			}
			botNumber++
		}
	}
	g.reveal()
	g.startIrisEconomy()
	g.startBastionBrood()
	return g
}

func (g *Game) addDeposit(target vec, ore int, rich bool) {
	p := snapToGround(&g.world, target, .72)
	e := g.createAt(0, "ore", p, true)
	e.HP, e.MaxHP, e.rich = ore, ore, rich
	if g.publicTerrain != "" {
		g.depositIndex[e.ID] = len(g.deposits)
		g.depositPoints[vec{wirePos(p.x), wirePos(p.y)}] = len(g.deposits)
		g.depositActors = append(g.depositActors, e.ID)
	}
	g.deposits = append(g.deposits, Objective{X: wirePos(p.x), Y: wirePos(p.y)})
}

// actorSpec adds the live actor overrides to the order/price specification.
func (g *Game) actorSpec(owner *playerState, kind string) Spec { return g.spec(owner, kind) }

func (g *Game) createAt(owner int, kind string, p vec, complete bool) *actor {
	s := g.actorSpec(g.byPlayer[owner], kind)
	id := g.newID(owner)
	hp, shield, build := s.HP, s.Shield, 1.
	if !complete {
		hp = max(1, s.HP/5)
		if p := g.byPlayer[owner]; g.standard && p != nil && p.Faction == "prism" && s.Speed == 0 {
			shield = s.Shield / 5
		}
		build = 0
	}
	e := &actor{Entity: Entity{ID: id, Owner: owner, Kind: kind, X: p.x, Y: p.y, Shield: shield, HP: hp, MaxHP: s.HP, Build: build}, spec: s}
	if g.standard {
		e.MaxShield = s.Shield
		if kind == bastionShield && isBastion(g.byPlayer[owner]) {
			e.coverReserve = bastionReserveMax
		}
	}
	if g.standard && kind == "node" && complete {
		e.rootReadyAt = g.tick
	}
	g.actors = append(g.actors, e)
	g.byID[e.ID] = e
	if len(g.iris.pending) > 0 {
		g.wakeSiphonsNear(p, p)
	}
	if s.Speed <= 0 && kind != "relay" && !broodBody(e) {
		g.grid.dirty = true
		g.solids = append(g.solids, e)
	}
	return e
}

// IDs are stable and non-sequential to avoid telling clients how many actors
// spawned in fog via gaps in its own IDs. The permutation never reuses IDs.
func (g *Game) newID(owner int) int {
	g.nextID[owner]++
	x := uint32(owner)*0x01000000 + g.nextID[owner]
	for {
		x ^= uint32(g.seed>>32) ^ uint32(g.seed) ^ 0x9e3779b9
		x ^= x >> 16
		x *= 0x7feb352d
		x ^= x >> 15
		x *= 0x846ca68b
		x ^= x >> 16
		if x != 0 && x < 0x80000000 {
			return int(x)
		}
	}
}
func (g *Game) Ended() bool { return g.over }
func (g *Game) team(owner int) int {
	if owner >= 1 && owner <= 8 {
		if p := g.byPlayer[owner]; p != nil {
			return p.Team
		}
	}
	return 0
}
func (g *Game) owns(p *playerState, e *actor) bool { return e != nil && e.Owner == p.ID }
func (g *Game) enemy(e, f *actor) bool {
	return e.Owner > 0 && f.Owner > 0 && g.team(e.Owner) != g.team(f.Owner)
}
func (g *Game) alive(id int) *actor {
	a := g.byID[id]
	if a != nil && a.HP > 0 {
		return a
	}
	return nil
}
func (g *Game) supplyLimit() int {
	if g.standard {
		return maxCap
	}
	return classicCap
}

func providedCap(kind string) int {
	switch kind {
	case "hq":
		return 12
	case "depot":
		return 8
	}
	return 0
}

func (g *Game) used(owner int) (used, cap int) {
	for _, e := range g.actors {
		if e.HP <= 0 || e.Owner != owner {
			continue
		}
		if e.assemblyYard == 0 { // the paid queue already holds the field hull’s supply
			used += e.spec.Pop
			if e.Kind == cocoonKind && e.broodProject.id > 0 {
				used += g.spec(g.byPlayer[owner], e.broodProject.kind).Pop
			}
		}
		if e.Build >= 1 {
			cap += g.actorProvidedCap(e)
			for _, q := range e.queue {
				used += g.spec(g.byPlayer[owner], q.kind).Pop
			}
		}
	}
	return used, min(g.supplyLimit(), cap)
}

func (g *Game) Step() {
	if g.over {
		return
	}
	g.tick++
	g.pathPlans, g.depotPlans = 0, 0
	g.deaths = g.deaths[:0]
	for _, p := range g.players {
		if p.Bot && !p.out && (g.tick+p.bot.phase)%12 == 0 {
			if g.objective == SkirmishObjective && g.mode == "teams" {
				g.teamArenaBotStep(p)
			} else {
				g.botStep(p)
			}
		}
	}
	g.fillBuckets()
	g.countMiners()
	g.captureGuidePosts()
	if g.objective != SkirmishObjective {
		g.stepSites()
		g.stepZones()
	}
	active := g.actors
	// Make contact choices from the shared, pre-movement frame. Actors
	// moved earlier in the slice cannot disclose a new point or get a head start.
	for _, e := range active {
		if e.HP <= 0 || e.spec.Speed <= 0 || e.Build < 1 {
			continue
		}
		if e.expires > 0 && g.tick >= e.expires {
			e.HP = 0
			continue
		}
		beforeShield := e.Shield
		e.recharge(g.tick)
		if e.Shield > beforeShield {
			g.emitSupport("support-shield-self", nil, e)
		}
		g.advancePlanned(e)
		if e.ord.kind == "assault" && e.spec.Damage > 0 {
			if e.Kind != "suppressor" {
				g.prepareAssault(e)
			} else if g.standard {
				g.prepareSuppressorAssault(e)
			}
		}
	}
	if g.standard {
		g.prepareAssaultFollowers(active)
		g.prepareIdleGuards(active)
	}
	for _, e := range active {
		if e.HP <= 0 || e.Owner == 0 {
			continue
		}
		if e.Build < 1 {
			before := pos(e)
			g.moveAssemblyHull(e)
			if e.assemblyYard != 0 && len(g.iris.pending) > 0 && before != pos(e) {
				g.wakeSiphonsMoved(e, before, pos(e), false)
			}
			continue
		}
		if e.cooldown > 0 {
			e.cooldown--
		}
		switch {
		case e.spec.Speed > 0:
			e.marching = e.ord.kind == "move" || e.ord.kind == "patrol"
			before := pos(e)
			g.stepUnit(e)
			if len(g.iris.pending) > 0 && before != pos(e) {
				g.wakeSiphonsMoved(e, before, pos(e), false)
			}
			if e.Kind == "observer" || e.Kind == "guide" || e.Kind == "bulwark" || e.Kind == "suppressor" {
				// In Standard, an assaulting suppressor may deliberately stop
				// at a visible firing position. Keep ordinary marching, and
				// a blocked march without a contact, from preparing its gun.
				siegeMarch := e.Kind == "suppressor" && (e.marching ||
					e.ord.kind == "assault" && (!g.standard || !e.contactReady))
				if pos(e).sub(before).len2() < 1e-8 && !siegeMarch {
					e.still = min(e.still+1, 2*Hz)
				} else {
					e.still = 0
				}
			}
		case e.Kind == siphonKind:
			g.extractSiphon(e)
		case e.Kind == "hq" && g.broodRace(g.byPlayer[e.Owner]):
			g.stepBrood(e)
		case broodBody(e):
			g.stepBroodBody(e)
		case len(e.queue) > 0 && e.Morph == 0 && !e.Moving:
			g.stepTraining(e)
		}
	}
	// Evaluate every shot from the same post-movement positions. Acting on
	// contacts during movement let the last of two approaching scouts shoot
	// a tick earlier solely because its owner was later in the roster.
	g.fillBuckets()
	g.refreshSight()
	for _, e := range active {
		if e.HP <= 0 || e.spec.Damage <= 0 || e.Build < 1 || e.cooldown > 0 || e.marching || e.Moving || e.Morph > 0 {
			continue
		}
		switch e.ord.kind {
		case "attack":
			t := g.alive(e.ord.target)
			if g.canSee(g.byPlayer[e.Owner], t) && g.canFireAt(e, t) {
				g.fire(e, t)
			}
		case "assault":
			t := g.alive(e.ord.watch)
			if g.canSee(g.byPlayer[e.Owner], t) && g.canFireAt(e, t) {
				g.fire(e, t)
			} else {
				g.idleFire(e)
			}
		case "", "hold":
			g.idleFire(e)
		}
	}
	g.applyHits()
	irisBuild := g.irisConstructionSnapshot()
	for _, e := range g.actors {
		if e.HP > 0 && e.Owner > 0 {
			if e.Build < 1 {
				if e.assemblyYard != 0 {
					continue
				}
				power := 1.0
				if g.irisConstructionSite(e) {
					power = irisBuild[e.Owner].share()
				}
				g.stepBuildWithPower(e, power)
			} else {
				g.rechargeBuilding(e)
				g.regenerateOrgan(e)
				if g.standard && e.Kind == bastionShield {
					g.rechargeBastionReserve(e)
				}
			}
		}
	}
	g.removeDead()
	g.stepTechnologies()
	g.stepRepairs()
	g.stepReserve()
	g.reveal()
	if g.objective != SkirmishObjective {
		g.botCheckHomeContacts()
	}
	for _, e := range g.stations {
		g.capture(e)
	}
	// Resolve every claim against the same physical terrain, then open
	// shortcuts. In particular station order cannot affect line of sight.
	if len(g.stations) > 0 && g.stations[0].Owner != 0 && g.world.openPasses() {
		if len(g.iris.pending) > 0 {
			g.iris.dirty = true
		}
		g.grid.dirty = true
		g.reveal()
	}
	if g.objective == "control" && g.tick%Hz == 0 {
		g.scoreRelays()
	}
	g.decide()
	for _, p := range g.players {
		g.pruneSupportEvents(p)
		for len(p.events) > 0 && g.tick-p.events[0].Tick > viewReportTicks {
			p.events = p.events[1:]
		}
	}
}

// A one-time chance to restart production, never a free unit or a cap bypass.
// Reserves are not mined ore. If a normal recovery happens the clock resets.
func (g *Game) stepReserve() {
	var hasWorker, queuedWorker [9]bool
	for _, u := range g.actors {
		if u.Kind == "worker" && u.HP > 0 {
			hasWorker[u.Owner] = true
		} else if g.standard && u.Kind == "hq" && u.HP > 0 && u.Build >= 1 && !u.Moving && u.Morph == 0 {
			// Paid ordinary worker orders may be held in any ready own HQ,
			// including a secondary expansion blocked at its release gate.
			for _, q := range u.queue {
				if q.kind == "worker" {
					queuedWorker[u.Owner] = true
					break
				}
			}
		}
	}
	cost := g.spec(nil, "worker").Cost
	for _, p := range g.players {
		if p.out || p.reserveGrant > 0 {
			continue
		}
		hq := g.alive(p.hq)
		if hq == nil || p.ore >= cost || hasWorker[p.ID] {
			p.reserveTicks = 0
			continue
		}
		queued := g.broodRace(p) && g.broodWorkerPending(p.ID)
		if g.standard {
			queued = queued || queuedWorker[p.ID]
		} else {
			// Historical Classic checks only the designated HQ.
			for _, q := range hq.queue {
				if q.kind == "worker" {
					queued = true
					break
				}
			}
		}
		if queued {
			p.reserveTicks = 0
			continue
		}
		p.reserveTicks++
		if p.reserveTicks >= reserveWait {
			p.reserveGrant = cost - p.ore
			p.reserveAt = g.tick
			p.ore = cost
			p.reserveTicks = 0
			g.emit("reserve", "Штаб: резерв на рабочего", pos(hq), 0, hq.ID, 1<<p.ID)
		}
	}
}

func (g *Game) removeDead() {
	if g.objective != SkirmishObjective {
		g.checkBases()
	}
	g.reconcileBrood()
	n := 0
	for _, e := range g.actors {
		if e.HP <= 0 {
			g.discardDeadAssembly(e)
			if e.Kind == "yard" && e.Mod == "flesh" && e.Owner > 0 {
				g.refreshFlesh(g.byPlayer[e.Owner])
			}
			if e.spec.Speed <= 0 && !broodBody(e) {
				g.grid.dirty = true
			}
			if len(g.iris.pending) > 0 {
				g.wakeSiphonsNear(pos(e), pos(e))
			}
			delete(g.byID, e.ID)
			continue
		}
		g.actors[n] = e
		n++
	}
	clear(g.actors[n:])
	g.actors = g.actors[:n]
	if g.grid.dirty {
		n = 0
		for _, e := range g.solids {
			if e.HP > 0 {
				g.solids[n] = e
				n++
			}
		}
		clear(g.solids[n:])
		g.solids = g.solids[:n]
	}

	if g.standard {
		g.sweepBuildPlans()
		g.sweepDismantles()
	}
}
func (g *Game) eliminate(p *playerState) {
	if p.out {
		return
	}
	p.out = true
	g.emit("loss", "Все здания потеряны: вы выбыли", p.home, 0, 0, uint16(1<<p.ID))
	for _, e := range g.actors {
		if e.Owner != p.ID {
			continue
		}
		if e.Kind == "relay" {
			e.Owner = 0
			e.claim = 0
			e.candidate = 0
			e.presence = 0
			continue
		}
		e.HP = 0
		if e.spec.Speed <= 0 && !broodBody(e) {
			g.grid.dirty = true
		}
	}
}
func (g *Game) decide() {
	if g.objective == SkirmishObjective {
		g.decideArena()
		return
	}
	var living [9]bool
	var count, winner int
	for _, p := range g.players {
		if !p.out && !living[p.Team] {
			living[p.Team] = true
			count++
			winner = p.Team
		}
	}
	if count == 0 && len(g.players) > 0 {
		if g.standard {
			g.finish(0, "Ничья: все здания уничтожены")
		} else {
			g.finish(0, "Ничья: все штабы потеряны")
		}
		return
	}
	if count <= 1 && len(g.players) >= 2 {
		if g.standard {
			g.finish(winner, "Последняя сторона со зданиями")
		} else {
			g.finish(winner, "Последний действующий штаб")
		}
		return
	}
	if g.objective == "elimination" {
		return
	}
	var score [9]int
	for _, p := range g.players {
		score[p.Team] += p.score
	}
	top := -1
	winner = 0
	for t, l := range living {
		if !l {
			continue
		}
		if score[t] > top {
			top = score[t]
			winner = t
		} else if score[t] == top {
			winner = 0
		}
	}
	if top >= relayGoal && winner != 0 {
		g.finish(winner, "Победа по очкам ретрансляторов")
	} else if g.end > 0 && g.tick >= g.end {
		if winner == 0 {
			g.finish(0, "Время вышло: равный счёт")
		} else {
			g.finish(winner, "Время вышло: преимущество по очкам")
		}
	}
}
func (g *Game) finish(winner int, reason string) { g.over = true; g.winner = winner; g.reason = reason }

func (g *Game) capture(e *actor) {
	posE := pos(e)
	var activeTeam, holder int
	for _, u := range g.actors {
		if u.Kind == "worker" || u.assemblyYard != 0 || u.HP <= 0 || u.spec.Damage == 0 || u.spec.Speed <= 0 || u.Owner == 0 {
			continue
		}
		if pos(u).sub(posE).len2() > captureRadius*captureRadius || !g.world.clearRay(g.world.cell(pos(u)), g.world.cell(posE)) {
			continue
		}
		team := g.team(u.Owner)
		if activeTeam != 0 && activeTeam != team {
			activeTeam = -1
			break
		}
		if activeTeam == 0 {
			activeTeam = team
			holder = u.Owner
		}
	}
	e.presence = activeTeam
	ownerTeam := g.team(e.Owner)
	if activeTeam <= 0 || activeTeam == ownerTeam {
		e.claim = max(0, e.claim-2)
		if e.claim == 0 {
			e.candidate = 0
		}
	} else {
		if activeTeam != e.candidate {
			e.claim = 0
			e.candidate = activeTeam
		}
		e.claim++
		ticks := captureTicks
		if e.Owner != 0 {
			ticks = stealTicks
		}
		if e.claim >= ticks {
			e.Owner = holder
			e.claim = 0
			e.candidate = 0
			g.emit("capture", "Ретранслятор захвачен", posE, 0, e.ID, g.audienceAt(posE)|(1<<holder))
		}
	}
}
func (g *Game) scoreRelays() {
	var side [9]int
	sec := g.tick / Hz
	for i, e := range g.stations {
		if e.Owner == 0 || e.presence != g.team(e.Owner) {
			continue
		}
		points := 1
		if g.equalRelayPoints > 0 {
			points = g.equalRelayPoints
		} else if i == 0 {
			points = 2
		} else {
			side[e.presence]++
			if side[e.presence] > 1 && sec%2 != 0 {
				points = 0
			}
		}
		g.byPlayer[e.Owner].score += points
	}
}

func (g *Game) stepTraining(e *actor) {
	if g.stepMovingAssembly(e) {
		return
	}
	q := &e.queue[0]
	if e.Mod == "flesh" && q.kind == "heavy" && g.tick%5 == 0 {
		return
	}
	q.done++
	if e.Mod == "line" && g.tick%4 == 0 {
		q.done++
	}
	if len(e.queue) > 1 && ((e.Mod == "mother" && q.kind == "worker" && e.queue[1].kind == "worker") || (e.Mod == "hatch" && q.kind != "heavy" && e.queue[1].kind != "heavy")) {
		e.queue[1].done = min(e.queue[1].ticks-1, e.queue[1].done+1)
	}
	if q.done < q.ticks {
		return
	}
	q.done = q.ticks
	if !g.hasReleaseCapacity(e.Owner, q.kind) {
		return
	}
	// Spawn towards the map interior relative to home, not globally south.
	// An absolute offset shortened reinforcements on one side at every start.
	inward := g.world.middle().sub(g.byPlayer[e.Owner].home).unit()
	if q.kind == bastionPair {
		if g.releaseBastionPair(e, inward) {
			e.queue[0] = training{}
			e.queue = e.queue[1:]
		}
		return
	}
	exit := e
	if q.kind != "worker" && g.byPlayer[e.Owner].Faction == "prism" {
		for _, b := range g.solids {
			if b.Owner == e.Owner && b.Mod == "gate" && (g.standard && g.liveIrisLink(b) || !g.standard && b.Linked) && b.HP > 0 && b.Build >= 1 {
				exit = b
				break
			}
		}
	}
	p := g.freeSpotRelative(pos(exit).add(inward.scale(exit.spec.Radius+.65)), q.kind, exit.ID, true, inward)
	if g.world.cell(p) < 0 {
		return
	}
	u := g.createAt(e.Owner, q.kind, p, true)
	pstate := g.byPlayer[e.Owner]
	pstate.made++
	if e.Mod == "armor" {
		u.MaxHP += u.MaxHP / 8
		u.HP = u.MaxHP
	}
	if e.Mod == "flesh" && u.Kind == "heavy" {
		u.MaxHP += u.MaxHP / 4
		u.HP = u.MaxHP
	}
	g.initialProductionOrder(e, u)
	g.emit("ready", u.spec.Name+": готово", p, 0, u.ID, 1<<e.Owner)
	e.queue[0] = training{}
	e.queue = e.queue[1:]
}

// Individual construction-phase fixture helper. Normal Step uses one shared
// snapshot so actor ordering cannot change a seat’s allocation mid-tick.
func (g *Game) stepBuild(e *actor) {
	power := 1.0
	if g.irisConstructionSite(e) {
		power = g.irisConstructionSnapshot()[e.Owner].share()
	}
	g.stepBuildWithPower(e, power)
}

func (g *Game) stepBuildWithPower(e *actor, power float64) {
	workers := 0
	for _, u := range g.actors {
		if u.HP <= 0 || u.Kind != "worker" || u.Owner != e.Owner || u.ord.kind != "build" || u.ord.target != e.ID {
			continue
		}
		if distance(pos(u), pos(e)) <= interactionRange(u, e)+.13 {
			if g.standard && g.byPlayer[u.Owner].Faction == "forge" {
				u.ord.buildEngaged = true
			}
			workers++
		}
	}
	workers = g.startSite(e, workers)
	if workers == 0 || power == 0 {
		return
	}
	weights := [4]float64{0, 1, 1.65, 2.1}
	rate := weights[min(3, workers)]
	if !g.standard && e.Kind == "tower" && g.localDefenceBuild(e) {
		rate *= homeTowerWorkRate
	}
	// Standard has no emergency home-defence multiplier. Classic retains
	// the historical rule. Iris power only reduces the ordinary rate.
	rate *= power
	delta := math.Min(1-e.Build, rate/(e.spec.Seconds*Hz))
	e.Build = min(1., e.Build+delta)
	e.buildHP += delta * float64(e.MaxHP-e.MaxHP/5)
	if whole := int(e.buildHP + 1e-8); whole > 0 {
		e.HP = min(e.MaxHP, e.HP+whole)
		e.buildHP -= float64(whole)
	}
	if g.prismBuilding(e) {
		e.buildShield += delta * float64(e.spec.Shield-e.spec.Shield/5)
		if whole := int(e.buildShield + 1e-8); whole > 0 {
			e.Shield = min(e.spec.Shield, e.Shield+whole)
			e.buildShield -= float64(whole)
		}
	}
	if e.Build >= 1-1e-8 {
		e.Build = 1
		if g.standard && e.Kind == "node" {
			e.rootReadyAt = g.tick
		}
		if e.Kind == "hq" {
			g.irisHQReady(e, false)
		}
		if len(g.iris.pending) > 0 {
			g.wakeSiphonsNear(pos(e), pos(e))
		}
		g.emit("built", e.spec.Name+": построено", pos(e), 0, e.ID, 1<<e.Owner)
		for _, u := range g.actors {
			if u.HP > 0 && u.ord.kind == "build" && u.ord.target == e.ID {
				u.ord = order{}
				u.fieldFailures = 0
				// An explicitly queued route runs after a finite build. Automatic
				// mining is the fallback only when the player left no later command.
				if len(u.nextOrders) > 0 {
					continue
				}
				if o := g.nearestAutomaticOre(u); o != nil {
					u.ord = order{kind: "mine", target: o.ID}
				}
			}
		}
	}
}

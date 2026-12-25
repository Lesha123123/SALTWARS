package sim

import "testing"

func fxFixture(t *testing.T, race string) (*Game, *playerState, *actor, vec) {
	t.Helper()
	g := New(Config{Seed: 17, Expanded: true, Map: "dams", Mode: "ffa", Objective: "elimination", Players: []Player{{ID: 1, Team: 1, Faction: race}, {ID: 2, Team: 2, Faction: "forge"}}})
	q := g.world.middle().add(vec{11, 8})
	fixtureOpenPatch(g, q, 10)
	p := g.byPlayer[1]
	w := firstActor(g, 1, "worker")
	w.X = q.x + 1.5
	w.Y = q.y
	g.reveal()
	return g, p, w, q
}
func fxCount(g *Game, viewer int, kind string, from, target int) int {
	g.pruneSupportEvents(g.byPlayer[viewer])
	n := 0
	for _, e := range g.View(viewer).Events {
		if e.Kind == kind && e.From == from && e.Target == target {
			n++
		}
	}
	return n
}
func TestSupportFeedbackActualFields(t *testing.T) {
	for _, tc := range []struct{ race, kind string }{{"forge", "support-repair"}, {"prism", "support-shield"}, {"drift", "support-haste"}} {
		t.Run(tc.race, func(t *testing.T) {
			g, p, u, q := fxFixture(t, tc.race)
			b := g.createAt(1, "node", q, true)
			g.tick = Hz
			g.reveal()
			// Full HP and full shields cannot claim a transfer.
			u.HP = u.MaxHP
			u.Shield = u.spec.Shield
			g.stepSites()
			// A real haste refresh applies even to a unit at full health.
			if tc.race == "drift" {
				if fxCount(g, 1, tc.kind, b.ID, u.ID) != 1 {
					t.Fatal("missing actual haste")
				}
			} else if fxCount(g, 1, tc.kind, b.ID, u.ID) != 0 {
				t.Fatal("full stat transfer")
			}
			p.supportEvents = nil
			u.HP -= 15
			u.Shield = 0
			u.nextShield = 0
			g.tick += Hz
			g.stepSites()
			if fxCount(g, 1, tc.kind, b.ID, u.ID) != 1 {
				t.Fatal("actual field did not identify source")
			}
			if fxCount(g, 2, tc.kind, b.ID, u.ID) != 0 {
				t.Fatal("foreign hidden source")
			}
			g.stepSites()
			if fxCount(g, 1, tc.kind, b.ID, u.ID) != 1 {
				t.Fatal("duplicate refresh")
			}
			u.X = q.x + 5
			g.pruneSupportEvents(p)
			if fxCount(g, 1, tc.kind, b.ID, u.ID) != 0 {
				t.Fatal("left field")
			}
			u.X = q.x + 2.6
			p.supportEvents = nil
			u.HP -= 15
			u.Shield = 0
			g.tick += Hz
			if tc.race == "drift" {
				b.Moving = true
				b.dest = q.add(vec{0, 3})
				g.stepSites()
				if !b.Moving {
					t.Fatal("moving fixture")
				}
			} else {
				b.Build = .5
				g.stepSites()
			}
			if fxCount(g, 1, tc.kind, b.ID, u.ID) != 0 {
				t.Fatal("inactive site")
			}
		})
	}
}
func TestSupportFeedbackActualRepairAndSelfRegen(t *testing.T) {
	g, p, u, q := fxFixture(t, "forge")
	rep := g.createAt(1, "repairer", q, true)
	u.HP = u.MaxHP - 12
	rep.ord = order{kind: "support", target: u.ID}
	g.tick = Hz
	p.ore = 0
	g.stepRepairs()
	if fxCount(g, 1, "support-repair", rep.ID, u.ID) != 0 || u.HP != u.MaxHP-12 {
		t.Fatal("unpaid repair")
	}
	p.ore = 1
	g.stepRepairs()
	if fxCount(g, 1, "support-repair", rep.ID, u.ID) != 1 || u.HP != u.MaxHP-8 || p.ore != 0 {
		t.Fatal("paid repair")
	}
	// An unrelated stat change does not invent a support event.
	p.supportEvents = nil
	u.HP++
	if fxCount(g, 1, "support-repair", rep.ID, u.ID) != 0 {
		t.Fatal("unrelated hp gain")
	}
	g, p, u, q = fxFixture(t, "prism")
	u.Shield = 0
	u.nextShield = 0
	g.Step()
	if fxCount(g, 1, "support-shield-self", 0, u.ID) != 1 || u.Shield <= 0 {
		t.Fatal("natural unit shield")
	}
	b := g.createAt(1, "node", q, true)
	b.Shield = 0
	b.nextShield = 0
	g.rechargeBuilding(b)
	if fxCount(g, 1, "support-shield-self", 0, b.ID) != 1 {
		t.Fatal("natural building shield emitted link or no event")
	}
}
func TestSupportFeedbackSourcePriorityAndSimultaneousGain(t *testing.T) {
	g, p, u, q := fxFixture(t, "prism")
	linked := g.createAt(1, "depot", q.add(vec{0, 2}), true)
	b := g.createAt(1, "node", q, true)
	u.Shield = 0
	u.nextShield = 0
	g.tick = Hz
	g.stepSites()
	if u.Shield != 7 || fxCount(g, p.ID, "support-shield", b.ID, u.ID) != 1 || fxCount(g, p.ID, "support-shield", linked.ID, u.ID) != 0 {
		t.Fatal("actual stronger source must replace linked charge")
	}
	b.HP = 0
	p.supportEvents = nil
	// Another completed structure maintains the link; only 3-charge winner
	// is reported, not the dead node.
	g.createAt(1, "lab", q.add(vec{0, 4}), true)
	u.Shield = 0
	g.tick += Hz
	g.stepSites()
	if u.Shield != 3 || fxCount(g, p.ID, "support-shield", linked.ID, u.ID) != 1 {
		t.Fatal("linked source")
	}
	g, p, u, q = fxFixture(t, "forge")
	rep := g.createAt(1, "repairer", q, true)
	u.HP = u.MaxHP - 12
	rep.ord = order{kind: "support", target: u.ID}
	g.tick = Hz
	p.ore = 1
	g.stepRepairs()
	// Damage can cancel net HP change before the view; the actual repair
	// nevertheless occurred, without ever relying on a client HP delta.
	u.HP -= 4
	if u.HP != u.MaxHP-12 || fxCount(g, 1, "support-repair", rep.ID, u.ID) != 1 {
		t.Fatal("genuine repair lost despite equal snapshot HP")
	}
	g, p, u, q = fxFixture(t, BastionFaction)
	nurse := g.createAt(1, "nurse", q, true)
	u.HP = u.MaxHP - 15
	g.tick = Hz
	g.stepSites()
	if fxCount(g, p.ID, "support-repair", nurse.ID, u.ID) != 1 {
		t.Fatal("actual organic healer")
	}
	u.HP = u.MaxHP
	p.supportEvents = nil
	g.tick += Hz
	g.stepSites()
	if fxCount(g, p.ID, "support-repair", nurse.ID, u.ID) != 0 {
		t.Fatal("full organic target")
	}
}

func TestSupportFeedbackStarTransfer(t *testing.T) {
	g, p, u, q := fxFixture(t, "prism")
	u.Shield = 0
	star := g.createAt(1, "star", q, true)
	foe := g.createAt(2, "guard", q.add(vec{0, 2}), true)
	g.tick = Hz
	g.reveal()
	g.fire(star, foe) // Existing fictional event trigger; only transfer verified.
	if u.Shield != 5 || fxCount(g, p.ID, "support-shield", star.ID, u.ID) != 1 {
		t.Fatal("actual star transfer")
	}
}
func TestSupportFeedbackVisibilityAndReportBudget(t *testing.T) {
	g, p, u, q := fxFixture(t, "forge")
	src := g.createAt(1, "node", q, true)
	foreign := g.byPlayer[2]
	f := g.teamSight[foreign.Team]
	for i := range f {
		f[i] = 0
	}
	f[g.world.cell(pos(u))] = 2
	g.emitSupport("support-repair", src, u)
	if len(foreign.supportEvents) != 0 || g.nextEvent[foreign.ID] != 0 {
		t.Fatal("hidden source emitted event or ID")
	}
	f[g.world.cell(pos(src))] = 2
	g.tick++
	g.emitSupport("support-repair", src, u)
	// Visible at operation but not in completed frame. No source or ID.
	f[g.world.cell(pos(src))] = 0
	g.pruneSupportEvents(foreign)
	if foreign.supportEvents != nil && len(foreign.supportEvents) > 0 || g.nextEvent[foreign.ID] != 0 {
		t.Fatal("unpublished event consumed ID")
	}
	f[g.world.cell(pos(src))] = 2
	g.tick++
	g.emitSupport("support-repair", src, u)
	if fxCount(g, 2, "support-repair", src.ID, u.ID) != 1 {
		t.Fatal("both visible")
	}
	f[g.world.cell(pos(src))] = 0
	if fxCount(g, 2, "support-repair", src.ID, u.ID) != 0 {
		t.Fatal("snapshot still leaking")
	}
	g.pruneSupportEvents(foreign)
	f[g.world.cell(pos(src))] = 2
	if fxCount(g, 2, "support-repair", src.ID, u.ID) != 0 {
		t.Fatal("resurrected hidden link")
	}
	// Existing 96 reports remain untouched by the bounded visual burst.
	p.supportEvents = nil
	for i := 0; i < maxEvents; i++ {
		g.emit("alarm", "test", q, 0, u.ID, 1<<p.ID)
	}
	reportFirst := p.events[0]
	reportLast := p.events[maxEvents-1]
	for i := 0; i < supportFXLimit+20; i++ {
		target := g.createAt(1, "worker", q.add(vec{1.5, 0}), true)
		g.emitSupport("support-repair", src, target)
	}
	if len(p.supportEvents) != supportFXLimit || len(p.events) != maxEvents || p.events[0] != reportFirst || p.events[maxEvents-1] != reportLast {
		t.Fatal("event budget interference")
	}
	g.pruneSupportEvents(p)
	view := g.View(1).Events
	if len(view) != maxEvents+supportFXLimit {
		t.Fatal("combined queue", len(view))
	}
	for i := 1; i < len(view); i++ {
		if view[i].ID <= view[i-1].ID {
			t.Fatal("event ordering")
		}
	}
	g.tick += supportFXTicks
	g.pruneSupportEvents(p)
	if len(p.supportEvents) != 0 || len(g.View(1).Events) != maxEvents {
		t.Fatal("transient expiration")
	}
	// Classic replays receive no new support events.
	classic, cp, cq := houseGame("forge")
	classic.emitSupport("support-repair", classic.createAt(1, "node", cq, true), firstActor(classic, 1, "worker"))
	if len(cp.supportEvents) != 0 {
		t.Fatal("classic changed")
	}
}

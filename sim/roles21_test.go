package sim

import (
	"fmt"
	"math"
	"slices"
	"testing"
)

func entity21(g *Game, id, entityID int) Entity {
	for _, e := range g.View(id).Entities {
		if e.ID == entityID {
			return e
		}
	}
	return Entity{}
}

func TestRoles21SixChoicesArePaidAndReadyBeforeTech(t *testing.T) {
	for _, m := range []string{"ring", "delta"} {
		for _, f := range []string{"forge", "drift", "prism"} {
			for _, seat := range []int64{0, 1, 4, 5} {
				t.Run(fmt.Sprintf("%s/%s/%d", m, f, seat), func(t *testing.T) {
					g := New(Config{Map: m, Mode: "ffa", Minutes: 10, Seed: 4400000 + seat,
						Players: []Player{{ID: 1, Faction: f}, {ID: 2, Faction: f}}})
					p := g.byPlayer[1]
					h := g.alive(p.hq)
					hqKind := headquartersChoice(f)
					tech, _ := factionTech(f)
					available := entity21(g, 1, h.ID).Produces
					if !slices.Contains(available, "scout") || !slices.Contains(available, hqKind) || slices.Contains(available, tech.Upgrade) {
						t.Fatalf("wrong actual HQ menu: %v", available)
					}
					if err := g.Command(1, Command{Op: "train", IDs: []int{h.ID}, Kind: tech.Upgrade}); err == nil {
						t.Fatal("yard choice escaped into HQ")
					}
					if err := g.Command(1, Command{Op: "train", IDs: []int{h.ID}, Kind: hqKind}); err != nil {
						t.Fatal(err)
					}
					home := p.home
					if !openingBuild(g, 1, "yard", g.world.middle().sub(home)) {
						t.Fatal("legal yard+HQ opening is not affordable with starting ore")
					}
					if p.ore != 180-baseSpecs[hqKind].Cost-baseSpecs["yard"].Cost {
						t.Fatalf("incorrect opportunity cost: %d", p.ore)
					}
					var firstHQ, firstYard, request, tier2 int
					for i := 0; i < 90*Hz; i++ {
						g.Step()
						if firstHQ == 0 && firstActor(g, 1, hqKind) != nil {
							firstHQ = g.tick
						}
						if firstYard == 0 || request == 0 {
							if y := firstActor(g, 1, "yard"); y != nil && y.Build >= 1 {
								if firstYard == 0 {
									firstYard = g.tick
									opts := entity21(g, 1, y.ID).Produces
									if !slices.Contains(opts, tech.Upgrade) || !slices.Contains(opts, "guard") || slices.Contains(opts, hqKind) {
										t.Fatalf("wrong actual yard menu: %v", opts)
									}
									if g.Command(1, Command{Op: "train", IDs: []int{y.ID}, Kind: hqKind}) == nil {
										t.Fatal("HQ choice escaped into yard")
									}
								}
								if request == 0 && g.View(1).Ore >= baseSpecs[tech.Upgrade].Cost {
									if err := g.Command(1, Command{Op: "train", IDs: []int{y.ID}, Kind: tech.Upgrade}); err != nil {
										t.Fatal(err)
									}
									request = g.tick
								}
							}
						}
						if a := firstActor(g, 1, tech.Upgrade); a != nil {
							tier2 = g.tick
							break
						}
					}
					if firstHQ != int(baseSpecs[hqKind].Seconds*Hz) || firstYard == 0 || request == 0 || tier2 != request+int(baseSpecs[tech.Upgrade].Seconds*Hz) {
						t.Fatalf("unrealistic early release times HQ=%d yard=%d paid=%d tier2=%d", firstHQ, firstYard, request, tier2)
					}
					v := g.View(1)
					if v.Technologies[0].State != "available" || firstActor(g, 1, "scout") != nil {
						t.Fatal("opening secretly consumed research or granted a scout")
					}
					if startOre+p.mined+p.reserveGrant+p.refunded-p.spent != p.ore {
						t.Fatal("labor or production bypassed the ore ledger")
					}
					t.Logf("%s %.1fs / yard %.1fs / %s %.1fs on %d mined ore before tech, population %d", hqKind, float64(firstHQ)/Hz, float64(firstYard)/Hz, tech.Upgrade, float64(tier2)/Hz, p.mined, v.Pop)
				})
			}
		}
	}
}

func TestRoles21BulwarkBracesButDoesNotNullifyGuard(t *testing.T) {
	for _, kind := range []string{"scout", "guard"} {
		for _, brace := range []bool{false, true} {
			g := New(Config{Map: "delta", Players: previewPlayers(3, "ffa")})
			q := g.world.middle()
			fixtureOpenPatch(g, q, 6)
			b := g.createAt(1, "bulwark", q, true)
			if brace {
				steps(g, 8)
			}
			r := 1.1
			if kind == "guard" {
				r = 2.7
			}
			a := g.createAt(2, kind, q.add(vec{r, 0}), true)
			g.reveal()
			if err := g.Command(2, Command{Op: "attack", IDs: []int{a.ID}, Target: b.ID}); err != nil {
				t.Fatal(err)
			}
			g.Step()
			want := 13
			if brace {
				want = 9
			}
			if kind == "guard" {
				want = 23
			}
			if hit := b.MaxHP - b.HP; hit != want {
				t.Fatalf("%s brace %t damage=%d want %d", kind, brace, hit, want)
			}
			if kind == "guard" && a.HP != a.MaxHP {
				t.Fatal("a short-range defender returned fire against the counter outside its range")
			}
		}
	}
}

func TestRoles21GuideHelpsOwnedMovementWithoutStack(t *testing.T) {
	trial := func(guideCount, runnerOwner int, guideMoving bool) float64 {
		g := New(Config{Map: "delta", Players: previewPlayers(3, "ffa")})
		q := g.world.middle()
		fixtureOpenPatch(g, q, 8)
		for i := 0; i < guideCount; i++ {
			guide := g.createAt(2, "guide", q.add(vec{1.6, float64(i)*3.4 - 1.7}), true)
			if guideMoving {
				setOrder(guide, "move", pos(guide).add(vec{0, 6}), 0)
			}
		}
		e := g.createAt(runnerOwner, "scout", q, true)
		g.reveal()
		steps(g, 5)
		if err := g.Command(runnerOwner, Command{Op: "move", IDs: []int{e.ID}, X: q.x + 6, Y: q.y}); err != nil {
			t.Fatal(err)
		}
		steps(g, 10)
		return distance(pos(e), q)
	}
	for name, actual := range map[string]float64{
		"baseline":      trial(0, 2, false),
		"enemy":         trial(1, 1, false),
		"moving source": trial(1, 2, true),
	} {
		if math.Abs(actual-map[string]float64{"baseline": 3.81, "moving source": 3.81, "enemy": 3.28}[name]) > .03 {
			t.Errorf("%s unexpectedly changed movement: %.3f", name, actual)
		}
	}
	a, b := trial(1, 2, false), trial(2, 2, false)
	if math.Abs(a-3.81*1.12) > .03 || math.Abs(a-b) > .03 {
		t.Fatalf("owned boost/no stacking missing: one %.3f, two %.3f", a, b)
	}
}

func TestRoles21PulseActuallySlowsOnlyLightTargets(t *testing.T) {
	for _, kind := range []string{"scout", "guard"} {
		g := New(Config{Map: "delta", Players: previewPlayers(3, "ffa")})
		q := g.world.middle()
		fixtureOpenPatch(g, q, 6)
		p := g.createAt(3, "pulse", q, true)
		e := g.createAt(1, kind, q.add(vec{1.4, 0}), true)
		g.reveal()
		if err := g.Command(1, Command{Op: "move", IDs: []int{e.ID}, X: q.x + 6, Y: q.y}); err != nil {
			t.Fatal(err)
		}
		if err := g.Command(3, Command{Op: "attack", IDs: []int{p.ID}, Target: e.ID}); err != nil {
			t.Fatal(err)
		}
		g.Step()
		if e.HP >= e.MaxHP {
			t.Fatal("not a real attack hit")
		}
		start := pos(e)
		g.Step()
		want := e.spec.Speed / Hz
		if kind == "scout" {
			want *= .88
		}
		if d := distance(start, pos(e)); math.Abs(d-want) > .02 {
			t.Fatalf("actual %s moved %.4f, wanted %.4f", kind, d, want)
		}
	}
}

func TestRoles21BaseRepairActuallySpendsAndCannotHealWhileMoving(t *testing.T) {
	g := New(Config{Map: "delta", Players: previewPlayers(3, "ffa")})
	q := g.world.middle()
	fixtureOpenPatch(g, q, 8)
	r := g.createAt(1, "repairer", q, true)
	friendly := g.createAt(1, "guard", q.add(vec{1.5, 0}), true)
	foe := g.createAt(2, "guard", q.add(vec{-1.5, 0}), true)
	friendly.HP -= 15
	foe.HP -= 40
	p := g.byPlayer[1]
	before := p.ore
	g.stepRepairs()
	if friendly.HP != friendly.MaxHP-11 || foe.HP != foe.MaxHP-40 || p.ore != before-1 {
		t.Fatal("repair before tech was free, missing, or applied across sides")
	}
	setOrder(r, "move", q.add(vec{2, 2}), 0)
	g.stepRepairs()
	if friendly.HP != friendly.MaxHP-11 || p.ore != before-1 {
		t.Fatal("repair applied during a move command")
	}
	p.ore = 0
	setOrder(r, "hold", q, 0)
	g.stepRepairs()
	if friendly.HP != friendly.MaxHP-11 || p.ore != 0 {
		t.Fatal("repair bypassed empty stock")
	}
}

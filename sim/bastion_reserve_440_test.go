package sim

import (
	"fmt"
	"math"
	"slices"
	"testing"
)

func reserve440Pair(t *testing.T) (*Game, vec, *actor, *actor) {
	t.Helper()
	g, q := assault440Scene(t, BastionFaction, "forge", false)
	m := g.createAt(1, "guard", q, true)
	s := g.createAt(1, bastionShield, q.add(vec{0, 1.1}), true)
	m.partner, s.partner = s.ID, m.ID
	if m.HP != 160 || s.HP != 260 || s.spec.Damage != 0 || s.spec.Shield != 0 || s.coverReserve != 80 || !g.coverInReach(m, s) {
		t.Fatal("actual separate paid pair specs", m.HP, s.HP, s.coverReserve)
	}
	return g, q, m, s
}

func TestStandardBastionReserve440Salvo(t *testing.T) {
	for _, row := range []struct {
		name                               string
		hp, direct, wantM, wantS, wantPool int
		apart, lost, wall                  bool
	}{
		{"both alive", 260, 30, 123, 230, 63, false, false, false},
		{"barely alive", 260, 259, 123, 1, 63, false, false, false},
		{"direct lethal", 260, 260, 106, 0, 80, false, false, false},
		{"direct overkill", 260, 270, 106, 0, 80, false, false, false},
		{"apart", 260, 30, 106, 230, 80, true, false, false},
		{"lost", 260, 30, 106, 230, 80, false, true, false},
		{"wall", 260, 30, 106, 230, 80, false, false, true},
	} {
		for _, reverse := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/%v", row.name, reverse), func(t *testing.T) {
				g, q, m, s := reserve440Pair(t)
				s.HP = row.hp
				other := g.createAt(1, bastionShield, q.add(vec{-1.1, 0}), true)
				if row.apart {
					s.Y = q.y + 3.5
				}
				if row.lost {
					m.partner = other.ID
				} // non-reciprocal cannot borrow
				if row.wall {
					s.X, s.Y = q.x+2, q.y
					g.world.terrain[g.world.cell(q.add(vec{1, 0}))] = '#'
					if g.coverInReach(m, s) {
						t.Fatal("barrier fixture unblocked")
					}
				}
				a := g.createAt(2, "guard", q.add(vec{-3.1, 0}), true)
				b := g.createAt(2, "guard", q.add(vec{-3.1, 1}), true)
				c := g.createAt(2, "guard", q.add(vec{-3.1, -1}), true)
				g.hits = []hit{{source: a, target: m, damage: 23, slowUntil: 12}, {source: b, target: m, damage: 31}, {source: c, target: s, damage: row.direct}}
				if reverse {
					slices.Reverse(g.hits)
				}
				g.applyHits()
				if m.HP != row.wantM || s.HP != row.wantS || s.coverReserve != row.wantPool || other.coverReserve != 80 || other.HP != 260 || m.slowUntil != 12 || s.slowUntil != 0 {
					t.Fatal("independent health/reserve, no borrowing or wall penetration", m.HP, s.HP, s.coverReserve, m.slowUntil, s.slowUntil)
				}
				deaths := 0
				if m.HP == 0 {
					deaths++
				}
				if s.HP == 0 {
					deaths++
				}
				if len(g.deaths) != deaths || g.byPlayer[2].kills != deaths {
					t.Fatal("death attribution")
				}
			})
		}
	}
}

func TestStandardBastionReserve440RealFocus(t *testing.T) {
	for _, targetKind := range []string{"guard", "shield", "apart"} {
		for _, n := range []int{4, 18} {
			t.Run(fmt.Sprintf("%s/%d", targetKind, n), func(t *testing.T) {
				g, q, m, s := reserve440Pair(t)
				if targetKind == "apart" {
					s.Y += 3.5
				}
				var enemies []*actor
				for i := 0; i < n; i++ {
					ang := float64(i) * 2 * math.Pi / float64(n)
					at := q.add(vec{3.1 * math.Cos(ang), 3.1 * math.Sin(ang)})
					if !g.clearAt(at, g.spec(g.byPlayer[2], "guard").Radius, 0, true) {
						t.Fatal("fixture placement", at)
					}
					enemies = append(enemies, g.createAt(2, "guard", at, true))
				}
				target := m
				if targetKind == "shield" {
					target = s
				}
				g.fillBuckets()
				g.reveal()
				assault440Command(t, g, 1, []*actor{m, s}, "hold", q, 0, false)
				assault440Command(t, g, 2, enemies, "attack", pos(target), target.ID, false)
				g.Step()
				shots := 0
				for _, a := range enemies {
					if a.lastShot == g.tick {
						shots++
					}
				}
				if targetKind != "shield" && shots != n {
					t.Fatal("first volley", shots, n)
				}
				if targetKind == "guard" {
					// 18 valid simultaneous shots at the mantis previously killed
					// both partners. Now only 11 useful transfers consume 77, then the
					// incoming 12th shot is lethal even with remaining three.
					wantM, wantPool := 104, 52
					if n == 18 {
						wantM, wantPool = 0, 3
					}
					if m.HP != wantM || s.HP != 260 || s.coverReserve != wantPool {
						t.Fatal("focus", m.HP, s.HP, s.coverReserve)
					}
				} else if targetKind == "shield" {
					if m.HP != 160 || s.coverReserve != 80 || s.HP >= 260 {
						t.Fatal("direct focus must not damage partner or use reserve", m.HP, s.HP, s.coverReserve)
					}
				} else {
					if m.HP != max(0, 160-21*n) || s.HP != 260 || s.coverReserve != 80 {
						t.Fatal("separation", m.HP, s.HP, s.coverReserve)
					}
				}
				t.Logf("first volley %d direct shots, mantis hp%d; scarab hp%d reserve%d", shots, m.HP, s.HP, s.coverReserve)
			})
		}
	}
}

func TestStandardBastionReserve440RegenAndPrivacy(t *testing.T) {
	g, q, m, s := reserve440Pair(t)
	a := g.createAt(2, "guard", q.add(vec{3.1, 0}), true)
	g.fillBuckets()
	g.reveal()
	own := func(id int) Entity {
		for _, e := range g.View(1).Entities {
			if e.ID == id {
				return e
			}
		}
		t.Fatal("own entity missing", id)
		return Entity{}
	}
	scopes := func() {
		for _, who := range []int{m.ID, s.ID} {
			e := own(who)
			if e.CoverPoolMax != 80 || e.CoverPool != s.coverReserve || e.Cover == "" {
				t.Fatal("owned reserve", e)
			}
		}
		for _, e := range g.View(2).Entities {
			if e.ID == s.ID || e.ID == m.ID {
				if e.CoverPoolMax != 0 || e.CoverPool != 0 || e.Cover != "" {
					t.Fatal("enemy relationship leaked", e)
				}
			}
		}
	}
	scopes()
	// Real hit phase; then cease fire and retreat. No mutation to tick or
	// pool during the regeneration timing witness.
	g.hits = []hit{{source: a, target: m, damage: 90}}
	g.tick = 10
	g.applyHits()
	a.HP = 0
	g.removeDead()
	if s.coverReserve != 50 || s.HP != 260 || m.HP != 100 {
		t.Fatal("actual distinct reserve", m.HP, s.HP, s.coverReserve)
	}
	for i := 1; i < 50; i++ {
		g.Step()
		if s.coverReserve != 50 {
			t.Fatal("early regen", i, s.coverReserve)
		}
	}
	g.Step()
	if s.coverReserve != 51 {
		t.Fatal("regen at 5s", g.tick, s.coverReserve)
	}
	for range 9 {
		g.Step()
	}
	if s.coverReserve != 60 {
		t.Fatal("10 points after ten regeneration ticks", s.coverReserve)
	}
	scopes()
	// Actual split command, not a forged status: cover range eventually lost,
	// and an empty pool state is distinguishable from omitted Classic fields.
	s.coverReserve = 0
	g.reveal()
	if own(s.ID).Cover != "empty" || own(m.ID).Cover != "empty" {
		t.Fatal("empty live pair")
	}
	assault440Command(t, g, 1, []*actor{s}, "move", q.add(vec{0, 5}), 0, false)
	for i := 0; i < 40; i++ {
		g.Step()
		if !g.coverInReach(m, s) {
			break
		}
	}
	if g.coverInReach(m, s) {
		t.Fatal("actual split failed")
	}
	balance := s.coverReserve
	for range 70 {
		g.Step()
	}
	if s.coverReserve != balance || own(s.ID).Cover != "apart" {
		t.Fatal("regenerated across separation", s.coverReserve, balance)
	}
	// Restoring proximity is allowed, but incoming or outgoing combat resets
	// the 5s timer. Final death makes the remaining reserve unusable.
	s.X, s.Y = q.x, q.y+1.1
	m.lastShot = g.tick
	s.lastHit = g.tick
	g.rechargeBastionReserve(s)
	if s.coverReserve != balance {
		t.Fatal("combat bypassed regeneration pause")
	}
	m.HP = 0
	g.removeDead()
	g.rechargeBastionReserve(s)
	if own(s.ID).Cover != "lost" || s.coverReserve != balance {
		t.Fatal("dead partner cover or regeneration")
	}
	g.byPlayer[1].out = true
	if v, ok := g.SpectatorView(1); ok {
		for _, e := range v.Entities {
			if e.CoverPoolMax != 0 || e.CoverPool != 0 {
				t.Fatal("spectator reserve exposed")
			}
		}
	}
}

func TestStandardBastionReserve440Assault(t *testing.T) {
	g, q, m, s := reserve440Pair(t)
	m.X = q.x - 4
	s.X = q.x - 5
	s.Y = q.y
	targets := []*actor{}
	for i := 0; i < 3; i++ {
		targets = append(targets, g.createAt(2, "guard", q.add(vec{4, float64(i-1) * 1.2}), true))
	}
	g.fillBuckets()
	g.reveal()
	assault440Command(t, g, 1, []*actor{m, s}, "assault", q.add(vec{8, 0}), 0, false)
	assault440Command(t, g, 2, targets, "assault", q.add(vec{-8, 0}), 0, false)
	near, used := 0, false
	for i := 0; i < 120 && m.HP > 0; i++ {
		g.Step()
		if m.HP > 0 && s.HP > 0 && g.coverInReach(m, s) {
			near++
		}
		used = used || s.coverReserve < 80
		if s.lastShot != 0 || m.partner != s.ID || s.partner != m.ID {
			t.Fatal("A-click changed pair or weapon")
		}
	}
	if near == 0 || !used || m.lastShot == 0 {
		t.Fatal("pair never supported real assault", near, used, m.lastShot)
	}
	t.Logf("actual A assault: nearby live ticks %d, final mantis %d, scarab %d pool %d", near, m.HP, s.HP, s.coverReserve)
}

func TestStandardBastionReserve440NoClassicLeak(t *testing.T) {
	g := bastionMatch(0)
	q := bastionClearSquare(t, g)
	m := g.createAt(1, "guard", q, true)
	s := g.createAt(1, bastionShield, q.add(vec{1, 0}), true)
	m.partner, s.partner = s.ID, m.ID
	a := g.createAt(2, "guard", q.add(vec{-3, 0}), true)
	g.hits = []hit{{source: a, target: m, damage: 30}}
	g.applyHits()
	if m.HP != 140 || s.HP != 115 || s.coverReserve != 0 || Catalog().Rosters[BastionFaction][bastionPair].Cost != 138 {
		t.Fatal("Classic changed", m.HP, s.HP, s.coverReserve)
	}
}

func TestStandardBastionReserve440Guide(t *testing.T) {
	doc := Encyclopedia("balance-440")
	for _, key := range []string{"guard", bastionShield, bastionPair} {
		var e *EncyclopediaEntry
		for _, row := range doc.Entries {
			if row.ID == BastionFaction+":"+key {
				e = row
			}
		}
		if e == nil || e.Stats["coverPool"] != 80 || e.Stats["coverRecoveryPause"] != 5 || e.Stats["coverRecoveryRate"] != 10 || e.Stats["coverRange"] != 2.4 {
			t.Fatal("canonical cover data", key, e)
		}
		switch key {
		case "guard":
			if e.Stats["hp"] != 160 || e.Stats["cost"] != nil {
				t.Fatal("mantis component")
			}
		case bastionShield:
			if e.Stats["hp"] != 260 || e.Stats["armed"] != false || e.Stats["cost"] != nil {
				t.Fatal("Scarab component")
			}
		case bastionPair:
			if e.Stats["cost"] != 210 || e.Stats["pop"] != 3 || e.Stats["time"] != 28.0 {
				t.Fatal("pair contract")
			}
		}
	}
}

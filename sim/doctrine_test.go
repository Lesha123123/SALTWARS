package sim

import (
	"os"
	"testing"
)

func TestDoctrineSeries(t *testing.T) {
	if os.Getenv("KALD_SERIES") == "" {
		t.Skip("set KALD_SERIES=1 for paired bot simulation")
	}
	fs := []string{"forge", "drift", "prism", "bastion"}
	for i, a := range fs {
		for _, b := range fs[i+1:] {
			for seed := 0; seed < 8; seed++ {
				for flip := 0; flip < 2; flip++ {
					x, y := a, b
					if flip == 1 {
						x, y = y, x
					}
					g := New(Config{Players: []Player{{ID: 1, Team: 1, Faction: x, Bot: true}, {ID: 2, Team: 2, Faction: y, Bot: true}}, Map: []string{"delta", "ring"}[seed%2], Objective: "control", Minutes: 10, Seed: int64(seed*521 + 24)})
					for !g.over && g.tick < 6000 {
						g.Step()
					}
					if !g.over {
						t.Fatal("did not finish")
					}
					t.Log(x, y, g.winner, g.tick, g.byPlayer[1].made, g.byPlayer[2].made)
				}
			}
		}
	}
}

func TestFactionRosterConsistency(t *testing.T) {
	r := Catalog()
	names := map[string]bool{}
	for _, f := range r.Factions {
		p := &playerState{Player: Player{Faction: f.ID}}
		for k := range roster[f.ID] {
			s := r.Rosters[f.ID][k]
			if s.Name == "" || names[s.Name] || s.HP <= 0 || s.Speed == 0 {
				t.Fatal(f.ID, k, s)
			}
			names[s.Name] = true
			g := Game{objective: "control"}
			actual := g.spec(p, k)
			if actual.Name != s.Name || actual.Speed != s.Speed || actual.Shield != s.Shield || actual.Armor != s.Armor || actual.Damage != s.Damage || actual.HP != s.HP {
				t.Fatal(k, "mismatch")
			}
			switch f.ID {
			case "forge":
				if s.Salvage != s.Cost/10 {
					t.Fatal(k)
				}
			case "drift":
				if s.Speed <= baseSpecs[k].Speed {
					t.Fatal(k)
				}
			case "prism":
				if s.Shield <= 0 {
					t.Fatal(k)
				}
			case "bastion":
				if s.Armor != 1 {
					t.Fatal(k)
				}
			}
			g.objective = SkirmishObjective
			if g.spec(p, k).Name != baseSpecs[k].Name {
				t.Fatal("arena imbalance")
			}
		}
	}
	if len(names) != 28 {
		t.Fatal(len(names))
	}
}
func TestDoctrineDamage(t *testing.T) {
	g := newDuels(3)
	a, b := firstActor(g, 2, "worker"), firstActor(g, 7, "worker")
	if b.Shield != 20 || b.HP != 55 {
		t.Fatal("missing starter shield")
	}
	g.resolveDamage(a, b, 13)
	if b.HP != 55 || b.Shield != 7 {
		t.Fatal("shield absorption")
	}
	g.tick = 40
	g.resolveDamage(a, b, 11)
	if b.HP != 51 || b.Shield != 0 {
		t.Fatal("spill")
	}
	b.recharge(89)
	if b.Shield != 0 {
		t.Fatal("cooldown reset")
	}
	b.recharge(90)
	if b.Shield != 2 {
		t.Fatal("recharge")
	}
	for i := 91; i < 400; i++ {
		b.recharge(i)
	}
	if b.HP != 51 || b.Shield != 20 {
		t.Fatal("cap or free repair")
	}
	p := g.byPlayer[2]
	before := p.ore
	g.resolveDamage(b, a, 100)
	g.resolveDamage(b, a, 100)
	if p.ore-before != 4 {
		t.Fatal("wrong salvage")
	}
	h := bastionMatch(4)
	q := h.world.middle()
	attacker := h.createAt(2, "guard", q, true)
	defender := h.createAt(1, "worker", q.add(vec{1, 0}), true)
	h.fire(attacker, defender)
	h.applyHits()
	if defender.MaxHP-defender.HP != attacker.spec.Damage-1 {
		t.Fatal("missing worker armor")
	}
}

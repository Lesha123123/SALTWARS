package sim

import (
	"reflect"
	"testing"
)

func TestAlarmSurvivesUnseenAndLocalBursts(t *testing.T) {
	a, b := newDuels(3), newDuels(3)
	for _, g := range []*Game{a, b} {
		g.emit("alarm", "Штаб под огнём", g.byPlayer[2].home, 0, g.byPlayer[2].hq, 1<<2)
	}
	for i := 0; i < maxEvents*2; i++ {
		b.emit("shot", "", b.byPlayer[7].home, 0, 0, 1<<7)
	}
	if !reflect.DeepEqual(a.View(2).Events, b.View(2).Events) {
		t.Fatal("invisible activity removed local alarm")
	}
	for i := 0; i < 2*maxEvents; i++ {
		b.emit("shot", "", b.byPlayer[2].home, 0, 0, 1<<2)
	}
	if alerts := b.View(2).Events; len(alerts) != maxEvents || alerts[0].Kind != "alarm" {
		t.Fatal("shot burst removed alarm")
	}
	steps(b, viewReportTicks+1)
	if len(b.View(2).Events) != 0 {
		t.Fatal("expired alerts retained")
	}
}
func TestDeterministicBotRoles(t *testing.T) {
	for seed := int64(0); seed < 40; seed += 8 {
		players := []Player{{ID: 7}, {ID: 8, Bot: true}}
		g := New(Config{Players: players, Seed: seed})
		if !g.byPlayer[8].bot.training || g.byPlayer[8].bot.strategy != "balance" {
			t.Fatal("introductory duel")
		}
		for _, id := range []int{2, 4, 3} {
			players = append(players, Player{ID: id, Bot: true})
		}
		for _, extra := range []bool{false, true} {
			if extra {
				players = append(players, Player{ID: 1})
			}
			cfg := Config{Players: players, Seed: seed}
			a, b := New(cfg), New(cfg)
			set := map[string]bool{}
			for _, p := range a.players {
				if !p.Bot {
					continue
				}
				if p.bot.training == extra || p.bot.strategy != b.byPlayer[p.ID].bot.strategy {
					t.Fatal("wrong bot style", p)
				}
				set[p.bot.strategy] = true
			}
			if len(set) != 4 {
				t.Fatal("missing style", set)
			}
			var departed [9]bool
			for range 42 * Hz {
				a.Step()
				for _, p := range a.players {
					for _, k := range [...]string{"scout", "bulwark", "pulse", "guard"} {
						if e := firstActor(a, p.ID, k); e != nil && e.ord.kind != "" {
							departed[p.ID] = true
						}
					}
				}
			}
			for _, p := range a.players {
				if p.Bot && !departed[p.ID] {
					t.Fatalf("opening reaction too late seed=%d pid=%d style=%s", seed, p.ID, p.bot.strategy)
				}
			}

		}
	}
}
func TestBotsCannotReactToHiddenHQOrStock(t *testing.T) {
	for _, strategy := range botProfiles {
		cfg := Config{Players: []Player{{ID: 1, Bot: true}, {ID: 7}}, Seed: 137}
		a, b := New(cfg), New(cfg)
		for _, g := range []*Game{a, b} {
			g.byPlayer[1].bot.strategy = strategy
		}
		h := b.alive(b.byPlayer[7].hq)
		if b.canSee(b.byPlayer[1], h) {
			t.Fatal("test setup")
		}
		b.byPlayer[7].ore = 1200
		if err := b.Command(7, Command{Op: "train", IDs: []int{h.ID}, Kind: "guard"}); err == nil {
			t.Fatal("bad order accepted")
		}
		if err := b.Command(7, Command{Op: "train", IDs: []int{h.ID}, Kind: "scout"}); err != nil {
			t.Fatal(err)
		}
		for tick := 1; tick <= 220; tick++ {
			a.Step()
			b.Step()
			if tick%10 != 0 {
				continue
			}
			if a.byPlayer[1].bot.knownAt[7] || b.byPlayer[1].bot.knownAt[7] {
				t.Fatal("bot knows unexplored enemy HQ")
			}
			if !reflect.DeepEqual(a.View(1), b.View(1)) || a.byPlayer[1].bot != b.byPlayer[1].bot {
				t.Fatalf("%s changed decisions in response to hidden production at %d", strategy, tick)
			}
		}
	}
}

package sim

import (
	"reflect"
	"testing"
)

func signalTestGame(mode string) *Game {
	return New(Config{Map: "delta", Mode: mode, Minutes: 10, Players: []Player{
		{ID: 1, Team: 1, Name: "Альфа"},
		{ID: 2, Team: 1, Name: "Бета"},
		{ID: 3, Team: 2, Name: "Гамма"},
		{ID: 4, Team: 2, Name: "Дельта"},
	}})
}

func TestPingKindsAndTeamPrivacy(t *testing.T) {
	g := signalTestGame("teams")
	enemyHQ := g.alive(g.byPlayer[3].hq)
	if enemyHQ == nil {
		t.Fatal("missing enemy HQ fixture")
	}
	q := pos(enemyHQ)
	tile := g.world.cell(q)
	if tile < 0 || g.View(1).Fog[tile] != '0' || g.View(2).Fog[tile] != '0' || g.View(3).Fog[tile] != '2' {
		t.Fatal("ping target must be unseen by the sending team and visible to an opponent")
	}
	for i, tc := range []struct{ kind, label string }{
		{"", "отметка"},
		{"attack", "атакую здесь"},
		{"defend", "защищаю здесь"},
		{"help", "нужна помощь"},
	} {
		g.tick = i * 18
		var before [4]State
		for j := range before {
			before[j] = g.View(j + 1)
		}
		if err := g.Command(1, Command{Op: "ping", Kind: tc.kind, X: q.x, Y: q.y, Target: enemyHQ.ID}); err != nil {
			t.Fatalf("kind %q: %v", tc.kind, err)
		}
		for j, want := range before {
			got := g.View(j + 1)
			if j < 2 {
				if len(got.Events) != len(want.Events)+1 {
					t.Fatalf("kind %q: recipient %d did not get exactly one signal", tc.kind, j+1)
				}
				e := got.Events[len(got.Events)-1]
				if e.Kind != "ping" || e.Text != "Альфа: "+tc.label || e.Tick != g.tick ||
					e.X != wirePos(q.x) || e.Y != wirePos(q.y) || e.From != 0 || e.Target != 0 {
					t.Fatalf("kind %q: malformed signal %+v", tc.kind, e)
				}
				got.Events = got.Events[:len(got.Events)-1]
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("kind %q: recipient %d saw unrelated state or enemy signal change", tc.kind, j+1)
			}
		}
	}
}

func TestPingSharedCooldownAndFFA(t *testing.T) {
	g := signalTestGame("ffa")
	p := g.byPlayer[1]
	send := func(kind string) error {
		return g.Command(1, Command{Op: "ping", Kind: kind, X: 30.5, Y: 31.5})
	}
	last := p.lastPing
	for _, kind := range []string{"Attack", "attack ", "произвольный текст"} {
		if send(kind) == nil || p.lastPing != last || len(g.View(1).Events) != 0 {
			t.Fatalf("unknown kind %q emitted a ping or consumed cooldown", kind)
		}
	}
	if err := send(""); err != nil {
		t.Fatalf("legacy ping was not available at tick zero: %v", err)
	}
	g.tick = 17
	if send("defend") == nil || p.lastPing != 0 {
		t.Fatal("typed signal bypassed the common cooldown")
	}
	g.tick = 18
	if send("custom") == nil || p.lastPing != 0 {
		t.Fatal("bad signal consumed an available cooldown")
	}
	if err := send("help"); err != nil {
		t.Fatalf("typed signal did not share the exact 18-tick interval: %v", err)
	}
	if send("") == nil || p.lastPing != 18 {
		t.Fatal("legacy ping bypassed typed signal cooldown")
	}
	if len(g.View(1).Events) != 2 || len(g.View(2).Events)+len(g.View(3).Events)+len(g.View(4).Events) != 0 {
		t.Fatal("wrong FFA ping audience")
	}
}

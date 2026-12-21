package sim

import (
	"encoding/json"
	"testing"
)

func TestV11OutcomeReasonFromSimulation(t *testing.T) {
	for _, c := range []struct {
		name, objective, mode, reason string
		score                         []int
		out                           []int
		timeout                       bool
		winner                        int
	}{
		{"headquarters before score/clock", "control", "teams", "Последний действующий штаб", []int{0, relayGoal + 42, 2, 1}, []int{2, 4}, true, 1},
		{"elimination ignores points", "elimination", "ffa", "Последний действующий штаб", []int{0, relayGoal + 42}, []int{2}, false, 1},
		{"all headquarters gone", "control", "ffa", "Ничья: все штабы потеряны", []int{55, 6}, []int{1, 2}, true, 0},
		{"station goal before clock", "control", "ffa", "Победа по очкам ретрансляторов", []int{relayGoal, 75}, nil, true, 1},
		{"clock skips eliminated high scorer", "control", "ffa", "Время вышло: преимущество по очкам", []int{199, 30, 90}, []int{1}, true, 3},
		{"only live leaders equal", "control", "ffa", "Время вышло: равный счёт", []int{200, 70, 70, 25}, []int{1}, true, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			g := New(Config{Map: "ring", Objective: c.objective, Mode: c.mode, Minutes: 10,
				Players: previewPlayers(len(c.score), c.mode)})
			for i, v := range c.score {
				g.byPlayer[i+1].score = v
			}
			for _, id := range c.out {
				g.eliminate(g.byPlayer[id])
			}
			if c.timeout {
				g.tick = g.end
			}
			g.decide()
			raw, err := json.Marshal(g.View(1))
			if err != nil {
				t.Fatal(err)
			}
			var v State
			if err := json.Unmarshal(raw, &v); err != nil {
				t.Fatal(err)
			}
			if !v.Over || v.Winner != c.winner || v.Reason != c.reason {
				t.Fatalf("serialized outcome: over=%v winner=%d reason=%q", v.Over, v.Winner, v.Reason)
			}
		})
	}
}

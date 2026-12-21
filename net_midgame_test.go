package main

import (
	"contour/sim"
	"fmt"
	"os"
	"runtime"
	"sort"
	"sync"
	"testing"
	"time"
)

// A controlled mid-match transport benchmark, never a browser match.
// The fixture uses the normal sim and CPU bot orders without modifying
// resources, health, units, paths, or outcome. Real token-authenticated HTTP
// subscribers receive those bots' eight *personal* views, via the usual hub.
func TestMidgameStream(t *testing.T) {
	if os.Getenv("CONTOUR_MIDGAME") != "1" {
		t.Skip("set CONTOUR_MIDGAME=1 to profile in-progress 4v4 SSE")
	}
	const seed = 417169
	const startTick = 3 * 60 * sim.Hz
	duration := 100
	if os.Getenv("CONTOUR_MIDGAME_SHORT") == "1" {
		duration = 10
	}
	n := newNetTest(t, false)
	var sessions [8]sessionReply
	code := ""
	for i := range sessions {
		sessions[i] = n.enter(fmt.Sprintf("Сектор %d", i+1), code)
		code = sessions[i].Snapshot.Code
		faction := []string{"forge", "drift", "prism"}[i%3]
		n.cmd(sessions[i].Token, fmt.Sprintf(`{"op":"self","faction":%q}`, faction), 200)
	}
	n.cmd(sessions[0].Token, `{"op":"settings","map":"delta","mode":"teams","minutes":15}`, 200)
	r := n.h.rooms[code]
	roster := r.players()
	var bots []sim.Player
	for _, p := range roster {
		q := p.Player
		q.Bot = true
		bots = append(bots, q)
	}
	sort.SliceStable(bots, func(i, j int) bool { return bots[i].Team < bots[j].Team })
	g := sim.New(sim.Config{Map: "delta", Mode: "teams", Players: bots, Seed: seed, Minutes: 15})
	for range startTick {
		g.Step()
	}
	if g.Ended() {
		t.Fatal("warm-up finished the match")
	}
	r.game = g
	r.round = 1
	r.stepCount = startTick
	r.phase = "game"
	type sample struct {
		f              streamReader
		firstSize      int64
		lastSize       int64
		tick           int
		entities       int
		maxVisible     int
		totalEventRefs int
		privateChecks  int
		pulses         int
		gaps           []time.Duration
	}
	var clients [8]sample
	activePlayers, units, combat := 0, 0, 0
	for i, p := range sessions {
		c := &clients[i]
		c.f = n.readFeed(p.Token, true, true)
		s := c.f.find(func(s snapshot) bool { return s.Phase == "game" })
		if s.Game.Tick != startTick || s.You != i+1 {
			t.Fatal("incorrect initial tick or identity")
		}
		c.firstSize = c.f.raw.n
		c.tick = s.Game.Tick
		for _, sc := range s.Game.Scores {
			if sc.ID == s.You && !sc.Out {
				activePlayers++
			}
		}
		for _, e := range s.Game.Entities {
			if e.Owner == s.You {
				switch e.Kind {
				case "scout", "guard", "heavy":
					combat++
					units++
				case "worker":
					units++
				}
			}
		}
	}
	if activePlayers == 0 || combat == 0 {
		t.Fatal("warm-up did not produce active units")
	}
	var before runtime.MemStats
	runtime.ReadMemStats(&before)
	var wg sync.WaitGroup
	stop := make(chan struct{})
	done := make(chan struct{})
	begin := time.Now()
	go func() { defer close(done); n.h.run(stop) }()
	for i := range clients {
		c := &clients[i]
		wg.Add(1)
		go func() {
			defer wg.Done()
			last := begin
			nextPulse := startTick + 30
			for c.tick < startTick+duration {
				s := c.f.find(func(s snapshot) bool { return s.Game != nil })
				now := time.Now()
				if s.Phase != "game" || s.You != i+1 || s.Game.Tick <= c.tick {
					t.Errorf("wrong phase, recipient or tick in 4v4 snapshot for %d", i+1)
					return
				}
				c.gaps = append(c.gaps, now.Sub(last))
				last = now
				c.tick = s.Game.Tick
				c.lastSize = c.f.raw.n
				c.entities += len(s.Game.Entities)
				c.maxVisible = max(c.maxVisible, len(s.Game.Entities))
				visible := make(map[int]bool, len(s.Game.Entities))
				for _, e := range s.Game.Entities {
					visible[e.ID] = true
					if e.Owner != s.You {
						index := int(e.Y)*s.Game.W + int(e.X)
						if index < 0 || index >= len(s.Game.Fog) || s.Game.Fog[index] != '2' ||
							len(e.Queue) != 0 || e.Action != "" || e.Target != 0 || e.DX != 0 || e.DY != 0 {
							t.Errorf("hidden entity/order for %d at %d", s.You, c.tick)
							return
						}
						c.privateChecks++
					}
				}
				for _, e := range s.Game.Events {
					if (e.From != 0 && !visible[e.From]) || (e.Target != 0 && !visible[e.Target]) {
						t.Errorf("hidden event ID at %d for %d", c.tick, s.You)
						return
					}
					if e.From != 0 {
						c.totalEventRefs++
					}
					if e.Target != 0 {
						c.totalEventRefs++
					}
				}
				for _, other := range s.Game.Scores {
					if other.ID != s.You && (other.Made != 0 || other.Kills != 0 || other.Mined != 0) {
						t.Error("private stats")
						return
					}
				}
				if c.tick >= nextPulse {
					n.pulse(sessions[i].Token, c.f.lease, 204)
					nextPulse += 30
					c.pulses++
				}
			}
		}()
	}
	wg.Wait()
	elapsed := time.Since(begin)
	close(stop)
	<-done
	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	var total, initial int64
	var gaps []time.Duration
	var peak, count, events, checked, pulses int
	for _, c := range clients {
		c.f.close()
		if c.tick < startTick+duration {
			t.Errorf("incomplete sample, last tick %d", c.tick)
		}
		total += c.lastSize - c.firstSize
		initial += c.firstSize
		gaps = append(gaps, c.gaps...)
		peak = max(peak, c.maxVisible)
		count += c.entities
		events += c.totalEventRefs
		checked += c.privateChecks
		pulses += c.pulses
	}
	if len(gaps) == 0 || t.Failed() {
		return
	}
	sort.Slice(gaps, func(i, j int) bool { return gaps[i] < gaps[j] })
	p95 := gaps[len(gaps)*95/100]
	t.Logf("delta teams 4v4 seed %d: warm-up %d ticks, %d active players, %d own mobiles (including %d combat) across all 8 views; first frames excluded: %d B", seed, startTick, activePlayers, units, combat, initial)
	t.Logf("ticks (%d,%d], %.3f s; %d snapshots (expected %d), %d gzip SSE bytes, %.0f B/s/client, %d heartbeat confirmations; interval p50 %v p95 %v max %v", startTick, startTick+duration, elapsed.Seconds(), len(gaps), duration/2*8, total, float64(total)/8/elapsed.Seconds(), pulses, gaps[len(gaps)/2], p95, gaps[len(gaps)-1])
	t.Logf("visible entities per snapshot mean %.1f max %d; %d non-own entity checks, %d visible event references checked; test heap %.2f->%.2f MiB (server and Go clients together)", float64(count)/float64(len(gaps)), peak, checked, events, float64(before.HeapAlloc)/(1<<20), float64(after.HeapAlloc)/(1<<20))
	if elapsed > time.Duration(duration+25)*100*time.Millisecond || p95 > 350*time.Millisecond {
		t.Error("unexpectedly high transport latency")
	}
}

package main

import (
	"fmt"
	"os"
	"runtime"
	"sort"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// An opt-in practical load check: independent HTTP clients receive gzip SSE
// while match actions travel over regular HTTP/SSE endpoints in both directions.
// Run with CONTOUR_LOAD=1 and optionally CONTOUR_LOAD_ROOMS=1 or 8.
func TestLANLoad(t *testing.T) {
	if os.Getenv("CONTOUR_LOAD") != "1" {
		t.Skip("set CONTOUR_LOAD=1 to enable sustained network load")
	}
	cases := []int{1, 8}
	if count := os.Getenv("CONTOUR_LOAD_ROOMS"); count != "" {
		switch count {
		case "1":
			cases = []int{1}
		case "8":
			cases = []int{8}
		default:
			t.Fatal("CONTOUR_LOAD_ROOMS must be 1 or 8")
		}
	}
	for _, matches := range cases {
		t.Run(fmt.Sprintf("%dx8", matches), func(t *testing.T) {
			n := newNetTest(t, true)
			type observed struct {
				entity int
				bytes  int64
				tick   int
				gaps   []time.Duration
			}
			type client struct {
				session sessionReply
				stream  streamReader
				samples observed
			}
			clients := make([]client, 0, matches*8)
			for i := range matches {
				code := ""
				for j := range 8 {
					reply := n.enter(fmt.Sprintf("Сектор %d-%d", i+1, j+1), code)
					code = reply.Snapshot.Code
					clients = append(clients, client{session: reply, stream: n.readFeed(reply.Token, true, true)})
				}
			}
			var before runtime.MemStats
			runtime.ReadMemStats(&before)
			start := time.Now()
			for i := range matches {
				n.cmd(clients[i*8].session.Token, `{"op":"start"}`, 200)
			}
			var actions atomic.Int64
			var pulses atomic.Int64
			lastWantedTick := 60
			if matches == 1 {
				// Exceed lease expiry under regular traffic with eight clients.
				lastWantedTick = 160
			}
			var w sync.WaitGroup
			for i := range clients {
				c := &clients[i]
				w.Add(1)
				go func() {
					defer w.Done()
					nextAction := 0
					nextPulse := 20
					var x, y int
					lastSeen := time.Time{}
					lastTick := -1
					for {
						snap := c.stream.find(func(s snapshot) bool { return s.Game != nil && s.Phase == "game" })
						now := time.Now()
						if snap.You != c.session.Snapshot.You {
							t.Errorf("seat changed: want %d got %d", c.session.Snapshot.You, snap.You)
							return
						}
						if snap.Game.Tick <= lastTick {
							t.Errorf("nonmonotone tick: %d after %d", snap.Game.Tick, lastTick)
							return
						}
						lastTick = snap.Game.Tick
						if !lastSeen.IsZero() {
							c.samples.gaps = append(c.samples.gaps, now.Sub(lastSeen))
						}
						lastSeen = now
						if c.samples.entity == 0 {
							for _, e := range snap.Game.Entities {
								if e.Owner == snap.You && e.Kind == "worker" {
									c.samples.entity = e.ID
									x, y = int(e.X), int(e.Y)
									break
								}
							}
							if c.samples.entity == 0 {
								t.Error("missing starting worker")
								return
							}
						}
						if snap.Game.Tick >= nextAction {
							dx := 1 - (nextAction/20)%2
							payload := fmt.Sprintf(`{"op":"move","ids":[%d],"x":%d,"y":%d}`, c.samples.entity, x+dx, y)
							n.cmd(c.session.Token, payload, 200)
							actions.Add(1)
							nextAction += 20
						}
						if snap.Game.Tick >= nextPulse {
							n.pulse(c.session.Token, c.stream.lease, 204)
							pulses.Add(1)
							nextPulse += 20
						}
						if snap.Game.Tick >= lastWantedTick {
							c.samples.tick = snap.Game.Tick
							c.samples.bytes = c.stream.raw.n
							c.stream.close()
							return
						}
					}
				}()
			}
			w.Wait()
			elapsed := time.Since(start)
			var after runtime.MemStats
			runtime.ReadMemStats(&after)
			var bytes int64
			var gaps []time.Duration
			for _, c := range clients {
				if c.samples.tick < lastWantedTick {
					t.Errorf("seat %d received %d ticks", c.session.Snapshot.You, c.samples.tick)
				}
				bytes += c.samples.bytes
				gaps = append(gaps, c.samples.gaps...)
			}
			if len(gaps) == 0 {
				t.Fatal("no transport samples")
			}
			sort.Slice(gaps, func(i, j int) bool { return gaps[i] < gaps[j] })
			heapBefore, heapAfter := float64(before.HeapAlloc)/(1<<20), float64(after.HeapAlloc)/(1<<20)
			t.Logf("%d rooms / %d clients: %.3fs wall to tick >=%d, %d accepted moves, %d accepted heartbeats, %d compressed bytes (including startup lobby), %.0f B/s/client, %d snapshot gaps p50=%v p95=%v max=%v, heap %.2f->%.2f MiB (server and test clients together)",
				matches, len(clients), elapsed.Seconds(), lastWantedTick, actions.Load(), pulses.Load(), bytes, float64(bytes)/float64(len(clients))/elapsed.Seconds(), len(gaps),
				gaps[len(gaps)/2], gaps[(len(gaps)*95)/100], gaps[len(gaps)-1], heapBefore, heapAfter)
			if elapsed > time.Duration(lastWantedTick+25)*100*time.Millisecond || gaps[(len(gaps)*95)/100] > 350*time.Millisecond {
				t.Errorf("sustained network/tick latency is high: wall %v gap p95 %v", elapsed, gaps[(len(gaps)*95)/100])
			}
		})
	}
}

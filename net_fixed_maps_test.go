package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"slices"
	"testing"
	"time"

	"contour/sim"
)

func TestRouteMapStartHTTP(t *testing.T) {
	for _, tc := range []struct {
		id, mode, objective string
		n, status           int
		why                 string
	}{
		{"quarry", "ffa", "control", 2, 200, ""},
		{"quarry", "ffa", "elimination", 3, 200, ""},
		{"quarry", "ffa", "control", 5, 200, ""},
		{"quarry", "ffa", "elimination", 7, 200, ""},
		{"quarry", "ffa", "elimination", 8, 200, ""},
		{"quarry", "teams", "control", 6, 200, ""},
		{"quarry", "teams", "elimination", 8, 200, ""},
		{"dams", "ffa", "elimination", 2, 200, ""},
		{"dams", "ffa", "elimination", 3, 200, ""},
		{"dams", "ffa", "control", 5, 200, ""},
		{"dams", "ffa", "control", 7, 200, ""},
		{"dams", "ffa", "elimination", 8, 200, ""},
		{"dams", "teams", "elimination", 3, 409, "«Две дамбы»: нужны две равные команды от 1×1 до 4×4."},
		{"dams", "teams", "elimination", 6, 200, ""},
		{"quarry", "teams", "elimination", 3, 409, "«Нижний карьер»: нужны две равные команды от 1×1 до 4×4."},
		{"dams", "teams", "elimination", 8, 200, ""},
		{"dams", "teams", "control", 4, 200, ""},
		{"dams", "teams", "control", 2, 200, ""},
		{"quarry", "teams", "control", 2, 200, ""},
		{"quarry", "teams", "elimination", 2, 200, ""},
		{"quarry", "teams", "control", 4, 200, ""},
		{"quarry", "teams", "elimination", 4, 200, ""},
		{"dams", "teams", "elimination", 2, 200, ""},
		{"dams", "teams", "elimination", 4, 200, ""},
		{"ring", "ffa", "control", 2, 200, ""},
		{"ring", "ffa", "elimination", 3, 200, ""},
		{"ring", "ffa", "control", 4, 200, ""},
		{"ring", "ffa", "elimination", 5, 200, ""},
		{"ring", "ffa", "control", 6, 200, ""},
		{"ring", "ffa", "elimination", 7, 200, ""},
		{"ring", "ffa", "control", 8, 200, ""},
		{"ring", "teams", "control", 2, 200, ""},
		{"ring", "teams", "elimination", 3, 409, "«Перевал»: нужны две равные команды от 1×1 до 4×4."},
		{"ring", "teams", "control", 4, 200, ""},
		{"ring", "teams", "elimination", 6, 200, ""},
		{"ring", "teams", "control", 8, 200, ""},
		{"delta", "ffa", "elimination", 8, 200, ""},
	} {
		t.Run(fmt.Sprintf("%s/%d/%s/%s", tc.id, tc.n, tc.mode, tc.objective), func(t *testing.T) {
			n := newNetTest(t, false)
			host := n.enter("Ведущий", "")
			for i := 1; i < tc.n; i++ {
				n.enter(fmt.Sprintf("Пилот%d", i), host.Snapshot.Code)
			}
			n.cmd(host.Token, fmt.Sprintf(`{"op":"settings","map":%q,"mode":%q,"objective":%q,"minutes":10}`, tc.id, tc.mode, tc.objective), 200)
			before := n.get(host.Token)
			var bad map[string]any
			r := n.req("POST", "/api/cmd", host.Token, `{"op":"start"}`)
			if tc.status == 409 {
				n.check(r, 409, &bad)
				after := n.get(host.Token)
				if bad["error"] != tc.why || before.Config != after.Config || before.Phase != after.Phase || before.Round != after.Round || after.Game != nil {
					t.Fatal("raw refusal altered the room or returned the wrong cause", bad, after.Config)
				}
				t.Logf("POST 409; same map/teams/objective, %q", tc.why)
				return
			}
			n.check(r, 200, nil)
			s := n.get(host.Token)
			if s.Phase != "game" || s.Game == nil || s.Config != before.Config || s.Round != before.Round+1 {
				t.Fatal("start changed requested map/objective")
			}
			if (tc.id == "quarry" && (s.Game.W != 154 || len(s.Game.BaseSites) != 16 || len(s.Game.Deposits) != 59)) || (tc.id == "dams" && (s.Game.W != 154 || len(s.Game.BaseSites) != 16 || len(s.Game.Deposits) != 58)) || (tc.id == "ring" && (s.Game.W != 154 || len(s.Game.BaseSites) != 16 || len(s.Game.Deposits) != 60 || len(s.Game.Stations) != 3)) {
				t.Fatal("wrong live map size")
			}
		})
	}
}

func fixedZipFeed(t *testing.T, n netTest, token string) streamReader {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 24*time.Second)
	t.Cleanup(cancel)
	req := n.req("GET", "/api/events", token, "").WithContext(ctx)
	for _, k := range []string{"X-Contour-Heartbeat", "X-Contour-Delta", motionHeader, packedMotionHeader, packedCellsHeader} {
		req.Header.Set(k, "1")
	}
	req.Header.Set("Accept-Encoding", "gzip")
	res, err := n.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { res.Body.Close() })
	if res.StatusCode != http.StatusOK || res.Header.Get("Content-Encoding") != "gzip" ||
		res.Header.Get("X-Contour-Delta") != "1" || res.Header.Get(motionHeader) != "1" ||
		res.Header.Get(packedMotionHeader) != "1" || res.Header.Get(packedCellsHeader) != "1" {
		t.Fatal("SSE negotiation changed", res.Status, res.Header)
	}
	raw := &countedReader{r: res.Body}
	z, err := gzip.NewReader(raw)
	if err != nil {
		t.Fatal(err)
	}
	return streamReader{t: t, raw: raw, reader: bufio.NewReader(z), motion: true, cells: true, keepalives: new(int), close: func() { cancel(); res.Body.Close() }}
}

func probeArc(state *sim.State, s sim.Entity, wing int) [2]float64 {
	c := float64(state.W) / 2
	l := math.Hypot(c-s.X, c-s.Y)
	if l == 0 {
		return [2]float64{s.X + 8, s.Y}
	}
	vx, vy := (c-s.X)/l, (c-s.Y)/l
	goalx, goaly := s.X+vx*7+float64(wing)*vy*2, s.Y+vy*7-float64(wing)*vx*2
	var best [2]float64
	d := math.Inf(1)
	for y := 1; y < state.H-1; y++ {
		for x := 1; x < state.W-1; x++ {
			if state.Terrain[x+y*state.W] != '.' {
				continue
			}
			p := [2]float64{float64(x) + .5, float64(y) + .5}
			near := math.Hypot(p[0]-s.X, p[1]-s.Y)
			if near < 5 || near > 9 {
				continue
			}
			if n := math.Hypot(p[0]-goalx, p[1]-goaly); n < d {
				d = n
				best = p
			}
		}
	}
	return best
}

// Actual localhost gzip GETs containing the deployed personalized SSE
// codec. Stable seed and workload; count gzip body only, not TCP or chunk
// framing. Start baselines prime the same compression level but are excluded.
func TestRouteMapsActualCompressedSSE(t *testing.T) {
	for _, id := range []string{"ring", "delta", "quarry", "dams"} {
		t.Run(id, func(t *testing.T) {
			n := newNetTest(t, false)
			host := n.enter("Ведущий", "")
			seats := []sessionReply{host}
			for i := 1; i < 4; i++ {
				seats = append(seats, n.enter(fmt.Sprintf("Разведчик%d", i), host.Snapshot.Code))
			}
			n.cmd(host.Token, fmt.Sprintf(`{"op":"settings","map":%q,"mode":"teams","objective":"elimination"}`, id), 200)
			n.cmd(host.Token, `{"op":"start"}`, 200)
			n.h.mu.Lock()
			rm := n.h.rooms[host.Snapshot.Code]
			var roster []sim.Player
			for _, p := range rm.seats {
				if p != nil {
					roster = append(roster, p.player)
				}
			}
			rm.game = sim.New(sim.Config{Map: id, Mode: "teams", Objective: "elimination", Seed: 0, Players: roster})
			n.h.mu.Unlock()
			for _, s := range seats {
				v := n.get(s.Token)
				for _, e := range v.Game.Entities {
					if e.Owner == v.You && e.Kind == "hq" {
						n.cmd(s.Token, fmt.Sprintf(`{"op":"train","ids":[%d],"kind":"scout"}`, e.ID), 200)
					}
				}
			}
			// No observers/developer calls are needed to give units or reveal fog.
			for range 106 {
				n.h.advance(time.Now())
			}
			feeds := make([]streamReader, 4)
			revs := make([]receivedFrame, 4)
			before := make([]int64, 4)
			for i, s := range seats {
				f := fixedZipFeed(t, n, s.Token)
				defer f.close()
				if !f.readDelta(&revs[i]).full || revs[i].snap.Game.Tick != 106 {
					t.Fatal("did not sample the same initial live tick")
				}
				feeds[i] = f
				for j := 0; j < i; j++ {
					requirePresenceNotification(t, n, seats[j].Token, feeds[j], &revs[j], s.Snapshot.You, i+1, false)
				}
			}
			// Start measuring the ordinary moving-tick frames only after the
			// verified presence notifications, before issuing any moves.
			for i, s := range seats {
				before[i] = feeds[i].raw.n
				v := revs[i].snap
				k := slices.IndexFunc(v.Game.Entities, func(e sim.Entity) bool { return e.Owner == v.You && e.Kind == "scout" })
				if k < 0 {
					t.Fatal("missing paid scout")
				}
				e := v.Game.Entities[k]
				target := probeArc(v.Game, e, i%2*2-1)
				if target[0] < (1) {
					t.Fatal("would not have a valid visible approach", id, v.You)
				}
				n.cmd(s.Token, fmt.Sprintf(`{"op":"move","ids":[%d],"x":%.1f,"y":%.1f}`, e.ID, target[0], target[1]), 200)
			}
			var simTime time.Duration
			for tick := 108; tick <= 126; tick += 2 {
				start := time.Now()
				n.h.advance(start)
				n.h.advance(start)
				simTime += time.Since(start)
				for i, f := range feeds {
					d := f.readDelta(&revs[i])
					if d.full || d.snap.Game.Tick != tick {
						t.Fatal("frame cadence changed", id, i, d.snap.Game.Tick)
					}
					// Rebuild the exact role-specific snapshot, not just coordinates.
					full := n.get(seats[i].Token)
					actual, _ := json.Marshal(d.snap.Game)
					want, _ := json.Marshal(full.Game)
					if !bytes.Equal(actual, want) {
						var a, b map[string]json.RawMessage
						_ = json.Unmarshal(actual, &a)
						_ = json.Unmarshal(want, &b)
						for k, x := range a {
							y := b[k]
							if bytes.Equal(x, y) {
								continue
							}
							t.Logf("field %s: stream %.210s (%d), full %.210s (%d)", k, x, len(x), y, len(y))
						}
						for k, y := range b {
							if a[k] == nil {
								t.Logf("missing field %s: full %.210s", k, y)
							}
						}
						t.Fatal("private SSE stream diverges from full", id, i, tick)
					}
					if !newMapPrivateView(d.snap) {
						t.Fatal("an invisible enemy entered the wire", id, i, tick)
					}
				}
			}
			var compression []int64
			for i, f := range feeds {
				compression = append(compression, f.raw.n-before[i])
			}
			t.Logf("4 real gzip compressed SSE bodies, 20 logical moving ticks after the full (excludes framing): %v; local step+personal views wall %v", compression, simTime)
		})
	}
}

func newMapPrivateView(s snapshot) bool {
	g := s.Game
	for _, e := range g.Entities {
		if e.Owner != s.You && e.Owner > 0 {
			i := int(e.Y)*g.W + int(e.X)
			if i < 0 || i >= len(g.Fog) || g.Fog[i] != '2' || len(e.Orders) > 0 || e.Action != "" {
				return false
			}
		}
	}
	return true
}

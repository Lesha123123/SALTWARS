package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"
)

// Leaving explicitly invalidates the last possible rejoin. A room of bots
// must not keep running, or repeated practice rounds consume the room cap.
func TestReleaseFinalHumanLeavesBots(t *testing.T) {
	n := newNetTest(t, false)
	for i := range maxRooms + 1 {
		a := n.enter(fmt.Sprintf("Игрок %d", i+1), "")
		n.cmd(a.Token, `{"op":"bot","kind":"add"}`, 200)
		n.cmd(a.Token, `{"op":"bot","kind":"add"}`, 200)
		n.cmd(a.Token, `{"op":"start"}`, 200)
		n.check(n.req("POST", "/api/leave", a.Token, `{}`), 200, nil)
		n.h.mu.Lock()
		remains := len(n.h.rooms) + len(n.h.sessions) + n.h.feeds
		n.h.mu.Unlock()
		if remains != 0 {
			t.Fatalf("round %d retained an orphan room: %d resources", i, remains)
		}
	}
}

// Simulate the same account in two tabs: one tab starts the next match; a
// delayed leave from the previous round must not resign the fresh round.
func TestReleaseStaleLeaveDoesNotResign(t *testing.T) {
	n := newNetTest(t, false)
	a := n.enter("Ян", "")
	b := n.enter("Лев", a.Snapshot.Code)
	n.cmd(a.Token, `{"op":"start"}`, 200)
	n.cmd(b.Token, `{"op":"resign"}`, 200)
	n.cmd(a.Token, `{"op":"again"}`, 200)
	n.cmd(a.Token, `{"op":"start"}`, 200)
	for _, tc := range []struct {
		round  string
		status int
	}{{"x", 400}, {"1", 409}, {"2", 200}} {
		r := n.req("POST", "/api/leave", b.Token, `{}`)
		r.Header.Set("X-Contour-Round", tc.round)
		n.check(r, tc.status, nil)
		phase := n.get(a.Token).Phase
		if (phase == "over") != (tc.status == 200) {
			t.Fatalf("change in wrong round: %s", phase)
		}
	}
}

func TestReleasePrivateBeforeLinkLocal(t *testing.T) {
	n := newNetTest(t, false)
	n.web.allowed["169.254.10.3"] = true
	req := httptest.NewRequest("GET", "http://127.0.0.1:8080/api/rules", nil)
	req.RemoteAddr = "127.0.0.1:6178"
	if got := n.web.lanURLs(req); !slices.Equal(got, []string{"http://192.168.53.20:8080", "http://169.254.10.3:8080"}) {
		t.Fatalf("LAN invite order %v", got)
	}
	req.RemoteAddr = "192.168.53.30:5234"
	if got := n.web.lanURLs(req); len(got) != 0 {
		t.Fatal("LAN client should not see the server's other interfaces")
	}
}

func TestReleaseTabCloseAndOwnership(t *testing.T) {
	n := newNetTest(t, false)
	a := n.enter("Один", "")
	b := n.enter("Два", a.Snapshot.Code)
	one, clone, peer := n.readFeed(a.Token, true, true), n.readFeed(a.Token, false, true), n.readFeed(b.Token, true, true)
	one.close()
	waitUntil(t, func() bool { n.h.mu.Lock(); defer n.h.mu.Unlock(); return n.h.feeds == 2 })
	n.h.advance(time.Now().Add(3 * time.Second))
	if s := n.get(b.Token); s.Host != 1 || !s.Players[0].Connected {
		t.Fatal("one closed tab incorrectly transferred the room")
	}
	n.pulse(a.Token, one.lease, 409)
	n.pulse(a.Token, clone.lease, 204)
	clone.close()
	peer.find(func(s snapshot) bool { return !s.Players[0].Connected })
	n.h.advance(time.Now().Add(3 * time.Second))
	peer.find(func(s snapshot) bool { return s.Host == s.You })
	back := n.readFeed(a.Token, true, true)
	s := back.find(func(s snapshot) bool { return s.Players[0].Connected })
	if s.Host != 2 || s.You != 1 || len(s.Players) != 2 {
		t.Fatal("returning browser duplicated a seat or stole host rights")
	}
	n.cmd(a.Token, `{"op":"start"}`, 403)
	n.cmd(b.Token, `{"op":"start"}`, 200)
}

func TestReleaseModesAndPersonalWire(t *testing.T) {
	for _, m := range []string{"ring", "delta"} {
		for _, mode := range []string{"ffa", "teams"} {
			t.Run(m+"/"+mode, func(t *testing.T) {
				n := newNetTest(t, false)
				a := n.enter("Ноль", "")
				code := a.Snapshot.Code
				p := []sessionReply{a}
				gap := n.enter("Уйду", code)
				for i := range 3 {
					p = append(p, n.enter(fmt.Sprintf("Гость %d", i), code))
				}
				n.check(n.req("POST", "/api/leave", gap.Token, `{}`), 200, nil)
				for _, next := range []string{"teams", "ffa", mode} {
					n.cmd(a.Token, fmt.Sprintf(`{"op":"settings","map":%q,"mode":%q,"minutes":10}`, m, next), 200)
					s := n.get(a.Token)
					for i, v := range s.Players {
						want := v.ID
						if next == "teams" {
							want = 1 + i%2
						}
						if v.Team != want || s.Config.Mode != next {
							t.Fatalf("seat %d, team %d want %d mode %s", v.ID, v.Team, want, next)
						}
					}
				}
				n.cmd(a.Token, `{"op":"start"}`, 200)
				n.cmd(a.Token, `{"op":"ping","x":20,"y":20}`, 200)
				var units [4]int
				for i, sp := range p {
					s := n.get(sp.Token)
					unit := 0
					for _, e := range s.Game.Entities {
						if e.Owner == s.You && e.Kind == "worker" {
							unit = e.ID
						}
					}
					if unit < 1 {
						t.Fatal("missing own worker")
					}
					units[i] = unit
				}
				for i, sp := range p {
					f := n.readFeed(sp.Token, i%2 == 0, true)
					s := f.find(func(s snapshot) bool { return s.Phase == "game" })
					if s.Config.Map != m || s.Config.Mode != mode || s.You != sp.Snapshot.You || len(s.Players) != 4 {
						t.Fatal("wire mode or ID mismatch")
					}
					ownTeam := s.Players[i].Team
					ping := false
					for _, e := range s.Game.Events {
						if e.Kind == "ping" {
							ping = true
						}
					}
					if ping != (s.Players[0].Team == ownTeam) {
						t.Fatal("ping audience")
					}
					if len(s.Game.Fog) != s.Game.W*s.Game.H || len(s.Game.Fog) != len(s.Game.Terrain) {
						t.Fatal("invalid visibility")
					}
					for j, v := range []byte(s.Game.Fog) {
						if v == '0' && s.Game.Terrain[j] != '?' {
							t.Fatal("hidden terrain included")
						}
					}
					seen := map[int]bool{}
					for _, e := range s.Game.Entities {
						seen[e.ID] = true
						cell := int(e.Y)*s.Game.W + int(e.X)
						if e.Owner != s.You && (cell < 0 || cell >= len(s.Game.Fog) || s.Game.Fog[cell] != '2') {
							t.Fatal("invisible foreign object on wire")
						}
						if e.Owner != s.You && (len(e.Queue)+len(e.Orders)+len(e.NextOrders)+len(e.Produces) > 0 || e.Rally != nil || e.Patrol != nil ||
							e.Holding || e.Reserve != "" || e.ReserveSec != 0 || e.Action != "" || e.Target != 0 || e.DX != 0 || e.DY != 0) {
							t.Fatal("other orders visible")
						}
					}
					for j, v := range s.Players {
						if seen[units[j]] != (v.Team == ownTeam) {
							t.Fatal("wrong visibility at start")
						}
						if i != j {
							n.cmd(sp.Token, fmt.Sprintf(`{"op":"stop","ids":[%d]}`, units[j]), 409)
						}
					}
					for _, sc := range s.Game.Scores {
						if sc.ID != s.You && (sc.Made != 0 || sc.Mined != 0 || sc.Kills != 0) {
							t.Fatal("private stats visible")
						}
					}
				}
			})
		}
	}
}

func TestReleaseCapacityAndRecovery(t *testing.T) {
	n := newNetTest(t, false)
	var seats []sessionReply
	for room := range maxRooms {
		code := ""
		for player := range maxPlayers {
			a := n.enter(fmt.Sprintf("Сектор %d игрок %d", room, player), code)
			code = a.Snapshot.Code
			seats = append(seats, a)
			// Capacity and HTTP rate limiting are independent. Reset the latter in this fixture.
			n.web.rateMu.Lock()
			clear(n.web.joins)
			n.web.rateMu.Unlock()
		}
		n.check(n.req(http.MethodPost, "/api/session", "", fmt.Sprintf(`{"name":"Лишний","code":%q}`, code)), 409, nil)
	}
	n.check(n.req(http.MethodPost, "/api/session", "", `{"name":"Запасной"}`), 429, nil)
	// Register subscribers, but do not spin up 128 stream encoders for this unit check.
	now := time.Now()
	var first *feed
	for i, p := range seats {
		f, e := n.h.watch(p.Token, now, true)
		if e != nil {
			t.Fatal(e)
		}
		if i == 0 {
			first = f
		}
	}
	if _, e := n.h.watch(seats[0].Token, now, true); e == nil {
		t.Fatal("process-wide stream cap ignored")
	}
	n.h.unwatch(seats[0].Token, first, now)
	if _, e := n.h.watch(seats[0].Token, now, true); e != nil {
		t.Fatal(e)
	}
	n.h.close()
	if n.h.feeds != 0 || len(n.h.sessions) != 0 || len(n.h.rooms) != 0 {
		t.Fatal("shutdown left subscribers")
	}
}

func TestReleaseReadySwapAndReset(t *testing.T) {
	n := newNetTest(t, false)
	var clients []sessionReply
	code := ""
	for i := range 8 {
		a := n.enter(fmt.Sprintf("Север %d", i+1), code)
		clients = append(clients, a)
		code = a.Snapshot.Code
	}
	host := clients[0].Token
	guest := clients[1].Token
	next := clients[2].Token
	mark := func(token string) { n.cmd(token, `{"op":"ready","kind":"on"}`, 200) }
	assertReady := func(ids ...int) {
		t.Helper()
		for _, p := range n.get(host).Players {
			if p.Ready != slices.Contains(ids, p.ID) {
				t.Fatalf("expected ready=%v, got %d: %t", ids, p.ID, p.Ready)
			}
		}
	}
	assertReady(1)
	n.cmd(guest, `{"op":"ready","kind":"maybe"}`, 400)
	mark(guest)
	assertReady(1, 2)
	n.cmd(guest, `{"op":"ready","kind":"off"}`, 200)
	assertReady(1)
	mark(guest)
	n.cmd(host, `{"op":"swap","ids":[2,3]}`, 400)
	n.cmd(host, `{"op":"settings","map":"ring","mode":"teams","minutes":15}`, 200)
	assertReady(1)
	mark(guest)
	mark(next)
	mark(clients[3].Token)
	assertReady(1, 2, 3, 4)
	n.cmd(guest, `{"op":"self","faction":"forge","team":1}`, 409)
	n.cmd(guest, `{"op":"swap","ids":[2,3]}`, 403)
	n.cmd(host, `{"op":"swap","ids":[2,4]}`, 409)
	n.cmd(host, `{"op":"swap","ids":[2,99]}`, 409)
	assertReady(1, 2, 3, 4)
	n.cmd(host, `{"op":"swap","ids":[2,3]}`, 200)
	assertReady(1, 4)
	roster := n.get(guest).Players
	if roster[1].Team != 1 || roster[2].Team != 2 {
		t.Fatal("swap did not preserve teams")
	}
	mark(guest)
	n.cmd(guest, `{"op":"self","faction":"prism","team":1}`, 200)
	assertReady(1, 4)
	mark(guest)
	n.cmd(host, `{"op":"settings","map":"delta","mode":"teams","minutes":15}`, 200)
	assertReady(1)
	mark(next)
	n.cmd(host, `{"op":"settings","map":"delta","mode":"teams","minutes":10}`, 200)
	assertReady(1)
	mark(guest)
	n.cmd(host, `{"op":"settings","map":"delta","mode":"teams","minutes":10}`, 200)
	assertReady(1, 2)
	n.cmd(host, `{"op":"start"}`, 200)
	assertReady()
	for _, i := range []int{0, 1, 4, 6} {
		n.cmd(clients[i].Token, `{"op":"resign"}`, 200)
	}
	n.cmd(host, `{"op":"again"}`, 200)
	assertReady(1)
}

func TestReleaseReadyReconnectAndBotName(t *testing.T) {
	n := newNetTest(t, false)
	a := n.enter("Альфа", "")
	n.check(n.req("POST", "/api/session", "", `{"name":"бОт 2","code":"`+a.Snapshot.Code+`"}`), 400, nil)
	n.cmd(a.Token, `{"op":"bot","kind":"add"}`, 200)
	b := n.enter("Вега", a.Snapshot.Code)
	host, first := n.readFeed(a.Token, false), n.readFeed(b.Token, false, true)
	host.find(func(s snapshot) bool { return len(s.Players) == 3 })
	n.cmd(b.Token, `{"op":"ready","kind":"on"}`, 200)
	s := n.get(b.Token)
	if !s.Players[2].Ready || !s.Players[1].Ready || !s.Players[1].Bot || s.Players[1].Name != "Бот 2" {
		t.Fatal("invalid ready/AI labelling")
	}
	rev := s.ReadyRev
	first.close()
	host.find(func(s snapshot) bool { return !s.Players[2].Connected })
	second := n.readFeed(b.Token, true, true)
	back := second.find(func(s snapshot) bool { return s.Players[2].Connected })
	if back.ReadyRev == rev || back.Players[2].Ready {
		t.Fatal("reconnected guest was silently ready")
	}
	n.cmd(b.Token, fmt.Sprintf(`{"op":"ready","kind":"on","readyRev":%d}`, rev), 409)
	n.cmd(b.Token, fmt.Sprintf(`{"op":"ready","kind":"on","readyRev":%d}`, back.ReadyRev), 200)
	n.cmd(a.Token, `{"op":"settings","map":"delta","mode":"ffa","minutes":10}`, 200)
	n.cmd(b.Token, fmt.Sprintf(`{"op":"ready","kind":"on","readyRev":%d}`, back.ReadyRev), 409)
	if n.get(a.Token).Players[2].Ready {
		t.Fatal("stale mark restored ready")
	}
	n.cmd(a.Token, `{"op":"settings","map":"delta","mode":"teams","minutes":10}`, 200)
	n.cmd(a.Token, `{"op":"swap","ids":[2,3]}`, 200)
	if p := n.get(b.Token).Players[1]; !p.Bot || p.Team != 1 || !p.Ready {
		t.Fatal("bot swap/ready")
	}
}

// Encoder writes into the stream directly; gzip and identity must still send
// byte-identical single-line JSON frames followed by a blank line.
func TestReleaseSSEByteParity(t *testing.T) {
	n := newNetTest(t, false)
	a := n.enter("Ведущий 2", "")
	b := n.enter("Гость", a.Snapshot.Code)
	n.cmd(a.Token, `{"op":"settings","map":"delta","mode":"teams","minutes":10}`, 200)
	n.cmd(a.Token, `{"op":"start"}`, 200)
	n.cmd(a.Token, `{"op":"ping","x":33,"y":32}`, 200)
	for _, zipped := range []bool{false, true} {
		for _, token := range []string{a.Token, b.Token} {
			actual := n.readFeed(token, zipped)
			want, _ := json.Marshal(n.get(token))
			for j, line := range []string{"event: snapshot\n", "data: " + string(want) + "\n", "\n"} {
				got, err := actual.reader.ReadString('\n')
				if err != nil || got != line {
					t.Fatalf("gzip=%v line=%d len=%d want=%d err=%v", zipped, j, len(got), len(line), err)
				}
			}
			actual.close()
			waitUntil(t, func() bool { n.h.mu.Lock(); defer n.h.mu.Unlock(); return n.h.feeds == 0 })
		}
	}
}

package main

import (
	"bufio"
	"compress/gzip"
	"context"
	"contour/sim"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

type netTest struct {
	t      *testing.T
	h      *hub
	web    *webServer
	host   *httptest.Server
	client *http.Client
}

func newNetTest(t *testing.T, run bool) netTest {
	t.Helper()
	web, err := fs.Sub(embedded, "web")
	if err != nil {
		t.Fatal(err)
	}
	h := newHub()
	handler := newWeb(h, web, map[string]bool{"127.0.0.1": true, "192.168.53.20": true, "203.0.113.1": true}, embedded)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	if run {
		stop := make(chan struct{})
		go h.run(stop)
		t.Cleanup(func() { close(stop) })
	}
	return netTest{t: t, h: h, web: handler, host: server, client: server.Client()}
}

func (n netTest) req(method, endpoint, token, body string) *http.Request {
	n.t.Helper()
	r, err := http.NewRequest(method, n.host.URL+endpoint, strings.NewReader(body))
	if err != nil {
		n.t.Fatal(err)
	}
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	if method == "POST" {
		r.Header.Set("Content-Type", "application/json")
	}
	return r
}

func (n netTest) check(r *http.Request, status int, dest any) {
	n.t.Helper()
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	reply, err := n.client.Do(r.WithContext(ctx))
	if err != nil {
		n.t.Fatal(err)
	}
	defer reply.Body.Close()
	b, _ := io.ReadAll(reply.Body)
	if reply.StatusCode != status {
		n.t.Fatalf("%s %s: got %d want %d, body %s", r.Method, r.URL.Path, reply.StatusCode, status, b)
	}
	if dest != nil {
		if err := json.Unmarshal(b, dest); err != nil {
			n.t.Fatalf("decode: %v, %s", err, b)
		}
	}
	if status >= 400 && !strings.Contains(string(b), `"error"`) {
		n.t.Fatalf("unexpected error reply: %s", b)
	}
}

func (n netTest) enter(name, code string) sessionReply {
	n.t.Helper()
	payload, _ := json.Marshal(map[string]string{"name": name, "code": code})
	var reply sessionReply
	n.check(n.req("POST", "/api/session", "", string(payload)), 200, &reply)
	if !validCode(reply.Snapshot.Code) || len(reply.Token) != 43 || reply.Snapshot.Game != nil || reply.Snapshot.Phase != "lobby" {
		n.t.Fatalf("invalid session %+v", reply.Snapshot)
	}
	return reply
}

func (n netTest) get(token string) snapshot {
	n.t.Helper()
	var snap snapshot
	n.check(n.req("GET", "/api/resume", token, ""), 200, &snap)
	return snap
}

func (n netTest) cmd(token, payload string, status int) {
	n.t.Helper()
	n.check(n.req("POST", "/api/cmd", token, payload), status, nil)
}

type streamReader struct {
	t          *testing.T
	reader     *bufio.Reader
	raw        *countedReader
	lease      string
	keepalives *int
	motion     bool
	cells      bool
	close      func()
}

type countedReader struct {
	r io.Reader
	n int64
}

func (c *countedReader) Read(b []byte) (int, error) {
	n, err := c.r.Read(b)
	c.n += int64(n)
	return n, err
}

func (n netTest) readFeed(token string, zipped bool, leases ...bool) streamReader {
	n.t.Helper()
	req := n.req("GET", "/api/events", token, "")
	ctx, cancel := context.WithTimeout(req.Context(), 26*time.Second)
	n.t.Cleanup(cancel)
	encoding := "identity"
	if zipped {
		encoding = "gzip"
	}
	req.Header.Set("Accept-Encoding", encoding)
	if len(leases) > 0 && leases[0] {
		req.Header.Set("X-Contour-Heartbeat", "1")
	}
	if len(leases) > 1 && leases[1] {
		req.Header.Set("X-Contour-Delta", "1")
	}
	if len(leases) > 2 && leases[2] {
		req.Header.Set("X-Contour-Motion", "1")
	}
	res, err := n.client.Do(req.WithContext(ctx))
	if err != nil {
		n.t.Fatal(err)
	}
	n.t.Cleanup(func() { res.Body.Close() })
	if res.StatusCode != 200 {
		n.t.Fatalf("events status: %d", res.StatusCode)
	}
	want := ""
	if zipped {
		want = "gzip"
	}
	if got := res.Header.Get("Content-Encoding"); got != want {
		n.t.Fatalf("encoding %q want %q", got, want)
	}
	if d := res.Header.Get("X-Contour-Delta") == "1"; d != (len(leases) > 1 && leases[1]) {
		n.t.Fatal("unexpected SSE delta negotiation")
	}
	motion := res.Header.Get("X-Contour-Motion") == "1"
	if motion != (len(leases) > 2 && leases[1] && leases[2]) {
		n.t.Fatal("unexpected SSE motion negotiation")
	}
	counter := &countedReader{r: res.Body}
	var r io.Reader = counter
	if zipped {
		z, err := gzip.NewReader(r)
		if err != nil {
			n.t.Fatal(err)
		}
		r = z
	}
	lease := res.Header.Get("X-Contour-Lease")
	if len(leases) > 0 && leases[0] && len(lease) != 43 {
		n.t.Fatalf("wrong lease header: %q", lease)
	}
	return streamReader{t: n.t, reader: bufio.NewReader(r), raw: counter, lease: lease, keepalives: new(int), motion: motion, close: func() { cancel(); res.Body.Close() }}
}

func (n netTest) pulse(token, lease string, status int) {
	n.t.Helper()
	n.check(n.req("POST", "/api/pulse", token, `{"lease":"`+lease+`"}`), status, nil)
}

func (f streamReader) find(test func(snapshot) bool) snapshot {
	f.t.Helper()
	for {
		meta, err := f.reader.ReadString('\n')
		if err != nil {
			f.t.Fatalf("stream metadata: %v", err)
		}
		if meta != "event: snapshot\n" {
			continue
		}
		line, err := f.reader.ReadString('\n')
		if err != nil {
			f.t.Fatalf("stream line: %v", err)
		}
		if !strings.HasPrefix(line, "data: ") {
			f.t.Fatalf("invalid event %q", line)
		}
		if strings.Contains(line, `"token"`) {
			f.t.Fatal("snapshot includes a token")
		}
		var s snapshot
		if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &s); err != nil {
			f.t.Fatalf("event decode: %v", err)
		}
		if test(s) {
			return s
		}
	}
}

func waitUntil(t *testing.T, f func() bool) {
	t.Helper()
	end := time.Now().Add(2 * time.Second)
	for !f() {
		if time.Now().After(end) {
			t.Fatal("condition was not met")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestLobbyTeamsAndRound(t *testing.T) {
	n := newNetTest(t, true)
	alfa := n.enter("Альфа 02", "")
	a := n.readFeed(alfa.Token, false)
	bravo := n.enter("Браво", strings.ToLower(alfa.Snapshot.Code))
	b := n.readFeed(bravo.Token, true)
	third := n.enter("Третий", alfa.Snapshot.Code)
	c := n.readFeed(third.Token, false)
	if c.find(func(s snapshot) bool { return len(s.Players) == 3 }).You != 3 {
		t.Fatal("seat id")
	}
	n.cmd(alfa.Token, `{"op":"settings","map":"ring","mode":"teams","minutes":10}`, 200)
	n.cmd(bravo.Token, `{"op":"start"}`, 403)
	n.cmd(alfa.Token, `{"op":"start"}`, 409)
	n.cmd(alfa.Token, `{"op":"bot","kind":"add"}`, 200)
	n.cmd(alfa.Token, `{"op":"start"}`, 200)
	m := a.find(func(s snapshot) bool { return s.Phase == "game" })
	if m.Game == nil || m.Game.EndTick != 10*60*sim.Hz || len(m.Players) != 4 || m.Config.Mode != "teams" || !m.Players[3].Bot {
		t.Fatalf("started round %+v", m)
	}
	if b.find(func(s snapshot) bool { return s.Phase == "game" }).You != 2 {
		t.Fatal("lost seat #2")
	}
	x := n.req("POST", "/api/session", "", `{"name":"Новый","code":"`+alfa.Snapshot.Code+`"}`)
	n.check(x, 409, nil)
	n.cmd(alfa.Token, `{"op":"resign"}`, 200)
	n.cmd(third.Token, `{"op":"resign"}`, 200)
	out := b.find(func(s snapshot) bool { return s.Phase == "over" })
	if !out.Game.Over || out.Game.Winner != 2 {
		t.Fatalf("wrong result %+v", out.Game)
	}
	n.cmd(bravo.Token, `{"op":"again"}`, 403)
	n.cmd(alfa.Token, `{"op":"again"}`, 200)
	if snap := a.find(func(s snapshot) bool { return s.Phase == "lobby" }); snap.Game != nil || len(snap.Players) != 4 {
		t.Fatalf("failed to restart lobby %+v", snap)
	}
}

func TestPersonalStreamsAndGameReconnect(t *testing.T) {
	n := newNetTest(t, true)
	alfa := n.enter("Маяк", "")
	bravo := n.enter("Порт", alfa.Snapshot.Code)
	a := n.readFeed(alfa.Token, true)
	b := n.readFeed(bravo.Token, false)
	n.cmd(alfa.Token, `{"op":"start"}`, 200)
	started := func(s snapshot) bool { return s.Phase == "game" && s.Game != nil }
	firstA, firstB := a.find(started), b.find(started)
	var workerA, workerB sim.Entity
	for _, test := range []struct {
		s      snapshot
		worker *sim.Entity
	}{{firstA, &workerA}, {firstB, &workerB}} {
		for _, e := range test.s.Game.Entities {
			if e.Owner != 0 && e.Owner != test.s.You {
				t.Fatalf("initial FFA fog leaked an entity %+v", e)
			}
			if e.Owner == test.s.You && e.Kind == "worker" {
				*test.worker = e
			}
		}
	}
	if workerA.ID <= 0 || workerB.ID <= 0 || workerA.ID == workerB.ID {
		t.Fatalf("worker IDs %+v %+v", workerA, workerB)
	}
	move := func(e sim.Entity) string {
		return fmt.Sprintf(`{"op":"move","ids":[%d],"x":%g,"y":%g}`, e.ID, e.X, e.Y)
	}
	n.cmd(alfa.Token, move(workerB), 409)
	n.cmd(alfa.Token, move(workerA), 200)
	lastB := b.find(func(s snapshot) bool { return started(s) && s.Game.Tick >= 2 })
	b.close()
	waitUntil(t, func() bool { return !n.get(alfa.Token).Players[1].Connected })
	b2 := n.readFeed(bravo.Token, true)
	resumed := b2.find(func(s snapshot) bool { return started(s) && s.Game.Tick > lastB.Game.Tick })
	if resumed.You != lastB.You || !resumed.Players[1].Connected || resumed.Code != lastB.Code {
		t.Fatalf("lost seat %+v", resumed)
	}
	n.check(n.req("POST", "/api/leave", bravo.Token, `{}`), 200, nil)
	n.check(n.req("GET", "/api/resume", bravo.Token, ""), 401, nil)
	finish := a.find(func(s snapshot) bool { return s.Phase == "over" })
	if finish.Game.Winner != firstA.You || !finish.Game.Over || finish.Players[1].Connected {
		t.Fatalf("bad exit %+v", finish)
	}
	n.cmd(alfa.Token, `{"op":"again"}`, 200)
	if lobby := a.find(func(s snapshot) bool { return s.Phase == "lobby" }); len(lobby.Players) != 1 {
		t.Fatalf("left seat persisted in next lobby %+v", lobby)
	}
	n.check(n.req("POST", "/api/leave", alfa.Token, `{}`), 200, nil)
	n.check(n.req("GET", "/api/resume", alfa.Token, ""), 401, nil)
	n.check(n.req("POST", "/api/session", "", `{"name":"Новый","code":"`+alfa.Snapshot.Code+`"}`), 404, nil)
}

func TestLobbyDisconnectGraceAndHostHandoff(t *testing.T) {
	n := newNetTest(t, false)
	alfa := n.enter("Альфа", "")
	bravo := n.enter("Браво", alfa.Snapshot.Code)
	a := n.readFeed(alfa.Token, false)
	b := n.readFeed(bravo.Token, false)
	a.close()
	b.find(func(s snapshot) bool { return !s.Players[0].Connected })
	if snap := n.get(bravo.Token); snap.Host != alfa.Snapshot.You {
		t.Fatal("host handoff before grace")
	}
	n.h.advance(time.Now().Add(3 * time.Second))
	s := b.find(func(s snapshot) bool { return s.Host == s.You })
	if s.You != bravo.Snapshot.You {
		t.Fatal("host handoff incorrect")
	}
	a2 := n.readFeed(alfa.Token, true)
	recovered := a2.find(func(s snapshot) bool { return s.Players[0].Connected })
	if recovered.You != alfa.Snapshot.You || recovered.Host != bravo.Snapshot.You {
		t.Fatal("resume replaced identity or current host")
	}
	a2.close()
	b.find(func(s snapshot) bool { return !s.Players[0].Connected })
	n.h.advance(time.Now().Add(46 * time.Second))
	n.check(n.req("GET", "/api/resume", alfa.Token, ""), 401, nil)
	if snap := n.get(bravo.Token); len(snap.Players) != 1 || snap.Players[0].ID != 2 {
		t.Fatalf("incorrect grace cleanup %+v", snap)
	}
	n.check(n.req("POST", "/api/leave", bravo.Token, `{}`), 200, nil)
	n.h.mu.Lock()
	defer n.h.mu.Unlock()
	if len(n.h.rooms) != 0 || len(n.h.sessions) != 0 || n.h.feeds != 0 {
		t.Fatal("room or feeds leaked")
	}
}

func TestNetworkValidation(t *testing.T) {
	n := newNetTest(t, false)
	s := n.enter("Олег", "")
	for _, tc := range []struct {
		path, body string
		status     int
	}{
		{"/api/session", `{}`, 400},
		{"/api/session", `null`, 400},
		{"/api/session", `{"name":"Но<вый"}`, 400},
		{"/api/session", `{"name":"&lt;fragment&gt;"}`, 400},
		{"/api/session", `{"name":"x\u202Ey"}`, 400},
		{"/api/session", `{"name":"a  b"}`, 400},
		{"/api/session", `{"name":"a","code":"ZZO111"}`, 400},
		{"/api/session", `{"name":"олег","code":"` + s.Snapshot.Code + `"}`, 409},
		{"/api/session", `{"name":"Новый","x":1}`, 400},
		{"/api/session", `{"name":"Новый"}{}`, 400},
		{"/api/session", `{"name":"` + strings.Repeat("x", maxPayload) + `"}`, 413},
		{"/api/cmd", `{"op":"self","faction":"?"}`, 400},
		{"/api/cmd", `{"op":"bot","kind":"remove","target":32}`, 400},
		{"/api/cmd", `{"op":"settings","map":"ring","mode":"invalid","minutes":100}`, 400},
		{"/api/leave", `{"token":"not accepted"}`, 400},
	} {
		n.check(n.req("POST", tc.path, s.Token, tc.body), tc.status, nil)
	}
	r := n.req("POST", "/api/cmd", s.Token, `{}`)
	r.Header.Set("Origin", "http://different.local")
	n.check(r, 403, nil)
	r = n.req("OPTIONS", "/api/session", "", "")
	r.Header.Set("Origin", "http://different.local")
	r.Header.Set("Access-Control-Request-Method", "POST")
	cors, err := n.client.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	cors.Body.Close()
	if cors.StatusCode != 403 || cors.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("foreign-origin preflight was not denied")
	}
	r = n.req("GET", "/api/rules", "", "")
	r.Host = "not-a-local-ip.example"
	n.check(r, 403, nil)
	r = n.req("POST", "/api/session", "", `{"name":"Другая"}`)
	r.Header.Set("Content-Type", "text/plain")
	n.check(r, 415, nil)
	n.check(n.req("GET", "/api/resume?token="+s.Token, "", ""), 401, nil)
	n.check(n.req("GET", "/api/leave", s.Token, ""), 405, nil)
	n.check(n.req("GET", "/api/unknown", s.Token, ""), 404, nil)
	var rules struct {
		sim.Rules
		URLs []string `json:"urls"`
	}
	n.check(n.req("GET", "/api/rules", "", ""), 200, &rules)
	if len(rules.Maps) < 1 || len(rules.URLs) != 1 || !strings.HasPrefix(rules.URLs[0], "http://192.168.53.20:") {
		t.Fatalf("rules discovery response %+v", rules.URLs)
	}
	var nonLocal struct {
		URLs []string `json:"urls"`
	}
	r = n.req("GET", "/api/rules", "", "")
	r.Host = "192.168.53.20:3000"
	n.check(r, 200, &nonLocal)
	if len(nonLocal.URLs) != 0 {
		t.Fatalf("unexpected discovery on LAN URL %+v", nonLocal.URLs)
	}
}

func TestJoinAndCommandLimits(t *testing.T) {
	n := newNetTest(t, false)
	s := n.enter("Ведущий", "")
	future := time.Now().Add(2 * time.Second)
	for range 96 {
		if !n.web.allowEnter("127.0.0.1:12300", future) {
			t.Fatal("join limit engaged below its burst")
		}
	}
	r := n.req("POST", "/api/session", "", `{"name":"Следующий"}`)
	r.Header.Set("X-Forwarded-For", "192.0.2.128")
	n.check(r, 429, nil)
	if !n.web.allowEnter("127.0.0.1:45600", future.Add(time.Second)) {
		t.Fatal("join budget did not replenish for the same IP")
	}

	now := time.Now()
	cmd := wireCommand{Op: "settings", Map: "ring", Mode: "ffa", Minutes: 10}
	for range 24 {
		if err := n.h.command(s.Token, cmd, now, nil); err != nil {
			t.Fatalf("premature command limit: %v", err)
		}
	}
	if p, ok := n.h.command(s.Token, cmd, now, nil).(*problem); !ok || p.status != 429 {
		t.Fatal("command limit did not engage")
	}
	if err := n.h.command(s.Token, cmd, now.Add(time.Second), nil); err != nil {
		t.Fatalf("command budget did not replenish: %v", err)
	}

	f1 := n.readFeed(s.Token, true)
	n.readFeed(s.Token, true)
	n.readFeed(s.Token, true)
	n.check(n.req("GET", "/api/events", s.Token, ""), 429, nil)
	f1.close()
	waitUntil(t, func() bool { n.h.mu.Lock(); defer n.h.mu.Unlock(); return n.h.feeds == 2 })
	n.readFeed(s.Token, true)
}

func TestOccupiedDefaultPortFallsBack(t *testing.T) {
	// Exercise a real address-in-use on loopback, never bind public interfaces
	// from a test. Keep advertised default strings under test via the seam.
	busy, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	var attempted []string
	fakeListening := func(network, address string) (net.Listener, error) {
		attempted = append(attempted, network+" "+address)
		if address == homeAddr || address == "127.0.0.1:3000" {
			return net.Listen(network, busy.Addr().String())
		}
		return net.Listen(network, "127.0.0.1:0")
	}
	p, fallback, err := listenContour(homeAddr, fakeListening)
	if err != nil || p == nil || !fallback {
		t.Fatalf("fallback=%t addr=%v err=%v", fallback, p, err)
	}
	defer p.Close()
	if len(attempted) != 2 || attempted[0] != "tcp4 0.0.0.0:3000" || attempted[1] != "tcp4 0.0.0.0:8080" {
		t.Fatalf("unexpected bind sequence %v", attempted)
	}
	attempted = nil
	o, fallback, err := listenContour("127.0.0.1:3000", fakeListening)
	if o != nil {
		o.Close()
	}
	if err == nil || fallback || len(attempted) != 1 {
		t.Fatalf("explicit port must not silently change. attempts=%v fallback=%t err=%v", attempted, fallback, err)
	}
}

func TestEmbeddedGameEntry(t *testing.T) {
	n := newNetTest(t, false)
	for endpoint, mime := range map[string]string{
		"/":                   "text/html",
		"/app.js":             "text/javascript",
		"/net.js":             "text/javascript",
		"/game.js":            "text/javascript",
		"/lobby.css":          "text/css",
		"/game.css":           "text/css",
		"/assets/Manrope.ttf": "font/ttf",
		"/assets/plateau.svg": "image/svg+xml",
		"/assets/delta.svg":   "image/svg+xml",
		"/assets/quarry.svg":  "image/svg+xml",
		"/assets/dams.svg":    "image/svg+xml",
	} {
		r, err := n.client.Do(n.req("HEAD", endpoint, "", ""))
		if err != nil {
			t.Fatalf("%s: %v", endpoint, err)
		}
		r.Body.Close()
		if r.StatusCode != 200 || !strings.HasPrefix(r.Header.Get("Content-Type"), mime) {
			t.Errorf("%s: status=%d type=%q", endpoint, r.StatusCode, r.Header.Get("Content-Type"))
		}
	}
	for _, path := range []string{"/assets", "/http.go"} {
		r, err := n.client.Do(n.req("GET", path, "", ""))
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		if r.StatusCode != 404 {
			t.Errorf("unexpected embedded path %s: %d", path, r.StatusCode)
		}
	}
}

func TestIdleGzipKeepalive(t *testing.T) {
	n := newNetTest(t, true)
	a := n.enter("Ведущий", "")
	s := n.readFeed(a.Token, true)
	s.find(func(snapshot) bool { return true })
	for range 2 {
		for {
			line, err := s.reader.ReadString('\n')
			if err != nil {
				t.Fatalf("idle stream terminated before keepalive: %v", err)
			}
			if line == ": keepalive\n" {
				break
			}
		}
	}
	n.cmd(a.Token, `{"op":"bot","kind":"add"}`, 200)
	if got := s.find(func(s snapshot) bool { return len(s.Players) == 2 }); !got.Players[1].Bot {
		t.Fatal("bot missing after idle stream")
	}
}

func TestSilentLinkExpiryLeavesSeatAndHandsOff(t *testing.T) {
	n := newNetTest(t, true)
	a := n.enter("Ведущий", "")
	b := n.enter("Сосед", a.Snapshot.Code)
	// No close or context cancellation is sent on the old connection. It
	// remains open and produces events, while the lease stops being renewed.
	hanging := n.readFeed(a.Token, true, true)
	hanging.find(func(s snapshot) bool { return s.Host == a.Snapshot.You })
	good := n.readFeed(b.Token, true)
	good.find(func(s snapshot) bool { return len(s.Players) == 2 && s.Players[0].Connected })
	n.pulse(a.Token, hanging.lease, 204)
	start := time.Now()
	good.find(func(s snapshot) bool { return !s.Players[0].Connected })
	if d := time.Since(start); d < leasePeriod-200*time.Millisecond || d > leasePeriod+3*time.Second {
		t.Fatalf("unexpected silent disconnect duration %v", d)
	}
	n.cmd(a.Token, `{"op":"start"}`, 409)
	switched := good.find(func(s snapshot) bool { return s.Host == b.Snapshot.You })
	if switched.Players[0].ID != a.Snapshot.You || switched.Players[0].Connected {
		t.Fatalf("lost or reassigned old seat after timeout: %+v", switched)
	}
	a2 := n.readFeed(a.Token, true, true)
	restored := a2.find(func(s snapshot) bool { return s.You == a.Snapshot.You && s.Players[0].Connected })
	if restored.Host != b.Snapshot.You || restored.Code != a.Snapshot.Code || hanging.lease == a2.lease {
		t.Fatalf("bad restoration: %+v", restored)
	}
	n.pulse(a.Token, hanging.lease, 409)
	n.pulse(b.Token, a2.lease, 409)
	n.pulse(a.Token, a2.lease, 204)
	n.cmd(a.Token, `{"op":"start"}`, 403)
	n.cmd(b.Token, `{"op":"start"}`, 200)
}

func TestLatestFeedDoesNotBlockSim(t *testing.T) {
	n := newNetTest(t, false)
	first := n.enter("Ведущий", "")
	second := n.enter("Гость", first.Snapshot.Code)
	f, err := n.h.watch(first.Token, time.Now(), false)
	if err != nil {
		t.Fatal(err)
	}
	q, err := n.h.watch(second.Token, time.Now(), false)
	if err != nil {
		t.Fatal(err)
	}
	_ = q
	n.cmd(first.Token, `{"op":"start"}`, 200)
	instant := time.Now()
	for i := range 20 {
		n.h.advance(instant.Add(time.Duration(i) * 100 * time.Millisecond))
	}
	select {
	case latest := <-f.snapshots:
		if latest.Phase != "game" || latest.Game == nil || latest.Game.Tick != 20 {
			t.Fatalf("outdated snapshot %+v", latest)
		}
	default:
		t.Fatal("snapshot not published")
	}
}

func TestCommandsBoundToRound(t *testing.T) {
	n := newNetTest(t, true)
	a := n.enter("Ведущий", "")
	b := n.enter("Гость", a.Snapshot.Code)
	aStream := n.readFeed(a.Token, true)
	bStream := n.readFeed(b.Token, true)
	start := func(round string, status int) {
		t.Helper()
		r := n.req("POST", "/api/cmd", a.Token, `{"op":"start"}`)
		r.Header.Set("X-Contour-Round", round)
		n.check(r, status, nil)
	}
	start("bad", 400)
	start("0", 200)
	r1 := aStream.find(func(s snapshot) bool { return s.Phase == "game" })
	if r1.Round != 1 {
		t.Fatalf("first round %d", r1.Round)
	}
	n.cmd(b.Token, `{"op":"resign"}`, 200)
	bStream.find(func(s snapshot) bool { return s.Phase == "over" })
	n.cmd(a.Token, `{"op":"again"}`, 200)
	start("0", 409)
	start("1", 200)
	r2 := aStream.find(func(s snapshot) bool { return s.Phase == "game" && s.Round != r1.Round })
	if r2.Round != 2 {
		t.Fatalf("second round %d", r2.Round)
	}
	var pick int
	for _, e := range r2.Game.Entities {
		if e.Owner == r2.You && e.Kind == "worker" {
			pick = e.ID
			break
		}
	}
	if pick <= 0 {
		t.Fatal("missing worker")
	}
	cmd := fmt.Sprintf(`{"op":"stop","ids":[%d]}`, pick)
	for _, tc := range []struct {
		round  string
		status int
	}{{"1", 409}, {"2", 200}} {
		r := n.req("POST", "/api/cmd", a.Token, cmd)
		r.Header.Set("X-Contour-Round", tc.round)
		n.check(r, tc.status, nil)
	}
}

func TestShutdownEndsStreams(t *testing.T) {
	n := newNetTest(t, true)
	a := n.enter("Ведущий", "")
	stream := n.readFeed(a.Token, true, true)
	stream.find(func(snapshot) bool { return true })
	n.h.close()
	var err error
	for range 4 {
		_, err = stream.reader.ReadString('\n')
		if err != nil {
			break
		}
	}
	if err != io.EOF {
		t.Fatalf("stream should end cleanly: %v", err)
	}
	n.check(n.req("GET", "/api/resume", a.Token, ""), 401, nil)
	n.check(n.req("POST", "/api/session", "", `{"name":"Новый"}`), 503, nil)
}

func TestStreamCompressionSample(t *testing.T) {
	n := newNetTest(t, true)
	var sessions []sessionReply
	var watchers []streamReader
	for i := range 8 {
		code := ""
		if i != 0 {
			code = sessions[0].Snapshot.Code
		}
		s := n.enter("Клиент "+strconv.Itoa(i+1), code)
		sessions = append(sessions, s)
		watchers = append(watchers, n.readFeed(s.Token, true))
	}
	raw := n.readFeed(sessions[0].Token, false)
	zip := watchers[0]
	n.cmd(sessions[0].Token, `{"op":"start"}`, 200)
	lastFrame := func(s snapshot) bool { return s.Game != nil && s.Game.Tick >= 20 }
	rawEnd, zipEnd := raw.find(lastFrame), zip.find(lastFrame)
	if rawEnd.Game.Tick != 20 || zipEnd.Game.Tick != 20 {
		t.Fatalf("samples did not end on same tick: %d / %d", rawEnd.Game.Tick, zipEnd.Game.Tick)
	}
	ratio := float64(zip.raw.n) / float64(raw.raw.n)
	t.Logf("8 client FFA, one of 8 seats on both streams, 20 ticks: gzip %d B, identity %d B, ratio %.3f (lobby+game; HTTP framing excluded)", zip.raw.n, raw.raw.n, ratio)
	if ratio > .65 {
		t.Fatalf("weak compression %.3f", ratio)
	}
	for _, w := range watchers {
		w.close()
	}
	raw.close()
}

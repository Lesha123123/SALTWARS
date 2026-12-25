package main

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestLANOpenRoomsNoCodeInputOrPrivateFields(t *testing.T) {
	n := newNetTest(t, false)
	a := n.enter("PrivateHostName", "")
	b := n.enter("TrainingHost", "")
	for i := 0; i < 7; i++ {
		n.enter("FullPlayer"+string(rune('A'+i)), b.Snapshot.Code)
	}
	var got lanDirectory
	n.check(n.req("GET", "/api/rooms", "", ""), 200, &got)
	if len(got.Rooms) != 1 || got.Rooms[0].Code != a.Snapshot.Code || !got.Rooms[0].Local || got.Rooms[0].Players != 1 {
		t.Fatalf("expected lone host visible, full omitted: %+v", got)
	}
	data, _ := json.Marshal(got)
	for _, secret := range []string{"PrivateHostName", "TrainingHost", a.Token, b.Token, "token", "faction", "ready", "players\":["} {
		if strings.Contains(string(data), secret) {
			t.Fatalf("directory exposes private field %q: %s", secret, data)
		}
	}
	joined := n.enter("Joining", got.Rooms[0].Code)
	if joined.Snapshot.Code != a.Snapshot.Code || joined.Snapshot.You == a.Snapshot.You {
		t.Fatal("list did not join same actual room")
	}
	n.check(n.req("POST", "/api/rooms", "", "{}"), 405, nil)
	wrong := n.req("GET", "/api/rooms", "", "")
	wrong.Header.Set("Origin", "http://evil.example")
	n.check(wrong, 403, nil)
	// Local host listing is not a directory of internet-visible peers.
	public := httptest.NewRequest("GET", "http://127.0.0.1/api/rooms", nil)
	public.RemoteAddr = "203.0.113.44:21900"
	rec := httptest.NewRecorder()
	n.web.ServeHTTP(rec, public)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("public source status %d", rec.Code)
	}
	// A private direct URL still lists this host's rooms when UDP discovery
	// is unavailable (VLAN, interface enumeration or firewall). No peers.
	direct := httptest.NewRequest("GET", "http://192.168.53.20/api/rooms", nil)
	direct.RemoteAddr = "192.168.55.4:21900"
	rec = httptest.NewRecorder()
	n.web.ServeHTTP(rec, direct)
	var fallback lanDirectory
	if err := json.Unmarshal(rec.Body.Bytes(), &fallback); err != nil || rec.Code != http.StatusOK || fallback.SearchAvailable || len(fallback.Rooms) != 1 {
		t.Fatalf("direct fallback %d %+v %v", rec.Code, fallback, err)
	}
}

func TestLANDiscoveryWireBoundAndLocalSubnet(t *testing.T) {
	ip, network, _ := net.ParseCIDR("192.168.50.4/24")
	iface := lanInterface{IP: ip.To4(), Network: network}
	if !iface.contains(net.ParseIP("192.168.50.19")) || iface.contains(net.ParseIP("192.168.51.19")) ||
		iface.contains(net.ParseIP("8.8.8.8")) || iface.contains(net.ParseIP("192.168.50.255")) || iface.contains(net.ParseIP("192.168.50.0")) {
		t.Fatal("LAN boundary failed")
	}
	if iface.broadcast().String() != "192.168.50.255" {
		t.Fatal(iface.broadcast())
	}
	nonce := bytes.Repeat([]byte{0xA3}, lanNonceSize)
	room := lanRoom{Code: "ABC234", Map: "dams", Mode: "ffa", Objective: "elimination", Players: 1}
	q := encodeLANQuery(nonce)
	if !bytes.Equal(decodeLANQuery(q), nonce) || decodeLANQuery(append(q, 0)) != nil {
		t.Fatal("malformed query accepted")
	}
	reply := encodeLANReply(nonce, 3000, []lanRoom{room})
	port, rooms, ok := decodeLANReply(reply, nonce)
	if !ok || port != 3000 || len(rooms) != 1 || rooms[0] != room {
		t.Fatalf("wire round trip %+v %d %v", rooms, port, ok)
	}
	if _, _, ok := decodeLANReply(reply, bytes.Repeat([]byte{0xB3}, lanNonceSize)); ok {
		t.Fatal("unsolicited response accepted")
	}
	if _, _, ok := decodeLANReply(append(reply, 0), nonce); ok {
		t.Fatal("trailing response accepted")
	}
	many := make([]lanRoom, 1000)
	for i := range many {
		many[i] = room
	}
	if len(encodeLANReply(nonce, 3000, many)) > 512 {
		t.Fatal("wire reply unbounded")
	}
}

func TestLANDiscoveryCacheAndOrigin(t *testing.T) {
	n := newNetTest(t, false)
	n.enter("Host", "")
	calls := 0
	n.web.discovery = &lanDiscovery{interfaces: []lanInterface{{IP: net.IPv4(192, 168, 50, 4), Network: &net.IPNet{IP: net.IPv4(192, 168, 50, 0), Mask: net.CIDRMask(24, 32)}}}, collect: func() []lanRoom {
		calls++
		return []lanRoom{{Code: "ABC234", Map: "dams", Mode: "teams", Objective: "elimination", Players: 2, Address: "http://192.168.50.19:3000"}}
	}}
	r := n.req("GET", "/api/rooms", "", "")
	var first, second lanDirectory
	n.check(r, 200, &first)
	n.check(n.req("GET", "/api/rooms", "", ""), 200, &second)
	if calls != 1 || !first.SearchAvailable || len(first.Rooms) != 2 || first.Rooms[1].Local || first.Rooms[1].Address != "http://192.168.50.19:3000" {
		t.Fatalf("cache/list %+v calls=%d", first, calls)
	}
	n.web.discovery.cachedAt = time.Now().Add(-10 * time.Second)
	n.check(n.req("GET", "/api/rooms", "", ""), 200, nil)
	if calls != 2 {
		t.Fatal("refresh failed")
	}
}

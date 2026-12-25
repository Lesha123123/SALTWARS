package main

// SALTWARS LAN discovery is a small, versioned, solicited IPv4 broadcast
// protocol. It publishes only open room selectors and public game settings.
// No hostnames, player names, credentials, telemetry, internet destinations or
// probing of individual IPs. Joining still goes through the ordinary session
// endpoint on the chosen host.
import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"net"
	"sort"
	"strconv"
	"sync"
	"time"
)

const (
	lanDiscoveryPort = 39767
	lanNonceSize     = 16
	lanScanTime      = 550 * time.Millisecond
	lanCacheTime     = 2 * time.Second
	maxLANPeers      = 64
)

var lanQueryPrefix = []byte("SALTWARS-LAN/1?")
var lanReplyPrefix = []byte("SALTWARS-LAN/1!")
var lanMaps = []string{"ring", "delta", "reservoir", "quarry", "dams"}
var lanModes = []string{"ffa", "teams"}
var lanObjectives = []string{"control", "elimination"}

type lanRoom struct {
	Code      string `json:"code"`
	Map       string `json:"map"`
	Mode      string `json:"mode"`
	Objective string `json:"objective"`
	Players   int    `json:"players"`
	Local     bool   `json:"local"`
	Address   string `json:"address,omitempty"`
}
type lanDirectory struct {
	Rooms           []lanRoom `json:"rooms"`
	SearchAvailable bool      `json:"searchAvailable"`
}

func lanIndex(list []string, value string) int {
	for i, v := range list {
		if v == value {
			return i
		}
	}
	return -1
}
func validLANRoom(r lanRoom) bool {
	return validCode(r.Code) && r.Players > 0 && r.Players < maxPlayers && lanIndex(lanMaps, r.Map) >= 0 && lanIndex(lanModes, r.Mode) >= 0 && lanIndex(lanObjectives, r.Objective) >= 0
}
func (h *hub) openLANRooms() []lanRoom {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]lanRoom, 0, maxRooms)
	if h.closed {
		return out
	}
	for _, r := range h.rooms {
		if r.phase != "lobby" || r.skirmish != nil || !r.hasOnlineHuman() || r.vacant() == 0 {
			continue
		}
		count := 0
		for _, p := range r.seats {
			if p != nil {
				count++
			}
		}
		item := lanRoom{Code: r.code, Map: r.config.Map, Mode: r.config.Mode, Objective: r.config.Objective, Players: count}
		if validLANRoom(item) {
			out = append(out, item)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	return out
}

type lanInterface struct {
	IP      net.IP
	Network *net.IPNet
}

func (i lanInterface) broadcast() net.IP {
	if i.Network == nil || len(i.Network.Mask) != 4 || i.IP.To4() == nil {
		return nil
	}
	ip := i.IP.To4()
	out := make(net.IP, 4)
	for n := range 4 {
		out[n] = ip[n] | ^i.Network.Mask[n]
	}
	return out
}
func (i lanInterface) contains(source net.IP) bool {
	return i.Network != nil && source.To4() != nil && inviteIPv4(source.String()) && i.Network.Contains(source) &&
		!source.Equal(i.Network.IP) && !source.Equal(i.broadcast())
}
func discoveryInterfaces(allowed map[string]bool) []lanInterface {
	ifaces, _ := net.Interfaces()
	out := make([]lanInterface, 0, 4)
	for _, iface := range ifaces {
		if iface.Flags&(net.FlagUp|net.FlagBroadcast) != (net.FlagUp|net.FlagBroadcast) || iface.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, addr := range addrs {
			ip, sub, err := net.ParseCIDR(addr.String())
			if err != nil || ip.To4() == nil || !inviteIPv4(ip.String()) || !allowed[ip.String()] {
				continue
			}
			ones, bits := sub.Mask.Size()
			if bits != 32 || ones < 8 || ones > 30 {
				continue
			}
			i := lanInterface{ip.To4(), sub}
			if b := i.broadcast(); b != nil && inviteIPv4(b.String()) {
				out = append(out, i)
			}
			if len(out) >= 8 {
				return out
			}
		}
	}
	return out
}
func encodeLANQuery(nonce []byte) []byte {
	if len(nonce) != lanNonceSize {
		return nil
	}
	return append(append([]byte(nil), lanQueryPrefix...), nonce...)
}
func decodeLANQuery(raw []byte) []byte {
	if len(raw) != len(lanQueryPrefix)+lanNonceSize || !bytes.HasPrefix(raw, lanQueryPrefix) {
		return nil
	}
	return raw[len(lanQueryPrefix):]
}
func encodeLANReply(nonce []byte, port int, rooms []lanRoom) []byte {
	if len(nonce) != lanNonceSize || port < 1 || port > 65535 {
		return nil
	}
	raw := append(append([]byte(nil), lanReplyPrefix...), nonce...)
	raw = binary.BigEndian.AppendUint16(raw, uint16(port))
	countAt := len(raw)
	raw = append(raw, 0)
	for _, r := range rooms {
		if !validLANRoom(r) || int(raw[countAt]) >= maxRooms {
			continue
		}
		raw = append(raw, []byte(r.Code)...)
		raw = append(raw, byte(lanIndex(lanMaps, r.Map)), byte(lanIndex(lanModes, r.Mode)), byte(lanIndex(lanObjectives, r.Objective)), byte(r.Players))
		raw[countAt]++
	}
	return raw
}
func decodeLANReply(raw, nonce []byte) (int, []lanRoom, bool) {
	head := len(lanReplyPrefix) + lanNonceSize + 3
	if len(nonce) != lanNonceSize || len(raw) < head || !bytes.HasPrefix(raw, lanReplyPrefix) || !bytes.Equal(raw[len(lanReplyPrefix):head-3], nonce) {
		return 0, nil, false
	}
	port := int(binary.BigEndian.Uint16(raw[head-3 : head-1]))
	count := int(raw[head-1])
	if port < 1 || count < 1 || count > maxRooms || len(raw) != head+10*count {
		return 0, nil, false
	}
	rooms := make([]lanRoom, 0, count)
	seen := map[string]bool{}
	for n := range count {
		v := raw[head+10*n : head+10*n+10]
		if int(v[6]) >= len(lanMaps) || int(v[7]) >= len(lanModes) || int(v[8]) >= len(lanObjectives) {
			return 0, nil, false
		}
		r := lanRoom{Code: string(v[:6]), Map: lanMaps[v[6]], Mode: lanModes[v[7]], Objective: lanObjectives[v[8]], Players: int(v[9])}
		if !validLANRoom(r) || seen[r.Code] {
			return 0, nil, false
		}
		seen[r.Code] = true
		rooms = append(rooms, r)
	}
	return port, rooms, true
}

type lanDiscovery struct {
	interfaces []lanInterface
	listener   *net.UDPConn
	port       int
	game       *hub
	mu         sync.Mutex
	cachedAt   time.Time
	cached     []lanRoom
	// injectable collector for deterministic HTTP tests
	collect func() []lanRoom
}

func newLANDiscovery(game *hub, allowed map[string]bool, port int) *lanDiscovery {
	d := &lanDiscovery{game: game, port: port, interfaces: discoveryInterfaces(allowed)}
	if len(d.interfaces) == 0 || port < 1 || port > 65535 {
		return d
	}
	// A second server on the same PC may not be able to reserve the UDP port;
	// its direct URL and ordinary local room list still work.
	if conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: lanDiscoveryPort}); err == nil {
		d.listener = conn
		go d.respond()
	}
	return d
}
func (d *lanDiscovery) close() {
	if d != nil && d.listener != nil {
		_ = d.listener.Close()
	}
}
func (d *lanDiscovery) allows(ip net.IP) bool {
	if ip.IsLoopback() {
		return true
	}
	if d == nil {
		return false
	}
	for _, i := range d.interfaces {
		if i.contains(ip) {
			return true
		}
	}
	return false
}
func (d *lanDiscovery) respond() {
	buf := make([]byte, 512)
	start := time.Now()
	sent := 0
	for {
		n, from, err := d.listener.ReadFromUDP(buf)
		if err != nil {
			return
		}
		nonce := decodeLANQuery(buf[:n])
		if nonce == nil || from == nil || from.Port < 1 || from.Port == lanDiscoveryPort || from.IP.IsLoopback() || !d.allows(from.IP) {
			continue
		}
		// Global hard bound on UDP responses even on an untrusted local segment.
		now := time.Now()
		if now.Sub(start) >= time.Second {
			start = now
			sent = 0
		}
		if sent >= 32 {
			continue
		}
		rooms := d.game.openLANRooms()
		if len(rooms) == 0 {
			continue
		}
		reply := encodeLANReply(nonce, d.port, rooms)
		sent++
		_, _ = d.listener.WriteToUDP(reply, from)
	}
}
func (d *lanDiscovery) scan() []lanRoom {
	if d == nil || len(d.interfaces) == 0 {
		return nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.cachedAt.IsZero() && time.Since(d.cachedAt) < lanCacheTime {
		return append([]lanRoom(nil), d.cached...)
	}
	collector := d.collect
	if collector == nil {
		collector = d.scanInterfaces
	}
	d.cached = collector()
	if len(d.cached) > maxLANPeers {
		d.cached = d.cached[:maxLANPeers]
	}
	d.cachedAt = time.Now()
	return append([]lanRoom(nil), d.cached...)
}
func (d *lanDiscovery) scanInterfaces() []lanRoom {
	nonce := make([]byte, lanNonceSize)
	if _, err := rand.Read(nonce); err != nil {
		return nil
	}
	query := encodeLANQuery(nonce)
	results := make(chan []lanRoom, len(d.interfaces))
	for _, iface := range d.interfaces {
		go func(i lanInterface) {
			rooms := make([]lanRoom, 0)
			defer func() { results <- rooms }()
			conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: i.IP, Port: 0})
			if err != nil {
				return
			}
			defer conn.Close()
			deadline := time.Now().Add(lanScanTime)
			_ = conn.SetDeadline(deadline)
			if _, err = conn.WriteToUDP(query, &net.UDPAddr{IP: i.broadcast(), Port: lanDiscoveryPort}); err != nil {
				return
			}
			buf := make([]byte, 512)
			seen := map[string]bool{}
			for len(rooms) < maxLANPeers {
				n, source, err := conn.ReadFromUDP(buf)
				if err != nil {
					return
				}
				if source.Port != lanDiscoveryPort || !i.contains(source.IP) {
					continue
				}
				// Ignore our own responder, including other local adapters.
				own := false
				for _, j := range d.interfaces {
					own = own || j.IP.Equal(source.IP)
				}
				if own {
					continue
				}
				port, items, ok := decodeLANReply(buf[:n], nonce)
				if !ok {
					continue
				}
				addr := "http://" + net.JoinHostPort(source.IP.String(), strconv.Itoa(port))
				for _, item := range items {
					key := addr + "/" + item.Code
					if seen[key] {
						continue
					}
					seen[key] = true
					item.Address = addr
					rooms = append(rooms, item)
					if len(rooms) >= maxLANPeers {
						break
					}
				}
			}
		}(iface)
	}
	out := make([]lanRoom, 0)
	seen := map[string]bool{}
	for range d.interfaces {
		for _, r := range <-results {
			key := r.Address + "/" + r.Code
			if seen[key] || len(out) >= maxLANPeers {
				continue
			}
			seen[key] = true
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Address == out[j].Address {
			return out[i].Code < out[j].Code
		}
		return out[i].Address < out[j].Address
	})
	return out
}

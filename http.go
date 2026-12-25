package main

import (
	"bytes"
	"compress/gzip"
	"contour/sim"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

type webServer struct {
	game      *hub
	assets    map[string]webAsset
	allowed   map[string]bool
	discovery *lanDiscovery

	rateMu sync.Mutex
	joins  map[string]*quota
}

func newWeb(game *hub, assets fs.FS, allowed map[string]bool, editionSources ...fs.FS) *webServer {
	static := precacheAssets(assets)
	for _, source := range editionSources {
		addLiteAssets(static, source)
	}
	return &webServer{game: game, assets: static, allowed: allowed, joins: make(map[string]*quota)}
}

func putSecurity(w http.ResponseWriter) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; connect-src 'self'; style-src 'self' 'unsafe-inline'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'; img-src 'self' data:")
}

func (s *webServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	putSecurity(w)
	host := hostname(r.Host)
	if !s.allowed[host] && !(host == "localhost" && (s.allowed["127.0.0.1"] || s.allowed["::1"])) {
		writeProblem(w, issue(403, "Откройте лобби по сетевому адресу из окна сервера."))
		return
	}
	if strings.HasPrefix(r.URL.Path, "/api/") {
		w.Header().Set("Cache-Control", "no-store")
		if !validOrigin(r) {
			writeProblem(w, issue(403, "Команду можно отправить только со страницы этого сервера."))
			return
		}
		s.api(w, r)
		return
	}
	s.static(w, r)
}

func hostname(authority string) string {
	if host, port, err := net.SplitHostPort(authority); err == nil {
		n, e := strconv.Atoi(port)
		if e != nil || n < 1 || n > 65535 {
			return ""
		}
		authority = host
	} else if strings.HasPrefix(authority, "[") && strings.HasSuffix(authority, "]") {
		authority = strings.TrimSuffix(strings.TrimPrefix(authority, "["), "]")
	}
	if parsed := net.ParseIP(authority); parsed != nil {
		return parsed.String()
	}
	return strings.ToLower(authority)
}

func validOrigin(r *http.Request) bool {
	origins := r.Header.Values("Origin")
	return len(origins) == 0 || (len(origins) == 1 && strings.EqualFold(origins[0], "http://"+r.Host))
}

func (s *webServer) api(w http.ResponseWriter, r *http.Request) {
	var method string
	switch r.URL.Path {
	case "/api/rules", "/api/resume", "/api/events", "/api/replay", "/api/rooms", encyclopediaPath:
		method = "GET"
	case "/api/session", "/api/cmd", "/api/leave", "/api/pulse", "/api/disposition":
		method = "POST"
	default:
		writeProblem(w, issue(404, "Сервер не распознал действие. Обновите страницу игры."))
		return
	}
	if r.Method != method {
		w.Header().Set("Allow", method)
		writeProblem(w, issue(405, "Сервер не может выполнить это действие. Обновите страницу игры."))
		return
	}
	now := time.Now()
	switch r.URL.Path {
	case "/api/rooms":
		// Room selectors are intentionally public only on this local network.
		host, _, _ := net.SplitHostPort(r.RemoteAddr)
		ip := net.ParseIP(host)
		if ip == nil || !ip.IsLoopback() && !(inviteIPv4(ip.String()) && inviteIPv4(hostname(r.Host))) {
			writeProblem(w, issue(403, "Список комнат доступен только в локальной сети."))
			return
		}
		list := lanDirectory{Rooms: s.game.openLANRooms()}
		for i := range list.Rooms {
			list.Rooms[i].Local = true
		}
		if s.discovery != nil && len(s.discovery.interfaces) > 0 && s.discovery.allows(ip) {
			list.SearchAvailable = true
			list.Rooms = append(list.Rooms, s.discovery.scan()...)
		}
		writeJSON(w, 200, list)
	case encyclopediaPath:
		writeJSON(w, http.StatusOK, encyclopediaData())
	case "/api/rules":
		writeJSON(w, 200, struct {
			sim.Rules
			URLs []string `json:"urls,omitempty"`
		}{Rules: s.game.rules, URLs: s.lanURLs(r)})
	case "/api/session":
		if !s.allowEnter(r.RemoteAddr, now) {
			writeProblem(w, issue(429, "Слишком много попыток входа. Подождите немного."))
			return
		}
		var payload struct {
			Name string `json:"name"`
			Code string `json:"code"`
		}
		if err := decode(w, r, &payload); err != nil {
			writeProblem(w, err)
			return
		}
		reply, err := s.game.enter(payload.Name, payload.Code, now)
		if err != nil {
			writeProblem(w, err)
			return
		}
		writeJSON(w, 200, reply)
	case "/api/resume":
		snap, err := s.game.resume(bearer(r))
		if err != nil {
			writeProblem(w, err)
			return
		}
		writeJSON(w, 200, snap)
	case "/api/events":
		s.events(w, r)
	case "/api/replay":
		s.replay(w, r)
	case "/api/pulse":
		token := bearer(r)
		if token == "" {
			writeProblem(w, noSession())
			return
		}
		var payload struct {
			Lease   string        `json:"lease"`
			Metric  *frameMetric  `json:"metric,omitempty"`
			Metrics []frameMetric `json:"metrics,omitempty"`
		}
		if err := decode(w, r, &payload); err != nil {
			writeProblem(w, err)
			return
		}
		if len(payload.Lease) != 43 {
			writeProblem(w, issue(400, "Не удалось подключиться к матчу. Обновите страницу игры."))
			return
		}
		batch := payload.Metrics
		if batch == nil && payload.Metric != nil {
			batch = []frameMetric{*payload.Metric}
		}
		if err := s.game.pulseBatch(token, payload.Lease, now, batch); err != nil {
			writeProblem(w, err)
			return
		}
		w.WriteHeader(204)
	case "/api/cmd":
		token := bearer(r)
		if token == "" {
			writeProblem(w, noSession())
			return
		}
		var cmd wireCommand
		if err := decode(w, r, &cmd); err != nil {
			writeProblem(w, err)
			return
		}
		round, err := requestRound(r)
		if err != nil {
			writeProblem(w, err)
			return
		}
		if err := s.game.command(token, cmd, now, round); err != nil {
			writeProblem(w, err)
			return
		}
		writeOK(w)
	case "/api/disposition":
		token := bearer(r)
		if token == "" {
			writeProblem(w, noSession())
			return
		}
		var payload struct {
			Choice string  `json:"choice"`
			Round  *uint64 `json:"round"`
		}
		if err := decode(w, r, &payload); err != nil {
			writeProblem(w, err)
			return
		}
		headerRound, err := requestRound(r)
		if err != nil {
			writeProblem(w, err)
			return
		}
		if payload.Round == nil || (headerRound != nil && *headerRound != *payload.Round) {
			writeProblem(w, issue(400, "Данные матча устарели. Дождитесь их обновления."))
			return
		}
		reply, err := s.game.disposition(token, *payload.Round, payload.Choice, now)
		if err != nil {
			writeProblem(w, err)
			return
		}
		writeJSON(w, 200, reply)
	case "/api/leave":
		token := bearer(r)
		if token == "" {
			writeProblem(w, noSession())
			return
		}
		var empty struct{}
		if err := decode(w, r, &empty); err != nil {
			writeProblem(w, err)
			return
		}
		round, err := requestRound(r)
		if err != nil {
			writeProblem(w, err)
			return
		}
		if err := s.game.leave(token, now, round); err != nil {
			writeProblem(w, err)
			return
		}
		writeOK(w)
	}
}

func requestRound(r *http.Request) (*uint64, error) {
	values := r.Header.Values("X-Contour-Round")
	if len(values) == 0 {
		return nil, nil
	}
	number, err := strconv.ParseUint(values[0], 10, 64)
	if err != nil || len(values) != 1 {
		return nil, issue(400, "Данные матча не распознаны. Обновите страницу игры.")
	}
	return &number, nil
}

// LAN discovery is returned only to an actual loopback browser on a loopback URL.
func (s *webServer) lanURLs(r *http.Request) []string {
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	h := hostname(r.Host)
	if p := net.ParseIP(ip); p == nil || !p.IsLoopback() {
		return nil
	}
	if parsed := net.ParseIP(h); h != "localhost" && (parsed == nil || !parsed.IsLoopback()) {
		return nil
	}
	_, port, err := net.SplitHostPort(r.Host)
	if err != nil || port == "" {
		port = "80"
	}
	list := make([]string, 0)
	for addr := range s.allowed {
		if inviteIPv4(addr) {
			list = append(list, addr)
		}
	}
	sortLAN(list)
	for i, addr := range list {
		list[i] = "http://" + net.JoinHostPort(addr, port)
	}
	return list
}

func (s *webServer) allowEnter(addr string, now time.Time) bool {
	ip, _, err := net.SplitHostPort(addr)
	if err != nil {
		ip = addr
	}
	s.rateMu.Lock()
	defer s.rateMu.Unlock()
	q := s.joins[ip]
	if q == nil {
		if len(s.joins) >= 256 {
			for key, existing := range s.joins {
				if now.Sub(existing.at) > time.Minute {
					delete(s.joins, key)
				}
			}
			if len(s.joins) >= 256 {
				return false
			}
		}
		q = &quota{}
		s.joins[ip] = q
	}
	return q.allow(now, 96, 2)
}

func bearer(r *http.Request) string {
	values := r.Header.Values("Authorization")
	if len(values) != 1 {
		return ""
	}
	prefix, token, ok := strings.Cut(values[0], " ")
	if !ok || !strings.EqualFold(prefix, "Bearer") || len(token) != 43 {
		return ""
	}
	for i := range len(token) {
		c := token[i]
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return ""
		}
	}
	return token
}

func writeOK(w http.ResponseWriter) {
	writeJSON(w, 200, struct {
		OK bool `json:"ok"`
	}{true})
}

func writeProblem(w http.ResponseWriter, err error) {
	status, msg := 500, "Ошибка локального сервера. Попробуйте ещё раз."
	var p *problem
	if errors.As(err, &p) {
		status, msg = p.status, p.msg
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, status, struct {
		Error string `json:"error"`
	}{msg})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		http.Error(w, "Ошибка подготовки ответа сервера.", 500)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(data)
}

const maxPayload = 8192

func decode(w http.ResponseWriter, r *http.Request, dest any) error {
	media, _, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if e != nil || media != "application/json" {
		return issue(415, "Не удалось прочитать команду. Обновите страницу игры.")
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxPayload))
	if err != nil {
		var max *http.MaxBytesError
		if errors.As(err, &max) {
			return issue(413, "Слишком большой запрос.")
		}
		return issue(400, "Не удалось прочитать запрос.")
	}
	body = bytes.TrimSpace(body)
	if len(body) == 0 || body[0] != '{' {
		return issue(400, "Не удалось прочитать команду. Обновите страницу игры.")
	}
	d := json.NewDecoder(bytes.NewReader(body))
	d.DisallowUnknownFields()
	if err := d.Decode(dest); err != nil {
		return issue(400, "Не удалось прочитать команду. Обновите страницу игры.")
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return issue(400, "Не удалось прочитать команду. Обновите страницу игры.")
	}
	return nil
}

func acceptGzip(header string) bool {
	explicit := -1.0
	wildcard := 0.0
	for _, item := range strings.Split(header, ",") {
		parts := strings.Split(item, ";")
		name := strings.TrimSpace(parts[0])
		quality := 1.0
		for _, raw := range parts[1:] {
			k, v, ok := strings.Cut(strings.TrimSpace(raw), "=")
			if ok && strings.EqualFold(k, "q") {
				q, err := strconv.ParseFloat(v, 64)
				if err != nil || q < 0 || q > 1 {
					quality = 0
				} else {
					quality = q
				}
			}
		}
		if strings.EqualFold(name, "gzip") {
			explicit = quality
		} else if name == "*" {
			wildcard = quality
		}
	}
	if explicit >= 0 {
		return explicit > 0
	}
	return wildcard > 0
}

const (
	streamWrite        = 4 * time.Second
	streamBeat         = 4 * time.Second
	motionHeader       = "X-Contour-Motion"
	packedMotionHeader = "X-Contour-Packed-Motion"
	packedCellsHeader  = "X-Contour-Packed-Cells"
)

func (s *webServer) events(w http.ResponseWriter, r *http.Request) {
	token := bearer(r)
	f, err := s.game.watch(token, time.Now(), r.Header.Get("X-Contour-Heartbeat") == "1")
	if err != nil {
		writeProblem(w, err)
		return
	}
	defer func() { s.game.unwatch(token, f, time.Now()) }()
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store, no-transform")
	w.Header().Set("X-Accel-Buffering", "no")
	w.Header().Set("Vary", "Accept-Encoding, X-Contour-Delta, "+motionHeader+", "+packedMotionHeader+", "+packedCellsHeader)
	if f.lease != "" {
		w.Header().Set("X-Contour-Lease", f.lease)
		w.Header().Set("X-Contour-Metric-Batch", "1")
	}
	allowDelta := r.Header.Get("X-Contour-Delta") == "1"
	allowMotion := allowDelta && r.Header.Get(motionHeader) == "1"
	allowPacked := allowMotion && r.Header.Get(packedMotionHeader) == "1"
	allowPackedCells := allowDelta && r.Header.Get(packedCellsHeader) == "1"
	if allowDelta {
		w.Header().Set("X-Contour-Delta", "1")
	}
	if allowMotion {
		w.Header().Set(motionHeader, "1")
	}
	if allowPacked {
		w.Header().Set(packedMotionHeader, "1")
	}
	if allowPackedCells {
		w.Header().Set(packedCellsHeader, "1")
	}
	var compressed *gzip.Writer
	var dst io.Writer = w
	if acceptGzip(r.Header.Get("Accept-Encoding")) {
		w.Header().Set("Content-Encoding", "gzip")
		compressed = streamGzip.Get().(*gzip.Writer)
		compressed.Reset(w)
		dst = compressed
		defer func() {
			compressed.Reset(io.Discard)
			streamGzip.Put(compressed)
		}()
	}
	ctrl := http.NewResponseController(w)
	// Write framing and JSON to the active stream without copying the
	// encoded snapshot into a second full-size []byte. Flush only after
	// the exact same complete event as before.
	enc := json.NewEncoder(dst)
	write := func(prefix string, body any) error {
		if err := ctrl.SetWriteDeadline(time.Now().Add(streamWrite)); err != nil && !errors.Is(err, http.ErrNotSupported) {
			return err
		}
		if body == nil {
			if _, err := io.WriteString(dst, ": keepalive\n\n"); err != nil {
				return err
			}
		} else {
			if _, err := io.WriteString(dst, prefix); err != nil {
				return err
			}
			if err := enc.Encode(body); err != nil { // Encode contributes the first LF.
				return err
			}
			if _, err := io.WriteString(dst, "\n"); err != nil {
				return err
			}
		}
		if compressed != nil {
			if err := compressed.Flush(); err != nil {
				return err
			}
		}
		if err := ctrl.Flush(); err != nil {
			return err
		}
		// The deadline bounds one write, not the lifetime between snapshots.
		if err := ctrl.SetWriteDeadline(time.Time{}); err != nil && !errors.Is(err, http.ErrNotSupported) {
			return err
		}
		return nil
	}
	writeFrame := func(snap *snapshot, prefix string, body any) error {
		p := snap.metricTiming
		if p == nil {
			return write(prefix, body)
		}
		start := time.Now()
		err := write(prefix, body)
		p.encodeWrite.observe(start)
		if err != nil {
			p.failedWrites.Add(1)
		}
		return err
	}
	defer func() {
		if compressed != nil && r.Context().Err() == nil {
			_ = ctrl.SetWriteDeadline(time.Now().Add(streamWrite))
			_ = compressed.Close()
		}
		_ = ctrl.SetWriteDeadline(time.Time{})
	}()
	beat := time.NewTimer(streamBeat)
	defer beat.Stop()
	var baseline snapshot
	var seq uint64
	var held int
	diff := deltaScratch{motion: allowMotion, packedMotion: allowPacked, packedCells: allowPackedCells}
	for {
		select {
		case <-r.Context().Done():
			return
		case <-f.done:
			return
		case snap := <-f.snapshots:
			select {
			case <-f.done:
				return
			default:
			}
			// A waiting player has no live game payload. Do not send the
			// same pseudo-lobby at 5 Hz merely because the match advances.
			if snap.Disposition == "waiting" && baseline.Disposition == "waiting" &&
				snap.Phase == baseline.Phase && snap.ViewRev == baseline.ViewRev &&
				snap.Code == baseline.Code && snap.Round == baseline.Round &&
				snap.Host == baseline.Host && snap.You == baseline.You &&
				snap.Config == baseline.Config && slices.Equal(snap.Players, baseline.Players) {
				continue
			}
			profile := snap.metricTiming
			if profile != nil {
				profile.queueWait.observe(snap.metricQueued)
			}
			if allowDelta {
				var start time.Time
				if profile != nil {
					start = time.Now()
				}
				delta, ok := diff.build(baseline, snap, seq)
				if profile != nil {
					profile.deltaBuild.observe(start)
				}
				if ok {
					if delta.canHoldClock(baseline.Game) {
						held++
						if profile != nil {
							profile.clockOnlyHeld.Add(1)
						}
						continue
					}
					delta.Coalesced = held
					if writeFrame(&snap, "event: delta\ndata: ", delta) != nil {
						return
					}
					baseline, seq, held = snap, delta.Seq, 0
					beat.Reset(streamBeat)
					continue
				}
			}
			if writeFrame(&snap, "event: snapshot\ndata: ", &snap) != nil {
				return
			}
			baseline = snap
			if allowDelta {
				seq, held = 1, 0
				// A negotiated stream is already alive if a snapshot arrived.
				// Keep the 4s idle guard without extra packets in active play.
				beat.Reset(streamBeat)
			}
		case <-beat.C:
			if write("", nil) != nil {
				return
			}
			beat.Reset(streamBeat)
		}
	}
}

var streamGzip = sync.Pool{New: func() any {
	z, _ := gzip.NewWriterLevel(io.Discard, gzip.BestSpeed)
	return z
}}

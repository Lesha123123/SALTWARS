package main

import (
	"contour/sim"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
	rng "math/rand"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	maxRooms        = 16
	maxPlayers      = 8
	maxFeedsPerSeat = 3
	maxFeeds        = 128
	warmPeriod      = 4 * time.Second
	hostGrace       = 2 * time.Second
	lobbyGrace      = 45 * time.Second
	resultsGrace    = 15 * time.Minute
	idleMatchGrace  = 15 * time.Minute
	leasePeriod     = 12 * time.Second
)

type lobbyConfig struct {
	Map       string `json:"map"`
	Mode      string `json:"mode"`
	Minutes   int    `json:"minutes"`
	Objective string `json:"objective"`
}

type publicSeat struct {
	sim.Player
	Connected bool `json:"connected"`
	Ready     bool `json:"ready,omitempty"`
}

type snapshot struct {
	Code         string            `json:"code"`
	Host         int               `json:"host"`
	You          int               `json:"you"`
	Round        uint64            `json:"round"`
	ReadyRev     uint64            `json:"readyRev,omitempty"`
	ViewRev      uint64            `json:"viewRev,omitempty"`
	Disposition  string            `json:"disposition,omitempty"`
	Phase        string            `json:"phase"`
	Config       lobbyConfig       `json:"config"`
	Players      []publicSeat      `json:"players"`
	Game         *sim.State        `json:"game,omitempty"`
	Pause        *pauseView        `json:"pause,omitempty"`
	Skirmish     *skirmishView     `json:"skirmish,omitempty"`
	metricTiming *liveMetricTiming // private delivery metadata; never encoded
	metricQueued time.Time
}

type feed struct {
	snapshots chan snapshot
	done      chan struct{}
	lease     string
	expires   time.Time
}

type seat struct {
	lastMetric                 time.Time
	metricFeed                 *feed
	matchFaction               string
	identified                 uint16
	player                     sim.Player
	room                       *room
	token                      string
	feeds                      map[*feed]struct{}
	online                     bool
	ready                      bool
	readyRev                   uint64
	viewRev                    uint64
	disposition                string
	dropped                    time.Time
	warmUntil                  time.Time
	cmdRate                    quota
	left                       bool
	arenaBot                   bool
	replayOpen, replayLatest   *replayTrack
	replaySealing, replaySaved []*replayTrack
}

type room struct {
	store       *reportStore
	report      *matchReport
	code        string
	host        int
	config      lobbyConfig
	normalSaved lobbyConfig
	arenaTeams  [maxPlayers + 1]int
	skirmish    *skirmishSeries
	phase       string
	seats       [maxPlayers]*seat
	game        *sim.Game
	round       uint64
	stepCount   int
	abandonedAt time.Time
	idleMatchAt time.Time
	idlePaused  bool
	pause       lanPause
	replay      *replayStore
	replayLast  int
}

type hub struct {
	store    *reportStore
	mu       sync.Mutex
	rooms    map[string]*room
	sessions map[string]*seat
	rules    sim.Rules
	feeds    int
	closed   bool
	replay   *replayStore
}

type problem struct {
	status int
	msg    string
}

func (e *problem) Error() string { return e.msg }

func issue(status int, msg string) *problem { return &problem{status, msg} }

func newHub() *hub {
	return &hub{
		rooms:    make(map[string]*room),
		sessions: make(map[string]*seat),
		rules:    sim.StandardRules(),
	}
}

func (h *hub) run(stop <-chan struct{}) {
	tick := time.NewTicker(time.Second / sim.Hz)
	defer tick.Stop()
	for {
		select {
		case <-stop:
			return
		case now := <-tick.C:
			h.advance(now)
		}
	}
}

func (h *hub) close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	h.closed = true
	for _, r := range h.rooms {
		h.dropRoom(r)
	}
	if h.replay != nil {
		close(h.replay.stop)
	}
}

func (h *hub) advance(now time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, r := range h.rooms {
		dirty := h.presence(r, now)
		switch r.phase {
		case "lobby":
			if !r.hasHuman() {
				h.dropRoom(r)
				continue
			}
		case skirmishPickPhase:
			dirty = r.advanceArenaPick(now) || dirty
		case "game":
			if r.pause.paused {
				// Presence/leases and publication stay live; no simulation tick,
				// timers, production, commands, bots or replay samples advance.
				dirty = r.syncPausePresence() || dirty
				break
			}
			if r.config.Objective == "elimination" && !r.hasOnlineHuman() {
				if r.idleMatchAt.IsZero() {
					r.idleMatchAt = now
				}
				if !now.Before(r.idleMatchAt.Add(idleMatchGrace)) {
					r.idlePaused = true
					continue
				}
			}
			var started time.Time
			if r.report != nil {
				started = time.Now()
			}
			r.game.Step()
			if m := r.report; m != nil {
				us := int(time.Since(started).Microseconds())
				m.MaxStepUS = max(m.MaxStepUS, us)
				if us > 100000 {
					m.SlowSteps++
				}
			}
			r.stepCount++
			if r.skirmish != nil {
				dirty = r.recordArenaFight(now) || r.stepCount%2 == 0 || dirty
			} else {
				dirty = r.updateGameStatus() || r.stepCount%2 == 0 || dirty
			}
		}
		if r.phase == "over" {
			if !r.hasHuman() {
				h.dropRoom(r)
				continue
			}
			if r.hasOnlineHuman() {
				r.abandonedAt = time.Time{}
			} else if r.abandonedAt.IsZero() {
				r.abandonedAt = now
			} else if !now.Before(r.abandonedAt.Add(resultsGrace)) {
				h.dropRoom(r)
				continue
			}
		}
		if dirty {
			r.publish()
		}
	}
}

func (h *hub) presence(r *room, now time.Time) (dirty bool) {
	for i, p := range r.seats {
		if p == nil || p.player.Bot {
			continue
		}
		for f := range p.feeds {
			if !f.expires.IsZero() && !now.Before(f.expires) {
				dirty = h.removeFeed(p, f, now) || dirty
			}
		}
		if !p.warmUntil.IsZero() && !now.Before(p.warmUntil) && len(p.feeds) == 0 {
			p.online = false
			p.clearReady()
			p.dropped = p.warmUntil
			p.warmUntil = time.Time{}
			dirty = true
		}
		if r.phase == "lobby" && (p.left || (!p.online && !p.dropped.IsZero() && !now.Before(p.dropped.Add(lobbyGrace)))) {
			h.invalidate(p)
			r.seats[i] = nil
			dirty = true
		}
	}
	return r.electHost(now) || dirty
}

func (r *room) electHost(now time.Time) bool {
	p := r.at(r.host)
	if p != nil && !p.left && (p.online || p.dropped.IsZero() || now.Before(p.dropped.Add(hostGrace))) {
		return false
	}
	id := 0
	if p != nil && !p.left {
		id = r.host
	}
	for i, seat := range r.seats {
		if seat != nil && !seat.player.Bot && !seat.left && seat.online {
			id = i + 1
			break
		}
	}
	if id == 0 {
		for i, seat := range r.seats {
			if seat != nil && !seat.player.Bot && !seat.left {
				id = i + 1
				break
			}
		}
	}
	if id == r.host {
		return false
	}
	r.host = id
	return true
}

func (h *hub) dropRoom(r *room) {
	r.finishReport(false)
	for _, p := range r.seats {
		if p != nil {
			h.invalidate(p)
		}
	}
	delete(h.rooms, r.code)
}

func (h *hub) invalidate(p *seat) {
	p.forgetReplays()
	if p.token != "" {
		delete(h.sessions, p.token)
		p.token = ""
	}
	for f := range p.feeds {
		close(f.done)
		delete(p.feeds, f)
		h.feeds--
	}
}

func (r *room) at(id int) *seat {
	if id < 1 || id > len(r.seats) {
		return nil
	}
	return r.seats[id-1]
}

func (r *room) vacant() int {
	for i, p := range r.seats {
		if p == nil {
			return i + 1
		}
	}
	return 0
}

func (r *room) hasHuman() bool {
	for _, p := range r.seats {
		if p != nil && !p.player.Bot && !p.left {
			return true
		}
	}
	return false
}

func (r *room) hasOnlineHuman() bool {
	for _, p := range r.seats {
		if p != nil && !p.player.Bot && p.online && !p.left {
			return true
		}
	}
	return false
}

func (r *room) players() []publicSeat {
	list := make([]publicSeat, 0, len(r.seats))
	for _, p := range r.seats {
		if p != nil {
			ready := r.phase == "lobby" && p.online && (p.player.Bot || p.player.ID == r.host || p.ready)
			player := p.player
			if r.phase != "lobby" && p.matchFaction != "" {
				player.Faction = p.matchFaction
			}
			if r.config.Objective == sim.SkirmishObjective {
				// Real roster/team settings are restored on return to normal.
				player.Team, player.Faction = player.ID, ""
				if r.isTeamArena() {
					player.Team = r.arenaTeams[player.ID]
				}
			}
			list = append(list, publicSeat{Player: player, Connected: p.online, Ready: ready})
		}
	}
	return list
}

// Copy before filtering: all viewers in a publication share the input roster.
func (r *room) privateRoster(s *snapshot, p *seat) {
	if r.config.Objective == sim.SkirmishObjective || s.Phase == "over" {
		return
	}
	var known uint16
	if p != nil && s.Phase == "game" && s.Game != nil {
		for _, e := range s.Game.Entities {
			if e.Owner > 0 && e.Kind != "relay" && e.Kind != "ore" {
				p.identified |= 1 << e.Owner
			}
		}
		known = p.identified
	}
	s.Players = append([]publicSeat(nil), s.Players...)
	for i := range s.Players {
		other := &s.Players[i]
		if other.ID != s.You && known&(1<<other.ID) == 0 {
			other.Faction = ""
		}
	}
}

func (r *room) forPlayer(id int, players []publicSeat) (s snapshot) {
	s = snapshot{
		Code: r.code, Host: r.host, You: id, Round: r.round, Phase: r.phase, Config: r.config, Players: players,
		Skirmish: r.skirmishView(id), Pause: r.pauseFor(id),
	}
	p := r.at(id)
	defer r.privateRoster(&s, p)
	if p != nil {
		s.ViewRev = p.viewRev
		if r.phase == "lobby" {
			s.ReadyRev = p.readyRev
		} else if r.phase == "game" && r.game != nil && r.game.IsOut(id) {
			s.Disposition = p.disposition
			if s.Disposition == "" {
				s.Disposition = "defeated"
			}
			if s.Disposition == "waiting" {
				s.Pause = nil
				s.Phase = "lobby"
				return s
			}
		}
	}
	if r.game != nil {
		if p != nil && p.disposition == "watching" {
			if state, ok := r.game.SpectatorView(id); ok {
				s.Game = &state
				return s
			}
		}
		state := r.game.View(id)
		s.Game = &state
	}
	return s
}

// This revision is a personal baseline boundary, not a match tick. It
// changes at server-confirmed defeat, deliberate perspective changes, and
// round transitions, so stale frames cannot be merged into a different view.
func (r *room) resetPerspectives(clearChoices bool) {
	for _, p := range r.seats {
		if p != nil {
			p.viewRev++
			if clearChoices {
				p.disposition = ""
			}
		}
	}
}

func (r *room) updateGameStatus() bool {
	if r.phase != "game" || r.game == nil {
		return false
	}
	if r.game.Ended() {
		r.finishReport(true)
		r.phase = "over"
		r.pause = lanPause{}
		r.resetPerspectives(false)
		return true
	}
	dirty := false
	for _, p := range r.seats {
		if p != nil && !p.player.Bot && !p.left && p.disposition == "" && r.game.IsOut(p.player.ID) {
			p.disposition = "defeated"
			p.viewRev++
			dirty = true
		}
	}
	return dirty
}

func (r *room) publish() {
	r.syncPausePresence()
	var profile *liveMetricTiming
	var started time.Time
	if r.report != nil && r.report.profile != nil && r.phase == "game" {
		profile, started = r.report.profile, time.Now()
	}
	var players []publicSeat
	capture, final := r.replayFrame()
	arenaCapture := r.recordArenaSample()
	for _, p := range r.seats {
		if p == nil {
			continue
		}
		var s snapshot
		if len(p.feeds) > 0 {
			if players == nil {
				players = r.players()
			}
			s = r.forPlayer(p.player.ID, players)
			for f := range p.feeds {
				if profile != nil && s.Game != nil && f == p.metricFeed && started.Sub(p.lastMetric) < 7*time.Second {
					delivery := s
					delivery.metricTiming, delivery.metricQueued = profile, time.Now()
					putLatest(f, delivery)
				} else {
					putLatest(f, s)
				}
			}
		}
		if capture && p.replayOpen != nil {
			r.recordReplay(p, s, final)
		} else if arenaCapture && p.replayOpen != nil {
			r.recordArenaView(p, s, "")
		}
	}
	if profile != nil {
		profile.publish.observe(started)
	}
}

func putLatest(f *feed, s snapshot) {
	select {
	case f.snapshots <- s:
		return
	default:
	}
	select {
	case old := <-f.snapshots:
		if old.metricTiming != nil {
			old.metricTiming.replaced.Add(1)
		}
	default:
	}
	select {
	case f.snapshots <- s:
	default:
	}
}

func (h *hub) resume(token string) (snapshot, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	p := h.sessions[token]
	if p == nil {
		return snapshot{}, noSession()
	}
	return p.room.forPlayer(p.player.ID, p.room.players()), nil
}

func (h *hub) watch(token string, now time.Time, withLease bool) (*feed, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	p := h.sessions[token]
	if p == nil {
		return nil, noSession()
	}
	if h.feeds >= maxFeeds || len(p.feeds) >= maxFeedsPerSeat {
		return nil, issue(429, "Слишком много открытых вкладок этой игры. Закройте лишние и повторите.")
	}
	wasOnline := p.online
	p.online = true
	p.warmUntil = time.Time{}
	p.dropped = time.Time{}
	f := &feed{snapshots: make(chan snapshot, 1), done: make(chan struct{})}
	if withLease {
		f.lease = randomToken()
		f.expires = now.Add(leasePeriod)
	}
	p.feeds[f] = struct{}{}
	h.feeds++
	// Only a subscribed client, not GET /resume or POST /pulse, can
	// awaken an abandoned no-timer match. It sees the frozen tick first.
	p.room.idleMatchAt = time.Time{}
	p.room.idlePaused = false
	pauseChanged := p.room.syncPausePresence()
	if p.room.electHost(now) || !wasOnline || pauseChanged {
		p.room.publish()
	} else {
		putLatest(f, p.room.forPlayer(p.player.ID, p.room.players()))
	}
	return f, nil
}

func (h *hub) unwatch(token string, f *feed, now time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	p := h.sessions[token]
	if p == nil {
		return
	}
	if _, ok := p.feeds[f]; !ok {
		return
	}
	if h.removeFeed(p, f, now) {
		p.room.publish()
	}
}

func (h *hub) removeFeed(p *seat, f *feed, now time.Time) bool {
	close(f.done)
	delete(p.feeds, f)
	if p.metricFeed == f {
		p.metricFeed = nil
	}
	h.feeds--
	if len(p.feeds) == 0 {
		p.online = false
		p.clearReady()
		p.dropped = now
		return true
	}
	return false
}

func (h *hub) pulse(token, lease string, now time.Time, metrics ...*frameMetric) error {
	var batch []frameMetric
	if len(metrics) > 0 && metrics[0] != nil {
		batch = []frameMetric{*metrics[0]}
	}
	return h.pulseBatch(token, lease, now, batch)
}

func (h *hub) pulseBatch(token, lease string, now time.Time, batch []frameMetric) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	p := h.sessions[token]
	if p == nil {
		return noSession()
	}
	for f := range p.feeds {
		if f.lease != "" && f.lease == lease && now.Before(f.expires) {
			p.room.measureBatch(p, f, batch, now)
			e := now.Add(leasePeriod)
			if e.After(f.expires) {
				f.expires = e
			}
			return nil
		}
	}
	return issue(409, "Необходимо восстановить соединение с матчем.")
}

type sessionReply struct {
	Token    string   `json:"token"`
	Snapshot snapshot `json:"snapshot"`
}

const codeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

func randomCode() string {
	var bytes [6]byte
	rand.Read(bytes[:])
	for i, n := range bytes {
		bytes[i] = codeAlphabet[int(n)%len(codeAlphabet)]
	}
	return string(bytes[:])
}

func randomToken() string {
	var bytes [32]byte
	rand.Read(bytes[:])
	return base64.RawURLEncoding.EncodeToString(bytes[:])
}

func randomSeed() int64 {
	var bytes [8]byte
	rand.Read(bytes[:])
	return int64(binary.LittleEndian.Uint64(bytes[:]))
}

func noSession() error {
	return issue(401, "Место в комнате больше не зарезервировано. Войдите заново.")
}

func validName(s string) bool {
	n := utf8.RuneCountInString(s)
	if n < 1 || n > 22 || !utf8.ValidString(s) {
		return false
	}
	var prev rune
	for _, r := range s {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
		case r == '-' || r == '_':
		case r == ' ' && prev != ' ':
		default:
			return false
		}
		prev = r
	}
	return true
}

func validCode(s string) bool {
	if len(s) != 6 {
		return false
	}
	for i := range len(s) {
		if !strings.ContainsRune(codeAlphabet, rune(s[i])) {
			return false
		}
	}
	return true
}

func hasOption(options []sim.Option, id string) bool {
	for _, opt := range options {
		if opt.ID == id {
			return true
		}
	}
	return false
}

func defaultOption(options []sim.Option, fallback string) string {
	if hasOption(options, fallback) || len(options) == 0 {
		return fallback
	}
	return options[0].ID
}

func (h *hub) enter(name, code string, now time.Time) (sessionReply, error) {
	name = strings.TrimSpace(name)
	code = strings.ToUpper(strings.TrimSpace(code))
	if len(name) == len("Бот 1") && strings.EqualFold(name[:len("Бот ")], "Бот ") && name[len(name)-1] >= '1' && name[len(name)-1] <= '8' {
		return sessionReply{}, issue(400, "Имена «Бот 1» – «Бот 8» заняты компьютерными игроками. Выберите другое имя.")
	}
	if !validName(name) {
		return sessionReply{}, issue(400, "Введите имя от 1 до 22 символов: буквы, цифры, дефис, подчёркивание или одиночный пробел.")
	}
	if code != "" && !validCode(code) {
		return sessionReply{}, issue(400, "Недействительное приглашение. Выберите комнату заново.")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return sessionReply{}, issue(503, "Сервер игры выключается.")
	}
	r := h.rooms[code]
	if code == "" {
		if len(h.rooms) >= maxRooms {
			return sessionReply{}, issue(429, "Слишком много комнат на этом компьютере. Закройте ненужные комнаты или выберите одну в списке.")
		}
		for code == "" || h.rooms[code] != nil {
			code = randomCode()
		}
		r = &room{
			code: code, phase: "lobby", host: 1, replay: h.replay, store: h.store,
			config: lobbyConfig{Map: defaultOption(h.rules.Maps, "reservoir"), Mode: "ffa", Minutes: 15, Objective: "control"},
		}
		h.rooms[code] = r
	} else if r == nil {
		return sessionReply{}, issue(404, "Эта комната больше не доступна. Обновите список.")
	}
	if r.phase != "lobby" {
		return sessionReply{}, issue(409, "Матч уже идёт или завершился. Дождитесь следующего лобби.")
	}
	if r.config.Objective == sim.SkirmishObjective {
		if r.isTeamArena() && len(r.players()) >= 4 {
			return sessionReply{}, issue(409, "На командной арене четыре места.")
		}
		if !r.isTeamArena() && len(r.players()) >= 2 {
			return sessionReply{}, issue(409, "На арене Стычки только два места.")
		}
	}
	id := r.vacant()
	if id == 0 {
		return sessionReply{}, issue(409, "В комнате уже восемь игроков.")
	}
	for _, existing := range r.seats {
		if existing != nil && strings.EqualFold(existing.player.Name, name) {
			return sessionReply{}, issue(409, "Игрок с таким именем уже в комнате. Если это вы, откройте исходную вкладку.")
		}
	}
	token := randomToken()
	for h.sessions[token] != nil {
		token = randomToken()
	}
	p := &seat{
		player: sim.Player{
			ID: id, Name: name, Faction: defaultOption(h.rules.Factions, "forge"), Team: r.newTeam(id), Color: r.nextPlayerColor(id),
		},
		room: r, token: token, feeds: make(map[*feed]struct{}), online: true, warmUntil: now.Add(warmPeriod),
	}
	r.seats[id-1] = p
	if r.isTeamArena() {
		r.setArenaTeam(id)
	}
	h.sessions[token] = p
	r.electHost(now)
	r.publish()
	return sessionReply{Token: token, Snapshot: r.forPlayer(id, r.players())}, nil
}

func (r *room) newTeam(id int) int {
	mode := r.config.Mode
	if r.config.Objective == sim.SkirmishObjective {
		mode = r.normalSaved.Mode
	}
	if mode != "teams" {
		return id
	}
	left, right := r.teamCount(1), r.teamCount(2)
	if left <= right {
		return 1
	}
	return 2
}

func (r *room) teamCount(team int) int {
	n := 0
	for _, p := range r.seats {
		if p != nil && p.player.Team == team {
			n++
		}
	}
	return n
}

func (h *hub) leave(token string, now time.Time, clientRound *uint64) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	p := h.sessions[token]
	if p == nil {
		return noSession()
	}
	if (p.room.skirmish != nil && clientRound == nil) || (clientRound != nil && *clientRound != p.room.round) {
		return issue(409, "За это время начался новый раунд. Подтвердите выход ещё раз.")
	}
	if p.room.pause.paused && p.room.game != nil && !p.room.game.IsOut(p.player.ID) {
		return issue(409, "Матч на паузе. Чтобы сохранить место, закройте вкладку; для выхода сначала продолжите матч.")
	}
	h.leaveSeat(p, now)
	return nil
}

// The hub lock is held. Exiting after defeat must not be a new resignation
// nor end a room with other humans. Offline seats keep this round and
// its result until they actually leave.
func (h *hub) leaveSeat(p *seat, now time.Time) {
	r := p.room
	defeatedDeparture := r.phase == "game" && r.game != nil && r.game.IsOut(p.player.ID)
	if r.skirmish != nil && (r.phase == "game" || r.phase == skirmishPickPhase) {
		if r.isTeamArena() {
			r.departTeamArena(p.player.ID, now)
		} else if i := r.skirmish.position(p.player.ID); i >= 0 {
			r.finishArenaSeries(r.skirmish.players[1-i].ID, "left", now)
		}
	}
	switch r.phase {
	case "game":
		if r.skirmish != nil {
			break
		}
		if r.game != nil && !r.game.Ended() && !defeatedDeparture {
			_ = r.game.Command(p.player.ID, sim.Command{Op: "resign"})
		}
		r.updateGameStatus()
	case "lobby":
		r.seats[p.player.ID-1] = nil
	}
	p.online = false
	p.left = true
	p.dropped = now
	p.viewRev++
	h.invalidate(p)
	if !r.hasHuman() {
		h.dropRoom(r)
		return
	}
	r.electHost(now)
	r.publish()
}

type dispositionReply struct {
	OK      bool   `json:"ok"`
	Round   uint64 `json:"round"`
	ViewRev uint64 `json:"viewRev"`
}

func (h *hub) disposition(token string, round uint64, choice string, now time.Time) (dispositionReply, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	p := h.sessions[token]
	if p == nil {
		return dispositionReply{}, noSession()
	}
	r := p.room
	if r.round != round || r.phase != "game" || r.game == nil || r.game.Ended() {
		return dispositionReply{}, issue(409, "Начался другой раунд. Дождитесь обновления матча.")
	}
	if !r.game.IsOut(p.player.ID) {
		return dispositionReply{}, issue(409, "Вы сможете выбрать следующее действие, когда ваше поражение будет подтверждено.")
	}
	var next string
	switch choice {
	case "watch":
		next = "watching"
	case "lobby":
		next = "waiting"
	case "leave":
	default:
		return dispositionReply{}, issue(400, "Выберите наблюдение, лобби матча или выход.")
	}
	if !p.cmdRate.allow(now, 24, 15) {
		return dispositionReply{}, issue(429, "Слишком много запросов. Подождите немного.")
	}
	if choice == "leave" {
		h.leaveSeat(p, now)
	} else if p.disposition != next {
		p.disposition = next
		p.viewRev++
		r.publish()
	}
	return dispositionReply{OK: true, Round: round, ViewRev: p.viewRev}, nil
}

type wireCommand struct {
	Color       string          `json:"color,omitempty"`
	PauseRev    *uint64         `json:"pauseRev,omitempty"`
	SignalTick  *int            `json:"signalTick,omitempty"`
	Count       json.RawMessage `json:"count,omitempty"`
	Op          string          `json:"op"`
	ReadyRev    *uint64         `json:"readyRev,omitempty"`
	Fight       *int            `json:"fight,omitempty"`
	SkirmishRev *uint64         `json:"skirmishRev,omitempty"`
	DraftRev    *uint64         `json:"draftRev,omitempty"`
	IDs         []int           `json:"ids,omitempty"`
	X           *float64        `json:"x,omitempty"`
	Y           *float64        `json:"y,omitempty"`
	Target      int             `json:"target,omitempty"`
	Kind        string          `json:"kind,omitempty"`
	Map         string          `json:"map,omitempty"`
	Mode        string          `json:"mode,omitempty"`
	Minutes     int             `json:"minutes,omitempty"`
	Objective   string          `json:"objective,omitempty"`
	Append      bool            `json:"append,omitempty"`
	Faction     string          `json:"faction,omitempty"`
	Team        int             `json:"team,omitempty"`
}

func (h *hub) command(token string, cmd wireCommand, now time.Time, clientRound *uint64) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	p := h.sessions[token]
	if p == nil {
		return noSession()
	}
	if cmd.Color != "" && cmd.Op != "color" {
		return issue(400, "Цвет выбирается в лобби.")
	}
	if cmd.PauseRev != nil && cmd.Op != "pause-vote" {
		return issue(400, "Номер голосования нужен только для паузы.")
	}
	if cmd.SignalTick != nil && cmd.Op != "ping-ack" {
		return issue(400, "Не удалось прочитать команду подтверждения метки. Повторите действие.")
	}
	if cmd.Op == "ping-ack" && clientRound == nil {
		return issue(400, "Не удалось подтвердить командную метку. Дождитесь обновления матча и повторите действие.")
	}
	if len(cmd.Count) > 0 && cmd.Op != "train" {
		return issue(400, "Серийный заказ возможен только при производстве юнитов.")
	}
	if !p.cmdRate.allow(now, 24, 15) {
		return issue(429, "Слишком много команд подряд. Подождите немного.")
	}
	r := p.room
	if clientRound != nil && *clientRound != r.round {
		return issue(409, "Эта команда относится к другому матчу. Дождитесь обновления данных.")
	}
	if cmd.Op == "pause-vote" {
		return h.pauseVote(p, cmd, now, clientRound)
	}
	if r.skirmish != nil && (r.phase == "game" || r.phase == skirmishPickPhase) {
		return h.arenaCommand(p, cmd, now, clientRound)
	}
	if cmd.Fight != nil || cmd.SkirmishRev != nil || cmd.DraftRev != nil || cmd.Op == "skirmish-pick" {
		return issue(409, "Этап Стычки изменился. Дождитесь нового снимка.")
	}
	switch r.phase {
	case "lobby":
		if !p.online {
			return issue(409, "Связь с комнатой потеряна. Дождитесь восстановления соединения.")
		}
		if cmd.Op == "ready" {
			if cmd.ReadyRev != nil && *cmd.ReadyRev != p.readyRev {
				return issue(409, "Комната изменилась. Подтвердите готовность заново.")
			}
			if cmd.Kind != "on" && cmd.Kind != "off" {
				return issue(400, "Укажите, готовы ли вы к матчу.")
			}
			if p.player.ID != r.host {
				p.ready = cmd.Kind == "on"
				r.publish()
			}
			return nil
		}
		if cmd.Op == "color" {
			if r.config.Objective == sim.SkirmishObjective || len(cmd.IDs) != 0 || cmd.Target != 0 {
				return issue(400, "Выберите цвет для своего места в лобби.")
			}
			if !sim.PlayerColorValid(cmd.Color) {
				return issue(400, "Выберите цвет из палитры.")
			}
			if r.colorTaken(cmd.Color, p.player.ID) {
				return issue(409, "Этот цвет уже занят.")
			}
			if p.player.Color != cmd.Color {
				p.player.Color = cmd.Color
				r.publish()
			}
			return nil
		}
		if cmd.Op == "self" {
			if r.config.Objective == sim.SkirmishObjective {
				return issue(409, "На арене нет командной рассадки или бонусов рас.")
			}
			if cmd.Faction != "random" && !hasOption(h.rules.Factions, cmd.Faction) {
				return issue(400, "Выберите доступную расу.")
			}
			if r.config.Mode == "teams" && cmd.Team != 0 && cmd.Team != p.player.Team {
				if cmd.Team != 1 && cmd.Team != 2 {
					return issue(400, "Выберите первую или вторую команду.")
				}
				if r.teamCount(cmd.Team) >= 4 {
					return issue(409, "В одной команде может быть не больше четырёх игроков.")
				}
				p.player.Team = cmd.Team
				p.clearReady()
			}
			if p.player.Faction != cmd.Faction {
				p.clearReady()
			}
			p.player.Faction = cmd.Faction
			r.publish()
			return nil
		}
		switch cmd.Op {
		case "settings", "bot", "swap", "start":
			if p.player.ID != r.host {
				return issue(403, "Эта настройка доступна только ведущему комнаты.")
			}
		default:
			return issue(400, "Неизвестная команда лобби.")
		}
		switch cmd.Op {
		case "settings":
			if cmd.Objective == sim.SkirmishObjective {
				return issue(400, "Этот режим больше не доступен для новых матчей.")
			}
			restoring := r.config.Objective == sim.SkirmishObjective
			if restoring && cmd.Map == "" && cmd.Mode == "" {
				cmd.Map, cmd.Mode = r.normalSaved.Map, r.normalSaved.Mode
				if cmd.Objective == "" {
					cmd.Objective = r.normalSaved.Objective
				}
				cmd.Minutes = r.normalSaved.Minutes
				if cmd.Minutes == 0 {
					cmd.Minutes = 15
				}
			}
			objective := cmd.Objective
			if objective == "" {
				objective = "control" // Compatible clients did not send the objective.
			}
			minutes := cmd.Minutes
			if objective == "elimination" {
				minutes = 0
			}
			if !hasOption(h.rules.Maps, cmd.Map) || (cmd.Mode != "ffa" && cmd.Mode != "teams") ||
				(objective != "elimination" && objective != "control") ||
				(objective == "control" && minutes != 10 && minutes != 15 && minutes != 20) {
				return issue(400, "Выберите карту и режим. Для контроля доступны 10, 15 или 20 минут.")
			}
			if restoring {
				r.clearArenaBots()
			}
			if !restoring && r.config.Mode != cmd.Mode || restoring && r.normalSaved.Mode != cmd.Mode {
				assignTeams(r, cmd.Mode)
			}
			next := lobbyConfig{Map: cmd.Map, Mode: cmd.Mode, Minutes: minutes, Objective: objective}
			if next != r.config {
				r.clearReady()
			}
			if restoring {
				clear(r.arenaTeams[:])
			}
			r.config = next
		case "swap":
			if r.config.Mode != "teams" || len(cmd.IDs) != 2 {
				return issue(400, "Выберите двух игроков из разных команд.")
			}
			a, b := r.at(cmd.IDs[0]), r.at(cmd.IDs[1])
			if a == nil || b == nil {
				return issue(409, "Выберите двух игроков из разных команд.")
			}
			if r.isTeamArena() {
				if err := r.swapArenaTeams(a, b); err != nil {
					return err
				}
				break
			}
			if a.player.Team == b.player.Team {
				return issue(409, "Выберите двух игроков из разных команд.")
			}
			a.player.Team, b.player.Team = b.player.Team, a.player.Team
			a.clearReady()
			b.clearReady()
		case "bot":
			if err := h.botCommand(r, cmd); err != nil {
				return err
			}
		case "start":
			if err := h.start(r); err != nil {
				return err
			}
		}
		r.publish()
		return nil
	case "game":
		if cmd.Op == "color" {
			return issue(409, "Цвет нельзя менять во время матча.")
		}
		if r.pause.paused {
			return issue(409, "Матч на паузе. Сначала проголосуйте за продолжение.")
		}
		if r.idlePaused {
			return issue(409, "Связь с матчем потеряна. Дождитесь восстановления соединения.")
		}
		if r.game == nil || r.game.IsOut(p.player.ID) {
			return issue(409, "Вы выбыли из текущего раунда.")
		}
		action, err := gameCommand(cmd)
		if err != nil {
			return err
		}
		if err := r.game.Command(p.player.ID, action); err != nil {
			return issue(409, err.Error())
		}
		if r.updateGameStatus() {
			r.publish()
		}
		return nil
	case "over":
		if cmd.Op != "again" {
			return issue(409, "Матч завершён. Начните новый раунд из лобби.")
		}
		if p.player.ID != r.host {
			return issue(403, "Вернуть игроков в лобби может только ведущий.")
		}
		r.game = nil
		r.skirmish = nil
		r.clearReady()
		r.resetPerspectives(true)
		r.phase = "lobby"
		r.stepCount = 0
		r.abandonedAt = time.Time{}
		r.idleMatchAt = time.Time{}
		r.idlePaused = false
		r.pause = lanPause{}
		h.presence(r, now)
		r.publish()
		return nil
	}
	return errors.New("Неизвестное состояние комнаты.")
}

// A queued click from before a connection loss or settings change must
// not silently opt a player into the new configuration.
func (p *seat) clearReady() {
	p.ready = false
	p.readyRev++
}

func (r *room) clearReady() {
	for _, p := range r.seats {
		if p != nil {
			p.clearReady()
		}
	}
}

func assignTeams(r *room, mode string) {
	k := 0
	for _, p := range r.seats {
		if p != nil {
			if mode == "teams" {
				p.player.Team = (k % 2) + 1
				k++
			} else {
				p.player.Team = p.player.ID
			}
		}
	}
}

func (h *hub) botCommand(r *room, cmd wireCommand) error {
	switch cmd.Kind {
	case "fill-arena":
		return issue(409, "Этот режим больше не доступен для новых матчей.")
	case "add":
		if r.isTeamArena() {
			return issue(409, "В командной Стычке нажмите «Заполнить ботами».")
		}
		if r.config.Objective == sim.SkirmishObjective {
			return issue(409, "Стычка рассчитана на двух игроков. Боты недоступны.")
		}
		id := r.vacant()
		if id == 0 {
			return issue(409, "В комнате нет свободного места для бота.")
		}
		counts := make(map[string]int)
		for _, p := range r.seats {
			if p != nil {
				counts[p.player.Faction]++
			}
		}
		faction := defaultOption(h.rules.Factions, "forge")
		for _, candidate := range h.rules.Factions {
			if candidate.ID == sim.BastionFaction {
				continue // no silent change to the three legacy bot factions
			}
			if counts[candidate.ID] < counts[faction] {
				faction = candidate.ID
			}
		}
		name := "Бот " + string(rune('0'+id))
		for {
			conflict := false
			for _, p := range r.seats {
				if p != nil && strings.EqualFold(p.player.Name, name) {
					conflict = true
					break
				}
			}
			if !conflict {
				break
			}
			name += "_"
		}
		r.seats[id-1] = &seat{
			player: sim.Player{ID: id, Name: name, Faction: faction, Team: r.newTeam(id), Bot: true, Color: r.nextPlayerColor(id)},
			room:   r, online: true,
		}
	case "remove":
		p := r.at(cmd.Target)
		if p == nil || !p.player.Bot {
			return issue(400, "Выберите бота, которого хотите убрать.")
		}
		r.seats[cmd.Target-1] = nil
		if p.arenaBot {
			r.arenaTeams[cmd.Target] = 0
		}
	default:
		return issue(400, "Неизвестное действие с ботом.")
	}
	return nil
}

func (h *hub) start(r *room) error {
	if r.config.Objective != "control" && r.config.Objective != "elimination" {
		return issue(400, "Выберите удержание точек или игру на выбывание.")
	}
	if !hasOption(h.rules.Maps, r.config.Map) {
		return issue(400, "Выберите доступную карту.")
	}
	players := make([]sim.Player, 0, maxPlayers)
	for _, p := range r.seats {
		if p != nil {
			if !p.online {
				return issue(409, "Один из игроков отключён. Подождите, пока он вернётся или его место освободится.")
			}
			players = append(players, p.player)
		}
	}
	if problem := sim.MapStartProblem(r.config.Map, r.config.Mode, r.config.Objective,
		len(players), r.teamCount(1), r.teamCount(2)); problem != "" {
		return issue(409, problem)
	}
	if len(players) < 2 {
		return issue(409, "Пригласите второго игрока или добавьте бота.")
	}
	if r.config.Mode == "teams" {
		a, b := r.teamCount(1), r.teamCount(2)
		if a == 0 || a != b {
			return issue(409, "Для командного матча нужны две равные команды. Перейдите в другую сторону или добавьте бота.")
		}
	}
	seed := randomSeed()
	random := rng.New(rng.NewSource(seed))
	for i := range players {
		if players[i].Faction == "random" {
			players[i].Faction = h.rules.Factions[random.Intn(len(h.rules.Factions))].ID
		}
	}
	random.Shuffle(len(players), func(i, j int) { players[i], players[j] = players[j], players[i] })
	if r.config.Mode == "teams" {
		sort.SliceStable(players, func(i, j int) bool { return players[i].Team < players[j].Team })
	}
	game := sim.New(sim.Config{Expanded: true, Map: r.config.Map, Mode: r.config.Mode, Minutes: r.config.Minutes, Objective: r.config.Objective, Seed: seed, Players: players})
	if game == nil {
		return issue(409, "Карта не поддерживает выбранное число игроков или режим матча.")
	}
	for _, v := range players {
		p := r.at(v.ID)
		p.matchFaction = v.Faction
		p.identified = 0
	}
	r.game = game
	r.round++
	r.clearReady()
	r.resetPerspectives(true)
	r.phase = "game"
	r.pause = lanPause{rev: 1}
	r.syncPausePresence()
	r.stepCount = 0
	r.startReport()
	r.startReplay()
	return nil
}

func gameCommand(in wireCommand) (sim.Command, error) {
	if len(in.IDs) > 256 {
		return sim.Command{}, issue(400, "Слишком много юнитов в одной команде.")
	}
	for _, id := range in.IDs {
		if id <= 0 {
			return sim.Command{}, issue(400, "Не удалось распознать выбранный юнит. Выберите юнитов снова.")
		}
	}
	if in.Append && in.Op != "move" && in.Op != "assault" && in.Op != "attack" && in.Op != "hold" && in.Op != "build" && in.Op != "mine" && in.Op != "deliver" && in.Op != "dismantle" {
		return sim.Command{}, issue(400, "Эту команду нельзя поставить в очередь приказов.")
	}
	out := sim.Command{Op: in.Op, IDs: in.IDs, Target: in.Target, Kind: in.Kind, Append: in.Append}
	if len(in.Count) > 0 && (in.Op != "train" || json.Unmarshal(in.Count, &out.Count) != nil || (out.Count != 1 && out.Count != 3)) {
		return sim.Command{}, issue(400, "Можно заказать одного юнита или серию из трёх.")
	}
	switch in.Op {
	case "rally":
		if in.Kind == "clear" {
			if in.X != nil || in.Y != nil || in.Target != 0 {
				return sim.Command{}, issue(400, "Не удалось сбросить точку сбора. Повторите действие.")
			}
			break
		}
		fallthrough
	case "relocate", "move", "assault", "build", "ping":
		if in.X == nil || in.Y == nil || !validCoordinate(*in.X) || !validCoordinate(*in.Y) {
			return sim.Command{}, issue(400, "Нельзя отдать приказ в эту точку. Выберите место на карте.")
		}
		if in.Op == "rally" && in.Target < 0 {
			return sim.Command{}, issue(400, "Эта цель недоступна для точки сбора. Выберите другую.")
		}
		out.X, out.Y = *in.X, *in.Y
	case "patrol":
		if len(in.IDs) == 0 || in.X == nil || in.Y == nil || !validCoordinate(*in.X) || !validCoordinate(*in.Y) || in.Target != 0 || in.Kind != "" {
			return sim.Command{}, issue(400, "Для патруля выберите разведчиков и укажите точку на поле.")
		}
		out.X, out.Y = *in.X, *in.Y
	case "support":
		if len(in.IDs) == 0 || in.Target <= 0 || in.X != nil || in.Y != nil || in.Kind != "" {
			return sim.Command{}, issue(400, "Для сопровождения выберите ремонтника и свою цель.")
		}
	case "dismantle":
		if len(in.IDs) != 1 || in.Target <= 0 || in.Kind != "" || in.X != nil || in.Y != nil {
			return sim.Command{}, issue(400, "Выберите одного Клепальщика и постройку для разбора.")
		}
	case "mine":
		if in.Target == 0 {
			// Coordinates are a public authored resource marker, not an ID
			// chosen by looking into the concealed world.
			if in.X == nil || in.Y == nil || !validCoordinate(*in.X) || !validCoordinate(*in.Y) || in.Kind != "" {
				return sim.Command{}, issue(400, "Укажите отмеченную жилу соли.")
			}
			out.X, out.Y = *in.X, *in.Y
		} else if in.Target < 0 {
			return sim.Command{}, issue(400, "Не выбрана цель команды.")
		}
	case "attack", "deliver", "force-fire":
		if in.Target <= 0 {
			return sim.Command{}, issue(400, "Не выбрана цель команды.")
		}
	case "ping-ack":
		if in.SignalTick == nil || *in.SignalTick < 0 || in.Target < 1 || in.Target > 8 ||
			len(in.IDs) != 0 || in.X != nil || in.Y != nil || in.Kind != "" {
			return sim.Command{}, issue(400, "Не удалось подтвердить эту метку. Выберите её снова.")
		}
		out.SignalTick = *in.SignalTick
	case "undo-step":
		if len(in.IDs) == 0 || in.X != nil || in.Y != nil || in.Target != 0 || in.Kind != "" {
			return sim.Command{}, issue(400, "Для отмены последнего шага выберите свои юниты. Цель не нужна.")
		}
	case "hold":
		if len(in.IDs) == 0 || in.X != nil || in.Y != nil || in.Target != 0 || in.Kind != "" {
			return sim.Command{}, issue(400, "Для удержания позиции выберите свои боевые отряды.")
		}
	case "tech":
		if strings.TrimSpace(in.Kind) == "" || in.X != nil || in.Y != nil || in.Target != 0 {
			return sim.Command{}, issue(400, "Выберите исследование.")
		}
	case "special", "train", "stop", "cancel", "resign":
	default:
		return sim.Command{}, issue(400, "Неизвестная команда матча.")
	}
	return out, nil
}

func validCoordinate(x float64) bool {
	return !math.IsNaN(x) && !math.IsInf(x, 0) && x >= 0 && x <= 1e4
}

type quota struct {
	at     time.Time
	budget float64
}

// Caller owns the protecting mutex. Rate is replenished per second.
func (q *quota) allow(now time.Time, burst, rate float64) bool {
	if q.at.IsZero() {
		q.budget = burst
	} else if now.After(q.at) {
		q.budget = math.Min(burst, q.budget+now.Sub(q.at).Seconds()*rate)
	}
	if now.After(q.at) {
		q.at = now
	}
	if q.budget < 1 {
		return false
	}
	q.budget--
	return true
}

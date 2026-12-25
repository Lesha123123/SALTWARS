package main

import (
	"bytes"
	"compress/gzip"
	"contour/sim"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// No free-form browser fields except the checked graphics preset.
type frameMetric struct {
	Round                           uint64
	Quality                         string
	Lite                            bool
	Tick, Width, Height, Objects    int
	Frames, MS, Slow, Stalls, Worst int
	Draw, MaxDraw, RTT              int
	DPRMilli                        int `json:",omitempty"`
	Run                             int `json:",omitempty"` // transient LAN segment, stripped before storage
}
type pcReport struct {
	Slot, Team int
	Faction    string
	Windows    []frameMetric
	// Local-only derived coverage. Old wire messages and uploaded report
	// schema have no such field. These are observed endpoint ticks, not an
	// estimate of when a client started capturing frames.
	LocalObservation *metricObservation `json:",omitempty"`
	lastRun          int
}

type observedMetricWindow struct {
	ObservedFromTick, ObservedThroughTick int
	ContinuityBreak                       bool `json:",omitempty"`
}

type metricObservation struct {
	EarliestObservedTick, LatestObservedTick int
	DroppedWindows                           int
	Windows                                  []observedMetricWindow // one per retained report window
}

const maxMetricWindows = 480

type matchReport struct {
	ID, Version, Map, Mode, Objective                 string
	Ticks, Bots, Humans, Winner, MaxStepUS, SlowSteps int
	Finished                                          bool
	PCs                                               map[int]*pcReport
	Scores                                            []sim.Score
	Timing                                            *matchTiming `json:",omitempty"`
	profile                                           *liveMetricTiming
}
type timingWindow struct {
	Samples, TotalUS, MaxUS uint64
}

type stageTiming struct {
	mu sync.Mutex
	s  timingWindow
}

func (s *stageTiming) observe(start time.Time) {
	us := uint64(time.Since(start).Microseconds())
	s.mu.Lock()
	s.s.Samples++
	s.s.TotalUS += us
	s.s.MaxUS = max(s.s.MaxUS, us)
	s.mu.Unlock()
}

func (s *stageTiming) read() timingWindow {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.s
}

// These are room totals, not profiles of a tracked PC or of a match's hidden
// state. They start at the first accepted metric and are frozen at finish.
// The stream stages cover feeds of currently reporting seats only.
type matchTiming struct {
	Publish, QueueWait, DeltaBuild, EncodeWrite timingWindow
	Replaced, ClockOnlyHeld, FailedWrites       uint64
}

type liveMetricTiming struct {
	publish, queueWait, deltaBuild, encodeWrite stageTiming
	replaced, clockOnlyHeld, failedWrites       atomic.Uint64
}

func (p *liveMetricTiming) read() *matchTiming {
	return &matchTiming{
		Publish: p.publish.read(), QueueWait: p.queueWait.read(), DeltaBuild: p.deltaBuild.read(),
		EncodeWrite: p.encodeWrite.read(), Replaced: p.replaced.Load(),
		ClockOnlyHeld: p.clockOnlyHeld.Load(), FailedWrites: p.failedWrites.Load(),
	}
}

const maxMetricSegments = 8

type reportStore struct {
	transport     http.RoundTripper
	dir, endpoint string
	queue         chan *matchReport
	wake          chan struct{}
	done          sync.WaitGroup
}

func (r *room) startReport() {
	if r.store == nil {
		return
	}
	var id [16]byte
	if _, e := rand.Read(id[:]); e != nil {
		return
	}
	m := &matchReport{ID: hex.EncodeToString(id[:]), Version: appVersion, Map: r.config.Map, Mode: r.config.Mode, Objective: r.config.Objective, PCs: map[int]*pcReport{}}
	for _, p := range r.seats {
		if p != nil {
			if p.player.Bot {
				m.Bots++
			} else {
				m.Humans++
			}
		}
	}
	r.report = m
}
func (r *room) measure(p *seat, x frameMetric, now time.Time) {
	r.measureBatch(p, nil, []frameMetric{x}, now)
}

func (r *room) measureBatch(p *seat, f *feed, batch []frameMetric, now time.Time) {
	m := r.report
	if m == nil || p.player.Bot || r.phase != "game" || len(batch) == 0 || len(batch) > maxMetricSegments || now.Sub(p.lastMetric) < 2*time.Second {
		return
	}
	total := 0
	for _, x := range batch {
		if x.MS < 0 || x.MS > 30000 {
			return
		}
		total += x.MS
	}
	if total > 30000 {
		return
	}
	first := true
	for _, x := range batch {
		if !r.validMetric(x) {
			continue
		}
		separate := first && p.metricFeed != f
		if first {
			p.lastMetric, p.metricFeed = now, f
			if m.profile == nil {
				m.profile = &liveMetricTiming{}
			}
			first = false
		}
		r.addMetric(m, p, x, separate)
	}
}

func (r *room) validMetric(x frameMetric) bool {
	if x.Round != r.round || x.Tick < 0 || x.Tick > r.stepCount+10 || x.DPRMilli < 0 || x.DPRMilli > 8000 || x.Run < 0 || x.Run > 1<<31-1 {
		return false
	}
	switch x.Quality {
	case "minimal", "light", "normal", "ultra":
	default:
		return false
	}
	return x.MS >= 200 && x.MS <= 30000 && x.Frames >= 1 && x.Frames <= 30000 &&
		x.Slow >= 0 && x.Slow <= x.Frames && x.Stalls >= 0 && x.Stalls <= x.Slow &&
		x.Width >= 1 && x.Width <= 16384 && x.Height >= 1 && x.Height <= 16384 &&
		x.Draw >= 0 && x.Draw <= 60000 && x.MaxDraw >= 0 && x.MaxDraw <= x.Draw &&
		x.Worst >= 0 && x.Worst <= x.MS && x.Objects >= 0 && x.Objects <= 50000 &&
		x.RTT >= 0 && x.RTT <= 30000
}

func (r *room) addMetric(m *matchReport, p *seat, x frameMetric, separate bool) {
	id := p.player.ID
	pc := m.PCs[id]
	if pc == nil {
		faction := p.matchFaction
		if faction == "" || r.skirmish != nil {
			faction = p.player.Faction
		}
		pc = &pcReport{Slot: id, Team: p.player.Team, Faction: faction}
		m.PCs[id] = pc
	}
	// Start/end can only be derived from received endpoint ticks. Do not
	// infer a start from wall milliseconds: pause, reconnect and packet
	// coalescing make that inaccurate.
	if pc.LocalObservation == nil {
		pc.LocalObservation = &metricObservation{
			EarliestObservedTick: x.Tick, LatestObservedTick: x.Tick,
		}
		// Defensive compatibility if a caller has an earlier in-memory
		// report without coverage. Do not invent starts for those windows.
		for _, old := range pc.Windows {
			pc.LocalObservation.EarliestObservedTick = min(pc.LocalObservation.EarliestObservedTick, old.Tick)
			pc.LocalObservation.LatestObservedTick = max(pc.LocalObservation.LatestObservedTick, old.Tick)
			pc.LocalObservation.Windows = append(pc.LocalObservation.Windows, observedMetricWindow{
				ObservedFromTick: old.Tick, ObservedThroughTick: old.Tick,
			})
		}
	}
	observation := pc.LocalObservation
	observation.EarliestObservedTick = min(observation.EarliestObservedTick, x.Tick)
	observation.LatestObservedTick = max(observation.LatestObservedTick, x.Tick)
	// Combine only adjacent slices of the same continuous backing geometry.
	// Store no ephemeral client run ID or feed identity in the report.
	n, run := len(pc.Windows), x.Run
	x.Run = 0
	if n > 0 && !separate && pc.lastRun == run {
		a := &pc.Windows[n-1]
		if a.Tick/150 == x.Tick/150 && a.Quality == x.Quality && a.Lite == x.Lite &&
			a.Width == x.Width && a.Height == x.Height && a.DPRMilli == x.DPRMilli && a.MS+x.MS <= 30000 {
			a.Frames += x.Frames
			a.MS += x.MS
			a.Slow += x.Slow
			a.Stalls += x.Stalls
			a.Draw += x.Draw
			a.Worst = max(a.Worst, x.Worst)
			a.MaxDraw = max(a.MaxDraw, x.MaxDraw)
			a.Objects = max(a.Objects, x.Objects)
			a.RTT = max(a.RTT, x.RTT)
			a.Tick = x.Tick
			seen := &observation.Windows[n-1]
			seen.ObservedFromTick = min(seen.ObservedFromTick, x.Tick)
			seen.ObservedThroughTick = max(seen.ObservedThroughTick, x.Tick)
			return
		}
	}
	if n >= maxMetricWindows {
		pc.Windows = pc.Windows[1:]
		observation.Windows = observation.Windows[1:]
		observation.DroppedWindows++
	}
	breaksContinuity := n > 0 && (separate || pc.lastRun != run)
	pc.lastRun = run
	pc.Windows = append(pc.Windows, x)
	observation.Windows = append(observation.Windows, observedMetricWindow{
		ObservedFromTick: x.Tick, ObservedThroughTick: x.Tick,
		ContinuityBreak: breaksContinuity,
	})
}
func (r *room) finishReport(finished bool) {
	m := r.report
	r.report = nil
	if m == nil || len(m.PCs) == 0 {
		return
	}
	m.Ticks = r.stepCount
	m.Finished = finished
	if m.profile != nil {
		m.Timing = m.profile.read()
		m.profile = nil
	}
	if finished && r.game != nil {
		for id := range m.PCs {
			v := r.game.View(id)
			m.Winner = v.Winner
			for _, score := range v.Scores {
				if m.PCs[score.ID] != nil {
					m.Scores = append(m.Scores, score)
				}
			}
			break
		}
	}
	select {
	case r.store.queue <- m:
	default:
		fmt.Println("SALTWARS: очередь отчётов заполнена")
	}
}

const reportURL = "https://ikcpoinymnnmrkfetooa.supabase.co/functions/v1/match-report"
const reportPublicKey = "sb_publishable_ELkVB_MKBkNrpNS2KJ6sdg_BRHBBvxz"

func reportEndpoint() string {
	if v, ok := os.LookupEnv("SALTWARS_METRICS_URL"); ok {
		return strings.TrimSpace(v)
	}
	return reportURL
}

func newReportStore(dir, endpoint string) *reportStore {
	if err := os.MkdirAll(dir, 0700); err != nil {
		fmt.Println("SALTWARS: нет доступа к папке отчётов")
		return nil
	}
	s := &reportStore{dir: dir, endpoint: endpoint, queue: make(chan *matchReport, 64), wake: make(chan struct{}, 1)}
	s.done.Add(1)
	go func() {
		defer s.done.Done()
		for m := range s.queue {
			if err := s.save(m); err != nil {
				fmt.Println("SALTWARS: ошибка записи отчёта", err)
				continue
			}
			select {
			case s.wake <- struct{}{}:
			default:
			}
		}
	}()
	if strings.HasPrefix(endpoint, "https://") {
		go s.uploadLoop()
	}
	return s
}
func (s *reportStore) save(m *matchReport) error {
	path := filepath.Join(s.dir, m.ID+".json.gz")
	f, e := os.OpenFile(path+".tmp", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if e != nil {
		return e
	}
	z := gzip.NewWriter(f)
	e = json.NewEncoder(z).Encode(m)
	if err := z.Close(); e == nil {
		e = err
	}
	if err := f.Close(); e == nil {
		e = err
	}
	if e != nil {
		return e
	}
	return os.Rename(path+".tmp", path)
}

// Inspect only the existing bounded local report spool before upload.
// If no new local observation metadata is present, transmit the original
// gzip byte stream unchanged. Otherwise remove only that local field from
// the raw JSON so every old value/key stays the same; reject unexpected
// new report/seat/window keys rather than accidentally uploading them.
// No additional requests, destination, credential or identity is created.
const maxLegacyReportJSON = 4 << 20

func legacyUploadBody(f *os.File) (io.Reader, error) {
	z, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(io.LimitReader(z, maxLegacyReportJSON+1))
	if closeErr := z.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return nil, err
	}
	if len(raw) > maxLegacyReportJSON {
		return nil, fmt.Errorf("report exceeds legacy inspection bound")
	}
	var root map[string]json.RawMessage
	if err = json.Unmarshal(raw, &root); err != nil {
		return nil, err
	}
	var pcs map[string]json.RawMessage
	if err = json.Unmarshal(root["PCs"], &pcs); err != nil {
		return nil, err
	}
	fields := make(map[string]map[string]json.RawMessage, len(pcs))
	strip := false
	for slot, payload := range pcs {
		var seat map[string]json.RawMessage
		if err = json.Unmarshal(payload, &seat); err != nil || seat == nil {
			return nil, fmt.Errorf("invalid report seat")
		}
		if _, has := seat["LocalObservation"]; has {
			strip = true
			delete(seat, "LocalObservation")
		}
		fields[slot] = seat
	}
	if !strip {
		if _, err = f.Seek(0, io.SeekStart); err != nil {
			return nil, err
		}
		return f, nil
	}
	for key := range root {
		switch key {
		case "ID", "Version", "Map", "Mode", "Objective", "Ticks", "Bots", "Humans", "Winner", "MaxStepUS", "SlowSteps", "Finished", "PCs", "Scores", "Timing":
		default:
			return nil, fmt.Errorf("non-legacy report field")
		}
	}
	for slot, seat := range fields {
		for key := range seat {
			switch key {
			case "Slot", "Team", "Faction", "Windows":
			default:
				return nil, fmt.Errorf("non-legacy seat field")
			}
		}
		var windows []map[string]json.RawMessage
		if err = json.Unmarshal(seat["Windows"], &windows); err != nil {
			return nil, err
		}
		for _, window := range windows {
			for key := range window {
				switch key {
				case "Round", "Quality", "Lite", "Tick", "Width", "Height", "Objects", "Frames", "MS", "Slow", "Stalls", "Worst", "Draw", "MaxDraw", "RTT", "DPRMilli":
				default:
					return nil, fmt.Errorf("non-legacy window field")
				}
			}
		}
		pcs[slot], err = json.Marshal(seat)
		if err != nil {
			return nil, err
		}
	}
	root["PCs"], err = json.Marshal(pcs)
	if err != nil {
		return nil, err
	}
	var compressed bytes.Buffer
	writer := gzip.NewWriter(&compressed)
	err = json.NewEncoder(writer).Encode(root)
	if closeErr := writer.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return nil, err
	}
	return &compressed, nil
}

func (s *reportStore) send(path string) error {
	f, e := os.Open(path)
	if e != nil {
		return e
	}
	defer f.Close()
	body, e := legacyUploadBody(f)
	if e != nil {
		return e // fail closed; retain the report in the existing spool
	}
	req, e := http.NewRequest("POST", s.endpoint, body)
	if e != nil {
		return e
	}
	if s.endpoint == reportURL {
		req.Header.Set("apikey", reportPublicKey)
	}
	req.Header.Set("Content-Type", "application/gzip")
	c := http.Client{Timeout: 20 * time.Second, Transport: s.transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := c.Do(req)
	if e != nil {
		return e
	}
	defer res.Body.Close()
	var ack struct{ ID string }
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 512)).Decode(&ack) != nil || ack.ID+".json.gz" != filepath.Base(path) {
		return fmt.Errorf("upload not confirmed")
	}
	return nil
}
func (s *reportStore) uploadLoop() {
	timer := time.NewTicker(5 * time.Minute)
	defer timer.Stop()
	for {
		files, _ := filepath.Glob(filepath.Join(s.dir, "*.json.gz"))
		for _, file := range files {
			if s.send(file) != nil {
				// Keep failed uploads and retry on the next pass.
				time.Sleep(5 * time.Second)
				continue
			}
			if os.Remove(file) != nil {
				break
			}
			time.Sleep(2 * time.Second)
		}
		select {
		case <-timer.C:
		case <-s.wake:
		}
	}
}

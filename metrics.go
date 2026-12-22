package main

import (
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
}
type pcReport struct {
	Slot, Team int
	Faction    string
	Windows    []frameMetric
}
type matchReport struct {
	ID, Version, Map, Mode, Objective                 string
	Ticks, Bots, Humans, Winner, MaxStepUS, SlowSteps int
	Finished                                          bool
	PCs                                               map[int]*pcReport
	Scores                                            []sim.Score
}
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
	m := r.report
	if m == nil || p.player.Bot || r.phase != "game" || x.Round != r.round || x.Tick < 0 || x.Tick > r.stepCount+10 || now.Sub(p.lastMetric) < 2*time.Second {
		return
	}
	switch x.Quality {
	case "minimal", "light", "normal", "ultra":
	default:
		return
	}
	if x.MS < 200 || x.MS > 30000 || x.Frames < 1 || x.Frames > 30000 || x.Slow < 0 || x.Slow > x.Frames || x.Stalls < 0 || x.Stalls > x.Slow || x.Width < 1 || x.Width > 16384 || x.Height < 1 || x.Height > 16384 || x.Draw < 0 || x.Draw > 60000 || x.MaxDraw < 0 || x.MaxDraw > x.Draw || x.Worst < 0 || x.Worst > x.MS || x.Objects < 0 || x.Objects > 50000 || x.RTT < 0 || x.RTT > 30000 {
		return
	}
	p.lastMetric = now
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
	// Combine same-preset readings into 15 second windows. Bound memory in unlimited games.
	n := len(pc.Windows)
	if n > 0 {
		a := &pc.Windows[n-1]
		if a.Tick/150 == x.Tick/150 && a.Quality == x.Quality && a.Lite == x.Lite && a.MS < 30000 {
			a.Frames += x.Frames
			a.MS += x.MS
			a.Slow += x.Slow
			a.Stalls += x.Stalls
			a.Draw += x.Draw
			a.Worst = max(a.Worst, x.Worst)
			a.MaxDraw = max(a.MaxDraw, x.MaxDraw)
			a.Objects = max(a.Objects, x.Objects)
			a.RTT = max(a.RTT, x.RTT)
			a.Width = x.Width
			a.Height = x.Height
			a.Tick = x.Tick
			return
		}
	}
	if n >= 480 {
		pc.Windows = pc.Windows[1:]
	}
	pc.Windows = append(pc.Windows, x)
}
func (r *room) finishReport(finished bool) {
	m := r.report
	r.report = nil
	if m == nil || len(m.PCs) == 0 {
		return
	}
	m.Ticks = r.stepCount
	m.Finished = finished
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
func (s *reportStore) send(path string) error {
	f, e := os.Open(path)
	if e != nil {
		return e
	}
	defer f.Close()
	req, e := http.NewRequest("POST", s.endpoint, f)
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

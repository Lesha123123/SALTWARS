package main

// The recorder sees only immutable, already personalised sim.State values.
// Nothing here can simulate a turn, look up an actor, or widen a seat's sight.
import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"sync/atomic"
	"time"

	"contour/sim"
)

const (
	replaySampleTicks = 2
	replayBlockFrames = 5 * sim.Hz / replaySampleTicks
	replayQueueSize   = 48
	replaySavedCount  = 2
	replaySealCount   = 2
	replayServeSlots  = 8
)

type replayLimits struct {
	ticks, plain, packed, staging, perSeat, total int
}

var standardReplayLimits = replayLimits{
	ticks: 30 * 60 * sim.Hz, plain: 2 << 20, packed: 384 << 10,
	staging: 32 << 20, perSeat: 12 << 20, total: 128 << 20,
}

type replayCause int32

const (
	replayOK replayCause = iota
	replayBusy
	replayLimit
	replayInvalid
	replayDiscarded
)

func (c replayCause) explain() string {
	switch c {
	case replayBusy:
		return "Повтор не сохранён: сервер не успевал записывать данные матча."
	case replayLimit:
		return "Повтор не сохранён: превышен допустимый размер или длительность записи."
	case replayInvalid:
		return "Повтор не сохранён: записана только часть матча."
	}
	return "Повтор не сохранён."
}

type replaySummary struct {
	Round  uint64      `json:"round"`
	Config lobbyConfig `json:"config"`
	You    int         `json:"you"`
	Ticks  int         `json:"ticks"`
	Frames int         `json:"frames"`
	Winner int         `json:"winner"`
	Reason string      `json:"reason"`
	Kind   string      `json:"kind,omitempty"`
}
type replayBlockIndex struct {
	First int `json:"first"`
	Count int `json:"count"`
}
type replayManifest struct {
	replaySummary
	Version int                  `json:"version"`
	Blocks  []replayBlockIndex   `json:"blocks"`
	Arena   *arenaReplayManifest `json:"arena,omitempty"`
}
type replayIndex struct {
	Version int             `json:"version"`
	Recent  []replaySummary `json:"recent"`
	Round   uint64          `json:"round,omitempty"`
	Status  string          `json:"status,omitempty"`
	Message string          `json:"message,omitempty"`
}
type replayArchive struct {
	manifest replayManifest
	packed   [][]byte
	size     int
}
type replayTrack struct {
	store   *replayStore
	round   uint64
	config  lobbyConfig
	you     int
	players []publicSeat
	cause   atomic.Int32
	sealed  atomic.Pointer[replayArchive]
}

func (t *replayTrack) failed(c replayCause) { t.cause.CompareAndSwap(0, int32(c)) }
func (t *replayTrack) discard() {
	t.cause.Store(int32(replayDiscarded))
	if a := t.sealed.Swap(nil); a != nil {
		t.store.used.Add(-int64(a.size))
	}
}

type replayJob struct {
	track *replayTrack
	state *sim.State
	final bool
	arena arenaReplayMoment
}
type replayStore struct {
	limits        replayLimits
	jobs          chan replayJob
	stop, stopped chan struct{}
	serving       chan struct{}
	used          atomic.Int64 // Both recording and sealed compressed bytes, not RSS.
}

func newReplayStore(limits replayLimits) *replayStore {
	r := &replayStore{limits: limits, jobs: make(chan replayJob, replayQueueSize),
		stop: make(chan struct{}), stopped: make(chan struct{}), serving: make(chan struct{}, replayServeSlots)}
	go r.run()
	return r
}
func (r *replayStore) offer(j replayJob) {
	if j.track.cause.Load() != 0 {
		return
	}
	select {
	case r.jobs <- j:
	default:
		j.track.failed(replayBusy)
	}
}

type replayAssembly struct {
	raw                      []byte
	count, last, total, size int
	old                      snapshot
	index                    []replayBlockIndex
	blocks                   [][]byte
	codec                    deltaScratch
	arena                    *arenaReplayAssembler
}
type replayFrame struct {
	Full  *snapshot        `json:"full,omitempty"`
	Delta *deltaFrame      `json:"delta,omitempty"`
	Arena *arenaReplayMark `json:"a,omitempty"`
}
type replayWorker struct {
	s       *replayStore
	active  map[*replayTrack]*replayAssembly
	staging int // Sum of buffer capacities, not just bytes currently occupied.
	zip     *gzip.Writer
}

func (s *replayStore) run() {
	defer close(s.stopped)
	w := replayWorker{s: s, active: make(map[*replayTrack]*replayAssembly)}
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for {
		// Favour shutdown over draining an obsolete game's backlog.
		select {
		case <-s.stop:
			w.clear()
			return
		default:
		}
		select {
		case <-s.stop:
			w.clear()
			return
		case <-tick.C:
			for t := range w.active {
				if t.cause.Load() != 0 {
					w.drop(t)
				}
			}
		case j := <-s.jobs:
			w.write(j)
		}
	}
}
func (w *replayWorker) clear() {
	for t := range w.active {
		w.drop(t)
	}
	for len(w.s.jobs) > 0 {
		<-w.s.jobs
	}
}
func (w *replayWorker) drop(t *replayTrack) {
	if a := w.active[t]; a != nil {
		w.staging -= cap(a.raw)
		w.s.used.Add(-int64(a.size))
		delete(w.active, t)
	}
}

func (w *replayWorker) appendFrame(a *replayAssembly, f replayFrame) bool {
	m, err := json.Marshal(f)
	if err != nil {
		return false
	}
	n := len(a.raw) + len(m) + 2 // delimiter, plus room for the closing bracket
	if n > w.s.limits.plain {
		return false
	}
	if n > cap(a.raw) {
		c := min(w.s.limits.plain, max(n, max(4096, cap(a.raw)*2)))
		if w.staging+c-cap(a.raw) > w.s.limits.staging {
			return false
		}
		next := make([]byte, len(a.raw), c)
		copy(next, a.raw)
		w.staging += c - cap(a.raw)
		a.raw = next
	}
	char := byte(',')
	if len(a.raw) == 0 {
		char = '['
	}
	a.raw = append(a.raw, char)
	a.raw = append(a.raw, m...)
	return true
}

var errReplayBlock = errors.New("replay block size limit")

type replayBlockBuffer struct {
	bytes.Buffer
	limit int
}

func (b *replayBlockBuffer) Write(p []byte) (int, error) {
	if b.Len()+len(p) > b.limit {
		return 0, errReplayBlock
	}
	return b.Buffer.Write(p)
}
func (w *replayWorker) flush(a *replayAssembly) bool {
	if a.count == 0 {
		return true
	}
	a.raw = append(a.raw, ']')
	b := replayBlockBuffer{limit: w.s.limits.packed}
	if w.zip == nil {
		w.zip, _ = gzip.NewWriterLevel(&b, gzip.BestSpeed)
	} else {
		w.zip.Reset(&b)
	}
	_, err := w.zip.Write(a.raw)
	closeErr := w.zip.Close()
	// Do not retain a reference to the last compressed buffer in the writer.
	w.zip.Reset(nilWriter{})
	if err != nil || closeErr != nil {
		return false
	}
	if a.size+b.Len() > w.s.limits.perSeat {
		return false
	}
	for {
		used := w.s.used.Load()
		if used+int64(b.Len()) > int64(w.s.limits.total) {
			return false
		}
		if w.s.used.CompareAndSwap(used, used+int64(b.Len())) {
			break
		}
	}
	part := make([]byte, b.Len())
	copy(part, b.Bytes())
	a.index = append(a.index, replayBlockIndex{First: a.total - a.count, Count: a.count})
	a.blocks = append(a.blocks, part)
	a.size += len(part)
	w.staging -= cap(a.raw)
	a.raw = nil
	a.count = 0
	a.old = snapshot{}
	return true
}

type nilWriter struct{}

func (nilWriter) Write(p []byte) (int, error) { return len(p), nil }

func (w *replayWorker) write(j replayJob) {
	if j.track.config.Objective == sim.SkirmishObjective {
		w.writeArena(j)
		return
	}
	t, g := j.track, j.state
	if t.cause.Load() != 0 {
		w.drop(t)
		return
	}
	if g.Tick > w.s.limits.ticks {
		t.failed(replayLimit)
		w.drop(t)
		return
	}
	a := w.active[t]
	if a == nil {
		if j.final || g.Over || g.Tick != 0 {
			t.failed(replayInvalid)
			return
		}
		a = &replayAssembly{codec: deltaScratch{motion: true, packedMotion: true, packedCells: true}}
		w.active[t] = a
	} else if (!j.final && g.Tick != a.last+replaySampleTicks) ||
		(j.final && (g.Tick < a.last || g.Tick > a.last+replaySampleTicks)) || g.Over != j.final {
		t.failed(replayInvalid)
		w.drop(t)
		return
	}
	s := snapshot{You: t.you, Round: t.round, Phase: "game", Config: t.config, Players: t.players, Game: g}
	if j.final {
		s.Phase = "over"
	}
	f := replayFrame{Full: &s}
	if a.count > 0 && !j.final {
		patch, ok := a.codec.build(a.old, s, uint64(a.count))
		if !ok {
			t.failed(replayInvalid)
			w.drop(t)
			return
		}
		f = replayFrame{Delta: patch}
	}
	if !w.appendFrame(a, f) {
		t.failed(replayLimit)
		w.drop(t)
		return
	}
	a.total++
	a.count++
	a.last = g.Tick
	a.old = s
	if (j.final || a.count >= replayBlockFrames) && !w.flush(a) {
		t.failed(replayLimit)
		w.drop(t)
		return
	}
	if !j.final {
		return
	}

	out := &replayArchive{manifest: replayManifest{Version: 1, Blocks: a.index,
		replaySummary: replaySummary{Round: t.round, Config: t.config, You: t.you, Ticks: g.Tick, Frames: a.total, Winner: g.Winner, Reason: g.Reason}},
		packed: a.blocks, size: a.size}
	delete(w.active, t) // the packed charge transfers to the immutable archive
	t.sealed.Store(out)
	if t.cause.Load() != 0 {
		t.discard()
	} // an eviction/leave may have raced completion
}

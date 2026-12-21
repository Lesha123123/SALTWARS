package main

// Opt-in: identical already-personalised 4x4 snapshots and delivery cadence,
// the live delta builder, Go gzip BestSpeed and an SSE flush for each event.
import (
	"bytes"
	"compress/gzip"
	"contour/sim"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"reflect"
	"strconv"
	"syscall"
	"testing"
	"time"
)

type cellsReplay struct {
	start [8]snapshot
	steps [][8]snapshot
}

func makeCellsReplay(t *testing.T, seed int64, arena string, active bool) cellsReplay {
	t.Helper()
	var players []sim.Player
	for i := range 8 {
		players = append(players, sim.Player{ID: i + 1, Team: i%2 + 1, Name: fmt.Sprintf("Игрок %d", i+1), Faction: []string{"forge", "drift", "prism"}[i%3]})
	}
	g := sim.New(sim.Config{Map: arena, Mode: "teams", Seed: seed, Players: players, Minutes: 15})
	if active {
		for _, p := range players {
			var ids []int
			for _, e := range g.View(p.ID).Entities {
				if e.Owner == p.ID && e.Kind == "hq" {
					ids = append(ids, e.ID)
				}
			}
			for range 2 {
				if err := g.Command(p.ID, sim.Command{Op: "train", IDs: ids, Kind: "scout"}); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	for range 240 {
		g.Step()
	}
	snap := func(id int) snapshot {
		v := g.View(id)
		return snapshot{Code: "TEAM24", Round: 1, You: id, Phase: "game", Game: &v}
	}
	var r cellsReplay
	for i := range r.start {
		r.start[i] = snap(i + 1)
	}
	for tick := range 160 {
		if active && (tick == 0 || tick == 70 || tick == 120) {
			for id := 1; id <= 8; id++ {
				v := g.View(id)
				var crew []int
				var home sim.Entity
				for _, e := range v.Entities {
					if e.Owner == id && e.Kind == "scout" {
						crew = append(crew, e.ID)
					}
					if e.Owner == id && e.Kind == "hq" {
						home = e
					}
				}
				center := float64(v.W) / 2
				length := math.Hypot(center-home.X, center-home.Y)
				x, y := (center-home.X)/length, (center-home.Y)/length
				xx, yy := center+x*10-y*float64(13-tick%19), center+y*10+x*float64(13-tick%19)
				if len(crew) != 2 {
					t.Fatalf("expected 2 scouts, got %d", len(crew))
				}
				if err := g.Command(id, sim.Command{Op: "move", IDs: crew, X: xx, Y: yy}); err != nil {
					t.Fatal(err)
				}
			}
		}
		g.Step()
		if tick%2 != 1 {
			continue
		}
		var views [8]snapshot
		for i := range views {
			views[i] = snap(i + 1)
		}
		r.steps = append(r.steps, views)
	}
	return r
}

func jsonCellControl(t *testing.T, r cellsReplay) {
	t.Helper()
	legacy, modern := [8]deltaScratch{}, [8]deltaScratch{}
	var held [8]int
	seq := [8]uint64{1, 1, 1, 1, 1, 1, 1, 1}
	base := r.start
	for _, row := range r.steps {
		for i, n := range row {
			old := base[i]
			f, ok := legacy[i].build(old, n, seq[i])
			modern[i].packedCells = true
			p, yes := modern[i].build(old, n, seq[i])
			if !ok || !yes || f.canHoldClock(old.Game) != p.canHoldClock(old.Game) {
				t.Fatal("codec changed frame or cadence")
			}
			if f.canHoldClock(old.Game) {
				held[i]++
				continue
			}
			f.Coalesced, p.Coalesced = held[i], held[i]
			w := *p
			w.Fog, w.Terrain, w.PackedFog, w.PackedTerrain = f.Fog, f.Terrain, "", ""
			if !reflect.DeepEqual(&w, f) {
				t.Fatal("codec changed non-cell fields")
			}
			bytesA, _ := json.Marshal(f)
			bytesB, _ := json.Marshal(p)
			if len(bytesB) > len(bytesA) || p.PackedFog != "" && len(p.Fog) > 0 || p.PackedTerrain != "" && len(p.Terrain) > 0 {
				t.Fatal("unexpected JSON size or duplicate forms")
			}
			var wire wireDelta
			if err := json.Unmarshal(bytesB, &wire); err != nil {
				t.Fatal(err)
			}
			got, err := wire.apply(old, seq[i])
			if err != nil || !reflect.DeepEqual(got, n) {
				t.Fatalf("independent v1 decoder mismatch: %v", err)
			}
			seq[i], held[i], base[i] = p.Seq, 0, n
		}
	}
}

type measuredCellStream struct {
	b                                bytes.Buffer
	z                                *gzip.Writer
	e                                *json.Encoder
	last                             snapshot
	diff                             deltaScratch
	seq                              uint64
	held, packets, maps, body, model int
}

func (s *measuredCellStream) write(prefix string, v any) int {
	_, _ = s.z.Write([]byte(prefix))
	if err := s.e.Encode(v); err != nil {
		panic(err)
	}
	_, _ = s.z.Write([]byte("\n"))
	if err := s.z.Flush(); err != nil {
		panic(err)
	}
	n := s.b.Len()
	s.b.Reset()
	return n
}
func (s *measuredCellStream) start(snap snapshot, pack bool) {
	s.z, _ = gzip.NewWriterLevel(&s.b, gzip.BestSpeed)
	s.e = json.NewEncoder(s.z)
	s.diff = deltaScratch{motion: true, packedMotion: true, packedCells: pack}
	s.last, s.seq = snap, 1
	s.write("event: snapshot\ndata: ", &snap) // warms gzip; not counted
}
func (s *measuredCellStream) frame(n snapshot) {
	p, ok := s.diff.build(s.last, n, s.seq)
	if !ok {
		panic("unexpected full frame in paired replay")
	}
	if p.canHoldClock(s.last.Game) {
		s.held++
		return
	}
	p.Coalesced = s.held
	if p.PackedFog != "" || p.PackedTerrain != "" {
		s.maps++
	}
	size := s.write("event: delta\ndata: ", p)
	s.body += size
	s.model += size + len(strconv.FormatInt(int64(size), 16)) + 4 // one HTTP/1.1 chunk per flush model
	s.packets++
	s.last, s.seq, s.held = n, p.Seq, 0
}

type cellReplayBytes struct {
	body, model, packets, packed int
}
type measuredCellCase struct {
	seat  [8]cellReplayBytes
	total cellReplayBytes
	cpu   time.Duration
}

func testProcessCPU(t *testing.T) time.Duration {
	var x syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &x); err != nil {
		t.Fatal(err)
	}
	return time.Duration(x.Utime.Nano() + x.Stime.Nano())
}
func timeCells(t *testing.T, r cellsReplay, pack bool) measuredCellCase {
	t.Helper()
	var streams [8]measuredCellStream
	for i := range streams {
		streams[i].start(r.start[i], pack)
	}
	start := testProcessCPU(t)
	for _, row := range r.steps {
		for i, n := range row {
			streams[i].frame(n)
		}
	}
	use := testProcessCPU(t) - start
	var m measuredCellCase
	m.cpu = use
	for i, s := range streams {
		m.seat[i] = cellReplayBytes{s.body, s.model, s.packets, s.maps}
		m.total.body += s.body
		m.total.model += s.model
		m.total.packets += s.packets
		m.total.packed += s.maps
	}
	return m
}

func saving(old, new int) float64 { return float64(old-new) / float64(old) * 100 }

func TestPackedCellsPairedReplay(t *testing.T) {
	if os.Getenv("CONTOUR_CELL_REPLAY") != "1" {
		t.Skip("set CONTOUR_CELL_REPLAY=1")
	}
	for _, seed := range []int64{417169, 71, 1123} {
		for _, arena := range []string{"delta", "ring"} {
			for _, active := range []bool{true, false} {
				r := makeCellsReplay(t, seed, arena, active)
				jsonCellControl(t, r)
				a, b := timeCells(t, r, false), timeCells(t, r, true)
				b2, a2 := timeCells(t, r, true), timeCells(t, r, false)
				if a.seat != a2.seat || b.seat != b2.seat || a.total.packets != b.total.packets {
					t.Fatal("replay not reproducible")
				}
				body, model := saving(a.total.body, b.total.body), saving(a.total.model, b.total.model)
				lo, hi := 100., -100.
				for i, v := range a.seat {
					g := saving(v.body, b.seat[i].body)
					lo = min(lo, g)
					hi = max(hi, g)
				}
				t.Logf("%s seed=%d scouts=%t deltaFrames=%d packedFrames=%d, gzipBody=%d→%d (%+.2f%%), HTTP-chunk-model=%d→%d (%+.2f%%), perSeat=%+.1f..%+.1f%%, processCPU(A,B) %s/%s and %s/%s",
					arena, seed, active, a.total.packets, b.total.packed, a.total.body, b.total.body, body, a.total.model, b.total.model, model, lo, hi, a.cpu, b.cpu, a2.cpu, b2.cpu)
				if active && model < 5 || !active && (model < -2 || lo < -2) {
					t.Fatal("paired replay missed agreed byte target")
				}
			}
		}
	}
}

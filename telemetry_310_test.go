package main

import (
	"bufio"
	"compress/gzip"
	"context"
	"contour/sim"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func telemetryExample(round uint64, w, h, dpr, run int, mode string) frameMetric {
	return frameMetric{Round: round, Quality: mode, Width: w, Height: h,
		DPRMilli: dpr, Run: run, Tick: 12, Frames: 25, MS: 500}
}

func TestMetricBatchRetainsHomogeneousWindows(t *testing.T) {
	r := &room{round: 2, phase: "game", store: &reportStore{}, stepCount: 80}
	p := &seat{player: sim.Player{ID: 1}}
	f := &feed{}
	r.seats[0] = p
	r.startReport()
	x := telemetryExample(2, 800, 600, 800, 1, "light")
	y := telemetryExample(2, 1000, 750, 1000, 2, "ultra")
	z := telemetryExample(2, 800, 600, 800, 3, "light")
	now := time.Now()
	r.measureBatch(p, f, []frameMetric{x, y, z}, now)
	want := func(count int) {
		t.Helper()
		if got := len(r.report.PCs[1].Windows); got != count {
			t.Fatalf("got %d windows, want %d", got, count)
		}
	}
	want(3)
	r.measureBatch(p, f, []frameMetric{z}, now.Add(time.Second))
	want(3)
	r.measureBatch(p, f, []frameMetric{z}, now.Add(3*time.Second))
	want(3)
	if got := r.report.PCs[1].Windows[2].Frames; got != 50 {
		t.Fatalf("continuous equal geometry should coalesce, frames=%d", got)
	}
	z.Run = 5 // a too-short Ultra visit kept no slice, but still broke Light.
	r.measureBatch(p, f, []frameMetric{z}, now.Add(6*time.Second))
	want(4)
	z.DPRMilli = 810 // equal backing, different scaling.
	r.measureBatch(p, f, []frameMetric{z}, now.Add(9*time.Second))
	want(5)
	z.Width++
	r.measureBatch(p, f, []frameMetric{z}, now.Add(12*time.Second))
	want(6)
	r.measureBatch(p, &feed{}, []frameMetric{z}, now.Add(15*time.Second))
	want(7)
	r.measureBatch(p, f, make([]frameMetric, maxMetricSegments+1), now.Add(18*time.Second))
	want(7)
	z.MS = 17000
	r.measureBatch(p, f, []frameMetric{z, z}, now.Add(21*time.Second))
	want(7)
	for _, x := range r.report.PCs[1].Windows {
		if x.Run != 0 {
			t.Fatal("temporary continuity ID saved")
		}
	}
}

func TestMetricReplacedCountsOnlyActualRemoval(t *testing.T) {
	f := &feed{snapshots: make(chan snapshot, 1)}
	a, b := &liveMetricTiming{}, &liveMetricTiming{}
	s := snapshot{metricTiming: a, metricQueued: time.Now()}
	putLatest(f, s)
	if a.replaced.Load() != 0 {
		t.Fatal("unexpected empty-feed replacement")
	}
	putLatest(f, s)
	if a.replaced.Load() != 1 || a.clockOnlyHeld.Load() != 0 {
		t.Fatal("bad replacement or coalescing accounting")
	}
	s.metricTiming = b
	putLatest(f, s)
	if a.replaced.Load() != 2 || b.replaced.Load() != 0 {
		t.Fatal("wrong round blamed")
	}
	got := <-f.snapshots
	if got.metricTiming != b {
		t.Fatal("not newest snapshot")
	}
	bits, err := json.Marshal(got)
	if err != nil || strings.Contains(string(bits), "metric") {
		t.Fatalf("diagnostic data in gameplay wire %s", bits)
	}
	putLatest(f, s)
	if b.replaced.Load() != 0 {
		t.Fatal("counted an available channel")
	}
}

func TestMetricBatchThroughLoopback(t *testing.T) {
	t.Setenv("SALTWARS_METRICS_URL", "off")
	n := newNetTest(t, false)
	store := newReportStore(t.TempDir(), reportEndpoint())
	if store == nil || store.endpoint != "off" {
		t.Fatal("offline spool fixture")
	}
	n.h.store = store
	stopped := false
	closeAll := func() {
		if !stopped {
			n.h.close()
			close(store.queue)
			store.done.Wait()
			stopped = true
		}
	}
	t.Cleanup(closeAll)
	a := n.enter("ЗакрытоеИмяОдин", "")
	b := n.enter("ЗакрытоеИмяДва", a.Snapshot.Code)
	n.cmd(a.Token, `{"op":"settings","map":"dams","mode":"teams","objective":"elimination"}`, 200)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	req := n.req("GET", "/api/events", a.Token, "").WithContext(ctx)
	req.Header.Set("Accept-Encoding", "gzip")
	req.Header.Set("X-Contour-Heartbeat", "1")
	req.Header.Set("X-Contour-Delta", "1")
	out, err := n.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Body.Close()
	lease := out.Header.Get("X-Contour-Lease")
	if len(lease) != 43 || out.Header.Get("X-Contour-Metric-Batch") != "1" || out.Header.Get("Content-Encoding") != "gzip" || out.Header.Get("X-Contour-Delta") != "1" {
		t.Fatal("bad negotiation", out.Header)
	}
	gz, e := gzip.NewReader(out.Body)
	if e != nil {
		t.Fatal(e)
	}
	defer gz.Close()
	reader := streamReader{t: t, reader: bufio.NewReader(gz)}
	reader.find(func(s snapshot) bool { return s.Phase == "lobby" })
	fb := n.readFeed(b.Token, false, true)
	defer fb.close()
	n.cmd(a.Token, `{"op":"start"}`, 200)
	g := reader.find(func(s snapshot) bool { return s.Phase == "game" })
	fb.find(func(s snapshot) bool { return s.Phase == "game" })
	if g.Game == nil || g.Game.W != 154 {
		t.Fatal("expected current expanded Dams match")
	}
	v := telemetryExample(g.Round, 800, 600, 800, 1, "light")
	v.Tick = 0
	ul, ret := v, v
	ul.Width, ul.Height, ul.DPRMilli, ul.Run, ul.Quality = 1000, 750, 1000, 2, "ultra"
	ret.Run = 3
	old := v
	old.Frames = 999
	send := func(tok, l string, batch []frameMetric, legacy *frameMetric) {
		t.Helper()
		payload, err := json.Marshal(map[string]any{"lease": l, "metrics": batch, "metric": legacy})
		if err != nil {
			t.Fatal(err)
		}
		n.check(n.req(http.MethodPost, "/api/pulse", tok, string(payload)), 204, nil)
	}
	send(a.Token, lease, []frameMetric{v, ul, ret}, &old)
	send(a.Token, lease, []frameMetric{old}, nil) // rate-limited once per pulse, not once per segment
	n.pulse(b.Token, fb.lease, 204)               // opt out reports no PC
	worker := ownUnit(g, g.You, "worker")
	n.cmd(a.Token, fmt.Sprintf(`{"op":"move","ids":[%d],"x":%g,"y":%g}`, worker.ID, worker.X+4, worker.Y), 200)
	at := time.Now()
	for i := 1; i <= 8; i++ {
		n.h.advance(at.Add(time.Duration(i) * 100 * time.Millisecond))
	}
	waitUntil(t, func() bool {
		n.h.mu.Lock()
		profile := n.h.rooms[a.Snapshot.Code].report.profile
		n.h.mu.Unlock()
		return profile != nil && profile.encodeWrite.read().Samples > 0 && profile.deltaBuild.read().Samples > 0
	})
	closeAll()
	names, err := filepath.Glob(filepath.Join(store.dir, "*.json.gz"))
	if err != nil || len(names) != 1 {
		t.Fatal("expected one report in local spool", names, err)
	}
	f, err := os.Open(names[0])
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zf, e := gzip.NewReader(f)
	if e != nil {
		t.Fatal(e)
	}
	defer zf.Close()
	raw, e := io.ReadAll(zf)
	if e != nil {
		t.Fatal(e)
	}
	var r matchReport
	if e = json.Unmarshal(raw, &r); e != nil {
		t.Fatal(e)
	}
	if r.ID+".json.gz" != filepath.Base(names[0]) || r.Finished || r.Timing == nil || r.Timing.Publish.Samples == 0 ||
		r.Timing.QueueWait.Samples == 0 || r.Timing.DeltaBuild.Samples == 0 || r.Timing.EncodeWrite.Samples == 0 {
		t.Fatal("bad report timing or identity", r)
	}
	pc := r.PCs[g.You]
	if len(r.PCs) != 1 || pc == nil || len(pc.Windows) != 3 {
		t.Fatal("not exactly three qualified ranges for the consenting seat")
	}
	for i, w := range pc.Windows {
		if w.Frames != 25 || w.Run != 0 || w.Quality != []string{"light", "ultra", "light"}[i] {
			t.Fatalf("bad aggregation: %+v", pc.Windows)
		}
	}
	for _, s := range []string{"ЗакрытоеИмя", a.Token, b.Token, lease, a.Snapshot.Code, `"Run"`} {
		if strings.Contains(string(raw), s) {
			t.Fatal("session/identity metadata in spool")
		}
	}
	t.Logf("expanded %dx%d; 3 profile slices; Publish %+v, Queue %+v, Delta %+v, EncodeWrite %+v", g.Game.W, g.Game.H, r.Timing.Publish, r.Timing.QueueWait, r.Timing.DeltaBuild, r.Timing.EncodeWrite)
}

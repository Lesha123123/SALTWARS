package main

import (
	"bytes"
	"compress/gzip"
	"contour/sim"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func unzipReport(t *testing.T, data []byte) []byte {
	t.Helper()
	z, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	raw, err := io.ReadAll(z)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestMetricLocalObservedHistoryBoundedAndLegacyUpload(t *testing.T) {
	store := &reportStore{dir: t.TempDir(), queue: make(chan *matchReport, 1)}
	r := &room{round: 1, phase: "game", store: store}
	p := &seat{player: sim.Player{ID: 1, Name: "private-seat-name", Team: 1, Faction: "forge"}}
	r.seats[0] = p
	r.startReport()
	f := &feed{}
	now := time.Now()
	x := frameMetric{Round: 1, Quality: "light", Width: 1280, Height: 720, Frames: 60, MS: 1000, Run: 19}
	measure := func(tick int) {
		r.stepCount = tick
		x.Tick = tick
		r.measureBatch(p, f, []frameMetric{x}, now)
		now = now.Add(3 * time.Second)
	}
	measure(20)
	measure(35) // same bucket, one merged window spanning observed 20...35
	pc := r.report.PCs[1]
	if pc.LocalObservation == nil || len(pc.Windows) != 1 || pc.LocalObservation.Windows[0] != (observedMetricWindow{ObservedFromTick: 20, ObservedThroughTick: 35}) {
		t.Fatalf("observed endpoint range not retained: %+v", pc.LocalObservation)
	}
	for i := 1; i <= maxMetricWindows+1; i++ {
		if i == maxMetricWindows+1 {
			f = &feed{} // a new stream, not a persistent client ID
			x.Run = 20
		}
		measure(i*150 + 11)
	}
	o := pc.LocalObservation
	if len(pc.Windows) != maxMetricWindows || len(o.Windows) != maxMetricWindows || o.DroppedWindows != 2 ||
		o.EarliestObservedTick != 20 || o.LatestObservedTick != r.stepCount ||
		o.Windows[0].ObservedFromTick != 2*150+11 || o.Windows[0].ObservedThroughTick != 2*150+11 ||
		!o.Windows[len(o.Windows)-1].ContinuityBreak {
		t.Fatalf("incorrect bounded coverage: %d windows, %d ranges, first=%+v last=%+v dropped=%d",
			len(pc.Windows), len(o.Windows), o.Windows[0], o.Windows[len(o.Windows)-1], o.DroppedWindows)
	}
	r.finishReport(false)
	m := <-store.queue
	if err := store.save(m); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(store.dir, m.ID+".json.gz")
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	local := unzipReport(t, saved)
	if !strings.Contains(string(local), `"LocalObservation"`) || !strings.Contains(string(local), `"DroppedWindows":2`) ||
		strings.Contains(string(local), "private-seat-name") || strings.Contains(string(local), `"Run"`) {
		t.Fatal("missing coverage or private identity leakage")
	}
	// The comparison material is the exact historical JSON schema, not
	// a permissive decoder which silently discards extra upload keys.
	previous := *m
	oldPC := *m.PCs[1]
	oldPC.LocalObservation = nil
	previous.PCs = map[int]*pcReport{1: &oldPC}
	oldJSON, err := json.Marshal(&previous)
	if err != nil {
		t.Fatal(err)
	}
	var expected any
	if err = json.Unmarshal(oldJSON, &expected); err != nil {
		t.Fatal(err)
	}
	var legacyFile bytes.Buffer
	z := gzip.NewWriter(&legacyFile)
	if _, err = z.Write(oldJSON); err != nil {
		t.Fatal(err)
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	legacyPath := filepath.Join(store.dir, "old.json.gz")
	if err = os.WriteFile(legacyPath, legacyFile.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	fx, err := os.Open(legacyPath)
	if err != nil {
		t.Fatal(err)
	}
	body, err := legacyUploadBody(fx)
	if err != nil {
		fx.Close()
		t.Fatal(err)
	}
	bits, err := io.ReadAll(body)
	fx.Close()
	if err != nil || !bytes.Equal(bits, legacyFile.Bytes()) {
		t.Fatal("old report gzip was altered", err)
	}
	calls := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		calls++
		data, err := io.ReadAll(req.Body)
		if err != nil {
			t.Error(err)
			return
		}
		z, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			t.Error(err)
			return
		}
		var got any
		err = json.NewDecoder(z).Decode(&got)
		z.Close()
		if err != nil || !reflect.DeepEqual(expected, got) {
			t.Error("uploaded JSON keys or values expanded/changed", err)
		}
		if req.Header.Get("Content-Type") != "application/gzip" || req.Header.Get("apikey") != "" {
			t.Error("changed existing upload headers")
		}
		fmt.Fprintf(w, "{\"id\":%q}", m.ID)
	}))
	defer server.Close()
	store.endpoint, store.transport = server.URL, server.Client().Transport
	if err := store.send(path); err != nil || calls != 1 {
		t.Fatal("legacy upload was not confirmed exactly once", err, calls)
	}
	still, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(saved, still) {
		t.Fatal("projection changed local spool contents", err)
	}
}

func TestMetricLocalUploadRejectsUnexpectedField(t *testing.T) {
	store := &reportStore{dir: t.TempDir(), endpoint: "https://unused.invalid"}
	path := filepath.Join(store.dir, "report.json.gz")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	z := gzip.NewWriter(f)
	_, err = z.Write([]byte(`{"ID":"report","PCs":{"1":{"Slot":1,"Team":1,"Faction":"forge","Windows":[{"Tick":15,"PrivateMachineName":"must-not-upload"}],"LocalObservation":{"Windows":[]}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
	store.transport = inspectReport(func(req *http.Request) (*http.Response, error) {
		t.Error("unexpected request from non-legacy schema")
		return nil, fmt.Errorf("unexpected request")
	})
	if err = store.send(path); err == nil {
		t.Fatal("non-legacy upload fields did not fail closed")
	}
	if _, err = os.Stat(path); err != nil {
		t.Fatal("failed upload should retain the local file", err)
	}
}

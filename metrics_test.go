package main

import (
	"compress/gzip"
	"contour/sim"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestMetricRound(t *testing.T) {
	s := &reportStore{queue: make(chan *matchReport, 2), dir: t.TempDir()}
	r := &room{round: 2, phase: "game", store: s, stepCount: 80}
	a := &seat{player: sim.Player{ID: 1, Name: "SecretName"}}
	b := &seat{player: sim.Player{ID: 2}}
	r.seats[0] = a
	r.seats[1] = b
	r.startReport()
	x := frameMetric{Round: 2, Quality: "light", Tick: 30, Frames: 120, MS: 3000, Width: 1280, Height: 720, Objects: 100}
	now := time.Now()
	r.measure(a, x, now)
	r.measure(a, x, now)
	x.Frames = 60
	r.measure(b, x, now)
	x.Round = 1
	r.measure(b, x, now.Add(time.Second*3))
	x.Round = 2
	x.Quality = "arbitrary"
	r.measure(b, x, now.Add(time.Second*6))
	r.finishReport(false)
	r.finishReport(false)
	if len(s.queue) != 1 {
		t.Fatal("wrong number of reports")
	}
	m := <-s.queue
	if len(m.PCs) != 2 || m.PCs[1].Windows[0].Frames != 120 || m.PCs[2].Windows[0].Frames != 60 || len(m.PCs[2].Windows) != 1 {
		t.Fatal(m)
	}
	if err := s.save(m); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(s.dir, m.ID+".json.gz")
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		z, e := gzip.NewReader(q.Body)
		if e != nil {
			t.Error(e)
			return
		}
		defer z.Close()
		var got matchReport
		if json.NewDecoder(z).Decode(&got) != nil || len(got.PCs) != 2 {
			t.Error("wrong body")
			return
		}
		if q.URL.Path == "/fail" {
			w.WriteHeader(503)
			return
		}
		fmt.Fprintf(w, "{\"id\":%q}", got.ID)
	}))
	defer srv.Close()
	s.transport = srv.Client().Transport
	s.endpoint = srv.URL + "/fail"
	if s.send(file) == nil {
		t.Fatal("server error accepted")
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatal(err)
	}
	s.endpoint = srv.URL
	if err := s.send(file); err != nil {
		t.Fatal(err)
	}
}

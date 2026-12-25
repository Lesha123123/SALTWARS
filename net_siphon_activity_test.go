package main

import (
	"bytes"
	"compress/gzip"
	"contour/sim"
	"encoding/json"
	"testing"
)

func TestSiphonActivityPersonalReplayAndDelta(t *testing.T) {
	g := sim.New(sim.Config{Seed: 17, Expanded: true, Map: "dams", Mode: "teams", Objective: "elimination", Players: []sim.Player{{ID: 1, Team: 1, Faction: "prism"}, {ID: 2, Team: 1, Faction: "prism"}, {ID: 3, Team: 2, Faction: "forge"}, {ID: 4, Team: 2, Faction: "drift"}}})
	find := func(v sim.State, id int) sim.Entity {
		for _, e := range v.Entities {
			if e.ID == id {
				return e
			}
		}
		return sim.Entity{}
	}
	id := 0
	for _, e := range g.View(1).Entities {
		if e.Kind == "siphon" && e.Owner == 1 {
			id = e.ID
		}
	}
	if id <= 0 {
		t.Fatal("no starter siphon")
	}
	old := g.View(1)
	if e := find(old, id); e.Extracting || e.Delivered != 0 {
		t.Fatal("false initial activity", e)
	}
	// Record real authoritative personal views for one resource batch.
	// Only the final end marker below is synthetic, to seal a short codec
	// witness; this is not a full-match gameplay test.
	store := &replayStore{limits: standardReplayLimits}
	writer := replayWorker{s: store, active: make(map[*replayTrack]*replayAssembly)}
	track := &replayTrack{store: store, round: 1, you: 1}
	writer.write(replayJob{track: track, state: &old})
	var active, credited bool
	var before, after sim.State
	for tick := 1; tick <= 36; tick++ {
		g.Step()
		own := g.View(1)
		e := find(own, id)
		if a := find(g.View(2), id); a.ID != id || a.Extracting || a.Delivered != 0 {
			t.Fatal("ally leaked owner activity", a)
		}
		if a := find(g.View(3), id); a.ID != 0 {
			t.Fatal("hidden enemy siphon visible")
		}
		if e.Extracting {
			active = true
		}
		if e.Delivered > 0 && e.Delivered == tick && !credited {
			credited = true
			after = own
			if after.Ore-before.Ore != 18 {
				t.Fatal("delivery tick not exact credit", before.Ore, after.Ore)
			}
		}
		if tick%replaySampleTicks == 0 {
			v := own
			writer.write(replayJob{track: track, state: &v})
		}
		if !credited {
			before = own
		}
	}
	if !active || !credited {
		t.Fatal("missing actual working/credit states")
	}
	// Existing delta fields reconstruct the first delivery tick from the
	// preceding personal frame, without a new wire schema.
	toSnap := func(s *sim.State) snapshot { return snapshot{Round: 1, You: 1, Phase: "game", Game: s} }
	codec := deltaScratch{}
	d, ok := codec.build(toSnap(&before), toSnap(&after), 1)
	if !ok {
		t.Fatal("delta unavailable")
	}
	raw, _ := json.Marshal(d)
	var wd wireDelta
	if err := json.Unmarshal(raw, &wd); err != nil {
		t.Fatal(err)
	}
	got, err := wd.apply(toSnap(&before), 1)
	if err != nil {
		t.Fatal(err)
	}
	if r := find(*got.Game, id); r.Delivered != find(after, id).Delivered || r.Extracting != find(after, id).Extracting {
		t.Fatal("delta lost private work/credit fields")
	}
	last := g.View(1)
	last.Over = true
	writer.write(replayJob{track: track, state: &last, final: true})
	archive := track.sealed.Load()
	if archive == nil || archive.manifest.Version != 1 {
		t.Fatal("personal v1 replay", track.cause.Load())
	}
	sawWork, sawBatch := false, false
	for _, part := range archive.packed {
		r, err := gzip.NewReader(bytes.NewReader(part))
		if err != nil {
			t.Fatal(err)
		}
		var rows []replayWireItem
		if err = json.NewDecoder(r).Decode(&rows); err != nil {
			t.Fatal(err)
		}
		r.Close()
		var frame snapshot
		for i, row := range rows {
			if row.Full != nil {
				frame = *row.Full
			} else {
				frame, err = row.Delta.apply(frame, uint64(i))
				if err != nil {
					t.Fatal(err)
				}
			}
			if e := find(*frame.Game, id); e.Extracting {
				sawWork = true
			}
			if find(*frame.Game, id).Delivered > 0 {
				sawBatch = true
			}
		}
	}
	if !sawWork || !sawBatch {
		t.Fatal("compressed personal replay lost actual work/credit")
	}
}

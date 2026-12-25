package main

import (
	"bytes"
	"compress/gzip"
	"contour/sim"
	"encoding/json"
	"reflect"
	"testing"
)

func TestVerifiedSupportEventDeltaAndReplay(t *testing.T) {
	// Exact wire-level witness: seat projection contains one permitted link
	// at t2, then the source and its event must be evicted at t4. Old frames
	// with only ordinary reports decode through the unchanged v1 reader.
	state := func(tick int) *sim.State {
		return &sim.State{Tick: tick, W: 3, H: 3, Terrain: ".........", Fog: "222222222", Entities: []sim.Entity{{ID: 1, Kind: "node", Owner: 2, X: 1, Y: 1, Build: 1, HP: 100}, {ID: 2, Kind: "worker", Owner: 2, X: 2, Y: 1, Build: 1, HP: 100}}, Events: []sim.Event{}, Scores: []sim.Score{}}
	}
	a, b, c := state(0), state(2), state(4)
	active := sim.Event{ID: 5, Tick: 2, Kind: "support-repair", From: 1, Target: 2, X: 2, Y: 1}
	b.Events = []sim.Event{active}
	c.Fog = "222212222"
	c.Entities = c.Entities[1:]
	toSnap := func(s *sim.State) snapshot { return snapshot{Round: 1, You: 1, Phase: "game", Game: s} }
	codec := deltaScratch{}
	d, ok := codec.build(toSnap(a), toSnap(b), 1)
	if !ok || len(d.Events) != 1 || d.Events[0] != active {
		t.Fatal("support event not transmitted")
	}
	d, ok = codec.build(toSnap(b), toSnap(c), 2)
	if !ok || len(d.RemoveEvents) != 1 || d.RemoveEvents[0] != active.ID || len(d.Events) > 0 {
		t.Fatal("revocation not transmitted")
	}
	raw, _ := json.Marshal(d)
	var wd wireDelta
	if err := json.Unmarshal(raw, &wd); err != nil {
		t.Fatal(err)
	}
	got, err := wd.apply(toSnap(b), 2)
	if err != nil || !reflect.DeepEqual(got, toSnap(c)) {
		t.Fatal("delta reconstruct", err)
	}

	s := &replayStore{limits: standardReplayLimits}
	w := replayWorker{s: s, active: make(map[*replayTrack]*replayAssembly)}
	track := &replayTrack{store: s, round: 1, you: 1}
	w.write(replayJob{track: track, state: a})
	w.write(replayJob{track: track, state: b})
	w.write(replayJob{track: track, state: c})
	last := state(6)
	last.Events = nil
	last.Over = true
	w.write(replayJob{track: track, state: last, final: true})
	archive := track.sealed.Load()
	if archive == nil || archive.manifest.Version != 1 || archive.manifest.Frames != 4 || len(archive.packed) != 1 {
		t.Fatal("v1 archive failed", track.cause.Load())
	}
	reader, err := gzip.NewReader(bytes.NewReader(archive.packed[0]))
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	var items []replayWireItem
	if err = json.NewDecoder(reader).Decode(&items); err != nil || len(items) != 4 {
		t.Fatal("decode", err)
	}
	f := *items[0].Full
	if len(f.Game.Events) != 0 {
		t.Fatal("unexpected old event")
	}
	f, err = items[1].Delta.apply(f, 1)
	if err != nil || len(f.Game.Events) != 1 || f.Game.Events[0] != active {
		t.Fatal("replay support event")
	}
	f, err = items[2].Delta.apply(f, 2)
	if err != nil || len(f.Game.Events) != 0 || len(f.Game.Entities) != 1 {
		t.Fatal("replay visible source removal")
	}
}

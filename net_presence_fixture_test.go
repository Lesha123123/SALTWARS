package main

import (
	"bytes"
	"encoding/json"
	"testing"
)

// The first live feed of a distinct human changes the LAN pause electorate.
// Connect and check each seat before connecting the next: there must be exactly
// one same-tick notification, not an unexplained additional gameplay frame.
// This helper is used only while the controlled simulation is not advancing,
// there is no vote, and no game command has been submitted between snapshots.
func requirePresenceNotification(t *testing.T, n netTest, token string, f streamReader, frame *receivedFrame, joined, electorate int, fullOnly bool) {
	t.Helper()
	before := frame.snap
	if before.Game == nil || before.Pause == nil || !before.Pause.Eligible || before.Pause.Paused || before.Pause.Votes != 0 || before.Pause.Voted {
		t.Fatal("presence fixture requires an eligible player in a running unvoted match")
	}
	want := before
	wantPause := *before.Pause
	wantPause.Rev++
	wantPause.Required = pauseRequired(electorate)
	want.Pause = &wantPause
	want.Players = append([]publicSeat(nil), before.Players...)
	for i := range want.Players {
		if want.Players[i].ID == joined {
			want.Players[i].Connected = true
		}
	}
	got := f.readDelta(frame)
	if got.full != fullOnly || got.held != 0 || got.motions != 0 || got.snap.Game == nil || got.snap.Game.Tick != before.Game.Tick {
		t.Fatal("expected only a same-tick presence notification", got.full, got.held, got.motions)
	}
	snapshotJSON := func(s snapshot) []byte {
		data, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	if !bytes.Equal(snapshotJSON(got.snap), snapshotJSON(want)) {
		t.Fatalf("presence changed something beyond the connected seat / pause revision or threshold (joined %d, got %+v instead of %+v)", joined, got.snap.Pause, want.Pause)
	}
	if !bytes.Equal(snapshotJSON(got.snap), snapshotJSON(n.get(token))) {
		t.Fatal("same-tick presence notification diverged from independently fetched private state", joined)
	}
	t.Logf("verified presence-only frame: player %d joined, tick %d unchanged, revision %d→%d, required %d→%d", joined, before.Game.Tick, before.Pause.Rev, got.snap.Pause.Rev, before.Pause.Required, got.snap.Pause.Required)
}

package main

import (
	"bytes"
	"io"
	"net/http"
	"testing"

	"contour/sim"
)

// Actual authoritative public map sizes are the discriminator used by both
// the existing HUD and the new render-only Standard evolution selector.
// This test creates only initial states, never runs a simulated match.
func TestStandardEvolutionVisualMapWidths(t *testing.T) {
	makePlayers := func(n int) []sim.Player {
		players := make([]sim.Player, n)
		for i := range players {
			players[i] = sim.Player{ID: i + 1, Team: i + 1, Faction: []string{"bastion", "forge", "drift", "prism"}[i%4], Name: "Visual fixture"}
		}
		return players
	}
	for _, tc := range []struct {
		m        string
		n, w     int
		expanded bool
	}{
		{"ring", 2, 154, true}, {"reservoir", 2, 154, true}, {"quarry", 2, 154, true}, {"dams", 2, 154, true}, {"delta", 2, 178, true},
		{"ring", 2, 65, false}, {"ring", 4, 77, false}, {"ring", 8, 89, false}, {"delta", 8, 89, false},
		{"reservoir", 4, 77, false}, {"quarry", 4, 77, false}, {"dams", 4, 77, false},
	} {
		players := makePlayers(tc.n)
		mode := "ffa"
		if !tc.expanded && (tc.m == "quarry" || tc.m == "dams") {
			mode = "teams" // both historical maps were explicitly 1×1/2×2 teams only
			for i := range players {
				players[i].Team = 1 + 2*i/tc.n
			}
		}
		game := sim.New(sim.Config{Expanded: tc.expanded, Map: tc.m, Mode: mode, Objective: "elimination", Minutes: 20, Seed: 42, Players: players})
		if game == nil {
			t.Fatalf("admission: %+v", tc)
		}
		view := game.View(1)
		if view.W != tc.w || view.H != tc.w || (view.W > 89) != tc.expanded {
			t.Fatalf("actual view size/rule: %+v, %dx%d", tc, view.W, view.H)
		}
		t.Logf("map=%s players=%d expanded=%t actual public width=%d", tc.m, tc.n, tc.expanded, view.W)
	}
}

func TestStandardEvolutionVisualHTTPAsset(t *testing.T) {
	const path = "/assets/visual/standard-evolutions.webp"
	want, err := embedded.ReadFile("web" + path)
	if err != nil {
		t.Fatal(err)
	}
	n := newNetTest(t, false)
	q := n.req("GET", path, "", "")
	resp, err := n.client.Do(q)
	if err != nil {
		t.Fatal(err)
	}
	actual, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	tag := resp.Header.Get("ETag")
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "image/webp" || !bytes.Equal(actual, want) || tag == "" {
		t.Fatalf("invalid sprite representation: %d / %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	q = n.req("GET", path, "", "")
	q.Header.Set("If-None-Match", tag)
	cached, err := n.client.Do(q)
	if err != nil {
		t.Fatal(err)
	}
	cached.Body.Close()
	if cached.StatusCode != http.StatusNotModified {
		t.Fatal("cache not revalidated", cached.StatusCode)
	}
}

package main

import (
	"bytes"
	"contour/sim"
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"
)

// The optional CLI path enables exact comparison against the real executable
// export. It does not change the read-only public endpoint or runtime.
func TestIrisWorkerTkachHTTPAndRules(t *testing.T) {
	n := newNetTest(t, false)
	var rules sim.Rules
	n.check(n.req("GET", "/api/rules", "", ""), 200, &rules)
	res, err := n.client.Do(n.req("GET", encyclopediaPath, "", ""))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != 200 {
		t.Fatal("catalog HTTP", res.StatusCode, err)
	}
	if path := os.Getenv("KALD_IRIS_NAME_CLI"); path != "" {
		cli, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(append(append([]byte(nil), body...), '\n'), cli) {
			t.Fatal("actual CLI and HTTP bytes differ", err)
		}
	}
	if path := os.Getenv("KALD_IRIS_NAME_HTTP"); path != "" {
		if err := os.WriteFile(path, body, 0600); err != nil {
			t.Fatal(err)
		}
	}
	var doc sim.EncyclopediaDocument
	if err := json.Unmarshal(body, &doc); err != nil || len(doc.Entries) != 78 {
		t.Fatal("catalog schema/size", err)
	}
	worker := rules.Rosters["prism"]["worker"]
	for _, e := range doc.Entries {
		if e.ID == "prism:worker" {
			if e.Name != "Ткач" || e.Name != worker.Name || e.Desc != worker.Desc || e.Stats["cost"] != float64(50) || worker.Cost != 50 || strings.Contains(string(body), "Собирател") {
				t.Fatalf("HTTP current Rules and guide differ: %+v", e)
			}
			t.Log("HTTP Rules and guide same canonical prism:worker ID/name/desc/cost50; actual CLI/HTTP match when supplied")
			return
		}
	}
	t.Fatal("canonical worker missing")
}

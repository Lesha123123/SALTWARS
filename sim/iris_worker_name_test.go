package sim

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestIrisWorkerStandardNameOnly(t *testing.T) {
	g := irisMatch(t)
	p := g.byPlayer[1]
	u := firstActor(g, 1, "worker")
	h := g.alive(p.hq)
	standard := StandardRules()
	want := standard.Rosters["prism"]["worker"]
	// Public Rules annotate the actual standard sight separately from Spec.
	want.StandardSight = u.spec.StandardSight
	if u.Kind != "worker" || u.spec.Name != "Ткач" || !reflect.DeepEqual(u.spec, want) || want.Cost != 50 || want.Seconds != 10 {
		t.Fatal("runtime worker name, price, or Rules differ", u.Kind, u.spec, want)
	}
	if Catalog().Rosters["prism"]["worker"].Name != "Собиратель" {
		t.Fatal("Classic historical name was replaced")
	}
	if !strings.Contains(want.Desc, "постройка достраивается сама") || !strings.Contains(want.Desc, "Не добывает и не переносит соль") || !strings.Contains(standard.Sites["prism"]["hq"].Desc, "Ткачей") {
		t.Fatal("worker or producer description no longer describes actual role")
	}
	v := g.alive(irisStructures(g, 1, siphonKind)[0].siphonOre)
	before := p.ore
	for _, c := range []Command{
		{Op: "deliver", IDs: []int{u.ID}, Target: h.ID},
		{Op: "mine", IDs: []int{u.ID}, Target: v.ID},
		{Op: "mine", IDs: []int{u.ID}, Target: v.ID, Append: true},
		{Op: "rally", IDs: []int{h.ID}, Target: v.ID, X: v.X, Y: v.Y},
	} {
		err := g.Command(1, c)
		if err == nil || p.ore != before || strings.Contains(err.Error(), "Собирател") {
			t.Fatal("Iris cannot collect or deliver; stale refusal or debit", c, err)
		}
		if (c.Op == "deliver" || c.Op == "rally") && !strings.Contains(err.Error(), "Ткачи") {
			t.Fatal("rename missing in refusal", err)
		}
	}
	doc := Encyclopedia("test")
	entries := map[string]*EncyclopediaEntry{}
	for _, e := range doc.Entries {
		entries[e.ID] = e
	}
	worker := entries["prism:worker"]
	if worker == nil || worker.Key != "worker" || worker.Name != want.Name || worker.Desc != want.Desc || worker.Role != "Строительство" || worker.Stats["cost"] != want.Cost || !reflect.DeepEqual(worker.Producers, []string{"prism:hq"}) {
		t.Fatalf("live guide ID, label, cost or producer changed unexpectedly: %+v", worker)
	}
	body, err := json.Marshal(doc)
	if err != nil || strings.Contains(string(body), "Собирател") {
		t.Fatal("current canonical guide contains obsolete name", err)
	}
	t.Log("Standard live actor, Rules and canonical guide use Ткач; old Classic name unchanged; rejected mine/deliver/rally stay rejected")
}

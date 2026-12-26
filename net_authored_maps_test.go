package main

import (
	"contour/sim"
	"fmt"
	"reflect"
	"testing"
)

func TestAuthoredMapNativeRoom(t *testing.T) {
	n := newNetTest(t, false)
	var rules sim.Rules
	n.check(n.req("GET", "/api/rules", "", ""), 200, &rules)
	var guide sim.EncyclopediaDocument
	n.check(n.req("GET", "/api/encyclopedia", "", ""), 200, &guide)
	active := map[string]bool{}
	for _, m := range rules.Maps {
		if !m.Archived {
			active[m.ID] = true
		}
	}
	wantActive := map[string]bool{"reservoir": true, "dams": true, "gorges": true, "aqueduct": true, "pinnacle-grove": true}
	if !reflect.DeepEqual(active, wantActive) {
		t.Fatal("active pool", active)
	}
	for _, m := range guide.Maps {
		if m.Archived == active[m.ID] {
			t.Fatal("guide active flag", m.ID)
		}
	}
	for _, mapID := range []string{"aqueduct", "pinnacle-grove", "gorges"} {
		for _, mode := range []string{"ffa", "teams"} {
			t.Run(mapID+"/"+mode, func(t *testing.T) {
				n := newNetTest(t, false)
				host := n.enter("Ведущий", "")
				seats := []sessionReply{host}
				for i := 1; i < 4; i++ {
					seats = append(seats, n.enter(fmt.Sprintf("Игрок%d", i), host.Snapshot.Code))
				}
				n.cmd(host.Token, fmt.Sprintf(`{"op":"settings","map":"%s","mode":"%s","objective":"control","minutes":15}`, mapID, mode), 200)
				n.cmd(host.Token, `{"op":"start"}`, 200)
				base := n.get(host.Token)
				if base.Game == nil || base.Config.Map != mapID || base.Game.Goal == 0 {
					t.Fatal("new map did not start", base.Config)
				}
				unique := map[[2]float64]bool{}
				for _, seat := range seats {
					view := n.get(seat.Token)
					if view.Game == nil || !reflect.DeepEqual(view.Game.Deposits, base.Game.Deposits) || !reflect.DeepEqual(view.Game.BaseSites, base.Game.BaseSites) || len(view.Game.Stations) != len(base.Game.Stations) || !newMapPrivateView(view) {
						t.Fatal("public marker or personalized fog")
					}
					h := ownUnit(view, view.You, "hq")
					p := [2]float64{h.X, h.Y}
					if unique[p] {
						t.Fatal("duplicate home", p)
					}
					unique[p] = true
				}
				t.Logf("%s/%s %dx%d, %d base sites, %d salt veins, %d control stations", mapID, mode, base.Game.W, base.Game.H, len(base.Game.BaseSites), len(base.Game.Deposits), len(base.Game.Stations))
			})
		}
	}
}

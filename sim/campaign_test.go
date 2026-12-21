package sim

import (
	"encoding/csv"
	"fmt"
	"os"
	"strconv"
	"sync"
	"testing"
)

type matchCase struct {
	mapID, mode            string
	count, rotation, block int
	seed                   int64
	dual                   [2]int
	design, objective      string
}
type playerMetric struct {
	Claim, Yard, Gone, MaxArmy, Score60, Score180, Score300, Mined60, Mined180, Mined300 int
}
type phase20 struct{ scout, guard, tech, firstSpecial, workers60, workers180, workers300, special int }

type matchResult struct {
	rows     [][]string
	ticks    int
	complete bool
}

var phase20Columns = []string{"objective", "complete", "world_size", "first_scout_tick", "first_guard_tick", "tech_tick", "first_special_tick", "workers_60", "workers_180", "workers_300", "special_alive_final", "station_axis"}

var roles21Kinds = [...]string{"bulwark", "guide", "pulse", "repairer", "interceptor", "observer"}
var roles21Columns = []string{"bulwark_bought", "guide_bought", "pulse_bought", "repairer_bought", "interceptor_bought", "observer_bought"}

var campaignColumns = []string{"seed", "map", "mode", "size", "block", "rotation", "seat", "id", "team", "faction", "strategy", "winner", "win", "out", "sec", "end", "score", "kills", "made", "mined", "ore", "first_claim_sec", "first_yard_sec", "out_sec", "max_army", "score_60", "score_180", "score_300", "mined_60", "mined_180", "leader_180", "comeback_180", "max_entities", "mined_300", "leader_300", "comeback_300", "design", "reserve_ore", "reserve_sec", "spent", "refunded"}

func botCase(c matchCase) matchResult {
	factions := []string{"forge", "drift", "prism"}
	strategies := botProfiles
	players := make([]Player, c.count)
	idxStrategies := make([]int, c.count)
	for i := range players {
		team := i + 1
		if c.mode == "teams" {
			team = 1 + i/(c.count/2)
		}
		// Over 12 blocks each slot plays all 3 x 4 profiles at each
		// physical start. Change neighbours across rotations and slots.
		j := i
		if c.rotation >= 4 {
			j = (c.count - i) % c.count
		}
		f := (j + c.rotation + c.count + c.block%3) % len(factions)
		st := (j + c.rotation/2 + c.count/2 + c.block/3) % len(strategies)
		switch c.design {
		case "uniform":
			// Geometry control: all participants in one match use the same
			// faction and orders policy. Vary that profile across 12 blocks.
			f = c.block % len(factions)
			st = c.block / len(factions)
		case "paired_strategy", "paired_faction":
			profile := c.dual[(i+c.block%2)%2]
			f = profile / 4
			st = profile % 4
		case "legacy":
			// Keep the original exploratory block layout reproducible.
			j = i
			if c.block%4 == 1 {
				j = (i + c.count/2) % c.count
			}
			fs, ss := 0, 0
			if c.block%4 == 2 {
				fs = 1
			}
			if c.block%4 == 3 {
				ss = 1
			}
			f = (j + c.rotation + fs + c.count) % len(factions)
			st = (j + c.rotation/2 + ss + c.count/2) % len(strategies)
		}
		players[i] = Player{ID: i + 1, Team: team, Name: strconv.Itoa(i + 1), Faction: factions[f], Bot: true}
		idxStrategies[i] = st
	}
	g := New(Config{Map: c.mapID, Mode: c.mode, Objective: c.objective, Minutes: 15, Players: players, Seed: c.seed})
	for i, p := range g.players {
		p.bot.strategy = strategies[idxStrategies[i]]
		if c.design == "mirror" {
			// Reverse the scout sweep around potential starts. No additional
			// information or changes to the chosen profiles and economy.
			p.bot.routeSide = -p.bot.routeSide
		}
	}
	var obs [9]playerMetric
	var phases [9]phase20
	var rolePurchases [9][6]int
	var seenQueueID [9]int
	var macro macroObserver
	maxEntities, leader180, leader300 := len(g.actors), 0, 0
	for !g.over && g.tick < 900*Hz {
		g.Step()
		macro.onTick(g)
		for _, p := range g.players {
			d := &phases[p.ID]
			if p.research.complete && d.tech == 0 {
				d.tech = g.tick
			}
			if seenQueueID[p.ID] != p.nextProductionID {
				for _, b := range g.solids {
					if b.Owner != p.ID {
						continue
					}
					for _, o := range b.queue {
						if o.id <= seenQueueID[p.ID] {
							continue
						}
						for i, k := range roles21Kinds {
							if o.kind == k {
								rolePurchases[p.ID][i]++
							}
						}
					}
				}
				seenQueueID[p.ID] = p.nextProductionID
			}
		}
		for _, e := range g.actors {
			if e.Owner < 1 || e.HP <= 0 {
				continue
			}
			d := &phases[e.Owner]
			switch e.Kind {
			case "scout":
				if d.scout == 0 {
					d.scout = g.tick
				}
			case "guard":
				if d.guard == 0 {
					d.guard = g.tick
				}
			case "interceptor", "observer", "repairer":
				if d.firstSpecial == 0 {
					d.firstSpecial = g.tick
				}
			}
		}
		maxEntities = max(maxEntities, len(g.actors))
		// Once-per-second observations do not participate in the game engine.
		if g.tick%Hz != 0 && !g.over {
			continue
		}
		second := g.tick / Hz
		var army, workers, special [9]int
		for _, e := range g.actors {
			if e.Owner < 1 || e.HP <= 0 {
				continue
			}
			o := &obs[e.Owner]
			switch e.Kind {
			case "relay":
				if o.Claim == 0 {
					o.Claim = second
				}
			case "yard":
				if e.Build >= 1 && o.Yard == 0 {
					o.Yard = second
				}
			case "scout", "guard", "heavy":
				army[e.Owner]++
			case "interceptor":
				army[e.Owner]++
				special[e.Owner]++
			case "observer", "repairer":
				special[e.Owner]++
			case "worker":
				workers[e.Owner]++
			}
		}
		for _, p := range g.players {
			o := &obs[p.ID]
			o.MaxArmy = max(o.MaxArmy, army[p.ID])
			if p.out && o.Gone == 0 {
				o.Gone = second
			}
			d := &phases[p.ID]
			d.special = special[p.ID]
			switch g.tick {
			case 60 * Hz:
				d.workers60 = workers[p.ID]
				o.Score60 = p.score
				o.Mined60 = p.mined
			case 180 * Hz:
				d.workers180 = workers[p.ID]
				o.Score180 = p.score
				o.Mined180 = p.mined
			case 300 * Hz:
				d.workers300 = workers[p.ID]
				o.Score300 = p.score
				o.Mined300 = p.mined
			}
		}
		if g.tick == 180*Hz || g.tick == 300*Hz {
			leader := 0
			var points [9]int
			var living [9]bool
			for _, p := range g.players {
				points[p.Team] += p.score
				living[p.Team] = living[p.Team] || !p.out
			}
			top := 0
			for id, s := range points {
				if !living[id] {
					continue
				}
				if s > top {
					leader = id
					top = s
				} else if s == top {
					leader = 0
				}
			}
			if second == 180 {
				leader180 = leader
			} else {
				leader300 = leader
			}
		}
	}
	reason := "timeout"
	if !g.over {
		reason = "censored"
	}
	switch g.reason {
	case "Последний действующий штаб":
		reason = "hq"
	case "Победа по очкам ретрансляторов":
		reason = "points"
	case "Ничья: все штабы потеряны":
		reason = "mutual"
	}
	res := matchResult{ticks: g.tick, complete: g.over}
	comeback := 0
	if g.winner > 0 && leader180 > 0 && g.winner != leader180 {
		comeback = 1
	}
	comeback300 := 0
	if g.winner > 0 && leader300 > 0 && g.winner != leader300 {
		comeback300 = 1
	}
	s := strconv.Itoa
	for i, p := range g.players {
		if startOre+p.mined+p.reserveGrant+p.refunded-p.spent != p.ore || p.ore < 0 || p.reserveGrant < 0 || p.reserveGrant > baseSpecs["worker"].Cost {
			panic(fmt.Sprintf("ore ledger failed: map=%s seed=%d block=%d player=%d", c.mapID, c.seed, c.block, p.ID))
		}
		ch := obs[p.ID]
		win, out := 0, 0
		if g.winner == p.Team {
			win = 1
		}
		if p.out {
			out = 1
		}
		seat := (int(uint64(c.seed)&7) + (i*8+c.count/2)/c.count) % 8
		res.rows = append(res.rows, []string{strconv.FormatInt(c.seed, 10), c.mapID, c.mode, s(c.count), s(c.block), s(c.rotation), s(seat), s(p.ID), s(p.Team), p.Faction, strategies[idxStrategies[i]], s(g.winner), s(win), s(out), fmt.Sprintf("%.1f", float64(g.tick)/Hz), reason, s(p.score), s(p.kills), s(p.made), s(p.mined), s(p.ore), s(ch.Claim), s(ch.Yard), s(ch.Gone), s(ch.MaxArmy), s(ch.Score60), s(ch.Score180), s(ch.Score300), s(ch.Mined60), s(ch.Mined180), s(leader180), s(comeback), s(maxEntities), s(ch.Mined300), s(leader300), s(comeback300), c.design, s(p.reserveGrant), fmt.Sprintf("%.1f", float64(p.reserveAt)/Hz), s(p.spent), s(p.refunded)})
	}
	for i, p := range g.players {
		res.rows[i] = append(res.rows[i], macro.metrics[p.ID].row()...)
		q := phases[p.ID]
		res.rows[i] = append(res.rows[i], g.objective, strconv.FormatBool(g.over), s(g.world.width()), s(q.scout), s(q.guard), s(q.tech), s(q.firstSpecial), s(q.workers60), s(q.workers180), s(q.workers300), s(q.special), s(int((uint64(g.seed)>>9)&3)))
		for _, n := range rolePurchases[p.ID] {
			res.rows[i] = append(res.rows[i], s(n))
		}
	}
	return res
}

func envInt(k string, fallback int) int {
	if v := os.Getenv(k); v != "" {
		if n, e := strconv.Atoi(v); e == nil {
			return n
		}
	}
	return fallback
}
func TestBalanceCampaign(t *testing.T) {
	out := os.Getenv("SIM_CSV")
	if out == "" {
		t.Skip("set SIM_CSV output path to opt in to full headless match campaign")
	}
	seedBase := int64(envInt("SIM_SEED_BASE", 413000))
	blocks := max(1, envInt("SIM_BLOCKS", 1))
	first := max(0, envInt("SIM_FIRST_BLOCK", 0))
	design := os.Getenv("SIM_DESIGN")
	if design == "" {
		design = "legacy"
	}
	if design != "legacy" && design != "matrix" && design != "duels" && design != "mirror" && design != "uniform" {
		t.Fatal("unknown SIM_DESIGN", design)
	}
	if design != "legacy" && design != "duels" && first+blocks > 12 {
		t.Fatal("12 distinct blocks; vary SIM_SEED_BASE instead")
	}
	rotations := max(1, min(8, envInt("SIM_ROTATIONS", 8)))
	objective := os.Getenv("SIM20_OBJECTIVE")
	if objective != "" && objective != "control" && objective != "elimination" {
		t.Fatal("unknown objective", objective)
	}
	var cases []matchCase
	stratum := 0
	for _, m := range RadialMaps() {
		if design == "duels" {
			// 6 strategy pairs x 3 fixed factions + 3 faction pairs x 4 fixed
			// strategies. Match each pair on four opposing spawn axes, twice
			// on identical seeds with reversed profiles. 240 pairs / 480 games.
			for left := 0; left < 12; left++ {
				for right := left + 1; right < 12; right++ {
					kind := "paired_strategy"
					if left/4 != right/4 {
						if left%4 != right%4 {
							continue
						}
						kind = "paired_faction"
					}
					for r := 0; r < min(rotations, 4); r++ {
						for b := 0; b < 2; b++ {
							seed := seedBase + int64(stratum*4096+r)
							cases = append(cases, matchCase{mapID: m.ID, mode: "ffa", count: 2, rotation: r, block: b, seed: seed, dual: [2]int{left, right}, design: kind, objective: objective})
						}
					}
					stratum++
				}
			}
			continue
		}
		for _, mode := range []string{"ffa", "teams"} {
			for n := 2; n <= 8; n++ {
				if mode == "teams" && n%2 == 1 {
					continue
				}
				if size := envInt("SIM_SIZE", 0); (size > 0 && n != size) || (os.Getenv("SIM_MODE") != "" && os.Getenv("SIM_MODE") != mode) || (os.Getenv("SIM_MAP") != "" && os.Getenv("SIM_MAP") != m.ID) {
					stratum++
					continue
				}
				for b := first; b < first+blocks; b++ {
					for r := 0; r < rotations; r++ {
						seed := seedBase + int64(stratum*512+(b/4)*8+r)
						if design != "legacy" {
							seed = seedBase + int64(stratum*4096+(b%4)*512+b*8+r)
						}
						cases = append(cases, matchCase{mapID: m.ID, mode: mode, count: n, rotation: r, block: b, seed: seed, design: design, objective: objective})
					}
				}
				stratum++
			}
		}
	}
	if len(cases) == 0 {
		t.Fatal("no matches selected")
	}
	results := make([]matchResult, len(cases))
	next := make(chan int)
	var wg sync.WaitGroup
	for i := 0; i < max(1, envInt("SIM_WORKERS", 3)); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				results[i] = botCase(cases[i])
			}
		}()
	}
	for i := range cases {
		next <- i
	}
	close(next)
	wg.Wait()
	wFile, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	defer wFile.Close()
	w := csv.NewWriter(wFile)
	if err := w.Write(append(append(append(append([]string(nil), campaignColumns...), macroColumns...), phase20Columns...), roles21Columns...)); err != nil {
		t.Fatal(err)
	}
	total, completed := 0, 0
	for _, r := range results {
		total += r.ticks
		if r.complete {
			completed++
		}
		if err := w.WriteAll(r.rows); err != nil {
			t.Fatal(err)
		}
	}
	selectedMaps := make(map[string]bool)
	for _, scenario := range cases {
		selectedMaps[scenario.mapID] = true
	}
	t.Logf("%d matches (%d ended, %d observational cuts); %d simulated ticks; maps=%d design=%s seedBase=%d", len(cases), completed, len(cases)-completed, total, len(selectedMaps), design, seedBase)
}

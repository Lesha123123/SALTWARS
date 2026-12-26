package main

import (
	"contour/sim"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// Independent strict decoder for measurements and test clients. It has no
// access to authoritative state, just the two documented SSE frame types.
type wireDelta struct {
	ForbiddenBuild      *string                   `json:"fb"`
	BuildBlocked        *string                   `json:"bb"`
	Field               *string                   `json:"fld"`
	Pause               *pauseView                `json:"pv"`
	Base                uint64                    `json:"base"`
	Seq                 uint64                    `json:"seq"`
	Coalesced           int                       `json:"c"`
	Tick                int                       `json:"t"`
	ViewRev             uint64                    `json:"v"`
	Host                *int                      `json:"h"`
	Players             []publicSeat              `json:"p"`
	Resources           *[3]int                   `json:"r"`
	Fog                 [][]json.RawMessage       `json:"f"`
	Terrain             [][]json.RawMessage       `json:"a"`
	PackedFog           *string                   `json:"fg"`
	PackedTerrain       *string                   `json:"tr"`
	Entities            []sim.Entity              `json:"u"`
	Motion              [][]int                   `json:"m"`
	PackedMotion        []byte                    `json:"q"`
	RemoveEntities      []int                     `json:"x"`
	EntityOrder         []int                     `json:"o"`
	Events              []sim.Event               `json:"e"`
	RemoveEvents        []int                     `json:"z"`
	Scores              *[]sim.Score              `json:"s"`
	Stations            *[]sim.Station            `json:"st"`
	Technologies        *[]sim.TechState          `json:"te"`
	PlacementBlocks     *[]sim.KnownBlock         `json:"pb"`
	OreMemory           *[]int                    `json:"om"`
	RememberedBuildings *[]sim.RememberedBuilding `json:"rb"`

	IrisConstruction json.RawMessage `json:"ic"`
}

func testCellRuns(old string, patch [][]json.RawMessage) string {
	if len(patch) == 0 {
		return old
	}
	data := []byte(old)
	end := 0
	for _, p := range patch {
		var start int
		var chars string
		if len(p) != 2 || json.Unmarshal(p[0], &start) != nil || json.Unmarshal(p[1], &chars) != nil ||
			start < end || start+len(chars) > len(old) || len(chars) == 0 {
			panic("bad cell patch")
		}
		copy(data[start:], chars)
		end = start + len(chars)
	}
	return string(data)
}

func testMerge[T any](old, current []T, remove []int, id func(T) int) []T {
	out := make([]T, 0, len(old)+len(current))
	replacements := make(map[int]T, len(current))
	for _, e := range current {
		replacements[id(e)] = e
	}
	for _, e := range old {
		if slices.Contains(remove, id(e)) {
			continue
		}
		if newE, ok := replacements[id(e)]; ok {
			out = append(out, newE)
			delete(replacements, id(e))
		} else {
			out = append(out, e)
		}
	}
	for _, e := range current {
		if _, ok := replacements[id(e)]; ok {
			out = append(out, e)
		}
	}
	return out
}

func (d wireDelta) apply(old snapshot, seq uint64) (snapshot, error) {
	if d.ViewRev != old.ViewRev || d.Base != seq || seq == 0 || d.Seq != seq+1 || old.Game == nil || old.Phase != "game" || d.Tick < old.Game.Tick {
		return snapshot{}, fmt.Errorf("non-consecutive baseline")
	}
	next := old
	g := *old.Game
	next.Game = &g
	if d.Field != nil {
		g.Field = *d.Field
	}
	if d.Pause != nil {
		next.Pause = d.Pause
	}
	if d.Host != nil {
		next.Host = *d.Host
	}
	if d.Players != nil {
		next.Players = d.Players
	}
	if d.Resources != nil {
		g.Ore, g.Pop, g.Cap = d.Resources[0], d.Resources[1], d.Resources[2]
	}
	if d.Scores != nil {
		g.Scores = *d.Scores
	}
	if d.Stations != nil {
		g.Stations = *d.Stations
	}
	if d.IrisConstruction != nil {
		if string(d.IrisConstruction) == "null" {
			if old.Game.IrisConstruction == nil {
				return snapshot{}, fmt.Errorf("iris construction clear without baseline")
			}
			g.IrisConstruction = nil
		} else {
			var status struct{ Workers, Sites *int }
			if json.Unmarshal(d.IrisConstruction, &status) != nil || status.Workers == nil || status.Sites == nil || *status.Workers < 0 || *status.Sites < 0 || *status.Workers > g.W*g.H || *status.Sites > g.W*g.H {
				return snapshot{}, fmt.Errorf("invalid iris construction counts")
			}
			iris := slices.ContainsFunc(next.Players, func(p publicSeat) bool { return p.ID == old.You && p.Faction == "prism" })
			active := slices.ContainsFunc(g.Scores, func(p sim.Score) bool { return p.ID == old.You && !p.Out })
			if !iris || !active || old.Disposition == "watching" {
				return snapshot{}, fmt.Errorf("iris construction outside own active view")
			}
			g.IrisConstruction = &sim.IrisConstructionState{Workers: *status.Workers, Sites: *status.Sites}
		}
	}
	if d.ForbiddenBuild != nil {
		g.ForbiddenBuild = *d.ForbiddenBuild
	}
	if d.BuildBlocked != nil {
		g.BuildBlocked = *d.BuildBlocked
	}
	if d.PlacementBlocks != nil {
		g.PlacementBlocks = *d.PlacementBlocks
		if len(g.PlacementBlocks) == 0 {
			g.PlacementBlocks = nil
		}
	}
	if d.OreMemory != nil {
		g.OreMemory = *d.OreMemory
		if len(g.OreMemory) == 0 {
			g.OreMemory = nil
		}
	}
	if d.RememberedBuildings != nil {
		g.RememberedBuildings = *d.RememberedBuildings
		if len(g.RememberedBuildings) == 0 {
			g.RememberedBuildings = nil
		}
	}
	if d.Technologies != nil {
		g.Technologies = *d.Technologies
	}
	g.Tick = d.Tick
	g.Fog = testCellRuns(g.Fog, d.Fog)
	g.Terrain = testCellRuns(g.Terrain, d.Terrain)
	if d.PackedFog != nil {
		if d.Fog != nil {
			return snapshot{}, fmt.Errorf("two fog patches")
		}
		var err error
		g.Fog, err = decodeTestPackedCells(g.Fog, *d.PackedFog, "012")
		if err != nil {
			return snapshot{}, err
		}
	}
	if d.PackedTerrain != nil {
		if d.Terrain != nil {
			return snapshot{}, fmt.Errorf("two terrain patches")
		}
		var err error
		g.Terrain, err = decodeTestPackedCells(g.Terrain, *d.PackedTerrain, ".#?")
		if err != nil {
			return snapshot{}, err
		}
	}
	entities := testMerge(g.Entities, d.Entities, d.RemoveEntities, func(e sim.Entity) int { return e.ID })
	if len(d.PackedMotion) != 0 {
		if len(d.Motion) != 0 {
			return snapshot{}, fmt.Errorf("two motion layouts in one frame")
		}
		p := d.PackedMotion
		slot := 0
		var pull = func() (uint64, bool) {
			v, n := binary.Uvarint(p)
			if n < 1 {
				return 0, false
			}
			p = p[n:]
			return v, true
		}
		delta := func(v uint64) int { return int(v>>1) ^ -int(v&1) }
		for len(p) > 0 {
			gap, a := pull()
			x, b := pull()
			y, c := pull()
			if !a || !b || !c || gap == 0 || gap > uint64(len(g.Entities)-slot) || x > uint64(200*g.W) || y > uint64(200*g.H) {
				return snapshot{}, fmt.Errorf("bad packed motion")
			}
			slot += int(gap)
			e := g.Entities[slot-1]
			d.Motion = append(d.Motion, []int{e.ID, int(math.Round(e.X*100)) + delta(x), int(math.Round(e.Y*100)) + delta(y)})
		}
	}
	if len(d.Motion) != 0 {
		legal := make(map[int]bool, len(g.Entities))
		for _, e := range g.Entities {
			legal[e.ID] = true
		}
		for _, id := range d.RemoveEntities {
			delete(legal, id)
		}
		for _, e := range d.Entities {
			delete(legal, e.ID)
		}
		nextIndex := make(map[int]int, len(entities))
		for i, e := range entities {
			nextIndex[e.ID] = i
		}
		for _, m := range d.Motion {
			if len(m) != 3 || !legal[m[0]] || m[1] < 0 || m[2] < 0 || m[1] >= 100*g.W || m[2] >= 100*g.H {
				return snapshot{}, fmt.Errorf("malformed compact motion entry")
			}
			i := nextIndex[m[0]]
			entities[i].X, entities[i].Y = float64(m[1])/100, float64(m[2])/100
			delete(legal, m[0])
		}
	}
	if d.EntityOrder != nil {
		if len(d.EntityOrder) != len(entities) {
			return snapshot{}, fmt.Errorf("wrong order length")
		}
		order := make(map[int]sim.Entity, len(entities))
		for _, e := range entities {
			order[e.ID] = e
		}
		for i, id := range d.EntityOrder {
			e, ok := order[id]
			if !ok {
				return snapshot{}, fmt.Errorf("order ID missing")
			}
			entities[i] = e
			delete(order, id)
		}
	}
	g.Entities = entities
	g.Events = testMerge(g.Events, d.Events, d.RemoveEvents, func(e sim.Event) int { return e.ID })
	slices.SortFunc(g.Events, func(a, b sim.Event) int { return a.ID - b.ID })
	return next, nil
}

type receivedFrame struct {
	snap    snapshot
	seq     uint64
	full    bool
	held    int
	motions int
}

func (f streamReader) readDelta(old *receivedFrame) receivedFrame {
	f.t.Helper()
	for {
		line, err := f.reader.ReadString('\n')
		if err != nil {
			f.t.Fatalf("event header: %v", err)
		}
		if line == ": keepalive\n" {
			(*f.keepalives)++
		}
		if line != "event: snapshot\n" && line != "event: delta\n" {
			continue
		}
		data, e := f.reader.ReadString('\n')
		if e != nil || !strings.HasPrefix(data, "data: ") {
			f.t.Fatal("bad SSE data")
		}
		split, e := f.reader.ReadString('\n')
		if e != nil || split != "\n" {
			f.t.Fatal("bad SSE delimiter")
		}
		body := []byte(strings.TrimPrefix(data, "data: "))
		if line == "event: snapshot\n" {
			var snap snapshot
			if json.Unmarshal(body, &snap) != nil {
				f.t.Fatal("bad full snapshot")
			}
			*old = receivedFrame{snap: snap, seq: 1, full: true}
			return *old
		}
		var change wireDelta
		if json.Unmarshal(body, &change) != nil {
			f.t.Fatal("bad delta")
		}
		if (change.PackedFog != nil || change.PackedTerrain != nil) && !f.cells {
			f.t.Fatal("sent packed cells without negotiation")
		}
		if (len(change.Motion) != 0 || len(change.PackedMotion) != 0) && !f.motion {
			f.t.Fatal("sent compact motion without negotiation")
		}
		snap, e := change.apply(old.snap, old.seq)
		if e != nil {
			f.t.Fatal(e)
		}
		*old = receivedFrame{snap: snap, seq: change.Seq, held: change.Coalesced, motions: len(change.Motion)}
		return *old
	}
}

func TestDeltaExactTransitionAndForget(t *testing.T) {
	before := snapshot{Round: 1, Code: "CODE", You: 1, Host: 1, Phase: "game", Pause: &pauseView{Rev: 1, Eligible: true, Required: 2}, Game: &sim.State{
		Tick: 50, W: 3, H: 3, Fog: "222000222", Terrain: "...???#..", Ore: 120, Pop: 2, Cap: 4,
		ForbiddenBuild:  "0,1;",
		BuildBlocked:    "1,2;",
		PlacementBlocks: []sim.KnownBlock{{X: 1, Y: 1, Radius: .5}},
		Entities:        []sim.Entity{{ID: 1, Kind: "worker", Owner: 1, Target: 2, Holding: true, Plan: &sim.PlannedOrder{Op: "build", Kind: "depot", X: 1.5, Y: 2.5}}, {ID: 2, Kind: "ore", Owner: 0}, {ID: 3, Kind: "guard", Owner: 2}, {ID: 4, Kind: "hq", Owner: 1, Queue: []string{"worker"}, ReserveSec: 17}},
		Events:          []sim.Event{{ID: 1, Tick: 49, From: 3}, {ID: 2, Tick: 50, Target: 3}}, Scores: []sim.Score{{ID: 1, Score: 4}},
	}}
	after := before
	g := *before.Game
	after.Game = &g
	after.Host = 2
	after.Pause = &pauseView{Rev: 2, Paused: true, Eligible: true, Required: 2}
	g.Tick = 76
	g.Fog, g.Terrain = "122200122", "....??#.."
	g.Ore, g.Pop = 0, 0
	g.PlacementBlocks = nil
	g.ForbiddenBuild = ""
	g.BuildBlocked = ""
	g.Events = []sim.Event{{ID: 2, Tick: 50}, {ID: 4, Tick: 73}}
	g.Scores = []sim.Score{}
	g.Entities = []sim.Entity{{ID: 5, Owner: 2, Kind: "guard"}, {ID: 1, Owner: 1, Kind: "worker"}, {ID: 4, Owner: 1, Kind: "hq"}}
	var b deltaScratch
	change, ok := b.build(before, after, 3)
	if !ok {
		t.Fatal("expected delta")
	}
	if (&deltaFrame{Pause: change.Pause}).clockOnly() || (&deltaFrame{ForbiddenBuild: change.ForbiddenBuild}).clockOnly() || (&deltaFrame{BuildBlocked: change.BuildBlocked}).clockOnly() {
		t.Fatal("either private pause or forbidden-mask change must publish immediately")
	}
	if change.Pause == nil || change.ForbiddenBuild == nil || change.BuildBlocked == nil || *change.BuildBlocked != "" || change.clockOnly() {
		t.Fatal("combined pause+forbidden mask must not be coalesced into clock-only")
	}
	if !slices.Equal(change.RemoveEntities, []int{2, 3}) || change.Seq != 4 || change.Base != 3 || len(change.EntityOrder) != 3 {
		t.Fatal("missing explicit eviction, order, or sequence")
	}
	raw, _ := json.Marshal(change)
	var parse wireDelta
	if json.Unmarshal(raw, &parse) != nil {
		t.Fatal("bad wire representation")
	}
	got, e := parse.apply(before, 3)
	if e != nil || !reflect.DeepEqual(got, after) {
		t.Fatalf("delta did not reconstruct the exact current view: %v", e)
	}
	if _, e := parse.apply(before, 2); e == nil {
		t.Fatal("skipped frame accepted")
	}
	other := after
	other.You = 2
	if _, ok := b.build(before, other, 3); ok {
		t.Fatal("allowed cross-seat delta")
	}
	other = after
	other.Round++
	if _, ok := b.build(before, other, 3); ok {
		t.Fatal("allowed cross-round delta")
	}
}

func TestDeltaBuildBlockedStandalone(t *testing.T) {
	before := snapshot{Round: 1, Code: "CODE", You: 1, Host: 1, Phase: "game", Game: &sim.State{W: 3, H: 3, Fog: "222222222", Terrain: "........."}}
	after := before
	value := *before.Game
	after.Game = &value
	value.BuildBlocked = "1,2;5,1;"
	var scratch deltaScratch
	change, ok := scratch.build(before, after, 5)
	if !ok || change.BuildBlocked == nil || *change.BuildBlocked != value.BuildBlocked || change.clockOnly() {
		t.Fatal("build mask-only delta must publish")
	}
	raw, _ := json.Marshal(change)
	var parse wireDelta
	if json.Unmarshal(raw, &parse) != nil {
		t.Fatal("bad build mask delta")
	}
	got, err := parse.apply(before, 5)
	if err != nil || got.Game.BuildBlocked != value.BuildBlocked {
		t.Fatal("mask update missing in decoded state", err)
	}
	if change, ok := scratch.build(after, before, 6); !ok || change.BuildBlocked == nil || *change.BuildBlocked != "" {
		t.Fatal("release requires explicit empty mask delta")
	}
}

func TestDeltaLoopbackPairedSnapshotsAndReconnect(t *testing.T) {
	for _, mapID := range []string{"ring", "delta"} {
		t.Run(mapID, func(t *testing.T) {
			n := newNetTest(t, false)
			alice := n.enter("Альфа", "")
			bob := n.enter("Бета", alice.Snapshot.Code)
			n.cmd(alice.Token, fmt.Sprintf(`{"op":"settings","map":%q,"mode":"ffa","minutes":10}`, mapID), 200)
			af, bf := n.readFeed(alice.Token, true, false, true), n.readFeed(bob.Token, false, false, true)
			var a, b receivedFrame
			if !af.readDelta(&a).full || !bf.readDelta(&b).full {
				t.Fatal("first lobby is not full")
			}
			n.cmd(alice.Token, `{"op":"start"}`, 200)
			if !af.readDelta(&a).full || !bf.readDelta(&b).full {
				t.Fatal("round did not reset baseline")
			}
			start := time.Now()
			for i := 1; i <= 128; i++ {
				if i%16 == 1 {
					for _, p := range []sessionReply{alice, bob} {
						old := n.get(p.Token)
						for _, e := range old.Game.Entities {
							if e.Owner == old.You && e.Kind == "worker" {
								n.cmd(p.Token, fmt.Sprintf(`{"op":"move","ids":[%d],"x":%d,"y":%d}`, e.ID, 30+i%13, 32+i%15), 200)
								break
							}
						}
					}
				}
				n.h.advance(start.Add(time.Duration(i) * 100 * time.Millisecond))
				if i%2 != 0 {
					continue
				}
				for _, item := range []struct {
					f     streamReader
					seen  *receivedFrame
					token string
				}{{af, &a, alice.Token}, {bf, &b, bob.Token}} {
					want := n.get(item.token)
					// Independent check: keeping the same countdown second and
					// exactly the same state (except tick) means no wire update.
					pass := want
					g := *want.Game
					pass.Game = &g
					g.Tick = item.seen.snap.Game.Tick
					sameSecond := (want.Game.EndTick-i+sim.Hz-1)/sim.Hz ==
						(g.EndTick-g.Tick+sim.Hz-1)/sim.Hz
					if sameSecond && reflect.DeepEqual(pass, item.seen.snap) {
						continue
					}
					got := item.f.readDelta(item.seen)
					if got.full || got.snap.Game.Tick != i || !reflect.DeepEqual(got.snap, want) {
						t.Fatalf("views diverged at tick %d", i)
					}
				}
			}
			bf.close()
			waitUntil(t, func() bool { return !n.get(alice.Token).Players[1].Connected })
			bf = n.readFeed(bob.Token, true, false, true)
			if got := bf.readDelta(&b); !got.full || got.seq != 1 || got.snap.You != 2 {
				t.Fatal("new connection must resync to the same seat from full")
			}
			n.cmd(bob.Token, `{"op":"resign"}`, 200)
			for {
				got := af.readDelta(&a)
				if got.snap.Phase == "over" {
					if !got.full {
						t.Fatal("outcome must be full")
					}
					break
				}
			}
			n.cmd(alice.Token, `{"op":"again"}`, 200)
			if got := af.readDelta(&a); !got.full || got.snap.Phase != "lobby" {
				t.Fatal("lobby must reset baseline")
			}
		})
	}
}

func TestDeltaEntityEqualityCoversAllWireFields(t *testing.T) {
	a := sim.Entity{}
	target := reflect.TypeOf(a)
	for i := range target.NumField() {
		b := a
		field := reflect.ValueOf(&b).Elem().Field(i)
		switch field.Kind() {
		case reflect.Bool:
			field.SetBool(true)
		case reflect.Int:
			field.SetInt(1)
		case reflect.String:
			field.SetString("test")
		case reflect.Float64:
			field.SetFloat(1)
		case reflect.Slice:
			field.Set(reflect.MakeSlice(field.Type(), 1, 1))
		case reflect.Pointer:
			field.Set(reflect.New(field.Type().Elem()))
		default:
			t.Fatalf("uncovered field type %v", field.Kind())
		}
		if equalEntity(&a, &b) || equalEntity(&b, &a) {
			t.Fatalf("uncovered field %s", target.Field(i).Name)
		}
	}
}

func TestDeltaDenseEntityScratchReused(t *testing.T) {
	var scratch deltaScratch
	const units = 288
	before := snapshot{Round: 1, You: 1, Code: "CODE", Phase: "game", Game: &sim.State{
		Tick: 50, W: 3, H: 3, Fog: "222222222", Terrain: ".........", Entities: make([]sim.Entity, units),
	}}
	after := before
	cur := *before.Game
	cur.Tick = 52
	cur.Entities = make([]sim.Entity, units)
	after.Game = &cur
	for i := range units {
		before.Game.Entities[i] = sim.Entity{ID: i + 1, Kind: "guard", Owner: 1, HP: 100, X: 10, Y: 10, Build: 1}
		cur.Entities[i] = before.Game.Entities[i]
		cur.Entities[i].X = 11
	}
	count := testing.AllocsPerRun(30, func() {
		d, ok := scratch.build(before, after, 1)
		if !ok || len(d.Entities) != units {
			t.Fatal("incomplete dense update")
		}
	})
	if count > 2 {
		t.Fatalf("dense frame rebuilt heap storage: %.2f allocations", count)
	}
	cur.Entities = cur.Entities[:1]
	diff, ok := scratch.build(before, after, 2)
	if !ok || len(diff.Entities) != 1 || len(diff.RemoveEntities) != units-1 {
		t.Fatal("scratch did not clear previous delta lists")
	}
	raw, _ := json.Marshal(diff)
	var decoder wireDelta
	if json.Unmarshal(raw, &decoder) != nil {
		t.Fatal("serialize")
	}
	got, e := decoder.apply(before, 2)
	if e != nil || !reflect.DeepEqual(got.Game.Entities, after.Game.Entities) {
		t.Fatal("reused scratch changes the current wire view")
	}
}

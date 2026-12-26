package main

// Deltas are expressed solely in terms of two consecutive *delivered*
// personalised views of one seat on one response stream. This layer has no
// access to authoritative sim state, a peer's private view or remembered
// entity data absent from the recipient's latest view.

import (
	"contour/sim"
	"encoding/binary"
	"math"
	"slices"
)

type deltaFrame struct {
	ForbiddenBuild      *string                   `json:"fb,omitempty"`
	BuildBlocked        *string                   `json:"bb,omitempty"`
	Pause               *pauseView                `json:"pv,omitempty"`
	Field               *string                   `json:"fld,omitempty"`
	Base                uint64                    `json:"base"`
	Seq                 uint64                    `json:"seq"`
	Coalesced           int                       `json:"c,omitempty"`
	Tick                int                       `json:"t"`
	ViewRev             uint64                    `json:"v,omitempty"`
	Host                *int                      `json:"h,omitempty"`
	Players             []publicSeat              `json:"p,omitempty"`
	Resources           *[3]int                   `json:"r,omitempty"`
	Fog                 [][2]any                  `json:"f,omitempty"`
	Terrain             [][2]any                  `json:"a,omitempty"`
	PackedFog           string                    `json:"fg,omitempty"`
	PackedTerrain       string                    `json:"tr,omitempty"`
	Entities            []sim.Entity              `json:"u,omitempty"`
	Motion              [][3]int                  `json:"m,omitempty"`
	PackedMotion        []byte                    `json:"q,omitempty"`
	RemoveEntities      []int                     `json:"x,omitempty"`
	EntityOrder         []int                     `json:"o,omitempty"`
	Events              []sim.Event               `json:"e,omitempty"`
	RemoveEvents        []int                     `json:"z,omitempty"`
	Scores              *[]sim.Score              `json:"s,omitempty"`
	Stations            *[]sim.Station            `json:"st,omitempty"`
	Technologies        *[]sim.TechState          `json:"te,omitempty"`
	PlacementBlocks     *[]sim.KnownBlock         `json:"pb,omitempty"`
	OreMemory           *[]int                    `json:"om,omitempty"`
	RememberedBuildings *[]sim.RememberedBuilding `json:"rb,omitempty"`

	// Outer nil means no change; inner nil explicitly removes private status.
	IrisConstruction **sim.IrisConstructionState `json:"ic,omitempty"`
}

// A clock-only update has no change to rendering or logic except the
// integer countdown. Keep its one-second boundary, but never postpone a
// changed entity, event, map cell, resource, score, or public player field.
func (d *deltaFrame) clockOnly() bool {
	return d.IrisConstruction == nil && d.ForbiddenBuild == nil && d.BuildBlocked == nil && d.Pause == nil && d.Field == nil && d.Host == nil && len(d.Players) == 0 && d.Resources == nil &&
		len(d.Fog) == 0 && len(d.Terrain) == 0 && d.PackedFog == "" && d.PackedTerrain == "" && len(d.Entities) == 0 && len(d.Motion) == 0 && len(d.PackedMotion) == 0 && len(d.RemoveEntities) == 0 &&
		len(d.EntityOrder) == 0 && len(d.Events) == 0 && len(d.RemoveEvents) == 0 &&
		d.Scores == nil && d.Stations == nil && d.Technologies == nil && d.PlacementBlocks == nil && d.OreMemory == nil && d.RememberedBuildings == nil
}
func (d *deltaFrame) canHoldClock(old *sim.State) bool {
	if old.EndTick == 0 {
		return d.clockOnly() && old.Tick/sim.Hz == d.Tick/sim.Hz
	}
	before := (old.EndTick - old.Tick + sim.Hz - 1) / sim.Hz
	now := (old.EndTick - d.Tick + sim.Hz - 1) / sim.Hz
	return d.clockOnly() && before == now
}

// Per-stream scratch; maps store indexes only. A written frame is synchronously
// encoded before these buffers can change. Outside this stream nobody sees them.
type deltaScratch struct {
	frame                             deltaFrame
	motion, packedMotion, packedCells bool
	cellBuffer                        []byte
	packSlots                         [][3]int
	host                              int
	resources                         [3]int
	technologies                      []sim.TechState
	previousEntities, currentEntities map[int]int
	previousEvents, currentEvents     map[int]int
}

func (d *deltaScratch) build(old, cur snapshot, base uint64) (*deltaFrame, bool) {
	if base == 0 || old.Phase != "game" || cur.Phase != "game" ||
		old.Round != cur.Round || old.Code != cur.Code || old.You != cur.You || old.Config != cur.Config ||
		old.ViewRev != cur.ViewRev || old.Disposition != cur.Disposition ||
		old.Game == nil || cur.Game == nil || (old.Pause == nil) != (cur.Pause == nil) {
		return nil, false
	}
	a, b := old.Game, cur.Game
	if a.W != b.W || a.H != b.H || a.EndTick != b.EndTick || a.Over != b.Over ||
		a.Winner != b.Winner || a.Reason != b.Reason || b.Tick < a.Tick ||
		a.Objective != b.Objective || a.Goal != b.Goal || !slices.Equal(a.Deposits, b.Deposits) || !slices.Equal(a.BaseSites, b.BaseSites) ||
		len(a.Fog) != len(b.Fog) || len(a.Terrain) != len(b.Terrain) || a.Elevation != b.Elevation || a.PublicTerrain != b.PublicTerrain {
		return nil, false
	}
	// Only the stream goroutine owns this scratch. Encode/flush (or suppress
	// an empty clock update) completes before the next build. Reuse variable
	// buffers under large moving armies; clear displaced entries so that a
	// fallen-out object or fog run stays neither encoded nor referenced.
	next := &d.frame
	clear(next.Entities)
	clear(next.Events)
	clear(next.Fog)
	clear(next.Terrain)
	*next = deltaFrame{
		Base: base, Seq: base + 1, Tick: b.Tick, ViewRev: cur.ViewRev,
		Entities: next.Entities[:0], Motion: next.Motion[:0], PackedMotion: next.PackedMotion[:0], RemoveEntities: next.RemoveEntities[:0], EntityOrder: next.EntityOrder[:0],
		Events: next.Events[:0], RemoveEvents: next.RemoveEvents[:0],
		Fog: next.Fog[:0], Terrain: next.Terrain[:0],
	}
	if old.Pause != nil && *old.Pause != *cur.Pause {
		next.Pause = cur.Pause
	}
	if old.Host != cur.Host {
		d.host = cur.Host
		next.Host = &d.host
	}
	if !slices.Equal(old.Players, cur.Players) {
		next.Players = cur.Players
	}
	if a.Ore != b.Ore || a.Pop != b.Pop || a.Cap != b.Cap {
		d.resources = [3]int{b.Ore, b.Pop, b.Cap}
		next.Resources = &d.resources
	}
	if !slices.Equal(a.Scores, b.Scores) {
		next.Scores = &b.Scores
	}
	if !slices.Equal(a.Stations, b.Stations) {
		next.Stations = &b.Stations
	}
	if a.ForbiddenBuild != b.ForbiddenBuild {
		next.ForbiddenBuild = &b.ForbiddenBuild
	}
	if a.BuildBlocked != b.BuildBlocked {
		next.BuildBlocked = &b.BuildBlocked
	}
	if a.Field != b.Field {
		next.Field = &b.Field
	}
	if (a.IrisConstruction == nil) != (b.IrisConstruction == nil) ||
		(b.IrisConstruction != nil && *a.IrisConstruction != *b.IrisConstruction) {
		next.IrisConstruction = &b.IrisConstruction
	}
	d.technologies = nil
	if !slices.Equal(a.Technologies, b.Technologies) {
		d.technologies = b.Technologies
		if len(d.technologies) == 0 {
			d.technologies = []sim.TechState{} // Explicit removal rather than no patch.
		}
		next.Technologies = &d.technologies
	}
	if !slices.Equal(a.PlacementBlocks, b.PlacementBlocks) {
		blocks := b.PlacementBlocks
		if len(blocks) == 0 {
			blocks = []sim.KnownBlock{}
		}
		next.PlacementBlocks = &blocks
	}
	if !slices.Equal(a.OreMemory, b.OreMemory) {
		ore := b.OreMemory
		if len(ore) == 0 {
			ore = []int{}
		}
		next.OreMemory = &ore
	}
	if !slices.Equal(a.RememberedBuildings, b.RememberedBuildings) {
		buildings := b.RememberedBuildings
		if len(buildings) == 0 {
			buildings = []sim.RememberedBuilding{}
		}
		next.RememberedBuildings = &buildings
	}
	next.Fog = diffCells(next.Fog, a.Fog, b.Fog)
	next.Terrain = diffCells(next.Terrain, a.Terrain, b.Terrain)
	if d.packedCells {
		next.PackedFog, d.cellBuffer = packCellRuns(d.cellBuffer, next.Fog)
		if next.PackedFog != "" {
			clear(next.Fog)
			next.Fog = next.Fog[:0]
		}
		next.PackedTerrain, d.cellBuffer = packCellRuns(d.cellBuffer, next.Terrain)
		if next.PackedTerrain != "" {
			clear(next.Terrain)
			next.Terrain = next.Terrain[:0]
		}
	}
	if d.previousEntities == nil {
		d.previousEntities = make(map[int]int, len(a.Entities))
		d.currentEntities = make(map[int]int, len(b.Entities))
		d.previousEvents = make(map[int]int, len(a.Events))
		d.currentEvents = make(map[int]int, len(b.Events))
	}
	clear(d.previousEntities)
	clear(d.currentEntities)
	for i, e := range a.Entities {
		d.previousEntities[e.ID] = i
	}
	for i := range b.Entities {
		e := &b.Entities[i]
		d.currentEntities[e.ID] = i
		if before, ok := d.previousEntities[e.ID]; ok {
			oldEntity := &a.Entities[before]
			if d.motion {
				if equalEntityNonPosition(oldEntity, e) {
					if oldEntity.X == e.X && oldEntity.Y == e.Y {
						continue
					}
					if motion, ok := exactMotion(e, b.W, b.H); ok {
						next.Motion = append(next.Motion, motion)
						continue
					}
				}
			} else if equalEntity(oldEntity, e) {
				continue
			}
		}
		next.Entities = append(next.Entities, *e)
	}
	// The ordinary order is unaffected retained entries followed by inserts.
	// An existing unit entering fog again can take an earlier position relative
	// to what another client's UI saw; send the exact ordering only if needed.
	idx, inOrder := 0, true
	for _, e := range a.Entities {
		if _, ok := d.currentEntities[e.ID]; !ok {
			next.RemoveEntities = append(next.RemoveEntities, e.ID)
			continue
		}
		inOrder = inOrder && idx < len(b.Entities) && e.ID == b.Entities[idx].ID
		idx++
	}
	if inOrder {
		for _, e := range b.Entities {
			if _, ok := d.previousEntities[e.ID]; ok {
				continue
			}
			inOrder = inOrder && idx < len(b.Entities) && e.ID == b.Entities[idx].ID
			idx++
		}
	}
	if !inOrder {
		for _, e := range b.Entities {
			next.EntityOrder = append(next.EntityOrder, e.ID)
		}
	}
	clear(d.previousEvents)
	clear(d.currentEvents)
	for i, e := range a.Events {
		d.previousEvents[e.ID] = i
	}
	for i, e := range b.Events {
		d.currentEvents[e.ID] = i
		if before, ok := d.previousEvents[e.ID]; !ok || a.Events[before] != e {
			next.Events = append(next.Events, e)
		}
	}
	for _, e := range a.Events {
		if _, ok := d.currentEvents[e.ID]; !ok {
			next.RemoveEvents = append(next.RemoveEvents, e.ID)
		}
	}
	if d.packedMotion && len(next.Motion) >= 2 {
		d.packVisibleMotion(a)
	}
	return next, true
}

// Pack only retained entities with position-only changes. Each row is a
// positive gap between one-based slots in this recipient's last delivered
// visible view, then ZigZag dx/dy in exact wire centicells. Slot order is
// independent of ID and of the incoming frame's u/x/o lists.
func (d *deltaScratch) packVisibleMotion(old *sim.State) {
	frame := &d.frame
	slots := d.packSlots[:0]
	for _, m := range frame.Motion {
		k, ok := d.previousEntities[m[0]]
		if !ok {
			return // Defensive fallback to ordinary m.
		}
		p, exact := exactMotion(&old.Entities[k], old.W, old.H)
		if !exact {
			return
		}
		slots = append(slots, [3]int{k + 1, m[1] - p[1], m[2] - p[2]})
	}
	d.packSlots = slots
	slices.SortFunc(slots, func(a, b [3]int) int { return a[0] - b[0] })
	buf := frame.PackedMotion[:0]
	prev := 0
	for _, v := range slots {
		if v[0] <= prev {
			return // No duplicate references, even on a malformed internal view.
		}
		buf = binary.AppendUvarint(buf, uint64(v[0]-prev))
		buf = binary.AppendUvarint(buf, packedSigned(v[1]))
		buf = binary.AppendUvarint(buf, packedSigned(v[2]))
		prev = v[0]
	}
	frame.PackedMotion = buf
	frame.Motion = frame.Motion[:0]
}

func packedSigned(n int) uint64 {
	if n < 0 {
		return uint64(-n)*2 - 1
	}
	return uint64(n) * 2
}

// Wire entities are immutable and fully replaced. A parity test changes
// every public field in turn to guard against omitting newly added fields.
func equalEntity(a, b *sim.Entity) bool {
	return a.X == b.X && a.Y == b.Y && equalEntityNonPosition(a, b)
}

func equalEntityNonPosition(a, b *sim.Entity) bool {
	return a.ID == b.ID && a.Owner == b.Owner && a.Kind == b.Kind && a.Shield == b.Shield && a.MaxShield == b.MaxShield && a.HP == b.HP && a.MaxHP == b.MaxHP &&
		a.Cargo == b.Cargo && a.Extracting == b.Extracting && a.Delivered == b.Delivered && a.Receiver == b.Receiver &&
		a.AttackRangeOverride == b.AttackRangeOverride && a.AttackDamageOverride == b.AttackDamageOverride && a.BroodParent == b.BroodParent && a.BroodOrderID == b.BroodOrderID && a.BroodKind == b.BroodKind && a.OrphanSec == b.OrphanSec && a.Larvae == b.Larvae && a.LarvaCapacity == b.LarvaCapacity && a.LarvaProgress == b.LarvaProgress && a.Dismantling == b.Dismantling && a.DismantleProgress == b.DismantleProgress && a.Build == b.Build && a.Progress == b.Progress && slices.Equal(a.Queue, b.Queue) &&
		slices.Equal(a.Produces, b.Produces) && slices.Equal(a.Orders, b.Orders) &&
		slices.Equal(a.NextOrders, b.NextOrders) && equalValue(a.Plan, b.Plan) && equalValue(a.Rally, b.Rally) && equalValue(a.Patrol, b.Patrol) &&
		a.Target == b.Target && a.Action == b.Action && a.DX == b.DX && a.DY == b.DY &&
		a.Mod == b.Mod && a.Morph == b.Morph && a.MorphTotal == b.MorphTotal && a.MorphOrderID == b.MorphOrderID && a.Linked == b.Linked && a.Moving == b.Moving && a.Cover == b.Cover && a.CoverPool == b.CoverPool && a.CoverPoolMax == b.CoverPoolMax && a.Holding == b.Holding && a.Reserve == b.Reserve && a.ReserveSec == b.ReserveSec
}

// X and Y in sim.View already have centicell precision. Compact only when
// integer transport reconstructs the exact two values, otherwise use u.
func exactMotion(e *sim.Entity, w, h int) ([3]int, bool) {
	x, y := int(math.Round(e.X*100)), int(math.Round(e.Y*100))
	if e.ID <= 0 || uint64(e.ID) > 1<<53-1 || x < 0 || y < 0 || x >= 100*w || y >= 100*h ||
		float64(x)/100 != e.X || float64(y)/100 != e.Y {
		return [3]int{}, false
	}
	return [3]int{e.ID, x, y}, true
}

func equalValue[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func diffCells(chunks [][2]any, a, b string) [][2]any {
	if a == b {
		return chunks
	}
	for i := 0; i < len(b); {
		for i < len(b) && a[i] == b[i] {
			i++
		}
		if i == len(b) {
			break
		}
		start, last := i, i
		for i++; i < len(b) && i-last <= 4; i++ {
			if a[i] != b[i] {
				last = i
			}
		}
		chunks = append(chunks, [2]any{start, b[start : last+1]})
	}
	return chunks
}

package main

import "contour/sim"

const (
	arenaReplayMaxFrames  = 1536   // 3 fights + bounds + two rate-limited private drafts
	arenaReplayMaxMS      = 190000 // 3 × 50s + 2 × 20s
	arenaReplayIndexBytes = 16 << 10
)

type arenaReplayMoment struct {
	at, fight, winner   int
	round               uint64
	kind, reason, draft string
	wins                [2]int
	roster              sim.ArenaRoster
}
type arenaReplayChapter struct {
	Kind  string `json:"kind"`
	Fight int    `json:"fight"`
	Frame int    `json:"frame"`
	End   int    `json:"end"`
	Wins  [2]int `json:"wins"`
}
type arenaReplayPlayer struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}
type arenaReplayManifest struct {
	DurationMS int                  `json:"durationMs"`
	Times      []int                `json:"times"`
	Chapters   []arenaReplayChapter `json:"chapters"`
	Players    []arenaReplayPlayer  `json:"players"`
	Wins       [2]int               `json:"wins"`
}
type arenaReplayMark struct {
	Kind   string           `json:"kind"`
	Fight  int              `json:"fight"`
	Wins   *[2]int          `json:"wins,omitempty"`
	Roster *sim.ArenaRoster `json:"roster,omitempty"`
	Draft  string           `json:"draft,omitempty"`
}
type arenaReplayAssembler struct {
	manifest               arenaReplayManifest
	fight, at, start, tick int
	phase, draft           string
}

func newArenaReplayAssembly(w *replayWorker, t *replayTrack) *replayAssembly {
	if arenaReplayIndexBytes > w.s.limits.perSeat {
		t.failed(replayLimit)
		return nil
	}
	for {
		used := w.s.used.Load()
		if used+arenaReplayIndexBytes > int64(w.s.limits.total) {
			t.failed(replayLimit)
			return nil
		}
		if w.s.used.CompareAndSwap(used, used+arenaReplayIndexBytes) {
			break
		}
	}
	a := &replayAssembly{size: arenaReplayIndexBytes, codec: deltaScratch{motion: true, packedMotion: true, packedCells: true},
		arena: &arenaReplayAssembler{manifest: arenaReplayManifest{Times: make([]int, 0, arenaReplayMaxFrames), Chapters: make([]arenaReplayChapter, 0, 5)}}}
	for _, p := range t.players {
		a.arena.manifest.Players = append(a.arena.manifest.Players, arenaReplayPlayer{ID: p.ID, Name: p.Name})
	}
	w.active[t] = a
	return a
}

func (w *replayWorker) writeArena(j replayJob) {
	t, m, g := j.track, j.arena, j.state
	if t.cause.Load() != 0 {
		w.drop(t)
		return
	}
	fail := func(c replayCause) { t.failed(c); w.drop(t) }
	a := w.active[t]
	if a == nil {
		if g == nil || g.Tick != 0 || m.fight != 1 || m.at != 0 || j.final {
			fail(replayInvalid)
			return
		}
		a = newArenaReplayAssembly(w, t)
		if a == nil {
			return
		}
	}
	b := a.arena
	if a.total >= arenaReplayMaxFrames || m.at > arenaReplayMaxMS || m.at > 100*w.s.limits.ticks {
		fail(replayLimit)
		return
	}
	if m.at < b.at || m.fight < 1 || m.fight > 3 || m.round != t.round+uint64(m.fight-1) || (m.kind == "result") != j.final {
		fail(replayInvalid)
		return
	}
	var f replayFrame
	var before, after bool
	if g != nil {
		start := m.fight == b.fight+1
		stop := m.kind == "stopped" || m.kind == "finish"
		if m.kind != "" && !stop || j.final || g.Over != (m.kind == "finish") || g.Tick > 500 || g.Tick < 0 {
			fail(replayInvalid)
			return
		}
		if start {
			if g.Tick != 0 || stop || (b.phase != "" && (b.phase != "pick-end" || b.at != m.at)) {
				fail(replayInvalid)
				return
			}
			b.fight, b.phase, b.start = m.fight, "fight", m.at
			b.manifest.Chapters = append(b.manifest.Chapters, arenaReplayChapter{Kind: "fight", Fight: m.fight, Frame: a.total, Wins: m.wins})
			before = true
		} else if m.fight != b.fight || b.phase != "fight" || m.at != b.start+100*g.Tick ||
			(!stop && g.Tick != b.tick+replaySampleTicks) || (stop && (g.Tick < b.tick || g.Tick > b.tick+replaySampleTicks)) {
			fail(replayInvalid)
			return
		}
		if before && !w.flush(a) {
			fail(replayLimit)
			return
		}
		s := snapshot{You: t.you, Round: m.round, Phase: "game", Config: t.config, Players: t.players, Game: g}
		if g.Over {
			s.Phase = "over"
		}
		f.Full = &s
		if stop {
			f.Arena = &arenaReplayMark{Kind: m.kind, Fight: m.fight, Wins: &m.wins}
			b.manifest.Chapters[len(b.manifest.Chapters)-1].End = a.total
			b.phase = m.kind
			after = true
		} else if a.count > 0 {
			patch, ok := a.codec.build(a.old, s, uint64(a.count))
			if !ok {
				fail(replayInvalid)
				return
			}
			f.Full, f.Delta = nil, patch
		}
		b.tick = g.Tick
		a.old = s
	} else {
		if m.fight != b.fight {
			fail(replayInvalid)
			return
		}
		f.Arena = &arenaReplayMark{Kind: m.kind, Fight: m.fight, Wins: &m.wins}
		switch m.kind {
		case "pick":
			if b.phase != "finish" || m.at != b.at || m.draft != "keep" || b.fight >= 3 {
				fail(replayInvalid)
				return
			}
			b.phase, b.start, b.draft = "pick", m.at, m.draft
			b.manifest.Chapters = append(b.manifest.Chapters, arenaReplayChapter{Kind: "pick", Fight: m.fight, Frame: a.total, Wins: m.wins})
		case "choice", "pick-end":
			deadline := b.start + int(skirmishPickTime.Milliseconds())
			if b.phase != "pick" || m.at > deadline || (m.kind == "choice" && (m.at >= deadline || m.draft == b.draft)) {
				fail(replayInvalid)
				return
			}
			b.draft = m.draft
			if m.kind == "pick-end" {
				b.manifest.Chapters[len(b.manifest.Chapters)-1].End = a.total
				b.phase = m.kind
				after = true
			}
		case "result":
			if (b.phase != "finish" && b.phase != "stopped" && b.phase != "pick-end") || m.at != b.at || m.reason == "" {
				fail(replayInvalid)
				return
			}
			b.manifest.Wins = m.wins
			after = true
		default:
			fail(replayInvalid)
			return
		}
		if m.kind != "result" {
			if _, ok := m.roster.Swap(m.draft); !ok {
				fail(replayInvalid)
				return
			}
			f.Arena.Roster, f.Arena.Draft = &m.roster, m.draft
		}
	}
	if !w.appendFrame(a, f) {
		fail(replayLimit)
		return
	}
	b.manifest.Times = append(b.manifest.Times, m.at)
	b.at = m.at
	a.total++
	a.count++
	if (after || a.count >= replayBlockFrames) && !w.flush(a) {
		fail(replayLimit)
		return
	}
	if j.final {
		b.manifest.DurationMS = m.at
		out := &replayArchive{manifest: replayManifest{Version: 2, Blocks: a.index, Arena: &b.manifest,
			replaySummary: replaySummary{Round: t.round, Config: t.config, You: t.you, Ticks: m.at / 100, Frames: a.total, Winner: m.winner, Reason: m.reason, Kind: sim.SkirmishObjective}},
			packed: a.blocks, size: a.size}
		delete(w.active, t)
		t.sealed.Store(out)
		if t.cause.Load() != 0 {
			t.discard()
		}
	}
}

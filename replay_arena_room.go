package main

import "time"

// All arena state here belongs to the existing hub lock. Jobs contain only
// immutable personal projections or short owner-only notes passed to the
// existing background encoder. No recording data enters the live wire.
func (r *room) openArenaReplay() {
	s := r.skirmish
	s.replayTick, s.replayClosed = -1, false
	if s.fight == 1 {
		s.replayRound = r.round
		if r.game != nil {
			r.startReplay()
		}
	}
}

func (r *room) recordArenaSample() bool {
	s := r.skirmish
	if r.replay == nil || s == nil || r.phase != "game" || r.game == nil || s.replayClosed ||
		r.stepCount == s.replayTick || r.stepCount%replaySampleTicks != 0 {
		return false
	}
	s.replayTick = r.stepCount
	return true
}

func (r *room) recordArenaView(p *seat, live snapshot, boundary string) {
	t, s := p.replayOpen, r.skirmish
	if t == nil || s == nil || t.round != s.replayRound || t.cause.Load() != 0 {
		return
	}
	v := live.Game
	if v == nil || p.disposition == "watching" {
		personal := r.game.View(p.player.ID)
		v = &personal
	}
	r.replay.offer(replayJob{track: t, state: v, arena: arenaReplayMoment{
		at: s.replayAt + 100*v.Tick, round: r.round, fight: s.fight, kind: boundary, wins: s.wins,
	}})
}

// Must precede the old r.game reset: later publish may already see the next
// phase. An explicit surrender keeps the last game's honest Over value.
func (r *room) recordArenaBoundary(boundary string) {
	s := r.skirmish
	if s.replayClosed || r.game == nil {
		return
	}
	if r.replay != nil {
		for _, p := range r.seats {
			if p != nil && !p.left {
				r.recordArenaView(p, snapshot{}, boundary)
			}
		}
	}
	s.replayAt += 100 * r.stepCount
	s.replayClosed = true
}

func (s *skirmishSeries) pickElapsed(now time.Time) int {
	return min(int(skirmishPickTime.Milliseconds()), max(0, int(now.Sub(s.deadline.Add(-skirmishPickTime)).Milliseconds())))
}

func (r *room) recordOwnArenaPick(p *seat, kind string, elapsed int) {
	t, s := p.replayOpen, r.skirmish
	if t == nil || t.round != s.replayRound || t.cause.Load() != 0 || p.left {
		return
	}
	i := s.position(p.player.ID)
	if i < 0 || s.departed[i] {
		return
	}
	// The queue entry contains no pointer into the live series and no other
	// drafts. A click by a different player does not enqueue anything here.
	r.replay.offer(replayJob{track: t, arena: arenaReplayMoment{at: s.replayAt + elapsed,
		round: r.round, fight: s.fight, kind: kind, wins: s.wins, roster: s.rosters[i], draft: s.draft[i]}})
}

func (r *room) recordArenaPicks(kind string, elapsed int) {
	if r.replay != nil {
		for _, p := range r.seats {
			if p != nil {
				r.recordOwnArenaPick(p, kind, elapsed)
			}
		}
	}
}

func (r *room) sealArenaReplay(now time.Time) {
	s := r.skirmish
	if r.phase == "game" && !s.replayClosed && r.game != nil {
		r.recordArenaBoundary("stopped")
	} else if r.phase == skirmishPickPhase {
		elapsed := s.pickElapsed(now)
		r.recordArenaPicks("pick-end", elapsed)
		s.replayAt += elapsed
	}
	if r.replay == nil {
		return
	}
	for _, p := range r.seats {
		if p == nil || p.left || p.replayOpen == nil || p.replayOpen.round != s.replayRound {
			continue
		}
		t := p.replayOpen
		r.replay.offer(replayJob{track: t, final: true, arena: arenaReplayMoment{kind: "result", round: r.round,
			at: s.replayAt, fight: s.fight, wins: s.wins, winner: s.winner, reason: s.reason}})
		p.reapReplays()
		p.replayOpen = nil
		p.replayLatest = t
		if t.cause.Load() == 0 {
			p.replaySealing = append(p.replaySealing, t)
		}
	}
}

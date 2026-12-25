package main

import (
	"slices"

	"contour/sim"
)

func (p *seat) reapReplays() {
	keep := p.replaySealing[:0]
	for _, track := range p.replaySealing {
		if track.cause.Load() != 0 {
			continue
		}
		if track.sealed.Load() == nil {
			keep = append(keep, track)
			continue
		}
		p.replaySaved = append(p.replaySaved, track)
	}
	clear(p.replaySealing[len(keep):])
	p.replaySealing = keep
	slices.SortFunc(p.replaySaved, func(a, b *replayTrack) int {
		if a.round < b.round {
			return -1
		}
		if a.round > b.round {
			return 1
		}
		return 0
	})
	for len(p.replaySaved) > replaySavedCount {
		p.replaySaved[0].discard()
		p.replaySaved[0] = nil
		p.replaySaved = p.replaySaved[1:]
	}
}

func (p *seat) forgetReplays() {
	if p.replayOpen != nil {
		p.replayOpen.discard()
		p.replayOpen = nil
	}
	if p.replayLatest != nil {
		p.replayLatest.discard()
		p.replayLatest = nil
	}
	for _, t := range p.replaySaved {
		t.discard()
	}
	for _, t := range p.replaySealing {
		t.discard()
	}
	p.replaySaved, p.replaySealing = nil, nil
}

func (r *room) startReplay() {
	if r.replay == nil {
		return
	}
	r.replayLast = -1
	roster := r.players()
	// Membership/factions/team are frozen for replay. Connection status is
	// not historical gameplay, and neither credentials nor code are stored.
	for i := range roster {
		roster[i].Connected = true
		roster[i].Ready = false
	}
	for _, p := range r.seats {
		if p == nil || p.player.Bot || p.left {
			continue
		}
		p.reapReplays()
		t := &replayTrack{store: r.replay, round: r.round, config: r.config, you: p.player.ID, players: roster}
		if len(p.replaySealing) >= replaySealCount {
			t.failed(replayBusy)
		}
		p.replayOpen = t
	}
}

func (r *room) replayFrame() (capture, final bool) {
	if r.replay == nil || r.skirmish != nil || r.game == nil {
		return false, false
	}
	for _, p := range r.seats {
		if p == nil || p.replayOpen == nil {
			continue
		}
		if r.phase == "over" && r.game.Ended() {
			return true, true
		}
		if r.phase == "game" && r.stepCount%replaySampleTicks == 0 && r.replayLast != r.stepCount {
			r.replayLast = r.stepCount
			return true, false
		}
		break
	}
	return false, false
}

func (r *room) recordReplay(p *seat, live snapshot, final bool) {
	t := p.replayOpen
	if t == nil {
		return
	}
	if t.cause.Load() == 0 {
		if r.stepCount > r.replay.limits.ticks {
			t.failed(replayLimit)
		} else {
			var v *sim.State
			if live.Game != nil && p.disposition != "watching" {
				v = live.Game
			} else {
				// Even a disconnected, waiting or full-map FFA observer's
				// recording stays the original seat, not the spectator feed.
				personal := r.game.View(p.player.ID)
				v = &personal
			}
			r.replay.offer(replayJob{track: t, state: v, final: final})
		}
	}
	if final {
		p.reapReplays()
		p.replayOpen = nil
		p.replayLatest = t
		if t.cause.Load() == 0 {
			p.replaySealing = append(p.replaySealing, t)
		}
	}
}

func (h *hub) lookupReplay(token string, round uint64) (replayIndex, *replayArchive, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	p := h.sessions[token]
	if p == nil || p.left || p.room.at(p.player.ID) != p {
		return replayIndex{}, nil, noSession()
	}
	r := p.room
	if r.phase != "over" && r.phase != "lobby" {
		return replayIndex{}, nil, issue(404, "Повторы можно посмотреть из лобби или после окончания матча.")
	}
	p.reapReplays()
	if round != 0 {
		for _, t := range p.replaySaved {
			if t.round == round {
				if a := t.sealed.Load(); a != nil {
					return replayIndex{}, a, nil
				}
			}
		}
		if t := p.replayLatest; t != nil && t.round == round && t.cause.Load() == 0 {
			return replayIndex{}, nil, issue(409, "Повтор готовится. Подождите немного.")
		}
		return replayIndex{}, nil, issue(404, "Этого повтора нет среди ваших сохранённых матчей.")
	}
	out := replayIndex{Version: 1, Recent: []replaySummary{}}
	for i := len(p.replaySaved) - 1; i >= 0; i-- {
		if a := p.replaySaved[i].sealed.Load(); a != nil {
			out.Recent = append(out.Recent, a.manifest.replaySummary)
		}
	}
	if r.phase == "over" {
		out.Round = r.round
		if r.skirmish != nil {
			out.Round = r.skirmish.replayRound
		}
		if t := p.replayLatest; t != nil && t.round == out.Round {
			if t.sealed.Load() != nil {
				out.Status = "ready"
			} else if cause := replayCause(t.cause.Load()); cause != replayOK {
				out.Status, out.Message = "unavailable", cause.explain()
			} else {
				out.Status, out.Message = "pending", "Повтор готовится."
			}
		} else {
			out.Status, out.Message = "unavailable", "Повтор этого матча не сохранён."
		}
	}
	return out, nil, nil
}

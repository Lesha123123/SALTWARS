package main

import (
	"math/bits"
	"time"
)

// The room owns the pause, not the simulation or a browser tab. Votes and
// generations are deliberately not included in game state/replay records.
type lanPause struct {
	paused   bool
	eligible uint16
	votes    uint16
	rev      uint64
}

type pauseView struct {
	Paused   bool   `json:"paused"`
	Eligible bool   `json:"eligible"`
	Voted    bool   `json:"voted"`
	Votes    int    `json:"votes"`
	Required int    `json:"required"`
	Rev      uint64 `json:"rev"`
}

func pauseRequired(n int) int {
	if n < 0 || n > maxPlayers {
		return 0
	}
	return [...]int{0, 1, 2, 2, 3, 4, 5, 6, 6}[n]
}

func (r *room) pauseAllowed() bool {
	return r.phase == "game" && r.game != nil && !r.game.Ended() && r.skirmish == nil &&
		(r.config.Objective == "elimination" || r.config.Objective == "control")
}

// A warm lobby seat, bot, defeated player or offline client never votes.
// A real seat may have multiple feeds, but its identity supplies one bit.
func (r *room) syncPausePresence() bool {
	if !r.pauseAllowed() {
		return false
	}
	var eligible uint16
	for _, p := range r.seats {
		if p != nil && !p.player.Bot && !p.left && p.online && len(p.feeds) != 0 && !r.game.IsOut(p.player.ID) {
			eligible |= 1 << p.player.ID
		}
	}
	if eligible == r.pause.eligible {
		return false
	}
	r.pause.eligible = eligible
	r.pause.votes &= eligible
	// A changed electorate invalidates in-flight packets. Surviving votes
	// remain; even if their number now meets the smaller threshold, a fresh
	// manual confirmation with this revision is required to switch phase.
	r.pause.rev++
	return true
}

func (r *room) pauseFor(id int) *pauseView {
	if !r.pauseAllowed() {
		return nil
	}
	bit := uint16(1 << id)
	return &pauseView{Paused: r.pause.paused, Eligible: r.pause.eligible&bit != 0,
		Voted: r.pause.votes&bit != 0, Votes: bits.OnesCount16(r.pause.votes),
		Required: pauseRequired(bits.OnesCount16(r.pause.eligible)), Rev: r.pause.rev}
}

func (h *hub) pauseVote(p *seat, cmd wireCommand, now time.Time, round *uint64) error {
	r := p.room
	if !r.pauseAllowed() {
		return issue(409, "Голосование доступно только в текущем матче.")
	}
	if round == nil || cmd.PauseRev == nil || (cmd.Kind != "pause" && cmd.Kind != "resume") {
		return issue(400, "Не удалось принять голос. Нажмите кнопку голосования снова.")
	}
	// Expired leases are ineligible even if this request preceded the next
	// scheduled simulation step. Publish changes, including rejected votes.
	presenceChanged := h.presence(r, now)
	if r.syncPausePresence() || presenceChanged {
		r.publish()
	}
	bit := uint16(1 << p.player.ID)
	if r.pause.eligible&bit == 0 {
		return issue(403, "Голосуют только подключённые игроки, которые продолжают матч.")
	}
	if *cmd.PauseRev != r.pause.rev || (cmd.Kind == "resume") != r.pause.paused {
		return issue(409, "Голосование изменилось. Нажмите кнопку ещё раз.")
	}
	before := r.pause.votes
	r.pause.votes |= bit
	required := pauseRequired(bits.OnesCount16(r.pause.eligible))
	if required > 0 && bits.OnesCount16(r.pause.votes) >= required {
		r.pause.paused = !r.pause.paused
		r.pause.votes = 0
		r.pause.rev++
	} else if before == r.pause.votes {
		return nil // a retry from another tab does not count twice
	}
	r.publish() // deliver even though the simulation tick did not change
	return nil
}

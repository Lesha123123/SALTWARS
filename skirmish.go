package main

import (
	"contour/sim"
	"time"
)

const (
	skirmishPickPhase  = "skirmish-pick"
	skirmishPickTime   = 20 * time.Second
	skirmishFightLimit = 3
)

type skirmishFightResult struct {
	Fight      int    `json:"fight"`
	Winner     int    `json:"winner"`
	WinnerTeam int    `json:"winnerTeam,omitempty"`
	Reason     string `json:"reason"`
	Tick       int    `json:"tick"`
}

type skirmishView struct {
	Fight       int                   `json:"fight"`
	PhaseRev    uint64                `json:"phaseRev"`
	Seats       [2]int                `json:"seats"`
	Wins        [2]int                `json:"wins"`
	Teams       *[2][2]int            `json:"teams,omitempty"`
	History     []skirmishFightResult `json:"history"`
	Winner      int                   `json:"winner,omitempty"`
	WinnerTeam  int                   `json:"winnerTeam,omitempty"`
	Reason      string                `json:"reason,omitempty"`
	Roster      *sim.ArenaRoster      `json:"roster,omitempty"`
	Draft       string                `json:"draft,omitempty"`
	DraftRev    uint64                `json:"draftRev,omitempty"`
	RemainingMS *int64                `json:"remainingMs,omitempty"`
}

type skirmishSeries struct {
	fight                int
	rev                  uint64
	seed                 int64
	players              [4]sim.Player
	parties              *[2][2]int
	departed             [4]bool
	wins                 [2]int
	rosters              [4]sim.ArenaRoster
	draft                [4]string
	draftRev             [4]uint64
	results              []skirmishFightResult
	now, deadline        time.Time
	winner               int
	reason               string
	replayRound          uint64
	replayAt, replayTick int
	replayClosed         bool
}

func (s *skirmishSeries) position(id int) int {
	if id <= 0 {
		return -1
	}
	for i, p := range s.players {
		if p.ID == id {
			return i
		}
	}
	return -1
}

func (r *room) skirmishView(id int) *skirmishView {
	s := r.skirmish
	if s == nil {
		return nil
	}
	v := &skirmishView{Fight: s.fight, PhaseRev: s.rev, Seats: [2]int{s.players[0].ID, s.players[1].ID},
		Wins: s.wins, History: append([]skirmishFightResult{}, s.results...), Winner: s.winner, Reason: s.reason}
	if s.parties != nil {
		teams := *s.parties
		v.Teams, v.Winner, v.WinnerTeam = &teams, 0, s.winner
	}
	if r.phase == skirmishPickPhase {
		remaining := max(int64(0), s.deadline.Sub(s.now).Milliseconds())
		v.RemainingMS = &remaining
		if i := s.position(id); i >= 0 && !s.departed[i] {
			copy := s.rosters[i]
			v.Roster = &copy
			v.Draft = s.draft[i]
			v.DraftRev = s.draftRev[i]
		}
	}
	return v
}

func (h *hub) startSkirmish(r *room, players []sim.Player) error {
	if r.isTeamArena() {
		return h.startTeamArena(r, players)
	}
	if r.config.Map != sim.SkirmishArena || r.config.Mode != "ffa" || r.config.Minutes != 0 || len(players) != 2 || players[0].Bot || players[1].Bot {
		return issue(409, "Для Стычки нужны ровно два игрока, без ботов.")
	}
	r.skirmish = &skirmishSeries{seed: randomSeed(), players: [4]sim.Player{players[0], players[1]},
		rosters: [4]sim.ArenaRoster{sim.FirstArenaRoster(), sim.FirstArenaRoster()}}
	r.openArenaFight()
	if r.game == nil {
		r.skirmish = nil
		return issue(409, "Не удалось открыть арену Стычки.")
	}
	r.clearReady()
	return nil
}

func (r *room) openArenaFight() {
	s := r.skirmish
	s.fight++
	s.rev++
	if s.parties != nil {
		r.game = sim.NewTeamArenaFight(s.players, s.rosters, s.departed, s.seed, s.fight)
	} else {
		r.game = sim.NewArenaFight([2]sim.Player(s.players[:2]), [2]sim.ArenaRoster(s.rosters[:2]), s.seed, s.fight)
	}
	r.phase = "game"
	r.round++
	r.stepCount = 0
	r.startReport()
	r.openArenaReplay()
	r.resetPerspectives(true)
}

func (r *room) finishArenaSeries(winner int, reason string, now time.Time) {
	s := r.skirmish
	s.rev++
	r.finishReport(false)
	s.winner, s.reason = winner, reason
	r.sealArenaReplay(now)
	r.phase = "over"
	r.game = nil
	r.resetPerspectives(true)
}

func (r *room) recordArenaFight(now time.Time) bool {
	winner, reason, tick := r.game.ArenaOutcome()
	if reason == "" {
		return false
	}
	s := r.skirmish
	r.finishReport(true)
	result := skirmishFightResult{Fight: s.fight, Winner: winner, Reason: reason, Tick: tick}
	victors := [2]int{s.players[0].ID, s.players[1].ID}
	if s.parties != nil {
		victors = [2]int{1, 2}
		result.Winner, result.WinnerTeam = 0, winner
		if winner > 0 {
			s.wins[winner-1]++
		}
	} else if pos := s.position(winner); pos >= 0 {
		s.wins[pos]++
	}
	s.results = append(s.results, result)
	r.recordArenaBoundary("finish")
	remaining := skirmishFightLimit - s.fight
	switch {
	case s.wins[0] > s.wins[1]+remaining:
		r.finishArenaSeries(victors[0], "series", now)
	case s.wins[1] > s.wins[0]+remaining:
		r.finishArenaSeries(victors[1], "series", now)
	case remaining == 0:
		r.finishArenaSeries(0, "series_draw", now)
	default:
		s.rev++
		s.now, s.deadline = now, now.Add(skirmishPickTime)
		for i := range s.draft {
			if s.players[i].ID == 0 || s.departed[i] {
				continue
			}
			s.draft[i] = "keep"
			s.draftRev[i] = 1
		}
		r.recordArenaPicks("pick", 0)
		r.game = nil
		r.phase = skirmishPickPhase
		r.resetPerspectives(true)
	}
	return true
}

func (r *room) advanceArenaPick(now time.Time) bool {
	s := r.skirmish
	if now.After(s.now) {
		s.now = now
	}
	if now.Before(s.deadline) {
		return false
	}
	r.recordArenaPicks("pick-end", int(skirmishPickTime.Milliseconds()))
	s.replayAt += int(skirmishPickTime.Milliseconds())
	for i, draft := range s.draft {
		s.rosters[i], _ = s.rosters[i].Swap(draft)
	}
	r.openArenaFight()
	return true
}

func (h *hub) arenaCommand(p *seat, c wireCommand, now time.Time, clientRound *uint64) error {
	r := p.room
	s := r.skirmish
	if clientRound == nil || *clientRound != r.round || c.Fight == nil || *c.Fight != s.fight ||
		c.SkirmishRev == nil || *c.SkirmishRev != s.rev || s.position(p.player.ID) < 0 || !p.online {
		return issue(409, "Этап Стычки изменился. Дождитесь нового снимка.")
	}
	if c.Op == "resign" {
		if s.parties != nil {
			return issue(409, "Выход снимает только ваше звено. Нажмите «Выйти из серии».")
		}
		r.finishArenaSeries(s.players[1-s.position(p.player.ID)].ID, "resigned", now)
		r.publish()
		return nil
	}
	if r.phase == skirmishPickPhase {
		if c.Op != "skirmish-pick" || !now.Before(s.deadline) {
			return issue(409, "В паузе можно только выбрать состав до начала боя.")
		}
		i := s.position(p.player.ID)
		if c.DraftRev == nil || *c.DraftRev != s.draftRev[i] {
			return issue(409, "Выбор уже изменился. Дождитесь подтверждения.")
		}
		if _, ok := s.rosters[i].Swap(c.Kind); !ok || len(c.IDs) > 0 || c.X != nil || c.Y != nil || c.Target != 0 || c.Append {
			return issue(400, "Выберите один из предложенных вариантов состава.")
		}
		if s.draft[i] == c.Kind {
			return nil
		}
		s.draft[i] = c.Kind
		s.draftRev[i]++
		r.recordOwnArenaPick(p, "choice", s.pickElapsed(now))
		p.viewRev++
		// No also-publish to the other seat: even traffic timing must
		// not announce that a private draft was changed.
		v := r.forPlayer(p.player.ID, r.players())
		for f := range p.feeds {
			putLatest(f, v)
		}
		return nil
	}
	if c.Op == "skirmish-pick" || c.DraftRev != nil {
		return issue(409, "В бою состав изменить нельзя.")
	}
	a, err := gameCommand(c)
	if err != nil {
		return err
	}
	if err = r.game.Command(p.player.ID, a); err != nil {
		return issue(409, err.Error())
	}
	return nil
}

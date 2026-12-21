package main

import (
	"contour/sim"
	"strconv"
	"time"
)

func (r *room) isTeamArena() bool {
	return r.config.Objective == sim.SkirmishObjective && r.config.Map == sim.SkirmishTeamArena
}

func (r *room) setArenaTeam(id int) {
	var n [3]int
	for _, p := range r.seats {
		if p != nil && p.player.ID != id {
			n[r.arenaTeams[p.player.ID]]++
		}
	}
	r.arenaTeams[id] = 1
	if n[1] > n[2] {
		r.arenaTeams[id] = 2
	}
}

func (r *room) swapArenaTeams(a, b *seat) error {
	if a == nil || b == nil {
		return issue(409, "Для обмена нужны два участника из разных команд.")
	}
	i, j := a.player.ID, b.player.ID
	if r.arenaTeams[i] == r.arenaTeams[j] || r.arenaTeams[i] == 0 || r.arenaTeams[j] == 0 {
		return issue(409, "Для обмена нужны два участника из разных команд.")
	}
	r.arenaTeams[i], r.arenaTeams[j] = r.arenaTeams[j], r.arenaTeams[i]
	a.clearReady()
	b.clearReady()
	return nil
}

// Fill only missing seats of this lobby. Existing online humans/bots are left
// intact, and a disconnected human still owns their occupied place.
func (r *room) fillArenaBots() error {
	if !r.isTeamArena() || r.phase != "lobby" {
		return issue(409, "Заполнить места ботами можно только в лобби Стычки 2×2.")
	}
	var free [maxPlayers]int
	var counts [3]int
	humans, occupied, n := 0, 0, 0
	for index, p := range r.seats {
		if p == nil {
			free[n] = index + 1
			n++
			continue
		}
		t := r.arenaTeams[p.player.ID]
		if t < 1 || t > 2 || counts[t] >= 2 || p.player.Bot != p.arenaBot {
			return issue(409, "На арене нужны две команды по два места.")
		}
		if !p.online || p.left {
			return issue(409, "Ждём восстановления связи с игроком. Занятое место не заменяется ботом.")
		}
		if !p.player.Bot {
			humans++
		}
		counts[t]++
		occupied++
	}
	if humans == 0 || occupied >= 4 || n < 4-occupied {
		return issue(409, "На арене нет свободных мест для ботов.")
	}
	for _, id := range free[:4-occupied] {
		r.seats[id-1] = &seat{room: r, online: true, arenaBot: true,
			player: sim.Player{ID: id, Name: "Бот " + strconv.Itoa(id), Bot: true}}
		r.setArenaTeam(id)
	}
	return nil
}

func (r *room) clearArenaBots() {
	for i, p := range r.seats {
		if p != nil && p.arenaBot {
			r.seats[i] = nil
			r.arenaTeams[i+1] = 0
		}
	}
}

func (h *hub) startTeamArena(r *room, players []sim.Player) error {
	if r.config.Mode != "teams" || r.config.Minutes != 0 || len(players) != 4 {
		return issue(409, "Для командной Стычки нужны две команды по два игрока.")
	}
	s := &skirmishSeries{seed: randomSeed(), parties: new([2][2]int)}
	var counts [3]int
	humans := 0
	for i, p := range players {
		t := r.arenaTeams[p.ID]
		if t < 1 || t > 2 || counts[t] >= 2 || p.Bot && (r.at(p.ID) == nil || !r.at(p.ID).arenaBot) {
			return issue(409, "Для командной Стычки нужны две команды по два игрока.")
		}
		if !p.Bot {
			humans++
		}
		p.Team = t
		s.parties[t-1][counts[t]] = p.ID
		counts[t]++
		s.players[i] = p
		s.rosters[i] = sim.FirstArenaRoster()
	}
	if humans == 0 {
		return issue(409, "На арене нужен хотя бы один игрок.")
	}
	r.skirmish = s
	r.openArenaFight()
	if r.game == nil {
		r.skirmish = nil
		return issue(409, "Не удалось открыть командную арену.")
	}
	r.clearReady()
	return nil
}

func (r *room) departTeamArena(id int, now time.Time) {
	s := r.skirmish
	i := s.position(id)
	if i < 0 || s.departed[i] {
		return
	}
	s.departed[i] = true
	s.draft[i] = ""
	t := s.players[i].Team
	allGone := true
	for j, p := range s.players {
		if p.Team == t && !s.departed[j] {
			allGone = false
			break
		}
	}
	if allGone {
		r.finishArenaSeries(3-t, "team-left", now)
		return
	}
	if r.phase == "game" {
		r.game.RemoveTeamArenaSquad(id)
		r.recordArenaFight(now)
	}
}

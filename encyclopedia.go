package main

import (
	"contour/sim"
	"time"
)

const encyclopediaPath = "/api/encyclopedia"

func encyclopediaData() sim.EncyclopediaDocument {
	data := sim.Encyclopedia(appVersion)
	for i := range data.Modes {
		m := &data.Modes[i]
		if m.ID != sim.SkirmishArena && m.ID != sim.SkirmishTeamArena {
			continue
		}
		m.Stats["fightLimit"] = skirmishFightLimit
		m.Stats["pickTime"] = skirmishPickTime / time.Second
		m.Mechanics = append(m.Mechanics, sim.EncyclopediaText{
			Title:  "Серия и личный выбор",
			Desc:   "За победу в бою начисляется одно очко; за ничью — нет. Серия заканчивается на лимите боёв или раньше, если отставание уже не отыграть. Между боями можно сохранить состав или заменить бойца в одной из двух позиций, разведывательной либо линейной. Выбор закрыт даже для союзника. По умолчанию состав сохраняется.",
			Source: "skirmish.go · sim/skirmish.go",
		})
	}
	return data
}

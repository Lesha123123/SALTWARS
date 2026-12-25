package main

import "contour/sim"

// Includes bots and disconnected seats held for reconnection. These helpers
// are called under the hub mutex, so simultaneous claims cannot both win.
func (r *room) colorTaken(color string, exceptID int) bool {
	for _, p := range r.seats {
		if p != nil && p.player.ID != exceptID && p.player.Color == color {
			return true
		}
	}
	return false
}

func (r *room) nextPlayerColor(id int) string {
	palette := sim.PlayerPalette()
	if id >= 1 && id <= len(palette) && !r.colorTaken(palette[id-1].Hex, id) {
		return palette[id-1].Hex
	}
	for _, c := range palette {
		if !r.colorTaken(c.Hex, id) {
			return c.Hex
		}
	}
	// Eight seats, ten swatches: unreachable for a vacant ordinary seat.
	return ""
}

package sim

import "fmt"

const markAckTicks = 8 * Hz

// One bounded record per human author. The ordinary event retention is
// shorter and must never be confused with the eligibility window.
type tacticalMark struct {
	tick, until int
	answered    uint16
}

func (g *Game) sendMark(p *playerState, label, kind string, at vec, team uint16) {
	p.lastTactical = tacticalMark{}
	meta := Event{}
	if g.mode == "teams" && !p.Bot {
		// Even a plain mark replaces the previous tactical one. Give the
		// same team just the author seat so stale buttons can disappear.
		meta.SignalSeat = p.ID
		if kind != "" {
			p.lastTactical = tacticalMark{tick: g.tick, until: g.tick + markAckTicks}
			meta.SignalUntil = p.lastTactical.until
		}
	}
	g.emitReport("ping", p.Name+": "+label, at, 0, 0, team, meta)
}

func (g *Game) acknowledgeMark(p *playerState, c Command) error {
	if c.Count != 0 || c.Kind != "" || c.Append || c.X != 0 || c.Y != 0 || len(c.IDs) != 0 ||
		c.Target < 1 || c.Target > 8 || c.SignalTick < 0 || g.mode != "teams" || p.Bot || p.out {
		return fmt.Errorf("Подтверждать можно только метку союзника в командном матче")
	}
	author := g.byPlayer[c.Target]
	if author == nil || author.ID == p.ID || author.Team != p.Team || author.Bot || author.out {
		return fmt.Errorf("Подтверждать можно только метку союзника в командном матче")
	}
	m := &author.lastTactical
	if m.until == 0 || m.tick != c.SignalTick || g.tick >= m.until {
		return fmt.Errorf("Эта метка уже не действует")
	}
	bit := uint16(1 << p.ID)
	if m.answered&bit != 0 {
		return fmt.Errorf("Вы уже подтвердили эту метку")
	}
	m.answered |= bit
	for i := range p.events {
		e := &p.events[i]
		if e.Kind == "ping" && e.SignalSeat == author.ID && e.Tick == m.tick {
			e.SignalAck = p.ID
			break
		}
	}
	// The receipt goes only to the same team's author. This event has no
	// physical in-world position, target, actor or event ID from another seat.
	g.emitReport("ping-ack", "", vec{}, 0, 0, 1<<author.ID,
		Event{SignalSeat: author.ID, SignalTick: m.tick, SignalAck: p.ID})
	return nil
}

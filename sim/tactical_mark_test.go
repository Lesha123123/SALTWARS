package sim

import (
	"reflect"
	"testing"
)

func TestTacticalMarkPrivateReceiptAfterEventRetention(t *testing.T) {
	g := signalTestGame("teams")
	mark := Command{Op: "ping", Kind: "attack", X: 25.5, Y: 29.5}
	approved(t, g, 1, mark)
	origin, seen := g.View(1).Events[0], g.View(2).Events[0]
	if origin.SignalSeat != 1 || seen.SignalUntil != 80 || seen.Tick != 0 || seen.SignalAck != 0 {
		t.Fatalf("bad event metadata at tick zero: %+v", seen)
	}
	for range viewReportTicks + 4 {
		g.Step()
	}
	for _, e := range g.View(2).Events {
		if e.Kind == "ping" {
			t.Fatal("ordinary event window unexpectedly grew")
		}
	}
	before := [3]State{g.View(2), g.View(3), g.View(4)}
	for _, seat := range []int{1, 3, 4} {
		if g.Command(seat, Command{Op: "ping-ack", Target: 1, SignalTick: 0}) == nil {
			t.Fatalf("invalid receipt accepted from %d", seat)
		}
	}
	approved(t, g, 2, Command{Op: "ping-ack", Target: 1, SignalTick: 0})
	var got Event
	for _, e := range g.View(1).Events {
		if e.Kind == "ping-ack" {
			got = e
			break
		}
	}
	if got.SignalSeat != 1 || got.SignalTick != 0 || got.SignalAck != 2 || got.X != 0 || got.Y != 0 || got.Target != 0 || got.From != 0 || got.Text != "" {
		t.Fatalf("bad private receipt %+v", got)
	}
	for i, v := range before {
		if !reflect.DeepEqual(g.View(2+i), v) {
			t.Fatalf("extra event or activity visible to seat %d", 2+i)
		}
	}
	after := g.View(1)
	if g.Command(2, Command{Op: "ping-ack", Target: 1}) == nil || !reflect.DeepEqual(g.View(1), after) {
		t.Fatal("duplicate acceptance emitted another event")
	}
}

func TestTacticalMarkExpiryReplacementAndSeatEligibility(t *testing.T) {
	ack := Command{Op: "ping-ack", Target: 1, SignalTick: 0}
	send := func(kind string) Command { return Command{Op: "ping", Kind: kind, X: 26.5, Y: 28.5} }
	for _, caseName := range []string{"before-deadline", "exact-deadline", "replacement", "plain-replacement", "author-out", "recipient-out", "recipient-bot", "author-bot", "ffa"} {
		t.Run(caseName, func(t *testing.T) {
			mode := "teams"
			if caseName == "ffa" {
				mode = "ffa"
			}
			g := signalTestGame(mode)
			if caseName == "author-bot" {
				g.byPlayer[1].Bot = true
			}
			if caseName == "recipient-bot" {
				g.byPlayer[2].Bot = true
			}
			approved(t, g, 1, send("defend"))
			switch caseName {
			case "before-deadline":
				g.tick = markAckTicks - 1
			case "exact-deadline":
				g.tick = markAckTicks
			case "replacement":
				g.tick = 18
				approved(t, g, 1, send("help"))
			case "plain-replacement":
				g.tick = 18
				approved(t, g, 1, send(""))
			case "author-out":
				g.byPlayer[1].out = true
			case "recipient-out":
				g.byPlayer[2].out = true
			}
			err := g.Command(2, ack)
			if (err == nil) != (caseName == "before-deadline") {
				t.Fatalf("unexpected eligibility: %v", err)
			}
			if caseName == "replacement" {
				k := ack
				k.SignalTick = 18
				approved(t, g, 2, k)
			}
			if caseName == "ffa" || caseName == "author-bot" {
				e := g.View(1).Events[0]
				if e.SignalSeat != 0 || e.SignalUntil != 0 || e.SignalAck != 0 {
					t.Fatal("extra metadata for legacy/bot ping")
				}
			}
		})
	}
}

func TestTacticalMarkReceiptDoesNotReplaceBaseAlarm(t *testing.T) {
	g := signalTestGame("teams")
	g.emit("alarm", "Штаб под огнём", g.byPlayer[1].home, 0, g.byPlayer[1].hq, 1<<1)
	approved(t, g, 1, Command{Op: "ping", Kind: "help", X: 24.5, Y: 25.5})
	approved(t, g, 2, Command{Op: "ping-ack", Target: 1})
	es := g.View(1).Events
	if len(es) != 3 || es[0].Kind != "alarm" || es[1].Kind != "ping" || es[2].Kind != "ping-ack" {
		t.Fatalf("alarm disappeared: %+v", es)
	}
	if es[0].SignalSeat != 0 || es[0].SignalUntil != 0 || es[0].SignalAck != 0 {
		t.Fatal("alarm inherited mark metadata")
	}
}

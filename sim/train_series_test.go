package sim

import (
	"slices"
	"strings"
	"testing"
)

func seriesFixture(t *testing.T) (*Game, *playerState, *actor, *actor) {
	t.Helper()
	g := stoppedRoster(t, "ring", 2271)
	p := g.byPlayer[1]
	p.ore = 1500
	m := g.world.middle()
	fixtureOpenPatch(g, m, 17)
	first := g.createAt(1, "yard", m.add(vec{-4, 3}), true)
	second := g.createAt(1, "yard", m.add(vec{4, 3}), true)
	g.createAt(1, "depot", m.add(vec{0, 6}), true)
	g.createAt(1, "depot", m.add(vec{0, -6}), true)
	return g, p, first, second
}

func TestTrainSeriesMatchesSinglesAndCancelsIndividually(t *testing.T) {
	b, p, first, second := seriesFixture(t)
	s, q, otherFirst, otherSecond := seriesFixture(t)
	for _, pair := range []struct {
		g    *Game
		a, b *actor
	}{{b, first, second}, {s, otherFirst, otherSecond}} {
		for _, a := range []*actor{pair.a, pair.b} {
			approved(t, pair.g, 1, Command{Op: "train", IDs: []int{a.ID}, Kind: "guard"})
		}
		pair.a.queue[0].done = pair.a.queue[0].ticks - 1
	}
	before, spent := p.ore, p.spent
	startPop, _ := b.used(1)
	order := Command{Op: "train", IDs: []int{second.ID, first.ID}, Kind: "guard", Count: 3}
	approved(t, b, 1, order)
	order.IDs = []int{otherFirst.ID, otherSecond.ID}
	order.Count = 1
	for range 3 {
		approved(t, s, 1, order)
	}
	spec := b.spec(p, "guard")
	pop, _ := b.used(1)
	if !slices.Equal(first.queue, otherFirst.queue) || !slices.Equal(second.queue, otherSecond.queue) ||
		p.ore != q.ore || p.spent != q.spent || p.nextProductionID != q.nextProductionID || p.ore != before-3*spec.Cost ||
		p.spent != spent+3*spec.Cost || pop != startPop+3*spec.Pop || len(first.queue) != 3 || len(second.queue) != 2 {
		t.Fatalf("batch and sequential singles disagree: first=%+v/%+v second=%+v/%+v", first.queue, otherFirst.queue, second.queue, otherSecond.queue)
	}
	for i := 1; i < len(first.queue); i++ {
		if first.queue[i].cost != spec.Cost || first.queue[i].ticks != max(1, int(spec.Seconds*Hz+.5)) {
			t.Fatal("serial altered unit price or time")
		}
	}
	id := first.queue[1].id
	final := p.ore
	approved(t, b, 1, Command{Op: "cancel", IDs: []int{first.ID}, Target: id})
	if p.ore != final+spec.Cost || len(first.queue) != 2 || len(second.queue) != 2 || first.queue[1].id == id || !slices.Equal(second.queue, otherSecond.queue) {
		t.Fatal("cancellation affected a sibling order or returned wrong refund")
	}
}

func TestTrainSeriesPreflightIsAtomic(t *testing.T) {
	for _, test := range []string{"ore", "population", "slots", "unfinished", "foreign", "explicit-two", "only-ready"} {
		t.Run(test, func(t *testing.T) {
			g, p, a, b := seriesFixture(t)
			ids := []int{a.ID, b.ID}
			c := Command{Op: "train", IDs: ids, Kind: "guard", Count: 3}
			spec := g.spec(p, "guard")
			var message string
			switch test {
			case "ore":
				p.ore = 3*spec.Cost - 1
				message = "не хватает соли"
			case "population":
				pop, cap := g.used(1)
				for k := 0; k < cap-pop-3*spec.Pop+1; k++ {
					g.createAt(1, "worker", g.world.middle(), true)
				}
				message = "не хватает мест"
			case "slots", "only-ready":
				for _, x := range []*actor{a, b} {
					for range hardQueue - 1 {
						approved(t, g, 1, Command{Op: "train", IDs: []int{x.ID}, Kind: "guard"})
					}
				}
				if test == "only-ready" {
					b.Build = .8
					b.queue = nil
				}
				message = "три места в очередях"
			case "unfinished":
				a.Build, b.Build = .8, .8
				message = "завершите строительство"
			case "foreign":
				enemy := g.createAt(2, "yard", g.world.middle(), true)
				c.IDs = append(ids, enemy.ID)
				message = "свой юнит или здание"
			case "explicit-two":
				c.Count = 2
				message = "одного юнита или серию из трёх"
			}
			aq, bq := slices.Clone(a.queue), slices.Clone(b.queue)
			ore, spent, id, refund := p.ore, p.spent, p.nextProductionID, p.refunded
			err := g.Command(1, c)
			if err == nil || !strings.Contains(err.Error(), message) || ore != p.ore || spent != p.spent || id != p.nextProductionID || refund != p.refunded ||
				!slices.Equal(aq, a.queue) || !slices.Equal(bq, b.queue) {
				t.Fatalf("expected atomic refusal %q, got %v; ore:%d/%d spent:%d/%d IDs:%d/%d", message, err, ore, p.ore, spent, p.spent, id, p.nextProductionID)
			}
		})
	}
}

func TestTrainSeriesStartedItemKeepsOriginalRefund(t *testing.T) {
	g, p, a, _ := seriesFixture(t)
	spec := g.spec(p, "guard")
	used, _ := g.used(1)
	p.ore = 3 * spec.Cost
	approved(t, g, 1, Command{Op: "train", IDs: []int{a.ID}, Kind: "guard", Count: 3})
	if p.ore != 0 || len(a.queue) != 3 {
		t.Fatal("exact series cost did not fit")
	}
	a.queue[0].done = 1
	active, remaining := a.queue[0], slices.Clone(a.queue[1:])
	approved(t, g, 1, Command{Op: "cancel", IDs: []int{a.ID}, Target: active.id})
	next, _ := g.used(1)
	if p.ore != active.cost*3/4 || p.refunded != active.cost*3/4 || !slices.Equal(a.queue, remaining) || next != used+2*spec.Pop {
		t.Fatal("cancelling an active series item changed the legacy refund or sibling orders")
	}
}

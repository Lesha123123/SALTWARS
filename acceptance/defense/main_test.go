package main

import (
	"contour/sim"
	"strconv"
	"testing"
)

// Public orders only. A paid pair once got permanently stuck at two rock
// corners in the same lane. A nearby rally must not be required to unstick it.
func TestPaidPairCrossesBothCorners(t *testing.T) {
	for _, m := range sim.RadialMaps() {
		if m.ID != "delta" {
			continue
		}
		row := duel(m, "forge", 1, "mixed", "sight", "pair")
		count, err := strconv.Atoi(row[len(row)-1])
		if err != nil || count != 2 {
			t.Fatalf("expected both siege units to reach the defended perimeter, got %d", count)
		}
		return
	}
	t.Fatal("missing delta map")
}

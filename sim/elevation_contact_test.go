package sim

import (
	"sort"
	"testing"
)

// A strict graph audit of the accepted exact contact navigation with the
// derived optical tags. This includes reserved cells whose real disk fits;
// checking only the conservative '.' mask would miss a contour bypass.
func TestHeightContactPhysicalTopology(t *testing.T) {
	w := quarryStandardWorld()
	w.quarryElevation()
	comp := make([]byte, len(w.terrain))
	sizes := []int{}
	for i, tag := range []byte(w.elevation) {
		if tag != elevRamp || comp[i] != 0 {
			continue
		}
		cid := byte(len(sizes) + 1)
		comp[i] = cid
		queue := []int{i}
		minX, maxX, minY, maxY := w.width(), -1, w.width(), -1
		for h := 0; h < len(queue); h++ {
			j := queue[h]
			x, y := w.xy(j)
			minX, maxX, minY, maxY = min(minX, x), max(maxX, x), min(minY, y), max(maxY, y)
			for _, d := range contactDirections {
				nx, ny := x+d[0], y+d[1]
				if nx < 0 || ny < 0 || nx >= w.width() || ny >= w.width() {
					continue
				}
				k := w.idx(nx, ny)
				if comp[k] != 0 || w.elevation[k] != elevRamp {
					continue
				}
				comp[k] = cid
				queue = append(queue, k)
			}
		}
		if !(maxX <= 53 || minX >= 100) {
			t.Fatal("unexpected ramp across centre", minX, maxX)
		}
		sizes = append(sizes, len(queue))
		t.Logf("intended ramp %d cells=%d x=%d..%d y=%d..%d", cid, len(queue), minX, maxX, minY, maxY)
	}
	if len(sizes) != 2 || sizes[0] != 70 || sizes[1] != 61 {
		t.Fatal("extra/missing ramp component", sizes)
	}
	if len(w.contact.nav) != 18 {
		t.Fatal("historical cached radius census changed", len(w.contact.nav))
	}
	radii := make([]float64, 0, len(w.contact.nav))
	for r := range w.contact.nav {
		radii = append(radii, r)
	}
	sort.Float64s(radii)
	for _, r := range radii {
		nav := w.contact.nav[r]
		// Every legal lower node, not merely one predetermined start.
		starts := []int{}
		for i, v := range nav {
			if v&contactCenterOK == 0 || w.elevation[i] != elevLow {
				continue
			}
			starts = append(starts, i)
			x, y := w.xy(i)
			for k, d := range contactDirections {
				if v&(1<<k) == 0 {
					continue
				}
				j := w.idx(x+d[0], y+d[1])
				if w.elevation[j] == elevHigh {
					t.Fatal("physical low/high bypass", r, w.center(i), w.center(j))
				}
			}
		}
		if len(starts) == 0 {
			t.Fatal("basin no longer usable", r)
		}
		// Remove both ramps or allow only one. Actual cached physical centres
		// and swept edges remain authoritative; no artificial adjacency added.
		reachesHigh := func(allow byte) bool {
			seen := make([]bool, len(nav))
			queue := append([]int(nil), starts...)
			for _, i := range queue {
				seen[i] = true
			}
			for h := 0; h < len(queue); h++ {
				i := queue[h]
				if w.elevation[i] == elevHigh {
					return true
				}
				x, y := w.xy(i)
				for k, d := range contactDirections {
					if nav[i]&(1<<k) == 0 {
						continue
					}
					j := w.idx(x+d[0], y+d[1])
					if seen[j] || comp[j] != 0 && comp[j] != allow {
						continue
					}
					seen[j] = true
					queue = append(queue, j)
				}
			}
			return false
		}
		if reachesHigh(0) || !reachesHigh(1) || !reachesHigh(2) {
			t.Fatal("ramp-only separation or independent ramp crossing broken", r)
		}
	}
	t.Logf("%d exact cached physical radii: no direct lower/upper edge, no path without ramp; each ramp independently connects both levels", len(radii))
}

// A conservatively reserved cliff cell can have a physically usable edge
// centre. Those cells retain the original cliff-level (not plateau) optic
// semantics; check that a target reachable exclusively from the high side
// cannot be exposed by any lower/ramp/low-side edge at the max sight radius.
func TestHeightContactPartialEdgePrivacy(t *testing.T) {
	w := quarryStandardWorld()
	w.quarryElevation()
	r := .26 // smallest ordinary ground-body radius; widest exact legal access
	nav := w.contact.nav[r]
	highOnly := []int{}
	loOnly := map[int]bool{}
	for i, v := range nav {
		if v&contactCenterOK == 0 || w.elevation[i] != elevCliff {
			continue
		}
		seen := map[int]bool{i: true}
		queue := []int{i}
		low, hi := false, false
		for h := 0; h < len(queue); h++ {
			j := queue[h]
			x, y := w.xy(j)
			for k, d := range contactDirections {
				if nav[j]&(1<<k) == 0 {
					continue
				}
				v := w.idx(x+d[0], y+d[1])
				switch w.elevation[v] {
				case elevHigh:
					hi = true
				case elevLow, elevRamp:
					low = true
				case elevCliff:
					if !seen[v] {
						seen[v] = true
						queue = append(queue, v)
					}
				}
			}
		}
		if hi && !low {
			highOnly = append(highOnly, i)
		} else if low && !hi {
			loOnly[i] = true
		}
	}
	if len(highOnly) != 57 || len(loOnly) != 54 {
		t.Fatal("partial centre witness drift", len(highOnly), len(loOnly))
	}
	// Standard stationary researched Observer reaches 15. Test the maximum
	// bounds even for low-side centres occupied by smaller/shorter-sight bodies.
	rmax := standardSight("observer", "forge", 8, true, true, false)
	if rmax != 15 {
		t.Fatal("max sight witness changed", rmax)
	}
	for _, to := range highOnly {
		x, y := w.xy(to)
		for dy := -rmax; dy <= rmax; dy++ {
			for dx := -rmax; dx <= rmax; dx++ {
				if dx*dx+dy*dy > rmax*rmax {
					continue
				}
				nx, ny := x+dx, y+dy
				if nx < 0 || nx >= w.width() || ny < 0 || ny >= w.width() {
					continue
				}
				i := w.idx(nx, ny)
				if w.elevation[i] != elevLow && w.elevation[i] != elevRamp && !loOnly[i] {
					continue
				}
				if w.sightFrom(i)(to) {
					t.Fatal("hidden high-only partial edge exposed from lower level", w.center(i), w.center(to))
				}
			}
		}
	}
	t.Logf("%d high-only and %d low/ramp-only actual partially reserved centres; zero raw lower-side sight leaks at max radius %d", len(highOnly), len(loOnly), rmax)
}

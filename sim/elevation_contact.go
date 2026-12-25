package sim

// Keep the two original side-ramp bands of the old quarry: the 12..15
// parent-cell east/west annulus at the basin midline. Their north/south
// limits must follow the actual, accepted rock contact rather than the
// old rectangular ellipse. Neither the contact profile nor the floor's
// neutral/owned positions are altered. Outer boundary rock is ordinary
// opaque terrain, not an optical cliff.
func (w *world) quarryContactElevation() string {
	n := w.width()
	tags := make([]byte, len(w.terrain))
	for i := range tags {
		tags[i] = elevHigh
		x, y := w.xy(i)
		if x >= 2 && x < n-2 && y >= 2 && y < n-2 && !w.ground(i) {
			tags[i] = elevCliff
		}
	}
	// Same parent-cell definition as the two old open gaps. Choose a ramp
	// only where both actual authored interior walls border the column. This
	// avoids inventing slopes in an open mismatch outside the rock trace.
	midY := n/2 + 2
	for x := 2; x < n-2; x++ {
		dx := float64(x/2) + .5 - float64(n/2)/2
		if dx < 0 {
			dx = -dx
		}
		if dx < 12 || dx > 15 {
			continue
		}
		top, bottom := -1, -1
		for y := 2; y < n-2; y++ {
			if tags[w.idx(x, y)] != elevCliff {
				continue
			}
			if y < midY {
				top = y
			} else if bottom < 0 {
				bottom = y
			}
		}
		if top < 0 || bottom < 0 {
			continue
		}
		for y := top + 1; y < bottom; y++ {
			i := w.idx(x, y)
			if w.ground(i) {
				tags[i] = elevRamp
			}
		}
	}
	// The lower basin is the connected ground interior behind the two cuts.
	// The unbroken actual north/south rocks and ramps separate it from the
	// surrounding upper plate. A topology audit verifies this for every
	// accepted physical radius, including the partially reserved centres.
	origin := w.idx(n/2, midY)
	tags[origin] = elevLow
	queue := []int{origin}
	for h := 0; h < len(queue); h++ {
		x, y := w.xy(queue[h])
		for _, d := range [4][2]int{{0, -1}, {1, 0}, {0, 1}, {-1, 0}} {
			ax, ay := x+d[0], y+d[1]
			if ax <= 1 || ay <= 1 || ax >= n-2 || ay >= n-2 {
				continue
			}
			j := w.idx(ax, ay)
			if tags[j] != elevHigh || !w.ground(j) {
				continue
			}
			tags[j] = elevLow
			queue = append(queue, j)
		}
	}
	return string(tags)
}

// Ring's authored central circular dais is the only new walkable high
// ground. Dams has level concrete spans, Reservoir has a network of level
// traversable channels/bridges, and Delta has isolated obstructing rocks;
// none of those three gets a made-up high/low field. The open spoke paths
// around the central plate are its ramps. Mutable gates keep a fixed ramp
// TAG even closed; sight/physics still use the real or personally known gate
// occupancy separately, so opening a gate doesn't leak via this public map.
func (w *world) ringContactElevation() {
	tags := make([]byte, len(w.terrain))
	mid := w.middle()
	for i := range tags {
		q := w.center(i).sub(mid)
		d2 := q.len2()
		gate := w.contact != nil && len(w.contact.gateMask) > 0 && w.contact.gateMask[i]
		tags[i] = elevLow
		if gate {
			tags[i] = elevRamp
			continue
		}
		if w.ground(i) {
			if d2 <= 18.5*18.5 {
				tags[i] = elevHigh
			} else if d2 < 25*25 {
				tags[i] = elevRamp
			}
		} else if d2 > 17*17 && d2 < 27*27 {
			// Only the four actual static inner ridge wings border the dais.
			// Outlying peaks and perimeter remain ordinary opaque rock.
			tags[i] = elevCliff
		}
	}
	w.setElevation(string(tags))
}

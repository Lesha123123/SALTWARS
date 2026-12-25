package sim

// A contact profile is geometry, not an extra gameplay tile layer. Every
// intersected cell is reserved for foundations, while moving disks collide
// with the traced physical edge itself. Sight and the existing personal
// terrain wire continue to use conservative cells.
type contactSegment struct{ a, b vec }
type contactCell struct {
	full  bool
	edges []contactSegment
}
type contactProfile struct {
	cells    []contactCell
	contours [][]vec
	nav      map[float64][]uint16
	// Closed-cell occupancy prefix: one integer rectangle test proves all
	// cells in a disk/sweep AABB are empty. Never accepts a near-edge
	// result from an approximate distance field.
	side     int
	occupied []uint16
	cellBody []bool
	empty3   []bool
	// Mutable Ring doors are separate from the immutable contour graph.
	gateMask                               []bool
	gateMinX, gateMinY, gateMaxX, gateMaxY int
}

// Coordinates on the existing top-down artwork (12 image pixels per
// expanded world cell). Only rock bodies are traced; cast shadows, dust
// and texture detail do not add obstacles. Dams already matches the
// rectangular physical mask and intentionally has no correction.
var quarryContacts = map[int][][]vec{
	130: {
		{{431, 738}, {448, 686}, {467, 653}, {510, 607}, {557, 583}, {603, 541}, {643, 523}, {683, 505}, {716, 501}, {753, 513}, {780, 485}, {799, 508}, {846, 503}, {890, 515}, {920, 529}, {957, 533}, {994, 558}, {1036, 598}, {1071, 624}, {1091, 668}, {1121, 698}, {1131, 734}, {1116, 744}, {1079, 741}, {1041, 711}, {1000, 680}, {961, 641}, {910, 603}, {867, 594}, {827, 600}, {781, 593}, {725, 600}, {681, 617}, {634, 636}, {594, 667}, {555, 693}, {514, 719}, {479, 746}, {451, 746}},
		{{431, 884}, {448, 869}, {478, 868}, {505, 887}, {528, 925}, {563, 959}, {607, 988}, {652, 1005}, {686, 1010}, {727, 1008}, {775, 1009}, {819, 1006}, {862, 995}, {912, 967}, {948, 942}, {993, 906}, {1029, 872}, {1060, 863}, {1096, 866}, {1127, 878}, {1119, 911}, {1102, 955}, {1077, 990}, {1045, 1030}, {1003, 1050}, {958, 1075}, {918, 1097}, {871, 1105}, {836, 1098}, {791, 1124}, {765, 1105}, {707, 1105}, {662, 1094}, {622, 1074}, {576, 1051}, {538, 1025}, {494, 992}, {467, 953}, {445, 918}},
	},
	154: {
		{{574, 879}, {602, 816}, {632, 780}, {670, 738}, {721, 712}, {755, 681}, {808, 648}, {864, 649}, {900, 650}, {924, 631}, {953, 651}, {1006, 646}, {1047, 660}, {1080, 685}, {1132, 711}, {1169, 745}, {1199, 783}, {1236, 820}, {1267, 863}, {1272, 883}, {1255, 887}, {1221, 869}, {1192, 843}, {1160, 813}, {1126, 790}, {1088, 766}, {1046, 748}, {1008, 744}, {966, 742}, {920, 743}, {881, 745}, {828, 742}, {788, 758}, {751, 775}, {708, 793}, {667, 822}, {635, 855}, {618, 882}, {592, 891}},
		{{576, 1035}, {583, 1012}, {610, 1007}, {641, 1018}, {670, 1050}, {697, 1087}, {731, 1117}, {769, 1136}, {816, 1149}, {864, 1155}, {913, 1153}, {960, 1151}, {1008, 1146}, {1049, 1129}, {1086, 1104}, {1124, 1079}, {1163, 1056}, {1197, 1024}, {1234, 1009}, {1256, 1007}, {1271, 1021}, {1269, 1051}, {1250, 1091}, {1226, 1123}, {1196, 1155}, {1167, 1183}, {1124, 1206}, {1080, 1226}, {1034, 1247}, {987, 1251}, {951, 1261}, {919, 1266}, {889, 1251}, {840, 1255}, {793, 1248}, {749, 1222}, {712, 1198}, {676, 1161}, {640, 1138}, {612, 1098}, {591, 1065}},
	},
}

// Liang-Barsky clips the segment to the actual closed build cell. A
// boundary touching only a fraction of that cell still reserves it.
func clipContact(s contactSegment, lo, hi vec) (contactSegment, bool) {
	d := s.b.sub(s.a)
	t0, t1 := 0., 1.
	for _, q := range [4]struct{ p, r float64 }{{-d.x, s.a.x - lo.x}, {d.x, hi.x - s.a.x}, {-d.y, s.a.y - lo.y}, {d.y, hi.y - s.a.y}} {
		if q.p == 0 {
			if q.r < 0 {
				return contactSegment{}, false
			}
			continue
		}
		t := q.r / q.p
		if q.p < 0 {
			t0 = max(t0, t)
		} else {
			t1 = min(t1, t)
		}
		if t0 > t1 {
			return contactSegment{}, false
		}
	}
	return contactSegment{s.a.add(d.scale(t0)), s.a.add(d.scale(t1))}, true
}
func cellContactRect(x, y int) (vec, vec) {
	return vec{float64(x), float64(y)}, vec{float64(x + 1), float64(y + 1)}
}

func (w *world) installContact(mapID string) {
	if mapID == quarryMap {
		raw := quarryContacts[w.width()]
		if len(raw) > 0 && len(w.passCells) == 0 {
			w.installContactRaw(raw)
		}
		return
	}
	installStandardContact(w, mapID)

}

// Install authored image-pixel contours. Tests can pass scaled geometry
// to the same acceleration architecture without inventing a production map trace.
func (w *world) installContactRaw(raw [][]vec) {
	n := w.width()
	c := &contactProfile{cells: make([]contactCell, n*n)}
	if len(w.passCells) > 0 {
		c.gateMask = make([]bool, n*n)
		c.gateMinX, c.gateMinY = n, n
		for _, i := range w.passCells {
			x, y := w.xy(i)
			c.gateMask[i] = true
			c.gateMinX = min(c.gateMinX, x)
			c.gateMinY = min(c.gateMinY, y)
			c.gateMaxX = max(c.gateMaxX, x)
			c.gateMaxY = max(c.gateMaxY, y)
		}
	}

	for _, poly := range raw {
		scaled := make([]vec, len(poly))
		for i, p := range poly {
			scaled[i] = p.scale(1. / 12)
		}
		c.contours = append(c.contours, scaled)
	}
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			i := w.idx(x, y)
			cc := &c.cells[i]
			if len(c.gateMask) > 0 && c.gateMask[i] {
				if w.passOpen {
					w.terrain[i] = '.'
				} else {
					w.terrain[i] = '#'
				}
				continue
			}
			// Original outer edge stays exactly two expanded cells.
			if x < 2 || y < 2 || x >= n-2 || y >= n-2 {
				cc.full = true
				w.terrain[i] = '#'
				continue
			}
			lo, hi := cellContactRect(x, y)
			center := w.center(i)
			for _, poly := range c.contours {
				a := poly[len(poly)-1]
				for _, b := range poly {
					if edge, ok := clipContact(contactSegment{a, b}, lo, hi); ok {
						cc.edges = append(cc.edges, edge)
					}
					a = b
				}
				if inShore(center.x, center.y, poly) && len(cc.edges) == 0 {
					cc.full = true
				}
			}
			w.terrain[i] = '.'
			if cc.full || len(cc.edges) > 0 {
				w.terrain[i] = '#'
			}
		}
	}
	c.prepareOccupancy(n)
	w.contact = c
	w.prepareContactNav()
	clear(w.sightCache)
}

// Prefix is safe through maxWorldSize=178 (<65536 cells). It is immutable
// for authored contact: shutters and future mutable geometry are separate.
func (c *contactProfile) prepareOccupancy(n int) {
	c.side = n
	stride := n + 1
	c.occupied = make([]uint16, stride*stride)
	c.cellBody = make([]bool, n*n)
	c.empty3 = make([]bool, n*n)
	for y := 0; y < n; y++ {
		var row uint16
		for x := 0; x < n; x++ {
			b := c.cells[y*n+x]
			if b.full || len(b.edges) > 0 {
				row++
				c.cellBody[y*n+x] = true
			}
			c.occupied[(y+1)*stride+x+1] = c.occupied[y*stride+x+1] + row
		}
	}
	for y := 1; y < n-1; y++ {
		for x := 1; x < n-1; x++ {
			c.empty3[y*n+x] = c.emptyPrefix(x-1, y-1, x+1, y+1)
		}
	}
}

// All geometrically occupied cells have been conservatively reserved.
// If a rectangle is empty, both exact disk and exact swept disk must fit.
// Otherwise use the original clipped-segment oracle, including fog filter.
func (c *contactProfile) emptyRect(ax, ay, bx, by int) bool {
	if len(c.occupied) == 0 || ax < 0 || ay < 0 || bx >= c.side || by >= c.side || ax > bx || ay > by {
		return false
	}
	// One compact byte for a one-cell disk; one byte for a <=3x3
	// neighbourhood on open ground (the usual moving-body case).
	if ax == bx && ay == by {
		return !c.cellBody[ay*c.side+ax]
	}
	if bx-ax <= 2 && by-ay <= 2 && c.empty3[((ay+by)/2)*c.side+(ax+bx)/2] {
		return true
	}
	return c.emptyPrefix(ax, ay, bx, by)
}
func (c *contactProfile) emptyPrefix(ax, ay, bx, by int) bool {
	stride := c.side + 1
	return int(c.occupied[(by+1)*stride+bx+1])+int(c.occupied[ay*stride+ax]) == int(c.occupied[(by+1)*stride+ax])+int(c.occupied[ay*stride+bx+1])
}

func distanceSegment2(p vec, e contactSegment) float64 {
	d := e.b.sub(e.a)
	l := d.len2()
	if l == 0 {
		return p.sub(e.a).len2()
	}
	v := p.sub(e.a)
	t := max(0., min(1., (v.x*d.x+v.y*d.y)/l))
	return p.sub(e.a.add(d.scale(t))).len2()
}
func segmentsCross(a, b contactSegment) bool {
	cross := func(u, v vec) float64 { return u.x*v.y - u.y*v.x }
	if max(a.a.x, a.b.x) < min(b.a.x, b.b.x) || max(b.a.x, b.b.x) < min(a.a.x, a.b.x) || max(a.a.y, a.b.y) < min(b.a.y, b.b.y) || max(b.a.y, b.b.y) < min(a.a.y, a.b.y) {
		return false
	}
	d, e := a.b.sub(a.a), b.b.sub(b.a)
	f, g := cross(d, b.a.sub(a.a)), cross(d, b.b.sub(a.a))
	h, i := cross(e, a.a.sub(b.a)), cross(e, a.b.sub(b.a))
	return ((f <= 0 && g >= 0) || (g <= 0 && f >= 0)) && ((h <= 0 && i >= 0) || (i <= 0 && h >= 0))
}
func segmentDistance2(a, b contactSegment) float64 {
	if segmentsCross(a, b) {
		return 0
	}
	return min(distanceSegment2(a.a, b), distanceSegment2(a.b, b), distanceSegment2(b.a, a), distanceSegment2(b.b, a))
}
func squareDistance2(p, lo, hi vec) float64 {
	q := vec{max(lo.x, min(hi.x, p.x)), max(lo.y, min(hi.y, p.y))}
	return p.sub(q).len2()
}

// include is nil for real physics; client-visible target formation may use
// only terrain already observed at this cell. This prevents a snapped goal
// from signalling a concealed dynamic object or unknown terrain shape.
func (w *world) contactFits(p vec, r float64, include func(int) bool) bool {
	if w.cell(p) < 0 || p.x-r < 0 || p.y-r < 0 || p.x+r >= float64(w.width()) || p.y+r >= float64(w.width()) {
		return false
	}
	ax, ay, bx, by := int(p.x-r), int(p.y-r), int(p.x+r), int(p.y+r)
	if w.contact.emptyRect(ax, ay, bx, by) {
		return true
	}
	return w.contactFitsNarrow(p, r, include, ax, ay, bx, by)
}
func (w *world) contactFitsNarrow(p vec, r float64, include func(int) bool, ax, ay, bx, by int) bool {
	r2 := r * r
	own := w.cell(p)
	for y := ay; y <= by; y++ {
		for x := ax; x <= bx; x++ {
			i := w.idx(x, y)
			c := w.contact.cells[i]
			if !c.full && len(c.edges) == 0 {
				continue
			}
			if include != nil && !include(i) {
				continue
			}
			lo, hi := cellContactRect(x, y)
			if squareDistance2(p, lo, hi) >= r2 && i != own {
				continue
			}
			if c.full {
				return false
			}
			if i == own {
				for _, poly := range w.contact.contours {
					if inShore(p.x, p.y, poly) {
						return false
					}
				}
			}
			for _, edge := range c.edges {
				if distanceSegment2(p, edge) < r2 {
					return false
				}
			}
		}
	}
	return true
}
func (w *world) contactClearStep(a, b vec, r float64) bool {
	ax, ay := max(0, int(min(a.x, b.x)-r)), max(0, int(min(a.y, b.y)-r))
	bx, by := min(w.width()-1, int(max(a.x, b.x)+r)), min(w.width()-1, int(max(a.y, b.y)+r))
	if w.contact.emptyRect(ax, ay, bx, by) {
		return true
	}
	return w.contactClearStepNarrow(a, b, r, ax, ay, bx, by)
}
func (w *world) contactClearStepNarrow(a, b vec, r float64, ax, ay, bx, by int) bool {
	move := contactSegment{a, b}
	r2 := r * r
	for y := ay; y <= by; y++ {
		for x := ax; x <= bx; x++ {
			c := w.contact.cells[w.idx(x, y)]
			if c.full {
				lo, hi := cellContactRect(x, y)
				if _, ok := clipContact(move, lo, hi); ok {
					return false
				}
				// Endpoints fit; only the swept segment can approach a corner or edge.
				for _, q := range [4]contactSegment{{lo, vec{hi.x, lo.y}}, {vec{hi.x, lo.y}, hi}, {hi, vec{lo.x, hi.y}}, {vec{lo.x, hi.y}, lo}} {
					if segmentDistance2(move, q) < r2 {
						return false
					}
				}
			} else {
				for _, q := range c.edges {
					if segmentDistance2(move, q) < r2 {
						return false
					}
				}
			}
		}
	}
	return true
}

// The immutable contact graph is built once. Cell/edge masks are indexed by
// actual body radius; visible dynamic blockers still checked by Game.route.
var contactDirections = [8][2]int{{0, -1}, {1, 0}, {0, 1}, {-1, 0}, {1, -1}, {1, 1}, {-1, 1}, {-1, -1}}

const contactCenterOK uint16 = 1 << 8

func (w *world) prepareContactNav() {
	c := w.contact
	c.nav = make(map[float64][]uint16)
	radii := map[float64]bool{}
	for kind, s := range baseSpecs {
		if s.Speed > 0 || kind == "yard" || kind == "depot" || kind == "tower" || kind == "node" || kind == "lab" {
			radii[s.Radius] = true
		}
	}
	radii[bastionShieldSpec().Radius] = true
	for r := range radii {
		mask := make([]uint16, len(w.terrain))
		for i, cell := range c.cells {
			if cell.full {
				continue
			}
			if r <= .5 && len(cell.edges) == 0 || w.contactFits(w.center(i), r, nil) {
				mask[i] = contactCenterOK
			}
		}
		hasBody := func(i int) bool { return c.cells[i].full || len(c.cells[i].edges) > 0 }
		for i, v := range mask {
			if v&contactCenterOK == 0 {
				continue
			}
			x, y := w.xy(i)
			for k, d := range contactDirections {
				ax, ay := x+d[0], y+d[1]
				if ax < 0 || ay < 0 || ax >= w.width() || ay >= w.width() {
					continue
				}
				j := w.idx(ax, ay)
				if mask[j]&contactCenterOK == 0 {
					continue
				}
				// At radius <= .5, an adjacent centre-to-centre segment cannot
				// touch any tile besides its own two (diagonal: four).
				nearBody := hasBody(i) || hasBody(j) || k >= 4 && (hasBody(w.idx(ax, y)) || hasBody(w.idx(x, ay)))
				if r <= .5 && !nearBody || w.contactClearStep(w.center(i), w.center(j), r) {
					mask[i] |= 1 << k
				}
			}
		}
		c.nav[r] = mask
	}
}
func (w *world) contactCenterFit(i int, r float64) bool {
	if mask := w.contact.nav[r]; mask != nil {
		return mask[i]&contactCenterOK != 0
	}
	return w.contactFits(w.center(i), r, nil)
}
func (w *world) contactEdgeFit(i, j, k int, r float64) bool {
	if mask := w.contact.nav[r]; mask != nil {
		return mask[i]&(1<<k) != 0
	}
	return w.contactClearStep(w.center(i), w.center(j), r)
}

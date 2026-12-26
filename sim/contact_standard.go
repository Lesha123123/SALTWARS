package sim

import "sync"

// The fixed boards retain their accepted layout, starting sites, salt and
// bridge/door positions. Only the outline of static bodies is upgraded from
// filled parent cells to the authored silhouettes. These coordinates are
// expanded world units, including the 2-cell outer wall. The two reference
// traces on Delta/Ring are reflected across their authored axes: terrain
// asymmetry in the raster (highlight, shadow, individual rock chips) is not
// an advantage for one seat. Gate geometry is NOT baked into these shapes.
//
// Reference: delta89.webp / ring77.webp, square upper map only (12 pixels per
// cell). Boundaries follow the solid body, not its shadow, lava glow or dust.
var deltaProfileNW = [][]vec{
	{{57, 28.2}, {59, 28.6}, {60.8, 30.5}, {61.6, 32.7}, {61.7, 38.2}, {61.3, 42.3}, {59.9, 44.9}, {58, 45.7}, {55.8, 44.5}, {54.5, 42.2}, {54.2, 36.1}, {54.7, 31.4}, {56, 29.2}},
	{{75.7, 40.2}, {77.9, 42.1}, {78.8, 44.6}, {79.1, 47.7}, {79.7, 50.3}, {79.9, 53.8}, {79.7, 56.9}, {79.6, 61.0}, {77.7, 64.0}, {77.8, 67.2}, {76.0, 69.6}, {73.5, 68.2}, {73.7, 65.0}, {72.5, 62.8}, {72.2, 59.5}, {72.3, 56.4}, {71.9, 52.4}, {72.0, 48.6}, {72.7, 44.9}, {74.6, 43.1}},
}

var ringProfileNW = [][]vec{
	{{59.1, 16.3}, {61.6, 18.2}, {62.4, 21.0}, {64.1, 24.2}, {65.7, 26.2}, {65.6, 29.4}, {64.5, 32.0}, {62.2, 33.3}, {60.0, 35.3}, {58.4, 37.8}, {55.3, 37.7}, {54.4, 40.5}, {54.7, 44.9}, {52.1, 46.2}, {48.4, 45.3}, {46.5, 42.7}, {47.2, 39.8}, {49.0, 37.0}, {48.0, 34.2}, {51.2, 32.5}, {53.1, 29.5}, {52.2, 27.2}, {53.7, 24.5}, {55.7, 21.8}, {56.9, 18.6}},
}

// North-west half of the north ridge. Its fixed wing ends just BEFORE
// the central door's first column at x=74. The tiny painted joint has no
// walkable gap for any moving ground disk. The mirrored wing likewise
// starts after x=80. The original six-by-six door itself remains a mutable
// set of cells, not a static contour or a hidden state baked into nav.
var ringWingNW = [][]vec{
	{{66.1, 59.6}, {65.8, 57.7}, {66.4, 55.6}, {68.6, 54.3}, {70.5, 53.1}, {73.95, 52.5}, {73.95, 58.0}, {71.8, 58.2}, {69.7, 59.4}, {68.0, 59.7}},
}

// Exact western shoulder continuation on the existing Standard Reservoir
// art (reservoir-standard.webp): trace the solid body, not its cast shadow.
// This closes the actual 4.3.0 rear-cliff leak near home #2. The authored
// bank and inner shore already exist, so overlap is inside solid rock.
// Reflect all four corners; do not alter any accepted bridge rectangle.
var reservoirShoulderNW = [][]vec{
	{{0, 27.8}, {2.4, 27.8}, {3.6, 29.4}, {3.85, 31.2}, {3.65, 32.6}, {4.2, 34.0}, {4.1, 35.6}, {4.9, 37.4}, {5.8, 38.9}, {7.4, 40.2}, {9.8, 41.2}, {10.9, 42.0}, {11.0, 43.6}, {9.5, 44.4}, {7.1, 43.9}, {5.6, 43.0}, {4.1, 41.9}, {3.1, 40.2}, {1.0, 39.8}, {0, 39.8}},
}

func reflectedContact(n int, input [][]vec, transpose bool) [][]vec {
	var out [][]vec
	for _, poly := range input {
		swaps := 1
		if transpose {
			swaps = 2
		}
		for swap := 0; swap < swaps; swap++ {
			for rx := 0; rx < 2; rx++ {
				for ry := 0; ry < 2; ry++ {
					q := make([]vec, len(poly))
					for i, p := range poly {
						x, y := p.x, p.y
						if swap != 0 {
							x, y = y, x
						}
						if rx != 0 {
							x = float64(n) - x
						}
						if ry != 0 {
							y = float64(n) - y
						}
						q[i] = vec{x * 12, y * 12}
					}
					out = append(out, q)
				}
			}
		}
	}
	return out
}

func standardContactRaw(id string, n int) [][]vec {
	switch id {
	case "delta":
		if n == deltaStandardSize {
			return reflectedContact(n, deltaProfileNW, true)
		}
	case ringMap:
		if n == ringStandardSize {
			return append(reflectedContact(n, ringProfileNW, true), reflectedContact(n, ringWingNW, true)...)
		}
	case reservoirMap:
		if n == reservoirStandardSize {
			// The authored navigable shore geometry is authoritative at
			// bridge approaches; a literal raster trace seals the accepted
			// north approach through a painted ridge access. Preserve the
			// existing source polygons (in 770-wide reference coordinates)
			// and their exact physical edges, not the coarse cell centres.
			// This is a visual-art mismatch at that access, not a new wall.
			q := make([][]vec, len(shores))
			for i, poly := range shores {
				q[i] = make([]vec, len(poly))
				for j, p := range poly {
					q[i][j] = p.scale(float64(n) / 770)
				}
			}
			return append(reflectedContact(n, q, false), reflectedContact(n, reservoirShoulderNW, false)...)
		}
	}
	return nil
}

// Dams is already an exact axis-aligned concrete/water map with straight
// bridge rails on the cell borders. Its accepted rectangles are themselves
// the authored physical edges. Install the same precise swept-disk contact
// oracle without drawing new rocks or shrinking any bridge.
func (w *world) installDamsContact() {
	n := w.width()
	c := &contactProfile{cells: make([]contactCell, n*n)}
	for i, t := range w.terrain {
		c.cells[i].full = t == '#'
	}
	c.prepareOccupancy(n)
	w.contact = c
	w.prepareContactNav()
}

// All Standard maps are fixed and the profile/nav is immutable. Copy only
// each room's mutable terrain bytes; never share a gate state or fog cache.
type fixedContactKey struct {
	id string
	n  int
}
type fixedContactEntry struct {
	profile *contactProfile
	terrain []byte
}

var fixedContactCache struct {
	sync.Mutex
	entries map[fixedContactKey]fixedContactEntry
}

func installStandardContact(w *world, id string) {
	k := fixedContactKey{id, w.width()}
	fixedContactCache.Lock()
	defer fixedContactCache.Unlock()
	if e, ok := fixedContactCache.entries[k]; ok {
		w.contact = e.profile
		copy(w.terrain, e.terrain)
		if w.passOpen {
			for _, i := range w.passCells {
				w.terrain[i] = '.'
			}
		}
		clear(w.sightCache)
		return
	}
	if id == damsMap && k.n == damsStandardSize {
		w.installDamsContact()
	} else if raw := standardContactRaw(id, k.n); len(raw) > 0 {
		w.installContactRaw(raw)
	}
	if w.contact == nil {
		return
	}
	// Store canonical closed gate cells, even for an explicit open fixture.
	tr := append([]byte(nil), w.terrain...)
	for _, i := range w.passCells {
		tr[i] = '#'
	}
	if fixedContactCache.entries == nil {
		fixedContactCache.entries = make(map[fixedContactKey]fixedContactEntry)
	}
	fixedContactCache.entries[k] = fixedContactEntry{w.contact, tr}
}

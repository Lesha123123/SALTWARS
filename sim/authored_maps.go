package sim

import (
	"embed"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
)

// Source maps are authored data, not generated from the game seed. Store exact
// coordinates in top-left Y-down world units, including the playable border.
//
//go:embed authored_maps/*.json
var authoredMapFiles embed.FS

type authoredBase struct {
	ID   string
	X, Y float64
	Kind string
}
type authoredDeposit struct {
	X, Y  float64
	Stock int
	Base  string
}
type authoredPolygon struct {
	Kind   string
	Points [][2]float64
}
type authoredMap struct {
	ID, Name, Desc, Source, SourceURL, Author, License, SourceSHA256, SlotStyle string
	Width, Height                                                               int
	Starts, Stations                                                            []Objective
	Bases                                                                       []authoredBase
	Deposits                                                                    []authoredDeposit
	Terrain, ElevationTags                                                      []string
	Polygons                                                                    []authoredPolygon
	High, Ramps                                                                 [][][2]float64
	PlayableRect                                                                [4]int
}

func (m authoredMap) size() int { return m.Width }
func (m authoredMap) formats() []MapFormat {
	ffa := []int{2, 3, 4}
	teams := []int{2, 4}
	if len(m.Starts) == 8 {
		ffa = []int{2, 3, 4, 5, 6, 7, 8}
		teams = []int{2, 4, 6, 8}
	}
	return []MapFormat{{Mode: "teams", Players: teams}, {Mode: "ffa", Players: ffa}}
}
func (m authoredMap) option() Option {
	return Option{ID: m.ID, Name: m.Name, Desc: m.Desc, Size: m.Width, Formats: m.formats()}
}
func authoredVec(p Objective) vec { return vec{p.X, p.Y} }
func authoredPoints(p [][2]float64) []vec {
	out := make([]vec, len(p))
	for i, v := range p {
		out[i] = vec{v[0], v[1]}
	}
	return out
}
func (m authoredMap) layout() mapLayout {
	a := mapLayout{}
	if len(m.Stations) == 4 {
		a.equalRelayPoints = 1
	}
	for _, p := range m.Stations {
		a.objectives = append(a.objectives, authoredVec(p))
	}
	return a
}

var authoredBoards = loadAuthoredBoards()

func loadAuthoredBoards() map[string]authoredMap {
	all := map[string]authoredMap{}
	entries, err := authoredMapFiles.ReadDir("authored_maps")
	if err != nil {
		panic(err)
	}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		b, err := authoredMapFiles.ReadFile("authored_maps/" + entry.Name())
		if err != nil {
			panic(err)
		}
		var m authoredMap
		if err = json.Unmarshal(b, &m); err != nil {
			panic(err)
		}
		if m.ID == "" || m.Width != m.Height || m.Width > maxWorldSize || (len(m.Starts) != 4 && len(m.Starts) != 8) || len(m.Bases) < len(m.Starts) || len(m.Stations) == 0 {
			panic("invalid authored board: " + entry.Name())
		}
		if len(m.Polygons) == 0 {
			if len(m.Terrain) != m.Height || len(m.ElevationTags) != m.Height {
				panic("missing terrain/elevation: " + m.ID)
			}
			for i, r := range m.Terrain {
				if len(r) != m.Width || strings.ContainsAny(r, "0123456789") || strings.Trim(r, ".#") != "" || len(m.ElevationTags[i]) != m.Width || strings.Trim(m.ElevationTags[i], "lhrc") != "" {
					panic("invalid terrain row: " + m.ID)
				}
			}
			// Stable circular order. Adjacent slots form two sides, opposite seats
			// provide the longest duel on rotationally symmetric source maps.
			sort.SliceStable(m.Starts, func(i, j int) bool {
				c := float64(m.Width) / 2
				p, q := m.Starts[i], m.Starts[j]
				return math.Atan2(p.Y-c, p.X-c) < math.Atan2(q.Y-c, q.X-c)
			})
		}
		all[m.ID] = m
	}
	return all
}
func authoredBoard(id string) (authoredMap, bool) { m, ok := authoredBoards[id]; return m, ok }
func authoredStartProblem(m authoredMap, mode string, total, t1, t2 int) string {
	if mode == "teams" && (t1 != t2 || t1+t2 != total) {
		return "«" + m.Name + "»: нужны равные команды."
	}
	for _, f := range m.formats() {
		if f.Mode == mode {
			for _, n := range f.Players {
				if n == total {
					return ""
				}
			}
		}
	}
	return fmt.Sprintf("«%s»: от 2 до %d игроков.", m.Name, len(m.Starts))
}

var authoredCache struct {
	sync.Mutex
	worlds map[string]world
}

func authoredWorld(m authoredMap) world {
	authoredCache.Lock()
	defer authoredCache.Unlock()
	if w, ok := authoredCache.worlds[m.ID]; ok {
		w.terrain = append([]byte(nil), w.terrain...)
		w.sightCache = make(map[int][]uint16)
		return w
	}
	w := world{size: m.size(), playableRect: m.PlayableRect, fixedStarts: len(m.Starts), sightCache: make(map[int][]uint16)}
	for i, p := range m.Starts {
		w.starts[i] = authoredVec(p)
	}
	if len(m.Polygons) > 0 {
		w.terrain = make([]byte, w.size*w.size)
		raw := [][]vec{}
		for _, p := range m.Polygons {
			q := authoredPoints(p.Points)
			for i := range q {
				q[i] = q[i].scale(12)
			}
			raw = append(raw, q)
		}
		w.installContactRaw(raw)
		if len(m.High) > 0 {
			tags := make([]byte, len(w.terrain))
			for i := range tags {
				tags[i] = elevLow
				q := w.center(i)
				if w.contactFits(q, .001, nil) {
					for _, p := range m.High {
						if inShore(q.x, q.y, authoredPoints(p)) {
							tags[i] = elevHigh
						}
					}
					for _, p := range m.Ramps {
						if inShore(q.x, q.y, authoredPoints(p)) {
							tags[i] = elevRamp
						}
					}
				} else {
					for _, p := range m.Polygons {
						if p.Kind == "cliff" && inShore(q.x, q.y, authoredPoints(p.Points)) {
							tags[i] = elevCliff
						}
					}
				}
			}
			w.setElevation(string(tags))
		}
	} else {
		w.terrain = []byte(strings.Join(m.Terrain, ""))
		w.installDamsContact()
		w.setElevation(strings.Join(m.ElevationTags, ""))
	}
	if authoredCache.worlds == nil {
		authoredCache.worlds = map[string]world{}
	}
	authoredCache.worlds[m.ID] = w
	w.terrain = append([]byte(nil), w.terrain...)
	w.sightCache = make(map[int][]uint16)
	return w
}
func (g *Game) addAuthoredResources(m authoredMap) {
	for _, b := range m.Bases {
		g.baseSites = append(g.baseSites, Objective{X: b.X, Y: b.Y})
	}
	groups := map[string]int{}
	for _, d := range m.Deposits {
		q := vec{d.X, d.Y}
		e := g.createAt(0, "ore", q, true)
		e.HP = d.Stock
		e.MaxHP = d.Stock
		if groups[d.Base] == 0 {
			groups[d.Base] = e.ID
		}
		e.oreCluster = groups[d.Base]
		g.deposits = append(g.deposits, Objective{X: wirePos(q.x), Y: wirePos(q.y)})
	}
}
func authoredSlot(m authoredMap, mode string, total, i, team, used, rotation int) int {
	if len(m.Starts) == 8 {
		return ringStandardSlot(mode, total, i, team, used, rotation)
	}
	if mode != "teams" {
		return (rotation + (i*4+total/2)/total) % 4
	}
	if total == 2 {
		return (rotation + (team-1)*2) % 4
	}
	return ((team-1)*2 + ((used + rotation/2) % 2) + rotation%2) % 4
}

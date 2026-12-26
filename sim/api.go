// Package sim is the deterministic, authoritative match model. No networking or UI.
package sim

const Hz = 10

// Public lobby identity. Player IDs are stable 1..8; never reused in a started game.
// Team 1..8; team = id for FFA. Team 1 or 2 for teams.
type Player struct {
	Color   string `json:"color,omitempty"` // lobby-selected ownership ink, independent of race and team; absent on old archives
	ID      int    `json:"id"`
	Name    string `json:"name"`
	Faction string `json:"faction"`
	Team    int    `json:"team"`
	Bot     bool   `json:"bot"`
}
type Config struct {
	Expanded  bool     `json:"-"`
	Map       string   `json:"map"`
	Mode      string   `json:"mode"`
	Objective string   `json:"objective,omitempty"`
	Minutes   int      `json:"minutes"`
	Seed      int64    `json:"seed"`
	Players   []Player `json:"players"`
}

// Commands use world coordinates in tiles. IDs, target, type and team validated by game.
type Command struct {
	SignalTick int     `json:"signalTick,omitempty"` // ping acknowledgement, in this round
	Count      int     `json:"count,omitempty"`      // train only: omitted, one or three
	Append     bool    `json:"append,omitempty"`
	Op         string  `json:"op"`
	IDs        []int   `json:"ids,omitempty"`
	X          float64 `json:"x,omitempty"`
	Y          float64 `json:"y,omitempty"`
	Target     int     `json:"target,omitempty"`
	Kind       string  `json:"kind,omitempty"`
}

// PatrolRoute is private to the scout's player, like its ordinary move goal.
type PatrolRoute struct {
	AX float64 `json:"ax"`
	AY float64 `json:"ay"`
	BX float64 `json:"bx"`
	BY float64 `json:"by"`
}

type Entity struct {
	BroodParent          int            `json:"broodParent,omitempty"`
	BroodOrderID         int            `json:"broodOrderId,omitempty"`
	BroodKind            string         `json:"broodKind,omitempty"`
	OrphanSec            int            `json:"orphanSec,omitempty"`
	MorphOrderID         int            `json:"morphOrderId,omitempty"`
	MorphTotal           int            `json:"morphTotal,omitempty"`
	AttackRangeOverride  float64        `json:"attackRangeOverride,omitempty"`
	AttackDamageOverride int            `json:"attackDamageOverride,omitempty"`
	Larvae               int            `json:"larvae,omitempty"`
	LarvaCapacity        int            `json:"larvaCapacity,omitempty"`
	LarvaProgress        float64        `json:"larvaProgress,omitempty"`
	Dismantling          bool           `json:"dismantling,omitempty"`
	DismantleProgress    float64        `json:"dismantleProgress,omitempty"`
	Mod                  string         `json:"mod,omitempty"`
	Morph                int            `json:"morph,omitempty"`
	Moving               bool           `json:"moving,omitempty"`
	Linked               bool           `json:"linked,omitempty"`
	Shield               int            `json:"shield,omitempty"`
	MaxShield            int            `json:"maxShield,omitempty"`
	Cargo                int            `json:"cargo,omitempty"`
	Extracting           bool           `json:"extracting,omitempty"`
	Delivered            int            `json:"delivered,omitempty"` // owner's last successful resource credit tick
	Receiver             int            `json:"receiver,omitempty"`
	Patrol               *PatrolRoute   `json:"patrol,omitempty"`
	Rally                *RallyPoint    `json:"rally,omitempty"`
	Orders               []QueueOrder   `json:"orders,omitempty"`
	NextOrders           []PlannedOrder `json:"nextOrders,omitempty"`
	Plan                 *PlannedOrder  `json:"plan,omitempty"`
	ID                   int            `json:"id"`
	Owner                int            `json:"owner"`
	Kind                 string         `json:"kind"`
	X                    float64        `json:"x"`
	Y                    float64        `json:"y"`
	HP                   int            `json:"hp"`
	MaxHP                int            `json:"maxHp"`
	Build                float64        `json:"build"`              // 0..1; completed=1
	Progress             float64        `json:"progress,omitempty"` // queue progress 0..1; relay capture 0..1
	Produces             []string       `json:"produces,omitempty"` // own building; available training types
	Queue                []string       `json:"queue,omitempty"`    // own only
	Target               int            `json:"target,omitempty"`   // only if target visible
	Action               string         `json:"action,omitempty"`   // idle, move, mine, patrol, assault, attack, engage, build, train
	DX                   float64        `json:"dx,omitempty"`       // own command goal x
	DY                   float64        `json:"dy,omitempty"`
	Holding              bool           `json:"holding,omitempty"`      // own combat unit inside a station's capture zone
	Cover                string         `json:"cover,omitempty"`        // own active pair only; no partner ID or position
	CoverPool            int            `json:"coverPool,omitempty"`    // owner only, distinct from health; zero meaningful if max>0
	CoverPoolMax         int            `json:"coverPoolMax,omitempty"` // owner only; Standard pair
	Reserve              string         `json:"reserve,omitempty"`      // own HQ only: ready, charging, spent
	ReserveSec           int            `json:"reserveSec,omitempty"`   // own HQ while charging
}
type Event struct {
	SignalSeat  int     `json:"signalSeat,omitempty"`  // message author; this is a seat, not an actor ID
	SignalUntil int     `json:"signalUntil,omitempty"` // exclusive; zero for an ordinary mark
	SignalTick  int     `json:"signalTick,omitempty"`  // reference to the original mark on ACK
	SignalAck   int     `json:"signalAck,omitempty"`   // confirming seat; only in private reports
	ID          int     `json:"id"`
	Tick        int     `json:"tick"`
	Kind        string  `json:"kind"` // attack, ready, built, reserve, alarm, ping, loss, capture, shot, support-*
	Text        string  `json:"text,omitempty"`
	X           float64 `json:"x"`
	Y           float64 `json:"y"`
	From        int     `json:"from,omitempty"`
	Target      int     `json:"target,omitempty"`
}
type Score struct {
	ID    int  `json:"id"`
	Score int  `json:"score"` // earned relay points for player
	Out   bool `json:"out"`
	Kills int  `json:"kills,omitempty"` // own or final only
	Mined int  `json:"mined,omitempty"`
	Made  int  `json:"made,omitempty"`
}

// IrisConstructionState is private operational status, not a resource.
// It is absent from Classic, other owners, spectators and older replay frames.
type IrisConstructionState struct {
	Workers int `json:"workers"`
	Sites   int `json:"sites"`
}

type State struct {
	ForbiddenBuild      string               `json:"forbiddenBuild,omitempty"`
	BuildBlocked        string               `json:"buildBlocked,omitempty"` // known static build cells + private paid plan cells
	Field               string               `json:"field,omitempty"`
	Tick                int                  `json:"tick"`
	EndTick             int                  `json:"endTick"`
	W                   int                  `json:"w"`
	H                   int                  `json:"h"`
	Elevation           string               `json:"elevation,omitempty"`     // optional immutable public l/h/r/c geometry; old boards/replays omit it
	PublicTerrain       string               `json:"publicTerrain,omitempty"` // immutable Standard ground; not explored or visible
	OreMemory           []int                `json:"oreMemory,omitempty"`     // per public deposit: -1 unknown, 0 last seen exhausted, otherwise last seen stock
	RememberedBuildings []RememberedBuilding `json:"rememberedBuildings,omitempty"`
	Terrain             string               `json:"terrain,omitempty"` // row-major ASCII . land, # blocked, ? unknown; only seen
	Fog                 string               `json:"fog,omitempty"`     // row-major ASCII 0 hidden, 1 remembered, 2 visible
	Ore                 int                  `json:"ore"`
	Pop                 int                  `json:"pop"`
	Cap                 int                  `json:"cap"`
	Entities            []Entity             `json:"entities"`
	Scores              []Score              `json:"scores"`
	Events              []Event              `json:"events"`
	Over                bool                 `json:"over"`
	Winner              int                  `json:"winner"` // team; 0 = draw
	Reason              string               `json:"reason,omitempty"`
	Objective           string               `json:"objective"`
	Goal                int                  `json:"goal"`
	Deposits            []Objective          `json:"deposits"`
	BaseSites           []Objective          `json:"baseSites,omitempty"` // static neutral HQ coordinates, never occupancy
	Stations            []Station            `json:"stations"`
	Technologies        []TechState          `json:"technologies,omitempty"`
	PlacementBlocks     []KnownBlock         `json:"placementBlocks,omitempty"`

	IrisConstruction *IrisConstructionState `json:"irisConstruction,omitempty"`
}

// Last observed hostile stationary silhouette. No actor ID, current HP, progress,
// targeting, animation or hidden live state.
type RememberedBuilding struct {
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Owner int     `json:"owner"`
	Kind  string  `json:"kind"`
	Mod   string  `json:"mod,omitempty"`
}

// Own last-observed blocker memory; no hidden live object identity or state.
type KnownBlock struct {
	X           float64 `json:"x"`
	Y           float64 `json:"y"`
	Radius      float64 `json:"radius"`
	BuildRadius float64 `json:"buildRadius,omitempty"` // known footprint, not a live hidden actor
}

func (m KnownBlock) FootprintRadius() float64 {
	if m.BuildRadius > 0 {
		return m.BuildRadius
	}
	return m.Radius
}

type Spec struct {
	SupportRadius float64  `json:"supportRadius,omitempty"`
	Shield        int      `json:"shield,omitempty"`
	Armor         int      `json:"armor,omitempty"`
	Salvage       int      `json:"salvage,omitempty"`
	Name          string   `json:"name"`
	Desc          string   `json:"desc"`
	Cost          int      `json:"cost"`
	Seconds       float64  `json:"seconds"`
	Pop           int      `json:"pop"`
	Radius        float64  `json:"radius"`
	Range         float64  `json:"range"`
	MinRange      float64  `json:"minRange,omitempty"`
	Sight         float64  `json:"sight"`
	StandardSight int      `json:"standardSight,omitempty"`
	HP            int      `json:"hp"`
	Speed         float64  `json:"speed"`
	Damage        int      `json:"damage"`
	Produces      []string `json:"produces,omitempty"`
}

// Objective is a fixed map waypoint, never a live entity or its owner.
type Objective struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Station is public: a final capture can change Owner; partial claims cannot.
type Station struct {
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Owner int     `json:"owner"`
}

type Technology struct {
	ID       string           `json:"id"`
	Faction  string           `json:"faction"`
	Name     string           `json:"name"`
	Desc     string           `json:"desc"`
	Building string           `json:"building"`
	Upgrade  string           `json:"upgrade"`
	Unlock   string           `json:"unlock,omitempty"`
	Cost     int              `json:"cost"`
	Seconds  int              `json:"seconds"`
	Affected []AffectedObject `json:"affected,omitempty"` // read-only Standard tooltip metadata
}

// AffectedObject identifies actual current catalog objects, optionally a
// building's completed local specialization. It is presentation metadata,
// not another technology, production gate or authorization.
type AffectedObject struct {
	Kind string `json:"kind"`
	Mod  string `json:"mod,omitempty"`
}

type SpecializationInfo struct {
	ID           string           `json:"id"`
	Faction      string           `json:"faction"`
	Building     string           `json:"building"`
	Name         string           `json:"name"`
	Desc         string           `json:"desc"`
	Cost         int              `json:"cost"`
	Seconds      float64          `json:"seconds"`
	Availability string           `json:"availability"`
	Affected     []AffectedObject `json:"affected"`
}

type TechState struct {
	ID       string  `json:"id"`
	State    string  `json:"state"`
	Progress float64 `json:"progress"`
}

type MapFormat struct {
	Mode    string `json:"mode"`
	Players []int  `json:"players"`
}
type Option struct {
	Archived   bool        `json:"archived,omitempty"`
	ID         string      `json:"id"`
	Name       string      `json:"name"`
	Desc       string      `json:"desc"`
	Objectives []Objective `json:"objectives,omitempty"`
	Size       int         `json:"size,omitempty"`
	Formats    []MapFormat `json:"formats,omitempty"`
}
type PlayerColor struct {
	Hex  string `json:"hex"`
	Name string `json:"name"`
}

type Rules struct {
	Specializations         []SpecializationInfo                   `json:"specializations,omitempty"`
	ConstructionSight       int                                    `json:"constructionSight,omitempty"`
	PlayerColors            []PlayerColor                          `json:"playerColors,omitempty"`
	MartenModuleCost        int                                    `json:"martenModuleCost,omitempty"`
	BastionEvolutionCost    int                                    `json:"bastionEvolutionCost,omitempty"`
	BastionEvolutionSeconds int                                    `json:"bastionEvolutionSeconds,omitempty"`
	Production              map[string]map[string][]ProductionGate `json:"production,omitempty"`
	Sites                   map[string]map[string]Spec             `json:"sites"`
	Rosters                 map[string]map[string]Spec             `json:"rosters,omitempty"`
	Maps                    []Option                               `json:"maps"`
	Factions                []Option                               `json:"factions"`
	Kinds                   map[string]Spec                        `json:"kinds"`
	Technologies            []Technology                           `json:"technologies"`
	Goal                    int                                    `json:"goal"` // team relay score for win
}

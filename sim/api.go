// Package sim is the deterministic, authoritative match model. No networking or UI.
package sim

const Hz = 10

// Public lobby identity. Player IDs are stable 1..8; never reused in a started game.
// Team 1..8; team = id for FFA. Team 1 or 2 for teams.
type Player struct {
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
	Mod        string         `json:"mod,omitempty"`
	Morph      int            `json:"morph,omitempty"`
	Moving     bool           `json:"moving,omitempty"`
	Linked     bool           `json:"linked,omitempty"`
	Shield     int            `json:"shield,omitempty"`
	Cargo      int            `json:"cargo,omitempty"`
	Extracting bool           `json:"extracting,omitempty"`
	Delivered  int            `json:"delivered,omitempty"`
	Receiver   int            `json:"receiver,omitempty"`
	Patrol     *PatrolRoute   `json:"patrol,omitempty"`
	Rally      *RallyPoint    `json:"rally,omitempty"`
	Orders     []QueueOrder   `json:"orders,omitempty"`
	NextOrders []PlannedOrder `json:"nextOrders,omitempty"`
	ID         int            `json:"id"`
	Owner      int            `json:"owner"`
	Kind       string         `json:"kind"`
	X          float64        `json:"x"`
	Y          float64        `json:"y"`
	HP         int            `json:"hp"`
	MaxHP      int            `json:"maxHp"`
	Build      float64        `json:"build"`              // 0..1; completed=1
	Progress   float64        `json:"progress,omitempty"` // queue progress 0..1; relay capture 0..1
	Produces   []string       `json:"produces,omitempty"` // own building; available training types
	Queue      []string       `json:"queue,omitempty"`    // own only
	Target     int            `json:"target,omitempty"`   // only if target visible
	Action     string         `json:"action,omitempty"`   // idle, move, mine, patrol, assault, attack, engage, build, train
	DX         float64        `json:"dx,omitempty"`       // own command goal x
	DY         float64        `json:"dy,omitempty"`
	Holding    bool           `json:"holding,omitempty"`    // own combat unit inside a station's capture zone
	Cover      string         `json:"cover,omitempty"`      // own active pair only; no partner ID or position
	Reserve    string         `json:"reserve,omitempty"`    // own HQ only: ready, charging, spent
	ReserveSec int            `json:"reserveSec,omitempty"` // own HQ while charging
}
type Event struct {
	SignalSeat  int     `json:"signalSeat,omitempty"`  // message author; this is a seat, not an actor ID
	SignalUntil int     `json:"signalUntil,omitempty"` // exclusive; zero for an ordinary mark
	SignalTick  int     `json:"signalTick,omitempty"`  // reference to the original mark on ACK
	SignalAck   int     `json:"signalAck,omitempty"`   // confirming seat; only in private reports
	ID          int     `json:"id"`
	Tick        int     `json:"tick"`
	Kind        string  `json:"kind"` // attack, ready, built, reserve, alarm, ping, loss, capture, shot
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
type State struct {
	Field        string      `json:"field,omitempty"`
	Tick         int         `json:"tick"`
	EndTick      int         `json:"endTick"`
	W            int         `json:"w"`
	H            int         `json:"h"`
	Terrain      string      `json:"terrain,omitempty"` // row-major ASCII . land, # blocked, ? unknown; only seen
	Fog          string      `json:"fog,omitempty"`     // row-major ASCII 0 hidden, 1 remembered, 2 visible
	Ore          int         `json:"ore"`
	Pop          int         `json:"pop"`
	Cap          int         `json:"cap"`
	Entities     []Entity    `json:"entities"`
	Scores       []Score     `json:"scores"`
	Events       []Event     `json:"events"`
	Over         bool        `json:"over"`
	Winner       int         `json:"winner"` // team; 0 = draw
	Reason       string      `json:"reason,omitempty"`
	Objective    string      `json:"objective"`
	Goal         int         `json:"goal"`
	Deposits     []Objective `json:"deposits"`
	Stations     []Station   `json:"stations"`
	Technologies []TechState `json:"technologies,omitempty"`
}
type Spec struct {
	Shield   int      `json:"shield,omitempty"`
	Armor    int      `json:"armor,omitempty"`
	Salvage  int      `json:"salvage,omitempty"`
	Name     string   `json:"name"`
	Desc     string   `json:"desc"`
	Cost     int      `json:"cost"`
	Seconds  float64  `json:"seconds"`
	Pop      int      `json:"pop"`
	Radius   float64  `json:"radius"`
	Range    float64  `json:"range"`
	MinRange float64  `json:"minRange,omitempty"`
	Sight    float64  `json:"sight"`
	HP       int      `json:"hp"`
	Speed    float64  `json:"speed"`
	Damage   int      `json:"damage"`
	Produces []string `json:"produces,omitempty"`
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
	ID       string `json:"id"`
	Faction  string `json:"faction"`
	Name     string `json:"name"`
	Desc     string `json:"desc"`
	Building string `json:"building"`
	Upgrade  string `json:"upgrade"`
	Unlock   string `json:"unlock,omitempty"`
	Cost     int    `json:"cost"`
	Seconds  int    `json:"seconds"`
}

type TechState struct {
	ID       string  `json:"id"`
	State    string  `json:"state"`
	Progress float64 `json:"progress"`
}

type Option struct {
	ID         string      `json:"id"`
	Name       string      `json:"name"`
	Desc       string      `json:"desc"`
	Objectives []Objective `json:"objectives,omitempty"`
}
type Rules struct {
	Sites        map[string]map[string]Spec `json:"sites"`
	Rosters      map[string]map[string]Spec `json:"rosters,omitempty"`
	Maps         []Option                   `json:"maps"`
	Factions     []Option                   `json:"factions"`
	Kinds        map[string]Spec            `json:"kinds"`
	Technologies []Technology               `json:"technologies"`
	Goal         int                        `json:"goal"` // team relay score for win
}

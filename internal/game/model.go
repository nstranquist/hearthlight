package game

import "time"

const (
	WorldMin      = -58.0
	WorldMax      = 58.0
	TickRate      = 20
	SnapshotRate  = 10
	WalkSpeed     = 7.0
	RunSpeed      = 11.0
	InteractRange = 6.0
	InputTimeout  = 750 * time.Millisecond
)

type Vec2 struct {
	X float64 `json:"x"`
	Z float64 `json:"z"`
}

type InputState struct {
	DX         float64
	DZ         float64
	Running    bool
	Seq        uint64
	ReceivedAt time.Time
}

type Player struct {
	ID        string         `json:"id"`
	Name      string         `json:"name"`
	Color     string         `json:"color"`
	X         float64        `json:"x"`
	Z         float64        `json:"z"`
	Direction float64        `json:"direction"`
	Moving    bool           `json:"moving"`
	Running   bool           `json:"running"`
	Coins     int            `json:"coins"`
	Level     int            `json:"level"`
	XP        int            `json:"xp"`
	Inventory map[string]int `json:"inventory"`
	Hobbies   map[string]int `json:"hobbies"`
	Quests    []Quest        `json:"quests"`
	QuestDay  string         `json:"questDay"`
	Pet       string         `json:"pet"`
	PetBond   int            `json:"petBond"`
	Online    bool           `json:"online"`
	LastSeq   uint64         `json:"lastSeq"`
	LastSeen  time.Time      `json:"lastSeen"`
	input     InputState
	lastChat  time.Time
	lastAct   time.Time
}

type Crop struct {
	ID        string    `json:"id"`
	X         float64   `json:"x"`
	Z         float64   `json:"z"`
	State     string    `json:"state"`
	Kind      string    `json:"kind,omitempty"`
	Stage     int       `json:"stage"`
	Watered   bool      `json:"watered"`
	OwnerID   string    `json:"ownerId,omitempty"`
	Quality   int       `json:"quality,omitempty"`
	Waterings int       `json:"waterings,omitempty"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type Furniture struct {
	ID       string  `json:"id"`
	OwnerID  string  `json:"ownerId"`
	Kind     string  `json:"kind"`
	X        float64 `json:"x"`
	Z        float64 `json:"z"`
	Rotation float64 `json:"rotation"`
}

type Collectible struct {
	ID          string    `json:"id"`
	Kind        string    `json:"kind"`
	X           float64   `json:"x"`
	Z           float64   `json:"z"`
	AvailableAt time.Time `json:"availableAt"`
}

type Weather struct {
	Kind      string    `json:"kind"`
	ChangedAt time.Time `json:"changedAt"`
}

type Quest struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Kind     string `json:"kind"`
	Progress int    `json:"progress"`
	Goal     int    `json:"goal"`
	Reward   int    `json:"reward"`
	Claimed  bool   `json:"claimed"`
}

type PersistentState struct {
	SchemaVersion  int                   `json:"schemaVersion"`
	SavedAt        time.Time             `json:"savedAt"`
	Players        map[string]*Player    `json:"players"`
	Crops          map[string]*Crop      `json:"crops"`
	Furniture      map[string]*Furniture `json:"furniture"`
	Weather        Weather               `json:"weather"`
	ClockStartedAt time.Time             `json:"clockStartedAt"`
}

type Snapshot struct {
	Type         string        `json:"type"`
	ServerTime   int64         `json:"serverTime"`
	DayMinute    int           `json:"dayMinute"`
	Weather      Weather       `json:"weather"`
	Players      []PlayerView  `json:"players"`
	Crops        []Crop        `json:"crops"`
	Furniture    []Furniture   `json:"furniture"`
	Collectibles []Collectible `json:"collectibles"`
}

type PlayerView struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Color     string  `json:"color"`
	X         float64 `json:"x"`
	Z         float64 `json:"z"`
	Direction float64 `json:"direction"`
	Moving    bool    `json:"moving"`
	Running   bool    `json:"running"`
	Level     int     `json:"level"`
	Pet       string  `json:"pet,omitempty"`
	PetBond   int     `json:"petBond,omitempty"`
	LastSeq   uint64  `json:"lastSeq"`
}

type Command struct {
	Type     string  `json:"type"`
	Seq      uint64  `json:"seq,omitempty"`
	DX       float64 `json:"dx,omitempty"`
	DZ       float64 `json:"dz,omitempty"`
	Running  bool    `json:"running,omitempty"`
	Action   string  `json:"action,omitempty"`
	Target   string  `json:"target,omitempty"`
	Item     string  `json:"item,omitempty"`
	Text     string  `json:"text,omitempty"`
	Emote    string  `json:"emote,omitempty"`
	X        float64 `json:"x,omitempty"`
	Z        float64 `json:"z,omitempty"`
	Rotation float64 `json:"rotation,omitempty"`
}

type Event struct {
	Type    string      `json:"type"`
	Code    string      `json:"code,omitempty"`
	Message string      `json:"message,omitempty"`
	Player  string      `json:"player,omitempty"`
	Name    string      `json:"name,omitempty"`
	Text    string      `json:"text,omitempty"`
	Emote   string      `json:"emote,omitempty"`
	Payload interface{} `json:"payload,omitempty"`
}

type Welcome struct {
	Type    string         `json:"type"`
	Self    *Player        `json:"self"`
	Quests  []Quest        `json:"quests"`
	Recipes []Recipe       `json:"recipes"`
	Catalog []CatalogEntry `json:"catalog"`
}

type Recipe struct {
	ID          string         `json:"id"`
	Label       string         `json:"label"`
	Kind        string         `json:"kind"`
	Ingredients map[string]int `json:"ingredients"`
	Output      string         `json:"output"`
	Count       int            `json:"count"`
	XP          int            `json:"xp"`
}

type CatalogEntry struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Kind     string `json:"kind"`
	Price    int    `json:"price"`
	Sell     int    `json:"sell"`
	Asset    string `json:"asset"`
	MinLevel int    `json:"minLevel"`
}

type Challenge struct {
	Kind      string
	StartedAt time.Time
	TargetMS  int64
	WindowMS  int64
}

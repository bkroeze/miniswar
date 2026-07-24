package game

import "time"

const (
	ActionActivate        = "activate"
	ActionPlace           = "place"
	ActionMove            = "move"
	ActionPivot           = "pivot"
	ActionAboutFace       = "about_face"
	ActionShoot           = "shoot"
	ActionSkip            = "skip"
	ActionCombatPushback  = "combat_pushback"
	ActionResolveChoice   = "resolve_choice"
	ActionDiscorporate    = "discorporate"
	ActionFireBreath      = "fire_breath"
	ActionPoisonousBreath = "poisonous_breath"
	ActionRequestFork     = "request_fork"

	ChoiceAccept  = "accept"
	ChoiceDecline = "decline"

	PlayerControlHuman  = "human"
	PlayerControlRemote = "remote"

	CombatChoicePushback150 = "pushback_150"
	CombatChoiceWithdraw25  = "withdraw_25"
	CombatChoiceDecline     = "decline"

	UnitStatusDisordered = "disordered"
	UnitStatusBroken     = "broken"

	CombatFaceFront = "front"
	CombatFaceRear  = "rear"
	CombatFaceRight = "right"
	CombatFaceLeft  = "left"

	MovementLimitMM     = 100
	ArenaWidthMM        = 760
	ArenaHeightMM       = 520
	BrokenMoraleRangeMM = 203.2
	DefaultMiniHealth   = 1

	TerrainRough            = "rough"
	TerrainWater            = "water"
	TerrainImpassable       = "impassable"
	TerrainPath             = "path"
	TerrainPassableObstacle = "passable_obstacle"
)

type BaseSize struct {
	WidthMM  int `json:"widthMm"`
	DepthMM  int `json:"depthMm"`
	MaxMinis int `json:"maxMinis"`
	PerRank  int `json:"perRank"`
}

type Setup struct {
	Player1        UnitSetup   `json:"player1"`
	Player2        UnitSetup   `json:"player2"`
	Player1Units   []UnitSetup `json:"player1Units,omitempty"`
	Player2Units   []UnitSetup `json:"player2Units,omitempty"`
	Player1ArmyID  string      `json:"player1ArmyId,omitempty"`
	Player2ArmyID  string      `json:"player2ArmyId,omitempty"`
	BattlemapID    string      `json:"battlemapId,omitempty"`
	Battlemap      Battlemap   `json:"battlemap,omitempty"`
	Player1Control string      `json:"player1Control,omitempty"`
	Player2Control string      `json:"player2Control,omitempty"`
}

type UnitSetup struct {
	BaseWidthMM      int         `json:"baseWidthMm"`
	BaseDepthMM      int         `json:"baseDepthMm"`
	Count            int         `json:"count"`
	Name             string      `json:"name,omitempty"`
	CatalogUnitID    string      `json:"catalogUnitId,omitempty"`
	Nation           string      `json:"nation,omitempty"`
	Race             string      `json:"race,omitempty"`
	ArmyID           string      `json:"armyId,omitempty"`
	ArmyUnitID       string      `json:"armyUnitId,omitempty"`
	MaxHealth        int         `json:"maxHealth,omitempty"`
	CurrentHealth    int         `json:"currentHealth,omitempty"`
	CurrentHealthSet bool        `json:"-"`
	Stats            UnitStats   `json:"stats,omitempty"`
	Special          []string    `json:"special,omitempty"`
	Equipment        []string    `json:"equipment,omitempty"`
	Attachments      []MiniSetup `json:"attachments,omitempty"`
}

// MiniSetup is the complete profile of one character attached to a parent unit.
// Attachments are additional figures; UnitSetup.Count remains the ordinary rank count.
type MiniSetup struct {
	Name             string    `json:"name,omitempty"`
	CatalogUnitID    string    `json:"catalogUnitId,omitempty"`
	Nation           string    `json:"nation,omitempty"`
	Race             string    `json:"race,omitempty"`
	ArmyUnitID       string    `json:"armyUnitId,omitempty"`
	MaxHealth        int       `json:"maxHealth,omitempty"`
	CurrentHealth    int       `json:"currentHealth,omitempty"`
	CurrentHealthSet bool      `json:"-"`
	Stats            UnitStats `json:"stats,omitempty"`
	Special          []string  `json:"special,omitempty"`
	Equipment        []string  `json:"equipment,omitempty"`
}

type UnitStats struct {
	A   int `json:"a"`
	M   int `json:"m"`
	F   int `json:"f"`
	S   int `json:"s"`
	D   int `json:"d"`
	CD  int `json:"cd"`
	H   int `json:"h"`
	Pts int `json:"pts"`
}

type Game struct {
	ID                  string               `json:"id"`
	ParentGameID        string               `json:"parentGameId,omitempty"`
	SelectedGameID      string               `json:"selectedGameId,omitempty"`
	ForkStep            int                  `json:"forkStep"`
	StateVersion        int64                `json:"stateVersion"`
	Round               int                  `json:"round"`
	ActivePlayer        int                  `json:"activePlayer"`
	FirstPlayer         int                  `json:"firstPlayer"`
	Phase               string               `json:"phase"`
	WinnerPlayerID      int                  `json:"winnerPlayerId,omitempty"`
	PlacementIndex      int                  `json:"placementIndex"`
	CurrentActivation   *Activation          `json:"currentActivation,omitempty"`
	Units               []Unit               `json:"units"`
	ActionHistory       []ActionRecord       `json:"actionHistory"`
	Snapshots           []SnapshotRecord     `json:"snapshots,omitempty"`
	CreatedAt           time.Time            `json:"createdAt"`
	RandomSeed          int64                `json:"randomSeed"`
	RandomRollIndex     int                  `json:"randomRollIndex"`
	OpeningInitiativeD2 int                  `json:"openingInitiativeD2"`
	Battlemap           Battlemap            `json:"battlemap"`
	Engagements         []CombatEngagement   `json:"engagements,omitempty"`
	PendingCombatChoice *PendingCombatChoice `json:"pendingCombatChoice,omitempty"`
	PendingChoice       *PendingChoice       `json:"pendingChoice,omitempty"`
	PendingForkRequest  *PendingForkRequest  `json:"pendingForkRequest,omitempty"`
	CommandChain        *CommandChain        `json:"commandChain,omitempty"`
	StagedResolution    *StagedResolution    `json:"stagedResolution,omitempty"`
}

type Battlemap struct {
	ID        string        `json:"id"`
	Name      string        `json:"name"`
	WidthMM   float64       `json:"widthMm"`
	HeightMM  float64       `json:"heightMm"`
	Terrains  []TerrainZone `json:"terrains"`
	IsBuiltin bool          `json:"isBuiltin,omitempty"`
}

type TerrainZone struct {
	ID     string  `json:"id"`
	Type   string  `json:"type"`
	Label  string  `json:"label"`
	Shape  string  `json:"shape"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

type Unit struct {
	ID                 string      `json:"id"`
	PlayerID           int         `json:"playerId"`
	Name               string      `json:"name"`
	CatalogUnitID      string      `json:"catalogUnitId,omitempty"`
	Nation             string      `json:"nation,omitempty"`
	Race               string      `json:"race,omitempty"`
	ArmyID             string      `json:"armyId,omitempty"`
	ArmyUnitID         string      `json:"armyUnitId,omitempty"`
	MaxHealth          int         `json:"maxHealth,omitempty"`
	CurrentHealth      int         `json:"currentHealth,omitempty"`
	CurrentHealthSet   bool        `json:"-"`
	Stats              UnitStats   `json:"stats,omitempty"`
	Special            []string    `json:"special,omitempty"`
	Equipment          []string    `json:"equipment,omitempty"`
	Base               BaseSize    `json:"base"`
	ActivationNumber   int         `json:"activationNumber"`
	MovementLimitMM    int         `json:"movementLimitMm"`
	X                  float64     `json:"x"`
	Y                  float64     `json:"y"`
	FacingDeg          int         `json:"facingDeg"`
	Placed             bool        `json:"placed"`
	Disordered         bool        `json:"disordered,omitempty"`
	LastActivatedRound int         `json:"lastActivatedRound,omitempty"`
	Broken             bool        `json:"broken,omitempty"`
	OfficerDeaths      int         `json:"officerDeaths,omitempty"`
	Tags               []StatusTag `json:"tags,omitempty"`
	Minis              []Mini      `json:"minis"`
}

type Mini struct {
	Key                string      `json:"key"`
	UnitID             string      `json:"unitId"`
	Index              int         `json:"index"`
	Rank               int         `json:"rank"`
	File               int         `json:"file"`
	RelX               float64     `json:"relX"`
	RelY               float64     `json:"relY"`
	WidthMM            int         `json:"widthMm"`
	DepthMM            int         `json:"depthMm"`
	IsOfficer          bool        `json:"isOfficer"`
	IsTemporaryOfficer bool        `json:"isTemporaryOfficer,omitempty"`
	IsAttachment       bool        `json:"isAttachment,omitempty"`
	Name               string      `json:"name,omitempty"`
	CatalogUnitID      string      `json:"catalogUnitId,omitempty"`
	Nation             string      `json:"nation,omitempty"`
	Race               string      `json:"race,omitempty"`
	ArmyUnitID         string      `json:"armyUnitId,omitempty"`
	MaxHealth          int         `json:"maxHealth,omitempty"`
	Stats              UnitStats   `json:"stats,omitempty"`
	Special            []string    `json:"special,omitempty"`
	Equipment          []string    `json:"equipment,omitempty"`
	Tags               []StatusTag `json:"tags,omitempty"`
	HealthRemaining    int         `json:"healthRemaining,omitempty"`
	Removed            bool        `json:"removed,omitempty"`
}

type StatusTag struct {
	Name         string `json:"name"`
	ExpiresRound int    `json:"expiresRound,omitempty"`
	SourceUnitID string `json:"sourceUnitId,omitempty"`
	Value        int    `json:"value,omitempty"`
}

type CombatEngagement struct {
	ID                 string  `json:"id"`
	AttackerUnitID     string  `json:"attackerUnitId"`
	DefenderUnitID     string  `json:"defenderUnitId"`
	DefenderFace       string  `json:"defenderFace"`
	DefenderFortified  bool    `json:"defenderFortified,omitempty"`
	AxisDX             float64 `json:"axisDx"`
	AxisDY             float64 `json:"axisDy"`
	Round              int     `json:"round"`
	CreatedActionIndex int     `json:"createdActionIndex"`
	Active             bool    `json:"active"`
}

type PendingCombatChoice struct {
	EngagementID      string   `json:"engagementId"`
	WinningPlayerID   int      `json:"winningPlayerId"`
	WinningUnitID     string   `json:"winningUnitId"`
	WinningIsAttacker bool     `json:"winningIsAttacker"`
	LosingUnitID      string   `json:"losingUnitId"`
	Choices           []string `json:"choices"`
	AxisDX            float64  `json:"axisDx"`
	AxisDY            float64  `json:"axisDy"`
	SourceActionIndex int      `json:"sourceActionIndex"`
}

// PendingChoice is a JSON-visible decision that blocks unrelated actions until resolved.
type PendingChoice struct {
	Kind     string         `json:"kind"`
	PlayerID int            `json:"playerId"`
	UnitID   string         `json:"unitId,omitempty"`
	Prompt   string         `json:"prompt"`
	Options  []ChoiceOption `json:"options"`
}

type ChoiceOption struct {
	ID            string `json:"id"`
	Label         string `json:"label"`
	TargetUnitID  string `json:"targetUnitId,omitempty"`
	TargetMiniKey string `json:"targetMiniKey,omitempty"`
	DieIndex      *int   `json:"dieIndex,omitempty"`
	Value         *int   `json:"value,omitempty"`
}

type PendingForkRequest struct {
	RequesterPlayerID int `json:"requesterPlayerId"`
	ResponderPlayerID int `json:"responderPlayerId"`
	Step              int `json:"step"`
}

type CommandChain struct {
	RootUnitID           string       `json:"rootUnitId"`
	CommanderMiniKey     string       `json:"commanderMiniKey,omitempty"`
	Remaining            int          `json:"remaining"`
	ActivatedUnitIDs     []string     `json:"activatedUnitIds"`
	SuspendedActivations []Activation `json:"suspendedActivations,omitempty"`
}

// StagedResolution preserves every rolled-but-not-applied attack across explicit choices and rewind.
type StagedResolution struct {
	Kind             string             `json:"kind"`
	Stage            string             `json:"stage"`
	Request          ActionRequest      `json:"request"`
	ActionIndex      int                `json:"actionIndex"`
	ActiveUnitID     string             `json:"activeUnitId,omitempty"`
	Engagement       *CombatEngagement  `json:"engagement,omitempty"`
	Shoot            *ShootResult       `json:"shoot,omitempty"`
	Combat           *CombatRoundResult `json:"combat,omitempty"`
	ShieldingLevel   int                `json:"shieldingLevel,omitempty"`
	WildChargeUnitID string             `json:"wildChargeUnitId,omitempty"`
}

type CombatRoundResult struct {
	EngagementID  string               `json:"engagementId"`
	Attacker      CombatSideResult     `json:"attacker"`
	Defender      CombatSideResult     `json:"defender"`
	Casualties    []CasualtyResult     `json:"casualties,omitempty"`
	MoraleTests   []MoraleTestResult   `json:"moraleTests,omitempty"`
	BrokenUnits   []string             `json:"brokenUnits,omitempty"`
	WinnerUnitID  string               `json:"winnerUnitId,omitempty"`
	PendingChoice *PendingCombatChoice `json:"pendingChoice,omitempty"`
	TiePushback   []CombatChoiceResult `json:"tiePushback,omitempty"`
}

type CombatSideResult struct {
	UnitID                 string           `json:"unitId"`
	PlayerID               int              `json:"playerId"`
	ContactFace            string           `json:"contactFace"`
	DiceCount              int              `json:"diceCount"`
	TargetNumber           int              `json:"targetNumber"`
	Modifiers              []CombatModifier `json:"modifiers"`
	Rolls                  []int            `json:"rolls"`
	Dice                   []AnnotatedDie   `json:"dice"`
	ShieldingDiceLost      int              `json:"shieldingDiceLost,omitempty"`
	ChampionChoiceResolved bool             `json:"championChoiceResolved,omitempty"`
	ChampionTargetOfficer  bool             `json:"championTargetOfficer,omitempty"`
	ChampionDieIndex       *int             `json:"championDieIndex,omitempty"`
	Hits                   int              `json:"hits"`
}

type AnnotatedDie struct {
	Index        int    `json:"index"`
	Value        int    `json:"value"`
	Kind         string `json:"kind"`
	Hits         int    `json:"hits"`
	RerolledFrom *int   `json:"rerolledFrom,omitempty"`
}

type CombatModifier struct {
	Label string `json:"label"`
	Value int    `json:"value"`
}

type MoveResult struct {
	Status         string             `json:"status"`
	DistanceMM     float64            `json:"distanceMm"`
	DefenderUnitID string             `json:"defenderUnitId,omitempty"`
	DefenderFace   string             `json:"defenderFace,omitempty"`
	EngagementID   string             `json:"engagementId,omitempty"`
	Combat         *CombatRoundResult `json:"combat,omitempty"`
}

type ShootResult struct {
	TargetUnitID     string             `json:"targetUnitId"`
	Weapon           string             `json:"weapon"`
	RangeMM          float64            `json:"rangeMm"`
	RangeLimitMM     float64            `json:"rangeLimitMm"`
	LOS              LineOfSightResult  `json:"los"`
	UsedIndirect     bool               `json:"usedIndirect,omitempty"`
	ShieldingLevel   int                `json:"shieldingLevel,omitempty"`
	DiceCount        int                `json:"diceCount"`
	TargetNumber     int                `json:"targetNumber"`
	Modifiers        []CombatModifier   `json:"modifiers"`
	Rolls            []int              `json:"rolls"`
	Dice             []AnnotatedDie     `json:"dice"`
	ChampionDieIndex *int               `json:"championDieIndex,omitempty"`
	Hits             int                `json:"hits"`
	Casualties       []CasualtyResult   `json:"casualties,omitempty"`
	MoraleTests      []MoraleTestResult `json:"moraleTests,omitempty"`
	BrokenUnits      []string           `json:"brokenUnits,omitempty"`
	TargetRemoved    bool               `json:"targetRemoved,omitempty"`
	TagsApplied      []StatusTag        `json:"tagsApplied,omitempty"`
}

type LineOfSightResult struct {
	OK              bool     `json:"ok"`
	TargetFacing    string   `json:"targetFacing,omitempty"`
	RequiredFigures int      `json:"requiredFigures,omitempty"`
	VisibleFigures  int      `json:"visibleFigures,omitempty"`
	VisibleMiniKeys []string `json:"visibleMiniKeys,omitempty"`
	Indirect        bool     `json:"indirect,omitempty"`
	BlockedBy       string   `json:"blockedBy,omitempty"`
}

type LegalAction struct {
	Type               string            `json:"type"`
	PlayerID           int               `json:"playerId,omitempty"`
	UnitID             string            `json:"unitId,omitempty"`
	Targets            []ShootTarget     `json:"targets,omitempty"`
	ActionTargets      []ActionTarget    `json:"actionTargets,omitempty"`
	Options            []ActionOption    `json:"options,omitempty"`
	Parameters         []ActionParameter `json:"parameters,omitempty"`
	RequiresPosition   bool              `json:"requiresPosition,omitempty"`
	MaxDistanceMM      float64           `json:"maxDistanceMm,omitempty"`
	MinEnemyDistanceMM float64           `json:"minEnemyDistanceMm,omitempty"`
}

// ActionOption is a directly submitable request plus any values the client must supply.
type ActionOption struct {
	ID         string            `json:"id"`
	Label      string            `json:"label"`
	Request    ActionRequest     `json:"request"`
	Parameters []ActionParameter `json:"parameters,omitempty"`
}

// ActionParameter describes one value required to complete an ActionOption request.
type ActionParameter struct {
	Name             string   `json:"name"`
	Type             string   `json:"type"`
	Unit             string   `json:"unit,omitempty"`
	Required         bool     `json:"required"`
	Minimum          *float64 `json:"minimum,omitempty"`
	ExclusiveMinimum bool     `json:"exclusiveMinimum,omitempty"`
	Maximum          *float64 `json:"maximum,omitempty"`
	Enum             []string `json:"enum,omitempty"`
}

// AgentDecision is the normalized next decision for a browser-free game client.
type AgentDecision struct {
	Kind     string         `json:"kind"`
	PlayerID int            `json:"playerId,omitempty"`
	UnitID   string         `json:"unitId,omitempty"`
	Prompt   string         `json:"prompt"`
	Method   string         `json:"method,omitempty"`
	Endpoint string         `json:"endpoint,omitempty"`
	Options  []ActionOption `json:"options,omitempty"`
}

// ActionTarget describes a target accepted by a targeted action.
type ActionTarget struct {
	UnitID       string             `json:"unitId,omitempty"`
	MiniKey      string             `json:"miniKey,omitempty"`
	Center       Position           `json:"center,omitempty"`
	RangeMM      float64            `json:"rangeMm,omitempty"`
	RangeLimitMM float64            `json:"rangeLimitMm,omitempty"`
	LOS          *LineOfSightResult `json:"los,omitempty"`
}

type ShootTarget struct {
	UnitID          string            `json:"unitId"`
	Weapon          string            `json:"weapon"`
	RangeMM         float64           `json:"rangeMm"`
	RangeLimitMM    float64           `json:"rangeLimitMm"`
	LOS             LineOfSightResult `json:"los"`
	Center          Position          `json:"center"`
	CanUseIndirect  bool              `json:"canUseIndirect,omitempty"`
	SpotterUnitIDs  []string          `json:"spotterUnitIds,omitempty"`
	ClosestEligible bool              `json:"closestEligible,omitempty"`
}

type CasualtyResult struct {
	UnitID                 string `json:"unitId"`
	MiniKey                string `json:"miniKey"`
	Damage                 int    `json:"damage"`
	HealthBefore           int    `json:"healthBefore"`
	HealthAfter            int    `json:"healthAfter"`
	Removed                bool   `json:"removed"`
	WasOfficer             bool   `json:"wasOfficer"`
	OfficerDied            bool   `json:"officerDied,omitempty"`
	PromotedOfficerMiniKey string `json:"promotedOfficerMiniKey,omitempty"`
}

type CombatChoiceResult struct {
	Choice              string   `json:"choice"`
	MovingUnitID        string   `json:"movingUnitId,omitempty"`
	RequestedDistanceMM float64  `json:"requestedDistanceMm,omitempty"`
	MovedDistanceMM     float64  `json:"movedDistanceMm,omitempty"`
	AxisDX              float64  `json:"axisDx,omitempty"`
	AxisDY              float64  `json:"axisDy,omitempty"`
	Start               Position `json:"start,omitempty"`
	End                 Position `json:"end,omitempty"`
	StoppedBy           string   `json:"stoppedBy,omitempty"`
}

type Position struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type MoraleTestResult struct {
	UnitID       string           `json:"unitId"`
	Rolls        []int            `json:"rolls"`
	TargetNumber int              `json:"targetNumber"`
	Modifiers    []CombatModifier `json:"modifiers"`
	Passed       bool             `json:"passed"`
	Cascade      bool             `json:"cascade"`
	Outcome      string           `json:"outcome"`
}

type Activation struct {
	UnitID                string   `json:"unitId"`
	PlayerID              int      `json:"playerId"`
	Success               bool     `json:"success"`
	LimitedToSimpleAction bool     `json:"limitedToSimpleAction,omitempty"`
	ActionsRemaining      int      `json:"actionsRemaining"`
	MovesTaken            int      `json:"movesTaken"`
	ShotsTaken            int      `json:"shotsTaken"`
	Roll                  []int    `json:"roll"`
	TargetNumber          int      `json:"targetNumber,omitempty"`
	UsedSpecialAbilities  []string `json:"usedSpecialAbilities,omitempty"`
	IsCommandFollowUp     bool     `json:"isCommandFollowUp,omitempty"`
}

type ActionRecord struct {
	Index     int       `json:"index"`
	Round     int       `json:"round"`
	Type      string    `json:"type"`
	PlayerID  int       `json:"playerId"`
	UnitID    string    `json:"unitId,omitempty"`
	Request   any       `json:"request,omitempty"`
	Result    any       `json:"result,omitempty"`
	Messages  []string  `json:"messages"`
	CreatedAt time.Time `json:"createdAt"`
}

type SnapshotRecord struct {
	Index     int       `json:"index"`
	GameJSON  string    `json:"-"`
	CreatedAt time.Time `json:"createdAt"`
}

type PlayerAccessCredential struct {
	PlayerID    int    `json:"playerId"`
	Control     string `json:"control"`
	JoinKey     string `json:"joinKey,omitempty"`
	AccessToken string `json:"accessToken,omitempty"`
}

type APIResponse struct {
	OK           bool           `json:"ok"`
	Game         *Game          `json:"game,omitempty"`
	Games        []GameSummary  `json:"games,omitempty"`
	Action       *ActionRecord  `json:"action,omitempty"`
	Roll         []int          `json:"roll,omitempty"`
	StateVersion int64          `json:"stateVersion,omitempty"`
	Decision     *AgentDecision `json:"decision,omitempty"`
	Preview      bool           `json:"preview,omitempty"`
	LegalActions []string       `json:"legalActions,omitempty"`
	// LegalActionDetails carries complete request options and constraints for automation clients.
	LegalActionDetails []LegalAction `json:"legalActionDetails,omitempty"`
	// ReadOnly marks historical step responses that clients should not mutate.
	ReadOnly       bool                     `json:"readOnly,omitempty"`
	Messages       []string                 `json:"messages"`
	Errors         []string                 `json:"errors,omitempty"`
	PlayerID       int                      `json:"playerId,omitempty"`
	AccessToken    string                   `json:"accessToken,omitempty"`
	PlayerAccess   []PlayerAccessCredential `json:"playerAccess,omitempty"`
	AccessRequired bool                     `json:"accessRequired,omitempty"`
	Timeline       []ActionRecord           `json:"timeline,omitempty"`
	CurrentStep    int                      `json:"currentStep"`
	ViewStep       int                      `json:"viewStep"`
}

type GameSummary struct {
	ID             string `json:"id"`
	StateVersion   int64  `json:"stateVersion"`
	ParentGameID   string `json:"parentGameId,omitempty"`
	ForkStep       int    `json:"forkStep"`
	CreatedAt      string `json:"createdAt"`
	UpdatedAt      string `json:"updatedAt"`
	Status         string `json:"status"`
	WinnerPlayerID int    `json:"winnerPlayerId"`
	Round          int    `json:"round"`
	Phase          string `json:"phase"`
	ActivePlayer   int    `json:"activePlayer"`
	BattlemapID    string `json:"battlemapId"`
	Battlemap      string `json:"battlemap"`
	ActionCount    int    `json:"actionCount"`
	SnapshotCount  int    `json:"snapshotCount"`
	Player1Race    string `json:"player1Race"`
	Player1Points  int    `json:"player1Points"`
	Player2Race    string `json:"player2Race"`
	Player2Points  int    `json:"player2Points"`
}

type ActivateRequest struct {
	ExpectedStateVersion int64  `json:"expectedStateVersion"`
	PlayerID             int    `json:"playerId"`
	UnitID               string `json:"unitId"`
}

type PlacementRequest struct {
	ExpectedStateVersion int64   `json:"expectedStateVersion"`
	PlayerID             int     `json:"playerId"`
	UnitID               string  `json:"unitId"`
	X                    float64 `json:"x"`
	Y                    float64 `json:"y"`
	FacingDeg            *int    `json:"facingDeg,omitempty"`
}

type ActionRequest struct {
	ExpectedStateVersion int64   `json:"expectedStateVersion"`
	PlayerID             int     `json:"playerId"`
	UnitID               string  `json:"unitId,omitempty"`
	Type                 string  `json:"type"`
	Direction            string  `json:"direction,omitempty"`
	DistanceMM           float64 `json:"distanceMm,omitempty"`
	FacingDeg            int     `json:"facingDeg,omitempty"`
	AnchorKey            string  `json:"anchorKey,omitempty"`
	CombatChoice         string  `json:"combatChoice,omitempty"`
	Choice               string  `json:"choice,omitempty"`
	TargetUnitID         string  `json:"targetUnitId,omitempty"`
	TargetMiniKey        string  `json:"targetMiniKey,omitempty"`
	X                    float64 `json:"x,omitempty"`
	Y                    float64 `json:"y,omitempty"`
	UseIndirect          bool    `json:"useIndirect,omitempty"`
	ShieldingLevel       *int    `json:"shieldingLevel,omitempty"`
	DieIndex             *int    `json:"dieIndex,omitempty"`
}

type RewindRequest struct {
	ExpectedStateVersion int64 `json:"expectedStateVersion"`
	ActionIndex          int   `json:"actionIndex"`
}

type ForkRequest struct {
	ExpectedStateVersion int64 `json:"expectedStateVersion"`
	PlayerID             int   `json:"playerId"`
	Step                 int   `json:"step"`
}

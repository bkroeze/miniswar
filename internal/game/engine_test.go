package game

import (
	"math"
	"testing"
)

func TestNewGameLayoutsAndOfficer(t *testing.T) {
	engine := NewEngine(1)
	g, err := engine.NewGame(Setup{
		Player1: UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 7},
		Player2: UnitSetup{BaseWidthMM: 50, BaseDepthMM: 50, Count: 3},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Units[0].Minis) != 7 {
		t.Fatalf("got %d minis", len(g.Units[0].Minis))
	}
	officers := 0
	for _, mini := range g.Units[0].Minis {
		if mini.IsOfficer {
			officers++
			if mini.Rank != 0 {
				t.Fatalf("officer not in front rank: %+v", mini)
			}
		}
	}
	if officers != 1 {
		t.Fatalf("got %d officers", officers)
	}
	if g.Units[0].Minis[0].Key != "p1-u1-m01" {
		t.Fatalf("unstable key: %s", g.Units[0].Minis[0].Key)
	}
}

func mathRound(v float64) float64 {
	return math.Round(v*1000000) / 1000000
}

func TestOfficerExistsForSmallUnits(t *testing.T) {
	engine := NewEngine(1)
	for _, count := range []int{1, 2} {
		g, err := engine.NewGame(Setup{
			Player1: UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: count},
			Player2: UnitSetup{BaseWidthMM: 50, BaseDepthMM: 100, Count: 1},
		})
		if err != nil {
			t.Fatal(err)
		}
		officers := 0
		for _, mini := range g.Units[0].Minis {
			if mini.IsOfficer {
				officers++
			}
		}
		if officers != 1 {
			t.Fatalf("count %d got %d officers", count, officers)
		}
	}
}

func TestNewGameSetsMovementLimitFromMovementStat(t *testing.T) {
	engine := NewEngine(1)
	g, err := engine.NewGame(Setup{
		Player1: UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5, Stats: UnitStats{M: 3}},
		Player2: UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5, Stats: UnitStats{M: 5}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if g.Units[0].MovementLimitMM != 75 {
		t.Fatalf("player 1 movement limit = %d, want M 3 * 25mm", g.Units[0].MovementLimitMM)
	}
	if g.Units[1].MovementLimitMM != 125 {
		t.Fatalf("player 2 movement limit = %d, want M 5 * 25mm", g.Units[1].MovementLimitMM)
	}
}

func TestNewGameCarriesRosterCurrentHealthIntoMinis(t *testing.T) {
	engine := NewEngine(1)
	g, err := engine.NewGame(Setup{
		Player1: UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5, MaxHealth: 4, CurrentHealth: 2, CurrentHealthSet: true, Stats: UnitStats{H: 4}},
		Player2: UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5, MaxHealth: 4, CurrentHealth: 4, CurrentHealthSet: true, Stats: UnitStats{H: 4}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, mini := range g.Units[0].Minis {
		if mini.HealthRemaining != 2 {
			t.Fatalf("mini health = %d, want roster current health 2", mini.HealthRemaining)
		}
	}
}

func TestNewGameCarriesZeroRosterHealthAsRemovedMinis(t *testing.T) {
	engine := NewEngine(1)
	g, err := engine.NewGame(Setup{
		Player1: UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5, MaxHealth: 4, CurrentHealth: 0, CurrentHealthSet: true, Stats: UnitStats{H: 4}},
		Player2: UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5, MaxHealth: 4, CurrentHealth: 4, CurrentHealthSet: true, Stats: UnitStats{H: 4}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if activeMiniCount(g.Units[0]) != 0 {
		t.Fatalf("zero-health roster unit active minis = %d, want 0", activeMiniCount(g.Units[0]))
	}
	for _, mini := range g.Units[0].Minis {
		if mini.HealthRemaining != 0 || !mini.Removed {
			t.Fatalf("zero-health mini should remain removed, got %+v", mini)
		}
	}
	if unitID, ok := placementUnitID(g); !ok || unitID != "u2" {
		t.Fatalf("placement should skip zero-health unit, got %q ok=%v", unitID, ok)
	}
	if g.ActivePlayer != 2 {
		t.Fatalf("active player = %d, want only fieldable player 2", g.ActivePlayer)
	}
	if _, err := engine.PlaceUnit(g, PlacementRequest{PlayerID: 2, UnitID: "u2", X: 300, Y: 300}); err != nil {
		t.Fatal(err)
	}
	if g.Phase != "complete" || g.WinnerPlayerID != 2 {
		t.Fatalf("single fieldable player should win after setup: phase=%q winner=%d", g.Phase, g.WinnerPlayerID)
	}
}

func TestNewGameUsesDistinctRandomSeeds(t *testing.T) {
	engine := NewEngine(1)
	first, err := engine.NewGame(Setup{
		Player1: UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5},
		Player2: UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5},
	})
	if err != nil {
		t.Fatal(err)
	}
	second, err := engine.NewGame(Setup{
		Player1: UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5},
		Player2: UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5},
	})
	if err != nil {
		t.Fatal(err)
	}
	if first.RandomSeed == second.RandomSeed {
		t.Fatalf("game random seeds should differ, both were %d", first.RandomSeed)
	}
}

func TestInvalidBaseAndCount(t *testing.T) {
	engine := NewEngine(1)
	_, err := engine.NewGame(Setup{
		Player1: UnitSetup{BaseWidthMM: 50, BaseDepthMM: 100, Count: 2},
		Player2: UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1},
	})
	if err == nil {
		t.Fatal("expected validation error")
	}
}

func TestActivationAndMove(t *testing.T) {
	engine := NewEngine(3)
	g, err := engine.NewGame(Setup{
		Player1: UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5},
		Player2: UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5},
	})
	if err != nil {
		t.Fatal(err)
	}
	placeDefaultUnits(g)
	unit := firstUnitForPlayer(g, g.ActivePlayer)
	_, _, err = engine.Activate(g, ActivateRequest{PlayerID: g.ActivePlayer, UnitID: unit.ID})
	if err != nil {
		t.Fatal(err)
	}
	beforeX := unit.X
	beforeY := unit.Y
	_, err = engine.ApplyAction(g, ActionRequest{PlayerID: unit.PlayerID, UnitID: unit.ID, Type: ActionMove, Direction: "forward", DistanceMM: 20})
	if err != nil {
		t.Fatal(err)
	}
	updated, _ := findUnit(g, unit.ID)
	if updated.X != beforeX {
		t.Fatalf("facing 0 should not change x: before %v after %v", beforeX, updated.X)
	}
	if updated.Y != beforeY-20 {
		t.Fatalf("facing 0 should move north/up: before %v after %v", beforeY, updated.Y)
	}
}

func TestActivationRollsReplayFromRestoredRandomProgress(t *testing.T) {
	engine := NewEngine(17)
	g, err := engine.NewGame(Setup{
		Player1: UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5},
		Player2: UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5},
	})
	if err != nil {
		t.Fatal(err)
	}
	placeDefaultUnits(g)
	unit := firstUnitForPlayer(g, g.ActivePlayer)
	before, err := Snapshot(g)
	if err != nil {
		t.Fatal(err)
	}
	_, firstRoll, err := engine.Activate(g, ActivateRequest{PlayerID: g.ActivePlayer, UnitID: unit.ID})
	if err != nil {
		t.Fatal(err)
	}
	restored, err := Restore(before)
	if err != nil {
		t.Fatal(err)
	}
	_, replayedRoll, err := engine.Activate(restored, ActivateRequest{PlayerID: restored.ActivePlayer, UnitID: unit.ID})
	if err != nil {
		t.Fatal(err)
	}
	if firstRoll[0] != replayedRoll[0] || firstRoll[1] != replayedRoll[1] {
		t.Fatalf("roll replay mismatch: got %v, want %v", replayedRoll, firstRoll)
	}
	if restored.RandomRollIndex != g.RandomRollIndex {
		t.Fatalf("random cursor mismatch: got %d, want %d", restored.RandomRollIndex, g.RandomRollIndex)
	}
}

func TestRestoreNormalizesLegacyCombatDefaults(t *testing.T) {
	restored, err := Restore(`{
		"id":"legacy",
		"round":1,
		"phase":"awaiting_activation",
		"units":[{
			"id":"u1",
			"playerId":1,
			"placed":true,
			"stats":{"h":2},
			"base":{"widthMm":25,"depthMm":25,"perRank":5},
			"minis":[{"key":"m1","widthMm":25,"depthMm":25}]
		}]
	}`)
	if err != nil {
		t.Fatal(err)
	}
	if restored.Engagements == nil {
		t.Fatal("legacy restore should normalize engagements to an empty slice")
	}
	if restored.Units[0].Minis[0].HealthRemaining != 2 {
		t.Fatalf("legacy mini health got %d, want 2", restored.Units[0].Minis[0].HealthRemaining)
	}
}

func TestCompassFacingMovement(t *testing.T) {
	cases := []struct {
		name   string
		facing int
		wantX  float64
		wantY  float64
	}{
		{name: "north", facing: 0, wantX: 100, wantY: 80},
		{name: "east", facing: 90, wantX: 120, wantY: 100},
		{name: "south", facing: 180, wantX: 100, wantY: 120},
		{name: "west", facing: 270, wantX: 80, wantY: 100},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			unit := Unit{X: 100, Y: 100, FacingDeg: tc.facing, MovementLimitMM: MovementLimitMM}
			act := &Activation{}
			_, err := applyMove(&unit, act, ActionRequest{Type: ActionMove, Direction: "forward", DistanceMM: 20}, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			if mathRound(unit.X) != tc.wantX || mathRound(unit.Y) != tc.wantY {
				t.Fatalf("got (%v,%v), want (%v,%v)", unit.X, unit.Y, tc.wantX, tc.wantY)
			}
		})
	}
}

func TestHitsDamageHighestNumberedNonOfficerBeforeOfficer(t *testing.T) {
	unit := formationUnit("u1", 1, 100, 100, 0, 5)
	unit.Stats.H = 2
	for i := range unit.Minis {
		unit.Minis[i].HealthRemaining = 2
	}

	result := applyHitsToUnit(&unit, 9)

	if result.Damage != 9 || result.Removed != 4 {
		t.Fatalf("hit application got damage %d removed %d", result.Damage, result.Removed)
	}
	if len(result.Casualties) == 0 || result.Casualties[0].HealthBefore != 2 || result.Casualties[0].HealthAfter != 1 {
		t.Fatalf("casualty health feedback missing before/after detail: %+v", result.Casualties)
	}
	for _, index := range []int{1, 2, 4, 5} {
		mini := unit.Minis[index-1]
		if !mini.Removed || mini.HealthRemaining != 0 {
			t.Fatalf("mini %d should be removed last-to-first before officer: %+v", index, mini)
		}
	}
	officer := unit.Minis[2]
	if !officer.IsOfficer || officer.Removed || officer.HealthRemaining != 1 {
		t.Fatalf("officer should receive only final leftover damage: %+v", officer)
	}
}

func TestCasualtiesCompactSurvivorsAroundFixedOfficer(t *testing.T) {
	unit := formationUnit("u1", 1, 100, 100, 270, 5)
	officerX, officerY := miniWorldCenter(unit, unit.Minis[2], unit.FacingDeg)

	result := applyHitsToUnit(&unit, 3)

	if result.Removed != 3 {
		t.Fatalf("removed %d minis, want 3", result.Removed)
	}
	for _, index := range []int{2, 4, 5} {
		if !unit.Minis[index-1].Removed {
			t.Fatalf("mini %d should be removed: %+v", index, unit.Minis[index-1])
		}
	}
	officer := unit.Minis[2]
	survivor := unit.Minis[0]
	if !officer.IsOfficer || officer.Rank != 0 || officer.File != 0 {
		t.Fatalf("officer should lead compacted front rank: %+v", officer)
	}
	if survivor.Removed || survivor.Rank != 0 || survivor.File != 1 {
		t.Fatalf("survivor should be adjacent to officer: %+v", survivor)
	}
	gotOfficerX, gotOfficerY := miniWorldCenter(unit, officer, unit.FacingDeg)
	if mathRound(gotOfficerX) != mathRound(officerX) || mathRound(gotOfficerY) != mathRound(officerY) {
		t.Fatalf("officer moved while compacting formation: got (%v,%v), want (%v,%v)", gotOfficerX, gotOfficerY, officerX, officerY)
	}
}

func TestCombatDiceCountUsesActiveFrontRankOrFullRanks(t *testing.T) {
	unit := formationUnit("u1", 1, 100, 100, 0, 10)
	unit.Stats.CD = 2

	if got := combatDiceCount(unit, CombatFaceFront); got != 10 {
		t.Fatalf("front dice got %d, want 10", got)
	}
	if got := combatDiceCount(unit, CombatFaceLeft); got != 4 {
		t.Fatalf("side dice got %d, want 4", got)
	}

	unit.Minis[4].Removed = true
	if got := combatDiceCount(unit, CombatFaceFront); got != 8 {
		t.Fatalf("front dice after casualty got %d, want 8", got)
	}
	if got := combatDiceCount(unit, CombatFaceRight); got != 2 {
		t.Fatalf("side dice after broken rank got %d, want 2", got)
	}
}

func TestCombatTargetNumberRecordsRuleModifiersAndHits(t *testing.T) {
	g := &Game{
		Round: 1,
		ActionHistory: []ActionRecord{
			{Round: 1, Type: ActionActivate, UnitID: "u1"},
		},
	}
	attacker := formationUnit("u1", 1, 100, 100, 0, 10)
	attacker.Stats.A = 6
	attacker.Disordered = true
	defender := formationUnit("u2", 2, 100, 50, 180, 5)
	defender.Stats.D = 11

	target, modifiers := combatTargetNumber(g, attacker, defender, CombatFaceFront, CombatFaceRear, "u2", false)

	if target != 5 {
		t.Fatalf("target got %d, want 5; modifiers=%+v", target, modifiers)
	}
	for _, label := range []string{"ranks", "attacking flank or rear", "defender rear face", "attacker disordered"} {
		if !hasCombatModifier(modifiers, label) {
			t.Fatalf("missing modifier %q in %+v", label, modifiers)
		}
	}
	for _, tc := range []struct {
		roll int
		want int
	}{
		{roll: 4, want: 0},
		{roll: 5, want: 1},
		{roll: 10, want: 2},
		{roll: 15, want: 3},
	} {
		if got := hitsForRoll(tc.roll, 5); got != tc.want {
			t.Fatalf("roll %d got %d hit(s), want %d", tc.roll, got, tc.want)
		}
	}
}

func TestElfGoblinCombatTargetsUseDefenseMinusAttack(t *testing.T) {
	elf := formationUnit("u1", 1, 100, 100, 270, 5)
	elf.Stats = UnitStats{A: 3, D: 9, CD: 1, H: 1}
	goblin := formationUnit("u2", 2, 100, 200, 90, 10)
	goblin.Stats = UnitStats{A: 6, D: 8, CD: 1, H: 1}

	elfTarget, elfModifiers := combatTargetNumber(&Game{Round: 1}, elf, goblin, CombatFaceFront, CombatFaceFront, "u1", false)
	if elfTarget != 5 {
		t.Fatalf("elf target got %d, want 5; modifiers=%+v", elfTarget, elfModifiers)
	}

	goblinTarget, goblinModifiers := combatTargetNumber(&Game{Round: 1}, goblin, elf, CombatFaceFront, CombatFaceFront, "u1", false)
	if goblinTarget != 2 {
		t.Fatalf("goblin target got %d, want 2; modifiers=%+v", goblinTarget, goblinModifiers)
	}

	elfRolls := []int{4, 1, 3, 5, 8}
	elfHits := 0
	for _, roll := range elfRolls {
		elfHits += hitsForRoll(roll, elfTarget)
	}
	if elfHits != 2 {
		t.Fatalf("elf hits got %d, want 2", elfHits)
	}

	goblinRolls := []int{4, 1, 1, 5, 6}
	goblinHits := 0
	for _, roll := range goblinRolls {
		goblinHits += hitsForRoll(roll, goblinTarget)
	}
	if goblinHits != 3 {
		t.Fatalf("goblin hits got %d, want 3", goblinHits)
	}
}

func TestCombatMessagesIncludeTargetNumbers(t *testing.T) {
	messages := combatMessages(CombatRoundResult{
		EngagementID: "combat-test",
		Attacker: CombatSideResult{
			UnitID:       "elf",
			Rolls:        []int{4, 1, 3, 5, 8},
			TargetNumber: 5,
			Hits:         2,
		},
		Defender: CombatSideResult{
			UnitID:       "goblin",
			Rolls:        []int{4, 1, 1, 5, 6},
			TargetNumber: 2,
			Hits:         3,
		},
	})

	if len(messages) == 0 || messages[0] != "Combat combat-test: elf rolled [4 1 3 5 8] vs TN 5 for 2 hit(s); goblin rolled [4 1 1 5 6] vs TN 2 for 3 hit(s)." {
		t.Fatalf("combat message missing target numbers: %#v", messages)
	}
}

func TestMoveIntoCombatCreatesFlushEngagementAndCombatResult(t *testing.T) {
	engine := NewEngine(23)
	g := &Game{
		Round:         1,
		Phase:         "activated",
		ActivePlayer:  1,
		RandomSeed:    23,
		Battlemap:     Battlemaps()[0],
		Engagements:   []CombatEngagement{},
		ActionHistory: []ActionRecord{},
	}
	attacker := formationUnit("u1", 1, 100, 100, 0, 1)
	attacker.Stats = UnitStats{A: 20, D: 20, CD: 1, H: 20}
	setMiniHealth(&attacker, 20)
	defender := formationUnit("u2", 2, 100, 50, 0, 1)
	defender.Stats = UnitStats{A: 1, D: 20, CD: 1, H: 20}
	setMiniHealth(&defender, 20)
	g.Units = []Unit{attacker, defender}
	g.CurrentActivation = &Activation{UnitID: "u1", PlayerID: 1, Success: true, ActionsRemaining: 1}

	rec, err := engine.ApplyAction(g, ActionRequest{PlayerID: 1, UnitID: "u1", Type: ActionMove, Direction: "forward", DistanceMM: 40})
	if err != nil {
		t.Fatal(err)
	}

	result := rec.Result.(map[string]any)
	move := result["movement"].(MoveResult)
	if len(g.Engagements) != 1 || !g.Engagements[0].Active {
		t.Fatalf("expected active engagement, got %+v", g.Engagements)
	}
	if g.Engagements[0].DefenderFace != CombatFaceRear {
		t.Fatalf("defender face got %q, want rear", g.Engagements[0].DefenderFace)
	}
	updated, _ := findUnit(g, "u1")
	if updated.FacingDeg != 0 || unitsMiniRectsOverlap(*updated, updated.X, updated.Y, defender) {
		t.Fatalf("attacker should be flush and non-overlapping: %+v", updated)
	}
	if move.Status != "entered_combat" || move.Combat == nil {
		t.Fatalf("move result did not record combat: %+v", move)
	}
	if len(move.Combat.Attacker.Rolls) != 1 || len(move.Combat.Defender.Rolls) != 1 {
		t.Fatalf("combat rolls not recorded: %+v", move.Combat)
	}
}

func TestAngledSideContactEntersCombat(t *testing.T) {
	engine := NewEngine(44)
	g := &Game{
		Round:         3,
		Phase:         "activated",
		ActivePlayer:  1,
		RandomSeed:    44,
		Battlemap:     Battlemaps()[0],
		Engagements:   []CombatEngagement{},
		ActionHistory: []ActionRecord{},
	}
	attacker := formationUnit("u1", 1, 387.192341, 202.457735, 93, 10)
	attacker.MovementLimitMM = 150
	attacker.Stats = UnitStats{A: 20, D: 20, CD: 1, H: 20}
	setMiniHealth(&attacker, 20)
	defender := formationUnit("u2", 2, 432.4838532554112, 429.9246441530356, 267, 10)
	defender.MovementLimitMM = 125
	defender.Stats = UnitStats{A: 20, D: 20, CD: 1, H: 20}
	setMiniHealth(&defender, 20)
	g.Units = []Unit{attacker, defender}
	g.CurrentActivation = &Activation{UnitID: "u1", PlayerID: 1, Success: true, ActionsRemaining: 1}

	rec, err := engine.ApplyAction(g, ActionRequest{PlayerID: 1, UnitID: "u1", Type: ActionMove, Direction: "forward", DistanceMM: 147})
	if err != nil {
		t.Fatal(err)
	}

	result := rec.Result.(map[string]any)
	move := result["movement"].(MoveResult)
	if move.Status != "entered_combat" {
		t.Fatalf("move status = %q, want entered_combat: %+v", move.Status, move)
	}
	if move.DefenderFace != CombatFaceRight {
		t.Fatalf("defender face = %q, want right", move.DefenderFace)
	}
	updated, _ := findUnit(g, "u1")
	if unitsMiniRectsOverlap(*updated, updated.X, updated.Y, defender) {
		t.Fatal("attacker should be snapped into non-overlapping combat contact")
	}
	if !unitsMiniRectsTouch(*updated, updated.X, updated.Y, defender) && !unitsMiniRectsNearTouch(*updated, updated.X, updated.Y, defender, combatContactToleranceMM) {
		t.Fatal("attacker should be snapped into combat contact")
	}
}

func TestExactEdgeContactEntersCombat(t *testing.T) {
	engine := NewEngine(24)
	g := &Game{
		Round:         1,
		Phase:         "activated",
		ActivePlayer:  1,
		RandomSeed:    24,
		Battlemap:     Battlemaps()[0],
		Engagements:   []CombatEngagement{},
		ActionHistory: []ActionRecord{},
	}
	attacker := formationUnit("u1", 1, 100, 100, 0, 1)
	attacker.Stats = UnitStats{F: 1, D: 1, CD: 1, H: 20}
	defender := formationUnit("u2", 2, 100, 50, 0, 1)
	defender.Stats = UnitStats{F: 1, D: 1, CD: 1, H: 20}
	g.Units = []Unit{attacker, defender}
	g.CurrentActivation = &Activation{UnitID: "u1", PlayerID: 1, Success: true, ActionsRemaining: 1}

	rec, err := engine.ApplyAction(g, ActionRequest{PlayerID: 1, UnitID: "u1", Type: ActionMove, Direction: "forward", DistanceMM: 25})
	if err != nil {
		t.Fatal(err)
	}
	move := rec.Result.(map[string]any)["movement"].(MoveResult)
	if move.Status != "entered_combat" || len(g.Engagements) != 1 {
		t.Fatalf("exact edge contact should enter combat: move=%+v engagements=%+v", move, g.Engagements)
	}
}

func TestMoveIntoCombatAcrossPassableObstacleAddsFortificationModifier(t *testing.T) {
	engine := NewEngine(31)
	g := &Game{
		Round:        1,
		Phase:        "activated",
		ActivePlayer: 1,
		RandomSeed:   31,
		Battlemap: Battlemap{Terrains: []TerrainZone{
			{ID: "fence", Type: TerrainPassableObstacle, Label: "fence", Shape: "rect", X: 95, Y: 70, Width: 35, Height: 8},
		}},
		Engagements:   []CombatEngagement{},
		ActionHistory: []ActionRecord{},
	}
	attacker := formationUnit("u1", 1, 100, 100, 0, 1)
	attacker.Stats = UnitStats{A: 20, D: 20, CD: 1, H: 20}
	setMiniHealth(&attacker, 20)
	defender := formationUnit("u2", 2, 100, 50, 0, 1)
	defender.Stats = UnitStats{A: 1, D: 20, CD: 1, H: 20}
	setMiniHealth(&defender, 20)
	g.Units = []Unit{attacker, defender}
	g.CurrentActivation = &Activation{UnitID: "u1", PlayerID: 1, Success: true, ActionsRemaining: 1}

	rec, err := engine.ApplyAction(g, ActionRequest{PlayerID: 1, UnitID: "u1", Type: ActionMove, Direction: "forward", DistanceMM: 40})
	if err != nil {
		t.Fatal(err)
	}

	if len(g.Engagements) != 1 || !g.Engagements[0].DefenderFortified {
		t.Fatalf("engagement should record defender fortification: %+v", g.Engagements)
	}
	result := rec.Result.(map[string]any)
	move := result["movement"].(MoveResult)
	if move.Combat == nil || !hasCombatModifier(move.Combat.Attacker.Modifiers, "defender behind fortification") {
		t.Fatalf("attacker combat result missing fortification modifier: %+v", move.Combat)
	}
}

func TestCombatChoicePushbackMovesLoserAndClosesEngagement(t *testing.T) {
	engine := NewEngine(37)
	g := combatChoiceGame()
	g.Units[0].Y = 275
	g.Units[1].Y = 250
	loserBeforeY := g.Units[1].Y

	rec, err := engine.ApplyAction(g, ActionRequest{PlayerID: 1, UnitID: "u1", Type: ActionCombatPushback, CombatChoice: CombatChoicePushback150, DistanceMM: 90})
	if err != nil {
		t.Fatal(err)
	}

	if rec.Type != ActionCombatPushback || g.PendingCombatChoice != nil {
		t.Fatalf("choice should record and clear pending state: rec=%+v pending=%+v", rec, g.PendingCombatChoice)
	}
	if g.Engagements[0].Active {
		t.Fatalf("resolved choice should close engagement: %+v", g.Engagements[0])
	}
	if got := mathRound(g.Units[1].Y - loserBeforeY); got != -90 {
		t.Fatalf("loser moved %.0fmm, want -90mm", got)
	}
	choiceResult := rec.Result.(map[string]any)["combatChoice"].(CombatChoiceResult)
	if choiceResult.MovingUnitID != "u2" || choiceResult.RequestedDistanceMM != 90 || choiceResult.MovedDistanceMM != 90 || choiceResult.StoppedBy != "completed" {
		t.Fatalf("structured choice result missing movement detail: %+v", choiceResult)
	}
}

func TestCombatChoicePushbackRequiresDistanceNoMoreThan150(t *testing.T) {
	engine := NewEngine(37)
	for _, distance := range []float64{0, -1, 151} {
		g := combatChoiceGame()
		_, err := engine.ApplyAction(g, ActionRequest{PlayerID: 1, UnitID: "u1", Type: ActionCombatPushback, CombatChoice: CombatChoicePushback150, DistanceMM: distance})
		if err == nil {
			t.Fatalf("distance %.0f should be rejected", distance)
		}
		if g.PendingCombatChoice == nil || !g.Engagements[0].Active {
			t.Fatalf("invalid distance should preserve pending combat state: pending=%+v engagement=%+v", g.PendingCombatChoice, g.Engagements[0])
		}
	}
}

func TestCombatChoiceMovementStopsAtBattlemapEdge(t *testing.T) {
	engine := NewEngine(37)
	g := combatChoiceGame()
	g.Battlemap = Battlemap{ID: "small", Name: "Small", WidthMM: 760, HeightMM: 520}
	g.Units[1].Y = 10

	rec, err := engine.ApplyAction(g, ActionRequest{PlayerID: 1, UnitID: "u1", Type: ActionCombatPushback, CombatChoice: CombatChoicePushback150, DistanceMM: 150})
	if err != nil {
		t.Fatal(err)
	}
	choiceResult := rec.Result.(map[string]any)["combatChoice"].(CombatChoiceResult)
	if choiceResult.MovedDistanceMM != 10 || choiceResult.StoppedBy != "obstacle_or_arena" {
		t.Fatalf("choice movement = %+v, want 10mm stopped by arena edge", choiceResult)
	}
}

func TestCombatChoiceWithdrawMovesWinnerAndRejectsWrongUnit(t *testing.T) {
	engine := NewEngine(38)
	g := combatChoiceGame()

	if _, err := engine.ApplyAction(g, ActionRequest{PlayerID: 1, UnitID: "u2", Type: ActionCombatPushback, CombatChoice: CombatChoiceDecline}); err == nil {
		t.Fatal("expected wrong unit error")
	}

	winnerBeforeY := g.Units[0].Y
	if _, err := engine.ApplyAction(g, ActionRequest{PlayerID: 1, UnitID: "u1", Type: ActionCombatPushback, CombatChoice: CombatChoiceWithdraw25}); err != nil {
		t.Fatal(err)
	}
	if got := mathRound(g.Units[0].Y - winnerBeforeY); got != 25 {
		t.Fatalf("winner withdrew %.0fmm, want 25mm", got)
	}
	if g.Engagements[0].Active || g.PendingCombatChoice != nil {
		t.Fatalf("withdraw should close combat state: engagement=%+v pending=%+v", g.Engagements[0], g.PendingCombatChoice)
	}
}

func TestDefenderWonPushbackMovesLosingAttackerAwayFromDefender(t *testing.T) {
	engine := NewEngine(39)
	g := combatChoiceGame()
	g.Units[0].Y = 275
	g.Units[1].Y = 250
	g.PendingCombatChoice.WinningPlayerID = 2
	g.PendingCombatChoice.WinningUnitID = "u2"
	g.PendingCombatChoice.WinningIsAttacker = false
	g.PendingCombatChoice.LosingUnitID = "u1"
	attackerBeforeY := g.Units[0].Y

	if _, err := engine.ApplyAction(g, ActionRequest{PlayerID: 2, UnitID: "u2", Type: ActionCombatPushback, CombatChoice: CombatChoicePushback150, DistanceMM: 150}); err != nil {
		t.Fatal(err)
	}
	if got := mathRound(g.Units[0].Y - attackerBeforeY); got != -150 {
		t.Fatalf("losing attacker moved %.0fmm, want -150mm in defender facing direction", got)
	}
}

func TestCombatChoicePushbackChainsContactedUnit(t *testing.T) {
	engine := NewEngine(40)
	g := combatChoiceGame()
	g.Units[0].Y = 275
	g.Units[1].Y = 250
	chain := formationUnit("u3", 2, 100, 100, 0, 1)
	g.Units = append(g.Units, chain)

	if _, err := engine.ApplyAction(g, ActionRequest{PlayerID: 1, UnitID: "u1", Type: ActionCombatPushback, CombatChoice: CombatChoicePushback150, DistanceMM: 150}); err != nil {
		t.Fatal(err)
	}

	if got := mathRound(g.Units[1].Y); got != 100 {
		t.Fatalf("loser y = %.0f, want 100", got)
	}
	if got := mathRound(g.Units[2].Y); got != 50 {
		t.Fatalf("contacted unit y = %.0f, want 50 to keep 25mm clearance", got)
	}
	if distance := mathRound(unitDistance(g.Units[1], g.Units[2])); distance != 25 {
		t.Fatalf("chain clearance = %.0fmm, want 25mm", distance)
	}
}

func TestCombatChoicePushbackRechecksPreviouslyProcessedChainedUnit(t *testing.T) {
	engine := NewEngine(40)
	g := combatChoiceGame()
	g.Units[0].X = 50
	g.Units[0].Y = 100
	g.Units[0].FacingDeg = 90
	g.Units[1].X = 75
	g.Units[1].Y = 100
	g.PendingCombatChoice.AxisDX = 1
	g.PendingCombatChoice.AxisDY = 0
	g.PendingCombatChoice.WinningIsAttacker = true

	alreadyProcessed := formationUnit("u3", 2, 149, 100, 90, 1)
	secondContact := formationUnit("u4", 2, 125, 100, 90, 1)
	downstream := formationUnit("u5", 2, 198, 100, 90, 1)
	g.Units = append(g.Units, alreadyProcessed, secondContact, downstream)

	if _, err := engine.ApplyAction(g, ActionRequest{PlayerID: 1, UnitID: "u1", Type: ActionCombatPushback, CombatChoice: CombatChoicePushback150, DistanceMM: 150}); err != nil {
		t.Fatal(err)
	}

	for i := range g.Units {
		for j := i + 1; j < len(g.Units); j++ {
			if g.Units[i].ID == "u1" || g.Units[j].ID == "u1" {
				continue
			}
			if distance := mathRound(unitDistance(g.Units[i], g.Units[j])); distance < 25 {
				t.Fatalf("%s and %s clearance = %.0fmm, want at least 25mm", g.Units[i].ID, g.Units[j].ID, distance)
			}
		}
	}
}

func TestTiedFrontToFrontCombatAutomaticallyPushesBothUnits(t *testing.T) {
	engine := NewEngine(41)
	attacker := formationUnit("u1", 1, 100, 100, 0, 1)
	defender := formationUnit("u2", 2, 100, 75, 180, 1)
	attacker.Stats = UnitStats{A: 1, D: 100, CD: 1, H: 20}
	defender.Stats = UnitStats{A: 1, D: 100, CD: 1, H: 20}
	setMiniHealth(&attacker, 20)
	setMiniHealth(&defender, 20)
	engagement := CombatEngagement{ID: "front", AttackerUnitID: "u1", DefenderUnitID: "u2", DefenderFace: CombatFaceFront, AxisDX: 0, AxisDY: -1, Active: true}
	g := &Game{Round: 1, Phase: "activated", RandomSeed: 41, Battlemap: Battlemaps()[0], Units: []Unit{attacker, defender}, Engagements: []CombatEngagement{engagement}}
	distanceBefore := unitDistance(attacker, defender)

	result := engine.resolveCombatRound(g, engagement, 0, "u1", nil)

	if result.WinnerUnitID != "" || result.PendingChoice != nil || g.PendingCombatChoice != nil {
		t.Fatalf("tied combat should not create winner choice: result=%+v pending=%+v", result, g.PendingCombatChoice)
	}
	if len(result.TiePushback) != 2 || g.Engagements[0].Active {
		t.Fatalf("tie pushback should move both units and close combat: result=%+v engagement=%+v", result.TiePushback, g.Engagements[0])
	}
	for _, pushback := range result.TiePushback {
		if got := mathRound(pushback.MovedDistanceMM); got != 25 {
			t.Fatalf("%s tie pushback moved %.0fmm, want 25mm", pushback.MovingUnitID, got)
		}
	}
	if distanceAfter := unitDistance(g.Units[0], g.Units[1]); distanceAfter <= distanceBefore {
		t.Fatalf("tie pushback did not increase separation: before %.2f after %.2f", distanceBefore, distanceAfter)
	}
}

func TestTiedFlankCombatAutomaticallyPushesBothUnits(t *testing.T) {
	engine := NewEngine(42)
	attacker := formationUnit("u1", 1, 75, 100, 90, 1)
	defender := formationUnit("u2", 2, 100, 100, 0, 1)
	attacker.Stats = UnitStats{A: 1, D: 100, CD: 1, H: 20}
	defender.Stats = UnitStats{A: 1, D: 100, CD: 1, H: 20}
	setMiniHealth(&attacker, 20)
	setMiniHealth(&defender, 20)
	engagement := CombatEngagement{ID: "flank", AttackerUnitID: "u1", DefenderUnitID: "u2", DefenderFace: CombatFaceLeft, AxisDX: 1, AxisDY: 0, Active: true}
	g := &Game{Round: 1, Phase: "activated", RandomSeed: 42, Battlemap: Battlemaps()[0], Units: []Unit{attacker, defender}, Engagements: []CombatEngagement{engagement}}
	distanceBefore := unitDistance(attacker, defender)

	result := engine.resolveCombatRound(g, engagement, 0, "u1", nil)

	if len(result.TiePushback) != 2 || result.PendingChoice != nil || g.PendingCombatChoice != nil {
		t.Fatalf("flank tie should automatically push both units: result=%+v pending=%+v", result, g.PendingCombatChoice)
	}
	for _, pushback := range result.TiePushback {
		if got := mathRound(pushback.MovedDistanceMM); got != 25 {
			t.Fatalf("%s flank tie pushback moved %.0fmm, want 25mm", pushback.MovingUnitID, got)
		}
	}
	if distanceAfter := unitDistance(g.Units[0], g.Units[1]); distanceAfter <= distanceBefore {
		t.Fatalf("flank tie pushback did not increase separation: before %.2f after %.2f", distanceBefore, distanceAfter)
	}
}

func TestActivatingUnitInExistingEngagementResolvesCombat(t *testing.T) {
	engine := NewEngine(41)
	g := combatChoiceGame()
	g.PendingCombatChoice = nil
	g.CurrentActivation = nil
	g.Phase = "awaiting_activation"
	g.ActivePlayer = 2
	g.Engagements[0].Active = true
	g.Units[0].Stats = UnitStats{A: 1, D: 20, CD: 1, H: 20}
	g.Units[1].Stats = UnitStats{A: 20, D: 20, CD: 1, H: 20}

	rec, _, err := engine.Activate(g, ActivateRequest{PlayerID: 2, UnitID: "u2"})
	if err != nil {
		t.Fatal(err)
	}
	result := rec.Result.(map[string]any)
	rounds, ok := result["combatRounds"].([]CombatRoundResult)
	if !ok || len(rounds) != 1 {
		t.Fatalf("activation should include combatRounds: %#v", result)
	}
	if g.PendingCombatChoice == nil || g.Phase != "pending_combat_choice" {
		t.Fatalf("activation combat should create pending choice: phase=%q pending=%+v", g.Phase, g.PendingCombatChoice)
	}
}

func TestBlockedCombatAlignmentRestoresFacing(t *testing.T) {
	attacker := formationUnit("u1", 1, 100, 100, 90, 1)
	defender := formationUnit("u2", 2, 100, 50, 0, 1)
	terrains := []TerrainZone{{
		ID:     "blocked",
		Type:   TerrainImpassable,
		Shape:  "rect",
		X:      0,
		Y:      0,
		Width:  760,
		Height: 520,
	}}

	battlemap := Battlemap{Name: "Blocked", WidthMM: 760, HeightMM: 520, Terrains: terrains}
	if snapAttackerFlush(&attacker, defender, CombatFaceFront, battlemap, []Unit{attacker, defender}) {
		t.Fatal("expected combat alignment to be blocked")
	}
	if attacker.FacingDeg != 90 {
		t.Fatalf("blocked alignment facing = %d, want restored 90", attacker.FacingDeg)
	}
}

func TestActiveUnitRemovedByMoveCombatClearsActivation(t *testing.T) {
	engine := NewEngine(43)
	g := &Game{
		Round:        1,
		Phase:        "activated",
		ActivePlayer: 1,
		RandomSeed:   43,
		Battlemap:    Battlemaps()[0],
		Engagements:  []CombatEngagement{},
	}
	attacker := formationUnit("u1", 1, 100, 100, 0, 1)
	attacker.Stats = UnitStats{A: 1, D: 1, CD: 1, H: 1}
	defender := formationUnit("u2", 2, 100, 50, 0, 1)
	defender.Stats = UnitStats{A: 20, D: 20, CD: 1, H: 20}
	g.Units = []Unit{attacker, defender}
	g.CurrentActivation = &Activation{UnitID: "u1", PlayerID: 1, Success: true, ActionsRemaining: 2}

	rec, err := engine.ApplyAction(g, ActionRequest{PlayerID: 1, UnitID: "u1", Type: ActionMove, Direction: "forward", DistanceMM: 25})
	if err != nil {
		t.Fatal(err)
	}
	unit, _ := findUnit(g, "u1")
	if !unit.Broken || unit.Placed || g.CurrentActivation != nil || g.Phase != "complete" || g.WinnerPlayerID != 2 {
		t.Fatalf("removed active unit should clear activation: unit=%+v activation=%+v phase=%q", unit, g.CurrentActivation, g.Phase)
	}
	result := rec.Result.(map[string]any)
	combat := result["combatRound"].(*CombatRoundResult)
	for _, morale := range combat.MoraleTests {
		if morale.UnitID == "u1" {
			t.Fatalf("destroyed unit should not take morale: %+v", combat.MoraleTests)
		}
	}
	winnerMessage := false
	for _, message := range rec.Messages {
		if message == "Player 2 wins." {
			winnerMessage = true
		}
	}
	if !winnerMessage {
		t.Fatalf("missing winner message: %+v", rec.Messages)
	}
	if _, _, err := engine.Activate(g, ActivateRequest{PlayerID: 1, UnitID: "u1"}); err == nil {
		t.Fatal("expected removed unit activation error")
	}
	if actions := LegalActions(g); len(actions) != 0 {
		t.Fatalf("complete game should have no legal actions, got %v", actions)
	}
}

func TestDestroyedUnitTriggersNearbyFriendlyMoraleCascade(t *testing.T) {
	engine := NewEngine(43)
	attacker := oneMiniUnit("u1", 1, 100, 100, 0)
	attacker.Stats = UnitStats{A: 1, D: 1, CD: 1, H: 1}
	setMiniHealth(&attacker, 1)
	defender := oneMiniUnit("u2", 2, 100, 75, 180)
	defender.Stats = UnitStats{A: 20, D: 20, CD: 1, H: 20}
	setMiniHealth(&defender, 20)
	nearFriend := oneMiniUnit("u3", 1, 297.5, 100, 0)
	nearFriend.Stats = UnitStats{A: 11, D: 1, CD: 1, H: 1}
	nearFriend.Disordered = true
	setMiniHealth(&nearFriend, 1)
	g := &Game{
		Round:      1,
		RandomSeed: 43,
		Battlemap:  Battlemaps()[0],
		Units:      []Unit{attacker, defender, nearFriend},
		Engagements: []CombatEngagement{{
			ID:             "combat-1",
			AttackerUnitID: "u1",
			DefenderUnitID: "u2",
			DefenderFace:   CombatFaceFront,
			Active:         true,
		}},
	}

	result := engine.resolveCombatRound(g, g.Engagements[0], 0, "u1", map[string]bool{})

	destroyed, _ := findUnit(g, "u1")
	cascaded, _ := findUnit(g, "u3")
	if !destroyed.Broken || destroyed.Placed {
		t.Fatalf("destroyed unit state = %+v, want broken and removed from placement", destroyed)
	}
	if !cascaded.Broken || cascaded.Placed {
		t.Fatalf("nearby friendly state = %+v, want broken by cascade", cascaded)
	}
	for _, morale := range result.MoraleTests {
		if morale.UnitID == "u1" {
			t.Fatalf("destroyed unit should not take its own morale test: %+v", result.MoraleTests)
		}
	}
	if len(result.MoraleTests) != 1 || result.MoraleTests[0].UnitID != "u3" || !result.MoraleTests[0].Cascade {
		t.Fatalf("morale tests = %+v, want one cascade for nearby friendly", result.MoraleTests)
	}
}

func TestEliminatedUnitMoraleResolutionIsNoOp(t *testing.T) {
	engine := NewEngine(43)
	unit := oneMiniUnit("u1", 1, 100, 100, 0)
	unit.Minis[0].Removed = true
	unit.Minis[0].HealthRemaining = 0
	g := &Game{Round: 1, RandomSeed: 43, Battlemap: Battlemaps()[0], Units: []Unit{unit}}

	tested := map[string]bool{}
	if morale, ok := engine.resolveMoraleOnce(g, &unit, false, tested); ok || morale.UnitID != "" || tested[unit.ID] {
		t.Fatalf("eliminated unit combat morale = (%+v, %v), tested=%v; want no-op", morale, ok, tested)
	}

	tested = map[string]bool{}
	if morale, ok := engine.resolveShootingMoraleOnce(g, &unit, tested); ok || morale.UnitID != "" || tested[unit.ID] {
		t.Fatalf("eliminated unit shooting morale = (%+v, %v), tested=%v; want no-op", morale, ok, tested)
	}
}

func TestCompleteGameIfNoActivePlayersRemainEndsInDraw(t *testing.T) {
	g := &Game{
		Round:             1,
		Phase:             "awaiting_activation",
		CurrentActivation: &Activation{UnitID: "u1", PlayerID: 1, ActionsRemaining: 1},
		PendingCombatChoice: &PendingCombatChoice{
			EngagementID:    "combat-1",
			WinningUnitID:   "u1",
			WinningPlayerID: 1,
			LosingUnitID:    "u2",
		},
		Engagements: []CombatEngagement{{ID: "combat-1", Active: true}},
		Units: []Unit{
			oneMiniUnit("u1", 1, 100, 100, 0),
			oneMiniUnit("u2", 2, 100, 125, 180),
		},
	}
	for i := range g.Units {
		g.Units[i].Minis[0].Removed = true
		g.Units[i].Minis[0].HealthRemaining = 0
	}

	message := completeGameIfWon(g)

	if message != "No players have active units remaining; game ends in a draw." {
		t.Fatalf("message = %q", message)
	}
	if g.Phase != "complete" || g.WinnerPlayerID != 0 || g.CurrentActivation != nil || g.PendingCombatChoice != nil {
		t.Fatalf("draw should complete without winner: phase=%q winner=%d activation=%+v pending=%+v", g.Phase, g.WinnerPlayerID, g.CurrentActivation, g.PendingCombatChoice)
	}
	if g.Engagements[0].Active {
		t.Fatalf("draw should deactivate engagements: %+v", g.Engagements)
	}
	if actions := LegalActions(g); len(actions) != 0 {
		t.Fatalf("complete draw should have no legal actions, got %v", actions)
	}
}

func TestMoraleFailureBreaksDisorderedUnitAndCascades(t *testing.T) {
	engine := NewEngine(29)
	g := &Game{RandomSeed: 29, Battlemap: Battlemaps()[0]}
	broken := oneMiniUnit("u1", 1, 100, 100, 0)
	broken.Stats.A = 11
	broken.Disordered = true
	near := oneMiniUnit("u2", 1, 125, 100, 0)
	near.Stats.A = 11
	near.Disordered = true
	nearEnemy := oneMiniUnit("u3", 2, 125, 125, 0)
	nearEnemy.Stats.A = 11
	nearEnemy.Disordered = true
	far := oneMiniUnit("u4", 1, 500, 100, 0)
	far.Stats.A = 11
	far.Disordered = true
	g.Units = []Unit{broken, near, nearEnemy, far}

	morale := engine.resolveMoraleTest(g, &g.Units[0], false)
	if morale.Outcome != UnitStatusBroken || !g.Units[0].Broken || g.Units[0].Placed {
		t.Fatalf("disordered failed morale should break and remove unit: morale=%+v unit=%+v", morale, g.Units[0])
	}
	cascade := engine.resolveBrokenCascade(g, "u1", map[string]bool{})
	if len(cascade) != 1 || cascade[0].UnitID != "u2" || cascade[0].Outcome != UnitStatusBroken {
		t.Fatalf("cascade got %+v, want only nearby u2 broken", cascade)
	}
	if !g.Units[1].Broken || g.Units[2].Broken || g.Units[3].Broken {
		t.Fatalf("cascade affected wrong units: near=%+v enemy=%+v far=%+v", g.Units[1], g.Units[2], g.Units[3])
	}
}

func TestMoraleCascadeSkipsUnitsAlreadyTestedThisRound(t *testing.T) {
	engine := NewEngine(29)
	g := &Game{
		Round:      1,
		RandomSeed: 29,
		Battlemap:  Battlemaps()[0],
		ActionHistory: []ActionRecord{
			{
				Round: 1,
				Result: map[string]any{
					"combatRounds": []CombatRoundResult{
						{MoraleTests: []MoraleTestResult{{UnitID: "u2", Passed: true}}},
					},
				},
			},
		},
	}
	broken := oneMiniUnit("u1", 1, 100, 100, 0)
	broken.Broken = true
	broken.Placed = false
	alreadyTested := oneMiniUnit("u2", 1, 125, 100, 0)
	alreadyTested.Stats.A = 11
	alreadyTested.Disordered = true
	notYetTested := oneMiniUnit("u3", 1, 150, 100, 0)
	notYetTested.Stats.A = 11
	notYetTested.Disordered = true
	g.Units = []Unit{broken, alreadyTested, notYetTested}

	cascade := engine.resolveBrokenCascade(g, "u1", moraleTestedThisRound(g))

	if len(cascade) != 1 || cascade[0].UnitID != "u3" {
		t.Fatalf("cascade got %+v, want only not-yet-tested u3", cascade)
	}
	if g.Units[1].Broken || !g.Units[2].Broken {
		t.Fatalf("wrong cascade state: already=%+v notYet=%+v", g.Units[1], g.Units[2])
	}
}

func TestMoraleCascadeSkipsUnitsWithShootingMoraleThisRound(t *testing.T) {
	engine := NewEngine(29)
	g := &Game{
		Round:      1,
		RandomSeed: 29,
		Battlemap:  Battlemaps()[0],
		ActionHistory: []ActionRecord{
			{
				Round: 1,
				Result: map[string]any{
					"shooting": ShootResult{
						MoraleTests: []MoraleTestResult{{UnitID: "u2", Passed: true}},
					},
				},
			},
		},
	}
	broken := oneMiniUnit("u1", 1, 100, 100, 0)
	broken.Broken = true
	broken.Placed = false
	alreadyTested := oneMiniUnit("u2", 1, 125, 100, 0)
	alreadyTested.Stats.A = 11
	alreadyTested.Disordered = true
	notYetTested := oneMiniUnit("u3", 1, 150, 100, 0)
	notYetTested.Stats.A = 11
	notYetTested.Disordered = true
	g.Units = []Unit{broken, alreadyTested, notYetTested}

	cascade := engine.resolveBrokenCascade(g, "u1", moraleTestedThisRound(g))

	if len(cascade) != 1 || cascade[0].UnitID != "u3" {
		t.Fatalf("cascade got %+v, want only not-yet-tested u3", cascade)
	}
	if g.Units[1].Broken || !g.Units[2].Broken {
		t.Fatalf("wrong cascade state: already=%+v notYet=%+v", g.Units[1], g.Units[2])
	}
}

func TestActivationCombatMoraleTestedOnceAcrossEngagements(t *testing.T) {
	engine := NewEngine(29)
	attacker := oneMiniUnit("u1", 1, 100, 100, 0)
	attacker.Stats = UnitStats{A: 20, D: 1, CD: 1, H: 20}
	attacker.CurrentHealth = 20
	defender := oneMiniUnit("u2", 2, 100, 75, 180)
	defender.Stats = UnitStats{A: 20, D: 1, CD: 1, H: 20}
	defender.CurrentHealth = 20
	g := &Game{
		Round:      1,
		RandomSeed: 29,
		Battlemap:  Battlemaps()[0],
		Units:      []Unit{attacker, defender},
		Engagements: []CombatEngagement{
			{ID: "combat-1", AttackerUnitID: "u1", DefenderUnitID: "u2", DefenderFace: CombatFaceFront, Active: true},
			{ID: "combat-2", AttackerUnitID: "u1", DefenderUnitID: "u2", DefenderFace: CombatFaceFront, Active: true},
		},
	}

	results := engine.resolveCombatsForUnit(g, "u1", 0)

	if len(results) != 2 {
		t.Fatalf("combat rounds = %d, want 2", len(results))
	}
	tested := map[string]int{}
	for _, result := range results {
		for _, morale := range result.MoraleTests {
			tested[morale.UnitID]++
		}
	}
	if tested["u1"] != 1 || tested["u2"] != 1 {
		t.Fatalf("morale tests = %#v, want each engaged unit tested once", tested)
	}
}

func TestNewGameSelectsBattlemapAndKeepsPlacementsOffImpassable(t *testing.T) {
	engine := NewEngine(1)
	g, err := engine.NewGame(Setup{
		BattlemapID: "forest_wall",
		Player1:     UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 12},
		Player2:     UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 10},
	})
	if err != nil {
		t.Fatal(err)
	}
	if g.Battlemap.ID != "forest_wall" {
		t.Fatalf("got battlemap %q", g.Battlemap.ID)
	}
	if g.Phase != "setup" {
		t.Fatalf("new game should start in setup phase, got %q", g.Phase)
	}
	placeDefaultUnits(g)
	for _, unit := range g.Units {
		if unitOverlapsTerrain(unit, unit.X, unit.Y, g.Battlemap.Terrains, TerrainImpassable) {
			t.Fatalf("%s overlaps impassable terrain at setup", unit.ID)
		}
	}
}

func TestBattlemapValidationRejectsInvalidTerrain(t *testing.T) {
	err := ValidateBattlemap(Battlemap{
		ID:       "bad-map",
		Name:     "Bad Map",
		WidthMM:  100,
		HeightMM: 100,
		Terrains: []TerrainZone{{
			ID:     "bad-zone",
			Type:   TerrainRough,
			Shape:  "rect",
			X:      75,
			Y:      75,
			Width:  50,
			Height: 50,
		}},
	})
	if err == nil {
		t.Fatal("expected out-of-bounds terrain validation error")
	}
}

func TestRestoreNormalizesLegacyBattlemapDimensions(t *testing.T) {
	g, err := Restore(`{"id":"legacy","battlemap":{"id":"old_road","name":"Old Road","terrains":[]}}`)
	if err != nil {
		t.Fatal(err)
	}
	if g.Battlemap.WidthMM != ArenaWidthMM || g.Battlemap.HeightMM != ArenaHeightMM {
		t.Fatalf("legacy battlemap dimensions = %.0fx%.0f, want %.0fx%.0f", g.Battlemap.WidthMM, g.Battlemap.HeightMM, float64(ArenaWidthMM), float64(ArenaHeightMM))
	}
	if len(g.Battlemap.Terrains) != 0 {
		t.Fatalf("legacy terrain slice = %#v, want empty slice", g.Battlemap.Terrains)
	}
}

func TestPlaceUnitUsesCustomBattlemapBoundsAndCenter(t *testing.T) {
	engine := NewEngine(1)
	g, err := engine.NewGame(Setup{
		Battlemap: Battlemap{ID: "wide", Name: "Wide", WidthMM: 1200, HeightMM: 520},
		Player1:   UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5},
		Player2:   UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5},
	})
	if err != nil {
		t.Fatal(err)
	}
	g.ActivePlayer = 1
	if _, err := engine.PlaceUnit(g, PlacementRequest{PlayerID: 1, UnitID: "u1", X: 1000, Y: 260}); err != nil {
		t.Fatal(err)
	}
	unit, _ := findUnit(g, "u1")
	if unit.FacingDeg != 270 {
		t.Fatalf("custom center facing = %d, want 270 toward x=600", unit.FacingDeg)
	}
	if _, err := engine.PlaceUnit(g, PlacementRequest{PlayerID: 2, UnitID: "u2", X: 1210, Y: 260}); err == nil {
		t.Fatal("expected placement outside custom battlemap to fail")
	}
}

func TestPlaceUnitCentersOfficerAndAlternatesPlayers(t *testing.T) {
	engine := NewEngine(1)
	g, err := engine.NewGame(Setup{
		Player1Units: []UnitSetup{
			{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5},
			{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5},
		},
		Player2Units: []UnitSetup{
			{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	g.ActivePlayer = 1
	g.FirstPlayer = 1
	rec, err := engine.PlaceUnit(g, PlacementRequest{PlayerID: 1, UnitID: "u1", X: 100, Y: 100})
	if err != nil {
		t.Fatal(err)
	}
	if rec.Type != ActionPlace || g.ActivePlayer != 2 {
		t.Fatalf("got action %s active player %d", rec.Type, g.ActivePlayer)
	}
	unit, _ := findUnit(g, "u1")
	officer, _ := pivotAnchor(unit, "")
	officerX, officerY := miniWorldCenter(*unit, officer, unit.FacingDeg)
	if mathRound(officerX) != 100 || mathRound(officerY) != 100 {
		t.Fatalf("officer center got (%v,%v)", officerX, officerY)
	}
	if unit.FacingDeg != 135 {
		t.Fatalf("got facing %d", unit.FacingDeg)
	}
	if _, err := engine.PlaceUnit(g, PlacementRequest{PlayerID: 2, UnitID: "u2", X: 600, Y: 400}); err != nil {
		t.Fatal(err)
	}
	if g.ActivePlayer != 1 {
		t.Fatalf("player 1 should place extra unit, got %d", g.ActivePlayer)
	}
	if _, err := engine.PlaceUnit(g, PlacementRequest{PlayerID: 1, UnitID: "p1-u2", X: 140, Y: 400}); err != nil {
		t.Fatal(err)
	}
	if g.Phase != "awaiting_activation" || g.ActivePlayer != g.FirstPlayer {
		t.Fatalf("setup should complete to first player, phase %q active %d first %d", g.Phase, g.ActivePlayer, g.FirstPlayer)
	}
}

func TestPlaceUnitRejectsImpassableTerrain(t *testing.T) {
	engine := NewEngine(1)
	g, err := engine.NewGame(Setup{
		BattlemapID: "forest_wall",
		Player1:     UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5},
		Player2:     UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5},
	})
	if err != nil {
		t.Fatal(err)
	}
	g.ActivePlayer = 1
	_, err = engine.PlaceUnit(g, PlacementRequest{PlayerID: 1, UnitID: "u1", X: 330, Y: 340})
	if err == nil {
		t.Fatal("expected impassable placement error")
	}
}

func TestPlaceUnitRejectsOtherUnitOverlap(t *testing.T) {
	engine := NewEngine(1)
	g, err := engine.NewGame(Setup{
		Player1: UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5},
		Player2: UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5},
	})
	if err != nil {
		t.Fatal(err)
	}
	g.ActivePlayer = 1
	if _, err := engine.PlaceUnit(g, PlacementRequest{PlayerID: 1, UnitID: "u1", X: 200, Y: 200}); err != nil {
		t.Fatal(err)
	}
	g.ActivePlayer = 2
	if _, err := engine.PlaceUnit(g, PlacementRequest{PlayerID: 2, UnitID: "u2", X: 200, Y: 200}); err == nil {
		t.Fatal("expected placement overlap error")
	}
}

func TestPlaceUnitAcceptsExplicitFacing(t *testing.T) {
	engine := NewEngine(1)
	g, err := engine.NewGame(Setup{
		Player1: UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5},
		Player2: UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5},
	})
	if err != nil {
		t.Fatal(err)
	}
	g.ActivePlayer = 1
	facing := 150
	if _, err := engine.PlaceUnit(g, PlacementRequest{PlayerID: 1, UnitID: "u1", X: 130, Y: 130, FacingDeg: &facing}); err != nil {
		t.Fatal(err)
	}
	unit, _ := findUnit(g, "u1")
	if unit.FacingDeg != 150 {
		t.Fatalf("got facing %d", unit.FacingDeg)
	}
}

func TestMovementThroughRoughTerrainHalvesOnlyOverlappingDistance(t *testing.T) {
	unit := Unit{
		ID:              "u1",
		MovementLimitMM: MovementLimitMM,
		X:               0,
		Y:               100,
		FacingDeg:       0,
		Minis: []Mini{{
			Key:     "m1",
			WidthMM: 25,
			DepthMM: 25,
		}},
	}
	moved, err := applyMove(&unit, &Activation{}, ActionRequest{Direction: "forward", DistanceMM: 100}, []TerrainZone{
		{ID: "rough", Type: TerrainRough, Shape: "rect", X: -10, Y: -200, Width: 50, Height: 250},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if moved != 75 || unit.Y != 25 {
		t.Fatalf("got moved %.0f y %.0f, want moved 75 y 25", moved, unit.Y)
	}
}

func TestMovementStopsBeforeImpassableOverlap(t *testing.T) {
	unit := Unit{
		ID:              "u1",
		MovementLimitMM: MovementLimitMM,
		X:               0,
		Y:               100,
		FacingDeg:       0,
		Minis: []Mini{{
			Key:     "m1",
			WidthMM: 25,
			DepthMM: 25,
		}},
	}
	moved, err := applyMove(&unit, &Activation{}, ActionRequest{Direction: "forward", DistanceMM: 100}, []TerrainZone{
		{ID: "wall", Type: TerrainImpassable, Shape: "rect", X: -10, Y: -200, Width: 50, Height: 250},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if moved != 50 || unit.Y != 50 {
		t.Fatalf("got moved %.0f y %.0f, want moved 50 y 50", moved, unit.Y)
	}
}

func TestMovementUsesCustomBattlemapBounds(t *testing.T) {
	engine := NewEngine(1)
	unit := oneMiniUnit("u1", 1, 1075, 100, 90)
	g := &Game{
		Round:             1,
		Phase:             "activated",
		ActivePlayer:      1,
		Battlemap:         Battlemap{ID: "wide", Name: "Wide", WidthMM: 1200, HeightMM: 520},
		Units:             []Unit{unit},
		CurrentActivation: &Activation{UnitID: "u1", PlayerID: 1, Success: true, ActionsRemaining: 2},
	}
	rec, err := engine.ApplyAction(g, ActionRequest{PlayerID: 1, UnitID: "u1", Type: ActionMove, Direction: "forward", DistanceMM: 100})
	if err != nil {
		t.Fatal(err)
	}
	result := rec.Result.(map[string]any)
	movement := result["movement"].(MoveResult)
	if movement.DistanceMM != 100 {
		t.Fatalf("moved %.0fmm, want full movement beyond old arena width", movement.DistanceMM)
	}
	movedUnit, _ := findUnit(g, "u1")
	if movedUnit.X != 1175 {
		t.Fatalf("unit x = %.0f, want 1175", movedUnit.X)
	}
}

func TestMovementStopsAtCustomBattlemapEdge(t *testing.T) {
	engine := NewEngine(1)
	unit := oneMiniUnit("u1", 1, 1175, 100, 90)
	g := &Game{
		Round:             1,
		Phase:             "activated",
		ActivePlayer:      1,
		Battlemap:         Battlemap{ID: "wide", Name: "Wide", WidthMM: 1200, HeightMM: 520},
		Units:             []Unit{unit},
		CurrentActivation: &Activation{UnitID: "u1", PlayerID: 1, Success: true, ActionsRemaining: 2},
	}
	rec, err := engine.ApplyAction(g, ActionRequest{PlayerID: 1, UnitID: "u1", Type: ActionMove, Direction: "forward", DistanceMM: 100})
	if err != nil {
		t.Fatal(err)
	}
	result := rec.Result.(map[string]any)
	movement := result["movement"].(MoveResult)
	if movement.DistanceMM != 25 {
		t.Fatalf("moved %.0fmm, want stop at custom edge after 25mm", movement.DistanceMM)
	}
	movedUnit, _ := findUnit(g, "u1")
	if movedUnit.X != 1200 {
		t.Fatalf("unit x = %.0f, want 1200", movedUnit.X)
	}
}

func TestMovementMayPassThroughFriendlyUnitWhenItClears(t *testing.T) {
	unit := oneMiniUnit("u1", 1, 0, 100, 0)
	friendly := oneMiniUnit("u2", 1, 0, 50, 0)
	moved, err := applyMove(&unit, &Activation{}, ActionRequest{Direction: "forward", DistanceMM: 100}, nil, []Unit{unit, friendly})
	if err != nil {
		t.Fatal(err)
	}
	if moved != 100 || unit.Y != 0 {
		t.Fatalf("got moved %.0f y %.0f, want moved 100 y 0", moved, unit.Y)
	}
}

func TestMovementStopsBeforeFriendlyUnitWhenItCannotClear(t *testing.T) {
	unit := oneMiniUnit("u1", 1, 0, 100, 0)
	friendly := oneMiniUnit("u2", 1, 0, 50, 0)
	moved, err := applyMove(&unit, &Activation{}, ActionRequest{Direction: "forward", DistanceMM: 60}, nil, []Unit{unit, friendly})
	if err != nil {
		t.Fatal(err)
	}
	if moved != 25 || unit.Y != 75 {
		t.Fatalf("got moved %.0f y %.0f, want moved 25 y 75", moved, unit.Y)
	}
}

func TestMovementStopsBeforeEnemyUnit(t *testing.T) {
	unit := oneMiniUnit("u1", 1, 0, 100, 0)
	enemy := oneMiniUnit("u2", 2, 0, 50, 0)
	moved, err := applyMove(&unit, &Activation{}, ActionRequest{Direction: "forward", DistanceMM: 100}, nil, []Unit{unit, enemy})
	if err != nil {
		t.Fatal(err)
	}
	if moved != 25 || unit.Y != 75 {
		t.Fatalf("got moved %.0f y %.0f, want moved 25 y 75", moved, unit.Y)
	}
}

func TestEastFacingFriendlyUnitStopsBeforeWestmostExtentWhenItCannotClear(t *testing.T) {
	unit := formationUnit("u1", 1, 100, 100, 90, 10)
	friendly := formationUnit("u2", 1, 200, 100, 90, 10)
	moved, err := applyMove(&unit, &Activation{}, ActionRequest{Direction: "forward", DistanceMM: 60}, nil, []Unit{unit, friendly})
	if err != nil {
		t.Fatal(err)
	}
	if moved != 50 || unit.X != 150 {
		t.Fatalf("got moved %.0f x %.0f, want moved 50 x 150", moved, unit.X)
	}
}

func TestEastFacingFriendlyUnitMayPassThroughWhenItClears(t *testing.T) {
	unit := formationUnit("u1", 1, 125, 100, 90, 5)
	friendly := formationUnit("u2", 1, 175, 100, 90, 5)
	moved, err := applyMove(&unit, &Activation{}, ActionRequest{Direction: "forward", DistanceMM: 75}, nil, []Unit{unit, friendly})
	if err != nil {
		t.Fatal(err)
	}
	if moved != 75 || unit.X != 200 {
		t.Fatalf("got moved %.0f x %.0f, want moved 75 x 200", moved, unit.X)
	}
}

func TestEngineMoveNeverLeavesUnitOverlappingFriendlyUnit(t *testing.T) {
	engine := NewEngine(1)
	g, err := engine.NewGame(Setup{
		Player1Units: []UnitSetup{
			{BaseWidthMM: 25, BaseDepthMM: 25, Count: 10},
			{BaseWidthMM: 25, BaseDepthMM: 25, Count: 10},
		},
		Player2: UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5},
	})
	if err != nil {
		t.Fatal(err)
	}
	g.Units[0] = formationUnit("u1", 1, 100, 250, 90, 10)
	g.Units[1] = formationUnit("p1-u2", 1, 200, 250, 90, 10)
	g.Units[2] = formationUnit("u2", 2, 600, 250, 270, 5)
	g.Phase = "awaiting_activation"
	g.ActivePlayer = 1
	g.CurrentActivation = &Activation{UnitID: "u1", PlayerID: 1, Success: true, ActionsRemaining: 1}
	if _, err := engine.ApplyAction(g, ActionRequest{PlayerID: 1, UnitID: "u1", Type: ActionMove, Direction: "forward", DistanceMM: 100}); err != nil {
		t.Fatal(err)
	}
	moved, _ := findUnit(g, "u1")
	if unitOverlapsAnyUnit(*moved, moved.X, moved.Y, g.Units) {
		t.Fatalf("move left unit overlapping another unit at x=%v y=%v", moved.X, moved.Y)
	}
}

func TestSecondMoveLimit(t *testing.T) {
	engine := NewEngine(9)
	g, err := engine.NewGame(Setup{
		Player1: UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5},
		Player2: UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5},
	})
	if err != nil {
		t.Fatal(err)
	}
	placeDefaultUnits(g)
	unit := firstUnitForPlayer(g, g.ActivePlayer)
	g.CurrentActivation = &Activation{UnitID: unit.ID, PlayerID: unit.PlayerID, Success: true, ActionsRemaining: 2}
	if _, err := engine.ApplyAction(g, ActionRequest{PlayerID: unit.PlayerID, UnitID: unit.ID, Type: ActionMove, Direction: "forward", DistanceMM: 80}); err != nil {
		t.Fatal(err)
	}
	if _, err := engine.ApplyAction(g, ActionRequest{PlayerID: unit.PlayerID, UnitID: unit.ID, Type: ActionMove, Direction: "forward", DistanceMM: 80}); err == nil {
		t.Fatal("expected second move distance error")
	}
}

func TestSkipUsesAllRemainingActionsAndAdvancesTurn(t *testing.T) {
	engine := NewEngine(9)
	g, err := engine.NewGame(Setup{
		Player1: UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5},
		Player2: UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5},
	})
	if err != nil {
		t.Fatal(err)
	}
	placeDefaultUnits(g)
	g.ActivePlayer = 1
	g.CurrentActivation = &Activation{UnitID: "u1", PlayerID: 1, Success: true, ActionsRemaining: 2}
	rec, err := engine.ApplyAction(g, ActionRequest{PlayerID: 1, UnitID: "u1", Type: ActionSkip})
	if err != nil {
		t.Fatal(err)
	}
	if rec.Type != ActionSkip {
		t.Fatalf("got action %s", rec.Type)
	}
	if g.CurrentActivation != nil {
		t.Fatal("skip should end the current activation")
	}
	if g.ActivePlayer != 2 || g.Phase != "awaiting_activation" {
		t.Fatalf("got active player %d phase %q", g.ActivePlayer, g.Phase)
	}
}

func TestPivotDefaultsToOfficerAsFixedAxis(t *testing.T) {
	engine := NewEngine(5)
	g, err := engine.NewGame(Setup{
		Player1: UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 7},
		Player2: UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5},
	})
	if err != nil {
		t.Fatal(err)
	}
	placeDefaultUnits(g)
	unit := &g.Units[0]
	officer, err := pivotAnchor(unit, "")
	if err != nil {
		t.Fatal(err)
	}
	beforeX, beforeY := miniWorldCenter(*unit, officer, unit.FacingDeg)
	g.CurrentActivation = &Activation{UnitID: unit.ID, PlayerID: unit.PlayerID, Success: true, ActionsRemaining: 1}
	if _, err := engine.ApplyAction(g, ActionRequest{PlayerID: unit.PlayerID, UnitID: unit.ID, Type: ActionPivot, FacingDeg: 90}); err != nil {
		t.Fatal(err)
	}
	afterX, afterY := miniWorldCenter(*unit, officer, unit.FacingDeg)
	if mathRound(afterX) != mathRound(beforeX) || mathRound(afterY) != mathRound(beforeY) {
		t.Fatalf("officer moved during pivot: before (%v,%v), after (%v,%v)", beforeX, beforeY, afterX, afterY)
	}
	if unit.FacingDeg != 90 {
		t.Fatalf("got facing %d", unit.FacingDeg)
	}
}

func TestPivotUsesSelectedAnchorAsFixedAxis(t *testing.T) {
	engine := NewEngine(6)
	g, err := engine.NewGame(Setup{
		Player1: UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 7},
		Player2: UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5},
	})
	if err != nil {
		t.Fatal(err)
	}
	placeDefaultUnits(g)
	unit := &g.Units[0]
	anchor := unit.Minis[0]
	beforeX, beforeY := miniWorldCenter(*unit, anchor, unit.FacingDeg)
	g.CurrentActivation = &Activation{UnitID: unit.ID, PlayerID: unit.PlayerID, Success: true, ActionsRemaining: 1}
	if _, err := engine.ApplyAction(g, ActionRequest{PlayerID: unit.PlayerID, UnitID: unit.ID, Type: ActionPivot, FacingDeg: 90, AnchorKey: anchor.Key}); err != nil {
		t.Fatal(err)
	}
	afterX, afterY := miniWorldCenter(*unit, anchor, unit.FacingDeg)
	if mathRound(afterX) != mathRound(beforeX) || mathRound(afterY) != mathRound(beforeY) {
		t.Fatalf("selected anchor moved during pivot: before (%v,%v), after (%v,%v)", beforeX, beforeY, afterX, afterY)
	}
}

func TestPivotStopsBeforeOverlappingAdjacentFriendlyUnit(t *testing.T) {
	engine := NewEngine(7)
	g, err := engine.NewGame(Setup{
		Player1Units: []UnitSetup{
			{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5},
			{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5},
		},
		Player2: UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5},
	})
	if err != nil {
		t.Fatal(err)
	}
	g.Units[0] = formationUnit("u1", 1, 100, 100, 0, 5)
	g.Units[1] = formationUnit("p1-u2", 1, 100, 125, 0, 5)
	g.Units[2] = formationUnit("u2", 2, 500, 100, 0, 5)
	g.Phase = "awaiting_activation"
	g.CurrentActivation = &Activation{UnitID: "u1", PlayerID: 1, Success: true, ActionsRemaining: 1}

	if _, err := engine.ApplyAction(g, ActionRequest{PlayerID: 1, UnitID: "u1", Type: ActionPivot, FacingDeg: 90}); err != nil {
		t.Fatal(err)
	}
	unit, _ := findUnit(g, "u1")
	if unit.FacingDeg == 90 {
		t.Fatal("pivot reached target despite adjacent friendly unit")
	}
	if unitOverlapsAnyUnit(*unit, unit.X, unit.Y, g.Units) {
		t.Fatalf("pivot left unit overlapping another unit at facing %d", unit.FacingDeg)
	}
}

func TestLegalActionsDoesNotExposeWheel(t *testing.T) {
	g := &Game{CurrentActivation: &Activation{UnitID: "u1"}}
	foundSkip := false
	for _, action := range LegalActions(g) {
		if action == "wheel" {
			t.Fatal("wheel should not be a separate legal action")
		}
		if action == ActionSkip {
			foundSkip = true
		}
	}
	if !foundSkip {
		t.Fatal("skip should be legal during activation")
	}
}

func TestLegalActionsExposeShootOnlyWithLegalTarget(t *testing.T) {
	g := shootingTestGame(t, UnitSetup{
		BaseWidthMM: 25, BaseDepthMM: 25, Count: 5,
		Stats:     UnitStats{A: 6, D: 8, CD: 1, H: 1},
		Equipment: []string{"Bow"},
	}, UnitSetup{
		BaseWidthMM: 25, BaseDepthMM: 25, Count: 5,
		Stats: UnitStats{A: 5, D: 8, CD: 1, H: 1},
	})
	if !containsString(LegalActions(g), ActionShoot) {
		t.Fatalf("legal actions = %v, want shoot", LegalActions(g))
	}
	details := LegalActionDetails(g)
	var shoot LegalAction
	for _, detail := range details {
		if detail.Type == ActionShoot {
			shoot = detail
		}
	}
	if len(shoot.Targets) != 1 || shoot.Targets[0].UnitID != "u2" || shoot.Targets[0].Weapon != "Bow" {
		t.Fatalf("shoot details = %+v, want one bow target", shoot)
	}

	g.Units[1].Y = 900
	if containsString(LegalActions(g), ActionShoot) {
		t.Fatalf("shoot should not be legal out of range, actions=%v", LegalActions(g))
	}
}

func TestShootingWeaponAndSpecialAbilityParsing(t *testing.T) {
	unit := Unit{Name: "Elf Ballista", Equipment: []string{"Hand Weapon"}, Special: []string{"Indirect Fire", "Shielding (1)", "Large"}}
	weapon, rangeMM, ok := shootingWeapon(unit)
	if !ok || weapon != "Ballista" || rangeMM != 750 {
		t.Fatalf("weapon=%q range=%.0f ok=%v, want Ballista 750 true", weapon, rangeMM, ok)
	}
	for _, ability := range []string{"Indirect Fire", "Shielding", "Large"} {
		if !hasSpecialAbility(unit, ability) {
			t.Fatalf("expected ability %q in %+v", ability, unit.Special)
		}
	}
}

func TestShootingLineOfSightFrontArcAndBlocking(t *testing.T) {
	g := shootingTestGame(t, UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1, Stats: UnitStats{A: 6, D: 8, CD: 1, H: 1}, Equipment: []string{"Bow"}}, UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1, Stats: UnitStats{A: 5, D: 8, CD: 1, H: 1}})
	if !containsString(LegalActions(g), ActionShoot) {
		t.Fatalf("front target should be legal, actions=%v", LegalActions(g))
	}

	g.Units[1].Y = 420
	if containsString(LegalActions(g), ActionShoot) {
		t.Fatalf("target behind front arc should not be legal, actions=%v", LegalActions(g))
	}

	g = shootingTestGameWithBlocker(t, nil)
	if containsString(LegalActions(g), ActionShoot) {
		t.Fatalf("ordinary blocker should block LOS, actions=%v", LegalActions(g))
	}
}

func TestIndirectFireBypassesLineOfSightBlocker(t *testing.T) {
	g := shootingTestGameWithBlocker(t, []string{"Indirect Fire"})
	if !containsString(LegalActions(g), ActionShoot) {
		t.Fatalf("indirect fire should bypass LOS blocker, actions=%v", LegalActions(g))
	}
}

func TestLargeTargetIgnoresOrdinaryLineOfSightBlocker(t *testing.T) {
	g := shootingTestGameWithBlocker(t, nil)
	g.Units[2].Special = []string{"Large"}
	if !containsString(LegalActions(g), ActionShoot) {
		t.Fatalf("large target should ignore ordinary blocker, actions=%v", LegalActions(g))
	}
}

func TestShootActionRejectsSecondShotInActivation(t *testing.T) {
	engine := NewEngine(7)
	g := shootingTestGame(t, UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1, Stats: UnitStats{A: 20, D: 8, CD: 1, H: 1}, Equipment: []string{"Bow"}}, UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5, Stats: UnitStats{A: 11, D: 1, CD: 1, H: 1}})
	if _, err := engine.ApplyAction(g, ActionRequest{PlayerID: 1, UnitID: "u1", Type: ActionShoot, TargetUnitID: "u2"}); err != nil {
		t.Fatal(err)
	}
	g.CurrentActivation = &Activation{UnitID: "u1", PlayerID: 1, Success: true, ActionsRemaining: 1, ShotsTaken: 1}
	if _, err := engine.ApplyAction(g, ActionRequest{PlayerID: 1, UnitID: "u1", Type: ActionShoot, TargetUnitID: "u2"}); err == nil {
		t.Fatal("expected second shot in same activation to be rejected")
	}
}

func TestShootActionRejectedAfterDisorderClearingActivation(t *testing.T) {
	engine := NewEngine(7)
	g := shootingTestGame(t, UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1, Stats: UnitStats{A: 20, D: 8, CD: 1, H: 1}, Equipment: []string{"Bow"}}, UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5, Stats: UnitStats{A: 11, D: 1, CD: 1, H: 1}})
	g.CurrentActivation = &Activation{UnitID: "u1", PlayerID: 1, Success: true, LimitedToSimpleAction: true, ActionsRemaining: 1}

	if containsString(LegalActions(g), ActionShoot) {
		t.Fatalf("shoot should not be legal after clearing disorder, actions=%v", LegalActions(g))
	}
	if _, err := engine.ApplyAction(g, ActionRequest{PlayerID: 1, UnitID: "u1", Type: ActionShoot, TargetUnitID: "u2"}); err == nil {
		t.Fatal("expected shooting after clearing disorder to be rejected")
	}
}

func TestActivateMarksDisorderClearingActivationSimpleOnly(t *testing.T) {
	engine := NewEngine(7)
	g := shootingTestGame(t, UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1, Stats: UnitStats{A: 20, D: 8, CD: 1, H: 1}, Equipment: []string{"Bow"}}, UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5, Stats: UnitStats{A: 11, D: 1, CD: 1, H: 1}})
	g.Phase = "awaiting_activation"
	g.CurrentActivation = nil
	g.Units[0].ActivationNumber = 1
	g.Units[0].Disordered = true

	if _, _, err := engine.Activate(g, ActivateRequest{PlayerID: 1, UnitID: "u1"}); err != nil {
		t.Fatal(err)
	}
	if g.CurrentActivation == nil || !g.CurrentActivation.LimitedToSimpleAction {
		t.Fatalf("activation = %+v, want limited to simple action", g.CurrentActivation)
	}
	if containsString(LegalActions(g), ActionShoot) {
		t.Fatalf("shoot should not be legal after activation cleared disorder, actions=%v", LegalActions(g))
	}
}

func TestShootingShieldingDiceReductionCasualtiesMoraleAndSnapshot(t *testing.T) {
	engine := NewEngine(3)
	g := shootingTestGame(t, UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5, Stats: UnitStats{A: 20, D: 8, CD: 1, H: 1}, Equipment: []string{"Bow"}}, UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5, MaxHealth: 3, CurrentHealth: 3, CurrentHealthSet: true, Stats: UnitStats{A: 11, D: 1, CD: 1, H: 3}, Special: []string{"Shielding (1)"}})
	before, err := Snapshot(g)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := engine.ApplyAction(g, ActionRequest{PlayerID: 1, UnitID: "u1", Type: ActionShoot, TargetUnitID: "u2"}); err != nil {
		t.Fatal(err)
	}
	if g.PendingChoice == nil || g.PendingChoice.Kind != "shielding_shoot" {
		t.Fatalf("pending choice = %+v, want explicit shooting Shielding choice", g.PendingChoice)
	}
	rec, err := engine.ApplyAction(g, ActionRequest{PlayerID: 2, UnitID: "u2", Type: ActionResolveChoice, Choice: "shield:1"})
	if err != nil {
		t.Fatal(err)
	}
	result := rec.Result.(map[string]any)["shooting"].(ShootResult)
	if result.DiceCount != 4 || result.ShieldingLevel != 1 {
		t.Fatalf("shooting = %+v, want 4 dice after Shielding 1", result)
	}
	if len(result.Casualties) == 0 || len(result.MoraleTests) == 0 {
		t.Fatalf("shooting result should include casualties and morale: %+v", result)
	}
	restored, err := Restore(before)
	if err != nil {
		t.Fatal(err)
	}
	if len(restored.ActionHistory) != 0 || restored.CurrentActivation == nil || restored.CurrentActivation.ShotsTaken != 0 {
		t.Fatalf("restored snapshot = actions %d activation %+v, want pre-shot state", len(restored.ActionHistory), restored.CurrentActivation)
	}
}

func TestNewGameSupportsMultipleUnitsPerPlayer(t *testing.T) {
	engine := NewEngine(1)
	g, err := engine.NewGame(Setup{
		Player1Units: []UnitSetup{
			{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5},
			{BaseWidthMM: 50, BaseDepthMM: 50, Count: 1},
		},
		Player2Units: []UnitSetup{
			{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5},
			{BaseWidthMM: 25, BaseDepthMM: 50, Count: 3},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Units) != 4 {
		t.Fatalf("got %d units", len(g.Units))
	}
	if g.Units[0].ID != "u1" || g.Units[1].ID != "p1-u2" || g.Units[2].ID != "u2" || g.Units[3].ID != "p2-u2" {
		t.Fatalf("unexpected unit ids: %+v", []string{g.Units[0].ID, g.Units[1].ID, g.Units[2].ID, g.Units[3].ID})
	}
}

func TestUnevenUnitCountsFinishRemainingActivationsBeforeNewRound(t *testing.T) {
	engine := NewEngine(1)
	g, err := engine.NewGame(Setup{
		Player1Units: []UnitSetup{
			{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5},
			{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5},
		},
		Player2Units: []UnitSetup{
			{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	placeDefaultUnits(g)
	g.ActivePlayer = 1

	finishActivation(t, engine, g, "u1", 1)
	if g.ActivePlayer != 2 || g.Round != 1 {
		t.Fatalf("after p1 first activation got player %d round %d", g.ActivePlayer, g.Round)
	}
	finishActivation(t, engine, g, "u2", 2)
	if g.ActivePlayer != 1 || g.Round != 1 {
		t.Fatalf("player 1 should finish extra units, got player %d round %d", g.ActivePlayer, g.Round)
	}
	finishActivation(t, engine, g, "p1-u2", 1)
	if g.Round != 2 || g.ActivePlayer != g.FirstPlayer {
		t.Fatalf("round should reset after all units activate, got player %d round %d first %d", g.ActivePlayer, g.Round, g.FirstPlayer)
	}
}

func TestCannotActivateAlreadyActivatedUnitWhenMultipleChoicesExist(t *testing.T) {
	engine := NewEngine(1)
	g, err := engine.NewGame(Setup{
		Player1Units: []UnitSetup{
			{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5},
			{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5},
		},
		Player2Units: []UnitSetup{
			{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	placeDefaultUnits(g)
	g.ActivePlayer = 1
	finishActivation(t, engine, g, "u1", 1)
	g.ActivePlayer = 1
	if _, _, err := engine.Activate(g, ActivateRequest{PlayerID: 1, UnitID: "u1"}); err == nil {
		t.Fatal("expected already activated error")
	}
	if _, _, err := engine.Activate(g, ActivateRequest{PlayerID: 1, UnitID: "p1-u2"}); err != nil {
		t.Fatal(err)
	}
}

func TestAboutFaceSwapsOfficerWithLastFullRankAndKeepsPartialRankBack(t *testing.T) {
	engine := NewEngine(4)
	g, err := engine.NewGame(Setup{
		Player1: UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 12},
		Player2: UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5},
	})
	if err != nil {
		t.Fatal(err)
	}
	placeDefaultUnits(g)
	unit := &g.Units[0]
	officer, ok := miniByKey(unit, "p1-u1-m03")
	if !ok {
		t.Fatal("missing officer mini")
	}
	swapTarget, ok := miniByKey(unit, "p1-u1-m08")
	if !ok {
		t.Fatal("missing last-full-rank target")
	}
	if !officer.IsOfficer || swapTarget.IsOfficer {
		t.Fatal("unexpected initial officer assignment")
	}
	expectedOfficerX, expectedOfficerY := miniWorldCenter(*unit, swapTarget, unit.FacingDeg)
	g.CurrentActivation = &Activation{UnitID: unit.ID, PlayerID: unit.PlayerID, Success: true, ActionsRemaining: 1}
	if _, err := engine.ApplyAction(g, ActionRequest{PlayerID: unit.PlayerID, UnitID: unit.ID, Type: ActionAboutFace}); err != nil {
		t.Fatal(err)
	}
	updated, _ := findUnit(g, unit.ID)
	officers := 0
	positions := map[[2]float64]bool{}
	for _, mini := range updated.Minis {
		if mini.IsOfficer {
			officers++
			if mini.Rank != 0 {
				t.Fatalf("officer moved out of front rank: %+v", mini)
			}
		}
		key := [2]float64{mini.RelX, mini.RelY}
		if positions[key] {
			t.Fatalf("overlapping mini at %+v", key)
		}
		positions[key] = true
	}
	if officers != 1 {
		t.Fatalf("got %d officers", officers)
	}
	officer, _ = miniByKey(updated, "p1-u1-m03")
	if !officer.IsOfficer || officer.Rank != 0 || officer.File != 2 {
		t.Fatalf("officer not in new front rank same file: %+v", officer)
	}
	officerX, officerY := miniWorldCenter(*updated, officer, updated.FacingDeg)
	if mathRound(officerX) != mathRound(expectedOfficerX) || mathRound(officerY) != mathRound(expectedOfficerY) {
		t.Fatalf("officer did not pivot from swapped position: got (%v,%v), want (%v,%v)", officerX, officerY, expectedOfficerX, expectedOfficerY)
	}
	oldOfficerPlaceMini, _ := miniByKey(updated, "p1-u1-m08")
	if oldOfficerPlaceMini.Rank != 1 || oldOfficerPlaceMini.File != 2 {
		t.Fatalf("swap target did not move into old officer row: %+v", oldOfficerPlaceMini)
	}
	partialA, _ := miniByKey(updated, "p1-u1-m11")
	partialB, _ := miniByKey(updated, "p1-u1-m12")
	if partialA.Rank != 2 || partialA.File != 0 || partialB.Rank != 2 || partialB.File != 1 {
		t.Fatalf("partial rank not left-flushed at back: %+v %+v", partialA, partialB)
	}
	if updated.FacingDeg != 180 {
		t.Fatalf("got facing %d", updated.FacingDeg)
	}
}

func TestAboutFaceRejectsInvalidResultAndKeepsUnitUnchanged(t *testing.T) {
	engine := NewEngine(4)
	g, err := engine.NewGame(Setup{
		Player1: UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 12},
		Player2: UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5},
	})
	if err != nil {
		t.Fatal(err)
	}
	placeDefaultUnits(g)
	unit := &g.Units[0]
	blockedZone := TerrainZone{ID: "blocked-about-face", Type: TerrainImpassable, Shape: "rect", X: 120, Y: 105, Width: 125, Height: 25}
	g.Battlemap.Terrains = []TerrainZone{blockedZone}
	candidate := cloneUnit(*unit)
	if err := applyAboutFace(&candidate); err != nil {
		t.Fatal(err)
	}
	if unitOverlapsTerrain(*unit, unit.X, unit.Y, g.Battlemap.Terrains, TerrainImpassable) {
		t.Fatal("test setup overlaps before about face")
	}
	if !unitOverlapsTerrain(candidate, candidate.X, candidate.Y, g.Battlemap.Terrains, TerrainImpassable) {
		t.Fatal("test setup does not block about face result")
	}
	before := cloneUnit(*unit)
	g.CurrentActivation = &Activation{UnitID: unit.ID, PlayerID: unit.PlayerID, Success: true, ActionsRemaining: 1}

	if _, err := engine.ApplyAction(g, ActionRequest{PlayerID: unit.PlayerID, UnitID: unit.ID, Type: ActionAboutFace}); err == nil {
		t.Fatal("expected about face validation error")
	}
	updated, _ := findUnit(g, unit.ID)
	if updated.X != before.X || updated.Y != before.Y || updated.FacingDeg != before.FacingDeg {
		t.Fatalf("unit moved despite rejected about face: got (%v,%v,%d), want (%v,%v,%d)", updated.X, updated.Y, updated.FacingDeg, before.X, before.Y, before.FacingDeg)
	}
	for i := range updated.Minis {
		if updated.Minis[i].Rank != before.Minis[i].Rank || updated.Minis[i].File != before.Minis[i].File {
			t.Fatalf("mini %d changed despite rejected about face: got %+v want %+v", i, updated.Minis[i], before.Minis[i])
		}
	}
}

func firstUnitForPlayer(g *Game, playerID int) Unit {
	for _, unit := range g.Units {
		if unit.PlayerID == playerID {
			return unit
		}
	}
	return Unit{}
}

func placeDefaultUnits(g *Game) {
	p1 := 0
	p2 := 0
	for i := range g.Units {
		unit := &g.Units[i]
		switch unit.PlayerID {
		case 1:
			unit.X = 120
			unit.Y = float64(130 + p1*115)
			unit.FacingDeg = 0
			p1++
		case 2:
			unit.X = 520
			unit.Y = float64(360 - p2*115)
			unit.FacingDeg = 180
			p2++
		}
		unit.Placed = true
	}
	g.Phase = "awaiting_activation"
	g.ActivePlayer = g.FirstPlayer
}

func oneMiniUnit(id string, playerID int, x, y float64, facing int) Unit {
	return Unit{
		ID:              id,
		PlayerID:        playerID,
		MovementLimitMM: MovementLimitMM,
		X:               x,
		Y:               y,
		FacingDeg:       facing,
		Placed:          true,
		Minis: []Mini{{
			Key:     id + "-m1",
			WidthMM: 25,
			DepthMM: 25,
		}},
	}
}

func formationUnit(id string, playerID int, x, y float64, facing, count int) Unit {
	base, _ := Base(25, 25)
	unit := Unit{
		ID:              id,
		PlayerID:        playerID,
		Base:            base,
		MovementLimitMM: MovementLimitMM,
		X:               x,
		Y:               y,
		FacingDeg:       facing,
		Placed:          true,
	}
	unit.Minis = layoutMinis(unit, count)
	return unit
}

func combatChoiceGame() *Game {
	attacker := formationUnit("u1", 1, 100, 75, 0, 1)
	attacker.Stats = UnitStats{A: 5, F: 1, D: 1, CD: 1, H: 20}
	setMiniHealth(&attacker, 20)
	defender := formationUnit("u2", 2, 100, 50, 0, 1)
	defender.Stats = UnitStats{A: 5, F: 1, D: 1, CD: 1, H: 20}
	setMiniHealth(&defender, 20)
	engagement := CombatEngagement{
		ID:                 "combat-test",
		AttackerUnitID:     "u1",
		DefenderUnitID:     "u2",
		DefenderFace:       CombatFaceRear,
		AxisDX:             0,
		AxisDY:             -1,
		Round:              1,
		CreatedActionIndex: 0,
		Active:             true,
	}
	return &Game{
		Round:               1,
		Phase:               "pending_combat_choice",
		ActivePlayer:        1,
		RandomSeed:          37,
		Battlemap:           Battlemaps()[0],
		Units:               []Unit{attacker, defender},
		Engagements:         []CombatEngagement{engagement},
		PendingCombatChoice: createPendingCombatChoice(engagement, attacker, defender, 0),
		CurrentActivation:   &Activation{UnitID: "u1", PlayerID: 1, Success: true, ActionsRemaining: 0},
	}
}

func setMiniHealth(unit *Unit, health int) {
	for i := range unit.Minis {
		unit.Minis[i].HealthRemaining = health
	}
}

func finishActivation(t *testing.T, engine *Engine, g *Game, unitID string, playerID int) {
	t.Helper()
	if _, _, err := engine.Activate(g, ActivateRequest{PlayerID: playerID, UnitID: unitID}); err != nil {
		t.Fatal(err)
	}
	unit, ok := findUnit(g, unitID)
	if !ok {
		t.Fatalf("missing unit %s", unitID)
	}
	for g.CurrentActivation != nil {
		if _, err := engine.ApplyAction(g, ActionRequest{PlayerID: playerID, UnitID: unit.ID, Type: ActionPivot, FacingDeg: unit.FacingDeg}); err != nil {
			t.Fatal(err)
		}
	}
}

func shootingTestGame(t *testing.T, attackerSetup, targetSetup UnitSetup) *Game {
	t.Helper()
	engine := NewEngine(1)
	g, err := engine.NewGame(Setup{Player1: attackerSetup, Player2: targetSetup})
	if err != nil {
		t.Fatal(err)
	}
	g.Phase = "activated"
	g.ActivePlayer = 1
	g.CurrentActivation = &Activation{UnitID: "u1", PlayerID: 1, Success: true, ActionsRemaining: 2}
	g.Units[0].Placed = true
	g.Units[0].X = 100
	g.Units[0].Y = 300
	g.Units[0].FacingDeg = 0
	g.Units[1].Placed = true
	g.Units[1].X = 100
	g.Units[1].Y = 100
	g.Units[1].FacingDeg = 180
	return g
}

func shootingTestGameWithBlocker(t *testing.T, attackerSpecial []string) *Game {
	t.Helper()
	engine := NewEngine(1)
	g, err := engine.NewGame(Setup{
		Player1Units: []UnitSetup{
			{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1, Stats: UnitStats{A: 6, D: 8, CD: 1, H: 1}, Equipment: []string{"Bow"}, Special: attackerSpecial},
			{BaseWidthMM: 100, BaseDepthMM: 50, Count: 1, Stats: UnitStats{A: 5, D: 8, CD: 1, H: 1}},
		},
		Player2: UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1, Stats: UnitStats{A: 5, D: 8, CD: 1, H: 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	g.Phase = "activated"
	g.ActivePlayer = 1
	g.CurrentActivation = &Activation{UnitID: "u1", PlayerID: 1, Success: true, ActionsRemaining: 2}
	g.Units[0].Placed = true
	g.Units[0].X = 100
	g.Units[0].Y = 300
	g.Units[0].FacingDeg = 0
	g.Units[1].Placed = true
	g.Units[1].X = 0
	g.Units[1].Y = 200
	g.Units[1].FacingDeg = 0
	g.Units[1].Minis[0].WidthMM = 300
	g.Units[2].Placed = true
	g.Units[2].X = 100
	g.Units[2].Y = 100
	g.Units[2].FacingDeg = 180
	return g
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func hasCombatModifier(modifiers []CombatModifier, label string) bool {
	for _, modifier := range modifiers {
		if modifier.Label == label {
			return true
		}
	}
	return false
}

func TestAttachedProfilesOfficerElectionAndExactAbilityParsing(t *testing.T) {
	engine := NewEngine(11)
	g, err := engine.NewGame(Setup{
		Player1: UnitSetup{
			BaseWidthMM: 25, BaseDepthMM: 25, Count: 2, Name: "Guard", Nation: "Dwarf",
			Stats: UnitStats{A: 4, D: 8, CD: 1, H: 1},
			Attachments: []MiniSetup{
				{Name: "Captain", Nation: "Human", ArmyUnitID: "captain-line", Stats: UnitStats{A: 6, D: 9, CD: 2, H: 2, Pts: 90}, Special: []string{"Command (1)", "Wild Charge"}},
				{Name: "Thane", Nation: "Dwarf", ArmyUnitID: "thane-line", Stats: UnitStats{A: 5, D: 10, CD: 2, H: 3, Pts: 50}, Special: []string{"Champion", "Water Walk"}},
			},
		},
		Player2: UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	unit := g.Units[0]
	if len(unit.Minis) != 4 || !unit.Minis[2].IsAttachment || unit.Minis[2].ArmyUnitID != "captain-line" || unit.Minis[2].Stats.Pts != 90 {
		t.Fatalf("attached mini profiles not preserved: %+v", unit.Minis)
	}
	if !unit.Minis[2].IsOfficer || unit.Minis[3].IsOfficer || unit.Minis[2].Rank != 0 || unit.Minis[2].File != 1 {
		t.Fatalf("highest-points commander should be the front-center Officer: %+v", unit.Minis)
	}
	if !hasSpecialAbility(unit, "Waterwalk") || !hasSpecialAbility(unit, "Water Walk") {
		t.Fatal("Water Walk and Waterwalk should canonicalize to one exact ability")
	}
	wildOnly := Unit{Special: []string{"Wild Charge", "Magic Items"}}
	if hasSpecialAbility(wildOnly, "Charge") {
		t.Fatal("Charge must not substring-match Wild Charge")
	}
	if !hasSpecialAbility(wildOnly, "Wild Charge") || !hasSpecialAbility(wildOnly, "Magic Items") {
		t.Fatal("exact boolean abilities were not found")
	}
	if got := unitAbilityLevel(Unit{Special: []string{"Shielding (3)"}}, "Shielding"); got != 3 {
		t.Fatalf("Shielding level = %d, want 3", got)
	}
	if hasSpecialAbility(Unit{Special: []string{"Shielding elite"}}, "Shielding") {
		t.Fatal("ability parser accepted a non-exact suffix")
	}
}

func activationOfficerTestGame(t *testing.T, attachment MiniSetup) *Game {
	t.Helper()
	g, err := NewEngine(1).NewGame(Setup{
		Player1: UnitSetup{
			BaseWidthMM: 25,
			BaseDepthMM: 25,
			Count:       2,
			Name:        "Guard",
			Stats:       UnitStats{A: 7, D: 8, CD: 1, H: 1},
			Attachments: []MiniSetup{attachment},
		},
		Player2: UnitSetup{
			BaseWidthMM: 25,
			BaseDepthMM: 25,
			Count:       1,
			Stats:       UnitStats{A: 5, D: 8, CD: 1, H: 1},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestActivationTargetUsesElectedChampionOfficer(t *testing.T) {
	g := activationOfficerTestGame(t, MiniSetup{
		Name:    "Hero",
		Stats:   UnitStats{A: 2, D: 9, CD: 2, H: 1, Pts: 50},
		Special: []string{"Champion"},
	})

	unit := g.Units[0]
	if got := activationTarget(unit); got != 2 {
		t.Fatalf("activation target = %d, want elected Champion A 2", got)
	}
	if officer := unit.Minis[2]; !officer.IsOfficer || !officer.IsAttachment {
		t.Fatalf("Champion was not elected as attached officer: %+v", officer)
	}
}

func TestActivationTargetUsesElectedCommanderOfficer(t *testing.T) {
	g := activationOfficerTestGame(t, MiniSetup{
		Name:    "Captain",
		Stats:   UnitStats{A: 3, D: 9, CD: 2, H: 1, Pts: 50},
		Special: []string{"Command (2)"},
	})

	unit := g.Units[0]
	if got := activationTarget(unit); got != 3 {
		t.Fatalf("activation target = %d, want elected Commander A 3", got)
	}
	if officer := unit.Minis[2]; !officer.IsOfficer || !officer.IsAttachment {
		t.Fatalf("Commander was not elected as attached officer: %+v", officer)
	}
}

func TestActivationTargetFallsBackAfterOfficerDeathAndTemporaryPromotion(t *testing.T) {
	g := activationOfficerTestGame(t, MiniSetup{
		Name:    "Captain",
		Stats:   UnitStats{A: 2, D: 9, CD: 2, H: 1, Pts: 50},
		Special: []string{"Command (1)"},
	})
	unit := &g.Units[0]

	hits := applyHitsToOfficer(unit, 1)
	if len(hits.Casualties) != 1 || !hits.Casualties[0].OfficerDied {
		t.Fatalf("expected Commander death, got %+v", hits)
	}
	if got := activationTarget(*unit); got != unit.ActivationNumber || got != 7 {
		t.Fatalf("activation target after promotion = %d, want base %d", got, unit.ActivationNumber)
	}
	promoted := hits.Casualties[0].PromotedOfficerMiniKey
	if promoted == "" {
		t.Fatal("expected a temporary officer promotion")
	}
	for _, mini := range unit.Minis {
		if mini.Key == promoted && (!mini.IsOfficer || !mini.IsTemporaryOfficer) {
			t.Fatalf("promoted mini is not the temporary officer: %+v", mini)
		}
	}
	if got := activationDiceCount(g, *unit); got != 1 {
		t.Fatalf("activation dice after one officer death = %d, want 1", got)
	}
}

func TestActivationTargetIgnoresUnrelatedCharacterMini(t *testing.T) {
	g := activationOfficerTestGame(t, MiniSetup{
		Name:    "Hero",
		Stats:   UnitStats{A: 3, D: 9, CD: 2, H: 1, Pts: 50},
		Special: []string{"Champion"},
	})
	unit := g.Units[0]
	unrelated := unit.Minis[0]
	unrelated.Key = "unrelated-commander"
	unrelated.IsOfficer = false
	unrelated.IsAttachment = true
	unrelated.Name = "Visiting Commander"
	unrelated.Stats = UnitStats{A: 1, D: 9, CD: 2, H: 1, Pts: 100}
	unrelated.Special = []string{"Command (3)"}
	unit.Minis = append(unit.Minis, unrelated)

	if got := activationTarget(unit); got != 3 {
		t.Fatalf("activation target = %d, want elected Champion A 3", got)
	}
}

func TestCommanderAuraCommandChainMonsterExclusionAndOfficerDeath(t *testing.T) {
	engine := NewEngine(12)
	g, err := engine.NewGame(Setup{
		Player1Units: []UnitSetup{
			{
				BaseWidthMM: 25, BaseDepthMM: 25, Count: 1, Name: "Command",
				Stats:       UnitStats{A: 9, D: 8, CD: 1, H: 1},
				Attachments: []MiniSetup{{Name: "General", Stats: UnitStats{A: 1, D: 10, CD: 2, H: 1, Pts: 100}, Special: []string{"Command (2)"}}},
			},
			{BaseWidthMM: 25, BaseDepthMM: 25, Count: 2, Name: "Infantry", Stats: UnitStats{A: 5, D: 8, CD: 1, H: 1}},
			{BaseWidthMM: 50, BaseDepthMM: 100, Count: 1, Name: "Monster", Stats: UnitStats{A: 5, D: 10, CD: 2, H: 4}, Special: []string{"Monster"}},
		},
		Player2: UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1, Stats: UnitStats{A: 5, D: 8, H: 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for i := range g.Units {
		g.Units[i].Placed = true
		g.Units[i].X = 100 + float64(i*35)
		g.Units[i].Y = 200
	}
	g.Phase = "awaiting_activation"
	g.ActivePlayer = 1
	if got := activationTarget(g.Units[0]); got != 1 {
		t.Fatalf("commander activation target = %d, want its A 1 instead of base target", got)
	}
	if got := activationDiceCount(g, g.Units[1]); got != 3 {
		t.Fatalf("commander aura activation dice = %d, want capped 3", got)
	}
	if _, _, err := engine.Activate(g, ActivateRequest{PlayerID: 1, UnitID: "u1"}); err != nil {
		t.Fatal(err)
	}
	if g.PendingChoice == nil || g.PendingChoice.Kind != "command_activation" {
		t.Fatalf("successful commander activation should stage a choice: %+v", g.PendingChoice)
	}
	for _, option := range g.PendingChoice.Options {
		if option.TargetUnitID == "p1-u3" {
			t.Fatal("Monster was offered as a positive Command target")
		}
	}
	if _, err := engine.ApplyAction(g, ActionRequest{PlayerID: 1, UnitID: "u1", Type: ActionResolveChoice, Choice: "unit:p1-u2"}); err != nil {
		t.Fatal(err)
	}
	if g.CurrentActivation == nil || g.CurrentActivation.UnitID != "p1-u2" || !g.CurrentActivation.IsCommandFollowUp || g.CommandChain == nil {
		t.Fatalf("Command follow-up did not internally start: activation=%+v chain=%+v", g.CurrentActivation, g.CommandChain)
	}

	unit := &g.Units[1]
	officerKey := ""
	for _, mini := range unit.Minis {
		if mini.IsOfficer {
			officerKey = mini.Key
		}
	}
	hits := applyHitsToOfficer(unit, 1)
	if len(hits.Casualties) != 1 || !hits.Casualties[0].OfficerDied || unit.OfficerDeaths != 1 {
		t.Fatalf("Officer death feedback/state = %+v unit=%+v", hits, unit)
	}
	if hits.Casualties[0].MiniKey != officerKey || hits.Casualties[0].PromotedOfficerMiniKey == "" {
		t.Fatalf("Officer targeting/promotion = %+v", hits.Casualties[0])
	}
	if got := activationDiceCount(g, *unit); got != 2 {
		t.Fatalf("Officer death plus commander aura dice = %d, want 2", got)
	}
}

func TestChampionDieOfficerTargetChoicePersistsAndBypassesLastToDie(t *testing.T) {
	engine := NewEngine(13)
	g := shootingTestGame(t,
		UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1, Stats: UnitStats{A: 20, D: 8, CD: 1, H: 1}, Equipment: []string{"Bow"}, Special: []string{"Champion"}},
		UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 2, Stats: UnitStats{A: 1, D: 1, CD: 1, H: 1}},
	)
	if _, err := engine.ApplyAction(g, ActionRequest{PlayerID: 1, UnitID: "u1", Type: ActionShoot, TargetUnitID: "u2"}); err != nil {
		t.Fatal(err)
	}
	if g.PendingChoice == nil || g.PendingChoice.Kind != "champion_officer_target" || g.StagedResolution == nil || g.StagedResolution.Shoot == nil {
		t.Fatalf("Champion hit should stage Officer choice: pending=%+v staged=%+v", g.PendingChoice, g.StagedResolution)
	}
	staged := g.StagedResolution.Shoot
	if staged.ChampionDieIndex == nil || len(staged.Dice) != 1 || staged.Dice[0].Kind != "champion" || staged.Dice[0].Hits < 2 {
		t.Fatalf("Champion die annotation/hit bonus missing: %+v", staged)
	}
	snapshot, err := Snapshot(g)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := Restore(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if restored.PendingChoice == nil || restored.StagedResolution == nil || restored.StagedResolution.Shoot == nil {
		t.Fatal("staged Champion choice did not survive restore")
	}
	target := &g.Units[1]
	officer, err := pivotAnchor(target, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := engine.ApplyAction(g, ActionRequest{PlayerID: 1, UnitID: "u1", Type: ActionResolveChoice, Choice: "officer:" + officer.Key}); err != nil {
		t.Fatal(err)
	}
	if target.OfficerDeaths != 1 {
		t.Fatalf("targeted Officer was not killed: %+v", target)
	}
	ordinaryAlive := false
	for _, mini := range target.Minis {
		if mini.Key != officer.Key && !mini.Removed {
			ordinaryAlive = true
		}
	}
	if !ordinaryAlive {
		t.Fatal("Officer targeting should bypass last-to-die while an ordinary figure remains")
	}
}

func TestAimedFireClosestTargetAndOptionalIndirectFire(t *testing.T) {
	g := shootingTestGame(t,
		UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1, Stats: UnitStats{A: 6, D: 8, CD: 1, H: 1}, Equipment: []string{"Bow"}},
		UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1, Stats: UnitStats{A: 5, D: 8, CD: 1, H: 3}},
	)
	closer := formationUnit("near", 2, 210, 245, 180, 1)
	closer.Stats = UnitStats{A: 5, D: 8, H: 3}
	setMiniHealth(&closer, 3)
	g.Units = append(g.Units, closer)
	if _, err := legalShootTarget(g, g.Units[0], g.Units[1], g.CurrentActivation); err == nil {
		t.Fatal("ordinary shooting should reject a farther eligible target")
	}
	g.Units[0].Special = []string{"Aimed Fire"}
	if _, err := legalShootTarget(g, g.Units[0], g.Units[1], g.CurrentActivation); err != nil {
		t.Fatalf("Aimed Fire should allow the farther visible target: %v", err)
	}

	engine := NewEngine(14)
	indirect := shootingTestGameWithBlocker(t, []string{"Indirect Fire"})
	if _, err := engine.ApplyAction(indirect, ActionRequest{PlayerID: 1, UnitID: "u1", Type: ActionShoot, TargetUnitID: "u2"}); err == nil {
		t.Fatal("Indirect Fire must be explicitly selected; direct fire should remain blocked")
	}
	rec, err := engine.ApplyAction(indirect, ActionRequest{PlayerID: 1, UnitID: "u1", Type: ActionShoot, TargetUnitID: "u2", UseIndirect: true})
	if err != nil {
		t.Fatal(err)
	}
	shoot := rec.Result.(map[string]any)["shooting"].(ShootResult)
	if !shoot.UsedIndirect || !shoot.LOS.Indirect || !hasCombatModifier(shoot.Modifiers, "indirect fire") {
		t.Fatalf("Indirect Fire result lacks explicit LOS/modifier feedback: %+v", shoot)
	}
}

func TestArtilleryCrewMoveShootExclusionAndChargeBraceCourageHorrific(t *testing.T) {
	artillery := formationUnit("gun", 1, 100, 300, 0, 1)
	artillery.Stats = UnitStats{A: 5, D: 8, CD: 2, H: 3}
	artillery.Special = []string{"Artillery", "Crew (3)"}
	if got := shootingDiceCount(artillery, formationUnit("target", 2, 100, 100, 180, 1), 0); got != 6 {
		t.Fatalf("Crew (3) artillery shooting dice = %d, want 6", got)
	}
	if got := combatDiceCount(artillery, CombatFaceFront); got != 6 {
		t.Fatalf("Crew (3) artillery combat dice = %d, want 6", got)
	}
	g := shootingTestGame(t,
		UnitSetup{BaseWidthMM: 100, BaseDepthMM: 50, Count: 1, Stats: artillery.Stats, Equipment: []string{"Ballista"}, Special: artillery.Special},
		UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1, Stats: UnitStats{A: 5, D: 8, H: 3}},
	)
	g.CurrentActivation.MovesTaken = 1
	if containsString(LegalActions(g), ActionShoot) {
		t.Fatal("Artillery should not expose Shoot after moving")
	}
	g.CurrentActivation.MovesTaken = 0
	g.CurrentActivation.ShotsTaken = 1
	if containsString(LegalActions(g), ActionMove) {
		t.Fatal("Artillery should not expose Move after shooting")
	}

	charger := formationUnit("charge", 1, 0, 0, 0, 1)
	charger.Stats = UnitStats{A: 5}
	charger.Special = []string{"Charge (2)"}
	braced := formationUnit("brace", 2, 0, 0, 180, 1)
	braced.Stats = UnitStats{D: 8}
	braced.Special = []string{"Brace"}
	target, modifiers := combatTargetNumber(&Game{}, charger, braced, CombatFaceFront, CombatFaceFront, charger.ID, false)
	if target != 3 || !hasCombatModifier(modifiers, "Charge") || !hasCombatModifier(modifiers, "Brace reduces Charge") {
		t.Fatalf("Charge/Brace target = %d modifiers=%+v, want base 3 plus rank 1 and net Charge -1", target, modifiers)
	}
	braced.Special = []string{"Courage (2)"}
	moraleTarget, moraleModifiers := moraleTargetNumber(braced, false, false)
	if moraleTarget != braced.Stats.A-2 || !hasCombatModifier(moraleModifiers, "Courage") {
		t.Fatalf("Courage morale target=%d modifiers=%+v", moraleTarget, moraleModifiers)
	}
	braced.OfficerDeaths = 1
	horrific := formationUnit("horror", 1, 0, 0, 0, 1)
	horrific.Special = []string{"Horrific"}
	moraleGame := &Game{RandomSeed: 3, Units: []Unit{braced, horrific}}
	if rolls := rollMoraleDice(moraleGame, braced, horrific); len(rolls) != 1 {
		t.Fatalf("Officer death plus Horrific should leave minimum one morale die, got %v", rolls)
	}
}

func TestDiscorporateBreathsTagsAndRoundExpiry(t *testing.T) {
	engine := NewEngine(15)
	g := shootingTestGame(t,
		UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1, Stats: UnitStats{A: 5, D: 8, CD: 1, H: 2}, Special: []string{"Discorporate"}},
		UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1, Stats: UnitStats{A: 5, D: 8, H: 2}},
	)
	rec, err := engine.ApplyAction(g, ActionRequest{PlayerID: 1, UnitID: "u1", Type: ActionDiscorporate, X: 350, Y: 300, FacingDeg: 90})
	if err != nil {
		t.Fatal(err)
	}
	teleport := rec.Result.(map[string]any)["discorporate"].(MoveResult)
	if teleport.Status != "discorporated" || g.Units[0].X != 350 || g.Units[0].FacingDeg != 90 || g.CurrentActivation != nil {
		t.Fatalf("Discorporate did not replace the activation: result=%+v unit=%+v activation=%+v", teleport, g.Units[0], g.CurrentActivation)
	}

	fireGame := shootingTestGame(t,
		UnitSetup{BaseWidthMM: 50, BaseDepthMM: 100, Count: 1, Stats: UnitStats{A: 8, D: 10, CD: 2, H: 4}, Special: []string{"Fire Breath"}},
		UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1, Stats: UnitStats{A: 2, D: 8, F: 3, H: 20}},
	)
	setMiniHealth(&fireGame.Units[1], 20)
	fireRec, err := engine.ApplyAction(fireGame, ActionRequest{PlayerID: 1, UnitID: "u1", Type: ActionFireBreath, TargetUnitID: "u2"})
	if err != nil {
		t.Fatal(err)
	}
	fire := fireRec.Result.(map[string]any)["fireBreath"].(ShootResult)
	if fire.DiceCount != 5 || fire.ShieldingLevel != 0 || len(fire.MoraleTests) != 1 {
		t.Fatalf("Fire Breath must roll five, ignore Shielding, and force morale: %+v", fire)
	}

	poisonGame := shootingTestGame(t,
		UnitSetup{BaseWidthMM: 50, BaseDepthMM: 100, Count: 1, Stats: UnitStats{A: 8, D: 10, CD: 2, H: 4}, Special: []string{"Poisonous Breath"}},
		UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1, Stats: UnitStats{A: 2, D: 8, F: 3, H: 20}},
	)
	setMiniHealth(&poisonGame.Units[1], 20)
	poisonRec, err := engine.ApplyAction(poisonGame, ActionRequest{PlayerID: 1, UnitID: "u1", Type: ActionPoisonousBreath, TargetUnitID: "u2"})
	if err != nil {
		t.Fatal(err)
	}
	poison := poisonRec.Result.(map[string]any)["poisonousBreath"].(ShootResult)
	if poison.DiceCount != 5 || len(poison.MoraleTests) != 0 || !unitHasTag(poisonGame.Units[1], "poisoned", poisonGame.Round) || poisonGame.Units[1].Stats.F != 2 {
		t.Fatalf("Poisonous Breath result/tag/F penalty = %+v target=%+v", poison, poisonGame.Units[1])
	}
	expireRoundTags(poisonGame, poisonGame.Round)
	if unitHasTag(poisonGame.Units[1], "poisoned", poisonGame.Round) || poisonGame.Units[1].Stats.F != 3 {
		t.Fatalf("poisoned tag/F penalty did not expire: %+v", poisonGame.Units[1])
	}
}

func TestFireOverNimbleFlyingWaterwalkAndMonsterMetadata(t *testing.T) {
	fireOver := shootingTestGameWithBlocker(t, []string{"Fire Over"})
	if !containsString(LegalActions(fireOver), ActionShoot) {
		t.Fatal("Fire Over should ignore one ordinary unit within 3 inches")
	}
	fireOver.Units[1].Special = []string{"Large"}
	if containsString(LegalActions(fireOver), ActionShoot) {
		t.Fatal("Fire Over must not ignore a Large blocker")
	}

	terrain := []TerrainZone{
		{ID: "rough", Type: TerrainRough, Shape: "rect", X: 0, Y: 0, Width: 100, Height: 180},
		{ID: "water", Type: TerrainWater, Shape: "rect", X: 100, Y: 0, Width: 100, Height: 180},
	}
	base := formationUnit("walker", 1, 10, 120, 0, 1)
	base.MovementLimitMM = 100
	ordinary := cloneUnit(base)
	moved, err := applyMove(&ordinary, &Activation{}, ActionRequest{Direction: "forward", DistanceMM: 80}, terrain, nil)
	if err != nil {
		t.Fatal(err)
	}
	if moved != 50 {
		t.Fatalf("ordinary rough movement = %.0f, want 50", moved)
	}
	nimble := cloneUnit(base)
	nimble.Special = []string{"Nimble"}
	moved, err = applyMove(&nimble, &Activation{}, ActionRequest{Direction: "forward", DistanceMM: 80}, terrain, nil)
	if err != nil || moved != 80 {
		t.Fatalf("Nimble rough movement = %.0f err=%v, want 80", moved, err)
	}
	water := formationUnit("water", 1, 110, 120, 0, 1)
	water.MovementLimitMM = 100
	water.Special = []string{"Waterwalk"}
	moved, err = applyMove(&water, &Activation{}, ActionRequest{Direction: "forward", DistanceMM: 80}, terrain, nil)
	if err != nil || moved != 80 {
		t.Fatalf("Waterwalk water movement = %.0f err=%v, want 80", moved, err)
	}

	flying := formationUnit("fly", 1, 300, 220, 0, 1)
	flying.Special = []string{"Flying", "Magic Items"}
	flying.MovementLimitMM = 200
	flyGame := &Game{
		Battlemap: Battlemap{Name: "fly", WidthMM: 600, HeightMM: 400, Terrains: []TerrainZone{{ID: "wall", Type: TerrainImpassable, Shape: "rect", X: 280, Y: 100, Width: 80, Height: 80}}},
		Units:     []Unit{flying}, CurrentActivation: &Activation{UnitID: "fly", PlayerID: 1, Success: true, ActionsRemaining: 2},
	}
	move, err := NewEngine(16).applyMove(flyGame, &flyGame.Units[0], flyGame.CurrentActivation, ActionRequest{Direction: "forward", DistanceMM: 150}, 0)
	if err != nil || move.DistanceMM != 150 {
		t.Fatalf("Flying should cross impassable terrain: move=%+v err=%v", move, err)
	}
	monster := Unit{Special: []string{"Monster", "Magic Items"}}
	if !hasChampionDie(monster) || !hasSpecialAbility(monster, "Magic Items") {
		t.Fatal("Monster Champion die or metadata-only Magic Items missing")
	}
	if _, err := newUnit(1, "bad", "Hydra", UnitSetup{BaseWidthMM: 50, BaseDepthMM: 50, Count: 2, Special: []string{"Monster"}}, 5, 0, 0, 0); err == nil {
		t.Fatal("Monster should be rejected unless it is a unit-of-one")
	}
}

func TestStoneGazeAndRegenerateTriggerOnFailedActivationAndBlockActions(t *testing.T) {
	engine := NewEngine(17)
	g, err := engine.NewGame(Setup{
		Player1: UnitSetup{
			BaseWidthMM: 25, BaseDepthMM: 25, Count: 1, Name: "Gorgon",
			Stats: UnitStats{A: 20, D: 9, CD: 1, H: 3}, Special: []string{"Stone Gaze", "Regenerate (2)"},
		},
		Player2: UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1, Name: "Target", Stats: UnitStats{A: 20, D: 8, H: 3}},
	})
	if err != nil {
		t.Fatal(err)
	}
	g.Phase = "awaiting_activation"
	g.ActivePlayer = 1
	g.Units[0].Placed = true
	g.Units[0].X, g.Units[0].Y, g.Units[0].FacingDeg = 100, 300, 0
	g.Units[0].Minis[0].HealthRemaining = 1
	g.Units[0].ActivationNumber = 20
	g.Units[1].Placed = true
	g.Units[1].X, g.Units[1].Y, g.Units[1].FacingDeg = 100, 100, 180
	g.Units[1].Disordered = true
	nearFriend := oneMiniUnit("u3", 2, 250, 100, 180)
	nearFriend.Stats.A = 20
	nearFriend.Disordered = true
	g.Units = append(g.Units, nearFriend)
	rec, _, err := engine.Activate(g, ActivateRequest{PlayerID: 1, UnitID: "u1"})
	if err != nil {
		t.Fatal(err)
	}
	if rec.Result.(map[string]any)["success"].(bool) {
		t.Fatal("activation target 20 should fail on D10s")
	}
	if g.Units[0].Minis[0].HealthRemaining != 3 {
		t.Fatalf("Regenerate on failed activation health=%d, want 3", g.Units[0].Minis[0].HealthRemaining)
	}
	if g.PendingChoice == nil || g.PendingChoice.Kind != "stone_gaze" || g.Phase != "pending_choice" {
		t.Fatalf("Stone Gaze did not trigger on failed activation: %+v", g.PendingChoice)
	}
	if _, err := engine.ApplyAction(g, ActionRequest{PlayerID: 1, UnitID: "u1", Type: ActionMove, Direction: "forward", DistanceMM: 10}); err == nil {
		t.Fatal("unrelated actions must be blocked by Stone Gaze choice")
	}
	snapshot, err := Snapshot(g)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := Restore(snapshot)
	if err != nil || restored.PendingChoice == nil || restored.StagedResolution == nil {
		t.Fatalf("Stone Gaze staged state did not restore: game=%+v err=%v", restored, err)
	}
	choice := g.PendingChoice.Options[0].ID
	resolve, err := engine.ApplyAction(g, ActionRequest{PlayerID: 1, UnitID: "u1", Type: ActionResolveChoice, Choice: choice})
	if err != nil {
		t.Fatal(err)
	}
	result := resolve.Result.(map[string]any)
	if _, ok := result["roll"]; !ok || g.PendingChoice != nil {
		t.Fatalf("Stone Gaze resolution feedback/state = %+v pending=%+v", result, g.PendingChoice)
	}
	morale := result["moraleTests"].([]MoraleTestResult)
	broken := result["brokenUnits"].([]string)
	if len(morale) != 2 || morale[0].UnitID != "u2" || morale[0].Cascade || morale[1].UnitID != "u3" || !morale[1].Cascade ||
		!containsString(broken, "u2") || !containsString(broken, "u3") {
		t.Fatalf("Stone Gaze morale/cascade feedback = tests %+v broken %v", morale, broken)
	}
	if !g.Units[1].Broken || !g.Units[2].Broken || !moraleTestedThisRound(g)["u2"] || !moraleTestedThisRound(g)["u3"] {
		t.Fatalf("Stone Gaze morale/cascade state = target %+v nearby %+v history %v", g.Units[1], g.Units[2], moraleTestedThisRound(g))
	}
}

func TestStoneGazeMoraleCarriesIntoResumedCombat(t *testing.T) {
	engine := NewEngine(27)
	g, err := engine.NewGame(Setup{
		Player1: UnitSetup{
			BaseWidthMM: 25, BaseDepthMM: 25, Count: 1, Name: "Gorgon",
			Stats: UnitStats{A: 20, D: 100, CD: 1, H: 20}, Special: []string{"Stone Gaze"},
		},
		Player2: UnitSetup{
			BaseWidthMM: 25, BaseDepthMM: 25, Count: 1, Name: "Target",
			Stats: UnitStats{A: 20, D: 1, CD: 1, H: 20},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	g.Phase = "awaiting_activation"
	g.ActivePlayer = 1
	g.Units[0].Placed = true
	g.Units[0].X, g.Units[0].Y, g.Units[0].FacingDeg = 100, 100, 0
	g.Units[0].ActivationNumber = 20
	setMiniHealth(&g.Units[0], 20)
	g.Units[1].Placed = true
	g.Units[1].X, g.Units[1].Y, g.Units[1].FacingDeg = 100, 75, 180
	setMiniHealth(&g.Units[1], 20)
	g.Engagements = []CombatEngagement{{
		ID: "stone-combat", AttackerUnitID: "u1", DefenderUnitID: "u2", DefenderFace: CombatFaceFront,
		Round: 1, CreatedActionIndex: -1, Active: true,
	}}
	if _, _, err := engine.Activate(g, ActivateRequest{PlayerID: 1, UnitID: "u1"}); err != nil {
		t.Fatal(err)
	}
	resolve, err := engine.ApplyAction(g, ActionRequest{
		PlayerID: 1, UnitID: "u1", Type: ActionResolveChoice, Choice: g.PendingChoice.Options[0].ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	result := resolve.Result.(map[string]any)
	stoneMorale := result["moraleTests"].([]MoraleTestResult)
	combats := result["combatRounds"].([]CombatRoundResult)
	if len(stoneMorale) != 1 || stoneMorale[0].UnitID != "u2" || len(combats) != 1 {
		t.Fatalf("Stone Gaze/resumed combat feedback = morale %+v combats %+v", stoneMorale, combats)
	}
	for _, morale := range combats[0].MoraleTests {
		if morale.UnitID == "u2" {
			t.Fatalf("resumed combat repeated Stone Gaze morale test: %+v", combats[0].MoraleTests)
		}
	}
	if !g.Units[1].Disordered || g.Units[1].Broken {
		t.Fatalf("target took morale more than once: %+v", g.Units[1])
	}
}

func TestCombatShieldingChoiceAndWildChargeResponseAreStagedAndReplaySafe(t *testing.T) {
	engine := NewEngine(18)
	attacker := formationUnit("a", 1, 100, 100, 0, 2)
	attacker.Stats = UnitStats{A: 5, D: 8, CD: 2, H: 10}
	setMiniHealth(&attacker, 10)
	defender := formationUnit("d", 2, 100, 75, 180, 2)
	defender.Stats = UnitStats{A: 5, D: 8, CD: 2, H: 10}
	defender.Special = []string{"Shielding (2)"}
	setMiniHealth(&defender, 10)
	engagement := CombatEngagement{ID: "shield", AttackerUnitID: "a", DefenderUnitID: "d", DefenderFace: CombatFaceFront, Active: true, Round: 1, CreatedActionIndex: 0}
	g := &Game{
		Round: 1, ActivePlayer: 1, Phase: "activated", RandomSeed: 18, Battlemap: Battlemaps()[0],
		Units: []Unit{attacker, defender}, Engagements: []CombatEngagement{engagement},
		CurrentActivation: &Activation{UnitID: "a", PlayerID: 1, Success: true, ActionsRemaining: 2},
	}
	initial := engine.resolveCombatRound(g, engagement, 5, "a", nil)
	if initial.Attacker.DiceCount != 0 || g.PendingChoice == nil || g.PendingChoice.Kind != "shielding_combat" {
		t.Fatalf("combat Shielding should stage before rolls: combat=%+v pending=%+v", initial, g.PendingChoice)
	}
	rec, err := engine.ApplyAction(g, ActionRequest{PlayerID: 2, UnitID: "d", Type: ActionResolveChoice, Choice: "shield:2"})
	if err != nil {
		t.Fatal(err)
	}
	combat := rec.Result.(map[string]any)["combat"].(CombatRoundResult)
	if combat.Attacker.DiceCount != 2 || combat.Defender.DiceCount != 2 || combat.Attacker.ShieldingDiceLost != 2 || combat.Defender.ShieldingDiceLost != 2 {
		t.Fatalf("Shielding combat dice = attacker %+v defender %+v", combat.Attacker, combat.Defender)
	}

	wildAttacker := formationUnit("wild", 1, 100, 100, 0, 1)
	wildAttacker.Stats = UnitStats{A: 3, D: 8, CD: 2, H: 20}
	wildAttacker.Special = []string{"Wild Charge"}
	setMiniHealth(&wildAttacker, 20)
	wildDefender := formationUnit("other", 2, 100, 75, 180, 1)
	wildDefender.Stats = UnitStats{A: 3, D: 8, CD: 2, H: 20}
	setMiniHealth(&wildDefender, 20)
	wildEngagement := CombatEngagement{ID: "wild-combat", AttackerUnitID: "wild", DefenderUnitID: "other", DefenderFace: CombatFaceFront, Active: true, Round: 1, CreatedActionIndex: 0}
	wildGame := &Game{
		Round: 1, ActivePlayer: 1, Phase: "activated", RandomSeed: 99, Battlemap: Battlemaps()[0],
		Units: []Unit{wildAttacker, wildDefender}, Engagements: []CombatEngagement{wildEngagement},
		CurrentActivation: &Activation{UnitID: "wild", PlayerID: 1, Success: true, ActionsRemaining: 2},
	}
	rolled := engine.resolveCombatRound(wildGame, wildEngagement, 7, "wild", nil)
	if wildGame.PendingChoice == nil || wildGame.PendingChoice.Kind != "wild_charge" || len(rolled.Attacker.Dice) == 0 {
		t.Fatalf("Wild Charge should stage after annotated rolls: combat=%+v pending=%+v", rolled, wildGame.PendingChoice)
	}
	beforeReroll, err := Snapshot(wildGame)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := engine.ApplyAction(wildGame, ActionRequest{PlayerID: 1, UnitID: "wild", Type: ActionResolveChoice, Choice: "reroll:0"}); err != nil {
		t.Fatal(err)
	}
	if wildGame.PendingChoice == nil || wildGame.PendingChoice.Kind != "wild_charge_response" || wildGame.StagedResolution == nil {
		t.Fatalf("opponent Wild Charge response was not staged: %+v", wildGame.PendingChoice)
	}
	liveReroll := wildGame.StagedResolution.Combat.Attacker.Dice[0].Value
	replay, err := Restore(beforeReroll)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := engine.ApplyAction(replay, ActionRequest{PlayerID: 1, UnitID: "wild", Type: ActionResolveChoice, Choice: "reroll:0"}); err != nil {
		t.Fatal(err)
	}
	if replay.StagedResolution.Combat.Attacker.Dice[0].Value != liveReroll {
		t.Fatalf("restored Wild Charge reroll=%d, want deterministic %d", replay.StagedResolution.Combat.Attacker.Dice[0].Value, liveReroll)
	}
	final, err := engine.ApplyAction(wildGame, ActionRequest{PlayerID: 2, UnitID: "other", Type: ActionResolveChoice, Choice: ChoiceDecline})
	if err != nil {
		t.Fatal(err)
	}
	resolved := final.Result.(map[string]any)["combat"].(CombatRoundResult)
	if resolved.Attacker.Dice[0].RerolledFrom == nil || wildGame.PendingChoice != nil {
		t.Fatalf("Wild Charge final staged result = %+v pending=%+v", resolved.Attacker.Dice[0], wildGame.PendingChoice)
	}
}

func TestSetupUsesActivationStatAndValidatesAttachmentRace(t *testing.T) {
	engine := NewEngine(21)
	g, err := engine.NewGame(Setup{
		Player1: UnitSetup{
			BaseWidthMM: 25, BaseDepthMM: 25, Count: 1, Nation: "North", Race: "Elf",
			Stats:       UnitStats{A: 3, H: 9},
			Attachments: []MiniSetup{{Name: "Warden", Nation: "South", Race: "Elf", Special: []string{"Champion"}}},
		},
		Player2: UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	if g.Units[0].ActivationNumber != 3 {
		t.Fatalf("activation number = %d, want A 3 rather than H 9", g.Units[0].ActivationNumber)
	}
	if g.Units[0].Race != "Elf" || g.Units[0].Minis[0].Race != "Elf" || g.Units[0].Minis[1].Race != "Elf" {
		t.Fatalf("race was not carried through unit and mini profiles: %+v", g.Units[0])
	}

	base := UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1, Nation: "Same Nation", Race: "Elf"}
	base.Attachments = []MiniSetup{{Nation: "Same Nation", Race: "Orc", Special: []string{"Champion"}}}
	if _, err := newUnit(1, "champion", "Champion", base, 3, 0, 0, 0); err == nil {
		t.Fatal("Champion-only attachment with a different race was accepted")
	}
	base.Attachments = []MiniSetup{{Race: "Orc", Special: []string{"Command (1)"}}}
	if _, err := newUnit(1, "command", "Command", base, 3, 0, 0, 0); err != nil {
		t.Fatalf("Command attachment should accept any race: %v", err)
	}
	base.Attachments = []MiniSetup{{Race: "Orc", Special: []string{"Champion", "Command (1)"}}}
	if _, err := newUnit(1, "dual", "Dual", base, 3, 0, 0, 0); err != nil {
		t.Fatalf("dual Command+Champion should follow Command eligibility: %v", err)
	}
	base.Attachments = []MiniSetup{{Race: "Elf", Special: []string{"Championed"}}}
	if _, err := newUnit(1, "plain", "Plain", base, 3, 0, 0, 0); err == nil {
		t.Fatal("attachment without exact Champion or Command was accepted")
	}
}

func TestMoraleHistoryRecognizesStagedCombatAndDirectFireBreath(t *testing.T) {
	combat := CombatRoundResult{MoraleTests: []MoraleTestResult{{UnitID: "combat-unit"}}}
	fire := ShootResult{MoraleTests: []MoraleTestResult{{UnitID: "fire-unit"}}}
	g := &Game{
		Round: 4,
		ActionHistory: []ActionRecord{{
			Round: 4,
			Result: map[string]any{
				"combat":     combat,
				"fireBreath": fire,
			},
		}},
	}
	tested := moraleTestedThisRound(g)
	if !tested["combat-unit"] || !tested["fire-unit"] {
		t.Fatalf("morale history missed staged combat or Fire Breath result: %v", tested)
	}
}

func TestBreathAttacksCompleteGameAfterDirectAndStagedResolution(t *testing.T) {
	engine := NewEngine(22)
	fireGame := shootingTestGame(t,
		UnitSetup{BaseWidthMM: 50, BaseDepthMM: 100, Count: 1, Stats: UnitStats{A: 20, D: 8, H: 4}, Special: []string{"Fire Breath"}},
		UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1, Stats: UnitStats{A: 1, D: 1, H: 1}},
	)
	if _, err := engine.ApplyAction(fireGame, ActionRequest{PlayerID: 1, UnitID: "u1", Type: ActionFireBreath, TargetUnitID: "u2"}); err != nil {
		t.Fatal(err)
	}
	if fireGame.Phase != "complete" || fireGame.WinnerPlayerID != 1 {
		t.Fatalf("resolved Fire Breath did not complete the game: phase=%q winner=%d", fireGame.Phase, fireGame.WinnerPlayerID)
	}

	poisonGame := shootingTestGame(t,
		UnitSetup{BaseWidthMM: 50, BaseDepthMM: 100, Count: 1, Stats: UnitStats{A: 20, D: 8, H: 4}, Special: []string{"Poisonous Breath"}},
		UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1, Stats: UnitStats{A: 1, D: 8, H: 1}},
	)
	if _, err := engine.ApplyAction(poisonGame, ActionRequest{PlayerID: 1, UnitID: "u1", Type: ActionPoisonousBreath, TargetUnitID: "u2"}); err != nil {
		t.Fatal(err)
	}
	if poisonGame.Phase != "complete" || poisonGame.WinnerPlayerID != 1 {
		t.Fatalf("resolved Poisonous Breath did not complete the game: phase=%q winner=%d", poisonGame.Phase, poisonGame.WinnerPlayerID)
	}

	stagedGame := shootingTestGame(t,
		UnitSetup{BaseWidthMM: 50, BaseDepthMM: 100, Count: 1, Stats: UnitStats{A: 20, D: 8, H: 4}, Special: []string{"Fire Breath", "Champion"}},
		UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1, Stats: UnitStats{A: 1, D: 1, H: 1}},
	)
	if _, err := engine.ApplyAction(stagedGame, ActionRequest{PlayerID: 1, UnitID: "u1", Type: ActionFireBreath, TargetUnitID: "u2"}); err != nil {
		t.Fatal(err)
	}
	if stagedGame.PendingChoice == nil || stagedGame.Phase == "complete" {
		t.Fatalf("Champion Fire Breath should wait for its staged choice: pending=%+v phase=%q", stagedGame.PendingChoice, stagedGame.Phase)
	}
	if _, err := engine.ApplyAction(stagedGame, ActionRequest{PlayerID: 1, UnitID: "u1", Type: ActionResolveChoice, Choice: "unit"}); err != nil {
		t.Fatal(err)
	}
	if stagedGame.Phase != "complete" || stagedGame.WinnerPlayerID != 1 {
		t.Fatalf("staged Fire Breath did not complete the game: phase=%q winner=%d", stagedGame.Phase, stagedGame.WinnerPlayerID)
	}
}

func TestFireBreathIndirectTargetsAndArtilleryMoveShootRules(t *testing.T) {
	engine := NewEngine(23)
	indirect := shootingTestGameWithBlocker(t, []string{"Fire Breath", "Indirect Fire"})
	baseTarget, _ := shootingTargetNumber(indirect, indirect.Units[0], indirect.Units[2], indirect.CurrentActivation)
	if !containsString(LegalActions(indirect), ActionFireBreath) {
		t.Fatalf("indirect Fire Breath target should make the action legal: %v", LegalActions(indirect))
	}
	var fireDetail *LegalAction
	for _, detail := range LegalActionDetails(indirect) {
		if detail.Type == ActionFireBreath {
			copy := detail
			fireDetail = &copy
			break
		}
	}
	if fireDetail == nil || len(fireDetail.Targets) != 1 || fireDetail.Targets[0].UnitID != "u2" ||
		!fireDetail.Targets[0].CanUseIndirect || !fireDetail.Targets[0].LOS.Indirect || len(fireDetail.Targets[0].SpotterUnitIDs) == 0 {
		t.Fatalf("Fire Breath legal target lacks direct/indirect structure: %+v", fireDetail)
	}
	rec, err := engine.ApplyAction(indirect, ActionRequest{PlayerID: 1, UnitID: "u1", Type: ActionFireBreath, TargetUnitID: "u2", UseIndirect: true})
	if err != nil {
		t.Fatal(err)
	}
	fire := rec.Result.(map[string]any)["fireBreath"].(ShootResult)
	if !fire.UsedIndirect || !fire.LOS.Indirect || fire.DiceCount != 5 || fire.TargetNumber != baseTarget+1 || !hasCombatModifier(fire.Modifiers, "indirect fire") {
		t.Fatalf("indirect Fire Breath result = %+v, want five dice and +1 TN", fire)
	}

	artilleryFire := shootingTestGame(t,
		UnitSetup{BaseWidthMM: 100, BaseDepthMM: 50, Count: 1, Stats: UnitStats{A: 2, D: 8, H: 4}, Special: []string{"Artillery", "Fire Breath"}},
		UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1, Stats: UnitStats{A: 1, D: 8, H: 20}},
	)
	artilleryFire.CurrentActivation.MovesTaken = 1
	if containsString(LegalActions(artilleryFire), ActionFireBreath) {
		t.Fatal("Artillery exposed Fire Breath after moving")
	}
	if _, err := engine.ApplyAction(artilleryFire, ActionRequest{PlayerID: 1, UnitID: "u1", Type: ActionFireBreath, TargetUnitID: "u2"}); err == nil {
		t.Fatal("Artillery used Fire Breath after moving")
	}

	artilleryPoison := shootingTestGame(t,
		UnitSetup{BaseWidthMM: 100, BaseDepthMM: 50, Count: 1, Stats: UnitStats{A: 1, D: 8, H: 4}, Special: []string{"Artillery", "Poisonous Breath"}},
		UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1, Stats: UnitStats{A: 1, D: 8, F: 2, H: 20}},
	)
	artilleryPoison.CurrentActivation.MovesTaken = 1
	if _, err := engine.ApplyAction(artilleryPoison, ActionRequest{PlayerID: 1, UnitID: "u1", Type: ActionPoisonousBreath, TargetUnitID: "u2"}); err != nil {
		t.Fatalf("Artillery restriction must not be invented for Poisonous Breath: %v", err)
	}
	if !containsString(LegalActions(artilleryPoison), ActionMove) {
		t.Fatalf("Artillery should still be able to move after Poisonous Breath: %v", LegalActions(artilleryPoison))
	}
}

func TestShootingShieldingUsesGeometricRearFacing(t *testing.T) {
	engine := NewEngine(24)
	direct := shootingTestGame(t,
		UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1, Stats: UnitStats{A: 1, D: 8, CD: 2, H: 1}, Equipment: []string{"Bow"}},
		UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1, MaxHealth: 10, CurrentHealth: 10, CurrentHealthSet: true, Stats: UnitStats{A: 1, D: 20, H: 10}, Special: []string{"Shielding (2)"}},
	)
	direct.Units[1].FacingDeg = 0
	detail, err := legalShootTarget(direct, direct.Units[0], direct.Units[1], direct.CurrentActivation)
	if err != nil {
		t.Fatal(err)
	}
	if detail.LOS.TargetFacing != "single" || shootingTargetFacing(direct.Units[0], direct.Units[1]) != CombatFaceRear {
		t.Fatalf("test geometry did not produce a unit-of-one rear attack: %+v", detail.LOS)
	}
	if availableShootingShielding(direct.Units[0], direct.Units[1], detail) != 0 {
		t.Fatal("unit-of-one rear attack incorrectly allowed Shielding")
	}
	rec, err := engine.ApplyAction(direct, ActionRequest{PlayerID: 1, UnitID: "u1", Type: ActionShoot, TargetUnitID: "u2"})
	if err != nil {
		t.Fatal(err)
	}
	if direct.PendingChoice != nil || rec.Result.(map[string]any)["shooting"].(ShootResult).ShieldingLevel != 0 {
		t.Fatalf("rear shooting should resolve without a Shielding choice: pending=%+v", direct.PendingChoice)
	}

	indirect := shootingTestGameWithBlocker(t, []string{"Indirect Fire"})
	indirect.Units[0].Stats.CD = 2
	indirect.Units[2].Special = []string{"Shielding (2)"}
	indirect.Units[2].FacingDeg = 0
	rec, err = engine.ApplyAction(indirect, ActionRequest{PlayerID: 1, UnitID: "u1", Type: ActionShoot, TargetUnitID: "u2", UseIndirect: true})
	if err != nil {
		t.Fatal(err)
	}
	shot := rec.Result.(map[string]any)["shooting"].(ShootResult)
	if indirect.PendingChoice != nil || !shot.LOS.Indirect || shootingTargetFacing(indirect.Units[0], indirect.Units[2]) != CombatFaceRear {
		t.Fatalf("indirect rear attack incorrectly staged Shielding: shot=%+v pending=%+v", shot, indirect.PendingChoice)
	}
}

func TestStagedCombatResumesEveryEngagementAndSnapshot(t *testing.T) {
	engine := NewEngine(25)
	active := formationUnit("active", 1, 100, 100, 0, 1)
	active.Stats = UnitStats{A: 0, D: 30, CD: 2, H: 20}
	active.LastActivatedRound = 1
	setMiniHealth(&active, 20)
	first := formationUnit("first", 2, 100, 75, 180, 1)
	first.Stats = UnitStats{A: 0, D: 30, CD: 2, H: 20}
	first.Special = []string{"Shielding (1)"}
	setMiniHealth(&first, 20)
	second := formationUnit("second", 2, 125, 100, 270, 1)
	second.Stats = UnitStats{A: 0, D: 30, CD: 2, H: 20}
	setMiniHealth(&second, 20)
	engagements := []CombatEngagement{
		{ID: "first-combat", AttackerUnitID: "active", DefenderUnitID: "first", DefenderFace: CombatFaceFront, Round: 1, CreatedActionIndex: 0, Active: true},
		{ID: "second-combat", AttackerUnitID: "active", DefenderUnitID: "second", DefenderFace: CombatFaceFront, Round: 1, CreatedActionIndex: -1, Active: true},
	}
	g := &Game{
		Round: 1, FirstPlayer: 1, ActivePlayer: 1, Phase: "activated", RandomSeed: 25, Battlemap: Battlemaps()[0],
		Units: []Unit{active, first, second}, Engagements: engagements,
		CurrentActivation: &Activation{UnitID: "active", PlayerID: 1, Success: true, ActionsRemaining: 1},
	}
	initial := engine.resolveCombatsForUnit(g, "active", 0)
	if len(initial) != 1 || g.PendingChoice == nil || g.PendingChoice.Kind != "shielding_combat" {
		t.Fatalf("first engagement was not staged before the remaining one: results=%+v pending=%+v", initial, g.PendingChoice)
	}
	snapshot, err := Snapshot(g)
	if err != nil {
		t.Fatal(err)
	}
	replay, err := Restore(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	live, err := engine.ApplyAction(g, ActionRequest{PlayerID: 2, UnitID: "first", Type: ActionResolveChoice, Choice: "shield:1"})
	if err != nil {
		t.Fatal(err)
	}
	replayed, err := engine.ApplyAction(replay, ActionRequest{PlayerID: 2, UnitID: "first", Type: ActionResolveChoice, Choice: "shield:1"})
	if err != nil {
		t.Fatal(err)
	}
	liveRounds := live.Result.(map[string]any)["combatRounds"].([]CombatRoundResult)
	replayedRounds := replayed.Result.(map[string]any)["combatRounds"].([]CombatRoundResult)
	if len(liveRounds) != 1 || liveRounds[0].EngagementID != "second-combat" || len(replayedRounds) != 1 ||
		replayedRounds[0].EngagementID != "second-combat" || g.Engagements[0].Active || g.Engagements[1].Active {
		t.Fatalf("remaining combat was not preserved/resolved: live=%+v replay=%+v engagements=%+v", liveRounds, replayedRounds, g.Engagements)
	}
	if len(live.Messages) < 3 || g.CurrentActivation != nil {
		t.Fatalf("combat messages or one-action settlement were lost: messages=%v activation=%+v", live.Messages, g.CurrentActivation)
	}
	if g.RandomRollIndex != replay.RandomRollIndex || liveRounds[0].Attacker.Rolls[0] != replayedRounds[0].Attacker.Rolls[0] {
		t.Fatalf("snapshot continuation diverged: live cursor=%d replay cursor=%d", g.RandomRollIndex, replay.RandomRollIndex)
	}
}

func TestStagedActivationCombatOffersPrimaryCommandOnce(t *testing.T) {
	engine := NewEngine(26)
	root := formationUnit("root", 1, 100, 100, 0, 1)
	root.Stats = UnitStats{A: 0, D: 30, CD: 2, H: 20}
	root.Minis[0].Special = []string{"Command (1)"}
	root.Minis[0].Stats.Pts = 100
	root.LastActivatedRound = 1
	setMiniHealth(&root, 20)
	friend := formationUnit("friend", 1, 140, 100, 0, 1)
	friend.Stats = UnitStats{A: 5, D: 8, H: 2}
	setMiniHealth(&friend, 2)
	enemy := formationUnit("enemy", 2, 100, 75, 180, 1)
	enemy.Stats = UnitStats{A: 0, D: 30, CD: 2, H: 20}
	enemy.Special = []string{"Shielding (1)"}
	setMiniHealth(&enemy, 20)
	engagement := CombatEngagement{
		ID: "command-combat", AttackerUnitID: "root", DefenderUnitID: "enemy", DefenderFace: CombatFaceFront,
		Round: 1, CreatedActionIndex: -1, Active: true,
	}
	g := &Game{
		Round: 1, FirstPlayer: 1, ActivePlayer: 1, Phase: "activated", RandomSeed: 26, Battlemap: Battlemaps()[0],
		Units: []Unit{root, friend, enemy}, Engagements: []CombatEngagement{engagement},
		CurrentActivation: &Activation{UnitID: "root", PlayerID: 1, Success: true, ActionsRemaining: 2},
	}
	engine.resolveCombatsForUnit(g, "root", 0)
	rec, err := engine.ApplyAction(g, ActionRequest{PlayerID: 2, UnitID: "enemy", Type: ActionResolveChoice, Choice: "shield:1"})
	if err != nil {
		t.Fatal(err)
	}
	if g.PendingChoice == nil || g.PendingChoice.Kind != "command_activation" || g.CommandChain == nil ||
		len(g.CommandChain.ActivatedUnitIDs) != 1 || g.CommandChain.ActivatedUnitIDs[0] != "root" {
		t.Fatalf("primary Command was not offered exactly once after staged combat: pending=%+v chain=%+v", g.PendingChoice, g.CommandChain)
	}
	result := rec.Result.(map[string]any)
	if result["pendingChoice"] != g.PendingChoice {
		t.Fatalf("Command offer was not preserved in the staged result: %+v", result)
	}
	commandMessages := 0
	for _, message := range rec.Messages {
		if message == "Command may activate a nearby friendly unit." {
			commandMessages++
		}
	}
	if commandMessages != 1 {
		t.Fatalf("Command offer message count = %d, want 1: %v", commandMessages, rec.Messages)
	}
}

func TestCombatWinnerChoiceResumesRemainingEngagements(t *testing.T) {
	engine := NewEngine(27)
	active := formationUnit("active", 1, 100, 100, 0, 1)
	active.Stats = UnitStats{A: 0, D: 30, CD: 2, H: 20}
	active.LastActivatedRound = 1
	setMiniHealth(&active, 20)
	first := formationUnit("first", 2, 100, 75, 180, 1)
	first.Stats = UnitStats{A: 0, D: 30, CD: 2, H: 20}
	setMiniHealth(&first, 20)
	second := formationUnit("second", 2, 125, 100, 270, 1)
	second.Stats = UnitStats{A: 0, D: 30, CD: 2, H: 20}
	setMiniHealth(&second, 20)
	firstEngagement := CombatEngagement{
		ID: "winner-choice", AttackerUnitID: "active", DefenderUnitID: "first", DefenderFace: CombatFaceFront,
		Round: 1, CreatedActionIndex: -1, Active: true,
	}
	secondEngagement := CombatEngagement{
		ID: "after-choice", AttackerUnitID: "active", DefenderUnitID: "second", DefenderFace: CombatFaceFront,
		Round: 1, CreatedActionIndex: -1, Active: true,
	}
	g := &Game{
		Round: 1, FirstPlayer: 1, ActivePlayer: 1, Phase: "pending_combat_choice", RandomSeed: 27, Battlemap: Battlemaps()[0],
		Units: []Unit{active, first, second}, Engagements: []CombatEngagement{firstEngagement, secondEngagement},
		PendingCombatChoice: createPendingCombatChoice(firstEngagement, active, first, 0),
		CurrentActivation:   &Activation{UnitID: "active", PlayerID: 1, Success: true, ActionsRemaining: 2},
		ActionHistory:       []ActionRecord{{Index: 0, Round: 1, Type: ActionActivate, PlayerID: 1, UnitID: "active"}},
	}
	rec, err := engine.ApplyAction(g, ActionRequest{PlayerID: 1, UnitID: "active", Type: ActionCombatPushback, CombatChoice: CombatChoiceDecline})
	if err != nil {
		t.Fatal(err)
	}
	rounds := rec.Result.(map[string]any)["combatRounds"].([]CombatRoundResult)
	if len(rounds) != 1 || rounds[0].EngagementID != "after-choice" || g.Engagements[0].Active || g.Engagements[1].Active {
		t.Fatalf("combat winner choice did not resume remaining engagement: rounds=%+v engagements=%+v", rounds, g.Engagements)
	}
	if len(rec.Messages) < 2 || g.PendingCombatChoice != nil || g.CurrentActivation == nil || g.Phase != "activated" {
		t.Fatalf("remaining combat feedback or activation settlement was lost: messages=%v game=%+v", rec.Messages, g)
	}
}

func TestLegalActionDetailsPlacementContract(t *testing.T) {
	engine := NewEngine(51)
	g, err := engine.NewGame(Setup{
		Player1: UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1, Name: "First"},
		Player2: UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1, Name: "Second"},
	})
	if err != nil {
		t.Fatal(err)
	}
	g.ID = "placement-contract"
	g.StateVersion = 41

	detail := legalDetailByType(t, LegalActionDetails(g), ActionPlace)
	if detail.PlayerID != g.ActivePlayer || detail.UnitID == "" || len(detail.Options) != 1 {
		t.Fatalf("placement detail = %+v, want required active player/unit option", detail)
	}
	option := detail.Options[0]
	if option.Request.Type != ActionPlace || option.Request.PlayerID != detail.PlayerID ||
		option.Request.UnitID != detail.UnitID || option.Request.ExpectedStateVersion != 41 {
		t.Fatalf("placement request is not directly submitable: %+v", option.Request)
	}
	x := actionParameterByName(t, option.Parameters, "x")
	y := actionParameterByName(t, option.Parameters, "y")
	facing := actionParameterByName(t, option.Parameters, "facingDeg")
	if !x.Required || !y.Required || x.Minimum == nil || *x.Minimum != 0 || x.Maximum == nil || *x.Maximum != g.Battlemap.WidthMM ||
		y.Minimum == nil || *y.Minimum != 0 || y.Maximum == nil || *y.Maximum != g.Battlemap.HeightMM {
		t.Fatalf("placement coordinate constraints = x:%+v y:%+v", x, y)
	}
	if facing.Required || facing.Minimum == nil || *facing.Minimum != 0 || facing.Maximum == nil || *facing.Maximum != 359 {
		t.Fatalf("placement facing constraints = %+v", facing)
	}

	decision := AgentDecisionForGame(g)
	if decision.Kind != ActionPlace || decision.Method != "POST" || decision.Endpoint != "/api/games/placement-contract/placements" ||
		decision.PlayerID != g.ActivePlayer || decision.UnitID != detail.UnitID || len(decision.Options) != 1 {
		t.Fatalf("placement decision = %+v", decision)
	}
}

func TestLegalActionDetailsActivationTargets(t *testing.T) {
	ready := formationUnit("ready", 1, 100, 100, 0, 1)
	ready.Name = "Ready"
	used := formationUnit("used", 1, 150, 100, 0, 1)
	used.LastActivatedRound = 3
	broken := formationUnit("broken", 1, 200, 100, 0, 1)
	broken.Broken = true
	enemy := formationUnit("enemy", 2, 250, 100, 180, 1)
	g := &Game{
		ID: "activation-contract", StateVersion: 17, Round: 3, Phase: "awaiting_activation",
		ActivePlayer: 1, Battlemap: Battlemaps()[0], Units: []Unit{ready, used, broken, enemy},
	}

	detail := legalDetailByType(t, LegalActionDetails(g), ActionActivate)
	if len(detail.Options) != 1 || detail.Options[0].ID != "ready" {
		t.Fatalf("activation options = %+v, want only ready", detail.Options)
	}
	request := detail.Options[0].Request
	if request.Type != ActionActivate || request.PlayerID != 1 || request.UnitID != "ready" || request.ExpectedStateVersion != 17 {
		t.Fatalf("activation request = %+v", request)
	}
	decision := AgentDecisionForGame(g)
	if decision.Kind != ActionActivate || decision.Endpoint != "/api/games/activation-contract/activate" ||
		decision.Method != "POST" || len(decision.Options) != 1 {
		t.Fatalf("activation decision = %+v", decision)
	}
}

func TestLegalActionDetailsOrdinaryActionParameters(t *testing.T) {
	active := formationUnit("active", 1, 100, 300, 0, 2)
	active.Name = "Active"
	active.Minis[1].Removed = true
	active.Special = []string{"Discorporate"}
	enemy := formationUnit("enemy", 2, 100, 100, 180, 1)
	g := &Game{
		ID: "action-contract", StateVersion: 23, Round: 1, Phase: "activated", ActivePlayer: 1,
		Battlemap: Battlemaps()[0], Units: []Unit{active, enemy},
		CurrentActivation: &Activation{UnitID: "active", PlayerID: 1, Success: true, ActionsRemaining: 2, MovesTaken: 1},
	}

	move := legalDetailByType(t, LegalActionDetails(g), ActionMove)
	forward := actionOptionByID(t, move.Options, "forward")
	backward := actionOptionByID(t, move.Options, "backward")
	if forward.Request.Direction != "forward" || backward.Request.Direction != "backward" {
		t.Fatalf("move requests missing directions: forward=%+v backward=%+v", forward.Request, backward.Request)
	}
	forwardDistance := actionParameterByName(t, forward.Parameters, "distanceMm")
	backwardDistance := actionParameterByName(t, backward.Parameters, "distanceMm")
	if !forwardDistance.Required || !forwardDistance.ExclusiveMinimum || forwardDistance.Minimum == nil || *forwardDistance.Minimum != 0 ||
		forwardDistance.Maximum == nil || *forwardDistance.Maximum != 50 ||
		backwardDistance.Maximum == nil || *backwardDistance.Maximum != 25 {
		t.Fatalf("current move limits = forward:%+v backward:%+v", forwardDistance, backwardDistance)
	}

	pivot := legalDetailByType(t, LegalActionDetails(g), ActionPivot)
	if len(pivot.Options) != 1 || pivot.Options[0].Request.AnchorKey != active.Minis[0].Key {
		t.Fatalf("pivot options should contain active mini anchors only: %+v", pivot.Options)
	}
	facing := actionParameterByName(t, pivot.Options[0].Parameters, "facingDeg")
	if !facing.Required || facing.Maximum == nil || *facing.Maximum != 359 {
		t.Fatalf("pivot facing parameter = %+v", facing)
	}
	for _, action := range []string{ActionAboutFace, ActionSkip} {
		option := actionOptionByID(t, legalDetailByType(t, LegalActionDetails(g), action).Options, action)
		if len(option.Parameters) != 0 || option.Request.Type != action || option.Request.ExpectedStateVersion != 23 {
			t.Fatalf("%s option is not directly submitable: %+v", action, option)
		}
	}
}

func TestLegalActionDetailsTargetAndDiscorporateOptions(t *testing.T) {
	g := shootingTestGame(t,
		UnitSetup{
			BaseWidthMM: 25, BaseDepthMM: 25, Count: 1, Name: "Shooter",
			Stats: UnitStats{A: 6, D: 8, CD: 1, H: 1}, Equipment: []string{"Bow"},
			Special: []string{"Indirect Fire", "Fire Breath", "Poisonous Breath", "Discorporate"},
		},
		UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1, Name: "Target", Stats: UnitStats{A: 5, D: 8, CD: 1, H: 1}},
	)
	g.StateVersion = 31

	for _, action := range []string{ActionShoot, ActionFireBreath} {
		detail := legalDetailByType(t, LegalActionDetails(g), action)
		direct := actionOptionByID(t, detail.Options, "u2")
		indirect := actionOptionByID(t, detail.Options, "u2-indirect")
		if direct.Request.TargetUnitID != "u2" || direct.Request.UseIndirect ||
			indirect.Request.TargetUnitID != "u2" || !indirect.Request.UseIndirect {
			t.Fatalf("%s target variants = direct:%+v indirect:%+v", action, direct.Request, indirect.Request)
		}
	}
	poison := legalDetailByType(t, LegalActionDetails(g), ActionPoisonousBreath)
	if len(poison.Options) != 1 || poison.Options[0].Request.TargetUnitID != "u2" || poison.Options[0].Request.UseIndirect {
		t.Fatalf("poison target options = %+v", poison.Options)
	}
	discorporate := actionOptionByID(t, legalDetailByType(t, LegalActionDetails(g), ActionDiscorporate).Options, ActionDiscorporate)
	for _, name := range []string{"x", "y", "facingDeg"} {
		if parameter := actionParameterByName(t, discorporate.Parameters, name); !parameter.Required {
			t.Fatalf("Discorporate parameter %s is not required: %+v", name, parameter)
		}
	}
	for _, detail := range LegalActionDetails(g) {
		for _, option := range detail.Options {
			if option.Request.ExpectedStateVersion != 31 {
				t.Fatalf("%s option state version = %d, want 31", detail.Type, option.Request.ExpectedStateVersion)
			}
		}
	}
}

func TestLegalActionDetailsGenericPendingChoice(t *testing.T) {
	dieIndex := 2
	g := &Game{
		ID: "choice-contract", StateVersion: 55, Phase: "pending_choice",
		PendingChoice: &PendingChoice{
			Kind: "champion", PlayerID: 2, UnitID: "unit", Prompt: "Choose the champion die.",
			Options: []ChoiceOption{{ID: "reroll", Label: "Reroll", DieIndex: &dieIndex}, {ID: ChoiceDecline, Label: "Decline"}},
		},
	}
	detail := legalDetailByType(t, LegalActionDetails(g), ActionResolveChoice)
	if len(detail.Options) != 2 {
		t.Fatalf("pending choice options = %+v", detail.Options)
	}
	for _, want := range []string{"reroll", ChoiceDecline} {
		option := actionOptionByID(t, detail.Options, want)
		if option.Request.Type != ActionResolveChoice || option.Request.Choice != want ||
			option.Request.PlayerID != 2 || option.Request.UnitID != "unit" || option.Request.ExpectedStateVersion != 55 {
			t.Fatalf("pending option %q request = %+v", want, option.Request)
		}
	}
	decision := AgentDecisionForGame(g)
	if decision.Kind != ActionResolveChoice || decision.Prompt != g.PendingChoice.Prompt ||
		decision.Endpoint != "/api/games/choice-contract/actions" || decision.Method != "POST" {
		t.Fatalf("pending choice decision = %+v", decision)
	}
}

func TestLegalActionDetailsCombatPushbackChoice(t *testing.T) {
	g := combatChoiceGame()
	g.ID = "combat-contract"
	g.StateVersion = 89
	detail := legalDetailByType(t, LegalActionDetails(g), ActionCombatPushback)
	if len(detail.Options) != len(g.PendingCombatChoice.Choices) {
		t.Fatalf("combat options = %+v", detail.Options)
	}
	pushback := actionOptionByID(t, detail.Options, CombatChoicePushback150)
	distance := actionParameterByName(t, pushback.Parameters, "distanceMm")
	if !distance.Required || !distance.ExclusiveMinimum || distance.Minimum == nil || *distance.Minimum != 0 ||
		distance.Maximum == nil || *distance.Maximum != 150 {
		t.Fatalf("pushback distance constraint = %+v", distance)
	}
	for _, option := range detail.Options {
		if option.Request.Type != ActionCombatPushback || option.Request.CombatChoice != option.ID ||
			option.Request.PlayerID != g.PendingCombatChoice.WinningPlayerID ||
			option.Request.UnitID != g.PendingCombatChoice.WinningUnitID || option.Request.ExpectedStateVersion != 89 {
			t.Fatalf("combat option request = %+v", option.Request)
		}
		if option.ID != CombatChoicePushback150 && len(option.Parameters) != 0 {
			t.Fatalf("combat option %q unexpectedly needs parameters: %+v", option.ID, option.Parameters)
		}
	}
	decision := AgentDecisionForGame(g)
	if decision.Kind != ActionCombatPushback || decision.Endpoint != "/api/games/combat-contract/actions" ||
		decision.Method != "POST" || decision.PlayerID != g.PendingCombatChoice.WinningPlayerID ||
		decision.UnitID != g.PendingCombatChoice.WinningUnitID {
		t.Fatalf("combat decision = %+v", decision)
	}
}

func TestAgentDecisionForCompleteGame(t *testing.T) {
	g := &Game{ID: "complete-contract", StateVersion: 144, Phase: "complete", WinnerPlayerID: 1}
	decision := AgentDecisionForGame(g)
	if decision.Kind != "complete" || decision.Prompt == "" || decision.Method != "" || decision.Endpoint != "" ||
		len(decision.Options) != 0 || len(LegalActionDetails(g)) != 0 {
		t.Fatalf("complete decision = %+v", decision)
	}
}

func legalDetailByType(t *testing.T, details []LegalAction, action string) LegalAction {
	t.Helper()
	for _, detail := range details {
		if detail.Type == action {
			return detail
		}
	}
	t.Fatalf("legal action %q not found in %+v", action, details)
	return LegalAction{}
}

func actionOptionByID(t *testing.T, options []ActionOption, id string) ActionOption {
	t.Helper()
	for _, option := range options {
		if option.ID == id {
			return option
		}
	}
	t.Fatalf("action option %q not found in %+v", id, options)
	return ActionOption{}
}

func actionParameterByName(t *testing.T, parameters []ActionParameter, name string) ActionParameter {
	t.Helper()
	for _, parameter := range parameters {
		if parameter.Name == name {
			return parameter
		}
	}
	t.Fatalf("action parameter %q not found in %+v", name, parameters)
	return ActionParameter{}
}

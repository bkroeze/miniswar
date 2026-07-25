package store

import (
	"database/sql"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"miniswar/internal/game"
)

func TestNormalizedStepsForkSharingAndInheritedAccess(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "branches.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	root, err := game.NewEngine(7).NewGame(game.Setup{
		BattlemapID: "old_road",
		Player1:     game.UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1},
		Player2:     game.UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	initial, err := game.Snapshot(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.CreateGame(root, initial, []GamePlayerAccess{{
		GameID:          root.ID,
		PlayerID:        1,
		Control:         game.PlayerControlHuman,
		AccessTokenHash: "creator-token-hash",
		JoinedAt:        time.Now().UTC().Format(time.RFC3339Nano),
	}}); err != nil {
		t.Fatal(err)
	}

	before := initial
	root.ActionHistory = append(root.ActionHistory, game.ActionRecord{})
	root.Round = 2
	root.StateVersion = 2
	if err := st.SaveMutation(root, 0, before, 1); err != nil {
		t.Fatal(err)
	}
	steps, err := st.Snapshots(root.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(steps) != 2 || steps[0].Index != 0 || steps[1].Index != 1 {
		t.Fatalf("root steps = %#v", steps)
	}
	if got, err := st.Snapshot(root.ID, -1); err != nil || got != initial {
		t.Fatalf("initial alias = %q, %v", got, err)
	}

	stepOne, err := st.Snapshot(root.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	var child game.Game
	if err := json.Unmarshal([]byte(stepOne), &child); err != nil {
		t.Fatal(err)
	}
	child.ID = "fork-child"
	ancestorCreatedAt := child.CreatedAt
	root.ActionHistory = append(root.ActionHistory, game.ActionRecord{Index: 1, Type: game.ActionResolveChoice})
	root.SelectedGameID = child.ID
	root.StateVersion = 3
	if err := st.AcceptFork(root, 1, &child, 1, 2); err != nil {
		t.Fatal(err)
	}
	if child.ParentGameID != root.ID || child.ForkStep != 1 || child.StateVersion != 3 {
		t.Fatalf("fork metadata = parent %q step %d version %d", child.ParentGameID, child.ForkStep, child.StateVersion)
	}
	if !child.CreatedAt.After(ancestorCreatedAt) {
		t.Fatalf("fork creation time = %s, want after ancestor %s", child.CreatedAt, ancestorCreatedAt)
	}
	for step := 0; step <= 1; step++ {
		var rootStepID, childStepID int64
		if err := st.db.QueryRow(`select step_id from game_steps where game_id = ? and step_index = ?`, root.ID, step).Scan(&rootStepID); err != nil {
			t.Fatal(err)
		}
		if err := st.db.QueryRow(`select step_id from game_steps where game_id = ? and step_index = ?`, child.ID, step).Scan(&childStepID); err != nil {
			t.Fatal(err)
		}
		if rootStepID != childStepID {
			t.Fatalf("step %d IDs differ: root=%d child=%d", step, rootStepID, childStepID)
		}
	}

	child.ActionHistory = append(child.ActionHistory, game.ActionRecord{})
	child.Round = 3
	child.StateVersion = 4
	if err := st.SaveMutation(&child, 1, stepOne, 3); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Snapshot(root.ID, 2); err != nil {
		t.Fatalf("root acceptance step: %v", err)
	}
	childSteps, err := st.Snapshots(child.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(childSteps) != 3 || childSteps[2].Index != 2 {
		t.Fatalf("child steps = %#v", childSteps)
	}

	loaded, err := st.GetGame(child.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.ID != child.ID || loaded.ParentGameID != root.ID || loaded.ForkStep != 1 {
		t.Fatalf("loaded fork metadata = %#v", loaded)
	}
	summaries, err := st.ListGames()
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, summary := range summaries {
		if summary.ID == child.ID {
			found = true
			if summary.ParentGameID != root.ID || summary.ForkStep != 1 {
				t.Fatalf("fork summary = %#v", summary)
			}
		}
	}
	if !found {
		t.Fatal("fork summary not found")
	}
	required, tokenHash, err := st.GamePlayerAccessTokenHash(child.ID, 1)
	if err != nil || !required || tokenHash != "creator-token-hash" {
		t.Fatalf("inherited access = required %v token %q err %v", required, tokenHash, err)
	}
	access, err := st.GamePlayerAccessByTokenHash("creator-token-hash")
	if err != nil {
		t.Fatal(err)
	}
	if access.GameID != child.ID {
		t.Fatalf("token resolved game = %q, want %q", access.GameID, child.ID)
	}
	rewound, err := game.Restore(initial)
	if err != nil {
		t.Fatal(err)
	}
	rewound.ID = root.ID
	rewound.StateVersion = 4
	if err := st.SaveRewind(rewound, -1, 3); err != nil {
		t.Fatal(err)
	}
	rewoundRoot, err := st.GetGame(root.ID)
	if err != nil {
		t.Fatal(err)
	}
	if rewoundRoot.SelectedGameID != child.ID {
		t.Fatalf("rewind changed selected game to %q, want %q", rewoundRoot.SelectedGameID, child.ID)
	}
	access, err = st.GamePlayerAccessByTokenHash("creator-token-hash")
	if err != nil {
		t.Fatal(err)
	}
	if access.GameID != child.ID {
		t.Fatalf("rewind changed token-selected game to %q, want %q", access.GameID, child.ID)
	}
	rootSteps, err := st.Snapshots(root.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(rootSteps) != 1 || rootSteps[0].Index != 0 {
		t.Fatalf("rewound root steps = %#v", rootSteps)
	}
	childSteps, err = st.Snapshots(child.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(childSteps) != 3 {
		t.Fatalf("rewind pruned shared child links: %#v", childSteps)
	}
	origin, err := st.ForkOrigin(child.ID)
	if err != nil {
		t.Fatal(err)
	}
	if origin != stepOne {
		t.Fatal("fork origin changed after rewinding its source")
	}
}

func TestOpenMigratesLegacySnapshotsIdempotently(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "legacy-history.sqlite")
	db, err := sql.Open("sqlite", sqliteDSN(dbPath))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
create table games (
  id text primary key,
  state_json text not null,
  state_version integer not null default 1,
  created_at text not null,
  updated_at text not null
);
create table snapshots (
  game_id text not null,
  action_index integer not null,
  state_json text not null,
  created_at text not null,
  primary key (game_id, action_index)
);`); err != nil {
		t.Fatal(err)
	}
	created := time.Now().UTC()
	initialGame := game.Game{ID: "legacy-game", Round: 1, CreatedAt: created}
	stepOneGame := initialGame
	stepOneGame.Round = 2
	stepOneGame.ActionHistory = []game.ActionRecord{{}}
	currentGame := stepOneGame
	currentGame.Round = 3
	currentGame.ActionHistory = append(currentGame.ActionHistory, game.ActionRecord{})
	initialState, _ := json.Marshal(initialGame)
	stepOneState, _ := json.Marshal(stepOneGame)
	currentState, _ := json.Marshal(currentGame)
	timestamp := created.Format(time.RFC3339Nano)
	if _, err := db.Exec(`insert into games(id, state_json, state_version, created_at, updated_at) values (?, ?, 5, ?, ?)`,
		initialGame.ID, string(currentState), timestamp, timestamp); err != nil {
		t.Fatal(err)
	}
	for _, snapshot := range []struct {
		index int
		state string
	}{{-1, string(initialState)}, {0, `{"duplicate":true}`}, {1, string(stepOneState)}} {
		if _, err := db.Exec(`insert into snapshots(game_id, action_index, state_json, created_at) values (?, ?, ?, ?)`,
			initialGame.ID, snapshot.index, snapshot.state, timestamp); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	st, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	steps, err := st.Snapshots(initialGame.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(steps) != 3 || steps[0].Index != 0 || steps[1].Index != 1 || steps[2].Index != 2 {
		t.Fatalf("migrated steps = %#v", steps)
	}
	if steps[0].GameJSON != string(initialState) || steps[1].GameJSON != string(stepOneState) || steps[2].GameJSON != string(currentState) {
		t.Fatal("legacy states were not mapped to exact normalized steps")
	}
	var legacyCount int
	if err := st.db.QueryRow(`select count(*) from snapshots where game_id = ?`, initialGame.ID).Scan(&legacyCount); err != nil {
		t.Fatal(err)
	}
	if legacyCount != 3 {
		t.Fatalf("legacy rows = %d, want 3", legacyCount)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	var linkCount int
	if err := reopened.db.QueryRow(`select count(*) from game_steps where game_id = ?`, initialGame.ID).Scan(&linkCount); err != nil {
		t.Fatal(err)
	}
	if linkCount != 3 {
		t.Fatalf("idempotent migration links = %d, want 3", linkCount)
	}
}

func TestSaveMutationDoesNotPersistDerivedSnapshots(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "snapshot-state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	g, err := game.NewEngine(11).NewGame(game.Setup{
		BattlemapID: "old_road",
		Player1:     game.UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1},
		Player2:     game.UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	initial, err := game.Snapshot(g)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.CreateGame(g, initial, nil); err != nil {
		t.Fatal(err)
	}
	g.ActionHistory = append(g.ActionHistory, game.ActionRecord{Index: 0})
	g.StateVersion = 2
	if err := st.SaveMutation(g, 0, initial, 1); err != nil {
		t.Fatal(err)
	}
	loaded, err := st.GetGame(g.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Snapshots) != 2 {
		t.Fatalf("loaded snapshots = %d, want 2", len(loaded.Snapshots))
	}
	loaded.ActionHistory = append(loaded.ActionHistory, game.ActionRecord{Index: 1})
	loaded.StateVersion = 3
	if err := st.SaveMutation(loaded, 1, "", 2); err != nil {
		t.Fatal(err)
	}
	var persisted string
	if err := st.db.QueryRow(`select state_json from games where id = ?`, g.ID).Scan(&persisted); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(persisted, `"snapshots"`) {
		t.Fatalf("persisted game includes derived snapshots: %s", persisted)
	}
}

func TestListGamesMarksCompletedDraw(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "draw.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	g, err := game.NewEngine(12).NewGame(game.Setup{
		BattlemapID: "old_road",
		Player1:     game.UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1},
		Player2:     game.UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	g.Phase = "complete"
	g.WinnerPlayerID = 0
	if err := st.SaveGame(g); err != nil {
		t.Fatal(err)
	}
	summaries, err := st.ListGames()
	if err != nil {
		t.Fatal(err)
	}
	if len(summaries) != 1 || summaries[0].Status != "complete" || summaries[0].WinnerPlayerID != 0 {
		t.Fatalf("draw summary = %#v", summaries)
	}
}

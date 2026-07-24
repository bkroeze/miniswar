package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"miniswar/internal/game"

	_ "modernc.org/sqlite"
)

type Store struct {
	db         *sql.DB
	mutationMu sync.Mutex
}

var memoryStoreID uint64
var ErrStateConflict = errors.New("game state version conflict")

// Open returns a SQLite-backed store for path.
// Ordinary filesystem paths create missing parent directories before opening.
// SQLite DSNs such as :memory: and file:... skip directory creation.
func Open(path string) (*Store, error) {
	if err := ensureSQLiteParentDir(path); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", sqliteDSN(path))
	if err != nil {
		return nil, err
	}
	if _, err := db.Exec(`pragma foreign_keys = on`); err != nil {
		db.Close()
		return nil, err
	}
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	if err := s.SeedBattlemaps(); err != nil {
		db.Close()
		return nil, err
	}
	if err := s.ImportCatalog(projectPath("data/units.json")); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func ensureSQLiteParentDir(path string) error {
	if path == ":memory:" || strings.HasPrefix(path, "file:") {
		return nil
	}
	dir := filepath.Dir(path)
	if dir == "." || dir == "" {
		return nil
	}
	return os.MkdirAll(dir, 0o755)
}

func sqliteDSN(path string) string {
	if path == ":memory:" {
		path = fmt.Sprintf("file:miniswar-memory-%d?mode=memory&cache=shared", atomic.AddUint64(&memoryStoreID, 1))
	} else if !strings.HasPrefix(path, "file:") {
		path = (&url.URL{Scheme: "file", Path: path}).String()
	}
	u, err := url.Parse(path)
	if err != nil {
		return path
	}
	q := u.Query()
	pragmas := q["_pragma"]
	delete(q, "_pragma")
	for _, pragma := range pragmas {
		name := sqlitePragmaName(pragma)
		if name != "foreign_keys" && name != "busy_timeout" {
			q.Add("_pragma", pragma)
		}
	}
	q.Add("_pragma", "foreign_keys(1)")
	q.Add("_pragma", "busy_timeout(5000)")
	u.RawQuery = q.Encode()
	return u.String()
}

func sqlitePragmaName(pragma string) string {
	name := strings.TrimSpace(pragma)
	if separator := strings.IndexAny(name, "(="); separator >= 0 {
		name = name[:separator]
	}
	if qualifier := strings.LastIndex(name, "."); qualifier >= 0 {
		name = name[qualifier+1:]
	}
	return strings.ToLower(strings.TrimSpace(name))
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) migrate() error {
	_, err := s.db.Exec(`
create table if not exists games (
  id text primary key,
  state_json text not null,
  state_version integer not null default 1,
  parent_game_id text,
  fork_step integer not null default 0,
  created_at text not null,
  updated_at text not null
);
create table if not exists snapshots (
  game_id text not null,
  action_index integer not null,
  state_json text not null,
  created_at text not null,
  primary key (game_id, action_index)
);
create table if not exists steps (
  id integer primary key autoincrement,
  state_json text not null,
  created_at text not null
);
create table if not exists game_steps (
  game_id text not null references games(id) on delete cascade,
  step_index integer not null check (step_index >= 0),
  step_id integer not null references steps(id),
  primary key (game_id, step_index)
);
create index if not exists game_steps_step_id on game_steps(step_id);
create table if not exists game_player_access (
  game_id text not null references games(id) on delete cascade,
  selected_game_id text references games(id),
  player_id integer not null check (player_id in (1, 2)),
  control text not null check (control in ('human', 'remote')),
  join_key_hash text,
  redemption_key_hash text,
  access_token_hash text,
  joined_at text,
  created_at text not null,
  updated_at text not null,
  primary key (game_id, player_id)
);
create unique index if not exists game_player_access_join_key_hash on game_player_access(join_key_hash) where join_key_hash is not null;
create unique index if not exists game_player_access_token_hash on game_player_access(access_token_hash) where access_token_hash is not null;
create table if not exists battlemaps (
  id text primary key,
  name text not null,
  width_mm real not null,
  height_mm real not null,
  terrain_json text not null,
  is_builtin integer not null default 0,
  created_at text not null,
  updated_at text not null
);
create table if not exists catalog_units (
  id text primary key,
  unit_name text not null,
  nation text not null,
  race text not null,
  a integer not null,
  m integer not null,
  f integer not null,
  s integer not null,
  d integer not null,
  cd integer not null,
  h integer not null,
  pts integer not null,
  base text not null,
  base_width_mm integer not null,
  base_depth_mm integer not null,
  special_json text not null,
  equipment_json text not null,
  source_hash text not null,
  created_at text not null,
  updated_at text not null
);
create table if not exists catalog_unit_terrains (
  unit_id text not null references catalog_units(id) on delete cascade,
  terrain text not null,
  primary key (unit_id, terrain)
);
create table if not exists army_templates (
  id text primary key,
  name text not null,
  target_points integer not null default 0,
  created_at text not null,
  updated_at text not null
);
create table if not exists army_template_units (
  id text primary key,
  template_id text not null references army_templates(id) on delete cascade,
  catalog_unit_id text not null references catalog_units(id),
  default_moniker text not null,
  mini_count integer not null,
  attached_to_unit_id text,
  sort_order integer not null,
  created_at text not null,
  updated_at text not null
);
create table if not exists armies (
  id text primary key,
  template_id text references army_templates(id),
  name text not null,
  target_points integer not null default 0,
  created_at text not null,
  updated_at text not null
);
create table if not exists army_units (
  id text primary key,
  army_id text not null references armies(id) on delete cascade,
  catalog_unit_id text not null references catalog_units(id),
  moniker text not null,
  mini_count integer not null,
  max_health integer not null,
  current_health integer not null,
  attached_to_unit_id text,
  sort_order integer not null,
  created_at text not null,
  updated_at text not null
);`)
	if err != nil {
		return err
	}
	for _, migration := range []struct {
		table  string
		column string
		sql    string
	}{
		{"catalog_units", "race", `alter table catalog_units add column race text not null default ''`},
		{"games", "state_version", `alter table games add column state_version integer not null default 1`},
		{"games", "parent_game_id", `alter table games add column parent_game_id text`},
		{"games", "fork_step", `alter table games add column fork_step integer not null default 0`},
		{"game_player_access", "redemption_key_hash", `alter table game_player_access add column redemption_key_hash text`},
		{"game_player_access", "selected_game_id", `alter table game_player_access add column selected_game_id text references games(id)`},
		{"army_template_units", "attached_to_unit_id", `alter table army_template_units add column attached_to_unit_id text`},
		{"army_units", "attached_to_unit_id", `alter table army_units add column attached_to_unit_id text`},
	} {
		hasColumn, err := s.tableHasColumn(migration.table, migration.column)
		if err != nil {
			return err
		}
		if !hasColumn {
			if _, err := s.db.Exec(migration.sql); err != nil {
				return err
			}
		}
	}
	if _, err := s.db.Exec(`create index if not exists games_parent_game_id on games(parent_game_id)`); err != nil {
		return err
	}
	if _, err := s.db.Exec(`update catalog_units set race = nation where race = ''`); err != nil {
		return err
	}
	return s.migrateLegacySnapshots()
}

func (s *Store) tableHasColumn(table, column string) (bool, error) {
	rows, err := s.db.Query(`pragma table_info(` + table + `)`)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var cid, notNull, primaryKey int
		var name, columnType string
		var defaultValue any
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			return false, err
		}
		if name == column {
			return true, nil
		}
	}
	return false, rows.Err()
}

type legacyGameRow struct {
	id        string
	state     string
	updatedAt string
	step      int
}

type legacySnapshotRow struct {
	index     int
	state     string
	createdAt string
}

func (s *Store) migrateLegacySnapshots() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	rows, err := tx.Query(`
select id, state_json, updated_at
from games g
where not exists (select 1 from game_steps gs where gs.game_id = g.id)`)
	if err != nil {
		return err
	}
	var games []legacyGameRow
	for rows.Next() {
		var row legacyGameRow
		if err := rows.Scan(&row.id, &row.state, &row.updatedAt); err != nil {
			rows.Close()
			return err
		}
		var history struct {
			ActionHistory []json.RawMessage `json:"actionHistory"`
		}
		if err := json.Unmarshal([]byte(row.state), &history); err != nil {
			rows.Close()
			return fmt.Errorf("migrate game %s history: %w", row.id, err)
		}
		row.step = len(history.ActionHistory)
		games = append(games, row)
	}
	if err := rows.Close(); err != nil {
		return err
	}

	for _, legacyGame := range games {
		snapshotRows, err := tx.Query(`
select action_index, state_json, created_at
from snapshots
where game_id = ?
order by action_index`, legacyGame.id)
		if err != nil {
			return err
		}
		var snapshots []legacySnapshotRow
		for snapshotRows.Next() {
			var snapshot legacySnapshotRow
			if err := snapshotRows.Scan(&snapshot.index, &snapshot.state, &snapshot.createdAt); err != nil {
				snapshotRows.Close()
				return err
			}
			snapshots = append(snapshots, snapshot)
		}
		if err := snapshotRows.Close(); err != nil {
			return err
		}

		hasInitial := false
		for _, snapshot := range snapshots {
			if snapshot.index == -1 {
				if err := insertLinkedStep(tx, legacyGame.id, 0, snapshot.state, snapshot.createdAt, false); err != nil {
					return err
				}
				hasInitial = true
				break
			}
		}
		for _, snapshot := range snapshots {
			switch {
			case snapshot.index < 0:
				continue
			case snapshot.index == 0:
				if hasInitial {
					continue
				}
				if err := insertLinkedStep(tx, legacyGame.id, 0, snapshot.state, snapshot.createdAt, false); err != nil {
					return err
				}
				hasInitial = true
			default:
				if err := insertLinkedStep(tx, legacyGame.id, snapshot.index, snapshot.state, snapshot.createdAt, false); err != nil {
					return err
				}
			}
		}
		if err := insertLinkedStep(tx, legacyGame.id, legacyGame.step, legacyGame.state, legacyGame.updatedAt, true); err != nil {
			return err
		}
	}
	if err := deleteOrphanSteps(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func insertLinkedStep(tx *sql.Tx, gameID string, step int, state, createdAt string, replace bool) error {
	result, err := tx.Exec(`insert into steps(state_json, created_at) values (?, ?)`, state, createdAt)
	if err != nil {
		return err
	}
	stepID, err := result.LastInsertId()
	if err != nil {
		return err
	}
	if replace {
		_, err = tx.Exec(`
insert into game_steps(game_id, step_index, step_id)
values (?, ?, ?)
on conflict(game_id, step_index) do update set step_id = excluded.step_id`, gameID, step, stepID)
	} else {
		_, err = tx.Exec(`
insert into game_steps(game_id, step_index, step_id)
values (?, ?, ?)`, gameID, step, stepID)
	}
	return err
}

func deleteOrphanSteps(tx *sql.Tx) error {
	_, err := tx.Exec(`
delete from steps
where not exists (
  select 1
  from game_steps
  where game_steps.step_id = steps.id
)`)
	return err
}

func (s *Store) SaveGame(g *game.Game) error {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()

	if g.StateVersion <= 0 {
		g.StateVersion = 1
	}
	state, err := game.Snapshot(g)
	if err != nil {
		return err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`
insert into games(id, state_json, state_version, parent_game_id, fork_step, created_at, updated_at)
values (?, ?, ?, ?, ?, ?, ?)
on conflict(id) do update set
  state_json = excluded.state_json,
  state_version = excluded.state_version,
  parent_game_id = excluded.parent_game_id,
  fork_step = excluded.fork_step,
  updated_at = excluded.updated_at`,
		g.ID, state, g.StateVersion, nullableHash(g.ParentGameID), g.ForkStep,
		g.CreatedAt.Format(time.RFC3339Nano), now); err != nil {
		return err
	}
	if err := insertLinkedStep(tx, g.ID, len(g.ActionHistory), state, now, true); err != nil {
		return err
	}
	if err := deleteOrphanSteps(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) GetGame(id string) (*game.Game, error) {
	var state string
	var stateVersion int64
	var parentGameID sql.NullString
	var forkStep int
	err := s.db.QueryRow(`
select state_json, state_version, parent_game_id, fork_step
from games
where id = ?`, id).Scan(&state, &stateVersion, &parentGameID, &forkStep)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, sql.ErrNoRows
	}
	if err != nil {
		return nil, err
	}
	var g game.Game
	if err := json.Unmarshal([]byte(state), &g); err != nil {
		return nil, err
	}
	g.ID = id
	g.ParentGameID = parentGameID.String
	g.ForkStep = forkStep
	g.StateVersion = stateVersion
	game.NormalizeGame(&g)
	snapshots, err := s.Snapshots(id)
	if err != nil {
		return nil, err
	}
	g.Snapshots = snapshots
	return &g, nil
}

func (s *Store) ListGames() ([]game.GameSummary, error) {
	rows, err := s.db.Query(`
select g.id, g.state_json, g.state_version, g.parent_game_id, g.fork_step,
       g.created_at, g.updated_at, count(gs.step_index)
from games g
left join game_steps gs on gs.game_id = g.id
group by g.id, g.state_json, g.state_version, g.parent_game_id, g.fork_step, g.created_at, g.updated_at
order by g.updated_at desc`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]game.GameSummary, 0)
	for rows.Next() {
		var id, state, created, updated string
		var parentGameID sql.NullString
		var stateVersion int64
		var forkStep, snapshots int
		if err := rows.Scan(&id, &state, &stateVersion, &parentGameID, &forkStep, &created, &updated, &snapshots); err != nil {
			return nil, err
		}
		var g game.Game
		if err := json.Unmarshal([]byte(state), &g); err != nil {
			return nil, err
		}
		g.ID = id
		g.ParentGameID = parentGameID.String
		g.ForkStep = forkStep
		g.StateVersion = stateVersion
		game.NormalizeGame(&g)
		player1Race, player1Points := summarizePlayer(g, 1)
		player2Race, player2Points := summarizePlayer(g, 2)
		status := "active"
		if g.Phase == "complete" {
			status = "complete"
		}
		out = append(out, game.GameSummary{
			ID:             id,
			StateVersion:   stateVersion,
			ParentGameID:   parentGameID.String,
			ForkStep:       forkStep,
			CreatedAt:      created,
			UpdatedAt:      updated,
			Status:         status,
			WinnerPlayerID: g.WinnerPlayerID,
			Round:          g.Round,
			Phase:          g.Phase,
			ActivePlayer:   g.ActivePlayer,
			BattlemapID:    g.Battlemap.ID,
			Battlemap:      g.Battlemap.Name,
			ActionCount:    len(g.ActionHistory),
			SnapshotCount:  snapshots,
			Player1Race:    player1Race,
			Player1Points:  player1Points,
			Player2Race:    player2Race,
			Player2Points:  player2Points,
		})
	}
	return out, rows.Err()
}

func summarizePlayer(g game.Game, playerID int) (string, int) {
	races := make([]string, 0, 1)
	points := 0
	for _, unit := range g.Units {
		if unit.PlayerID != playerID {
			continue
		}
		races = appendUniqueRace(races, unit.Race)
		for _, mini := range unit.Minis {
			races = appendUniqueRace(races, mini.Race)
			points += mini.Stats.Pts
		}
	}
	return strings.Join(races, ", "), points
}

func appendUniqueRace(races []string, race string) []string {
	race = strings.TrimSpace(race)
	if race == "" {
		return races
	}
	for _, existing := range races {
		if strings.EqualFold(existing, race) {
			return races
		}
	}
	return append(races, race)
}

func (s *Store) SaveMutation(g *game.Game, actionIndex int, before string, expectedStateVersion int64) error {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()

	// before is retained in the API for callers that still capture a pre-action
	// state, but normalized history links only the post-action state.
	_ = before
	state, err := game.Snapshot(g)
	if err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	timestamp := time.Now().UTC().Format(time.RFC3339Nano)
	result, err := tx.Exec(`
update games
set state_json = ?, state_version = ?, parent_game_id = ?, fork_step = ?, updated_at = ?
where id = ? and state_version = ?`,
		state, g.StateVersion, nullableHash(g.ParentGameID), g.ForkStep, timestamp, g.ID, expectedStateVersion)
	if err != nil {
		return err
	}
	updated, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if updated != 1 {
		return ErrStateConflict
	}
	if err := insertLinkedStep(tx, g.ID, actionIndex+1, state, timestamp, false); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) SaveRewind(g *game.Game, actionIndex int, expectedStateVersion int64) error {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()

	step := normalizedStep(actionIndex)
	if step < 0 {
		return fmt.Errorf("invalid rewind step %d", actionIndex)
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var currentState string
	err = tx.QueryRow(`
select state_json
from games
where id = ? and state_version = ?`, g.ID, expectedStateVersion).Scan(&currentState)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrStateConflict
	}
	if err != nil {
		return err
	}
	var current game.Game
	if err := json.Unmarshal([]byte(currentState), &current); err != nil {
		return err
	}
	g.SelectedGameID = current.SelectedGameID
	state, err := game.Snapshot(g)
	if err != nil {
		return err
	}
	result, err := tx.Exec(`
update games
set state_json = ?, state_version = ?, parent_game_id = ?, fork_step = ?, updated_at = ?
where id = ? and state_version = ?`,
		state, g.StateVersion, nullableHash(g.ParentGameID), g.ForkStep,
		time.Now().UTC().Format(time.RFC3339Nano), g.ID, expectedStateVersion)
	if err != nil {
		return err
	}
	updated, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if updated != 1 {
		return ErrStateConflict
	}
	if _, err := tx.Exec(`delete from game_steps where game_id = ? and step_index > ?`, g.ID, step); err != nil {
		return err
	}
	if err := deleteOrphanSteps(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ForkGame(sourceID string, step int, fork *game.Game, expectedStateVersion int64) error {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()

	if fork == nil {
		return errors.New("fork game is required")
	}
	step = normalizedStep(step)
	if step < 0 {
		return fmt.Errorf("invalid fork step %d", step)
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var sourceState string
	var sourceStateVersion int64
	if err := tx.QueryRow(`select state_json, state_version from games where id = ?`, sourceID).Scan(&sourceState, &sourceStateVersion); err != nil {
		return err
	}
	if sourceStateVersion != expectedStateVersion {
		return ErrStateConflict
	}
	var linkedStepID int64
	if err := tx.QueryRow(`
select step_id
from game_steps
where game_id = ? and step_index = ?`, sourceID, step).Scan(&linkedStepID); err != nil {
		return err
	}

	now := time.Now().UTC()
	fork.CreatedAt = now
	fork.ParentGameID = sourceID
	fork.SelectedGameID = ""
	fork.ForkStep = step
	fork.StateVersion = sourceStateVersion + 1
	state, err := game.Snapshot(fork)
	if err != nil {
		return err
	}
	timestamp := now.Format(time.RFC3339Nano)
	if _, err := tx.Exec(`
insert into games(id, state_json, state_version, parent_game_id, fork_step, created_at, updated_at)
values (?, ?, ?, ?, ?, ?, ?)`,
		fork.ID, state, fork.StateVersion, sourceID, step,
		fork.CreatedAt.Format(time.RFC3339Nano), timestamp); err != nil {
		return err
	}
	var selectedSource game.Game
	if err := json.Unmarshal([]byte(sourceState), &selectedSource); err != nil {
		return err
	}
	selectedSource.SelectedGameID = fork.ID
	selectedSourceState, err := game.Snapshot(&selectedSource)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`
update games
set state_json = ?, updated_at = ?
where id = ? and state_version = ?`,
		selectedSourceState, timestamp, sourceID, sourceStateVersion); err != nil {
		return err
	}
	result, err := tx.Exec(`
insert into game_steps(game_id, step_index, step_id)
select ?, step_index, step_id
from game_steps
where game_id = ? and step_index <= ?`, fork.ID, sourceID, step)
	if err != nil {
		return err
	}
	linked, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if linked == 0 {
		return sql.ErrNoRows
	}
	if _, err := tx.Exec(`
with recursive lineage(game_id, parent_game_id) as (
  select id, parent_game_id from games where id = ?
  union all
  select g.id, g.parent_game_id
  from games g
  join lineage l on g.id = l.parent_game_id
)
update game_player_access
set selected_game_id = ?, updated_at = ?
where game_id in (select game_id from lineage)`, sourceID, fork.ID, timestamp); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) AcceptFork(source *game.Game, actionIndex int, fork *game.Game, step int, expectedStateVersion int64) error {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()

	if source == nil || fork == nil {
		return errors.New("source and fork games are required")
	}
	step = normalizedStep(step)
	if step < 0 {
		return fmt.Errorf("invalid fork step %d", step)
	}
	sourceState, err := game.Snapshot(source)
	if err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	now := time.Now().UTC()
	timestamp := now.Format(time.RFC3339Nano)
	result, err := tx.Exec(`
update games
set state_json = ?, state_version = ?, updated_at = ?
where id = ? and state_version = ?`,
		sourceState, source.StateVersion, timestamp, source.ID, expectedStateVersion)
	if err != nil {
		return err
	}
	updated, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if updated != 1 {
		return ErrStateConflict
	}
	if err := insertLinkedStep(tx, source.ID, actionIndex+1, sourceState, timestamp, false); err != nil {
		return err
	}
	var linkedStepID int64
	if err := tx.QueryRow(`
select step_id
from game_steps
where game_id = ? and step_index = ?`, source.ID, step).Scan(&linkedStepID); err != nil {
		return err
	}

	fork.CreatedAt = now
	fork.ParentGameID = source.ID
	fork.SelectedGameID = ""
	fork.ForkStep = step
	fork.StateVersion = source.StateVersion
	forkState, err := game.Snapshot(fork)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`
insert into games(id, state_json, state_version, parent_game_id, fork_step, created_at, updated_at)
values (?, ?, ?, ?, ?, ?, ?)`,
		fork.ID, forkState, fork.StateVersion, source.ID, step, timestamp, timestamp); err != nil {
		return err
	}
	linked, err := tx.Exec(`
insert into game_steps(game_id, step_index, step_id)
select ?, step_index, step_id
from game_steps
where game_id = ? and step_index <= ?`, fork.ID, source.ID, step)
	if err != nil {
		return err
	}
	count, err := linked.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return sql.ErrNoRows
	}
	if _, err := tx.Exec(`
with recursive lineage(game_id, parent_game_id) as (
  select id, parent_game_id from games where id = ?
  union all
  select g.id, g.parent_game_id
  from games g
  join lineage l on g.id = l.parent_game_id
)
update game_player_access
set selected_game_id = ?, updated_at = ?
where game_id in (select game_id from lineage)`, source.ID, fork.ID, timestamp); err != nil {
		return err
	}
	return tx.Commit()
}

func projectPath(path string) string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return path
	}
	return filepath.Join(filepath.Dir(file), "..", "..", path)
}

func (s *Store) SaveSnapshot(gameID string, actionIndex int, state string) error {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()

	step := normalizedStep(actionIndex)
	if step < 0 {
		return fmt.Errorf("invalid snapshot step %d", actionIndex)
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := insertLinkedStep(tx, gameID, step, state, time.Now().UTC().Format(time.RFC3339Nano), true); err != nil {
		return err
	}
	if err := deleteOrphanSteps(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) DeleteSnapshotsAfter(gameID string, actionIndex int) error {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()

	step := normalizedStep(actionIndex)
	if step < 0 {
		return fmt.Errorf("invalid snapshot step %d", actionIndex)
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`delete from game_steps where game_id = ? and step_index > ?`, gameID, step); err != nil {
		return err
	}
	if err := deleteOrphanSteps(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) Snapshot(gameID string, actionIndex int) (string, error) {
	var state string
	err := s.db.QueryRow(`
select s.state_json
from game_steps gs
join steps s on s.id = gs.step_id
where gs.game_id = ? and gs.step_index = ?`, gameID, normalizedStep(actionIndex)).Scan(&state)
	return state, err
}

func (s *Store) Snapshots(gameID string) ([]game.SnapshotRecord, error) {
	rows, err := s.db.Query(`
select gs.step_index, s.state_json, s.created_at
from game_steps gs
join steps s on s.id = gs.step_id
where gs.game_id = ?
order by gs.step_index`, gameID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []game.SnapshotRecord
	for rows.Next() {
		var rec game.SnapshotRecord
		var created string
		if err := rows.Scan(&rec.Index, &rec.GameJSON, &created); err != nil {
			return nil, err
		}
		rec.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		out = append(out, rec)
	}
	return out, rows.Err()
}

func normalizedStep(step int) int {
	if step == -1 {
		return 0
	}
	return step
}

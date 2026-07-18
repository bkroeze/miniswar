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
create table if not exists game_player_access (
  game_id text not null references games(id) on delete cascade,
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
		{"game_player_access", "redemption_key_hash", `alter table game_player_access add column redemption_key_hash text`},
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
	if _, err := s.db.Exec(`update catalog_units set race = nation where race = ''`); err != nil {
		return err
	}
	return nil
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

func (s *Store) SaveGame(g *game.Game) error {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()

	if g.StateVersion <= 0 {
		g.StateVersion = 1
	}
	b, err := json.Marshal(g)
	if err != nil {
		return err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err = s.db.Exec(`
insert into games(id, state_json, state_version, created_at, updated_at)
values (?, ?, ?, ?, ?)
on conflict(id) do update set state_json = excluded.state_json, state_version = excluded.state_version, updated_at = excluded.updated_at`,
		g.ID, string(b), g.StateVersion, g.CreatedAt.Format(time.RFC3339Nano), now)
	return err
}

func (s *Store) GetGame(id string) (*game.Game, error) {
	var state string
	var stateVersion int64
	err := s.db.QueryRow(`select state_json, state_version from games where id = ?`, id).Scan(&state, &stateVersion)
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
select g.id, g.state_json, g.state_version, g.created_at, g.updated_at, count(s.action_index)
from games g
left join snapshots s on s.game_id = g.id
group by g.id, g.state_json, g.state_version, g.created_at, g.updated_at
order by g.updated_at desc`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]game.GameSummary, 0)
	for rows.Next() {
		var id, state, created, updated string
		var stateVersion int64
		var snapshots int
		if err := rows.Scan(&id, &state, &stateVersion, &created, &updated, &snapshots); err != nil {
			return nil, err
		}
		var g game.Game
		if err := json.Unmarshal([]byte(state), &g); err != nil {
			return nil, err
		}
		g.StateVersion = stateVersion
		game.NormalizeGame(&g)
		out = append(out, game.GameSummary{
			ID:            id,
			StateVersion:  stateVersion,
			CreatedAt:     created,
			UpdatedAt:     updated,
			Round:         g.Round,
			Phase:         g.Phase,
			ActivePlayer:  g.ActivePlayer,
			BattlemapID:   g.Battlemap.ID,
			Battlemap:     g.Battlemap.Name,
			ActionCount:   len(g.ActionHistory),
			SnapshotCount: snapshots,
		})
	}
	return out, rows.Err()
}

func (s *Store) SaveMutation(g *game.Game, actionIndex int, before string, expectedStateVersion int64) error {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()

	b, err := json.Marshal(g)
	if err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`
insert or replace into snapshots(game_id, action_index, state_json, created_at)
values (?, ?, ?, ?)`, g.ID, actionIndex, before, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
		return err
	}
	result, err := tx.Exec(`
update games set state_json = ?, state_version = ?, updated_at = ?
where id = ? and state_version = ?`,
		string(b), g.StateVersion, time.Now().UTC().Format(time.RFC3339Nano), g.ID, expectedStateVersion)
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
	return tx.Commit()
}

func (s *Store) SaveRewind(g *game.Game, actionIndex int, expectedStateVersion int64) error {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()

	b, err := json.Marshal(g)
	if err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.Exec(`
update games set state_json = ?, state_version = ?, updated_at = ?
where id = ? and state_version = ?`,
		string(b), g.StateVersion, time.Now().UTC().Format(time.RFC3339Nano), g.ID, expectedStateVersion)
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
	if _, err := tx.Exec(`delete from snapshots where game_id = ? and action_index > ?`, g.ID, actionIndex); err != nil {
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

	_, err := s.db.Exec(`
insert or replace into snapshots(game_id, action_index, state_json, created_at)
values (?, ?, ?, ?)`, gameID, actionIndex, state, time.Now().UTC().Format(time.RFC3339Nano))
	return err
}

func (s *Store) DeleteSnapshotsAfter(gameID string, actionIndex int) error {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()

	_, err := s.db.Exec(`delete from snapshots where game_id = ? and action_index > ?`, gameID, actionIndex)
	return err
}

func (s *Store) Snapshot(gameID string, actionIndex int) (string, error) {
	var state string
	err := s.db.QueryRow(`select state_json from snapshots where game_id = ? and action_index = ?`, gameID, actionIndex).Scan(&state)
	return state, err
}

func (s *Store) Snapshots(gameID string) ([]game.SnapshotRecord, error) {
	rows, err := s.db.Query(`select action_index, state_json, created_at from snapshots where game_id = ? order by action_index`, gameID)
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

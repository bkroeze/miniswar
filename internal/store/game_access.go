package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"miniswar/internal/game"
)

type GamePlayerAccess struct {
	GameID          string
	PlayerID        int
	Control         string
	JoinKeyHash     string
	AccessTokenHash string
	JoinedAt        string
}

func (s *Store) CreateGame(g *game.Game, initialSnapshot string, access []GamePlayerAccess) error {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()

	if g.StateVersion <= 0 {
		g.StateVersion = 1
	}
	state, err := json.Marshal(g)
	if err != nil {
		return err
	}
	for _, player := range access {
		if err := validateInitialGamePlayerAccess(player); err != nil {
			return err
		}
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	timestamp := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := tx.Exec(`
insert into games(id, state_json, state_version, parent_game_id, fork_step, created_at, updated_at)
values (?, ?, ?, ?, ?, ?, ?)`,
		g.ID, string(state), g.StateVersion, nullableHash(g.ParentGameID), g.ForkStep,
		g.CreatedAt.Format(time.RFC3339Nano), timestamp); err != nil {
		return err
	}
	if err := insertLinkedStep(tx, g.ID, 0, initialSnapshot, timestamp, false); err != nil {
		return err
	}
	for _, player := range access {
		if _, err := tx.Exec(`
insert into game_player_access(game_id, player_id, control, join_key_hash, access_token_hash, joined_at, created_at, updated_at)
values (?, ?, ?, ?, ?, ?, ?, ?)`, g.ID, player.PlayerID, player.Control, nullableHash(player.JoinKeyHash), nullableHash(player.AccessTokenHash), nullableTime(player.JoinedAt), timestamp, timestamp); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) ConsumeGameJoin(joinKeyHash, redemptionKeyHash, accessTokenHash string) (GamePlayerAccess, error) {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()

	var access GamePlayerAccess
	joinedAt := time.Now().UTC().Format(time.RFC3339Nano)
	err := s.db.QueryRow(`
update game_player_access
set redemption_key_hash = coalesce(redemption_key_hash, ?), access_token_hash = coalesce(access_token_hash, ?), joined_at = coalesce(joined_at, ?), updated_at = ?
where join_key_hash = ?
  and (redemption_key_hash is null or redemption_key_hash = ?)
  and (access_token_hash is null or access_token_hash = ?)
returning game_id, player_id, control, joined_at`, redemptionKeyHash, accessTokenHash, joinedAt, joinedAt, joinKeyHash, redemptionKeyHash, accessTokenHash).Scan(
		&access.GameID, &access.PlayerID, &access.Control, &access.JoinedAt,
	)
	if err != nil {
		return GamePlayerAccess{}, err
	}
	access.AccessTokenHash = accessTokenHash
	return access, nil
}

func (s *Store) GamePlayerAccessByTokenHash(accessTokenHash string) (GamePlayerAccess, error) {
	var access GamePlayerAccess
	var tokenHash, joinedAt sql.NullString
	err := s.db.QueryRow(`
with recursive credential(game_id, player_id, control, access_token_hash, joined_at) as (
  select game_id, player_id, control, access_token_hash, joined_at
  from game_player_access
  where access_token_hash = ?
),
descendants(game_id) as (
  select game_id from credential
  union
  select g.id
  from games g
  join descendants d on g.parent_game_id = d.game_id
)
select d.game_id, c.player_id, c.control, c.access_token_hash, c.joined_at
from descendants d
join games g on g.id = d.game_id
cross join credential c
order by strftime('%s', g.updated_at) desc,
         case when instr(g.updated_at, '.') > 0
              then cast('0.' || substr(g.updated_at, instr(g.updated_at, '.') + 1) as real)
              else 0 end desc,
         g.rowid desc
limit 1`, accessTokenHash).Scan(
		&access.GameID, &access.PlayerID, &access.Control, &tokenHash, &joinedAt,
	)
	if err != nil {
		return GamePlayerAccess{}, err
	}
	access.AccessTokenHash = tokenHash.String
	access.JoinedAt = joinedAt.String
	return access, nil
}

func (s *Store) GameAccessRequired(gameID string) (bool, error) {
	var required bool
	err := s.db.QueryRow(`
with recursive lineage(game_id, parent_game_id) as (
  select id, parent_game_id from games where id = ?
  union
  select g.id, g.parent_game_id
  from games g
  join lineage l on g.id = l.parent_game_id
)
select exists(
  select 1
  from lineage l
  join game_player_access a on a.game_id = l.game_id
)`, gameID).Scan(&required)
	return required, err
}

func (s *Store) GamePlayerAccessTokenHash(gameID string, playerID int) (bool, string, error) {
	required, err := s.GameAccessRequired(gameID)
	if err != nil || !required {
		return required, "", err
	}
	var tokenHash sql.NullString
	err = s.db.QueryRow(`
with recursive lineage(game_id, parent_game_id, depth) as (
  select id, parent_game_id, 0 from games where id = ?
  union all
  select g.id, g.parent_game_id, l.depth + 1
  from games g
  join lineage l on g.id = l.parent_game_id
)
select a.access_token_hash
from lineage l
join game_player_access a on a.game_id = l.game_id
where a.player_id = ?
order by l.depth
limit 1`, gameID, playerID).Scan(&tokenHash)
	if err != nil && err != sql.ErrNoRows {
		return false, "", err
	}
	return true, tokenHash.String, nil
}

func validateInitialGamePlayerAccess(access GamePlayerAccess) error {
	if access.PlayerID != 1 && access.PlayerID != 2 {
		return fmt.Errorf("player access playerId must be 1 or 2")
	}
	switch access.Control {
	case game.PlayerControlHuman:
		if access.AccessTokenHash == "" || access.JoinKeyHash != "" || access.JoinedAt == "" {
			return fmt.Errorf("human player %d requires an access token and joined timestamp", access.PlayerID)
		}
	case game.PlayerControlRemote:
		if access.JoinKeyHash == "" || access.AccessTokenHash != "" || access.JoinedAt != "" {
			return fmt.Errorf("remote player %d requires an unused join key", access.PlayerID)
		}
	default:
		return fmt.Errorf("unsupported player control %q", access.Control)
	}
	return nil
}

func nullableHash(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func nullableTime(value string) any {
	if value == "" {
		return nil
	}
	return value
}

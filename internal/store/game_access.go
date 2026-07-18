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
insert into games(id, state_json, state_version, created_at, updated_at)
values (?, ?, ?, ?, ?)`, g.ID, string(state), g.StateVersion, g.CreatedAt.Format(time.RFC3339Nano), timestamp); err != nil {
		return err
	}
	if _, err := tx.Exec(`
insert into snapshots(game_id, action_index, state_json, created_at)
values (?, ?, ?, ?)`, g.ID, -1, initialSnapshot, timestamp); err != nil {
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
	err := s.db.QueryRow(`
select game_id, player_id, control, access_token_hash, joined_at
from game_player_access
where access_token_hash = ?`, accessTokenHash).Scan(
		&access.GameID, &access.PlayerID, &access.Control, &access.AccessTokenHash, &access.JoinedAt,
	)
	if err != nil {
		return GamePlayerAccess{}, err
	}
	return access, nil
}

func (s *Store) GameAccessRequired(gameID string) (bool, error) {
	var required bool
	err := s.db.QueryRow(`select exists(select 1 from game_player_access where game_id = ?)`, gameID).Scan(&required)
	return required, err
}

func (s *Store) GamePlayerAccessTokenHash(gameID string, playerID int) (bool, string, error) {
	var count int
	var tokenHash sql.NullString
	err := s.db.QueryRow(`
select count(*), max(case when player_id = ? then access_token_hash end)
from game_player_access
where game_id = ?`, playerID, gameID).Scan(&count, &tokenHash)
	if err != nil {
		return false, "", err
	}
	if count == 0 {
		return false, "", nil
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

package server

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"miniswar/internal/game"
	"miniswar/internal/store"
)

const credentialByteCount = 32

var redemptionKeyPattern = regexp.MustCompile(`^redeem_[a-f0-9]{64}$`)

type joinGameRequest struct {
	JoinKey       string `json:"joinKey"`
	RedemptionKey string `json:"redemptionKey"`
}

func normalizePlayerControls(setup *game.Setup) error {
	player1, err := normalizePlayerControl(setup.Player1Control)
	if err != nil {
		return fmt.Errorf("player1Control: %w", err)
	}
	player2, err := normalizePlayerControl(setup.Player2Control)
	if err != nil {
		return fmt.Errorf("player2Control: %w", err)
	}
	setup.Player1Control = player1
	setup.Player2Control = player2
	return nil
}

func normalizePlayerControl(control string) (string, error) {
	switch normalized := strings.ToLower(strings.TrimSpace(control)); normalized {
	case "", game.PlayerControlHuman:
		return game.PlayerControlHuman, nil
	case game.PlayerControlRemote:
		return game.PlayerControlRemote, nil
	default:
		return "", fmt.Errorf("must be %q or %q", game.PlayerControlHuman, game.PlayerControlRemote)
	}
}

func newGamePlayerAccess(gameID string, setup game.Setup) ([]store.GamePlayerAccess, []game.PlayerAccessCredential, error) {
	if setup.Player1Control == game.PlayerControlHuman && setup.Player2Control == game.PlayerControlHuman {
		return nil, nil, nil
	}
	controls := []string{setup.Player1Control, setup.Player2Control}
	persisted := make([]store.GamePlayerAccess, 0, len(controls))
	credentials := make([]game.PlayerAccessCredential, 0, len(controls))
	joinedAt := time.Now().UTC().Format(time.RFC3339Nano)
	for index, control := range controls {
		playerID := index + 1
		credential := game.PlayerAccessCredential{PlayerID: playerID, Control: control}
		access := store.GamePlayerAccess{GameID: gameID, PlayerID: playerID, Control: control}
		var err error
		if control == game.PlayerControlRemote {
			credential.JoinKey, err = randomCredential("join_")
			access.JoinKeyHash = hashCredential(credential.JoinKey)
		} else {
			credential.AccessToken, err = randomCredential("mws_")
			access.AccessTokenHash = hashCredential(credential.AccessToken)
			access.JoinedAt = joinedAt
		}
		if err != nil {
			return nil, nil, err
		}
		persisted = append(persisted, access)
		credentials = append(credentials, credential)
	}
	return persisted, credentials, nil
}

func randomCredential(prefix string) (string, error) {
	secret := make([]byte, credentialByteCount)
	if _, err := rand.Read(secret); err != nil {
		return "", fmt.Errorf("generate player credential: %w", err)
	}
	return prefix + base64.RawURLEncoding.EncodeToString(secret), nil
}

func hashCredential(credential string) string {
	hash := sha256.Sum256([]byte(credential))
	return hex.EncodeToString(hash[:])
}

func accessTokenForJoin(joinKey, redemptionKey string) string {
	hash := sha256.Sum256([]byte("miniswar-player-access:" + joinKey + ":" + redemptionKey))
	return "mws_" + base64.RawURLEncoding.EncodeToString(hash[:])
}

func (s *Server) joinGame(w http.ResponseWriter, r *http.Request) {
	var req joinGameRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	req.JoinKey = strings.TrimSpace(req.JoinKey)
	req.RedemptionKey = strings.TrimSpace(req.RedemptionKey)
	if req.JoinKey == "" {
		writeErrorMessage(w, http.StatusBadRequest, "joinKey is required")
		return
	}
	if !redemptionKeyPattern.MatchString(req.RedemptionKey) {
		writeErrorMessage(w, http.StatusBadRequest, "redemptionKey must use the redeem_ prefix followed by 64 lowercase hexadecimal characters")
		return
	}
	accessToken := accessTokenForJoin(req.JoinKey, req.RedemptionKey)
	access, err := s.store.ConsumeGameJoin(hashCredential(req.JoinKey), hashCredential(req.RedemptionKey), hashCredential(accessToken))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErrorMessage(w, http.StatusUnauthorized, "join key is invalid")
			return
		}
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	joinedGame, err := s.store.GetGame(access.GameID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	response := gameResponse(joinedGame, nil, nil, []string{fmt.Sprintf("Joined game as player %d.", access.PlayerID)})
	response.PlayerID = access.PlayerID
	response.AccessToken = accessToken
	response.AccessRequired = true
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) gameSession(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	credential, ok := bearerCredential(r)
	if !ok {
		w.Header().Set("WWW-Authenticate", "Bearer")
		writeErrorMessage(w, http.StatusUnauthorized, "valid bearer access token required")
		return
	}
	access, err := s.store.GamePlayerAccessByTokenHash(hashCredential(credential))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			w.Header().Set("WWW-Authenticate", "Bearer")
			writeErrorMessage(w, http.StatusUnauthorized, "valid bearer access token required")
			return
		}
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	joinedGame, err := s.store.GetGame(access.GameID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	response := gameResponse(joinedGame, nil, nil, []string{fmt.Sprintf("Resumed game as player %d.", access.PlayerID)})
	response.PlayerID = access.PlayerID
	response.AccessRequired = true
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) authorizePlayerMutation(w http.ResponseWriter, r *http.Request, gameID string, playerID int) bool {
	required, expectedHash, err := s.store.GamePlayerAccessTokenHash(gameID, playerID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return false
	}
	if !required {
		return true
	}
	credential, ok := bearerCredential(r)
	if !ok || expectedHash == "" || subtle.ConstantTimeCompare([]byte(expectedHash), []byte(hashCredential(credential))) != 1 {
		w.Header().Set("WWW-Authenticate", "Bearer")
		writeErrorMessage(w, http.StatusUnauthorized, fmt.Sprintf("valid bearer access token required for player %d", playerID))
		return false
	}
	return true
}

func (s *Server) authorizeGameMutation(w http.ResponseWriter, r *http.Request, gameID string) (bool, bool) {
	required, err := s.store.GameAccessRequired(gameID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return false, false
	}
	if !required {
		return false, true
	}
	credential, ok := bearerCredential(r)
	if !ok {
		w.Header().Set("WWW-Authenticate", "Bearer")
		writeErrorMessage(w, http.StatusUnauthorized, "valid bearer access token required for game")
		return true, false
	}
	credentialHash := hashCredential(credential)
	authorized := false
	for playerID := 1; playerID <= 2; playerID++ {
		_, expectedHash, err := s.store.GamePlayerAccessTokenHash(gameID, playerID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return true, false
		}
		if expectedHash != "" && subtle.ConstantTimeCompare([]byte(expectedHash), []byte(credentialHash)) == 1 {
			authorized = true
		}
	}
	if !authorized {
		w.Header().Set("WWW-Authenticate", "Bearer")
		writeErrorMessage(w, http.StatusUnauthorized, "valid bearer access token required for game")
		return true, false
	}
	return true, true
}

func (s *Server) authorizeAdmin(w http.ResponseWriter, r *http.Request) bool {
	credential, ok := bearerCredential(r)
	if !ok || subtle.ConstantTimeCompare([]byte(s.adminTokenHash), []byte(hashCredential(credential))) != 1 {
		w.Header().Set("WWW-Authenticate", "Bearer")
		writeErrorMessage(w, http.StatusUnauthorized, "valid administrator bearer token required")
		return false
	}
	return true
}

func bearerCredential(r *http.Request) (string, bool) {
	values := r.Header.Values("Authorization")
	if len(values) != 1 {
		return "", false
	}
	scheme, credential, ok := strings.Cut(strings.TrimSpace(values[0]), " ")
	credential = strings.TrimSpace(credential)
	if !ok || !strings.EqualFold(scheme, "Bearer") || credential == "" || strings.ContainsAny(credential, " \t\r\n") {
		return "", false
	}
	return credential, true
}

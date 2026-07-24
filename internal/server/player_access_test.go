package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"miniswar/internal/game"
	"miniswar/internal/store"
)

func TestRemoteGameJoinAndPlayerMutationAuthorization(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	srv := New(st, game.NewEngine(1)).Routes()
	createBody := `{"player1Control":"human","player2Control":"remote","player1":{"baseWidthMm":25,"baseDepthMm":25,"count":5},"player2":{"baseWidthMm":25,"baseDepthMm":25,"count":5}}`
	createdResponse := rawRequest(srv, http.MethodPost, "/api/games", createBody)
	created := decodePlayerAccessResponse(t, createdResponse, http.StatusCreated)
	if createdResponse.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("credential response Cache-Control = %q", createdResponse.Header().Get("Cache-Control"))
	}
	if len(created.PlayerAccess) != 2 {
		t.Fatalf("playerAccess = %#v, want credentials for both protected seats", created.PlayerAccess)
	}
	if !created.AccessRequired {
		t.Fatal("protected create response did not mark accessRequired")
	}
	creator := playerCredential(t, created.PlayerAccess, 1)
	remote := playerCredential(t, created.PlayerAccess, 2)
	if creator.Control != game.PlayerControlHuman || !strings.HasPrefix(creator.AccessToken, "mws_") || creator.JoinKey != "" {
		t.Fatalf("creator credential = %#v", creator)
	}
	if remote.Control != game.PlayerControlRemote || !strings.HasPrefix(remote.JoinKey, "join_") || remote.AccessToken != "" {
		t.Fatalf("remote credential = %#v", remote)
	}

	assertJSONError(t, rawRequest(srv, http.MethodPost, "/api/games/join", `{"joinKey":"`+remote.JoinKey+`","redemptionKey":"x"}`), http.StatusBadRequest, "redemptionKey must use the redeem_ prefix followed by 64 lowercase hexadecimal characters")
	redemptionKey := "redeem_" + strings.Repeat("a", 64)
	joinBody := `{"joinKey":"` + remote.JoinKey + `","redemptionKey":"` + redemptionKey + `"}`
	joinResponse := rawRequest(srv, http.MethodPost, "/api/games/join", joinBody)
	joined := decodePlayerAccessResponse(t, joinResponse, http.StatusOK)
	if joinResponse.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("join response Cache-Control = %q", joinResponse.Header().Get("Cache-Control"))
	}
	if joined.PlayerID != 2 || !strings.HasPrefix(joined.AccessToken, "mws_") || joined.Game == nil || joined.Game.ID != created.Game.ID {
		t.Fatalf("join response = %#v", joined)
	}
	if !joined.AccessRequired {
		t.Fatal("join response did not mark accessRequired")
	}
	missingSessionResponse := rawRequest(srv, http.MethodGet, "/api/games/session", "")
	assertJSONError(t, missingSessionResponse, http.StatusUnauthorized, "valid bearer access token required")
	if missingSessionResponse.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("unauthorized session response Cache-Control = %q", missingSessionResponse.Header().Get("Cache-Control"))
	}
	assertJSONError(t, bearerRequest(srv, http.MethodGet, "/api/games/session", "", "invalid"), http.StatusUnauthorized, "valid bearer access token required")
	sessionResponse := bearerRequest(srv, http.MethodGet, "/api/games/session", "", joined.AccessToken)
	session := decodePlayerAccessResponse(t, sessionResponse, http.StatusOK)
	if sessionResponse.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("session response Cache-Control = %q", sessionResponse.Header().Get("Cache-Control"))
	}
	if session.PlayerID != 2 || session.AccessToken != "" || !session.AccessRequired || session.Game == nil || session.Game.ID != created.Game.ID {
		t.Fatalf("session response = %#v", session)
	}
	current := decodePlayerAccessResponse(t, rawRequest(srv, http.MethodGet, "/api/games/"+created.Game.ID, ""), http.StatusOK)
	if !current.AccessRequired {
		t.Fatal("protected get-game response did not mark accessRequired")
	}
	historical := decodePlayerAccessResponse(t, rawRequest(srv, http.MethodGet, "/api/games/"+created.Game.ID+"/steps/0", ""), http.StatusOK)
	if !historical.AccessRequired {
		t.Fatalf("protected historical response = %#v", historical)
	}
	retried := decodePlayerAccessResponse(t, rawRequest(srv, http.MethodPost, "/api/games/join", joinBody), http.StatusOK)
	if retried.PlayerID != joined.PlayerID || retried.AccessToken != joined.AccessToken || retried.Game == nil || retried.Game.ID != joined.Game.ID {
		t.Fatalf("idempotent join retry = %#v, want same seat and token as %#v", retried, joined)
	}
	assertJSONError(t, rawRequest(srv, http.MethodPost, "/api/games/join", `{"joinKey":"`+remote.JoinKey+`","redemptionKey":"redeem_`+strings.Repeat("b", 64)+`"}`), http.StatusUnauthorized, "join key is invalid")

	for label, payload := range map[string]string{
		"game state": string(mustJSON(t, joined.Game)),
		"snapshot":   mustSnapshot(t, st, joined.Game.ID),
		"get game":   rawRequest(srv, http.MethodGet, "/api/games/"+joined.Game.ID, "").Body.String(),
	} {
		if strings.Contains(payload, creator.AccessToken) || strings.Contains(payload, remote.JoinKey) || strings.Contains(payload, joined.AccessToken) {
			t.Fatalf("%s leaked a plaintext credential", label)
		}
	}

	tokens := map[int]string{1: creator.AccessToken, 2: joined.AccessToken}
	g := joined.Game
	firstPlacement := true
	for g.Phase == "setup" {
		unit := firstUnplacedUnitForPlayer(g, g.ActivePlayer)
		x, y := placementPoint(unit.PlayerID)
		body := fmt.Sprintf(`{"expectedStateVersion":%d,"playerId":%d,"unitId":%q,"x":%d,"y":%d}`, g.StateVersion, unit.PlayerID, unit.ID, x, y)
		if firstPlacement {
			assertJSONError(t, bearerRequest(srv, http.MethodPost, "/api/games/"+g.ID+"/placements", body, ""), http.StatusUnauthorized, fmt.Sprintf("valid bearer access token required for player %d", unit.PlayerID))
			otherPlayer := 1
			if unit.PlayerID == 1 {
				otherPlayer = 2
			}
			assertJSONError(t, bearerRequest(srv, http.MethodPost, "/api/games/"+g.ID+"/placements", body, tokens[otherPlayer]), http.StatusUnauthorized, fmt.Sprintf("valid bearer access token required for player %d", unit.PlayerID))
			firstPlacement = false
		}
		placed := decodePlayerAccessResponse(t, bearerRequest(srv, http.MethodPost, "/api/games/"+g.ID+"/placements", body, tokens[unit.PlayerID]), http.StatusOK)
		g = placed.Game
	}

	unit := firstUnitForPlayer(g, g.ActivePlayer)
	activateBody := fmt.Sprintf(`{"expectedStateVersion":%d,"playerId":%d,"unitId":%q}`, g.StateVersion, unit.PlayerID, unit.ID)
	assertJSONError(t, bearerRequest(srv, http.MethodPost, "/api/games/"+g.ID+"/activate", activateBody, ""), http.StatusUnauthorized, fmt.Sprintf("valid bearer access token required for player %d", unit.PlayerID))
	activated := decodePlayerAccessResponse(t, bearerRequest(srv, http.MethodPost, "/api/games/"+g.ID+"/activate", activateBody, tokens[unit.PlayerID]), http.StatusOK)

	actionBody := fmt.Sprintf(`{"expectedStateVersion":%d,"playerId":%d,"unitId":%q,"type":"skip"}`, activated.Game.StateVersion, unit.PlayerID, unit.ID)
	assertJSONError(t, bearerRequest(srv, http.MethodPost, "/api/games/"+g.ID+"/actions", actionBody, ""), http.StatusUnauthorized, fmt.Sprintf("valid bearer access token required for player %d", unit.PlayerID))
	decodePlayerAccessResponse(t, bearerRequest(srv, http.MethodPost, "/api/games/"+g.ID+"/actions", actionBody, tokens[unit.PlayerID]), http.StatusOK)
}

func TestAllHumanGameRemainsAuthless(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	srv := New(st, game.NewEngine(1)).Routes()
	createBody := `{"player1":{"baseWidthMm":25,"baseDepthMm":25,"count":5},"player2":{"baseWidthMm":25,"baseDepthMm":25,"count":5}}`
	created := decodePlayerAccessResponse(t, rawRequest(srv, http.MethodPost, "/api/games", createBody), http.StatusCreated)
	if len(created.PlayerAccess) != 0 {
		t.Fatalf("all-human game returned player credentials: %#v", created.PlayerAccess)
	}
	if created.AccessRequired {
		t.Fatal("all-human create response unexpectedly requires access")
	}
	current := decodePlayerAccessResponse(t, rawRequest(srv, http.MethodGet, "/api/games/"+created.Game.ID, ""), http.StatusOK)
	if current.AccessRequired {
		t.Fatal("all-human get-game response unexpectedly requires access")
	}
	unit := firstUnplacedUnitForPlayer(created.Game, created.Game.ActivePlayer)
	x, y := placementPoint(unit.PlayerID)
	body := fmt.Sprintf(`{"expectedStateVersion":%d,"playerId":%d,"unitId":%q,"x":%d,"y":%d}`, created.Game.StateVersion, unit.PlayerID, unit.ID, x, y)
	decodePlayerAccessResponse(t, rawRequest(srv, http.MethodPost, "/api/games/"+created.Game.ID+"/placements", body), http.StatusOK)
}

func TestProtectedForkAcceptsInheritedSeatTokenAndSessionFollowsDescendant(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "fork-access.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	handler := New(st, game.NewEngine(1)).Routes()
	createBody := `{"player1Control":"human","player2Control":"remote","player1":{"baseWidthMm":25,"baseDepthMm":25,"count":5},"player2":{"baseWidthMm":25,"baseDepthMm":25,"count":5}}`
	created := decodePlayerAccessResponse(t, rawRequest(handler, http.MethodPost, "/api/games", createBody), http.StatusCreated)
	creator := playerCredential(t, created.PlayerAccess, 1)
	remote := playerCredential(t, created.PlayerAccess, 2)
	joined := decodePlayerAccessResponse(t, rawRequest(handler, http.MethodPost, "/api/games/join", `{"joinKey":"`+remote.JoinKey+`","redemptionKey":"redeem_`+strings.Repeat("c", 64)+`"}`), http.StatusOK)
	forkBody := fmt.Sprintf(`{"expectedStateVersion":%d,"playerId":1,"step":0}`, created.StateVersion)

	assertJSONError(t, bearerRequest(handler, http.MethodPost, "/api/games/"+created.Game.ID+"/fork", forkBody, ""), http.StatusUnauthorized, "valid bearer access token required for player 1")
	assertJSONError(t, bearerRequest(handler, http.MethodPost, "/api/games/"+created.Game.ID+"/fork", forkBody, "invalid"), http.StatusUnauthorized, "valid bearer access token required for player 1")

	firstRequest := decodePlayerAccessResponse(t, bearerRequest(handler, http.MethodPost, "/api/games/"+created.Game.ID+"/fork", forkBody, creator.AccessToken), http.StatusAccepted)
	for playerID, token := range map[int]string{1: creator.AccessToken, 2: joined.AccessToken} {
		session := decodePlayerAccessResponse(t, bearerRequest(handler, http.MethodGet, "/api/games/session", "", token), http.StatusOK)
		if session.PlayerID != playerID || session.Game.ID != created.Game.ID {
			t.Fatalf("player %d moved before acceptance: %#v", playerID, session)
		}
	}
	firstDecision := fmt.Sprintf(`{"expectedStateVersion":%d,"playerId":2,"type":"resolve_choice","choice":"accept"}`, firstRequest.StateVersion)
	first := decodePlayerAccessResponse(t, bearerRequest(handler, http.MethodPost, "/api/games/"+created.Game.ID+"/actions", firstDecision, joined.AccessToken), http.StatusCreated)
	if !first.AccessRequired || first.Game.ParentGameID != created.Game.ID {
		t.Fatalf("protected fork response = %#v", first)
	}
	secondBody := fmt.Sprintf(`{"expectedStateVersion":%d,"playerId":1,"step":0}`, first.StateVersion)
	secondRequest := decodePlayerAccessResponse(t, bearerRequest(handler, http.MethodPost, "/api/games/"+first.Game.ID+"/fork", secondBody, creator.AccessToken), http.StatusAccepted)
	secondDecision := fmt.Sprintf(`{"expectedStateVersion":%d,"playerId":2,"type":"resolve_choice","choice":"accept"}`, secondRequest.StateVersion)
	second := decodePlayerAccessResponse(t, bearerRequest(handler, http.MethodPost, "/api/games/"+first.Game.ID+"/actions", secondDecision, joined.AccessToken), http.StatusCreated)
	if !second.AccessRequired || second.Game.ParentGameID != first.Game.ID {
		t.Fatalf("descendant fork response = %#v", second)
	}

	session := decodePlayerAccessResponse(t, bearerRequest(handler, http.MethodGet, "/api/games/session", "", creator.AccessToken), http.StatusOK)
	if session.PlayerID != 1 || session.Game == nil || session.Game.ID != second.Game.ID || !session.AccessRequired {
		t.Fatalf("descendant session response = %#v", session)
	}
	remoteSession := decodePlayerAccessResponse(t, bearerRequest(handler, http.MethodGet, "/api/games/session", "", joined.AccessToken), http.StatusOK)
	if remoteSession.PlayerID != 2 || remoteSession.Game == nil || remoteSession.Game.ID != second.Game.ID || !remoteSession.AccessRequired {
		t.Fatalf("remote descendant session response = %#v", remoteSession)
	}
}

func TestCreateGameRejectsInvalidPlayerControlWithoutPersisting(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	srv := New(st, game.NewEngine(1)).Routes()
	body := `{"player1Control":"robot","player1":{"baseWidthMm":25,"baseDepthMm":25,"count":5},"player2":{"baseWidthMm":25,"baseDepthMm":25,"count":5}}`
	assertJSONError(t, rawRequest(srv, http.MethodPost, "/api/games", body), http.StatusBadRequest, `player1Control: must be "human" or "remote"`)
	games, err := st.ListGames()
	if err != nil {
		t.Fatal(err)
	}
	if len(games) != 0 {
		t.Fatalf("invalid player control persisted %d games", len(games))
	}
}

func bearerRequest(handler http.Handler, method, path, body, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	return res
}

func decodePlayerAccessResponse(t *testing.T, response *httptest.ResponseRecorder, status int) game.APIResponse {
	t.Helper()
	if response.Code != status {
		t.Fatalf("status %d, want %d: %s", response.Code, status, response.Body.String())
	}
	var decoded game.APIResponse
	if err := json.Unmarshal(response.Body.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	return decoded
}

func playerCredential(t *testing.T, credentials []game.PlayerAccessCredential, playerID int) game.PlayerAccessCredential {
	t.Helper()
	for _, credential := range credentials {
		if credential.PlayerID == playerID {
			return credential
		}
	}
	t.Fatalf("player %d credential not found in %#v", playerID, credentials)
	return game.PlayerAccessCredential{}
}

func mustJSON(t *testing.T, value any) []byte {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}

func mustSnapshot(t *testing.T, st *store.Store, gameID string) string {
	t.Helper()
	snapshot, err := st.Snapshot(gameID, -1)
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

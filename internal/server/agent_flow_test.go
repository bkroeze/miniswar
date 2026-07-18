package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"miniswar/internal/game"
	"miniswar/internal/store"
)

func TestAgentDecisionFlowCompletesGameWithoutBrowser(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "agent-flow.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	handler := New(st, game.NewEngine(1)).Routes()
	created := rawRequest(handler, http.MethodPost, "/api/games", `{
		"battlemapId":"old_road",
		"player1":{"baseWidthMm":25,"baseDepthMm":25,"count":1,"stats":{"a":1,"d":1,"cd":1,"h":1},"equipment":["Bow"]},
		"player2":{"baseWidthMm":25,"baseDepthMm":25,"count":1,"stats":{"a":1,"d":1,"cd":1,"h":1},"equipment":["Bow"]}
	}`)
	state := decodeAgentResponse(t, created, http.StatusCreated)
	if state.StateVersion != 1 || state.Decision == nil || state.Decision.Kind != game.ActionPlace {
		t.Fatalf("created state version/decision = %d %#v", state.StateVersion, state.Decision)
	}

	missingVersion := state.Decision.Options[0].Request
	missingVersion.ExpectedStateVersion = 0
	missing := submitAgentRequest(t, handler, state.Decision.Endpoint, missingVersion)
	if missing.Code != http.StatusBadRequest {
		t.Fatalf("missing version status = %d: %s", missing.Code, missing.Body.String())
	}
	current := getAgentState(t, handler, state.Game.ID)
	if current.StateVersion != state.StateVersion || len(current.Game.ActionHistory) != 0 {
		t.Fatalf("missing version mutated game: version=%d actions=%d", current.StateVersion, len(current.Game.ActionHistory))
	}

	for range 2 {
		decision := state.Decision
		if decision == nil || decision.Kind != game.ActionPlace || len(decision.Options) != 1 {
			t.Fatalf("placement decision = %#v", decision)
		}
		request := decision.Options[0].Request
		request.X = 100
		if decision.PlayerID == 1 {
			request.Y = 300
			request.FacingDeg = 0
		} else {
			request.Y = 100
			request.FacingDeg = 180
		}
		state = decodeAgentResponse(t, submitAgentRequest(t, handler, decision.Endpoint, request), http.StatusOK)
	}

	if state.Decision == nil || state.Decision.Kind != game.ActionActivate || len(state.Decision.Options) == 0 {
		t.Fatalf("activation decision = %#v", state.Decision)
	}
	state = decodeAgentResponse(t, submitAgentRequest(t, handler, state.Decision.Endpoint, state.Decision.Options[0].Request), http.StatusOK)
	if state.Decision == nil || state.Decision.Kind != "action" {
		t.Fatalf("active decision = %#v", state.Decision)
	}

	var shoot game.ActionOption
	for _, option := range state.Decision.Options {
		if option.Request.Type == game.ActionShoot {
			shoot = option
			break
		}
	}
	if shoot.Request.Type != game.ActionShoot || shoot.Request.TargetUnitID == "" {
		t.Fatalf("shoot option missing from decision: %#v", state.Decision.Options)
	}

	beforePreviewVersion := state.StateVersion
	beforePreviewRoll := state.Game.RandomRollIndex
	preview := decodeAgentResponse(t, submitAgentRequest(t, handler, "/api/games/"+state.Game.ID+"/preview", shoot.Request), http.StatusBadRequest)
	if preview.OK || len(preview.Errors) != 1 || preview.Errors[0] != "preview is unavailable for actions with random outcomes" || preview.Game != nil || preview.Action != nil || len(preview.Roll) != 0 {
		t.Fatalf("random shoot preview leaked an outcome: %#v", preview)
	}
	persisted := getAgentState(t, handler, state.Game.ID)
	if persisted.StateVersion != beforePreviewVersion || persisted.Game.RandomRollIndex != beforePreviewRoll || persisted.Game.Phase == "complete" {
		t.Fatalf("rejected preview persisted: version=%d rolls=%d phase=%q", persisted.StateVersion, persisted.Game.RandomRollIndex, persisted.Game.Phase)
	}

	staleRequest := shoot.Request
	staleRequest.ExpectedStateVersion--
	stale := decodeAgentResponse(t, submitAgentRequest(t, handler, state.Decision.Endpoint, staleRequest), http.StatusConflict)
	if stale.OK || stale.StateVersion != state.StateVersion || stale.Decision == nil {
		t.Fatalf("stale response lacks current recovery state: %#v", stale)
	}

	completed := decodeAgentResponse(t, submitAgentRequest(t, handler, state.Decision.Endpoint, shoot.Request), http.StatusOK)
	if completed.StateVersion != state.StateVersion+1 || completed.Game.Phase != "complete" || completed.Decision == nil || completed.Decision.Kind != "complete" {
		t.Fatalf("completed response = version %d phase %q decision %#v", completed.StateVersion, completed.Game.Phase, completed.Decision)
	}
}

func submitAgentRequest(t *testing.T, handler http.Handler, endpoint string, request game.ActionRequest) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	return rawRequest(handler, http.MethodPost, endpoint, string(body))
}

func decodeAgentResponse(t *testing.T, response *httptest.ResponseRecorder, status int) game.APIResponse {
	t.Helper()
	if response.Code != status {
		t.Fatalf("status = %d, want %d: %s", response.Code, status, response.Body.String())
	}
	var decoded game.APIResponse
	if err := json.Unmarshal(response.Body.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	return decoded
}

func getAgentState(t *testing.T, handler http.Handler, gameID string) game.APIResponse {
	t.Helper()
	return decodeAgentResponse(t, rawRequest(handler, http.MethodGet, "/api/games/"+gameID, ""), http.StatusOK)
}

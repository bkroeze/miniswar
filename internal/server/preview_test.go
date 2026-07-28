package server

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"miniswar/internal/game"
	"miniswar/internal/store"
)

func TestPreviewRejectsRandomOutcomesWithoutPersistence(t *testing.T) {
	st, engine, g := previewTestGame(t)
	defer st.Close()

	g.Phase = "awaiting_activation"
	g.ActivePlayer = 1
	g.FirstPlayer = 1
	g.RandomSeed = 37
	g.RandomRollIndex = 0
	previewPlaceAllUnits(g)
	if err := st.SaveGame(g); err != nil {
		t.Fatal(err)
	}

	active := previewUnitForPlayer(t, g, g.ActivePlayer)
	handler := New(st, engine).Routes()
	body := previewJSON(t, game.ActionRequest{
		ExpectedStateVersion: g.StateVersion,
		PlayerID:             active.PlayerID,
		UnitID:               active.ID,
		Type:                 game.ActionActivate,
	})

	response := previewResponse(t, rawRequest(handler, http.MethodPost, "/api/games/"+g.ID+"/preview", body), http.StatusBadRequest)
	if response.OK || response.Game != nil || response.Action != nil || len(response.Roll) != 0 || len(response.Errors) != 1 || response.Errors[0] != "preview is unavailable for actions with random outcomes" {
		t.Fatalf("random preview response leaked an outcome: %#v", response)
	}

	persisted, err := st.GetGame(g.ID)
	if err != nil {
		t.Fatal(err)
	}
	if persisted.StateVersion != g.StateVersion || persisted.RandomRollIndex != g.RandomRollIndex || persisted.Phase != g.Phase || persisted.CurrentActivation != nil || len(persisted.ActionHistory) != 0 {
		t.Fatalf("preview persisted state: version=%d random=%d phase=%q activation=%#v actions=%d", persisted.StateVersion, persisted.RandomRollIndex, persisted.Phase, persisted.CurrentActivation, len(persisted.ActionHistory))
	}

}

func TestPreviewPlaceSimulatesWithoutPersistence(t *testing.T) {
	st, engine, g := previewTestGame(t)
	defer st.Close()
	if err := st.SaveGame(g); err != nil {
		t.Fatal(err)
	}

	unit := previewUnitForPlayer(t, g, g.ActivePlayer)
	x, y := placementPoint(unit.PlayerID)
	facing := 91
	body := previewJSON(t, game.ActionRequest{
		ExpectedStateVersion: g.StateVersion,
		PlayerID:             unit.PlayerID,
		UnitID:               unit.ID,
		Type:                 game.ActionPlace,
		X:                    float64(x),
		Y:                    float64(y),
		FacingDeg:            facing,
	})
	response := previewResponse(t, rawRequest(New(st, engine).Routes(), http.MethodPost, "/api/games/"+g.ID+"/preview", body), http.StatusOK)
	placed := unitByID(response.Game, unit.ID)
	if !response.Preview || response.Action == nil || response.Action.Type != game.ActionPlace || !placed.Placed || placed.FacingDeg != facing {
		t.Fatalf("placement preview = preview %v action %#v unit %#v", response.Preview, response.Action, placed)
	}
	if response.StateVersion != g.StateVersion || response.Game.StateVersion != g.StateVersion {
		t.Fatalf("placement preview changed version: response=%d game=%d want %d", response.StateVersion, response.Game.StateVersion, g.StateVersion)
	}

	persisted, err := st.GetGame(g.ID)
	if err != nil {
		t.Fatal(err)
	}
	persistedUnit := unitByID(persisted, unit.ID)
	if persistedUnit.Placed || persisted.PlacementIndex != g.PlacementIndex || len(persisted.ActionHistory) != 0 || persisted.StateVersion != g.StateVersion {
		t.Fatalf("placement preview persisted: unit=%#v placement index=%d actions=%d version=%d", persistedUnit, persisted.PlacementIndex, len(persisted.ActionHistory), persisted.StateVersion)
	}
}

func TestPreviewEngineActionSimulatesWithoutPersistence(t *testing.T) {
	st, engine, g := previewTestGame(t)
	defer st.Close()

	g.Phase = "activated"
	g.ActivePlayer = 1
	previewPlaceAllUnits(g)
	active := previewUnitForPlayer(t, g, 1)
	g.CurrentActivation = &game.Activation{UnitID: active.ID, PlayerID: active.PlayerID, Success: true, ActionsRemaining: 2}
	if err := st.SaveGame(g); err != nil {
		t.Fatal(err)
	}

	body := previewJSON(t, game.ActionRequest{
		ExpectedStateVersion: g.StateVersion,
		PlayerID:             active.PlayerID,
		UnitID:               active.ID,
		Type:                 game.ActionSkip,
	})
	response := previewResponse(t, rawRequest(New(st, engine).Routes(), http.MethodPost, "/api/games/"+g.ID+"/preview", body), http.StatusOK)
	if !response.Preview || response.Action == nil || response.Action.Type != game.ActionSkip || len(response.Action.Messages) == 0 {
		t.Fatalf("engine action preview was not simulated: %#v", response)
	}
	if response.Game.CurrentActivation != nil || len(response.Game.ActionHistory) != 1 {
		t.Fatalf("skip result not reflected in preview game: activation=%#v actions=%d", response.Game.CurrentActivation, len(response.Game.ActionHistory))
	}

	persisted, err := st.GetGame(g.ID)
	if err != nil {
		t.Fatal(err)
	}
	if persisted.CurrentActivation == nil || persisted.CurrentActivation.ActionsRemaining != 2 || len(persisted.ActionHistory) != 0 || persisted.StateVersion != g.StateVersion {
		t.Fatalf("engine action preview persisted: activation=%#v actions=%d version=%d", persisted.CurrentActivation, len(persisted.ActionHistory), persisted.StateVersion)
	}
}

func TestPreviewRequiresCurrentStateVersion(t *testing.T) {
	st, engine, g := previewTestGame(t)
	defer st.Close()
	if err := st.SaveGame(g); err != nil {
		t.Fatal(err)
	}
	handler := New(st, engine).Routes()
	unit := previewUnitForPlayer(t, g, g.ActivePlayer)

	t.Run("missing", func(t *testing.T) {
		body := previewJSON(t, game.ActionRequest{PlayerID: unit.PlayerID, UnitID: unit.ID, Type: game.ActionPlace, X: 120, Y: 120})
		response := previewResponse(t, rawRequest(handler, http.MethodPost, "/api/games/"+g.ID+"/preview", body), http.StatusBadRequest)
		if response.OK || len(response.Errors) != 1 || response.Errors[0] != "expectedStateVersion is required" || response.StateVersion != g.StateVersion {
			t.Fatalf("missing version response = %#v", response)
		}
	})

	t.Run("stale", func(t *testing.T) {
		body := previewJSON(t, game.ActionRequest{ExpectedStateVersion: g.StateVersion + 1, PlayerID: unit.PlayerID, UnitID: unit.ID, Type: game.ActionPlace, X: 120, Y: 120})
		response := previewResponse(t, rawRequest(handler, http.MethodPost, "/api/games/"+g.ID+"/preview", body), http.StatusConflict)
		if response.OK || len(response.Errors) != 1 || !strings.Contains(response.Errors[0], "state version conflict") || response.StateVersion != g.StateVersion {
			t.Fatalf("stale version response = %#v", response)
		}
	})
}

func TestPreviewRejectsForkDecisionExplicitly(t *testing.T) {
	st, engine, g := previewTestGame(t)
	defer st.Close()
	g.PendingForkRequest = &game.PendingForkRequest{RequesterPlayerID: 1, ResponderPlayerID: 2, Step: 0}
	g.PendingChoice = &game.PendingChoice{
		Kind:     "fork",
		PlayerID: 2,
		Prompt:   "Accept fork?",
		Options:  []game.ChoiceOption{{ID: game.ChoiceAccept, Label: "Accept fork"}},
	}
	if err := st.SaveGame(g); err != nil {
		t.Fatal(err)
	}
	body := previewJSON(t, game.ActionRequest{
		ExpectedStateVersion: g.StateVersion,
		PlayerID:             2,
		Type:                 game.ActionResolveChoice,
		Choice:               game.ChoiceAccept,
	})
	response := previewResponse(t, rawRequest(New(st, engine).Routes(), http.MethodPost, "/api/games/"+g.ID+"/preview", body), http.StatusBadRequest)
	if response.OK || len(response.Errors) != 1 || response.Errors[0] != "fork decisions cannot be previewed; submit the advertised choice to the actions endpoint" {
		t.Fatalf("fork preview response = %#v", response)
	}
}

func TestOpenAPIRoute(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	res := rawRequest(New(st, game.NewEngine(1)).Routes(), http.MethodGet, "/api/openapi.yaml", "")
	if res.Code != http.StatusOK {
		t.Fatalf("status %d: %s", res.Code, res.Body.String())
	}
	if got := res.Header().Get("Content-Type"); got != "application/yaml" {
		t.Fatalf("Content-Type = %q, want application/yaml", got)
	}
	if got := res.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	body := res.Body.String()
	if !strings.Contains(body, "openapi:") || !strings.Contains(body, "/api/games/{id}/preview:") ||
		!strings.Contains(body, "/api/games/{id}/fork-origin:") ||
		!strings.Contains(body, "/api/games/join:") || !strings.Contains(body, "/api/games/session:") || !strings.Contains(body, "PlayerBearer:") ||
		!strings.Contains(body, "AdminBearer:") || !strings.Contains(body, "/api/catalog/units:") || !strings.Contains(body, "/api/catalog/filters:") ||
		!strings.Contains(body, "/api/armies:") || !strings.Contains(body, "/api/battlemaps:") ||
		!strings.Contains(body, "/api/battlemaps/import:") || !strings.Contains(body, "/api/battlemaps/{id}/export:") ||
		!strings.Contains(body, "/api/army-templates/import:") || !strings.Contains(body, "/api/army-templates/{id}/export:") {
		t.Fatalf("OpenAPI response is missing a documented API route:\n%s", body)
	}
	for _, mixedSetupRequirement := range []string{
		"- required: [player1ArmyId]",
		"- required: [player2Units]",
		"- required: [player1Units]",
		"- required: [player2ArmyId]",
	} {
		if !strings.Contains(body, mixedSetupRequirement) {
			t.Fatalf("OpenAPI setup schema is missing independent player source %q", mixedSetupRequirement)
		}
	}
	for _, contractRequirement := range []string{
		"required: [id, forkStep, round, phase, activePlayer]",
		"parentGameId:",
		"pendingForkRequest:",
		"required: [expectedStateVersion, playerId, step]",
		"required: [expectedStateVersion, playerId, type]",
		"Fork choice accepted and the child game returned.",
		"API URL of the accepted child game.",
		"Fork confirmation choices are not previewable",
		"Complete when the game phase is complete, including completed draws.",
		"Winning player, or 0 for an active game or completed draw.",
		"Numeric steps are branch-local",
		"may exceed `currentStep`",
		"full history in `game.actionHistory`",
		"Current-step responses omit",
		"declining preserves the source game's pre-request active player, activation, and phase.",
	} {
		if !strings.Contains(body, contractRequirement) {
			t.Fatalf("OpenAPI contract is missing %q", contractRequirement)
		}
	}
}

func previewTestGame(t *testing.T) (*store.Store, *game.Engine, *game.Game) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	engine := game.NewEngine(1)
	g, err := engine.NewGame(game.Setup{
		Player1Units: []game.UnitSetup{{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1}},
		Player2Units: []game.UnitSetup{{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1}},
	})
	if err != nil {
		st.Close()
		t.Fatal(err)
	}
	return st, engine, g
}

func previewPlaceAllUnits(g *game.Game) {
	for i := range g.Units {
		g.Units[i].Placed = true
		if g.Units[i].PlayerID == 1 {
			g.Units[i].X, g.Units[i].Y = 100, 100
		} else {
			g.Units[i].X, g.Units[i].Y = 600, 400
		}
	}
}

func previewUnitForPlayer(t *testing.T, g *game.Game, playerID int) game.Unit {
	t.Helper()
	for _, unit := range g.Units {
		if unit.PlayerID == playerID {
			return unit
		}
	}
	t.Fatalf("game has no unit for player %d", playerID)
	return game.Unit{}
}

func previewJSON(t *testing.T, value any) string {
	t.Helper()
	body, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func previewResponse(t *testing.T, res interface {
	Result() *http.Response
}, wantStatus int) game.APIResponse {
	t.Helper()
	httpResponse := res.Result()
	defer httpResponse.Body.Close()
	if httpResponse.StatusCode != wantStatus {
		var body json.RawMessage
		_ = json.NewDecoder(httpResponse.Body).Decode(&body)
		t.Fatalf("status %d, want %d: %s", httpResponse.StatusCode, wantStatus, body)
	}
	var response game.APIResponse
	if err := json.NewDecoder(httpResponse.Body).Decode(&response); err != nil {
		t.Fatal(err)
	}
	return response
}

package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"miniswar/internal/game"
	"miniswar/internal/store"
	"miniswar/internal/version"
)

func TestIndexIncludesVersionAndCopyright(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	srv := New(st, game.NewEngine(1)).Routes()
	res := request(t, srv, http.MethodGet, "/", "")
	if res.Code != http.StatusOK {
		t.Fatalf("status %d: %s", res.Code, res.Body.String())
	}
	if got := res.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	body := res.Body.String()
	for _, want := range []string{
		"Version " + version.Display(),
		"Copyright (c) 2026 Bruce Kroeze",
		`/static/app.css?v=`,
		`/static/app.js?v=`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("index missing %q in body:\n%s", want, body)
		}
	}
}

func TestHealthcheckIncludesUptime(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	srv := New(st, game.NewEngine(1)).Routes()
	res := request(t, srv, http.MethodGet, "/healthcheck", "")
	if res.Code != http.StatusOK {
		t.Fatalf("status %d: %s", res.Code, res.Body.String())
	}
	var got struct {
		OK            bool    `json:"ok"`
		Status        string  `json:"status"`
		Uptime        string  `json:"uptime"`
		UptimeSeconds float64 `json:"uptimeSeconds"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if !got.OK || got.Status != "ok" {
		t.Fatalf("healthcheck status = %#v, want ok", got)
	}
	if got.Uptime == "" || got.UptimeSeconds < 0 {
		t.Fatalf("healthcheck uptime = %#v, want populated non-negative uptime", got)
	}
}

func TestCatalogAPIIncludesDefaultedAndExplicitRace(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	res := request(t, New(st, game.NewEngine(1)).Routes(), http.MethodGet, "/api/catalog/units?nation=Dwarf", "")
	if res.Code != http.StatusOK {
		t.Fatalf("status %d: %s", res.Code, res.Body.String())
	}
	var got struct {
		OK    bool                `json:"ok"`
		Units []store.CatalogUnit `json:"units"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if !got.OK {
		t.Fatalf("catalog response = %#v", got)
	}
	races := make(map[string]string, len(got.Units))
	for _, unit := range got.Units {
		races[unit.UnitName] = unit.Race
	}
	if races["Dwarf Warrior"] != "Dwarf" || races["Indrik"] != "Indrik" {
		t.Fatalf("catalog races = Dwarf Warrior %q, Indrik %q", races["Dwarf Warrior"], races["Indrik"])
	}
}

func TestCreateGameRejectsInvalidSetupWithoutPersisting(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	srv := New(st, game.NewEngine(1)).Routes()
	cases := []struct {
		name string
		body string
		err  string
	}{
		{
			name: "zero mini unit",
			body: `{"battlemapId":"old_road","player1Units":[{"baseWidthMm":25,"baseDepthMm":25,"count":0}],"player2Units":[{"baseWidthMm":25,"baseDepthMm":25,"count":5}]}`,
			err:  "player1 unit 1: count must be between 1 and 20",
		},
		{
			name: "large base with multiple minis",
			body: `{"battlemapId":"old_road","player1Units":[{"baseWidthMm":50,"baseDepthMm":100,"count":2}],"player2Units":[{"baseWidthMm":25,"baseDepthMm":25,"count":5}]}`,
			err:  "player1 unit 1: count must be between 1 and 1",
		},
		{
			name: "unknown battlemap",
			body: `{"battlemapId":"missing-map","player1Units":[{"baseWidthMm":25,"baseDepthMm":25,"count":5}],"player2Units":[{"baseWidthMm":25,"baseDepthMm":25,"count":5}]}`,
			err:  `battlemap "missing-map" not found`,
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			assertJSONError(t, request(t, srv, http.MethodPost, "/api/games", tt.body), http.StatusBadRequest, tt.err)

			res := request(t, srv, http.MethodGet, "/api/games", "")
			if res.Code != http.StatusOK {
				t.Fatalf("list status %d: %s", res.Code, res.Body.String())
			}
			var listed game.APIResponse
			if err := json.Unmarshal(res.Body.Bytes(), &listed); err != nil {
				t.Fatal(err)
			}
			if len(listed.Games) != 0 {
				t.Fatalf("rejected setup persisted %d game(s), want 0", len(listed.Games))
			}
		})
	}
}

func TestCreateActivateActionAndRewind(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	srv := New(st, game.NewEngine(1)).Routes()
	createBody := `{"player1":{"baseWidthMm":25,"baseDepthMm":25,"count":5},"player2":{"baseWidthMm":25,"baseDepthMm":25,"count":5}}`
	res := request(t, srv, http.MethodPost, "/api/games", createBody)
	if res.Code != http.StatusCreated {
		t.Fatalf("create status %d: %s", res.Code, res.Body.String())
	}
	var created game.APIResponse
	if err := json.Unmarshal(res.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	g := created.Game
	if g.Phase != "setup" {
		t.Fatalf("created game should start setup, got %q", g.Phase)
	}
	for g.Phase == "setup" {
		unit := firstUnplacedUnitForPlayer(g, g.ActivePlayer)
		x, y := placementPoint(unit.PlayerID)
		res = request(t, srv, http.MethodPost, "/api/games/"+g.ID+"/placements", `{"playerId":`+itoa(unit.PlayerID)+`,"unitId":"`+unit.ID+`","x":`+itoa(x)+`,"y":`+itoa(y)+`}`)
		if res.Code != http.StatusOK {
			t.Fatalf("placement status %d: %s", res.Code, res.Body.String())
		}
		var placed game.APIResponse
		if err := json.Unmarshal(res.Body.Bytes(), &placed); err != nil {
			t.Fatal(err)
		}
		g = placed.Game
	}
	unit := firstUnitForPlayer(g, g.ActivePlayer)

	res = request(t, srv, http.MethodPost, "/api/games/"+g.ID+"/activate", `{"playerId":`+itoa(g.ActivePlayer)+`,"unitId":"`+unit.ID+`"}`)
	if res.Code != http.StatusOK {
		t.Fatalf("activate status %d: %s", res.Code, res.Body.String())
	}

	res = request(t, srv, http.MethodPost, "/api/games/"+g.ID+"/actions", `{"playerId":`+itoa(unit.PlayerID)+`,"unitId":"`+unit.ID+`","type":"move","direction":"forward","distanceMm":20}`)
	if res.Code != http.StatusOK {
		t.Fatalf("action status %d: %s", res.Code, res.Body.String())
	}
	var moved game.APIResponse
	if err := json.Unmarshal(res.Body.Bytes(), &moved); err != nil {
		t.Fatal(err)
	}
	movedUnit := unitByID(moved.Game, unit.ID)
	if movedUnit.X == unit.X && movedUnit.Y == unit.Y {
		t.Fatal("move response did not change unit position")
	}

	res = request(t, srv, http.MethodPost, "/api/games/"+g.ID+"/rewind", `{"actionIndex":`+itoa(moved.Action.Index)+`}`)
	if res.Code != http.StatusOK {
		t.Fatalf("rewind status %d: %s", res.Code, res.Body.String())
	}
	var rewound game.APIResponse
	if err := json.Unmarshal(res.Body.Bytes(), &rewound); err != nil {
		t.Fatal(err)
	}
	rewoundUnit := unitByID(rewound.Game, unit.ID)
	if rewoundUnit.X != unit.X || rewoundUnit.Y != unit.Y {
		t.Fatalf("rewind did not restore unit position: got (%v,%v), want (%v,%v)", rewoundUnit.X, rewoundUnit.Y, unit.X, unit.Y)
	}
}

func TestRewindRequiresAdministratorToken(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	handler := New(st, game.NewEngine(1)).Routes()
	created := request(t, handler, http.MethodPost, "/api/games", `{"player1":{"baseWidthMm":25,"baseDepthMm":25,"count":1},"player2":{"baseWidthMm":25,"baseDepthMm":25,"count":1}}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("create status = %d: %s", created.Code, created.Body.String())
	}
	var response game.APIResponse
	if err := json.Unmarshal(created.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"expectedStateVersion":%d,"actionIndex":-1}`, response.StateVersion)
	assertJSONError(t, rawRequest(handler, http.MethodPost, "/api/games/"+response.Game.ID+"/rewind", body), http.StatusUnauthorized, "valid administrator bearer token required")
	assertJSONError(t, bearerRequest(handler, http.MethodPost, "/api/games/"+response.Game.ID+"/rewind", body, "wrong"), http.StatusUnauthorized, "valid administrator bearer token required")
	provider := handler.(interface{ AdminToken() string })
	if got := bearerRequest(handler, http.MethodPost, "/api/games/"+response.Game.ID+"/rewind", body, provider.AdminToken()); got.Code != http.StatusOK {
		t.Fatalf("authorized rewind status = %d: %s", got.Code, got.Body.String())
	}
}

func TestHTTPPivotAndAboutFaceCanRewind(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	engine := game.NewEngine(1)
	g, err := engine.NewGame(game.Setup{
		Player1: game.UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 7},
		Player2: game.UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	g.Phase = "activated"
	g.ActivePlayer = 1
	g.FirstPlayer = 1
	g.Units[0].Placed = true
	g.Units[0].X = 150
	g.Units[0].Y = 150
	g.Units[0].FacingDeg = 0
	g.Units[1].Placed = true
	g.Units[1].X = 600
	g.Units[1].Y = 400
	g.Units[1].FacingDeg = 180
	g.CurrentActivation = &game.Activation{UnitID: g.Units[0].ID, PlayerID: 1, Success: true, ActionsRemaining: 2}
	anchorKey := g.Units[0].Minis[0].Key
	if err := st.SaveGame(g); err != nil {
		t.Fatal(err)
	}

	srv := New(st, engine).Routes()
	res := request(t, srv, http.MethodPost, "/api/games/"+g.ID+"/actions", `{"playerId":1,"unitId":"`+g.Units[0].ID+`","type":"pivot","facingDeg":90,"anchorKey":"`+anchorKey+`"}`)
	if res.Code != http.StatusOK {
		t.Fatalf("pivot status %d: %s", res.Code, res.Body.String())
	}
	var pivoted game.APIResponse
	if err := json.Unmarshal(res.Body.Bytes(), &pivoted); err != nil {
		t.Fatal(err)
	}
	if unitByID(pivoted.Game, g.Units[0].ID).FacingDeg != 90 {
		t.Fatalf("pivot facing = %d, want 90", unitByID(pivoted.Game, g.Units[0].ID).FacingDeg)
	}
	if pivoted.Game.CurrentActivation == nil || pivoted.Game.CurrentActivation.ActionsRemaining != 1 {
		t.Fatalf("pivot activation = %#v, want one action remaining", pivoted.Game.CurrentActivation)
	}
	if !strings.Contains(strings.Join(pivoted.Messages, "\n"), "Pivoted to 90 degrees around "+anchorKey+".") {
		t.Fatalf("pivot messages = %v", pivoted.Messages)
	}

	res = request(t, srv, http.MethodPost, "/api/games/"+g.ID+"/actions", `{"playerId":1,"unitId":"`+g.Units[0].ID+`","type":"about_face"}`)
	if res.Code != http.StatusOK {
		t.Fatalf("about face status %d: %s", res.Code, res.Body.String())
	}
	var faced game.APIResponse
	if err := json.Unmarshal(res.Body.Bytes(), &faced); err != nil {
		t.Fatal(err)
	}
	if unitByID(faced.Game, g.Units[0].ID).FacingDeg != 270 {
		t.Fatalf("about face facing = %d, want 270", unitByID(faced.Game, g.Units[0].ID).FacingDeg)
	}
	if faced.Game.CurrentActivation != nil || faced.Game.Phase != "awaiting_activation" {
		t.Fatalf("about face should end activation: phase=%q activation=%#v", faced.Game.Phase, faced.Game.CurrentActivation)
	}

	res = request(t, srv, http.MethodPost, "/api/games/"+g.ID+"/rewind", `{"actionIndex":`+itoa(faced.Action.Index)+`}`)
	if res.Code != http.StatusOK {
		t.Fatalf("rewind about face status %d: %s", res.Code, res.Body.String())
	}
	var rewoundAboutFace game.APIResponse
	if err := json.Unmarshal(res.Body.Bytes(), &rewoundAboutFace); err != nil {
		t.Fatal(err)
	}
	if unitByID(rewoundAboutFace.Game, g.Units[0].ID).FacingDeg != 90 || rewoundAboutFace.Game.CurrentActivation == nil || rewoundAboutFace.Game.CurrentActivation.ActionsRemaining != 1 {
		t.Fatalf("rewind about face got facing=%d activation=%#v, want pivoted active state", unitByID(rewoundAboutFace.Game, g.Units[0].ID).FacingDeg, rewoundAboutFace.Game.CurrentActivation)
	}

	res = request(t, srv, http.MethodPost, "/api/games/"+g.ID+"/rewind", `{"actionIndex":`+itoa(pivoted.Action.Index)+`}`)
	if res.Code != http.StatusOK {
		t.Fatalf("rewind pivot status %d: %s", res.Code, res.Body.String())
	}
	var rewoundPivot game.APIResponse
	if err := json.Unmarshal(res.Body.Bytes(), &rewoundPivot); err != nil {
		t.Fatal(err)
	}
	if unitByID(rewoundPivot.Game, g.Units[0].ID).FacingDeg != 0 || rewoundPivot.Game.CurrentActivation == nil || rewoundPivot.Game.CurrentActivation.ActionsRemaining != 2 {
		t.Fatalf("rewind pivot got facing=%d activation=%#v, want original active state", unitByID(rewoundPivot.Game, g.Units[0].ID).FacingDeg, rewoundPivot.Game.CurrentActivation)
	}
}

func TestActionsEndpointAndInvalidRewind(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	srv := New(st, game.NewEngine(1)).Routes()
	res := request(t, srv, http.MethodPost, "/api/games", `{"player1":{"baseWidthMm":25,"baseDepthMm":25,"count":5},"player2":{"baseWidthMm":25,"baseDepthMm":25,"count":5}}`)
	if res.Code != http.StatusCreated {
		t.Fatalf("create status %d: %s", res.Code, res.Body.String())
	}
	var created game.APIResponse
	if err := json.Unmarshal(res.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	g := created.Game
	unit := firstUnplacedUnitForPlayer(g, g.ActivePlayer)
	x, y := placementPoint(unit.PlayerID)
	res = request(t, srv, http.MethodPost, "/api/games/"+g.ID+"/placements", `{"playerId":`+itoa(unit.PlayerID)+`,"unitId":"`+unit.ID+`","x":`+itoa(x)+`,"y":`+itoa(y)+`}`)
	if res.Code != http.StatusOK {
		t.Fatalf("placement status %d: %s", res.Code, res.Body.String())
	}
	var placed game.APIResponse
	if err := json.Unmarshal(res.Body.Bytes(), &placed); err != nil {
		t.Fatal(err)
	}

	res = request(t, srv, http.MethodGet, "/api/games/"+g.ID+"/actions", "")
	if res.Code != http.StatusOK {
		t.Fatalf("actions status %d: %s", res.Code, res.Body.String())
	}
	var timeline struct {
		OK      bool                `json:"ok"`
		Actions []game.ActionRecord `json:"actions"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &timeline); err != nil {
		t.Fatal(err)
	}
	if !timeline.OK || len(timeline.Actions) != 1 || timeline.Actions[0].Type != game.ActionPlace || timeline.Actions[0].UnitID != unit.ID {
		t.Fatalf("timeline = %#v, want one placement action for %s", timeline, unit.ID)
	}

	assertJSONError(t, request(t, srv, http.MethodPost, "/api/games/"+g.ID+"/rewind", `{"actionIndex":99}`), http.StatusBadRequest, "game snapshot not found")

	current := getGame(t, srv, g.ID)
	currentUnit := unitByID(current, unit.ID)
	placedUnit := unitByID(placed.Game, unit.ID)
	if len(current.ActionHistory) != 1 || !currentUnit.Placed || currentUnit.X != placedUnit.X || currentUnit.Y != placedUnit.Y {
		t.Fatalf("invalid rewind mutated current game: actions=%d unit=%#v", len(current.ActionHistory), currentUnit)
	}
}

func TestGetGameIncludesShootLegalActionDetails(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	engine := game.NewEngine(1)
	g, err := engine.NewGame(game.Setup{
		Player1: game.UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5, Stats: game.UnitStats{A: 6, D: 8, CD: 1, H: 1}, Equipment: []string{"Bow"}},
		Player2: game.UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5, Stats: game.UnitStats{A: 5, D: 8, CD: 1, H: 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	g.Phase = "activated"
	g.ActivePlayer = 1
	g.CurrentActivation = &game.Activation{UnitID: "u1", PlayerID: 1, Success: true, ActionsRemaining: 2}
	g.Units[0].Placed = true
	g.Units[0].X = 100
	g.Units[0].Y = 300
	g.Units[0].FacingDeg = 0
	g.Units[1].Placed = true
	g.Units[1].X = 100
	g.Units[1].Y = 100
	g.Units[1].FacingDeg = 180
	if err := st.SaveGame(g); err != nil {
		t.Fatal(err)
	}

	srv := New(st, engine).Routes()
	res := request(t, srv, http.MethodGet, "/api/games/"+g.ID, "")
	if res.Code != http.StatusOK {
		t.Fatalf("get status %d: %s", res.Code, res.Body.String())
	}
	var got game.APIResponse
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if !containsLegalAction(got.LegalActions, game.ActionShoot) {
		t.Fatalf("legal actions = %v, want shoot", got.LegalActions)
	}
	var shoot game.LegalAction
	for _, detail := range got.LegalActionDetails {
		if detail.Type == game.ActionShoot {
			shoot = detail
		}
	}
	if len(shoot.Targets) != 1 || shoot.Targets[0].UnitID != "u2" || shoot.Targets[0].Weapon != "Bow" {
		t.Fatalf("shoot details = %+v, want one bow target", shoot)
	}
}

func TestHTTPShootActionPersistsFeedbackRejectsRepeatAndRewinds(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	engine := game.NewEngine(3)
	g, err := engine.NewGame(game.Setup{
		Player1: game.UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5, Stats: game.UnitStats{A: 20, D: 8, CD: 1, H: 1}, Equipment: []string{"Bow"}},
		Player2: game.UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5, MaxHealth: 3, CurrentHealth: 3, CurrentHealthSet: true, Stats: game.UnitStats{A: 11, D: 1, CD: 1, H: 3}, Special: []string{"Shielding (1)"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	g.Phase = "activated"
	g.ActivePlayer = 1
	g.CurrentActivation = &game.Activation{UnitID: "u1", PlayerID: 1, Success: true, ActionsRemaining: 2}
	g.Units[0].Placed = true
	g.Units[0].X = 100
	g.Units[0].Y = 300
	g.Units[0].FacingDeg = 0
	g.Units[1].Placed = true
	g.Units[1].X = 100
	g.Units[1].Y = 100
	g.Units[1].FacingDeg = 180
	totalHealth := func(unit game.Unit) int {
		total := 0
		for _, mini := range unit.Minis {
			total += mini.HealthRemaining
		}
		return total
	}
	beforeTargetHealth := totalHealth(unitByID(g, "u2"))
	if err := st.SaveGame(g); err != nil {
		t.Fatal(err)
	}

	srv := New(st, engine).Routes()
	res := request(t, srv, http.MethodPost, "/api/games/"+g.ID+"/actions", `{"playerId":1,"unitId":"u1","type":"shoot","targetUnitId":"u2"}`)
	if res.Code != http.StatusOK {
		t.Fatalf("shoot status %d: %s", res.Code, res.Body.String())
	}
	var shot game.APIResponse
	if err := json.Unmarshal(res.Body.Bytes(), &shot); err != nil {
		t.Fatal(err)
	}
	if shot.Action == nil || shot.Action.Type != game.ActionShoot {
		t.Fatalf("action = %#v, want staged shoot record", shot.Action)
	}
	shootActionIndex := shot.Action.Index
	if shot.Game.PendingChoice == nil || shot.Game.PendingChoice.Kind != "shielding_shoot" || shot.Game.PendingChoice.PlayerID != 2 {
		t.Fatalf("pending choice = %#v, want defender Shielding choice", shot.Game.PendingChoice)
	}
	if shot.Game.CurrentActivation == nil || shot.Game.CurrentActivation.ActionsRemaining != 2 || shot.Game.CurrentActivation.ShotsTaken != 0 {
		t.Fatalf("activation during staged shot = %#v, want action unconsumed", shot.Game.CurrentActivation)
	}
	if totalHealth(unitByID(shot.Game, "u2")) != beforeTargetHealth {
		t.Fatal("staged shot applied damage before Shielding choice")
	}
	choice := ""
	for _, option := range shot.Game.PendingChoice.Options {
		if option.Value != nil && *option.Value == 1 {
			choice = option.ID
			break
		}
	}
	if choice == "" {
		t.Fatalf("Shielding choice options = %#v, want level 1", shot.Game.PendingChoice.Options)
	}
	res = request(t, srv, http.MethodPost, "/api/games/"+g.ID+"/actions",
		`{"playerId":2,"unitId":"u2","type":"resolve_choice","choice":"`+choice+`"}`)
	if res.Code != http.StatusOK {
		t.Fatalf("resolve Shielding status %d: %s", res.Code, res.Body.String())
	}
	var resolved game.APIResponse
	if err := json.Unmarshal(res.Body.Bytes(), &resolved); err != nil {
		t.Fatal(err)
	}
	shot = resolved
	if shot.Action == nil || shot.Action.Type != game.ActionResolveChoice {
		t.Fatalf("action = %#v, want Shielding choice record", shot.Action)
	}
	actionResult := shot.Action.Result.(map[string]any)
	shootingResult, ok := actionResult["shooting"].(map[string]any)
	if !ok {
		t.Fatalf("shooting result missing from action JSON: %#v", actionResult)
	}
	if shootingResult["targetUnitId"] != "u2" || shootingResult["weapon"] != "Bow" || shootingResult["diceCount"].(float64) != 4 {
		t.Fatalf("shooting result = %#v, want u2 bow with shielding-reduced dice", shootingResult)
	}
	if shot.Game.CurrentActivation == nil || shot.Game.CurrentActivation.ActionsRemaining != 1 || shot.Game.CurrentActivation.ShotsTaken != 1 {
		t.Fatalf("activation after shot = %#v, want one action remaining and one shot taken", shot.Game.CurrentActivation)
	}
	if containsLegalAction(shot.LegalActions, game.ActionShoot) {
		t.Fatalf("legal actions after shot = %v, want no repeat shoot action", shot.LegalActions)
	}
	if got := totalHealth(unitByID(shot.Game, "u2")); got >= beforeTargetHealth {
		t.Fatalf("target total health = %d, want less than %d; shooting=%#v", got, beforeTargetHealth, shootingResult)
	}
	if !strings.Contains(strings.Join(shot.Messages, "\n"), "Shot u2 with Bow") {
		t.Fatalf("shoot response missing feedback message: %v", shot.Messages)
	}

	assertJSONError(t, request(t, srv, http.MethodPost, "/api/games/"+g.ID+"/actions", `{"playerId":1,"unitId":"u1","type":"shoot","targetUnitId":"u2"}`), http.StatusBadRequest, "unit has already shot this activation")
	afterRejectedRepeat := getGame(t, srv, g.ID)
	if len(afterRejectedRepeat.ActionHistory) != 2 || totalHealth(unitByID(afterRejectedRepeat, "u2")) != totalHealth(unitByID(shot.Game, "u2")) {
		t.Fatalf("rejected repeat shot mutated game: actions=%d target=%#v", len(afterRejectedRepeat.ActionHistory), unitByID(afterRejectedRepeat, "u2"))
	}

	res = request(t, srv, http.MethodPost, "/api/games/"+g.ID+"/rewind", `{"actionIndex":`+itoa(shootActionIndex)+`}`)
	if res.Code != http.StatusOK {
		t.Fatalf("rewind shot status %d: %s", res.Code, res.Body.String())
	}
	var rewound game.APIResponse
	if err := json.Unmarshal(res.Body.Bytes(), &rewound); err != nil {
		t.Fatal(err)
	}
	if len(rewound.Game.ActionHistory) != 0 || rewound.Game.CurrentActivation == nil || rewound.Game.CurrentActivation.ShotsTaken != 0 || totalHealth(unitByID(rewound.Game, "u2")) != beforeTargetHealth {
		t.Fatalf("rewind shot got actions=%d activation=%#v target=%#v, want active pre-shot state", len(rewound.Game.ActionHistory), rewound.Game.CurrentActivation, unitByID(rewound.Game, "u2"))
	}
}

func TestCombatHTTPFlowPersistsPendingChoiceAndRewinds(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	srv, g := createCombatGameWithFirstPlayer(t, st, 1)
	placeCombatUnits(t, srv, g)
	g = getGame(t, srv, g.ID)
	unit := firstUnitForPlayer(g, 1)

	res := request(t, srv, http.MethodPost, "/api/games/"+g.ID+"/activate", `{"playerId":1,"unitId":"`+unit.ID+`"}`)
	if res.Code != http.StatusOK {
		t.Fatalf("activate status %d: %s", res.Code, res.Body.String())
	}

	res = request(t, srv, http.MethodPost, "/api/games/"+g.ID+"/actions", `{"playerId":1,"unitId":"`+unit.ID+`","type":"move","direction":"forward","distanceMm":40}`)
	if res.Code != http.StatusOK {
		t.Fatalf("combat move status %d: %s", res.Code, res.Body.String())
	}
	var moved game.APIResponse
	if err := json.Unmarshal(res.Body.Bytes(), &moved); err != nil {
		t.Fatal(err)
	}
	if moved.Game.PendingCombatChoice == nil {
		t.Fatalf("move into combat should create pending choice: %#v", moved.Game)
	}
	if len(moved.LegalActions) != 1 || moved.LegalActions[0] != game.ActionCombatPushback {
		t.Fatalf("legal actions got %v, want only combat pushback", moved.LegalActions)
	}
	actionResult := moved.Action.Result.(map[string]any)
	if _, ok := actionResult["combatRound"].(map[string]any); !ok {
		t.Fatalf("combat result missing from action JSON: %#v", actionResult)
	}
	if rounds, ok := actionResult["combatRounds"].([]any); !ok || len(rounds) != 1 {
		t.Fatalf("canonical combatRounds missing from action JSON: %#v", actionResult)
	}

	res = request(t, srv, http.MethodPost, "/api/games/"+g.ID+"/actions", `{"playerId":1,"unitId":"`+unit.ID+`","type":"combat_pushback","combatChoice":"sideways"}`)
	if res.Code != http.StatusBadRequest {
		t.Fatalf("invalid pushback status %d: %s", res.Code, res.Body.String())
	}

	res = request(t, srv, http.MethodPost, "/api/games/"+g.ID+"/actions", `{"playerId":1,"unitId":"u2","type":"combat_pushback","combatChoice":"decline"}`)
	if res.Code != http.StatusBadRequest {
		t.Fatalf("mismatched pushback unit status %d: %s", res.Code, res.Body.String())
	}

	res = request(t, srv, http.MethodPost, "/api/games/"+g.ID+"/actions", `{"playerId":1,"unitId":"`+unit.ID+`","type":"combat_pushback","combatChoice":"decline"}`)
	if res.Code != http.StatusOK {
		t.Fatalf("decline pushback status %d: %s", res.Code, res.Body.String())
	}
	var declined game.APIResponse
	if err := json.Unmarshal(res.Body.Bytes(), &declined); err != nil {
		t.Fatal(err)
	}
	if declined.Game.PendingCombatChoice != nil {
		t.Fatalf("decline should clear pending choice: %#v", declined.Game.PendingCombatChoice)
	}
	if len(declined.Game.Engagements) != 1 || declined.Game.Engagements[0].Active {
		t.Fatalf("decline should deactivate engagement: %#v", declined.Game.Engagements)
	}
	reloaded := getGame(t, srv, g.ID)
	if reloaded.PendingCombatChoice != nil {
		t.Fatalf("reloaded game should persist cleared pending choice: %#v", reloaded.PendingCombatChoice)
	}

	res = request(t, srv, http.MethodPost, "/api/games/"+g.ID+"/rewind", `{"actionIndex":`+itoa(moved.Action.Index)+`}`)
	if res.Code != http.StatusOK {
		t.Fatalf("rewind status %d: %s", res.Code, res.Body.String())
	}
	var rewound game.APIResponse
	if err := json.Unmarshal(res.Body.Bytes(), &rewound); err != nil {
		t.Fatal(err)
	}
	if rewound.Game.PendingCombatChoice != nil || len(rewound.Game.Engagements) != 0 {
		t.Fatalf("rewind before combat should clear combat state: pending=%#v engagements=%#v", rewound.Game.PendingCombatChoice, rewound.Game.Engagements)
	}
	if rewound.Game.RandomRollIndex >= moved.Game.RandomRollIndex {
		t.Fatalf("rewind should restore earlier random progress: got %d, combat had %d", rewound.Game.RandomRollIndex, moved.Game.RandomRollIndex)
	}
	afterRewind := getGame(t, srv, g.ID)
	for _, snapshot := range afterRewind.Snapshots {
		if snapshot.Index > moved.Action.Index {
			t.Fatalf("rewind should prune future snapshots, kept %+v after rewinding to %d", snapshot, moved.Action.Index)
		}
	}
}

func TestHTTPCombatPushbackChoiceMovesUnitAndRewinds(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	srv, g := createCombatGameWithFirstPlayer(t, st, 1)
	placeCombatUnits(t, srv, g)
	g = getGame(t, srv, g.ID)
	unit := firstUnitForPlayer(g, 1)

	res := request(t, srv, http.MethodPost, "/api/games/"+g.ID+"/activate", `{"playerId":1,"unitId":"`+unit.ID+`"}`)
	if res.Code != http.StatusOK {
		t.Fatalf("activate status %d: %s", res.Code, res.Body.String())
	}

	res = request(t, srv, http.MethodPost, "/api/games/"+g.ID+"/actions", `{"playerId":1,"unitId":"`+unit.ID+`","type":"move","direction":"forward","distanceMm":40}`)
	if res.Code != http.StatusOK {
		t.Fatalf("combat move status %d: %s", res.Code, res.Body.String())
	}
	var moved game.APIResponse
	if err := json.Unmarshal(res.Body.Bytes(), &moved); err != nil {
		t.Fatal(err)
	}
	choice := moved.Game.PendingCombatChoice
	if choice == nil || len(choice.Choices) == 0 {
		t.Fatalf("move should create pending combat choices: %#v", moved.Game.PendingCombatChoice)
	}
	choiceUnitBefore := unitByID(moved.Game, choice.LosingUnitID)

	res = request(t, srv, http.MethodPost, "/api/games/"+g.ID+"/actions", `{"playerId":`+itoa(choice.WinningPlayerID)+`,"unitId":"`+choice.WinningUnitID+`","type":"combat_pushback","combatChoice":"pushback_150","distanceMm":80}`)
	if res.Code != http.StatusOK {
		t.Fatalf("pushback status %d: %s", res.Code, res.Body.String())
	}
	var pushed game.APIResponse
	if err := json.Unmarshal(res.Body.Bytes(), &pushed); err != nil {
		t.Fatal(err)
	}
	if pushed.Game.PendingCombatChoice != nil {
		t.Fatalf("pushback should clear pending choice: %#v", pushed.Game.PendingCombatChoice)
	}
	if len(pushed.Game.Engagements) != 1 || pushed.Game.Engagements[0].Active {
		t.Fatalf("pushback should close engagement: %#v", pushed.Game.Engagements)
	}
	choiceUnitAfter := unitByID(pushed.Game, choice.LosingUnitID)
	if choiceUnitAfter.X == choiceUnitBefore.X && choiceUnitAfter.Y == choiceUnitBefore.Y {
		t.Fatalf("pushback did not move losing unit %s from (%v,%v)", choice.LosingUnitID, choiceUnitBefore.X, choiceUnitBefore.Y)
	}
	actionResult := pushed.Action.Result.(map[string]any)
	choiceResult, ok := actionResult["combatChoice"].(map[string]any)
	if !ok {
		t.Fatalf("combat choice result missing from action JSON: %#v", actionResult)
	}
	if choiceResult["choice"] != "pushback_150" || choiceResult["movingUnitId"] != choice.LosingUnitID || choiceResult["requestedDistanceMm"].(float64) != 80 || choiceResult["movedDistanceMm"].(float64) <= 0 || choiceResult["movedDistanceMm"].(float64) > 80 {
		t.Fatalf("combat choice result = %#v, want pushback of %s", choiceResult, choice.LosingUnitID)
	}
	if !strings.Contains(strings.Join(pushed.Messages, "\n"), "Pushed "+choice.LosingUnitID+" ") {
		t.Fatalf("pushback response missing feedback message: %v", pushed.Messages)
	}

	reloaded := getGame(t, srv, g.ID)
	if reloaded.PendingCombatChoice != nil || unitByID(reloaded, choice.LosingUnitID).X != choiceUnitAfter.X || unitByID(reloaded, choice.LosingUnitID).Y != choiceUnitAfter.Y {
		t.Fatalf("reloaded game did not persist pushback resolution: pending=%#v unit=%#v", reloaded.PendingCombatChoice, unitByID(reloaded, choice.LosingUnitID))
	}

	res = request(t, srv, http.MethodPost, "/api/games/"+g.ID+"/rewind", `{"actionIndex":`+itoa(pushed.Action.Index)+`}`)
	if res.Code != http.StatusOK {
		t.Fatalf("rewind pushback status %d: %s", res.Code, res.Body.String())
	}
	var rewound game.APIResponse
	if err := json.Unmarshal(res.Body.Bytes(), &rewound); err != nil {
		t.Fatal(err)
	}
	if rewound.Game.PendingCombatChoice == nil || rewound.Game.PendingCombatChoice.EngagementID != choice.EngagementID {
		t.Fatalf("rewind should restore pending combat choice: %#v", rewound.Game.PendingCombatChoice)
	}
	if len(rewound.Game.Engagements) != 1 || !rewound.Game.Engagements[0].Active {
		t.Fatalf("rewind should restore active engagement: %#v", rewound.Game.Engagements)
	}
	rewoundUnit := unitByID(rewound.Game, choice.LosingUnitID)
	if rewoundUnit.X != choiceUnitBefore.X || rewoundUnit.Y != choiceUnitBefore.Y {
		t.Fatalf("rewind should restore losing unit position: got (%v,%v), want (%v,%v)", rewoundUnit.X, rewoundUnit.Y, choiceUnitBefore.X, choiceUnitBefore.Y)
	}
}

func TestHTTPActivateResolvesExistingEngagementAndRewinds(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	engine := game.NewEngine(1)
	g, err := engine.NewGame(game.Setup{
		Player1Units: []game.UnitSetup{{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1, Stats: game.UnitStats{A: 1, F: 1, D: 20, CD: 1, H: 20}}},
		Player2Units: []game.UnitSetup{{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1, Stats: game.UnitStats{A: 20, F: 1, D: 20, CD: 1, H: 20}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	g.Phase = "awaiting_activation"
	g.ActivePlayer = 2
	g.FirstPlayer = 1
	g.RandomSeed = 37
	g.RandomRollIndex = 0
	g.Units[0].Placed = true
	g.Units[0].X = 100
	g.Units[0].Y = 75
	g.Units[0].FacingDeg = 0
	g.Units[1].Placed = true
	g.Units[1].X = 100
	g.Units[1].Y = 50
	g.Units[1].FacingDeg = 0
	g.Engagements = []game.CombatEngagement{{
		ID:                 "engaged-activation",
		AttackerUnitID:     "u1",
		DefenderUnitID:     "u2",
		DefenderFace:       game.CombatFaceRear,
		AxisDX:             0,
		AxisDY:             -1,
		Round:              1,
		CreatedActionIndex: 0,
		Active:             true,
	}}
	if err := st.SaveGame(g); err != nil {
		t.Fatal(err)
	}

	srv := New(st, engine).Routes()
	res := request(t, srv, http.MethodPost, "/api/games/"+g.ID+"/activate", `{"playerId":2,"unitId":"u2"}`)
	if res.Code != http.StatusOK {
		t.Fatalf("activate status %d: %s", res.Code, res.Body.String())
	}
	var activated game.APIResponse
	if err := json.Unmarshal(res.Body.Bytes(), &activated); err != nil {
		t.Fatal(err)
	}
	if activated.Action == nil || activated.Action.Type != game.ActionActivate {
		t.Fatalf("action = %#v, want activate record", activated.Action)
	}
	actionResult := activated.Action.Result.(map[string]any)
	rounds, ok := actionResult["combatRounds"].([]any)
	if !ok || len(rounds) != 1 {
		t.Fatalf("activation result missing combatRounds: %#v", actionResult)
	}
	if activated.Game.PendingCombatChoice == nil || activated.Game.Phase != "pending_combat_choice" {
		t.Fatalf("activation combat should create pending choice: phase=%q pending=%#v", activated.Game.Phase, activated.Game.PendingCombatChoice)
	}
	if len(activated.LegalActions) != 1 || activated.LegalActions[0] != game.ActionCombatPushback {
		t.Fatalf("legal actions after activation combat = %v, want only combat pushback", activated.LegalActions)
	}
	if !strings.Contains(strings.Join(activated.Messages, "\n"), "won combat; choose pushback, withdraw, or decline.") {
		t.Fatalf("activation combat response missing choice message: %v", activated.Messages)
	}
	reloaded := getGame(t, srv, g.ID)
	if reloaded.PendingCombatChoice == nil || reloaded.Phase != "pending_combat_choice" {
		t.Fatalf("reloaded game did not persist pending choice: phase=%q pending=%#v", reloaded.Phase, reloaded.PendingCombatChoice)
	}

	res = request(t, srv, http.MethodPost, "/api/games/"+g.ID+"/rewind", `{"actionIndex":`+itoa(activated.Action.Index)+`}`)
	if res.Code != http.StatusOK {
		t.Fatalf("rewind activation status %d: %s", res.Code, res.Body.String())
	}
	var rewound game.APIResponse
	if err := json.Unmarshal(res.Body.Bytes(), &rewound); err != nil {
		t.Fatal(err)
	}
	if rewound.Game.Phase != "awaiting_activation" || rewound.Game.PendingCombatChoice != nil || len(rewound.Game.Engagements) != 1 || !rewound.Game.Engagements[0].Active {
		t.Fatalf("rewind should restore pre-activation engagement: phase=%q pending=%#v engagements=%#v", rewound.Game.Phase, rewound.Game.PendingCombatChoice, rewound.Game.Engagements)
	}
	if rewound.Game.CurrentActivation != nil || len(rewound.Game.ActionHistory) != 0 || rewound.Game.RandomRollIndex != 0 {
		t.Fatalf("rewind should restore pre-activation turn state: activation=%#v actions=%d random=%d", rewound.Game.CurrentActivation, len(rewound.Game.ActionHistory), rewound.Game.RandomRollIndex)
	}
}

func TestHTTPCombatCanCompleteGameAndRewind(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	engine := game.NewEngine(43)
	g, err := engine.NewGame(game.Setup{
		Player1Units: []game.UnitSetup{{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1, Stats: game.UnitStats{A: 1, D: 1, CD: 1, H: 1}}},
		Player2Units: []game.UnitSetup{{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1, Stats: game.UnitStats{A: 20, D: 20, CD: 1, H: 20}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	g.Phase = "awaiting_activation"
	g.ActivePlayer = 1
	g.FirstPlayer = 1
	g.Units[0].Placed = true
	g.Units[0].X = 100
	g.Units[0].Y = 100
	g.Units[0].FacingDeg = 0
	g.Units[1].Placed = true
	g.Units[1].X = 100
	g.Units[1].Y = 50
	g.Units[1].FacingDeg = 0
	snap, err := game.Snapshot(g)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SaveGame(g); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveSnapshot(g.ID, -1, snap); err != nil {
		t.Fatal(err)
	}

	srv := New(st, engine).Routes()
	res := request(t, srv, http.MethodPost, "/api/games/"+g.ID+"/activate", `{"playerId":1,"unitId":"u1"}`)
	if res.Code != http.StatusOK {
		t.Fatalf("activate status %d: %s", res.Code, res.Body.String())
	}
	var activated game.APIResponse
	if err := json.Unmarshal(res.Body.Bytes(), &activated); err != nil {
		t.Fatal(err)
	}
	if !containsLegalAction(activated.LegalActions, game.ActionMove) {
		t.Fatalf("legal actions after activate = %v, want move", activated.LegalActions)
	}

	res = request(t, srv, http.MethodPost, "/api/games/"+g.ID+"/actions", `{"playerId":1,"unitId":"u1","type":"move","direction":"forward","distanceMm":25}`)
	if res.Code != http.StatusOK {
		t.Fatalf("combat move status %d: %s", res.Code, res.Body.String())
	}
	var completed game.APIResponse
	if err := json.Unmarshal(res.Body.Bytes(), &completed); err != nil {
		t.Fatal(err)
	}
	if completed.Game.Phase != "complete" || completed.Game.WinnerPlayerID != 2 {
		t.Fatalf("combat should complete with player 2 win: phase=%q winner=%d", completed.Game.Phase, completed.Game.WinnerPlayerID)
	}
	if len(completed.LegalActions) != 0 || len(completed.LegalActionDetails) != 0 {
		t.Fatalf("complete game legal actions = %v details=%v, want none", completed.LegalActions, completed.LegalActionDetails)
	}
	if unitByID(completed.Game, "u1").Placed || !unitByID(completed.Game, "u1").Broken {
		t.Fatalf("losing unit should be removed from the battlefield: %#v", unitByID(completed.Game, "u1"))
	}
	if !strings.Contains(strings.Join(completed.Messages, "\n"), "Player 2 wins.") {
		t.Fatalf("completion response missing winner message: %v", completed.Messages)
	}

	res = request(t, srv, http.MethodPost, "/api/games/"+g.ID+"/actions", `{"playerId":1,"unitId":"u1","type":"skip"}`)
	if res.Code != http.StatusBadRequest {
		t.Fatalf("post-completion action status %d: %s", res.Code, res.Body.String())
	}

	res = request(t, srv, http.MethodPost, "/api/games/"+g.ID+"/rewind", `{"actionIndex":`+itoa(completed.Action.Index)+`}`)
	if res.Code != http.StatusOK {
		t.Fatalf("rewind completed action status %d: %s", res.Code, res.Body.String())
	}
	var rewound game.APIResponse
	if err := json.Unmarshal(res.Body.Bytes(), &rewound); err != nil {
		t.Fatal(err)
	}
	if rewound.Game.Phase == "complete" || rewound.Game.WinnerPlayerID != 0 || unitByID(rewound.Game, "u1").Broken {
		t.Fatalf("rewind should restore the pre-completion activation state: phase=%q winner=%d unit=%#v", rewound.Game.Phase, rewound.Game.WinnerPlayerID, unitByID(rewound.Game, "u1"))
	}
}

func TestListGamesReturnsSummaries(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	srv := New(st, game.NewEngine(1)).Routes()
	empty := request(t, srv, http.MethodGet, "/api/games", "")
	if empty.Code != http.StatusOK || !strings.Contains(empty.Body.String(), `"games":[]`) {
		t.Fatalf("empty game list = %d %s, want explicit games array", empty.Code, empty.Body.String())
	}
	createBody := `{"battlemapId":"forest_wall","player1Units":[{"baseWidthMm":25,"baseDepthMm":25,"count":5,"race":"Elf","stats":{"pts":7}}],"player2Units":[{"baseWidthMm":25,"baseDepthMm":25,"count":5,"race":"Orc","stats":{"pts":9}}]}`
	res := request(t, srv, http.MethodPost, "/api/games", createBody)
	if res.Code != http.StatusCreated {
		t.Fatalf("create status %d: %s", res.Code, res.Body.String())
	}
	var created game.APIResponse
	if err := json.Unmarshal(res.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}

	res = request(t, srv, http.MethodGet, "/api/games", "")
	if res.Code != http.StatusOK {
		t.Fatalf("list status %d: %s", res.Code, res.Body.String())
	}
	var listed game.APIResponse
	if err := json.Unmarshal(res.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed.Games) != 1 {
		t.Fatalf("listed %d games, want 1", len(listed.Games))
	}
	summary := listed.Games[0]
	if summary.ID != created.Game.ID {
		t.Fatalf("summary ID %q, want %q", summary.ID, created.Game.ID)
	}
	if summary.BattlemapID != "forest_wall" || summary.Battlemap == "" {
		t.Fatalf("summary battlemap = (%q, %q), want forest_wall with name", summary.BattlemapID, summary.Battlemap)
	}
	if summary.ActionCount != 0 {
		t.Fatalf("summary action count %d, want 0", summary.ActionCount)
	}
	if summary.SnapshotCount != 1 {
		t.Fatalf("summary snapshot count %d, want 1", summary.SnapshotCount)
	}
	if summary.UpdatedAt == "" {
		t.Fatal("summary missing updated timestamp")
	}
	if summary.CreatedAt == "" {
		t.Fatal("summary missing creation timestamp")
	}
	if summary.Status != "active" {
		t.Fatalf("summary status %q, want active", summary.Status)
	}
	if summary.WinnerPlayerID != 0 {
		t.Fatalf("active summary winner %d, want 0", summary.WinnerPlayerID)
	}
	if summary.Player1Race != "Elf" || summary.Player1Points != 35 {
		t.Fatalf("player 1 summary = (%q, %d), want (Elf, 35)", summary.Player1Race, summary.Player1Points)
	}
	if summary.Player2Race != "Orc" || summary.Player2Points != 45 {
		t.Fatalf("player 2 summary = (%q, %d), want (Orc, 45)", summary.Player2Race, summary.Player2Points)
	}

	unit := firstUnplacedUnitForPlayer(created.Game, created.Game.ActivePlayer)
	x, y := placementPoint(unit.PlayerID)
	res = request(t, srv, http.MethodPost, "/api/games/"+created.Game.ID+"/placements", `{"playerId":`+itoa(unit.PlayerID)+`,"unitId":"`+unit.ID+`","x":`+itoa(x)+`,"y":`+itoa(y)+`}`)
	if res.Code != http.StatusOK {
		t.Fatalf("placement status %d: %s", res.Code, res.Body.String())
	}

	res = request(t, srv, http.MethodGet, "/api/games", "")
	if res.Code != http.StatusOK {
		t.Fatalf("list after placement status %d: %s", res.Code, res.Body.String())
	}
	if err := json.Unmarshal(res.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	summary = listed.Games[0]
	if summary.ActionCount != 1 {
		t.Fatalf("summary action count after placement %d, want 1", summary.ActionCount)
	}
	if summary.SnapshotCount != 2 {
		t.Fatalf("summary snapshot count after placement %d, want 2", summary.SnapshotCount)
	}

	completed, err := st.GetGame(created.Game.ID)
	if err != nil {
		t.Fatal(err)
	}
	completed.WinnerPlayerID = 1
	completed.Phase = "complete"
	if err := st.SaveGame(completed); err != nil {
		t.Fatal(err)
	}
	res = request(t, srv, http.MethodGet, "/api/games", "")
	if res.Code != http.StatusOK {
		t.Fatalf("list completed game status %d: %s", res.Code, res.Body.String())
	}
	if err := json.Unmarshal(res.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if listed.Games[0].Status != "complete" {
		t.Fatalf("completed summary status %q, want complete", listed.Games[0].Status)
	}
	if listed.Games[0].WinnerPlayerID != 1 {
		t.Fatalf("completed summary winner %d, want 1", listed.Games[0].WinnerPlayerID)
	}
}

func TestGetGameStepReturnsSnapshotWithoutRewindingCurrentGame(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	srv := New(st, game.NewEngine(1)).Routes()
	createBody := `{"battlemapId":"old_road","player1Units":[{"baseWidthMm":25,"baseDepthMm":25,"count":5}],"player2Units":[{"baseWidthMm":25,"baseDepthMm":25,"count":5}]}`
	res := request(t, srv, http.MethodPost, "/api/games", createBody)
	if res.Code != http.StatusCreated {
		t.Fatalf("create status %d: %s", res.Code, res.Body.String())
	}
	var created game.APIResponse
	if err := json.Unmarshal(res.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	unit := firstUnplacedUnitForPlayer(created.Game, created.Game.ActivePlayer)
	x, y := placementPoint(unit.PlayerID)
	res = request(t, srv, http.MethodPost, "/api/games/"+created.Game.ID+"/placements", `{"playerId":`+itoa(unit.PlayerID)+`,"unitId":"`+unit.ID+`","x":`+itoa(x)+`,"y":`+itoa(y)+`}`)
	if res.Code != http.StatusOK {
		t.Fatalf("placement status %d: %s", res.Code, res.Body.String())
	}
	var placed game.APIResponse
	if err := json.Unmarshal(res.Body.Bytes(), &placed); err != nil {
		t.Fatal(err)
	}
	if len(placed.Game.ActionHistory) != 1 {
		t.Fatalf("placed action history len = %d, want 1", len(placed.Game.ActionHistory))
	}

	res = request(t, srv, http.MethodGet, "/api/games/"+created.Game.ID+"/steps/0", "")
	if res.Code != http.StatusOK {
		t.Fatalf("step 0 status %d: %s", res.Code, res.Body.String())
	}
	var step0 game.APIResponse
	if err := json.Unmarshal(res.Body.Bytes(), &step0); err != nil {
		t.Fatal(err)
	}
	if len(step0.Game.ActionHistory) != 0 {
		t.Fatalf("step 0 action history len = %d, want 0", len(step0.Game.ActionHistory))
	}
	if !step0.ReadOnly {
		t.Fatal("step 0 response should be read-only")
	}
	if unitByID(step0.Game, unit.ID).Placed {
		t.Fatalf("step 0 should show %s before placement", unit.ID)
	}

	current := getGame(t, srv, created.Game.ID)
	if len(current.ActionHistory) != 1 || !unitByID(current, unit.ID).Placed {
		t.Fatalf("reading step 0 mutated current game: actions=%d unit=%#v", len(current.ActionHistory), unitByID(current, unit.ID))
	}

	res = request(t, srv, http.MethodGet, "/api/games/"+created.Game.ID+"/steps/1", "")
	if res.Code != http.StatusOK {
		t.Fatalf("step 1 status %d: %s", res.Code, res.Body.String())
	}
	var step1 game.APIResponse
	if err := json.Unmarshal(res.Body.Bytes(), &step1); err != nil {
		t.Fatal(err)
	}
	if len(step1.Game.ActionHistory) != 1 || !unitByID(step1.Game, unit.ID).Placed {
		t.Fatalf("step 1 should match current game after one action: actions=%d unit=%#v", len(step1.Game.ActionHistory), unitByID(step1.Game, unit.ID))
	}
	if step1.ReadOnly {
		t.Fatal("current step response should be writable")
	}

	res = request(t, srv, http.MethodGet, "/games/"+created.Game.ID+"/steps/1", "")
	if res.Code != http.StatusOK {
		t.Fatalf("game step page status %d: %s", res.Code, res.Body.String())
	}
	if !strings.Contains(res.Body.String(), "Miniswar") {
		t.Fatalf("game step page did not serve app shell: %s", res.Body.String())
	}
}

func TestForkGameRestoresViewedStepWithoutMutatingSource(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "fork.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	handler := New(st, game.NewEngine(1)).Routes()
	created := decodeAgentResponse(t, rawRequest(handler, http.MethodPost, "/api/games", `{"battlemapId":"old_road","player1":{"baseWidthMm":25,"baseDepthMm":25,"count":5},"player2":{"baseWidthMm":25,"baseDepthMm":25,"count":5}}`), http.StatusCreated)
	source := created.Game
	for range 2 {
		unit := firstUnplacedUnitForPlayer(source, source.ActivePlayer)
		x, y := placementPoint(unit.PlayerID)
		body := fmt.Sprintf(`{"expectedStateVersion":%d,"playerId":%d,"unitId":%q,"x":%d,"y":%d}`, source.StateVersion, unit.PlayerID, unit.ID, x, y)
		placed := decodeAgentResponse(t, rawRequest(handler, http.MethodPost, "/api/games/"+source.ID+"/placements", body), http.StatusOK)
		source = placed.Game
	}

	historical := decodeAgentResponse(t, rawRequest(handler, http.MethodGet, "/api/games/"+source.ID+"/steps/1", ""), http.StatusOK)
	if !historical.ReadOnly || historical.Game.ID != source.ID || historical.Game.ParentGameID != "" || historical.Game.ForkStep != 0 {
		t.Fatalf("historical branch identity = readOnly %v game %#v", historical.ReadOnly, historical.Game)
	}
	if historical.StateVersion != source.StateVersion || historical.CurrentStep != 2 || historical.ViewStep != 1 {
		t.Fatalf("historical coordinates = version %d current %d view %d, want %d/2/1", historical.StateVersion, historical.CurrentStep, historical.ViewStep, source.StateVersion)
	}
	if historical.Game.StateVersion != source.StateVersion-1 {
		t.Fatalf("historical game version = %d, want exact viewed version %d", historical.Game.StateVersion, source.StateVersion-1)
	}
	if len(historical.Game.ActionHistory) != 1 || len(historical.Timeline) != 2 {
		t.Fatalf("historical histories = game %d timeline %d, want 1/2", len(historical.Game.ActionHistory), len(historical.Timeline))
	}

	forkBody := fmt.Sprintf(`{"expectedStateVersion":%d,"playerId":1,"step":1}`, source.StateVersion)
	requested := decodeAgentResponse(t, rawRequest(handler, http.MethodPost, "/api/games/"+source.ID+"/fork", forkBody), http.StatusAccepted)
	if requested.Game.PendingForkRequest == nil || requested.Game.PendingChoice == nil || requested.Game.PendingChoice.PlayerID != 2 {
		t.Fatalf("fork request state = %#v", requested.Game)
	}
	if decisionJSON := string(mustJSON(t, requested.Decision)); strings.Contains(decisionJSON, `"unitId":""`) {
		t.Fatalf("unit-less fork decision emitted an invalid empty unitId: %s", decisionJSON)
	}
	decisionBody := fmt.Sprintf(`{"expectedStateVersion":%d,"playerId":2,"type":"resolve_choice","choice":"accept"}`, requested.StateVersion)
	forkRecorder := rawRequest(handler, http.MethodPost, "/api/games/"+source.ID+"/actions", decisionBody)
	forked := decodeAgentResponse(t, forkRecorder, http.StatusCreated)
	if forked.Game.ID == source.ID || forked.Game.ParentGameID != source.ID || forked.Game.ForkStep != 1 {
		t.Fatalf("fork identity = %#v, source %q", forked.Game, source.ID)
	}
	if got := forkRecorder.Header().Get("Location"); got != "/api/games/"+forked.Game.ID {
		t.Fatalf("fork Location = %q", got)
	}
	if forked.StateVersion != source.StateVersion+2 || forked.Game.StateVersion != source.StateVersion+2 {
		t.Fatalf("fork versions = response %d game %d, want %d", forked.StateVersion, forked.Game.StateVersion, source.StateVersion+2)
	}
	if forked.CurrentStep != 1 || forked.ViewStep != 1 || len(forked.Timeline) != 0 || len(forked.Game.ActionHistory) != 1 {
		t.Fatalf("fork history coordinates = current %d view %d timeline %d game %d", forked.CurrentStep, forked.ViewStep, len(forked.Timeline), len(forked.Game.ActionHistory))
	}
	if len(forked.Messages) != 1 || !strings.Contains(forked.Messages[0], source.ID) {
		t.Fatalf("fork origin feedback = %#v", forked.Messages)
	}

	sourceAfterFork := decodeAgentResponse(t, rawRequest(handler, http.MethodGet, "/api/games/"+source.ID+"/steps/4", ""), http.StatusOK)
	if sourceAfterFork.StateVersion != source.StateVersion+2 || len(sourceAfterFork.Game.ActionHistory) != 4 || sourceAfterFork.Game.ParentGameID != "" || sourceAfterFork.Game.PendingChoice != nil {
		t.Fatalf("fork mutated source = version %d history %d parent %q", sourceAfterFork.StateVersion, len(sourceAfterFork.Game.ActionHistory), sourceAfterFork.Game.ParentGameID)
	}
	if sourceAfterFork.Game.SelectedGameID != forked.Game.ID {
		t.Fatalf("source selected game = %q, want %q", sourceAfterFork.Game.SelectedGameID, forked.Game.ID)
	}
	if forked.Game.SelectedGameID != "" {
		t.Fatalf("fork inherited selected game %q", forked.Game.SelectedGameID)
	}
	redirected := rawRequest(handler, http.MethodGet, "/api/games/"+source.ID, "")
	if redirected.Code != http.StatusTemporaryRedirect || redirected.Header().Get("Location") != "/api/games/"+forked.Game.ID {
		t.Fatalf("source redirect = status %d location %q", redirected.Code, redirected.Header().Get("Location"))
	}
	redirectedAction := rawRequest(handler, http.MethodPost, "/api/games/"+source.ID+"/actions", `{}`)
	if redirectedAction.Code != http.StatusTemporaryRedirect || redirectedAction.Header().Get("Location") != "/api/games/"+forked.Game.ID+"/actions" {
		t.Fatalf("source action redirect = status %d location %q", redirectedAction.Code, redirectedAction.Header().Get("Location"))
	}
	sourceStep := decodeAgentResponse(t, rawRequest(handler, http.MethodGet, fmt.Sprintf("/api/games/%s/steps/%d", source.ID, sourceAfterFork.CurrentStep), ""), http.StatusOK)
	if !sourceStep.ReadOnly {
		t.Fatal("selected source current step must remain read-only")
	}
	sourceHistory := decodeAgentResponse(t, rawRequest(handler, http.MethodGet, "/api/games/"+source.ID+"/steps/1", ""), http.StatusOK)
	if !sourceHistory.ReadOnly || sourceHistory.Game.SelectedGameID != forked.Game.ID {
		t.Fatalf("selected source history = readOnly %v selected %q", sourceHistory.ReadOnly, sourceHistory.Game.SelectedGameID)
	}
	childCurrent := getAgentState(t, handler, forked.Game.ID)
	if childCurrent.Game.ParentGameID != source.ID || childCurrent.Game.ForkStep != 1 || childCurrent.CurrentStep != 1 || childCurrent.ViewStep != 1 || len(childCurrent.Timeline) != 0 {
		t.Fatalf("child current response = %#v", childCurrent)
	}
	originAtTip := decodeAgentResponse(t, rawRequest(handler, http.MethodGet, "/api/games/"+forked.Game.ID+"/fork-origin", ""), http.StatusOK)
	if !originAtTip.ReadOnly || originAtTip.ViewStep != childCurrent.ViewStep {
		t.Fatalf("fork origin at branch tip = %#v", originAtTip)
	}
	listed := decodeAgentResponse(t, rawRequest(handler, http.MethodGet, "/api/games", ""), http.StatusOK)
	var childSummary *game.GameSummary
	for index := range listed.Games {
		if listed.Games[index].ID == forked.Game.ID {
			childSummary = &listed.Games[index]
			break
		}
	}
	if childSummary == nil || childSummary.ParentGameID != source.ID || childSummary.ForkStep != 1 {
		t.Fatalf("fork summary = %#v", childSummary)
	}

	sourceAfter := sourceAfterFork.Game
	rewindBody := fmt.Sprintf(`{"expectedStateVersion":%d,"actionIndex":0}`, sourceAfter.StateVersion)
	adminToken := handler.(interface{ AdminToken() string }).AdminToken()
	rewound := decodeAgentResponse(t, bearerRequest(handler, http.MethodPost, "/api/games/"+source.ID+"/rewind", rewindBody, adminToken), http.StatusOK)
	if rewound.Game.SelectedGameID != forked.Game.ID {
		t.Fatalf("rewind changed selected game to %q, want %q", rewound.Game.SelectedGameID, forked.Game.ID)
	}
	childRewindBody := fmt.Sprintf(`{"expectedStateVersion":%d,"actionIndex":-1}`, forked.StateVersion)
	deepRewind := decodeAgentResponse(t, bearerRequest(handler, http.MethodPost, "/api/games/"+forked.Game.ID+"/rewind", childRewindBody, adminToken), http.StatusOK)
	if deepRewind.CurrentStep != 0 {
		t.Fatalf("child rewind current step = %d, want 0", deepRewind.CurrentStep)
	}
	numericOrigin := rawRequest(handler, http.MethodGet, "/api/games/"+forked.Game.ID+"/steps/1", "")
	if numericOrigin.Code != http.StatusNotFound {
		t.Fatalf("rewound child numeric step = %d, want 404", numericOrigin.Code)
	}
	origin := decodeAgentResponse(t, rawRequest(handler, http.MethodGet, "/api/games/"+forked.Game.ID+"/fork-origin", ""), http.StatusOK)
	if origin.Game.ID != forked.Game.ID || origin.Game.ParentGameID != source.ID || origin.ViewStep != 1 || origin.CurrentStep != 0 || !origin.ReadOnly {
		t.Fatalf("immutable fork origin = %#v", origin)
	}
	originPage := rawRequest(handler, http.MethodGet, "/games/"+forked.Game.ID+"/fork-origin", "")
	if originPage.Code != http.StatusOK || !strings.Contains(originPage.Body.String(), "Miniswar") {
		t.Fatalf("fork origin page = %d: %s", originPage.Code, originPage.Body.String())
	}
}

func TestDocumentedErrorResponseOmitsGameCoordinates(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "errors.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	response := rawRequest(New(st, game.NewEngine(1)).Routes(), http.MethodGet, "/api/games/missing", "")
	if response.Code != http.StatusNotFound {
		t.Fatalf("status = %d: %s", response.Code, response.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"currentStep", "viewStep"} {
		if _, exists := body[field]; exists {
			t.Fatalf("error response unexpectedly includes %s: %s", field, response.Body.String())
		}
	}
}

func TestDeclinedForkPreservesActiveTurn(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "declined-fork.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	handler := New(st, game.NewEngine(1)).Routes()
	created := decodeAgentResponse(t, rawRequest(handler, http.MethodPost, "/api/games", `{"battlemapId":"old_road","player1":{"baseWidthMm":25,"baseDepthMm":25,"count":1},"player2":{"baseWidthMm":25,"baseDepthMm":25,"count":1}}`), http.StatusCreated)
	current := created
	for range 2 {
		unit := firstUnplacedUnitForPlayer(current.Game, current.Game.ActivePlayer)
		x, y := placementPoint(unit.PlayerID)
		body := fmt.Sprintf(`{"expectedStateVersion":%d,"playerId":%d,"unitId":%q,"x":%d,"y":%d}`, current.StateVersion, unit.PlayerID, unit.ID, x, y)
		current = decodeAgentResponse(t, rawRequest(handler, http.MethodPost, "/api/games/"+current.Game.ID+"/placements", body), http.StatusOK)
	}
	activePlayer := current.Game.ActivePlayer
	activeUnit := current.Game.Units[activePlayer-1]
	activationBody := fmt.Sprintf(`{"expectedStateVersion":%d,"playerId":%d,"unitId":%q}`, current.StateVersion, activePlayer, activeUnit.ID)
	active := decodeAgentResponse(t, rawRequest(handler, http.MethodPost, "/api/games/"+current.Game.ID+"/activate", activationBody), http.StatusOK)
	requesterPlayerID := 3 - activePlayer
	requestBody := fmt.Sprintf(`{"expectedStateVersion":%d,"playerId":%d,"step":0}`, active.StateVersion, requesterPlayerID)
	requested := decodeAgentResponse(t, rawRequest(handler, http.MethodPost, "/api/games/"+created.Game.ID+"/fork", requestBody), http.StatusAccepted)
	decisionBody := fmt.Sprintf(`{"expectedStateVersion":%d,"playerId":%d,"type":"resolve_choice","choice":"decline"}`, requested.StateVersion, activePlayer)
	declined := decodeAgentResponse(t, rawRequest(handler, http.MethodPost, "/api/games/"+created.Game.ID+"/actions", decisionBody), http.StatusOK)
	if declined.Game.ID != created.Game.ID || declined.Game.ActivePlayer != activePlayer || declined.Game.PendingChoice != nil || declined.Game.PendingForkRequest != nil {
		t.Fatalf("declined fork state = %#v", declined.Game)
	}
	if declined.Game.Phase != active.Game.Phase || !reflect.DeepEqual(declined.Game.CurrentActivation, active.Game.CurrentActivation) {
		t.Fatalf("declined fork changed active turn from phase %q activation %#v to phase %q activation %#v", active.Game.Phase, active.Game.CurrentActivation, declined.Game.Phase, declined.Game.CurrentActivation)
	}
}

func TestTenUnitsPerSideCanCompleteRoundAndRewind(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	srv := New(st, game.NewEngine(1)).Routes()
	createBody := `{"battlemapId":"old_road","player1Units":` + unitSetupsJSON(10) + `,"player2Units":` + unitSetupsJSON(10) + `}`
	res := request(t, srv, http.MethodPost, "/api/games", createBody)
	if res.Code != http.StatusCreated {
		t.Fatalf("create status %d: %s", res.Code, res.Body.String())
	}
	var created game.APIResponse
	if err := json.Unmarshal(res.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	g := created.Game
	if len(g.Units) != 20 {
		t.Fatalf("created %d units, want 20", len(g.Units))
	}

	for g.Phase == "setup" {
		unit := firstUnplacedUnitForPlayer(g, g.ActivePlayer)
		x, y := manyUnitPlacementPoint(unit.PlayerID, unit.ID)
		facing := 0
		if unit.PlayerID == 2 {
			facing = 180
		}
		res = request(t, srv, http.MethodPost, "/api/games/"+g.ID+"/placements", `{"playerId":`+itoa(unit.PlayerID)+`,"unitId":"`+unit.ID+`","x":`+itoa(x)+`,"y":`+itoa(y)+`,"facingDeg":`+itoa(facing)+`}`)
		if res.Code != http.StatusOK {
			t.Fatalf("placement for %s status %d: %s", unit.ID, res.Code, res.Body.String())
		}
		var placed game.APIResponse
		if err := json.Unmarshal(res.Body.Bytes(), &placed); err != nil {
			t.Fatal(err)
		}
		g = placed.Game
	}
	if g.Phase != "awaiting_activation" || len(g.ActionHistory) != 20 {
		t.Fatalf("after setup phase=%q actions=%d, want awaiting_activation with 20 placements", g.Phase, len(g.ActionHistory))
	}

	startingPlayer := g.ActivePlayer
	var firstActivationIndex int
	activations := 0
	for g.Round == 1 {
		unit, ok := firstUnactivatedUnitForPlayerThisRound(g, g.ActivePlayer)
		if !ok {
			t.Fatalf("player %d has no unit to activate in round %d: actions=%d", g.ActivePlayer, g.Round, len(g.ActionHistory))
		}
		res = request(t, srv, http.MethodPost, "/api/games/"+g.ID+"/activate", `{"playerId":`+itoa(g.ActivePlayer)+`,"unitId":"`+unit.ID+`"}`)
		if res.Code != http.StatusOK {
			t.Fatalf("activate %s status %d: %s", unit.ID, res.Code, res.Body.String())
		}
		var activated game.APIResponse
		if err := json.Unmarshal(res.Body.Bytes(), &activated); err != nil {
			t.Fatal(err)
		}
		if activations == 0 {
			firstActivationIndex = activated.Action.Index
		}
		if !containsLegalAction(activated.LegalActions, game.ActionSkip) {
			t.Fatalf("legal actions after activating %s = %v, want skip", unit.ID, activated.LegalActions)
		}
		res = request(t, srv, http.MethodPost, "/api/games/"+g.ID+"/actions", `{"playerId":`+itoa(unit.PlayerID)+`,"unitId":"`+unit.ID+`","type":"skip"}`)
		if res.Code != http.StatusOK {
			t.Fatalf("skip %s status %d: %s", unit.ID, res.Code, res.Body.String())
		}
		var skipped game.APIResponse
		if err := json.Unmarshal(res.Body.Bytes(), &skipped); err != nil {
			t.Fatal(err)
		}
		g = skipped.Game
		activations++
		if activations > 20 {
			t.Fatalf("round 1 did not complete after 20 activations: round=%d active=%d actions=%d", g.Round, g.ActivePlayer, len(g.ActionHistory))
		}
	}
	if activations != 20 || g.Round != 2 || g.Phase != "awaiting_activation" || g.ActivePlayer != startingPlayer {
		t.Fatalf("after round 1 activations=%d round=%d phase=%q active=%d, want 20 round 2 awaiting player %d", activations, g.Round, g.Phase, g.ActivePlayer, startingPlayer)
	}

	res = request(t, srv, http.MethodPost, "/api/games/"+g.ID+"/rewind", `{"actionIndex":`+itoa(firstActivationIndex)+`}`)
	if res.Code != http.StatusOK {
		t.Fatalf("rewind status %d: %s", res.Code, res.Body.String())
	}
	var rewound game.APIResponse
	if err := json.Unmarshal(res.Body.Bytes(), &rewound); err != nil {
		t.Fatal(err)
	}
	if rewound.Game.Round != 1 || rewound.Game.Phase != "awaiting_activation" || len(rewound.Game.ActionHistory) != 20 || rewound.Game.CurrentActivation != nil {
		t.Fatalf("rewound game round=%d phase=%q actions=%d activation=%#v, want post-setup state", rewound.Game.Round, rewound.Game.Phase, len(rewound.Game.ActionHistory), rewound.Game.CurrentActivation)
	}
}

func TestBattlemapHTTPCRUDAndValidation(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	srv := New(st, game.NewEngine(1)).Routes()
	res := request(t, srv, http.MethodGet, "/api/battlemaps", "")
	if res.Code != http.StatusOK {
		t.Fatalf("list status %d: %s", res.Code, res.Body.String())
	}
	var listed struct {
		OK         bool             `json:"ok"`
		Battlemaps []game.Battlemap `json:"battlemaps"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed.Battlemaps) < 2 {
		t.Fatalf("listed battlemaps = %d, want seeded maps", len(listed.Battlemaps))
	}

	body := `{"name":"Big Field","widthMm":1200,"heightMm":800,"terrains":[{"id":"rough-1","type":"rough","label":"rough","shape":"rect","x":100,"y":100,"width":200,"height":100}]}`
	res = request(t, srv, http.MethodPost, "/api/battlemaps", body)
	if res.Code != http.StatusCreated {
		t.Fatalf("create status %d: %s", res.Code, res.Body.String())
	}
	var created struct {
		OK        bool           `json:"ok"`
		Battlemap game.Battlemap `json:"battlemap"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Battlemap.ID == "" || created.Battlemap.WidthMM != 1200 || len(created.Battlemap.Terrains) != 1 {
		t.Fatalf("created battlemap = %#v", created.Battlemap)
	}

	updateBody := `{"name":"Bigger Field","widthMm":1400,"heightMm":900,"terrains":[{"id":"wall-1","type":"impassable","label":"wall","shape":"rect","x":300,"y":100,"width":40,"height":300}]}`
	res = request(t, srv, http.MethodPatch, "/api/battlemaps/"+created.Battlemap.ID, updateBody)
	if res.Code != http.StatusOK {
		t.Fatalf("update status %d: %s", res.Code, res.Body.String())
	}
	var updated struct {
		Battlemap game.Battlemap `json:"battlemap"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &updated); err != nil {
		t.Fatal(err)
	}
	if updated.Battlemap.Name != "Bigger Field" || updated.Battlemap.Terrains[0].Type != game.TerrainImpassable {
		t.Fatalf("updated battlemap = %#v", updated.Battlemap)
	}

	res = request(t, srv, http.MethodPatch, "/api/battlemaps/"+created.Battlemap.ID, `{"name":"Renamed Field"}`)
	if res.Code != http.StatusOK {
		t.Fatalf("partial update status %d: %s", res.Code, res.Body.String())
	}
	var partiallyUpdated struct {
		Battlemap game.Battlemap `json:"battlemap"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &partiallyUpdated); err != nil {
		t.Fatal(err)
	}
	if partiallyUpdated.Battlemap.Name != "Renamed Field" || partiallyUpdated.Battlemap.WidthMM != 1400 || partiallyUpdated.Battlemap.HeightMM != 900 || len(partiallyUpdated.Battlemap.Terrains) != 1 {
		t.Fatalf("partial update reset battlemap geometry: %#v", partiallyUpdated.Battlemap)
	}

	res = request(t, srv, http.MethodPost, "/api/battlemaps", `{"name":"Bad","widthMm":100,"heightMm":100,"terrains":[{"id":"bad","type":"rough","shape":"rect","x":90,"y":90,"width":20,"height":20}]}`)
	if res.Code != http.StatusBadRequest {
		t.Fatalf("invalid create status %d: %s", res.Code, res.Body.String())
	}

	res = request(t, srv, http.MethodDelete, "/api/battlemaps/"+created.Battlemap.ID, "")
	if res.Code != http.StatusOK {
		t.Fatalf("delete status %d: %s", res.Code, res.Body.String())
	}
	res = request(t, srv, http.MethodGet, "/api/battlemaps/"+created.Battlemap.ID, "")
	if res.Code != http.StatusNotFound {
		t.Fatalf("get deleted status %d: %s", res.Code, res.Body.String())
	}

	res = request(t, srv, http.MethodDelete, "/api/battlemaps/old_road", "")
	if res.Code != http.StatusBadRequest {
		t.Fatalf("delete built-in status %d: %s", res.Code, res.Body.String())
	}
}

func TestBattlemapJSONExportImportRoundTrip(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	source, err := st.CreateBattlemap(game.Battlemap{
		Name:     `River "Crossing"/..`,
		WidthMM:  1325,
		HeightMM: 875,
		Terrains: []game.TerrainZone{{
			ID:     "ford-1",
			Type:   game.TerrainWater,
			Label:  "Shallow Ford",
			Shape:  "rect",
			X:      125,
			Y:      240,
			Width:  350,
			Height: 90,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}

	srv := New(st, game.NewEngine(1)).Routes()
	res := request(t, srv, http.MethodGet, "/api/battlemaps/"+source.ID+"/export", "")
	if res.Code != http.StatusOK {
		t.Fatalf("export status %d: %s", res.Code, res.Body.String())
	}
	if got := res.Header().Get("Content-Disposition"); got != `attachment; filename="River-Crossing.json"` {
		t.Fatalf("Content-Disposition = %q", got)
	}
	exportBody := res.Body.String()
	var exported store.BattlemapFile
	if err := json.Unmarshal([]byte(exportBody), &exported); err != nil {
		t.Fatal(err)
	}
	if exported.Format != store.BattlemapFileFormat || exported.Version != store.BattlemapFileVersion ||
		exported.Name != source.Name || exported.WidthMM != source.WidthMM || exported.HeightMM != source.HeightMM ||
		!reflect.DeepEqual(exported.Terrains, source.Terrains) {
		t.Fatalf("exported battlemap = %#v", exported)
	}
	var rawExport map[string]json.RawMessage
	if err := json.Unmarshal([]byte(exportBody), &rawExport); err != nil {
		t.Fatal(err)
	}
	if _, ok := rawExport["id"]; ok {
		t.Fatalf("portable battlemap contains internal id: %s", exportBody)
	}
	if _, ok := rawExport["isBuiltin"]; ok {
		t.Fatalf("portable battlemap contains built-in status: %s", exportBody)
	}

	res = request(t, srv, http.MethodPost, "/api/battlemaps/validate", exportBody)
	if res.Code != http.StatusOK {
		t.Fatalf("validation status %d: %s", res.Code, res.Body.String())
	}

	res = request(t, srv, http.MethodPost, "/api/battlemaps/import", exportBody)
	if res.Code != http.StatusCreated {
		t.Fatalf("import status %d: %s", res.Code, res.Body.String())
	}
	var importedResponse struct {
		OK        bool           `json:"ok"`
		Battlemap game.Battlemap `json:"battlemap"`
		Messages  []string       `json:"messages"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &importedResponse); err != nil {
		t.Fatal(err)
	}
	imported := importedResponse.Battlemap
	if !importedResponse.OK || !slices.Equal(importedResponse.Messages, []string{"Battlemap imported."}) {
		t.Fatalf("import response = %#v", importedResponse)
	}
	if imported.ID == "" || imported.ID == source.ID || imported.IsBuiltin ||
		imported.Name != source.Name || imported.WidthMM != source.WidthMM || imported.HeightMM != source.HeightMM ||
		!reflect.DeepEqual(imported.Terrains, source.Terrains) {
		t.Fatalf("imported battlemap = %#v, source = %#v", imported, source)
	}

	res = request(t, srv, http.MethodGet, "/api/battlemaps/"+imported.ID+"/export", "")
	if res.Code != http.StatusOK {
		t.Fatalf("re-export status %d: %s", res.Code, res.Body.String())
	}
	var reexported store.BattlemapFile
	if err := json.Unmarshal(res.Body.Bytes(), &reexported); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(reexported, exported) {
		t.Fatalf("re-exported battlemap = %#v, want %#v", reexported, exported)
	}

	badFormat := exported
	badFormat.Format = "not-a-miniswar-battlemap"
	badVersion := exported
	badVersion.Version++
	badFormatBody, err := json.Marshal(badFormat)
	if err != nil {
		t.Fatal(err)
	}
	badVersionBody, err := json.Marshal(badVersion)
	if err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"bad format":         string(badFormatBody),
		"bad version":        string(badVersionBody),
		"missing dimensions": `{"format":"miniswar-battlemap","version":1,"name":"Bad","terrains":[]}`,
		"null terrains":      `{"format":"miniswar-battlemap","version":1,"name":"Bad","widthMm":100,"heightMm":100,"terrains":null}`,
		"missing terrains":   `{"format":"miniswar-battlemap","version":1,"name":"Bad","widthMm":100,"heightMm":100}`,
	} {
		t.Run(name, func(t *testing.T) {
			res = request(t, srv, http.MethodPost, "/api/battlemaps/validate", body)
			if res.Code != http.StatusBadRequest {
				t.Fatalf("invalid validation status %d: %s", res.Code, res.Body.String())
			}
			res = request(t, srv, http.MethodPost, "/api/battlemaps/import", body)
			if res.Code != http.StatusBadRequest {
				t.Fatalf("invalid import status %d: %s", res.Code, res.Body.String())
			}
		})
	}
}

func TestCreateGameCopiesSavedBattlemap(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	battlemap, err := st.CreateBattlemap(game.Battlemap{
		Name:     "Wide Field",
		WidthMM:  1200,
		HeightMM: 520,
		Terrains: []game.TerrainZone{{
			ID:     "rough-1",
			Type:   game.TerrainRough,
			Label:  "rough",
			Shape:  "rect",
			X:      100,
			Y:      100,
			Width:  100,
			Height: 100,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}

	srv := New(st, game.NewEngine(1)).Routes()
	createBody := `{"battlemapId":"` + battlemap.ID + `","player1Units":[{"baseWidthMm":25,"baseDepthMm":25,"count":5}],"player2Units":[{"baseWidthMm":25,"baseDepthMm":25,"count":5}]}`
	res := request(t, srv, http.MethodPost, "/api/games", createBody)
	if res.Code != http.StatusCreated {
		t.Fatalf("create status %d: %s", res.Code, res.Body.String())
	}
	var created game.APIResponse
	if err := json.Unmarshal(res.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Game.Battlemap.ID != battlemap.ID || created.Game.Battlemap.WidthMM != 1200 || len(created.Game.Battlemap.Terrains) != 1 {
		t.Fatalf("game copied battlemap = %#v", created.Game.Battlemap)
	}

	if _, err := st.UpdateBattlemap(battlemap.ID, game.Battlemap{Name: "Changed", WidthMM: 1400, HeightMM: 520}); err != nil {
		t.Fatal(err)
	}
	reloaded := getGame(t, srv, created.Game.ID)
	if reloaded.Battlemap.Name != "Wide Field" || reloaded.Battlemap.WidthMM != 1200 || len(reloaded.Battlemap.Terrains) != 1 {
		t.Fatalf("game battlemap mutated after library edit: %#v", reloaded.Battlemap)
	}

	res = request(t, srv, http.MethodPost, "/api/games/"+created.Game.ID+"/rewind", `{"actionIndex":-1}`)
	if res.Code != http.StatusOK {
		t.Fatalf("rewind status %d: %s", res.Code, res.Body.String())
	}
	var rewound game.APIResponse
	if err := json.Unmarshal(res.Body.Bytes(), &rewound); err != nil {
		t.Fatal(err)
	}
	if rewound.Game.Battlemap.Name != "Wide Field" || rewound.Game.Battlemap.WidthMM != 1200 {
		t.Fatalf("rewind did not restore copied battlemap: %#v", rewound.Game.Battlemap)
	}
}

func TestCreateGameFromSavedArmies(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	units, err := st.CatalogUnits("Dwarf", "")
	if err != nil {
		t.Fatal(err)
	}
	tpl1, err := st.CreateArmyTemplate("P1 Template", 100)
	if err != nil {
		t.Fatal(err)
	}
	tpl1, err = st.AddTemplateUnit(tpl1.ID, units[0].ID, "P1 Moniker", 1)
	if err != nil {
		t.Fatal(err)
	}
	p1, err := st.CreateArmyFromTemplate(tpl1.ID, "P1 Army")
	if err != nil {
		t.Fatal(err)
	}

	tpl2, err := st.CreateArmyTemplate("P2 Template", 100)
	if err != nil {
		t.Fatal(err)
	}
	tpl2, err = st.AddTemplateUnit(tpl2.ID, units[1].ID, "P2 Moniker", 1)
	if err != nil {
		t.Fatal(err)
	}
	p2, err := st.CreateArmyFromTemplate(tpl2.ID, "P2 Army")
	if err != nil {
		t.Fatal(err)
	}

	srv := New(st, game.NewEngine(1)).Routes()
	body := `{"battlemapId":"old_road","player1ArmyId":"` + p1.ID + `","player2ArmyId":"` + p2.ID + `"}`
	res := request(t, srv, http.MethodPost, "/api/games", body)
	if res.Code != http.StatusCreated {
		t.Fatalf("create status %d: %s", res.Code, res.Body.String())
	}
	var created game.APIResponse
	if err := json.Unmarshal(res.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if len(created.Game.Units) != 2 {
		t.Fatalf("game units = %d, want 2", len(created.Game.Units))
	}
	p1Unit := firstUnitForPlayer(created.Game, 1)
	if p1Unit.Name != "P1 Moniker" || p1Unit.ArmyID != p1.ID || p1Unit.ArmyUnitID != p1.Units[0].ID || p1Unit.CatalogUnitID != units[0].ID {
		t.Fatalf("player 1 unit missing roster identity: %#v", p1Unit)
	}
	if p1Unit.MaxHealth != units[0].H || p1Unit.CurrentHealth != units[0].H || p1Unit.Stats.Pts != units[0].Pts {
		t.Fatalf("player 1 unit missing health/stats: %#v", p1Unit)
	}
}

func TestCreateGameFromSavedArmiesReportsBadRosterReferences(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	emptyArmy, err := st.CreateArmy("Empty Army", 100)
	if err != nil {
		t.Fatal(err)
	}

	srv := New(st, game.NewEngine(1)).Routes()
	assertJSONError(t, request(t, srv, http.MethodPost, "/api/games", `{"player1ArmyId":"missing-army","player2":{"baseWidthMm":25,"baseDepthMm":25,"count":5}}`), http.StatusBadRequest, `army "missing-army" not found`)
	assertJSONError(t, request(t, srv, http.MethodPost, "/api/games", `{"player1ArmyId":"`+emptyArmy.ID+`","player2":{"baseWidthMm":25,"baseDepthMm":25,"count":5}}`), http.StatusBadRequest, `army "`+emptyArmy.ID+`" has no units`)
}

func TestPatchArmyTemplateMetadataPreservesOmittedFields(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	tpl, err := st.CreateArmyTemplate("Template", 100)
	if err != nil {
		t.Fatal(err)
	}

	srv := New(st, game.NewEngine(1)).Routes()
	res := request(t, srv, http.MethodPatch, "/api/army-templates/"+tpl.ID, `{"name":"Skirmish"}`)
	if res.Code != http.StatusOK {
		t.Fatalf("patch status %d: %s", res.Code, res.Body.String())
	}
	var patched struct {
		Template store.ArmyTemplate `json:"template"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &patched); err != nil {
		t.Fatal(err)
	}
	if patched.Template.Name != "Skirmish" || patched.Template.TargetPoints != 100 {
		t.Fatalf("patched template = %#v, want changed name and preserved target points", patched.Template)
	}

	res = request(t, srv, http.MethodPatch, "/api/army-templates/"+tpl.ID, `{"targetPoints":75}`)
	if res.Code != http.StatusOK {
		t.Fatalf("patch status %d: %s", res.Code, res.Body.String())
	}
	if err := json.Unmarshal(res.Body.Bytes(), &patched); err != nil {
		t.Fatal(err)
	}
	if patched.Template.Name != "Skirmish" || patched.Template.TargetPoints != 75 {
		t.Fatalf("patched template = %#v, want preserved name and changed target points", patched.Template)
	}
}

func TestArmyTemplateJSONExportImportRoundTrip(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	parentCatalog := serverCatalogUnitNamed(t, st, "Dwarf", "Dwarf Warrior")
	championCatalog := serverCatalogUnitNamed(t, st, "Dwarf", "Dwarf Champion")
	template, err := st.CreateArmyTemplate("Dwarf Patrol", 200)
	if err != nil {
		t.Fatal(err)
	}
	template, err = st.AddTemplateUnit(template.ID, parentCatalog.ID, "Iron Guard", 4)
	if err != nil {
		t.Fatal(err)
	}
	template, err = st.AddTemplateUnit(template.ID, championCatalog.ID, "Thane", 1)
	if err != nil {
		t.Fatal(err)
	}
	parentID := template.Units[0].ID
	template, err = st.UpdateTemplateUnitAttached(template.ID, template.Units[1].ID, "Thane", 1, &parentID)
	if err != nil {
		t.Fatal(err)
	}

	srv := New(st, game.NewEngine(1)).Routes()
	res := request(t, srv, http.MethodGet, "/api/army-templates/"+template.ID+"/export", "")
	if res.Code != http.StatusOK {
		t.Fatalf("export status %d: %s", res.Code, res.Body.String())
	}
	if got := res.Header().Get("Content-Disposition"); got != `attachment; filename="Dwarf-Patrol.json"` {
		t.Fatalf("Content-Disposition = %q", got)
	}
	var exported store.ArmyTemplateFile
	if err := json.Unmarshal(res.Body.Bytes(), &exported); err != nil {
		t.Fatal(err)
	}
	if exported.Format != store.ArmyTemplateFileFormat || exported.Version != store.ArmyTemplateFileVersion ||
		exported.Name != template.Name || exported.TargetPoints != template.TargetPoints || len(exported.Units) != 2 {
		t.Fatalf("exported template = %#v", exported)
	}
	if exported.Units[0].Ref != "unit-1" || exported.Units[1].Ref != "unit-2" ||
		exported.Units[1].AttachedToRef == nil || *exported.Units[1].AttachedToRef != exported.Units[0].Ref {
		t.Fatalf("exported unit references = %#v", exported.Units)
	}

	res = request(t, srv, http.MethodPost, "/api/army-templates/import", res.Body.String())
	if res.Code != http.StatusCreated {
		t.Fatalf("import status %d: %s", res.Code, res.Body.String())
	}
	var importedResponse struct {
		Template store.ArmyTemplate `json:"template"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &importedResponse); err != nil {
		t.Fatal(err)
	}
	imported := importedResponse.Template
	if imported.ID == template.ID || imported.Name != template.Name || imported.TargetPoints != template.TargetPoints || len(imported.Units) != 2 {
		t.Fatalf("imported template = %#v", imported)
	}
	if imported.Units[0].DefaultMoniker != "Iron Guard" || imported.Units[1].DefaultMoniker != "Thane" ||
		imported.Units[1].AttachedToUnitID == nil || *imported.Units[1].AttachedToUnitID != imported.Units[0].ID {
		t.Fatalf("imported units = %#v", imported.Units)
	}

	res = request(t, srv, http.MethodGet, "/api/army-templates/"+imported.ID+"/export", "")
	if res.Code != http.StatusOK {
		t.Fatalf("re-export status %d: %s", res.Code, res.Body.String())
	}
	var reexported store.ArmyTemplateFile
	if err := json.Unmarshal(res.Body.Bytes(), &reexported); err != nil {
		t.Fatal(err)
	}
	wantJSON, err := json.Marshal(exported)
	if err != nil {
		t.Fatal(err)
	}
	gotJSON, err := json.Marshal(reexported)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotJSON, wantJSON) {
		t.Fatalf("re-exported JSON = %s, want %s", gotJSON, wantJSON)
	}
}

func TestArmyTemplateJSONImportRejectsInvalidFileAtomically(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	srv := New(st, game.NewEngine(1)).Routes()
	body := `{"format":"miniswar-army-template","version":1,"name":"Broken","targetPoints":100,"units":[{"ref":"unit-1","catalogUnitId":"missing-catalog-unit","defaultMoniker":"Missing","miniCount":1}]}`
	res := request(t, srv, http.MethodPost, "/api/army-templates/import", body)
	if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), "missing-catalog-unit") {
		t.Fatalf("invalid import status %d: %s", res.Code, res.Body.String())
	}
	templates, err := st.ListArmyTemplates()
	if err != nil {
		t.Fatal(err)
	}
	if len(templates) != 0 {
		t.Fatalf("invalid import persisted templates: %#v", templates)
	}
}

func TestPatchArmyMetadataPreservesOmittedFields(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	army, err := st.CreateArmy("Army", 100)
	if err != nil {
		t.Fatal(err)
	}

	srv := New(st, game.NewEngine(1)).Routes()
	res := request(t, srv, http.MethodPatch, "/api/armies/"+army.ID, `{"name":"Skirmish"}`)
	if res.Code != http.StatusOK {
		t.Fatalf("patch status %d: %s", res.Code, res.Body.String())
	}
	var patched struct {
		Army store.Army `json:"army"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &patched); err != nil {
		t.Fatal(err)
	}
	if patched.Army.Name != "Skirmish" || patched.Army.TargetPoints != 100 {
		t.Fatalf("patched army = %#v, want changed name and preserved target points", patched.Army)
	}

	res = request(t, srv, http.MethodPatch, "/api/armies/"+army.ID, `{"targetPoints":75}`)
	if res.Code != http.StatusOK {
		t.Fatalf("patch status %d: %s", res.Code, res.Body.String())
	}
	if err := json.Unmarshal(res.Body.Bytes(), &patched); err != nil {
		t.Fatal(err)
	}
	if patched.Army.Name != "Skirmish" || patched.Army.TargetPoints != 75 {
		t.Fatalf("patched army = %#v, want preserved name and changed target points", patched.Army)
	}
}

func TestPatchTemplateUnitPreservesOmittedFields(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	units, err := st.CatalogUnits("Dwarf", "")
	if err != nil {
		t.Fatal(err)
	}
	tpl, err := st.CreateArmyTemplate("Template", 100)
	if err != nil {
		t.Fatal(err)
	}
	tpl, err = st.AddTemplateUnit(tpl.ID, units[0].ID, "Old Name", 3)
	if err != nil {
		t.Fatal(err)
	}

	srv := New(st, game.NewEngine(1)).Routes()
	res := request(t, srv, http.MethodPatch, "/api/army-templates/"+tpl.ID+"/units/"+tpl.Units[0].ID, `{"moniker":"New Name"}`)
	if res.Code != http.StatusOK {
		t.Fatalf("patch status %d: %s", res.Code, res.Body.String())
	}
	var patched struct {
		Template store.ArmyTemplate `json:"template"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &patched); err != nil {
		t.Fatal(err)
	}
	line := patched.Template.Units[0]
	if line.DefaultMoniker != "New Name" || line.MiniCount != 3 {
		t.Fatalf("patched line = %#v, want changed moniker and preserved mini count", line)
	}
}

func TestPatchArmyUnitPreservesOmittedFields(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	units, err := st.CatalogUnits("Dwarf", "")
	if err != nil {
		t.Fatal(err)
	}
	army, err := st.CreateArmy("Army", 100)
	if err != nil {
		t.Fatal(err)
	}
	army, err = st.AddArmyUnit(army.ID, units[0].ID, "Old Name", 3)
	if err != nil {
		t.Fatal(err)
	}
	army, err = st.UpdateArmyUnit(army.ID, army.Units[0].ID, "Old Name", 3, 2)
	if err != nil {
		t.Fatal(err)
	}

	srv := New(st, game.NewEngine(1)).Routes()
	res := request(t, srv, http.MethodPatch, "/api/armies/"+army.ID+"/units/"+army.Units[0].ID, `{"moniker":"New Name"}`)
	if res.Code != http.StatusOK {
		t.Fatalf("patch status %d: %s", res.Code, res.Body.String())
	}
	var patched struct {
		Army store.Army `json:"army"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &patched); err != nil {
		t.Fatal(err)
	}
	line := patched.Army.Units[0]
	if line.Moniker != "New Name" || line.MiniCount != 3 || line.CurrentHealth != 2 {
		t.Fatalf("patched line = %#v, want changed moniker and preserved count/health", line)
	}
}

func TestAttachmentLineAPIAcceptsPreservesAndClearsParent(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	parentCatalog := serverCatalogUnitNamed(t, st, "Dwarf", "Dwarf Warrior")
	championCatalog := serverCatalogUnitNamed(t, st, "Dwarf", "Dwarf Champion")

	template, err := st.CreateArmyTemplate("Template", 200)
	if err != nil {
		t.Fatal(err)
	}
	template, err = st.AddTemplateUnit(template.ID, parentCatalog.ID, "Template Parent", 4)
	if err != nil {
		t.Fatal(err)
	}
	template, err = st.AddTemplateUnit(template.ID, championCatalog.ID, "Template Champion", 1)
	if err != nil {
		t.Fatal(err)
	}
	templateParentID := template.Units[0].ID
	templateChampionID := template.Units[1].ID

	army, err := st.CreateArmy("Army", 200)
	if err != nil {
		t.Fatal(err)
	}
	army, err = st.AddArmyUnit(army.ID, parentCatalog.ID, "Army Parent", 4)
	if err != nil {
		t.Fatal(err)
	}
	armyParentID := army.Units[0].ID
	srv := New(st, game.NewEngine(1)).Routes()

	res := request(t, srv, http.MethodPatch, "/api/army-templates/"+template.ID+"/units/"+templateChampionID,
		`{"attachedToUnitId":"`+templateParentID+`"}`)
	if res.Code != http.StatusOK {
		t.Fatalf("template attach status %d: %s", res.Code, res.Body.String())
	}
	var templateResponse struct {
		Template store.ArmyTemplate `json:"template"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &templateResponse); err != nil {
		t.Fatal(err)
	}
	if got := templateResponse.Template.Units[1].AttachedToUnitID; got == nil || *got != templateParentID {
		t.Fatalf("template attachedToUnitId = %#v", got)
	}

	res = request(t, srv, http.MethodPatch, "/api/army-templates/"+template.ID+"/units/"+templateChampionID,
		`{"moniker":"Renamed Template Champion"}`)
	if res.Code != http.StatusOK {
		t.Fatalf("template omitted attachment patch status %d: %s", res.Code, res.Body.String())
	}
	if err := json.Unmarshal(res.Body.Bytes(), &templateResponse); err != nil {
		t.Fatal(err)
	}
	if got := templateResponse.Template.Units[1].AttachedToUnitID; got == nil || *got != templateParentID {
		t.Fatalf("template omitted attachedToUnitId was not preserved: %#v", got)
	}
	res = request(t, srv, http.MethodPatch, "/api/army-templates/"+template.ID+"/units/"+templateChampionID,
		`{"attachedToUnitId":null}`)
	if res.Code != http.StatusOK {
		t.Fatalf("template detach status %d: %s", res.Code, res.Body.String())
	}
	if err := json.Unmarshal(res.Body.Bytes(), &templateResponse); err != nil {
		t.Fatal(err)
	}
	if templateResponse.Template.Units[1].AttachedToUnitID != nil {
		t.Fatalf("template detach response = %s", res.Body.String())
	}

	res = request(t, srv, http.MethodPost, "/api/armies/"+army.ID+"/units",
		`{"catalogUnitId":"`+championCatalog.ID+`","moniker":"Army Champion","miniCount":1,"attachedToUnitId":"`+armyParentID+`"}`)
	if res.Code != http.StatusCreated {
		t.Fatalf("army attach status %d: %s", res.Code, res.Body.String())
	}
	var armyResponse struct {
		Army store.Army `json:"army"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &armyResponse); err != nil {
		t.Fatal(err)
	}
	attached := armyResponse.Army.Units[1]
	if attached.AttachedToUnitID == nil || *attached.AttachedToUnitID != armyParentID {
		t.Fatalf("army attachedToUnitId = %#v", attached.AttachedToUnitID)
	}

	res = request(t, srv, http.MethodPatch, "/api/armies/"+army.ID+"/units/"+attached.ID, `{"moniker":"Renamed Champion"}`)
	if res.Code != http.StatusOK {
		t.Fatalf("omitted attachment patch status %d: %s", res.Code, res.Body.String())
	}
	if err := json.Unmarshal(res.Body.Bytes(), &armyResponse); err != nil {
		t.Fatal(err)
	}
	if got := armyResponse.Army.Units[1].AttachedToUnitID; got == nil || *got != armyParentID {
		t.Fatalf("omitted attachedToUnitId was not preserved: %#v", got)
	}

	res = request(t, srv, http.MethodPatch, "/api/armies/"+army.ID+"/units/"+attached.ID, `{"attachedToUnitId":null}`)
	if res.Code != http.StatusOK {
		t.Fatalf("detach status %d: %s", res.Code, res.Body.String())
	}
	if err := json.Unmarshal(res.Body.Bytes(), &armyResponse); err != nil {
		t.Fatal(err)
	}
	if armyResponse.Army.Units[1].AttachedToUnitID != nil || !strings.Contains(res.Body.String(), `"attachedToUnitId":null`) {
		t.Fatalf("detach response = %s", res.Body.String())
	}

	res = request(t, srv, http.MethodPost, "/api/armies/"+army.ID+"/units",
		`{"catalogUnitId":"`+parentCatalog.ID+`","miniCount":1,"attachedToUnitId":"`+armyParentID+`"}`)
	if res.Code != http.StatusBadRequest {
		t.Fatalf("invalid attachment status %d: %s", res.Code, res.Body.String())
	}
	var invalid game.APIResponse
	if err := json.Unmarshal(res.Body.Bytes(), &invalid); err != nil {
		t.Fatal(err)
	}
	if invalid.OK || len(invalid.Errors) != 1 || !strings.Contains(invalid.Errors[0], "must have Champion or Command") {
		t.Fatalf("invalid attachment JSON = %#v", invalid)
	}

	res = request(t, srv, http.MethodPatch, "/api/armies/"+army.ID+"/units/"+attached.ID, `{"attachedToUnitId":42}`)
	if res.Code != http.StatusBadRequest {
		t.Fatalf("invalid nullable field status %d: %s", res.Code, res.Body.String())
	}
}

func TestCreateGameFromSavedArmyComposesAttachedMini(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	parentCatalog := serverCatalogUnitNamed(t, st, "Dwarf", "Dwarf Warrior")
	championCatalog := serverCatalogUnitNamed(t, st, "Dwarf", "Dwarf Champion")
	army, err := st.CreateArmy("Attached Army", 300)
	if err != nil {
		t.Fatal(err)
	}
	army, err = st.AddArmyUnit(army.ID, parentCatalog.ID, "Stone Guard", 4)
	if err != nil {
		t.Fatal(err)
	}
	parentID := army.Units[0].ID
	army, err = st.AddArmyUnitAttached(army.ID, championCatalog.ID, "Thane", 1, &parentID)
	if err != nil {
		t.Fatal(err)
	}
	attachedID := army.Units[1].ID

	srv := New(st, game.NewEngine(7)).Routes()
	res := request(t, srv, http.MethodPost, "/api/games",
		`{"player1ArmyId":"`+army.ID+`","player2":{"baseWidthMm":25,"baseDepthMm":25,"count":5}}`)
	if res.Code != http.StatusCreated {
		t.Fatalf("create status %d: %s", res.Code, res.Body.String())
	}
	var created game.APIResponse
	if err := json.Unmarshal(res.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	unit := firstUnitForPlayer(created.Game, 1)
	if len(unit.Minis) != 5 {
		t.Fatalf("parent minis = %d, want 4 ordinary plus attachment", len(unit.Minis))
	}
	var attached *game.Mini
	for i := range unit.Minis {
		if unit.Minis[i].IsAttachment {
			attached = &unit.Minis[i]
			break
		}
	}
	if attached == nil {
		t.Fatalf("game unit has no attached mini: %#v", unit.Minis)
	}
	if attached.Name != "Thane" || attached.ArmyUnitID != attachedID || attached.CatalogUnitID != championCatalog.ID || attached.Nation != "Dwarf" || attached.Race != "Dwarf" {
		t.Fatalf("attached mini identity = %#v", attached)
	}
	if attached.MaxHealth != championCatalog.H || attached.HealthRemaining != championCatalog.H || attached.Stats.Pts != championCatalog.Pts {
		t.Fatalf("attached mini health/stats = %#v", attached)
	}
}

func serverCatalogUnitNamed(t *testing.T, st *store.Store, nation, name string) store.CatalogUnit {
	t.Helper()
	units, err := st.CatalogUnits(nation, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, unit := range units {
		if unit.UnitName == name {
			return unit
		}
	}
	t.Fatalf("catalog unit %q not found", name)
	return store.CatalogUnit{}
}

func TestArmyAPIMissingReferencesReturnClientErrors(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	units, err := st.CatalogUnits("Dwarf", "")
	if err != nil {
		t.Fatal(err)
	}
	tpl, err := st.CreateArmyTemplate("Template", 100)
	if err != nil {
		t.Fatal(err)
	}
	tpl, err = st.AddTemplateUnit(tpl.ID, units[0].ID, "Line", 1)
	if err != nil {
		t.Fatal(err)
	}
	army, err := st.CreateArmy("Army", 100)
	if err != nil {
		t.Fatal(err)
	}
	army, err = st.AddArmyUnit(army.ID, units[0].ID, "Line", 1)
	if err != nil {
		t.Fatal(err)
	}

	srv := New(st, game.NewEngine(1)).Routes()
	assertJSONError(t, request(t, srv, http.MethodGet, "/api/army-templates/missing-template", ""), http.StatusNotFound, `army template "missing-template" not found`)
	assertJSONError(t, request(t, srv, http.MethodPost, "/api/army-templates/missing-template/units", `{"catalogUnitId":"`+units[0].ID+`","miniCount":1}`), http.StatusNotFound, `army template "missing-template" not found`)
	assertJSONError(t, request(t, srv, http.MethodPost, "/api/army-templates/"+tpl.ID+"/units", `{"catalogUnitId":"missing-catalog","miniCount":1}`), http.StatusBadRequest, `catalog unit "missing-catalog" not found`)
	assertJSONError(t, request(t, srv, http.MethodPatch, "/api/army-templates/"+tpl.ID+"/units/missing-unit", `{"moniker":"New"}`), http.StatusNotFound, `army template unit "missing-unit" not found`)
	assertJSONError(t, request(t, srv, http.MethodPost, "/api/armies/from-template", `{"templateId":"missing-template","name":"Army"}`), http.StatusBadRequest, `army template "missing-template" not found`)
	assertJSONError(t, request(t, srv, http.MethodGet, "/api/armies/missing-army", ""), http.StatusNotFound, `army "missing-army" not found`)
	assertJSONError(t, request(t, srv, http.MethodPost, "/api/armies/missing-army/units", `{"catalogUnitId":"`+units[0].ID+`","miniCount":1}`), http.StatusNotFound, `army "missing-army" not found`)
	assertJSONError(t, request(t, srv, http.MethodPost, "/api/armies/"+army.ID+"/units", `{"catalogUnitId":"missing-catalog","miniCount":1}`), http.StatusBadRequest, `catalog unit "missing-catalog" not found`)
	assertJSONError(t, request(t, srv, http.MethodPatch, "/api/armies/"+army.ID+"/units/missing-unit", `{"moniker":"New"}`), http.StatusNotFound, `army unit "missing-unit" not found`)
}

func request(t *testing.T, handler http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if method == http.MethodPost && len(parts) == 4 && parts[0] == "api" && parts[1] == "games" &&
		slices.Contains([]string{"placements", "activate", "actions", "fork", "rewind", "preview"}, parts[3]) {
		var payload map[string]any
		if json.Unmarshal([]byte(body), &payload) == nil {
			if _, supplied := payload["expectedStateVersion"]; !supplied {
				current := rawRequest(handler, http.MethodGet, "/api/games/"+parts[2], "")
				if current.Code == http.StatusOK {
					var response game.APIResponse
					if json.Unmarshal(current.Body.Bytes(), &response) == nil {
						payload["expectedStateVersion"] = response.StateVersion
						if encoded, err := json.Marshal(payload); err == nil {
							body = string(encoded)
						}
					}
				}
			}
		}
	}
	if method == http.MethodPost && len(parts) == 4 && parts[0] == "api" && parts[1] == "games" && parts[3] == "rewind" {
		if provider, ok := handler.(interface{ AdminToken() string }); ok {
			return bearerRequest(handler, method, path, body, provider.AdminToken())
		}
	}
	return rawRequest(handler, method, path, body)
}

func rawRequest(handler http.Handler, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	return res
}

func assertJSONError(t *testing.T, res *httptest.ResponseRecorder, status int, message string) {
	t.Helper()
	if res.Code != status {
		t.Fatalf("status %d: %s", res.Code, res.Body.String())
	}
	var got game.APIResponse
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.OK {
		t.Fatalf("response ok = true, want false: %#v", got)
	}
	if len(got.Errors) != 1 || got.Errors[0] != message {
		t.Fatalf("errors = %#v, want [%q]", got.Errors, message)
	}
}

func createCombatGameWithFirstPlayer(t *testing.T, st *store.Store, playerID int) (http.Handler, *game.Game) {
	t.Helper()
	body := `{"player1":{"baseWidthMm":25,"baseDepthMm":25,"count":1,"stats":{"a":20,"d":20,"cd":1,"h":20}},"player2":{"baseWidthMm":25,"baseDepthMm":25,"count":1,"stats":{"a":1,"d":20,"cd":1,"h":20}}}`
	for seed := int64(1); seed < 100; seed++ {
		srv := New(st, game.NewEngine(seed)).Routes()
		res := request(t, srv, http.MethodPost, "/api/games", body)
		if res.Code != http.StatusCreated {
			t.Fatalf("create status %d: %s", res.Code, res.Body.String())
		}
		var created game.APIResponse
		if err := json.Unmarshal(res.Body.Bytes(), &created); err != nil {
			t.Fatal(err)
		}
		if created.Game.ActivePlayer == playerID {
			return srv, created.Game
		}
	}
	t.Fatalf("could not create game with first player %d", playerID)
	return nil, nil
}

func placeCombatUnits(t *testing.T, handler http.Handler, g *game.Game) {
	t.Helper()
	for g.Phase == "setup" {
		unit := firstUnplacedUnitForPlayer(g, g.ActivePlayer)
		x, y, facing := 112, 112, 0
		if unit.PlayerID == 2 {
			x, y, facing = 112, 62, 180
		}
		res := request(t, handler, http.MethodPost, "/api/games/"+g.ID+"/placements", `{"playerId":`+itoa(unit.PlayerID)+`,"unitId":"`+unit.ID+`","x":`+itoa(x)+`,"y":`+itoa(y)+`,"facingDeg":`+itoa(facing)+`}`)
		if res.Code != http.StatusOK {
			t.Fatalf("placement status %d: %s", res.Code, res.Body.String())
		}
		var placed game.APIResponse
		if err := json.Unmarshal(res.Body.Bytes(), &placed); err != nil {
			t.Fatal(err)
		}
		g = placed.Game
	}
}

func getGame(t *testing.T, handler http.Handler, gameID string) *game.Game {
	t.Helper()
	res := request(t, handler, http.MethodGet, "/api/games/"+gameID, "")
	if res.Code != http.StatusOK {
		t.Fatalf("get game status %d: %s", res.Code, res.Body.String())
	}
	var response game.APIResponse
	if err := json.Unmarshal(res.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	return response.Game
}

func itoa(v int) string {
	return strconv.Itoa(v)
}

func firstUnitForPlayer(g *game.Game, playerID int) game.Unit {
	for _, unit := range g.Units {
		if unit.PlayerID == playerID {
			return unit
		}
	}
	return game.Unit{}
}

func unitByID(g *game.Game, id string) game.Unit {
	for _, unit := range g.Units {
		if unit.ID == id {
			return unit
		}
	}
	return game.Unit{}
}

func containsLegalAction(actions []string, want string) bool {
	for _, action := range actions {
		if action == want {
			return true
		}
	}
	return false
}

func unitSetupsJSON(count int) string {
	setups := make([]string, 0, count)
	for i := 0; i < count; i++ {
		setups = append(setups, `{"baseWidthMm":25,"baseDepthMm":25,"count":1}`)
	}
	return `[` + strings.Join(setups, ",") + `]`
}

func firstUnplacedUnitForPlayer(g *game.Game, playerID int) game.Unit {
	for _, unit := range g.Units {
		if unit.PlayerID == playerID && !unit.Placed {
			return unit
		}
	}
	return game.Unit{}
}

func firstUnactivatedUnitForPlayerThisRound(g *game.Game, playerID int) (game.Unit, bool) {
	activated := map[string]bool{}
	for _, rec := range g.ActionHistory {
		if rec.Round == g.Round && rec.Type == game.ActionActivate {
			activated[rec.UnitID] = true
		}
	}
	for _, unit := range g.Units {
		if unit.PlayerID == playerID && unit.Placed && !unit.Broken && !activated[unit.ID] {
			return unit, true
		}
	}
	return game.Unit{}, false
}

func placementPoint(playerID int) (int, int) {
	if playerID == 1 {
		return 120, 120
	}
	return 620, 400
}

func manyUnitPlacementPoint(playerID int, unitID string) (int, int) {
	index := 0
	parts := strings.Split(unitID, "-u")
	if len(parts) == 2 {
		if parsed, err := strconv.Atoi(parts[1]); err == nil {
			index = parsed - 1
		}
	}
	if unitID == "u1" || unitID == "u2" {
		index = 0
	}
	col := index % 5
	row := index / 5
	if playerID == 1 {
		return 90 + col*55, 95 + row*55
	}
	return 500 + col*55, 330 + row*55
}

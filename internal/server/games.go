package server

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"miniswar/internal/game"
)

type gameListResponse struct {
	OK       bool               `json:"ok"`
	Games    []game.GameSummary `json:"games"`
	Messages []string           `json:"messages"`
}

func (s *Server) createGame(w http.ResponseWriter, r *http.Request) {
	var req game.Setup
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := normalizePlayerControls(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if req.Player1ArmyID != "" {
		units, ok := s.gameArmyUnitSetups(w, req.Player1ArmyID, 1)
		if !ok {
			return
		}
		req.Player1Units = units
	}
	if req.Player2ArmyID != "" {
		units, ok := s.gameArmyUnitSetups(w, req.Player2ArmyID, 2)
		if !ok {
			return
		}
		req.Player2Units = units
	}
	battlemapID := req.BattlemapID
	if battlemapID == "" && req.Battlemap.ID == "" {
		battlemapID = "old_road"
	}
	if req.Battlemap.ID == "" {
		battlemap, err := s.store.GetBattlemap(battlemapID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				writeErrorMessage(w, http.StatusBadRequest, missingResource("battlemap", battlemapID))
				return
			}
			writeError(w, http.StatusBadRequest, err)
			return
		}
		req.Battlemap = battlemap
		req.BattlemapID = battlemap.ID
	}
	g, err := s.engine.NewGame(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	snap, err := game.Snapshot(g)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	access, credentials, err := newGamePlayerAccess(g.ID, req)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if err := s.store.CreateGame(g, snap, access); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.publishGame(g)
	response := gameResponse(g, nil, nil, []string{"Game created."})
	response.PlayerAccess = credentials
	response.AccessRequired = len(credentials) > 0
	if len(credentials) > 0 {
		w.Header().Set("Cache-Control", "no-store")
	}
	writeJSON(w, http.StatusCreated, response)
}

func (s *Server) gameArmyUnitSetups(w http.ResponseWriter, armyID string, playerID int) ([]game.UnitSetup, bool) {
	units, err := s.store.ArmyUnitSetups(armyID, playerID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErrorMessage(w, http.StatusBadRequest, missingResource("army", armyID))
			return nil, false
		}
		writeError(w, http.StatusBadRequest, err)
		return nil, false
	}
	if len(units) == 0 {
		writeErrorMessage(w, http.StatusBadRequest, emptyArmyResource(armyID))
		return nil, false
	}
	return units, true
}

func (s *Server) listGames(w http.ResponseWriter, r *http.Request) {
	games, err := s.store.ListGames()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, gameListResponse{OK: true, Games: games, Messages: []string{}})
}

func (s *Server) getGame(w http.ResponseWriter, r *http.Request) {
	g, err := s.store.GetGame(r.PathValue("id"))
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, sql.ErrNoRows) {
			status = http.StatusNotFound
		}
		writeError(w, status, err)
		return
	}
	response := gameResponse(g, nil, nil, nil)
	response.AccessRequired, err = s.store.GameAccessRequired(g.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) getGameStep(w http.ResponseWriter, r *http.Request) {
	step, err := strconv.Atoi(r.PathValue("step"))
	if err != nil || step < 0 {
		writeErrorMessage(w, http.StatusBadRequest, "step must be a non-negative integer")
		return
	}
	g, err := s.store.GetGame(r.PathValue("id"))
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, sql.ErrNoRows) {
			status = http.StatusNotFound
		}
		writeError(w, status, err)
		return
	}
	accessRequired, err := s.store.GameAccessRequired(g.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	currentStep := len(g.ActionHistory)
	switch {
	case step == currentStep:
		response := gameResponse(g, nil, nil, nil)
		response.AccessRequired = accessRequired
		writeJSON(w, http.StatusOK, response)
		return
	case step > currentStep:
		writeErrorMessage(w, http.StatusNotFound, "game step "+strconv.Itoa(step)+" not found")
		return
	}
	state, err := s.store.Snapshot(g.ID, step)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, sql.ErrNoRows) {
			status = http.StatusNotFound
		}
		writeError(w, status, err)
		return
	}
	stepGame, err := game.Restore(state)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	stepGame.ID = g.ID
	stepGame.ParentGameID = g.ParentGameID
	stepGame.ForkStep = g.ForkStep
	stepGame.Snapshots = g.Snapshots
	response := gameResponse(stepGame, nil, nil, nil)
	response.StateVersion = g.StateVersion
	response.Timeline = g.ActionHistory
	response.CurrentStep = currentStep
	response.ViewStep = step
	response.ReadOnly = true
	response.AccessRequired = accessRequired
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) forkGame(w http.ResponseWriter, r *http.Request) {
	source, err := s.store.GetGame(r.PathValue("id"))
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, sql.ErrNoRows) {
			status = http.StatusNotFound
		}
		writeError(w, status, err)
		return
	}
	var req game.ForkRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	accessRequired, authorized := s.authorizeGameMutation(w, r, source.ID)
	if !authorized {
		return
	}
	currentStep := len(source.ActionHistory)
	if req.Step < 0 || req.Step > currentStep {
		writeErrorMessage(w, http.StatusBadRequest, fmt.Sprintf("step must be between 0 and %d", currentStep))
		return
	}
	if !requireStateVersion(w, source, req.ExpectedStateVersion) {
		return
	}
	state, err := s.store.Snapshot(source.ID, req.Step)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErrorMessage(w, http.StatusBadRequest, "game snapshot not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	fork, err := game.Restore(state)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	fork.ID, err = randomCredential("game_")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	fork.ParentGameID = source.ID
	fork.ForkStep = req.Step
	fork.StateVersion = source.StateVersion + 1
	if err := s.store.ForkGame(source.ID, req.Step, fork, req.ExpectedStateVersion); err != nil {
		s.writeMutationError(w, source.ID, err)
		return
	}
	message := fmt.Sprintf("Forked game %s at step %d.", source.ID, req.Step)
	response := gameResponse(fork, nil, nil, []string{message})
	response.AccessRequired = accessRequired
	w.Header().Set("Location", "/api/games/"+fork.ID)
	s.publishFork(source.ID, fork, []string{message})
	writeJSON(w, http.StatusCreated, response)
}

func (s *Server) placeUnit(w http.ResponseWriter, r *http.Request) {
	g, err := s.store.GetGame(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	var req game.PlacementRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if !s.authorizePlayerMutation(w, r, g.ID, req.PlayerID) {
		return
	}
	if !requireStateVersion(w, g, req.ExpectedStateVersion) {
		return
	}
	before, err := game.Snapshot(g)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	rec, err := s.engine.PlaceUnit(g, req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	g.StateVersion++
	if err := s.persistMutation(g, rec.Index, before, req.ExpectedStateVersion); err != nil {
		s.writeMutationError(w, g.ID, err)
		return
	}
	s.publishGame(g)
	writeJSON(w, http.StatusOK, gameResponse(g, rec, nil, rec.Messages))
}

func (s *Server) activate(w http.ResponseWriter, r *http.Request) {
	g, err := s.store.GetGame(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	var req game.ActivateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if !s.authorizePlayerMutation(w, r, g.ID, req.PlayerID) {
		return
	}
	if !requireStateVersion(w, g, req.ExpectedStateVersion) {
		return
	}
	before, err := game.Snapshot(g)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	rec, roll, err := s.engine.Activate(g, req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	g.StateVersion++
	if err := s.persistMutation(g, rec.Index, before, req.ExpectedStateVersion); err != nil {
		s.writeMutationError(w, g.ID, err)
		return
	}
	s.publishGame(g)
	writeJSON(w, http.StatusOK, gameResponse(g, rec, roll, rec.Messages))
}

func (s *Server) action(w http.ResponseWriter, r *http.Request) {
	g, err := s.store.GetGame(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	var req game.ActionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if !s.authorizePlayerMutation(w, r, g.ID, req.PlayerID) {
		return
	}
	if !requireStateVersion(w, g, req.ExpectedStateVersion) {
		return
	}
	before, err := game.Snapshot(g)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	rec, err := s.engine.ApplyAction(g, req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	g.StateVersion++
	if err := s.persistMutation(g, rec.Index, before, req.ExpectedStateVersion); err != nil {
		s.writeMutationError(w, g.ID, err)
		return
	}
	s.publishGame(g)
	writeJSON(w, http.StatusOK, gameResponse(g, rec, nil, rec.Messages))
}

func (s *Server) actions(w http.ResponseWriter, r *http.Request) {
	g, err := s.store.GetGame(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "stateVersion": g.StateVersion, "actions": g.ActionHistory})
}

func (s *Server) rewind(w http.ResponseWriter, r *http.Request) {
	if !s.authorizeAdmin(w, r) {
		return
	}
	current, err := s.store.GetGame(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	var req game.RewindRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if !requireStateVersion(w, current, req.ExpectedStateVersion) {
		return
	}
	state, err := s.store.Snapshot(current.ID, req.ActionIndex)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErrorMessage(w, http.StatusBadRequest, "game snapshot not found")
			return
		}
		writeError(w, http.StatusBadRequest, err)
		return
	}
	g, err := game.Restore(state)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	g.ID = current.ID
	g.ParentGameID = current.ParentGameID
	g.ForkStep = current.ForkStep
	g.StateVersion = current.StateVersion + 1
	if err := s.store.SaveRewind(g, req.ActionIndex, req.ExpectedStateVersion); err != nil {
		s.writeMutationError(w, current.ID, err)
		return
	}
	s.publishGame(g)
	writeJSON(w, http.StatusOK, gameResponse(g, nil, nil, []string{"Game rewound."}))
}

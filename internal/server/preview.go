package server

import (
	"encoding/json"
	"net/http"

	"miniswar/internal/game"
)

func (s *Server) preview(w http.ResponseWriter, r *http.Request) {
	g, err := s.store.GetGame(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	if redirectSelectedGame(w, r, g) {
		return
	}

	var payload struct {
		game.ActionRequest
		FacingDeg *int `json:"facingDeg"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	req := payload.ActionRequest
	if payload.FacingDeg != nil {
		req.FacingDeg = *payload.FacingDeg
	}
	if !requireStateVersion(w, g, req.ExpectedStateVersion) {
		return
	}
	if req.Type == game.ActionResolveChoice && g.PendingForkRequest != nil {
		writeErrorMessage(w, http.StatusBadRequest, "fork decisions cannot be previewed; submit the advertised choice to the actions endpoint")
		return
	}
	randomRollIndex := g.RandomRollIndex

	var (
		record *game.ActionRecord
		roll   []int
	)
	switch req.Type {
	case game.ActionPlace:
		record, err = s.engine.PlaceUnit(g, game.PlacementRequest{
			ExpectedStateVersion: req.ExpectedStateVersion,
			PlayerID:             req.PlayerID,
			UnitID:               req.UnitID,
			X:                    req.X,
			Y:                    req.Y,
			FacingDeg:            payload.FacingDeg,
		})
	case game.ActionActivate:
		record, roll, err = s.engine.Activate(g, game.ActivateRequest{
			ExpectedStateVersion: req.ExpectedStateVersion,
			PlayerID:             req.PlayerID,
			UnitID:               req.UnitID,
		})
	default:
		record, err = s.engine.ApplyAction(g, req)
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if g.RandomRollIndex != randomRollIndex {
		writeErrorMessage(w, http.StatusBadRequest, "preview is unavailable for actions with random outcomes")
		return
	}

	response := gameResponse(g, record, roll, record.Messages)
	response.Preview = true
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) openAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/yaml")
	w.Header().Set("Cache-Control", "no-store")
	http.ServeFile(w, r, projectPath("web/static/openapi.yaml"))
}

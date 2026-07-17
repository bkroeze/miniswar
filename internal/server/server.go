package server

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"miniswar/internal/game"
	"miniswar/internal/store"
	"miniswar/internal/version"
)

type Server struct {
	store          *store.Store
	engine         *game.Engine
	events         *gameEventHub
	indexTmpl      *template.Template
	armiesTmpl     *template.Template
	battlemapsTmpl *template.Template
	startedAt      time.Time
}

type indexPageData struct {
	Version      string
	AssetVersion string
}

func New(store *store.Store, engine *game.Engine) *Server {
	return &Server{
		store:          store,
		engine:         engine,
		events:         newGameEventHub(),
		indexTmpl:      template.Must(template.ParseFiles(projectPath("web/templates/index.html"))),
		armiesTmpl:     template.Must(template.ParseFiles(projectPath("web/templates/armies.html"))),
		battlemapsTmpl: template.Must(template.ParseFiles(projectPath("web/templates/battlemaps.html"))),
		startedAt:      time.Now(),
	}
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthcheck", s.healthcheck)
	mux.HandleFunc("GET /", s.index)
	mux.HandleFunc("GET /games/{id}", s.index)
	mux.HandleFunc("GET /games/{id}/steps/{step}", s.index)
	mux.HandleFunc("GET /armies", s.armiesPage)
	mux.HandleFunc("GET /battlemaps", s.battlemapsPage)
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.Dir("web/static"))))
	mux.HandleFunc("GET /api/openapi.yaml", s.openAPI)
	mux.HandleFunc("GET /api/catalog/units", s.catalogUnits)
	mux.HandleFunc("GET /api/catalog/filters", s.catalogFilters)
	mux.HandleFunc("GET /api/battlemaps", s.listBattlemaps)
	mux.HandleFunc("POST /api/battlemaps", s.createBattlemap)
	mux.HandleFunc("GET /api/battlemaps/{id}", s.getBattlemap)
	mux.HandleFunc("PATCH /api/battlemaps/{id}", s.updateBattlemap)
	mux.HandleFunc("DELETE /api/battlemaps/{id}", s.deleteBattlemap)
	mux.HandleFunc("GET /api/army-templates", s.listArmyTemplates)
	mux.HandleFunc("POST /api/army-templates", s.createArmyTemplate)
	mux.HandleFunc("POST /api/army-templates/import", s.importArmyTemplate)
	mux.HandleFunc("GET /api/army-templates/{id}", s.getArmyTemplate)
	mux.HandleFunc("GET /api/army-templates/{id}/export", s.exportArmyTemplate)
	mux.HandleFunc("PATCH /api/army-templates/{id}", s.updateArmyTemplate)
	mux.HandleFunc("POST /api/army-templates/{id}/units", s.addTemplateUnit)
	mux.HandleFunc("PATCH /api/army-templates/{id}/units/{unitID}", s.updateTemplateUnit)
	mux.HandleFunc("DELETE /api/army-templates/{id}/units/{unitID}", s.deleteTemplateUnit)
	mux.HandleFunc("GET /api/armies", s.listArmies)
	mux.HandleFunc("POST /api/armies", s.createArmy)
	mux.HandleFunc("POST /api/armies/from-template", s.createArmyFromTemplate)
	mux.HandleFunc("GET /api/armies/{id}", s.getArmy)
	mux.HandleFunc("PATCH /api/armies/{id}", s.updateArmy)
	mux.HandleFunc("POST /api/armies/{id}/units", s.addArmyUnit)
	mux.HandleFunc("PATCH /api/armies/{id}/units/{unitID}", s.updateArmyUnit)
	mux.HandleFunc("DELETE /api/armies/{id}/units/{unitID}", s.deleteArmyUnit)
	mux.HandleFunc("POST /api/games", s.createGame)
	mux.HandleFunc("POST /api/games/join", s.joinGame)
	mux.HandleFunc("GET /api/games/session", s.gameSession)
	mux.HandleFunc("GET /api/games", s.listGames)
	mux.HandleFunc("GET /api/games/{id}", s.getGame)
	mux.HandleFunc("GET /api/games/{id}/steps/{step}", s.getGameStep)
	mux.HandleFunc("POST /api/games/{id}/placements", s.placeUnit)
	mux.HandleFunc("POST /api/games/{id}/activate", s.activate)
	mux.HandleFunc("POST /api/games/{id}/actions", s.action)
	mux.HandleFunc("POST /api/games/{id}/preview", s.preview)
	mux.HandleFunc("GET /api/games/{id}/actions", s.actions)
	mux.HandleFunc("POST /api/games/{id}/rewind", s.rewind)
	mux.HandleFunc("GET /api/games/{id}/events", s.gameEvents)
	return mux
}

func (s *Server) healthcheck(w http.ResponseWriter, r *http.Request) {
	uptime := time.Since(s.startedAt)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":            true,
		"status":        "ok",
		"uptime":        uptime.String(),
		"uptimeSeconds": uptime.Seconds(),
	})
}

func (s *Server) index(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = s.indexTmpl.Execute(w, indexPageData{
		Version:      version.Display(),
		AssetVersion: strconv.FormatInt(s.startedAt.UnixNano(), 10),
	})
}

func (s *Server) armiesPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = s.armiesTmpl.Execute(w, nil)
}

func (s *Server) battlemapsPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = s.battlemapsTmpl.Execute(w, nil)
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
	writeJSON(w, http.StatusOK, game.APIResponse{OK: true, Games: games, Messages: []string{}})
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
	snapshotIndex := step
	if step == 0 {
		snapshotIndex = -1
	}
	state, err := s.store.Snapshot(g.ID, snapshotIndex)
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
	stepGame.Snapshots = g.Snapshots
	response := gameResponse(stepGame, nil, nil, nil)
	response.ReadOnly = true
	response.AccessRequired = accessRequired
	writeJSON(w, http.StatusOK, response)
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
	g.StateVersion = current.StateVersion + 1
	if err := s.store.SaveRewind(g, req.ActionIndex, req.ExpectedStateVersion); err != nil {
		s.writeMutationError(w, current.ID, err)
		return
	}
	s.publishGame(g)
	writeJSON(w, http.StatusOK, gameResponse(g, nil, nil, []string{"Game rewound."}))
}

func (s *Server) catalogUnits(w http.ResponseWriter, r *http.Request) {
	units, err := s.store.CatalogUnits(r.URL.Query().Get("nation"), r.URL.Query().Get("terrain"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "units": units, "messages": []string{}})
}

func (s *Server) catalogFilters(w http.ResponseWriter, r *http.Request) {
	filters, err := s.store.CatalogFilters()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "filters": filters, "messages": []string{}})
}

func (s *Server) listBattlemaps(w http.ResponseWriter, r *http.Request) {
	battlemaps, err := s.store.ListBattlemaps()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "battlemaps": battlemaps, "messages": []string{}})
}

func (s *Server) createBattlemap(w http.ResponseWriter, r *http.Request) {
	var req game.Battlemap
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	battlemap, err := s.store.CreateBattlemap(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "battlemap": battlemap, "messages": []string{"Battlemap created."}})
}

func (s *Server) getBattlemap(w http.ResponseWriter, r *http.Request) {
	battlemap, err := s.store.GetBattlemap(r.PathValue("id"))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErrorMessage(w, http.StatusNotFound, missingResource("battlemap", r.PathValue("id")))
			return
		}
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "battlemap": battlemap, "messages": []string{}})
}

func (s *Server) updateBattlemap(w http.ResponseWriter, r *http.Request) {
	var req battlemapPatchRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	battlemap, err := s.store.GetBattlemap(r.PathValue("id"))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErrorMessage(w, http.StatusNotFound, missingResource("battlemap", r.PathValue("id")))
			return
		}
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	req.apply(&battlemap)
	battlemap, err = s.store.UpdateBattlemap(r.PathValue("id"), battlemap)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "battlemap": battlemap, "messages": []string{"Battlemap updated."}})
}

type battlemapPatchRequest struct {
	Name     *string             `json:"name"`
	WidthMM  *float64            `json:"widthMm"`
	HeightMM *float64            `json:"heightMm"`
	Terrains *[]game.TerrainZone `json:"terrains"`
}

func (req battlemapPatchRequest) apply(battlemap *game.Battlemap) {
	if req.Name != nil {
		battlemap.Name = *req.Name
	}
	if req.WidthMM != nil {
		battlemap.WidthMM = *req.WidthMM
	}
	if req.HeightMM != nil {
		battlemap.HeightMM = *req.HeightMM
	}
	if req.Terrains != nil {
		battlemap.Terrains = *req.Terrains
	}
}

func (s *Server) deleteBattlemap(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteBattlemap(r.PathValue("id")); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErrorMessage(w, http.StatusNotFound, missingResource("battlemap", r.PathValue("id")))
			return
		}
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "messages": []string{"Battlemap removed."}})
}

func (s *Server) listArmyTemplates(w http.ResponseWriter, r *http.Request) {
	templates, err := s.store.ListArmyTemplates()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "templates": templates, "messages": []string{}})
}

func (s *Server) createArmyTemplate(w http.ResponseWriter, r *http.Request) {
	var req armyNameRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	t, err := s.store.CreateArmyTemplate(req.Name, req.TargetPoints)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "template": t, "messages": []string{"Template created."}})
}

func (s *Server) getArmyTemplate(w http.ResponseWriter, r *http.Request) {
	t, err := s.store.GetArmyTemplate(r.PathValue("id"))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErrorMessage(w, http.StatusNotFound, missingResource("army template", r.PathValue("id")))
			return
		}
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "template": t, "messages": []string{}})
}

func (s *Server) exportArmyTemplate(w http.ResponseWriter, r *http.Request) {
	file, err := s.store.ExportArmyTemplate(r.PathValue("id"))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErrorMessage(w, http.StatusNotFound, missingResource("army template", r.PathValue("id")))
			return
		}
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, armyTemplateFilename(file.Name)))
	writeJSON(w, http.StatusOK, file)
}

func (s *Server) importArmyTemplate(w http.ResponseWriter, r *http.Request) {
	var file store.ArmyTemplateFile
	if err := json.NewDecoder(r.Body).Decode(&file); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	template, err := s.store.ImportArmyTemplate(file)
	if err != nil {
		if errors.Is(err, store.ErrInvalidArmyTemplateFile) {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "template": template, "messages": []string{"Template imported."}})
}

func armyTemplateFilename(name string) string {
	filename := strings.Trim(strings.Map(func(char rune) rune {
		switch {
		case char >= 'a' && char <= 'z', char >= 'A' && char <= 'Z', char >= '0' && char <= '9', char == '-', char == '_':
			return char
		case char == ' ', char == '.':
			return '-'
		default:
			return -1
		}
	}, name), "-_")
	if filename == "" {
		filename = "army-template"
	}
	return filename + ".json"
}

func (s *Server) updateArmyTemplate(w http.ResponseWriter, r *http.Request) {
	var req armyNamePatchRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	t, err := s.store.GetArmyTemplate(r.PathValue("id"))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErrorMessage(w, http.StatusNotFound, missingResource("army template", r.PathValue("id")))
			return
		}
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	name := t.Name
	if req.Name != nil {
		name = *req.Name
	}
	targetPoints := t.TargetPoints
	if req.TargetPoints != nil {
		targetPoints = *req.TargetPoints
	}
	t, err = s.store.UpdateArmyTemplate(r.PathValue("id"), name, targetPoints)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "template": t, "messages": []string{"Template updated."}})
}

func (s *Server) addTemplateUnit(w http.ResponseWriter, r *http.Request) {
	var req unitLineRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if _, err := s.store.GetArmyTemplate(r.PathValue("id")); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErrorMessage(w, http.StatusNotFound, missingResource("army template", r.PathValue("id")))
			return
		}
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	t, err := s.store.AddTemplateUnitAttached(r.PathValue("id"), req.CatalogUnitID, req.Moniker, req.MiniCount, req.AttachedToUnitID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErrorMessage(w, http.StatusBadRequest, missingResource("catalog unit", req.CatalogUnitID))
			return
		}
		if errors.Is(err, store.ErrInvalidAttachment) {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "template": t, "messages": []string{"Unit added."}})
}

func (s *Server) updateTemplateUnit(w http.ResponseWriter, r *http.Request) {
	var req unitLinePatchRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	t, err := s.store.GetArmyTemplate(r.PathValue("id"))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErrorMessage(w, http.StatusNotFound, missingResource("army template", r.PathValue("id")))
			return
		}
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	line, ok := templateUnitByID(t, r.PathValue("unitID"))
	if !ok {
		writeErrorMessage(w, http.StatusNotFound, missingResource("army template unit", r.PathValue("unitID")))
		return
	}
	moniker := line.DefaultMoniker
	if req.Moniker != nil {
		moniker = *req.Moniker
	}
	miniCount := line.MiniCount
	if req.MiniCount != nil {
		miniCount = *req.MiniCount
	}
	attachedToUnitID := line.AttachedToUnitID
	if req.AttachedToUnitID.Present {
		attachedToUnitID = req.AttachedToUnitID.Value
	}
	t, err = s.store.UpdateTemplateUnitAttached(r.PathValue("id"), r.PathValue("unitID"), moniker, miniCount, attachedToUnitID)
	if err != nil {
		if errors.Is(err, store.ErrInvalidAttachment) {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "template": t, "messages": []string{"Unit updated."}})
}

func (s *Server) deleteTemplateUnit(w http.ResponseWriter, r *http.Request) {
	t, err := s.store.GetArmyTemplate(r.PathValue("id"))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErrorMessage(w, http.StatusNotFound, missingResource("army template", r.PathValue("id")))
			return
		}
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if _, ok := templateUnitByID(t, r.PathValue("unitID")); !ok {
		writeErrorMessage(w, http.StatusNotFound, missingResource("army template unit", r.PathValue("unitID")))
		return
	}
	t, err = s.store.DeleteTemplateUnit(r.PathValue("id"), r.PathValue("unitID"))
	if err != nil {
		if errors.Is(err, store.ErrInvalidAttachment) {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "template": t, "messages": []string{"Unit removed."}})
}

func (s *Server) listArmies(w http.ResponseWriter, r *http.Request) {
	armies, err := s.store.ListArmies()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "armies": armies, "messages": []string{}})
}

func (s *Server) createArmy(w http.ResponseWriter, r *http.Request) {
	var req armyNameRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	army, err := s.store.CreateArmy(req.Name, req.TargetPoints)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "army": army, "messages": []string{"Army created."}})
}

func (s *Server) createArmyFromTemplate(w http.ResponseWriter, r *http.Request) {
	var req fromTemplateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	army, err := s.store.CreateArmyFromTemplate(req.TemplateID, req.Name)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErrorMessage(w, http.StatusBadRequest, missingResource("army template", req.TemplateID))
			return
		}
		if errors.Is(err, store.ErrInvalidAttachment) {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "army": army, "messages": []string{"Army roster created."}})
}

func (s *Server) getArmy(w http.ResponseWriter, r *http.Request) {
	army, err := s.store.GetArmy(r.PathValue("id"))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErrorMessage(w, http.StatusNotFound, missingResource("army", r.PathValue("id")))
			return
		}
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "army": army, "messages": []string{}})
}

func (s *Server) updateArmy(w http.ResponseWriter, r *http.Request) {
	var req armyNamePatchRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	army, err := s.store.GetArmy(r.PathValue("id"))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErrorMessage(w, http.StatusNotFound, missingResource("army", r.PathValue("id")))
			return
		}
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	name := army.Name
	if req.Name != nil {
		name = *req.Name
	}
	targetPoints := army.TargetPoints
	if req.TargetPoints != nil {
		targetPoints = *req.TargetPoints
	}
	army, err = s.store.UpdateArmy(r.PathValue("id"), name, targetPoints)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "army": army, "messages": []string{"Army updated."}})
}

func (s *Server) addArmyUnit(w http.ResponseWriter, r *http.Request) {
	var req unitLineRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if _, err := s.store.GetArmy(r.PathValue("id")); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErrorMessage(w, http.StatusNotFound, missingResource("army", r.PathValue("id")))
			return
		}
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	army, err := s.store.AddArmyUnitAttached(r.PathValue("id"), req.CatalogUnitID, req.Moniker, req.MiniCount, req.AttachedToUnitID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErrorMessage(w, http.StatusBadRequest, missingResource("catalog unit", req.CatalogUnitID))
			return
		}
		if errors.Is(err, store.ErrInvalidAttachment) {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "army": army, "messages": []string{"Unit added."}})
}

func (s *Server) updateArmyUnit(w http.ResponseWriter, r *http.Request) {
	var req unitLinePatchRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	army, err := s.store.GetArmy(r.PathValue("id"))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErrorMessage(w, http.StatusNotFound, missingResource("army", r.PathValue("id")))
			return
		}
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	line, ok := armyUnitByID(army, r.PathValue("unitID"))
	if !ok {
		writeErrorMessage(w, http.StatusNotFound, missingResource("army unit", r.PathValue("unitID")))
		return
	}
	moniker := line.Moniker
	if req.Moniker != nil {
		moniker = *req.Moniker
	}
	miniCount := line.MiniCount
	if req.MiniCount != nil {
		miniCount = *req.MiniCount
	}
	currentHealth := line.CurrentHealth
	if req.CurrentHealth != nil {
		currentHealth = *req.CurrentHealth
	}
	attachedToUnitID := line.AttachedToUnitID
	if req.AttachedToUnitID.Present {
		attachedToUnitID = req.AttachedToUnitID.Value
	}
	army, err = s.store.UpdateArmyUnitAttached(r.PathValue("id"), r.PathValue("unitID"), moniker, miniCount, currentHealth, attachedToUnitID)
	if err != nil {
		if errors.Is(err, store.ErrInvalidAttachment) {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "army": army, "messages": []string{"Unit updated."}})
}

func (s *Server) deleteArmyUnit(w http.ResponseWriter, r *http.Request) {
	army, err := s.store.GetArmy(r.PathValue("id"))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErrorMessage(w, http.StatusNotFound, missingResource("army", r.PathValue("id")))
			return
		}
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if _, ok := armyUnitByID(army, r.PathValue("unitID")); !ok {
		writeErrorMessage(w, http.StatusNotFound, missingResource("army unit", r.PathValue("unitID")))
		return
	}
	army, err = s.store.DeleteArmyUnit(r.PathValue("id"), r.PathValue("unitID"))
	if err != nil {
		if errors.Is(err, store.ErrInvalidAttachment) {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "army": army, "messages": []string{"Unit removed."}})
}

type armyNameRequest struct {
	Name         string `json:"name"`
	TargetPoints int    `json:"targetPoints"`
}

type armyNamePatchRequest struct {
	Name         *string `json:"name"`
	TargetPoints *int    `json:"targetPoints"`
}

type unitLineRequest struct {
	CatalogUnitID    string  `json:"catalogUnitId"`
	Moniker          string  `json:"moniker"`
	MiniCount        int     `json:"miniCount"`
	CurrentHealth    int     `json:"currentHealth"`
	AttachedToUnitID *string `json:"attachedToUnitId"`
}

type unitLinePatchRequest struct {
	Moniker          *string             `json:"moniker"`
	MiniCount        *int                `json:"miniCount"`
	CurrentHealth    *int                `json:"currentHealth"`
	AttachedToUnitID nullableStringPatch `json:"attachedToUnitId"`
}

type nullableStringPatch struct {
	Present bool
	Value   *string
}

func (value *nullableStringPatch) UnmarshalJSON(data []byte) error {
	value.Present = true
	var decoded *string
	if err := json.Unmarshal(data, &decoded); err != nil {
		return fmt.Errorf("attachedToUnitId must be a string or null: %w", err)
	}
	value.Value = decoded
	return nil
}

func templateUnitByID(template store.ArmyTemplate, id string) (store.ArmyTemplateUnit, bool) {
	for _, unit := range template.Units {
		if unit.ID == id {
			return unit, true
		}
	}
	return store.ArmyTemplateUnit{}, false
}

func armyUnitByID(army store.Army, id string) (store.ArmyUnit, bool) {
	for _, unit := range army.Units {
		if unit.ID == id {
			return unit, true
		}
	}
	return store.ArmyUnit{}, false
}

type fromTemplateRequest struct {
	TemplateID string `json:"templateId"`
	Name       string `json:"name"`
}

func (s *Server) persistMutation(g *game.Game, actionIndex int, before string, expectedStateVersion int64) error {
	return s.store.SaveMutation(g, actionIndex, before, expectedStateVersion)
}

func gameResponse(g *game.Game, action *game.ActionRecord, roll []int, messages []string) game.APIResponse {
	if messages == nil {
		messages = []string{}
	}
	decision := game.AgentDecisionForGame(g)
	return game.APIResponse{
		OK:                 true,
		Game:               g,
		Action:             action,
		Roll:               roll,
		StateVersion:       g.StateVersion,
		Decision:           &decision,
		LegalActions:       game.LegalActions(g),
		LegalActionDetails: game.LegalActionDetails(g),
		Messages:           messages,
	}
}

func requireStateVersion(w http.ResponseWriter, g *game.Game, expected int64) bool {
	if expected <= 0 {
		response := gameResponse(g, nil, nil, nil)
		response.OK = false
		response.Errors = []string{"expectedStateVersion is required"}
		writeJSON(w, http.StatusBadRequest, response)
		return false
	}
	if expected != g.StateVersion {
		response := gameResponse(g, nil, nil, nil)
		response.OK = false
		response.Errors = []string{fmt.Sprintf("state version conflict: expected %d, current %d", expected, g.StateVersion)}
		writeJSON(w, http.StatusConflict, response)
		return false
	}
	return true
}

func (s *Server) writeMutationError(w http.ResponseWriter, gameID string, err error) {
	if !errors.Is(err, store.ErrStateConflict) {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	current, loadErr := s.store.GetGame(gameID)
	if loadErr != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	response := gameResponse(current, nil, nil, nil)
	response.OK = false
	response.Errors = []string{"state version conflict; reload the returned game state before retrying"}
	writeJSON(w, http.StatusConflict, response)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, game.APIResponse{OK: false, Messages: []string{}, Errors: []string{cleanErr(err)}})
}

func writeErrorMessage(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, game.APIResponse{OK: false, Messages: []string{}, Errors: []string{message}})
}

func missingResource(kind, id string) string {
	if id == "" {
		return kind + " is missing"
	}
	return kind + " " + strconv.Quote(id) + " not found"
}

func emptyArmyResource(id string) string {
	if id == "" {
		return "army has no units"
	}
	return "army " + strconv.Quote(id) + " has no units"
}

func cleanErr(err error) string {
	msg := err.Error()
	msg = strings.TrimSpace(msg)
	if msg == "" {
		return "unknown error"
	}
	if _, convErr := strconv.Atoi(msg); convErr == nil {
		return "invalid request"
	}
	return msg
}

func projectPath(path string) string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return path
	}
	return filepath.Join(filepath.Dir(file), "..", "..", path)
}

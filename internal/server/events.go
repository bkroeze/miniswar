package server

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"miniswar/internal/game"
)

const gameEventHeartbeatInterval = 15 * time.Second

type gameEvent struct {
	stateVersion int64
	data         []byte
}

type gameEventData struct {
	OK           bool               `json:"ok"`
	StateVersion int64              `json:"stateVersion"`
	Game         gameEventGame      `json:"game"`
	Decision     game.AgentDecision `json:"decision"`
	Messages     []string           `json:"messages"`
}

type gameEventGame struct {
	ID           string `json:"id"`
	ParentGameID string `json:"parentGameId,omitempty"`
	ForkStep     int    `json:"forkStep"`
	Round        int    `json:"round"`
	Phase        string `json:"phase"`
	ActivePlayer int    `json:"activePlayer"`
}

type gameEventHub struct {
	mu          sync.Mutex
	subscribers map[string]map[chan gameEvent]struct{}
}

func newGameEventHub() *gameEventHub {
	return &gameEventHub{subscribers: make(map[string]map[chan gameEvent]struct{})}
}

func (h *gameEventHub) subscribe(gameID string) (<-chan gameEvent, func()) {
	updates := make(chan gameEvent, 1)

	h.mu.Lock()
	gameSubscribers := h.subscribers[gameID]
	if gameSubscribers == nil {
		gameSubscribers = make(map[chan gameEvent]struct{})
		h.subscribers[gameID] = gameSubscribers
	}
	gameSubscribers[updates] = struct{}{}
	h.mu.Unlock()

	var once sync.Once
	unsubscribe := func() {
		once.Do(func() {
			h.mu.Lock()
			defer h.mu.Unlock()
			for subscribedGameID, gameSubscribers := range h.subscribers {
				if _, exists := gameSubscribers[updates]; !exists {
					continue
				}
				delete(gameSubscribers, updates)
				if len(gameSubscribers) == 0 {
					delete(h.subscribers, subscribedGameID)
				}
				break
			}
		})
	}
	return updates, unsubscribe
}

func (h *gameEventHub) publish(gameID string, event gameEvent) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.publishLocked(gameID, event)
}

func (h *gameEventHub) moveAndPublish(sourceID, targetID string, event gameEvent) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if sourceID != targetID {
		sourceSubscribers := h.subscribers[sourceID]
		if len(sourceSubscribers) > 0 {
			targetSubscribers := h.subscribers[targetID]
			if targetSubscribers == nil {
				targetSubscribers = make(map[chan gameEvent]struct{}, len(sourceSubscribers))
				h.subscribers[targetID] = targetSubscribers
			}
			for updates := range sourceSubscribers {
				targetSubscribers[updates] = struct{}{}
			}
		}
		delete(h.subscribers, sourceID)
	}
	h.publishLocked(targetID, event)
}

func (h *gameEventHub) publishLocked(gameID string, event gameEvent) {
	for updates := range h.subscribers[gameID] {
		select {
		case updates <- event:
			continue
		default:
		}

		// A subscriber only needs the newest persisted state. Replace an unread
		// event instead of making the mutation request wait for a slow client.
		select {
		case <-updates:
		default:
		}
		select {
		case updates <- event:
		default:
		}
	}
}

func (s *Server) publishGame(g *game.Game) {
	if s.events == nil || g == nil {
		return
	}
	event, err := eventForGame(g)
	if err != nil {
		return
	}
	s.events.publish(g.ID, event)
}

func (s *Server) publishFork(sourceID string, fork *game.Game, messages []string) {
	if s.events == nil || fork == nil {
		return
	}
	event, err := eventForGameMessages(fork, messages)
	if err != nil {
		return
	}
	s.events.moveAndPublish(sourceID, fork.ID, event)
}

func (s *Server) gameEvents(w http.ResponseWriter, r *http.Request) {
	gameID := r.PathValue("id")
	updates, unsubscribe := s.events.subscribe(gameID)
	defer unsubscribe()

	g, err := s.store.GetGame(gameID)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, sql.ErrNoRows) {
			status = http.StatusNotFound
		}
		writeError(w, status, err)
		return
	}
	current, err := eventForGame(g)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErrorMessage(w, http.StatusInternalServerError, "streaming is not supported")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)

	lastVersion := lastEventVersion(r.Header.Get("Last-Event-ID"))
	if current.stateVersion > lastVersion {
		if err := writeGameEvent(w, current); err != nil {
			return
		}
		flusher.Flush()
		lastVersion = current.stateVersion
	} else {
		// Commit the response headers even when the initial state is suppressed.
		flusher.Flush()
	}

	heartbeat := time.NewTicker(gameEventHeartbeatInterval)
	defer heartbeat.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case event := <-updates:
			if event.stateVersion <= lastVersion {
				continue
			}
			if err := writeGameEvent(w, event); err != nil {
				return
			}
			flusher.Flush()
			lastVersion = event.stateVersion
		case <-heartbeat.C:
			if _, err := fmt.Fprint(w, ": heartbeat\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func eventForGame(g *game.Game) (gameEvent, error) {
	return eventForGameMessages(g, nil)
}

func eventForGameMessages(g *game.Game, messages []string) (gameEvent, error) {
	if messages == nil {
		messages = []string{}
	}
	data, err := json.Marshal(gameEventData{
		OK:           true,
		StateVersion: g.StateVersion,
		Game: gameEventGame{
			ID:           g.ID,
			ParentGameID: g.ParentGameID,
			ForkStep:     g.ForkStep,
			Round:        g.Round,
			Phase:        g.Phase,
			ActivePlayer: g.ActivePlayer,
		},
		Decision: game.AgentDecisionForGame(g),
		Messages: messages,
	})
	if err != nil {
		return gameEvent{}, err
	}
	return gameEvent{stateVersion: g.StateVersion, data: data}, nil
}

func lastEventVersion(id string) int64 {
	version, err := strconv.ParseInt(strings.TrimSpace(id), 10, 64)
	if err != nil || version < 0 {
		return 0
	}
	return version
}

func writeGameEvent(w http.ResponseWriter, event gameEvent) error {
	_, err := fmt.Fprintf(w, "event: state\nid: %d\ndata: %s\n\n", event.stateVersion, event.data)
	return err
}

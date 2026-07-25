package server

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"miniswar/internal/game"
	"miniswar/internal/store"
)

func TestGameEventsSendsImmediateCompactStateEvent(t *testing.T) {
	srv, g := newEventTestServer(t)
	recorder, cancel, done := startEventStream(t, srv, g.ID, "")
	awaitEventFlush(t, recorder.flushed)
	cancel()
	awaitEventHandler(t, done)

	if got := recorder.Header().Get("Content-Type"); got != "text/event-stream" {
		t.Fatalf("Content-Type = %q, want text/event-stream", got)
	}
	if got := recorder.Header().Get("Cache-Control"); got != "no-cache" {
		t.Fatalf("Cache-Control = %q, want no-cache", got)
	}

	events := parseStateEvents(t, recorder.Body.String())
	if len(events) != 1 {
		t.Fatalf("got %d events, want 1; body:\n%s", len(events), recorder.Body.String())
	}
	if events[0].event != "state" || events[0].id != strconv.FormatInt(g.StateVersion, 10) {
		t.Fatalf("event framing = event %q, id %q", events[0].event, events[0].id)
	}
	if strings.Contains(events[0].data, "\n") {
		t.Fatalf("event data is not compact JSON: %q", events[0].data)
	}

	var response game.APIResponse
	if err := json.Unmarshal([]byte(events[0].data), &response); err != nil {
		t.Fatalf("decode event data: %v", err)
	}
	if !response.OK || response.Game == nil || response.Game.ID != g.ID {
		t.Fatalf("event response does not contain current game: %+v", response)
	}
	if response.StateVersion != g.StateVersion {
		t.Fatalf("event state version = %d, want %d", response.StateVersion, g.StateVersion)
	}
	if strings.Contains(events[0].data, `"actionHistory"`) {
		t.Fatal("event wake-up payload must not grow with action history")
	}
	if response.Decision == nil {
		t.Fatal("event response is missing the current decision")
	}
	if response.Messages == nil {
		t.Fatal("event response messages must be an empty array, not null")
	}
}

func TestGameEventsSuppressesLastEventIDUntilNewStateIsPublished(t *testing.T) {
	srv, g := newEventTestServer(t)
	recorder, cancel, done := startEventStream(t, srv, g.ID, strconv.FormatInt(g.StateVersion, 10))
	awaitEventFlush(t, recorder.flushed)

	g.StateVersion++
	if err := srv.store.SaveGame(g); err != nil {
		cancel()
		awaitEventHandler(t, done)
		t.Fatal(err)
	}
	srv.publishGame(g)
	awaitEventFlush(t, recorder.flushed)
	cancel()
	awaitEventHandler(t, done)

	events := parseStateEvents(t, recorder.Body.String())
	if len(events) != 1 {
		t.Fatalf("got %d events, want only the published state; body:\n%s", len(events), recorder.Body.String())
	}
	if events[0].id != strconv.FormatInt(g.StateVersion, 10) {
		t.Fatalf("event id = %q, want %d", events[0].id, g.StateVersion)
	}
	var response game.APIResponse
	if err := json.Unmarshal([]byte(events[0].data), &response); err != nil {
		t.Fatal(err)
	}
	if response.Game == nil || response.Game.ID != g.ID || response.StateVersion != g.StateVersion {
		t.Fatalf("published response has stale state: %+v", response)
	}
}

func TestGameEventsPublishesOverHTTP(t *testing.T) {
	srv, g := newEventTestServer(t)
	httpServer := httptest.NewServer(srv.Routes())
	defer httpServer.Close()

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, httpServer.URL+"/api/games/"+g.ID+"/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Last-Event-ID", strconv.FormatInt(g.StateVersion, 10))
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()

	g.StateVersion++
	if err := srv.store.SaveGame(g); err != nil {
		t.Fatal(err)
	}
	srv.publishGame(g)

	reader := bufio.NewReader(response.Body)
	var body strings.Builder
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		body.WriteString(line)
		if line == "\n" {
			break
		}
	}
	events := parseStateEvents(t, body.String())
	if len(events) != 1 || events[0].id != strconv.FormatInt(g.StateVersion, 10) {
		t.Fatalf("network event = %+v, want state version %d; body:\n%s", events, g.StateVersion, body.String())
	}
}

func TestGameEventsMovesSourceSubscriptionToFork(t *testing.T) {
	srv, source := newEventTestServer(t)
	recorder, cancel, done := startEventStream(t, srv, source.ID, strconv.FormatInt(source.StateVersion, 10))
	awaitEventFlush(t, recorder.flushed)

	forkBody := fmt.Sprintf(`{"expectedStateVersion":%d,"playerId":1,"step":0}`, source.StateVersion)
	forkRequestRecorder := rawRequest(srv.Routes(), http.MethodPost, "/api/games/"+source.ID+"/fork", forkBody)
	if forkRequestRecorder.Code != http.StatusAccepted {
		cancel()
		awaitEventHandler(t, done)
		t.Fatalf("fork request status = %d: %s", forkRequestRecorder.Code, forkRequestRecorder.Body.String())
	}
	var requested game.APIResponse
	if err := json.Unmarshal(forkRequestRecorder.Body.Bytes(), &requested); err != nil {
		cancel()
		awaitEventHandler(t, done)
		t.Fatal(err)
	}
	awaitEventFlush(t, recorder.flushed)
	decisionBody := fmt.Sprintf(`{"expectedStateVersion":%d,"playerId":2,"type":"resolve_choice","choice":"accept"}`, requested.StateVersion)
	forkRecorder := rawRequest(srv.Routes(), http.MethodPost, "/api/games/"+source.ID+"/actions", decisionBody)
	if forkRecorder.Code != http.StatusCreated {
		cancel()
		awaitEventHandler(t, done)
		t.Fatalf("fork acceptance status = %d: %s", forkRecorder.Code, forkRecorder.Body.String())
	}
	var forked game.APIResponse
	if err := json.Unmarshal(forkRecorder.Body.Bytes(), &forked); err != nil {
		cancel()
		awaitEventHandler(t, done)
		t.Fatal(err)
	}
	awaitEventFlush(t, recorder.flushed)

	unit := firstUnplacedUnitForPlayer(forked.Game, forked.Game.ActivePlayer)
	x, y := placementPoint(unit.PlayerID)
	placementBody := fmt.Sprintf(`{"expectedStateVersion":%d,"playerId":%d,"unitId":%q,"x":%d,"y":%d}`, forked.StateVersion, unit.PlayerID, unit.ID, x, y)
	placement := rawRequest(srv.Routes(), http.MethodPost, "/api/games/"+forked.Game.ID+"/placements", placementBody)
	if placement.Code != http.StatusOK {
		cancel()
		awaitEventHandler(t, done)
		t.Fatalf("child placement status = %d: %s", placement.Code, placement.Body.String())
	}
	if got := eventSubscriberCount(srv.events, source.ID); got != 1 {
		cancel()
		awaitEventHandler(t, done)
		t.Fatalf("source subscriber count before disconnect = %d, want 1", got)
	}
	if got := eventSubscriberCount(srv.events, forked.Game.ID); got != 0 {
		cancel()
		awaitEventHandler(t, done)
		t.Fatalf("child subscriber count before client handoff = %d, want 0", got)
	}
	cancel()
	awaitEventHandler(t, done)

	events := parseStateEvents(t, recorder.Body.String())
	if len(events) != 2 {
		t.Fatalf("got %d events, want request and fork before client handoff; body:\n%s", len(events), recorder.Body.String())
	}
	for index, event := range events {
		var response game.APIResponse
		if err := json.Unmarshal([]byte(event.data), &response); err != nil {
			t.Fatal(err)
		}
		wantGameID := forked.Game.ID
		if index == 0 {
			wantGameID = source.ID
		}
		if response.Game == nil || response.Game.ID != wantGameID {
			t.Fatalf("event %d game = %#v, want %q", index, response.Game, wantGameID)
		}
		if index == 1 && (response.Game.ParentGameID != source.ID || len(response.Messages) != 1 || !strings.Contains(response.Messages[0], source.ID)) {
			t.Fatalf("fork event lacks origin feedback: %#v", response)
		}
	}
	if got := eventSubscriberCount(srv.events, source.ID); got != 0 {
		t.Fatalf("source subscriber count after disconnect = %d, want 0", got)
	}
	if got := eventSubscriberCount(srv.events, forked.Game.ID); got != 0 {
		t.Fatalf("child subscriber count after disconnect = %d, want 0", got)
	}
}

func TestGameEventsDisconnectRemovesSubscription(t *testing.T) {
	srv, g := newEventTestServer(t)
	recorder, cancel, done := startEventStream(t, srv, g.ID, strconv.FormatInt(g.StateVersion, 10))
	awaitEventFlush(t, recorder.flushed)

	if got := eventSubscriberCount(srv.events, g.ID); got != 1 {
		cancel()
		awaitEventHandler(t, done)
		t.Fatalf("subscriber count while connected = %d, want 1", got)
	}
	cancel()
	awaitEventHandler(t, done)
	if got := eventSubscriberCount(srv.events, g.ID); got != 0 {
		t.Fatalf("subscriber count after disconnect = %d, want 0", got)
	}
}

func TestGameEventHubRetainsLatestUnreadEvent(t *testing.T) {
	hub := newGameEventHub()
	updates, unsubscribe := hub.subscribe("game-1")
	defer unsubscribe()

	hub.publish("game-1", gameEvent{stateVersion: 2, data: []byte(`{"stateVersion":2}`)})
	hub.publish("game-1", gameEvent{stateVersion: 3, data: []byte(`{"stateVersion":3}`)})

	select {
	case event := <-updates:
		if event.stateVersion != 3 {
			t.Fatalf("unread event version = %d, want latest version 3", event.stateVersion)
		}
	case <-time.After(time.Second):
		t.Fatal("publish did not deliver an event")
	}
}

func TestGameEventsDistinguishesMissingGamesFromStoreFailures(t *testing.T) {
	srv, _ := newEventTestServer(t)
	missing := rawRequest(srv.Routes(), http.MethodGet, "/api/games/missing/events", "")
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing game status = %d, want 404", missing.Code)
	}
	if err := srv.store.Close(); err != nil {
		t.Fatal(err)
	}
	failure := rawRequest(srv.Routes(), http.MethodGet, "/api/games/any/events", "")
	if failure.Code != http.StatusInternalServerError {
		t.Fatalf("closed store status = %d, want 500", failure.Code)
	}
}

type eventStreamRecorder struct {
	*httptest.ResponseRecorder
	flushed chan struct{}
}

func (r *eventStreamRecorder) Flush() {
	r.ResponseRecorder.Flush()
	r.flushed <- struct{}{}
}

func newEventTestServer(t *testing.T) (*Server, *game.Game) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "events.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	engine := game.NewEngine(17)
	g, err := engine.NewGame(game.Setup{
		BattlemapID: "old_road",
		Player1:     game.UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5},
		Player2:     game.UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 5},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SaveGame(g); err != nil {
		t.Fatal(err)
	}
	return New(st, engine), g
}

func startEventStream(t *testing.T, srv *Server, gameID, lastEventID string) (*eventStreamRecorder, context.CancelFunc, <-chan struct{}) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodGet, "/api/games/"+gameID+"/events", nil).WithContext(ctx)
	req.SetPathValue("id", gameID)
	if lastEventID != "" {
		req.Header.Set("Last-Event-ID", lastEventID)
	}
	recorder := &eventStreamRecorder{ResponseRecorder: httptest.NewRecorder(), flushed: make(chan struct{}, 4)}
	done := make(chan struct{})
	go func() {
		defer close(done)
		srv.gameEvents(recorder, req)
	}()
	return recorder, cancel, done
}

func awaitEventFlush(t *testing.T, flushed <-chan struct{}) {
	t.Helper()
	select {
	case <-flushed:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for event stream flush")
	}
}

func awaitEventHandler(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("event handler did not stop after disconnect")
	}
}

func eventSubscriberCount(hub *gameEventHub, gameID string) int {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	return len(hub.subscribers[gameID])
}

type parsedStateEvent struct {
	event string
	id    string
	data  string
}

func parseStateEvents(t *testing.T, body string) []parsedStateEvent {
	t.Helper()
	var events []parsedStateEvent
	for _, frame := range strings.Split(strings.TrimSpace(body), "\n\n") {
		if frame == "" || strings.HasPrefix(frame, ":") {
			continue
		}
		var event parsedStateEvent
		for _, line := range strings.Split(frame, "\n") {
			switch {
			case strings.HasPrefix(line, "event: "):
				event.event = strings.TrimPrefix(line, "event: ")
			case strings.HasPrefix(line, "id: "):
				event.id = strings.TrimPrefix(line, "id: ")
			case strings.HasPrefix(line, "data: "):
				event.data = strings.TrimPrefix(line, "data: ")
			}
		}
		if event.event == "" || event.id == "" || event.data == "" {
			t.Fatalf("malformed SSE frame %q", frame)
		}
		events = append(events, event)
	}
	return events
}

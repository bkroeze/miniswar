package store

import (
	"errors"
	"path/filepath"
	"sync"
	"testing"

	"miniswar/internal/game"
)

func TestSaveMutationRejectsStaleStateVersionAtomically(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "state-version.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	g, err := game.NewEngine(1).NewGame(game.Setup{
		BattlemapID: "old_road",
		Player1:     game.UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1},
		Player2:     game.UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SaveGame(g); err != nil {
		t.Fatal(err)
	}
	before, err := game.Snapshot(g)
	if err != nil {
		t.Fatal(err)
	}

	first, err := st.GetGame(g.ID)
	if err != nil {
		t.Fatal(err)
	}
	stale, err := st.GetGame(g.ID)
	if err != nil {
		t.Fatal(err)
	}
	first.Round = 2
	first.StateVersion = 2
	if err := st.SaveMutation(first, 0, before, 1); err != nil {
		t.Fatal(err)
	}
	stale.Round = 99
	stale.StateVersion = 2
	if err := st.SaveMutation(stale, 0, before, 1); !errors.Is(err, ErrStateConflict) {
		t.Fatalf("stale mutation error = %v, want ErrStateConflict", err)
	}

	persisted, err := st.GetGame(g.ID)
	if err != nil {
		t.Fatal(err)
	}
	if persisted.StateVersion != 2 || persisted.Round != 2 {
		t.Fatalf("stale mutation overwrote game: version=%d round=%d", persisted.StateVersion, persisted.Round)
	}
	snapshots, err := st.Snapshots(g.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshots) != 2 || snapshots[0].Index != 0 || snapshots[1].Index != 1 {
		t.Fatalf("conflicted transaction changed normalized steps: %#v", snapshots)
	}
}

func TestConcurrentSaveMutationReturnsStateConflict(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "concurrent-state-version.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	g, err := game.NewEngine(1).NewGame(game.Setup{
		BattlemapID: "old_road",
		Player1:     game.UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1},
		Player2:     game.UnitSetup{BaseWidthMM: 25, BaseDepthMM: 25, Count: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SaveGame(g); err != nil {
		t.Fatal(err)
	}
	before, err := game.Snapshot(g)
	if err != nil {
		t.Fatal(err)
	}

	start := make(chan struct{})
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for round := 2; round <= 3; round++ {
		candidate := *g
		candidate.Round = round
		candidate.StateVersion = 2
		wg.Add(1)
		go func(candidate game.Game, actionIndex int) {
			defer wg.Done()
			<-start
			results <- st.SaveMutation(&candidate, actionIndex, before, 1)
		}(candidate, round)
	}
	close(start)
	wg.Wait()
	close(results)

	var succeeded, conflicted int
	for err := range results {
		switch {
		case err == nil:
			succeeded++
		case errors.Is(err, ErrStateConflict):
			conflicted++
		default:
			t.Fatalf("concurrent mutation error = %v, want ErrStateConflict", err)
		}
	}
	if succeeded != 1 || conflicted != 1 {
		t.Fatalf("concurrent results = %d succeeded, %d conflicted", succeeded, conflicted)
	}
}

package store

import (
	"errors"
	"path/filepath"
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
	if len(snapshots) != 1 || snapshots[0].Index != 0 {
		t.Fatalf("conflicted transaction changed snapshots: %#v", snapshots)
	}
}

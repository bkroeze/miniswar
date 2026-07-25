package store

import (
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"miniswar/internal/game"
)

func TestOpenCreatesMissingParentDirectory(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "storage", "nested", "miniswar.sqlite")

	st, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	if _, err := os.Stat(filepath.Dir(dbPath)); err != nil {
		t.Fatalf("database parent directory was not created: %v", err)
	}
}

func TestEnsureSQLiteParentDirSkipsSQLiteDSNs(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "missing")

	if err := ensureSQLiteParentDir("file:" + filepath.Join(dir, "miniswar.sqlite")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("file: DSN parent directory stat error = %v, want not exist", err)
	}

	if err := ensureSQLiteParentDir(":memory:"); err != nil {
		t.Fatal(err)
	}
}

func TestOpenConfiguresSQLiteBusyTimeout(t *testing.T) {
	st, err := Open("file:" + filepath.Join(t.TempDir(), "busy.sqlite") + "?_pragma=busy_timeout(1)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	var timeout int
	if err := st.db.QueryRow(`pragma busy_timeout`).Scan(&timeout); err != nil {
		t.Fatal(err)
	}
	if timeout != 5000 {
		t.Fatalf("busy timeout = %d, want 5000", timeout)
	}
}

func TestSQLiteDSNReplacesEnforcedPragmas(t *testing.T) {
	dsn := sqliteDSN("file:test.sqlite?cache=shared&_pragma=busy_timeout(1)&_pragma=main.busy_timeout(2)&_pragma=foreign_keys(0)&_pragma=main.foreign_keys(0)&_pragma=main.journal_mode(WAL)")
	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	pragmas := parsed.Query()["_pragma"]
	counts := map[string]int{}
	values := map[string]string{}
	for _, pragma := range pragmas {
		name := sqlitePragmaName(pragma)
		counts[name]++
		values[name] = pragma
	}
	if counts["busy_timeout"] != 1 || values["busy_timeout"] != "busy_timeout(5000)" {
		t.Fatalf("busy-timeout pragmas = %v", pragmas)
	}
	if counts["foreign_keys"] != 1 || values["foreign_keys"] != "foreign_keys(1)" {
		t.Fatalf("foreign-key pragmas = %v", pragmas)
	}
	if counts["journal_mode"] != 1 {
		t.Fatalf("unrelated pragmas were not preserved: %v", pragmas)
	}
}

func TestOpenExistingDatabasePreservesUserCreatedRows(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "storage", "miniswar.sqlite")
	st, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}

	battlemap, err := st.CreateBattlemap(game.Battlemap{
		Name:     "Campaign Field",
		WidthMM:  900,
		HeightMM: 600,
	})
	if err != nil {
		t.Fatal(err)
	}
	template, err := st.CreateArmyTemplate("Campaign Template", 300)
	if err != nil {
		t.Fatal(err)
	}
	army, err := st.CreateArmy("Campaign Army", 300)
	if err != nil {
		t.Fatal(err)
	}
	savedGame := &game.Game{
		ID:        "campaign-game",
		CreatedAt: time.Now().UTC(),
		Battlemap: battlemap,
	}
	if err := st.SaveGame(savedGame); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reopened.Close() })

	if _, err := reopened.GetBattlemap(battlemap.ID); err != nil {
		t.Fatalf("user battlemap was not preserved: %v", err)
	}
	if _, err := reopened.GetArmyTemplate(template.ID); err != nil {
		t.Fatalf("user army template was not preserved: %v", err)
	}
	if _, err := reopened.GetArmy(army.ID); err != nil {
		t.Fatalf("user army was not preserved: %v", err)
	}
	if _, err := reopened.GetGame(savedGame.ID); err != nil {
		t.Fatalf("user game was not preserved: %v", err)
	}
}
func TestOpenMigratesRosterAndRaceColumnsWithoutReplacingExistingRows(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "legacy.sqlite")
	st, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	template, err := st.CreateArmyTemplate("Legacy Template", 200)
	if err != nil {
		t.Fatal(err)
	}
	army, err := st.CreateArmy("Legacy Army", 200)
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := st.CatalogUnits("", "")
	if err != nil {
		t.Fatal(err)
	}
	template, err = st.AddTemplateUnit(template.ID, catalog[0].ID, "Legacy Template Line", 1)
	if err != nil {
		t.Fatal(err)
	}
	army, err = st.AddArmyUnit(army.ID, catalog[0].ID, "Legacy Army Line", 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	db, err := sql.Open("sqlite", sqliteDSN(dbPath))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`alter table army_template_units drop column attached_to_unit_id`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`alter table army_units drop column attached_to_unit_id`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`alter table catalog_units drop column race`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`alter table game_player_access drop column redemption_key_hash`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`alter table game_player_access drop column selected_game_id`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
insert into catalog_units(
  id, unit_name, nation, a, m, f, s, d, cd, h, pts, base, base_width_mm, base_depth_mm,
  special_json, equipment_json, source_hash, created_at, updated_at
) values (
  'legacy-unit', 'Legacy Beast', 'Legacy Nation', 1, 2, 3, 4, 5, 6, 7, 8, '25 x 25', 25, 25,
  '[]', '[]', 'legacy-hash', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'
)`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reopened.Close() })
	for _, check := range []struct {
		table  string
		column string
	}{
		{"catalog_units", "race"},
		{"game_player_access", "redemption_key_hash"},
		{"game_player_access", "selected_game_id"},
		{"army_template_units", "attached_to_unit_id"},
		{"army_units", "attached_to_unit_id"},
	} {
		hasColumn, err := reopened.tableHasColumn(check.table, check.column)
		if err != nil {
			t.Fatal(err)
		}
		if !hasColumn {
			t.Fatalf("%s missing migrated %s column", check.table, check.column)
		}
	}
	if got, err := reopened.GetArmyTemplate(template.ID); err != nil || got.Name != template.Name || len(got.Units) != 1 {
		t.Fatalf("legacy template after migration = %#v, %v", got, err)
	}
	if got, err := reopened.GetArmy(army.ID); err != nil || got.Name != army.Name || len(got.Units) != 1 {
		t.Fatalf("legacy army after migration = %#v, %v", got, err)
	}
	if got, err := reopened.GetCatalogUnit("legacy-unit"); err != nil || got.Nation != "Legacy Nation" || got.Race != "Legacy Nation" {
		t.Fatalf("legacy catalog unit after race migration = %#v, %v", got, err)
	}
}

package store

import (
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"miniswar/internal/game"
)

func TestCatalogImportAndFilters(t *testing.T) {
	st := openTestStore(t)
	units, err := st.CatalogUnits("", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(units) != 106 {
		t.Fatalf("catalog has %d units, want 106", len(units))
	}

	filters, err := st.CatalogFilters()
	if err != nil {
		t.Fatal(err)
	}
	if !contains(filters["nations"], "Dwarf") {
		t.Fatalf("filters missing Dwarf nation: %#v", filters["nations"])
	}
	if !contains(filters["terrains"], "Dwarf City") {
		t.Fatalf("filters missing Dwarf City terrain")
	}

	dwarves, err := st.CatalogUnits("Dwarf", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(dwarves) != 22 {
		t.Fatalf("Dwarf catalog count = %d, want 22", len(dwarves))
	}
	if dwarves[0].UnitName != "Barghest" {
		t.Fatalf("catalog not sorted by name, first = %q", dwarves[0].UnitName)
	}
}

func TestCatalogRaceDefaultsAndExplicitOverrides(t *testing.T) {
	st := openTestStore(t)
	if got := catalogUnitNamed(t, st, "Dwarf", "Dwarf Warrior"); got.Race != "Dwarf" {
		t.Fatalf("default race = %q, want nation %q", got.Race, got.Nation)
	}
	for _, want := range []struct {
		nation string
		name   string
		race   string
	}{
		{"Dwarf", "Indrik", "Indrik"},
		{"Dwarf", "Eachy", "Eachy"},
		{"Dwarf", "Barghest", "Barghest"},
		{"Human", "Ogre", "Ogre"},
		{"Human", "Ogre Linebreaker", "Ogre"},
		{"Human", "Buggane", "Buggane"},
		{"Human", "Giant", "Giant"},
		{"Elf", "Lindwurm", "Lindwurm"},
		{"Elf", "Giant Spider", "Giant Spider"},
		{"Elf", "Wulver", "Wulver"},
		{"Orc", "Wolf", "Wolf"},
		{"Orc", "Goblin Wolf Rider", "Goblin"},
		{"Orc", "Goblin Wolf Rider Scout", "Goblin"},
		{"Orc", "Goblin Light Catapult", "Goblin"},
		{"Orc", "Troll", "Troll"},
		{"Orc", "Knucker", "Knucker"},
		{"Unaligned", "Gargoyle", "Gargoyle"},
		{"Unaligned", "Bodach", "Bodach"},
	} {
		got := catalogUnitNamed(t, st, want.nation, want.name)
		if got.Nation != want.nation || got.Race != want.race {
			t.Errorf("%s catalog identity = nation %q race %q, want nation %q race %q", want.name, got.Nation, got.Race, want.nation, want.race)
		}
	}
}

func TestTemplateRosterAndArmyUnitSetup(t *testing.T) {
	st := openTestStore(t)
	catalog, err := st.CatalogUnits("Dwarf", "")
	if err != nil {
		t.Fatal(err)
	}
	unit := catalog[0]

	tpl, err := st.CreateArmyTemplate("Dwarf Patrol", 200)
	if err != nil {
		t.Fatal(err)
	}
	tpl, err = st.AddTemplateUnit(tpl.ID, unit.ID, "Stone Watch", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(tpl.Units) != 1 {
		t.Fatalf("template units = %d, want 1", len(tpl.Units))
	}
	if tpl.Units[0].MiniCount != 3 {
		t.Fatalf("default mini count = %d, want one 50x50 rank of 3", tpl.Units[0].MiniCount)
	}
	if tpl.TotalPoints != unit.Pts*tpl.Units[0].MiniCount {
		t.Fatalf("template points = %d, want %d", tpl.TotalPoints, unit.Pts*tpl.Units[0].MiniCount)
	}

	army, err := st.CreateArmyFromTemplate(tpl.ID, "Campaign Patrol")
	if err != nil {
		t.Fatal(err)
	}
	if len(army.Units) != 1 {
		t.Fatalf("army units = %d, want 1", len(army.Units))
	}
	line := army.Units[0]
	if line.Moniker != "Stone Watch" {
		t.Fatalf("moniker = %q, want Stone Watch", line.Moniker)
	}
	if line.CurrentHealth != unit.H || line.MaxHealth != unit.H {
		t.Fatalf("health = %d/%d, want %d/%d", line.CurrentHealth, line.MaxHealth, unit.H, unit.H)
	}

	setups, err := st.ArmyUnitSetups(army.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(setups) != 1 {
		t.Fatalf("setups = %d, want 1", len(setups))
	}
	setup := setups[0]
	if setup.Name != "Stone Watch" || setup.CatalogUnitID != unit.ID || setup.ArmyID != army.ID || setup.ArmyUnitID != line.ID {
		t.Fatalf("setup did not preserve roster identity: %#v", setup)
	}
	if setup.Stats.Pts != unit.Pts || setup.MaxHealth != unit.H || setup.CurrentHealth != unit.H {
		t.Fatalf("setup did not preserve stats/health: %#v", setup)
	}
}

func TestForeignKeysRejectOrphanArmyUnits(t *testing.T) {
	st := openTestStore(t)
	catalog, err := st.CatalogUnits("Dwarf", "")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := st.AddArmyUnit("missing-army", catalog[0].ID, "Orphan", 1); err == nil {
		t.Fatal("expected foreign key error")
	}
	var count int
	if err := st.db.QueryRow(`select count(*) from army_units where army_id = ?`, "missing-army").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("orphan rows = %d, want 0", count)
	}
}

func TestInMemoryStoreCatalogReadersShareSchema(t *testing.T) {
	st, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	units, err := st.CatalogUnits("Dwarf", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(units) == 0 {
		t.Fatal("expected in-memory catalog units")
	}
	if len(units[0].Terrain) == 0 {
		t.Fatalf("expected catalog terrain for %s", units[0].ID)
	}
}

func TestDefaultMiniCountUsesOneRank(t *testing.T) {
	st := openTestStore(t)
	units, err := st.CatalogUnits("Dwarf", "")
	if err != nil {
		t.Fatal(err)
	}
	var infantry CatalogUnit
	for _, unit := range units {
		if unit.BaseWidthMM == 25 && unit.BaseDepthMM == 25 {
			infantry = unit
			break
		}
	}
	if infantry.ID == "" {
		t.Fatal("missing 25x25 infantry fixture")
	}
	tpl, err := st.CreateArmyTemplate("Rank Defaults", 100)
	if err != nil {
		t.Fatal(err)
	}
	tpl, err = st.AddTemplateUnit(tpl.ID, infantry.ID, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if tpl.Units[0].MiniCount != 5 {
		t.Fatalf("default mini count = %d, want one 25x25 rank of 5", tpl.Units[0].MiniCount)
	}
	if tpl.TotalPoints != infantry.Pts*5 {
		t.Fatalf("template points = %d, want %d", tpl.TotalPoints, infantry.Pts*5)
	}

	tpl, err = st.UpdateTemplateUnit(tpl.ID, tpl.Units[0].ID, tpl.Units[0].DefaultMoniker, 7)
	if err != nil {
		t.Fatal(err)
	}
	if tpl.TotalPoints != infantry.Pts*7 {
		t.Fatalf("updated template points = %d, want %d", tpl.TotalPoints, infantry.Pts*7)
	}
}

func TestOfficerDefaultMiniCountIsOneAndStandaloneUpdatesRemainExplicit(t *testing.T) {
	st := openTestStore(t)
	champion := catalogUnitNamed(t, st, "Dwarf", "Dwarf Champion")
	commander := catalogUnitNamed(t, st, "Human", "Human Captain")

	template, err := st.CreateArmyTemplate("Officer Defaults", 500)
	if err != nil {
		t.Fatal(err)
	}
	template, err = st.AddTemplateUnit(template.ID, champion.ID, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := template.Units[0].MiniCount; got != 1 {
		t.Fatalf("default Champion mini count = %d, want 1", got)
	}

	army, err := st.CreateArmy("Officer Defaults", 500)
	if err != nil {
		t.Fatal(err)
	}
	army, err = st.AddArmyUnit(army.ID, commander.ID, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := army.Units[0].MiniCount; got != 1 {
		t.Fatalf("default Command (X) mini count = %d, want 1", got)
	}
	army, err = st.UpdateArmyUnit(army.ID, army.Units[0].ID, "Captain's Retinue", 3, commander.H)
	if err != nil {
		t.Fatal(err)
	}
	if got := army.Units[0].MiniCount; got != 3 {
		t.Fatalf("explicit standalone officer mini count = %d, want 3", got)
	}
}

func TestOfficerJoinAndLeavePersistUnitOfOne(t *testing.T) {
	st := openTestStore(t)
	parentCatalog := catalogUnitNamed(t, st, "Dwarf", "Dwarf Warrior")
	championCatalog := catalogUnitNamed(t, st, "Dwarf", "Dwarf Champion")

	army, err := st.CreateArmy("Join and Leave", 500)
	if err != nil {
		t.Fatal(err)
	}
	army, err = st.AddArmyUnit(army.ID, parentCatalog.ID, "Parent", 4)
	if err != nil {
		t.Fatal(err)
	}
	parentID := army.Units[0].ID
	army, err = st.AddArmyUnit(army.ID, championCatalog.ID, "Champion", 0)
	if err != nil {
		t.Fatal(err)
	}
	officerID := army.Units[1].ID

	army, err = st.UpdateArmyUnitAttached(army.ID, officerID, "Champion", 1, championCatalog.H, &parentID)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := st.GetArmy(army.ID)
	if err != nil {
		t.Fatal(err)
	}
	joined := reloaded.Units[1]
	if joined.MiniCount != 1 || joined.AttachedToUnitID == nil || *joined.AttachedToUnitID != parentID {
		t.Fatalf("persisted joined officer = %#v, want count 1 attached to %q", joined, parentID)
	}

	army, err = st.UpdateArmyUnitAttached(army.ID, officerID, "Champion", 1, championCatalog.H, nil)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err = st.GetArmy(army.ID)
	if err != nil {
		t.Fatal(err)
	}
	left := reloaded.Units[1]
	if left.MiniCount != 1 || left.AttachedToUnitID != nil {
		t.Fatalf("persisted detached officer = %#v, want standalone unit of one", left)
	}
}

func TestAttachmentRejectsDuplicateOfficerAndCharacterParent(t *testing.T) {
	st := openTestStore(t)
	parentCatalog := catalogUnitNamed(t, st, "Dwarf", "Dwarf Warrior")
	championCatalog := catalogUnitNamed(t, st, "Dwarf", "Dwarf Champion")
	commanderCatalog := catalogUnitNamed(t, st, "Human", "Human Captain")
	humanChampionCatalog := catalogUnitNamed(t, st, "Human", "Human Champion")

	template, err := st.CreateArmyTemplate("One Officer", 500)
	if err != nil {
		t.Fatal(err)
	}
	template, err = st.AddTemplateUnit(template.ID, parentCatalog.ID, "Parent", 4)
	if err != nil {
		t.Fatal(err)
	}
	parentID := template.Units[0].ID
	template, err = st.AddTemplateUnitAttached(template.ID, championCatalog.ID, "Champion", 1, &parentID)
	if err != nil {
		t.Fatal(err)
	}
	assertInvalidAttachment(t, func() error {
		_, err := st.AddTemplateUnitAttached(template.ID, commanderCatalog.ID, "Commander", 1, &parentID)
		return err
	}, "cannot have more than one attached officer")

	army, err := st.CreateArmy("Character Parent", 500)
	if err != nil {
		t.Fatal(err)
	}
	army, err = st.AddArmyUnit(army.ID, commanderCatalog.ID, "Commander", 1)
	if err != nil {
		t.Fatal(err)
	}
	characterParentID := army.Units[0].ID
	assertInvalidAttachment(t, func() error {
		_, err := st.AddArmyUnitAttached(army.ID, humanChampionCatalog.ID, "Champion", 1, &characterParentID)
		return err
	}, "cannot attach to character parent")
}

func TestAttachmentsPersistRemapAndComposeGameSetup(t *testing.T) {
	st := openTestStore(t)
	parentCatalog := catalogUnitNamed(t, st, "Dwarf", "Dwarf Warrior")
	championCatalog := catalogUnitNamed(t, st, "Dwarf", "Dwarf Champion")

	template, err := st.CreateArmyTemplate("Attached Patrol", 300)
	if err != nil {
		t.Fatal(err)
	}
	template, err = st.AddTemplateUnit(template.ID, parentCatalog.ID, "Stone Guard", 4)
	if err != nil {
		t.Fatal(err)
	}
	templateParentID := template.Units[0].ID
	template, err = st.AddTemplateUnitAttached(template.ID, championCatalog.ID, "Thane", 1, &templateParentID)
	if err != nil {
		t.Fatal(err)
	}
	if got := template.Units[1].AttachedToUnitID; got == nil || *got != templateParentID {
		t.Fatalf("template attachment parent = %#v, want %q", got, templateParentID)
	}
	if want := parentCatalog.Pts*4 + championCatalog.Pts; template.TotalPoints != want {
		t.Fatalf("template points = %d, want parent plus attachment %d", template.TotalPoints, want)
	}
	reloadedTemplate, err := st.GetArmyTemplate(template.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := reloadedTemplate.Units[1].AttachedToUnitID; got == nil || *got != templateParentID {
		t.Fatalf("persisted template attachment parent = %#v, want %q", got, templateParentID)
	}

	army, err := st.CreateArmyFromTemplate(template.ID, "Campaign Patrol")
	if err != nil {
		t.Fatal(err)
	}
	var parent, attached ArmyUnit
	for _, line := range army.Units {
		switch line.CatalogUnitID {
		case parentCatalog.ID:
			parent = line
		case championCatalog.ID:
			attached = line
		}
	}
	if parent.ID == "" || attached.ID == "" {
		t.Fatalf("copied army lines = %#v", army.Units)
	}
	if attached.AttachedToUnitID == nil || *attached.AttachedToUnitID != parent.ID {
		t.Fatalf("copied attachment parent = %#v, want remapped army line %q", attached.AttachedToUnitID, parent.ID)
	}
	if *attached.AttachedToUnitID == templateParentID {
		t.Fatal("copied attachment retained template line ID")
	}
	if want := parentCatalog.Pts*4 + championCatalog.Pts; army.TotalPoints != want {
		t.Fatalf("army points = %d, want parent plus attachment %d", army.TotalPoints, want)
	}

	setups, err := st.ArmyUnitSetups(army.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(setups) != 1 {
		t.Fatalf("standalone setups = %d, want only parent setup", len(setups))
	}
	setup := setups[0]
	if setup.Count != 4 || setup.Nation != "Dwarf" || setup.Race != "Dwarf" || setup.ArmyUnitID != parent.ID {
		t.Fatalf("parent setup = %#v", setup)
	}
	if len(setup.Attachments) != 1 {
		t.Fatalf("setup attachments = %#v", setup.Attachments)
	}
	mini := setup.Attachments[0]
	if mini.Name != "Thane" || mini.CatalogUnitID != championCatalog.ID || mini.ArmyUnitID != attached.ID || mini.Nation != "Dwarf" || mini.Race != "Dwarf" {
		t.Fatalf("attachment profile identity = %#v", mini)
	}
	if mini.Stats != (game.UnitStats{A: championCatalog.A, M: championCatalog.M, F: championCatalog.F, S: championCatalog.S, D: championCatalog.D, CD: championCatalog.CD, H: championCatalog.H, Pts: championCatalog.Pts}) {
		t.Fatalf("attachment stats = %#v", mini.Stats)
	}
	if mini.MaxHealth != championCatalog.H || mini.CurrentHealth != championCatalog.H || len(mini.Special) == 0 || len(mini.Equipment) == 0 {
		t.Fatalf("attachment profile data = %#v", mini)
	}
}

func TestAttachmentValidation(t *testing.T) {

	st := openTestStore(t)
	parentCatalog := catalogUnitNamed(t, st, "Dwarf", "Dwarf Warrior")
	championCatalog := catalogUnitNamed(t, st, "Dwarf", "Dwarf Champion")
	foreignChampion := catalogUnitNamed(t, st, "Human", "Human Champion")
	foreignCommander := catalogUnitNamed(t, st, "Human", "Human Captain")

	template, err := st.CreateArmyTemplate("Validation", 500)
	if err != nil {
		t.Fatal(err)
	}
	template, err = st.AddTemplateUnit(template.ID, parentCatalog.ID, "Parent", 4)
	if err != nil {
		t.Fatal(err)
	}
	parentID := template.Units[0].ID

	assertInvalidAttachment(t, func() error {
		_, err := st.AddTemplateUnitAttached(template.ID, championCatalog.ID, "Lost", 1, new("missing-parent"))
		return err
	}, "does not exist in the same roster")
	assertInvalidAttachment(t, func() error {
		_, err := st.AddTemplateUnitAttached(template.ID, parentCatalog.ID, "Not a character", 1, &parentID)
		return err
	}, "must have Champion or Command")
	assertInvalidAttachment(t, func() error {
		_, err := st.AddTemplateUnitAttached(template.ID, foreignChampion.ID, "Wrong race", 1, &parentID)
		return err
	}, "has race")
	assertInvalidAttachment(t, func() error {
		_, err := st.AddTemplateUnitAttached(template.ID, championCatalog.ID, "Too many", 2, &parentID)
		return err
	}, "exactly one figure")

	template, err = st.AddTemplateUnitAttached(template.ID, foreignCommander.ID, "Foreign Commander", 1, &parentID)
	if err != nil {
		t.Fatalf("cross-nation commander should be valid: %v", err)
	}
	commanderID := template.Units[len(template.Units)-1].ID
	assertInvalidAttachment(t, func() error {
		_, err := st.UpdateTemplateUnitAttached(template.ID, commanderID, "Foreign Commander", 1, &commanderID)
		return err
	}, "cannot attach to itself")
	assertInvalidAttachment(t, func() error {
		_, err := st.AddTemplateUnitAttached(template.ID, championCatalog.ID, "Nested", 1, &commanderID)
		return err
	}, "cannot be nested or cyclic")
	assertInvalidAttachment(t, func() error {
		_, err := st.DeleteTemplateUnit(template.ID, parentID)
		return err
	}, "while")
	assertInvalidAttachment(t, func() error {
		_, err := st.UpdateTemplateUnit(template.ID, parentID, "Parent", 20)
		return err
	}, "exceeding base maximum")

	reloaded, err := st.GetArmyTemplate(template.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Units[0].MiniCount != 4 {
		t.Fatalf("failed validation mutated parent count to %d", reloaded.Units[0].MiniCount)
	}

	army, err := st.CreateArmy("Army Validation", 500)
	if err != nil {
		t.Fatal(err)
	}
	army, err = st.AddArmyUnit(army.ID, parentCatalog.ID, "Army Parent", 4)
	if err != nil {
		t.Fatal(err)
	}
	armyParentID := army.Units[0].ID
	army, err = st.AddArmyUnitAttached(army.ID, championCatalog.ID, "Army Champion", 1, &armyParentID)
	if err != nil {
		t.Fatal(err)
	}
	armyChampionID := army.Units[1].ID
	assertInvalidAttachment(t, func() error {
		_, err := st.UpdateArmyUnit(army.ID, armyParentID, "Army Parent", 20, parentCatalog.H)
		return err
	}, "exceeding base maximum")
	assertInvalidAttachment(t, func() error {
		_, err := st.DeleteArmyUnit(army.ID, armyParentID)
		return err
	}, "while")
	army, err = st.UpdateArmyUnitAttached(army.ID, armyChampionID, "Army Champion", 1, championCatalog.H, nil)
	if err != nil {
		t.Fatal(err)
	}
	army, err = st.DeleteArmyUnit(army.ID, armyParentID)
	if err != nil {
		t.Fatalf("detached character should allow parent deletion: %v", err)
	}
	if len(army.Units) != 1 || army.Units[0].ID != armyChampionID || army.Units[0].AttachedToUnitID != nil {
		t.Fatalf("detached standalone character = %#v", army.Units)
	}
}

func TestAttachmentRaceAndCommandPrecedence(t *testing.T) {
	st := openTestStore(t)
	dwarfParent := catalogUnitNamed(t, st, "Dwarf", "Dwarf Warrior")
	dwarfChampion := catalogUnitNamed(t, st, "Dwarf", "Dwarf Champion")
	indrik := catalogUnitNamed(t, st, "Dwarf", "Indrik")
	dualRoleCommander := catalogUnitNamed(t, st, "Human", "Human King")
	goblinChampion := catalogUnitNamed(t, st, "Goblin", "Goblin Champion")
	orcGoblinRider := catalogUnitNamed(t, st, "Orc", "Goblin Wolf Rider")

	mixedSpecies, err := st.CreateArmyTemplate("Mixed Species", 500)
	if err != nil {
		t.Fatal(err)
	}
	mixedSpecies, err = st.AddTemplateUnit(mixedSpecies.ID, indrik.ID, "Indrik Parent", 1)
	if err != nil {
		t.Fatal(err)
	}
	indrikParentID := mixedSpecies.Units[0].ID
	assertInvalidAttachment(t, func() error {
		_, err := st.AddTemplateUnitAttached(mixedSpecies.ID, dwarfChampion.ID, "Dwarf Champion", 1, &indrikParentID)
		return err
	}, `has race "Dwarf"`)

	sameSpecies, err := st.CreateArmyTemplate("Same Species", 500)
	if err != nil {
		t.Fatal(err)
	}
	sameSpecies, err = st.AddTemplateUnit(sameSpecies.ID, orcGoblinRider.ID, "Orc Nation Goblins", 1)
	if err != nil {
		t.Fatal(err)
	}
	goblinParentID := sameSpecies.Units[0].ID
	if _, err := st.AddTemplateUnitAttached(sameSpecies.ID, goblinChampion.ID, "Goblin Champion", 1, &goblinParentID); err != nil {
		t.Fatalf("Champion of the same race must attach across nations: %v", err)
	}

	commandPrecedence, err := st.CreateArmyTemplate("Command Precedence", 500)
	if err != nil {
		t.Fatal(err)
	}
	commandPrecedence, err = st.AddTemplateUnit(commandPrecedence.ID, dwarfParent.ID, "Dwarf Parent", 4)
	if err != nil {
		t.Fatal(err)
	}
	dwarfParentID := commandPrecedence.Units[0].ID
	commandPrecedence, err = st.AddTemplateUnitAttached(commandPrecedence.ID, dualRoleCommander.ID, "Foreign King", 1, &dwarfParentID)
	if err != nil {
		t.Fatalf("dual Command+Champion must use Command cross-race eligibility: %v", err)
	}
	if got := commandPrecedence.Units[1].CatalogUnit.Race; got != "Human" {
		t.Fatalf("dual-role attachment race = %q, want Human", got)
	}
}

func TestConcurrentAttachmentGraphMutationsAreAtomic(t *testing.T) {
	st := openTestStore(t)
	parentCatalog := catalogUnitNamed(t, st, "Dwarf", "Dwarf Warrior")
	championCatalog := catalogUnitNamed(t, st, "Dwarf", "Dwarf Champion")

	t.Run("template capacity", func(t *testing.T) {
		template, err := st.CreateArmyTemplate("Concurrent Template", 500)
		if err != nil {
			t.Fatal(err)
		}
		template, err = st.AddTemplateUnit(template.ID, parentCatalog.ID, "Parent", 19)
		if err != nil {
			t.Fatal(err)
		}
		parentID := template.Units[0].ID
		start := make(chan struct{})
		results := make(chan error, 2)
		var workers sync.WaitGroup
		for range 2 {
			workers.Add(1)
			go func() {
				defer workers.Done()
				<-start
				_, err := st.AddTemplateUnitAttached(template.ID, championCatalog.ID, "Champion", 1, &parentID)
				results <- err
			}()
		}
		close(start)
		workers.Wait()
		close(results)
		assertOneConcurrentAttachment(t, results)
		got, err := st.GetArmyTemplate(template.ID)
		if err != nil {
			t.Fatal(err)
		}
		if err := validateTemplateAttachments(got.Units); err != nil {
			t.Fatalf("concurrent template result is invalid: %v", err)
		}
	})

	t.Run("army capacity", func(t *testing.T) {
		army, err := st.CreateArmy("Concurrent Army", 500)
		if err != nil {
			t.Fatal(err)
		}
		army, err = st.AddArmyUnit(army.ID, parentCatalog.ID, "Parent", 19)
		if err != nil {
			t.Fatal(err)
		}
		parentID := army.Units[0].ID
		start := make(chan struct{})
		results := make(chan error, 2)
		var workers sync.WaitGroup
		for range 2 {
			workers.Add(1)
			go func() {
				defer workers.Done()
				<-start
				_, err := st.AddArmyUnitAttached(army.ID, championCatalog.ID, "Champion", 1, &parentID)
				results <- err
			}()
		}
		close(start)
		workers.Wait()
		close(results)
		assertOneConcurrentAttachment(t, results)
		got, err := st.GetArmy(army.ID)
		if err != nil {
			t.Fatal(err)
		}
		if err := validateArmyAttachments(got.Units); err != nil {
			t.Fatalf("concurrent army result is invalid: %v", err)
		}
	})

	t.Run("attach versus parent delete", func(t *testing.T) {
		template, err := st.CreateArmyTemplate("Concurrent Graph", 500)
		if err != nil {
			t.Fatal(err)
		}
		template, err = st.AddTemplateUnit(template.ID, parentCatalog.ID, "Parent", 4)
		if err != nil {
			t.Fatal(err)
		}
		parentID := template.Units[0].ID
		start := make(chan struct{})
		results := make(chan error, 2)
		var workers sync.WaitGroup
		workers.Add(2)
		go func() {
			defer workers.Done()
			<-start
			_, err := st.AddTemplateUnitAttached(template.ID, championCatalog.ID, "Champion", 1, &parentID)
			results <- err
		}()
		go func() {
			defer workers.Done()
			<-start
			_, err := st.DeleteTemplateUnit(template.ID, parentID)
			results <- err
		}()
		close(start)
		workers.Wait()
		close(results)
		successes := 0
		for err := range results {
			if err == nil {
				successes++
			} else if !errors.Is(err, ErrInvalidAttachment) {
				t.Fatalf("concurrent graph mutation returned %v", err)
			}
		}
		if successes != 1 {
			t.Fatalf("successful concurrent graph mutations = %d, want 1", successes)
		}
		got, err := st.GetArmyTemplate(template.ID)
		if err != nil {
			t.Fatal(err)
		}
		if err := validateTemplateAttachments(got.Units); err != nil {
			t.Fatalf("concurrent graph result is dangling: %v", err)
		}
	})
}

func assertOneConcurrentAttachment(t *testing.T, results <-chan error) {
	t.Helper()
	successes := 0
	invalid := 0
	for err := range results {
		switch {
		case err == nil:
			successes++
		case errors.Is(err, ErrInvalidAttachment):
			invalid++
		default:
			t.Fatalf("concurrent attachment returned %v", err)
		}
	}
	if successes != 1 || invalid != 1 {
		t.Fatalf("concurrent attachments = %d successful, %d invalid; want 1 and 1", successes, invalid)
	}
}

func catalogUnitNamed(t *testing.T, st *Store, nation, name string) CatalogUnit {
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
	return CatalogUnit{}
}

func assertInvalidAttachment(t *testing.T, operation func() error, messagePart string) {
	t.Helper()
	err := operation()
	if !errors.Is(err, ErrInvalidAttachment) {
		t.Fatalf("error = %v, want ErrInvalidAttachment", err)
	}
	if !strings.Contains(err.Error(), messagePart) {
		t.Fatalf("error = %q, want text %q", err, messagePart)
	}
}

func openTestStore(t *testing.T) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func contains(values []string, needle string) bool {
	for _, value := range values {
		if value == needle {
			return true
		}
	}
	return false
}

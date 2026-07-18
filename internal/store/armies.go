package store

import (
	"crypto/sha1"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"miniswar/internal/game"
)

var (
	ErrInvalidAttachment = fmt.Errorf("invalid attachment")
	parameterizedAbility = regexp.MustCompile(`^(.+?)\s*\(\s*([0-9]+)\s*\)$`)
)

type CatalogUnit struct {
	ID          string   `json:"id"`
	UnitName    string   `json:"unitName"`
	Nation      string   `json:"nation"`
	Race        string   `json:"race"`
	Terrain     []string `json:"terrain"`
	A           int      `json:"a"`
	M           int      `json:"m"`
	F           int      `json:"f"`
	S           int      `json:"s"`
	D           int      `json:"d"`
	CD          int      `json:"cd"`
	H           int      `json:"h"`
	Pts         int      `json:"pts"`
	Base        string   `json:"base"`
	BaseWidthMM int      `json:"baseWidthMm"`
	BaseDepthMM int      `json:"baseDepthMm"`
	Special     []string `json:"special"`
	Equipment   []string `json:"equipment"`
}

type ArmyTemplate struct {
	ID           string             `json:"id"`
	Name         string             `json:"name"`
	TargetPoints int                `json:"targetPoints"`
	TotalPoints  int                `json:"totalPoints"`
	Units        []ArmyTemplateUnit `json:"units,omitempty"`
	CreatedAt    string             `json:"createdAt"`
	UpdatedAt    string             `json:"updatedAt"`
}

type ArmyTemplateUnit struct {
	ID               string      `json:"id"`
	TemplateID       string      `json:"templateId"`
	CatalogUnitID    string      `json:"catalogUnitId"`
	DefaultMoniker   string      `json:"defaultMoniker"`
	MiniCount        int         `json:"miniCount"`
	AttachedToUnitID *string     `json:"attachedToUnitId"`
	SortOrder        int         `json:"sortOrder"`
	CatalogUnit      CatalogUnit `json:"catalogUnit"`
}

const (
	ArmyTemplateFileFormat  = "miniswar-army-template"
	ArmyTemplateFileVersion = 1
)

var ErrInvalidArmyTemplateFile = errors.New("invalid army template file")

type ArmyTemplateFile struct {
	Format       string                 `json:"format"`
	Version      int                    `json:"version"`
	Name         string                 `json:"name"`
	TargetPoints int                    `json:"targetPoints"`
	Units        []ArmyTemplateFileUnit `json:"units"`
}

type ArmyTemplateFileUnit struct {
	Ref            string  `json:"ref"`
	CatalogUnitID  string  `json:"catalogUnitId"`
	DefaultMoniker string  `json:"defaultMoniker"`
	MiniCount      int     `json:"miniCount"`
	AttachedToRef  *string `json:"attachedToRef,omitempty"`
}

type Army struct {
	ID           string     `json:"id"`
	TemplateID   string     `json:"templateId,omitempty"`
	Name         string     `json:"name"`
	TargetPoints int        `json:"targetPoints"`
	TotalPoints  int        `json:"totalPoints"`
	Units        []ArmyUnit `json:"units,omitempty"`
	CreatedAt    string     `json:"createdAt"`
	UpdatedAt    string     `json:"updatedAt"`
}

type ArmyUnit struct {
	ID               string      `json:"id"`
	ArmyID           string      `json:"armyId"`
	CatalogUnitID    string      `json:"catalogUnitId"`
	Moniker          string      `json:"moniker"`
	MiniCount        int         `json:"miniCount"`
	MaxHealth        int         `json:"maxHealth"`
	CurrentHealth    int         `json:"currentHealth"`
	AttachedToUnitID *string     `json:"attachedToUnitId"`
	SortOrder        int         `json:"sortOrder"`
	CatalogUnit      CatalogUnit `json:"catalogUnit"`
}

type catalogFileUnit struct {
	UnitName  string   `json:"Unit Name"`
	Nation    string   `json:"Nation"`
	Race      string   `json:"Race"`
	Terrain   []string `json:"Terrain"`
	A         int      `json:"A"`
	M         int      `json:"M"`
	F         int      `json:"F"`
	S         int      `json:"S"`
	D         int      `json:"D"`
	CD        int      `json:"CD"`
	H         int      `json:"H"`
	Pts       int      `json:"Pts"`
	Special   []string `json:"Special"`
	Base      string   `json:"Base"`
	Equipment []string `json:"Equipment"`
}

func (s *Store) ImportCatalog(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var units []catalogFileUnit
	if err := json.Unmarshal(b, &units); err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, unit := range units {
		unit.Race = strings.TrimSpace(unit.Race)
		if unit.Race == "" {
			unit.Race = unit.Nation
		}
		id := slug(unit.Nation + "-" + unit.UnitName)
		width, depth, err := parseBase(unit.Base)
		if err != nil {
			return fmt.Errorf("%s: %w", unit.UnitName, err)
		}
		special, _ := json.Marshal(unit.Special)
		equipment, _ := json.Marshal(unit.Equipment)
		hash := sha1.Sum(mustJSON(unit))
		now := time.Now().UTC().Format(time.RFC3339Nano)
		_, err = tx.Exec(`
insert into catalog_units(id, unit_name, nation, race, a, m, f, s, d, cd, h, pts, base, base_width_mm, base_depth_mm, special_json, equipment_json, source_hash, created_at, updated_at)
values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
on conflict(id) do update set
  unit_name = excluded.unit_name,
  nation = excluded.nation,
  race = excluded.race,
  a = excluded.a,
  m = excluded.m,
  f = excluded.f,
  s = excluded.s,
  d = excluded.d,
  cd = excluded.cd,
  h = excluded.h,
  pts = excluded.pts,
  base = excluded.base,
  base_width_mm = excluded.base_width_mm,
  base_depth_mm = excluded.base_depth_mm,
  special_json = excluded.special_json,
  equipment_json = excluded.equipment_json,
  source_hash = excluded.source_hash,
  updated_at = excluded.updated_at`,
			id, unit.UnitName, unit.Nation, unit.Race, unit.A, unit.M, unit.F, unit.S, unit.D, unit.CD, unit.H, unit.Pts, unit.Base, width, depth, string(special), string(equipment), hex.EncodeToString(hash[:]), now, now)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`delete from catalog_unit_terrains where unit_id = ?`, id); err != nil {
			return err
		}
		for _, terrain := range unit.Terrain {
			if _, err := tx.Exec(`insert or ignore into catalog_unit_terrains(unit_id, terrain) values (?, ?)`, id, terrain); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

func (s *Store) CatalogUnits(nation, terrain string) ([]CatalogUnit, error) {
	query := `
select distinct cu.id, cu.unit_name, cu.nation, cu.race, cu.a, cu.m, cu.f, cu.s, cu.d, cu.cd, cu.h, cu.pts, cu.base, cu.base_width_mm, cu.base_depth_mm, cu.special_json, cu.equipment_json
from catalog_units cu
left join catalog_unit_terrains cut on cut.unit_id = cu.id
where (? = '' or cu.nation = ?)
  and (? = '' or exists (select 1 from catalog_unit_terrains t where t.unit_id = cu.id and t.terrain = ?))
order by cu.unit_name collate nocase`
	rows, err := s.db.Query(query, nation, nation, terrain, terrain)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanCatalogUnits(rows, s)
}

func (s *Store) CatalogFilters() (map[string][]string, error) {
	nations, err := listStrings(s.db, `select distinct nation from catalog_units order by nation collate nocase`)
	if err != nil {
		return nil, err
	}
	terrains, err := listStrings(s.db, `select distinct terrain from catalog_unit_terrains order by terrain collate nocase`)
	if err != nil {
		return nil, err
	}
	return map[string][]string{"nations": nations, "terrains": terrains}, nil
}

func (s *Store) CreateArmyTemplate(name string, targetPoints int) (ArmyTemplate, error) {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()

	id := newID("tpl")
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.db.Exec(`insert into army_templates(id, name, target_points, created_at, updated_at) values (?, ?, ?, ?, ?)`, id, cleanName(name, "New Template"), max(0, targetPoints), now, now)
	if err != nil {
		return ArmyTemplate{}, err
	}
	return s.GetArmyTemplate(id)
}

func (s *Store) ListArmyTemplates() ([]ArmyTemplate, error) {
	rows, err := s.db.Query(`select id, name, target_points, created_at, updated_at from army_templates order by updated_at desc`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ArmyTemplate, 0)
	for rows.Next() {
		var t ArmyTemplate
		if err := rows.Scan(&t.ID, &t.Name, &t.TargetPoints, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		t.TotalPoints, _ = s.templatePoints(t.ID)
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) GetArmyTemplate(id string) (ArmyTemplate, error) {
	var t ArmyTemplate
	err := s.db.QueryRow(`select id, name, target_points, created_at, updated_at from army_templates where id = ?`, id).Scan(&t.ID, &t.Name, &t.TargetPoints, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return t, err
	}
	t.Units, err = s.templateUnits(id)
	if err != nil {
		return t, err
	}
	t.TotalPoints, _ = s.templatePoints(id)
	return t, nil
}

func (s *Store) ExportArmyTemplate(id string) (ArmyTemplateFile, error) {
	template, err := s.GetArmyTemplate(id)
	if err != nil {
		return ArmyTemplateFile{}, err
	}
	file := ArmyTemplateFile{
		Format:       ArmyTemplateFileFormat,
		Version:      ArmyTemplateFileVersion,
		Name:         template.Name,
		TargetPoints: template.TargetPoints,
		Units:        make([]ArmyTemplateFileUnit, len(template.Units)),
	}
	refs := make(map[string]string, len(template.Units))
	for index, unit := range template.Units {
		refs[unit.ID] = fmt.Sprintf("unit-%d", index+1)
	}
	for index, unit := range template.Units {
		fileUnit := ArmyTemplateFileUnit{
			Ref:            refs[unit.ID],
			CatalogUnitID:  unit.CatalogUnitID,
			DefaultMoniker: unit.DefaultMoniker,
			MiniCount:      unit.MiniCount,
		}
		if unit.AttachedToUnitID != nil {
			parentRef, ok := refs[*unit.AttachedToUnitID]
			if !ok {
				return ArmyTemplateFile{}, invalidArmyTemplateFile("unit %q refers to missing parent %q", unit.ID, *unit.AttachedToUnitID)
			}
			fileUnit.AttachedToRef = &parentRef
		}
		file.Units[index] = fileUnit
	}
	return file, nil
}

func (s *Store) ImportArmyTemplate(file ArmyTemplateFile) (ArmyTemplate, error) {
	if file.Format != ArmyTemplateFileFormat {
		return ArmyTemplate{}, invalidArmyTemplateFile("format must be %q", ArmyTemplateFileFormat)
	}
	if file.Version != ArmyTemplateFileVersion {
		return ArmyTemplate{}, invalidArmyTemplateFile("version must be %d", ArmyTemplateFileVersion)
	}

	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()

	templateID := newID("tpl")
	unitIDs := make(map[string]string, len(file.Units))
	units := make([]ArmyTemplateUnit, len(file.Units))
	for index, fileUnit := range file.Units {
		ref := strings.TrimSpace(fileUnit.Ref)
		if ref == "" {
			return ArmyTemplate{}, invalidArmyTemplateFile("units[%d].ref is required", index)
		}
		if _, exists := unitIDs[ref]; exists {
			return ArmyTemplate{}, invalidArmyTemplateFile("unit ref %q is duplicated", ref)
		}
		catalog, err := s.GetCatalogUnit(fileUnit.CatalogUnitID)
		if errors.Is(err, sql.ErrNoRows) {
			return ArmyTemplate{}, invalidArmyTemplateFile("catalog unit %q was not found", fileUnit.CatalogUnitID)
		}
		if err != nil {
			return ArmyTemplate{}, err
		}
		if fileUnit.MiniCount < 1 || validMiniCount(catalog, fileUnit.MiniCount) != fileUnit.MiniCount {
			return ArmyTemplate{}, invalidArmyTemplateFile("unit %q has invalid miniCount %d", ref, fileUnit.MiniCount)
		}
		unitID := newID("tunit")
		unitIDs[ref] = unitID
		units[index] = ArmyTemplateUnit{
			ID:             unitID,
			TemplateID:     templateID,
			CatalogUnitID:  catalog.ID,
			DefaultMoniker: cleanName(fileUnit.DefaultMoniker, catalog.UnitName),
			MiniCount:      fileUnit.MiniCount,
			SortOrder:      index + 1,
			CatalogUnit:    catalog,
		}
	}
	for index, fileUnit := range file.Units {
		if fileUnit.AttachedToRef == nil {
			continue
		}
		parentID, ok := unitIDs[strings.TrimSpace(*fileUnit.AttachedToRef)]
		if !ok {
			return ArmyTemplate{}, invalidArmyTemplateFile("unit ref %q refers to missing parent %q", fileUnit.Ref, *fileUnit.AttachedToRef)
		}
		units[index].AttachedToUnitID = &parentID
	}
	if err := validateTemplateAttachments(units); err != nil {
		return ArmyTemplate{}, fmt.Errorf("%w: %v", ErrInvalidArmyTemplateFile, err)
	}

	tx, err := s.db.Begin()
	if err != nil {
		return ArmyTemplate{}, err
	}
	defer tx.Rollback()
	timestamp := now()
	if _, err := tx.Exec(`insert into army_templates(id, name, target_points, created_at, updated_at) values (?, ?, ?, ?, ?)`,
		templateID, cleanName(file.Name, "Imported Template"), max(0, file.TargetPoints), timestamp, timestamp); err != nil {
		return ArmyTemplate{}, err
	}
	for _, unit := range units {
		if _, err := tx.Exec(`insert into army_template_units(id, template_id, catalog_unit_id, default_moniker, mini_count, attached_to_unit_id, sort_order, created_at, updated_at) values (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			unit.ID, templateID, unit.CatalogUnitID, unit.DefaultMoniker, unit.MiniCount, nil, unit.SortOrder, timestamp, timestamp); err != nil {
			return ArmyTemplate{}, err
		}
	}
	for _, unit := range units {
		if unit.AttachedToUnitID == nil {
			continue
		}
		if _, err := tx.Exec(`update army_template_units set attached_to_unit_id = ? where id = ?`, *unit.AttachedToUnitID, unit.ID); err != nil {
			return ArmyTemplate{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return ArmyTemplate{}, err
	}
	return s.GetArmyTemplate(templateID)
}

func invalidArmyTemplateFile(format string, args ...any) error {
	allArgs := append([]any{ErrInvalidArmyTemplateFile}, args...)
	return fmt.Errorf("%w: "+format, allArgs...)
}

func (s *Store) UpdateArmyTemplate(id, name string, targetPoints int) (ArmyTemplate, error) {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()

	_, err := s.db.Exec(`update army_templates set name = ?, target_points = ?, updated_at = ? where id = ?`, cleanName(name, "New Template"), max(0, targetPoints), now(), id)
	if err != nil {
		return ArmyTemplate{}, err
	}
	return s.GetArmyTemplate(id)
}

func (s *Store) AddTemplateUnit(templateID, catalogUnitID, moniker string, miniCount int) (ArmyTemplate, error) {
	return s.AddTemplateUnitAttached(templateID, catalogUnitID, moniker, miniCount, nil)
}

func (s *Store) AddTemplateUnitAttached(templateID, catalogUnitID, moniker string, miniCount int, attachedToUnitID *string) (ArmyTemplate, error) {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()
	unit, err := s.GetCatalogUnit(catalogUnitID)
	if err != nil {
		return ArmyTemplate{}, err
	}
	if moniker == "" {
		moniker = unit.UnitName
	}
	id := newID("tunit")
	count := defaultMiniCount(unit, miniCount)
	if attachedToUnitID != nil && miniCount <= 0 {
		count = 1
	}
	template, err := s.GetArmyTemplate(templateID)
	if err != nil {
		return ArmyTemplate{}, err
	}
	candidate := ArmyTemplateUnit{
		ID: id, TemplateID: templateID, CatalogUnitID: catalogUnitID,
		DefaultMoniker: moniker, MiniCount: count, AttachedToUnitID: attachedToUnitID,
		CatalogUnit: unit,
	}
	if err := validateTemplateAttachments(append(template.Units, candidate)); err != nil {
		return ArmyTemplate{}, err
	}
	order, err := s.nextOrder("army_template_units", "template_id", templateID)
	if err != nil {
		return ArmyTemplate{}, err
	}
	_, err = s.db.Exec(`insert into army_template_units(id, template_id, catalog_unit_id, default_moniker, mini_count, attached_to_unit_id, sort_order, created_at, updated_at) values (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, templateID, catalogUnitID, moniker, count, attachedToUnitID, order, now(), now())
	if err != nil {
		return ArmyTemplate{}, err
	}
	return s.GetArmyTemplate(templateID)
}

func (s *Store) UpdateTemplateUnit(templateID, id, moniker string, miniCount int) (ArmyTemplate, error) {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()
	template, err := s.GetArmyTemplate(templateID)
	if err != nil {
		return ArmyTemplate{}, err
	}
	for _, line := range template.Units {
		if line.ID == id {
			return s.updateTemplateUnitAttachedLocked(template, id, moniker, miniCount, line.AttachedToUnitID)
		}
	}
	return ArmyTemplate{}, sql.ErrNoRows
}

func (s *Store) UpdateTemplateUnitAttached(templateID, id, moniker string, miniCount int, attachedToUnitID *string) (ArmyTemplate, error) {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()
	template, err := s.GetArmyTemplate(templateID)
	if err != nil {
		return ArmyTemplate{}, err
	}
	return s.updateTemplateUnitAttachedLocked(template, id, moniker, miniCount, attachedToUnitID)
}

func (s *Store) updateTemplateUnitAttachedLocked(template ArmyTemplate, id, moniker string, miniCount int, attachedToUnitID *string) (ArmyTemplate, error) {
	lineIndex := -1
	for i := range template.Units {
		if template.Units[i].ID == id {
			lineIndex = i
			break
		}
	}
	if lineIndex < 0 {
		return ArmyTemplate{}, sql.ErrNoRows
	}
	line := &template.Units[lineIndex]
	line.DefaultMoniker = cleanName(moniker, line.CatalogUnit.UnitName)
	line.MiniCount = validMiniCount(line.CatalogUnit, miniCount)
	line.AttachedToUnitID = attachedToUnitID
	if err := validateTemplateAttachments(template.Units); err != nil {
		return ArmyTemplate{}, err
	}
	_, err := s.db.Exec(`update army_template_units set default_moniker = ?, mini_count = ?, attached_to_unit_id = ?, updated_at = ? where id = ? and template_id = ?`,
		line.DefaultMoniker, line.MiniCount, attachedToUnitID, now(), id, template.ID)
	if err != nil {
		return ArmyTemplate{}, err
	}
	return s.GetArmyTemplate(template.ID)
}

func (s *Store) DeleteTemplateUnit(templateID, id string) (ArmyTemplate, error) {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()
	template, err := s.GetArmyTemplate(templateID)
	if err != nil {
		return ArmyTemplate{}, err
	}
	for _, line := range template.Units {
		if line.AttachedToUnitID != nil && *line.AttachedToUnitID == id {
			return ArmyTemplate{}, attachmentError("cannot remove unit %q while %q is attached to it", id, line.ID)
		}
	}
	_, err = s.db.Exec(`delete from army_template_units where id = ? and template_id = ?`, id, templateID)
	if err != nil {
		return ArmyTemplate{}, err
	}
	return s.GetArmyTemplate(templateID)
}

func (s *Store) CreateArmyFromTemplate(templateID, name string) (Army, error) {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()
	t, err := s.GetArmyTemplate(templateID)
	if err != nil {
		return Army{}, err
	}
	if err := validateTemplateAttachments(t.Units); err != nil {
		return Army{}, err
	}
	if name == "" {
		name = t.Name
	}
	id := newID("army")
	tx, err := s.db.Begin()
	if err != nil {
		return Army{}, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`insert into armies(id, template_id, name, target_points, created_at, updated_at) values (?, ?, ?, ?, ?, ?)`, id, templateID, name, t.TargetPoints, now(), now()); err != nil {
		return Army{}, err
	}
	unitIDs := make(map[string]string, len(t.Units))
	for _, tu := range t.Units {
		unitIDs[tu.ID] = newID("aunit")
	}
	for _, tu := range t.Units {
		var attachedToUnitID *string
		if tu.AttachedToUnitID != nil {
			attachedToUnitID = new(unitIDs[*tu.AttachedToUnitID])
		}
		if _, err := tx.Exec(`insert into army_units(id, army_id, catalog_unit_id, moniker, mini_count, max_health, current_health, attached_to_unit_id, sort_order, created_at, updated_at) values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			unitIDs[tu.ID], id, tu.CatalogUnitID, tu.DefaultMoniker, tu.MiniCount, tu.CatalogUnit.H, tu.CatalogUnit.H, attachedToUnitID, tu.SortOrder, now(), now()); err != nil {
			return Army{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Army{}, err
	}
	return s.GetArmy(id)
}

func (s *Store) CreateArmy(name string, targetPoints int) (Army, error) {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()

	id := newID("army")
	_, err := s.db.Exec(`insert into armies(id, name, target_points, created_at, updated_at) values (?, ?, ?, ?, ?)`, id, cleanName(name, "New Army"), max(0, targetPoints), now(), now())
	if err != nil {
		return Army{}, err
	}
	return s.GetArmy(id)
}

func (s *Store) ListArmies() ([]Army, error) {
	rows, err := s.db.Query(`select id, coalesce(template_id, ''), name, target_points, created_at, updated_at from armies order by updated_at desc`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Army, 0)
	for rows.Next() {
		var a Army
		if err := rows.Scan(&a.ID, &a.TemplateID, &a.Name, &a.TargetPoints, &a.CreatedAt, &a.UpdatedAt); err != nil {
			return nil, err
		}
		a.TotalPoints, _ = s.armyPoints(a.ID)
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) GetArmy(id string) (Army, error) {
	var a Army
	err := s.db.QueryRow(`select id, coalesce(template_id, ''), name, target_points, created_at, updated_at from armies where id = ?`, id).Scan(&a.ID, &a.TemplateID, &a.Name, &a.TargetPoints, &a.CreatedAt, &a.UpdatedAt)
	if err != nil {
		return a, err
	}
	a.Units, err = s.armyUnits(id)
	if err != nil {
		return a, err
	}
	a.TotalPoints, _ = s.armyPoints(id)
	return a, nil
}

func (s *Store) UpdateArmy(id, name string, targetPoints int) (Army, error) {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()

	_, err := s.db.Exec(`update armies set name = ?, target_points = ?, updated_at = ? where id = ?`, cleanName(name, "New Army"), max(0, targetPoints), now(), id)
	if err != nil {
		return Army{}, err
	}
	return s.GetArmy(id)
}

func (s *Store) AddArmyUnit(armyID, catalogUnitID, moniker string, miniCount int) (Army, error) {
	return s.AddArmyUnitAttached(armyID, catalogUnitID, moniker, miniCount, nil)
}

func (s *Store) AddArmyUnitAttached(armyID, catalogUnitID, moniker string, miniCount int, attachedToUnitID *string) (Army, error) {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()
	unit, err := s.GetCatalogUnit(catalogUnitID)
	if err != nil {
		return Army{}, err
	}
	if moniker == "" {
		moniker = unit.UnitName
	}
	id := newID("aunit")
	count := defaultMiniCount(unit, miniCount)
	if attachedToUnitID != nil && miniCount <= 0 {
		count = 1
	}
	army, err := s.GetArmy(armyID)
	if err != nil {
		return Army{}, err
	}
	candidate := ArmyUnit{
		ID: id, ArmyID: armyID, CatalogUnitID: catalogUnitID, Moniker: moniker,
		MiniCount: count, MaxHealth: unit.H, CurrentHealth: unit.H,
		AttachedToUnitID: attachedToUnitID, CatalogUnit: unit,
	}
	if err := validateArmyAttachments(append(army.Units, candidate)); err != nil {
		return Army{}, err
	}
	order, err := s.nextOrder("army_units", "army_id", armyID)
	if err != nil {
		return Army{}, err
	}
	_, err = s.db.Exec(`insert into army_units(id, army_id, catalog_unit_id, moniker, mini_count, max_health, current_health, attached_to_unit_id, sort_order, created_at, updated_at) values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, armyID, catalogUnitID, moniker, count, unit.H, unit.H, attachedToUnitID, order, now(), now())
	if err != nil {
		return Army{}, err
	}
	return s.GetArmy(armyID)
}

func (s *Store) UpdateArmyUnit(armyID, id, moniker string, miniCount, currentHealth int) (Army, error) {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()
	army, err := s.GetArmy(armyID)
	if err != nil {
		return Army{}, err
	}
	for _, line := range army.Units {
		if line.ID == id {
			return s.updateArmyUnitAttachedLocked(army, id, moniker, miniCount, currentHealth, line.AttachedToUnitID)
		}
	}
	return Army{}, sql.ErrNoRows
}

func (s *Store) UpdateArmyUnitAttached(armyID, id, moniker string, miniCount, currentHealth int, attachedToUnitID *string) (Army, error) {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()
	army, err := s.GetArmy(armyID)
	if err != nil {
		return Army{}, err
	}
	return s.updateArmyUnitAttachedLocked(army, id, moniker, miniCount, currentHealth, attachedToUnitID)
}

func (s *Store) updateArmyUnitAttachedLocked(army Army, id, moniker string, miniCount, currentHealth int, attachedToUnitID *string) (Army, error) {
	lineIndex := -1
	for i := range army.Units {
		if army.Units[i].ID == id {
			lineIndex = i
			break
		}
	}
	if lineIndex < 0 {
		return Army{}, sql.ErrNoRows
	}
	line := &army.Units[lineIndex]
	line.Moniker = cleanName(moniker, line.CatalogUnit.UnitName)
	line.MiniCount = validMiniCount(line.CatalogUnit, miniCount)
	if currentHealth < 0 {
		currentHealth = 0
	}
	if currentHealth > line.MaxHealth {
		currentHealth = line.MaxHealth
	}
	line.CurrentHealth = currentHealth
	line.AttachedToUnitID = attachedToUnitID
	if err := validateArmyAttachments(army.Units); err != nil {
		return Army{}, err
	}
	_, err := s.db.Exec(`update army_units set moniker = ?, mini_count = ?, current_health = ?, attached_to_unit_id = ?, updated_at = ? where id = ? and army_id = ?`,
		line.Moniker, line.MiniCount, currentHealth, attachedToUnitID, now(), id, army.ID)
	if err != nil {
		return Army{}, err
	}
	return s.GetArmy(army.ID)
}

func (s *Store) DeleteArmyUnit(armyID, id string) (Army, error) {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()
	army, err := s.GetArmy(armyID)
	if err != nil {
		return Army{}, err
	}
	for _, line := range army.Units {
		if line.AttachedToUnitID != nil && *line.AttachedToUnitID == id {
			return Army{}, attachmentError("cannot remove unit %q while %q is attached to it", id, line.ID)
		}
	}
	_, err = s.db.Exec(`delete from army_units where id = ? and army_id = ?`, id, armyID)
	if err != nil {
		return Army{}, err
	}
	return s.GetArmy(armyID)
}

func (s *Store) GetCatalogUnit(id string) (CatalogUnit, error) {
	rows, err := s.db.Query(`
select id, unit_name, nation, race, a, m, f, s, d, cd, h, pts, base, base_width_mm, base_depth_mm, special_json, equipment_json
from catalog_units where id = ?`, id)
	if err != nil {
		return CatalogUnit{}, err
	}
	defer rows.Close()
	units, err := scanCatalogUnits(rows, s)
	if err != nil {
		return CatalogUnit{}, err
	}
	if len(units) == 0 {
		return CatalogUnit{}, sql.ErrNoRows
	}
	return units[0], nil
}

func (s *Store) ArmyUnitSetups(armyID string, playerID int) ([]game.UnitSetup, error) {
	army, err := s.GetArmy(armyID)
	if err != nil {
		return nil, err
	}
	attachments := make(map[string][]game.MiniSetup)
	for _, au := range army.Units {
		if au.AttachedToUnitID == nil {
			continue
		}
		attachments[*au.AttachedToUnitID] = append(attachments[*au.AttachedToUnitID], game.MiniSetup{
			Name:             au.Moniker,
			CatalogUnitID:    au.CatalogUnitID,
			Nation:           au.CatalogUnit.Nation,
			Race:             au.CatalogUnit.Race,
			ArmyUnitID:       au.ID,
			MaxHealth:        au.MaxHealth,
			CurrentHealth:    au.CurrentHealth,
			CurrentHealthSet: true,
			Stats: game.UnitStats{
				A: au.CatalogUnit.A, M: au.CatalogUnit.M, F: au.CatalogUnit.F, S: au.CatalogUnit.S,
				D: au.CatalogUnit.D, CD: au.CatalogUnit.CD, H: au.CatalogUnit.H, Pts: au.CatalogUnit.Pts,
			},
			Special:   au.CatalogUnit.Special,
			Equipment: au.CatalogUnit.Equipment,
		})
	}
	out := make([]game.UnitSetup, 0, len(army.Units)-len(attachments))
	for _, au := range army.Units {
		if au.AttachedToUnitID != nil {
			continue
		}
		out = append(out, game.UnitSetup{
			BaseWidthMM:      au.CatalogUnit.BaseWidthMM,
			BaseDepthMM:      au.CatalogUnit.BaseDepthMM,
			Count:            au.MiniCount,
			Name:             au.Moniker,
			CatalogUnitID:    au.CatalogUnitID,
			Nation:           au.CatalogUnit.Nation,
			Race:             au.CatalogUnit.Race,
			ArmyID:           armyID,
			ArmyUnitID:       au.ID,
			MaxHealth:        au.MaxHealth,
			CurrentHealth:    au.CurrentHealth,
			CurrentHealthSet: true,
			Stats: game.UnitStats{
				A: au.CatalogUnit.A, M: au.CatalogUnit.M, F: au.CatalogUnit.F, S: au.CatalogUnit.S,
				D: au.CatalogUnit.D, CD: au.CatalogUnit.CD, H: au.CatalogUnit.H, Pts: au.CatalogUnit.Pts,
			},
			Special:     au.CatalogUnit.Special,
			Equipment:   au.CatalogUnit.Equipment,
			Attachments: attachments[au.ID],
		})
	}
	return out, nil
}

func scanCatalogUnits(rows *sql.Rows, s *Store) ([]CatalogUnit, error) {
	out := make([]CatalogUnit, 0)
	for rows.Next() {
		var u CatalogUnit
		var special, equipment string
		if err := rows.Scan(&u.ID, &u.UnitName, &u.Nation, &u.Race, &u.A, &u.M, &u.F, &u.S, &u.D, &u.CD, &u.H, &u.Pts, &u.Base, &u.BaseWidthMM, &u.BaseDepthMM, &special, &equipment); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(special), &u.Special)
		_ = json.Unmarshal([]byte(equipment), &u.Equipment)
		terrains, err := listStrings(s.db, `select terrain from catalog_unit_terrains where unit_id = ? order by terrain collate nocase`, u.ID)
		if err != nil {
			return nil, err
		}
		u.Terrain = terrains
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) templateUnits(templateID string) ([]ArmyTemplateUnit, error) {
	rows, err := s.db.Query(`
select atu.id, atu.template_id, atu.catalog_unit_id, atu.default_moniker, atu.mini_count, atu.attached_to_unit_id, atu.sort_order,
  cu.id, cu.unit_name, cu.nation, cu.race, cu.a, cu.m, cu.f, cu.s, cu.d, cu.cd, cu.h, cu.pts, cu.base, cu.base_width_mm, cu.base_depth_mm, cu.special_json, cu.equipment_json
from army_template_units atu
join catalog_units cu on cu.id = atu.catalog_unit_id
where atu.template_id = ?
order by atu.sort_order, atu.created_at`, templateID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ArmyTemplateUnit
	for rows.Next() {
		var tu ArmyTemplateUnit
		var attachedToUnitID sql.NullString
		var special, equipment string
		if err := rows.Scan(&tu.ID, &tu.TemplateID, &tu.CatalogUnitID, &tu.DefaultMoniker, &tu.MiniCount, &attachedToUnitID, &tu.SortOrder,
			&tu.CatalogUnit.ID, &tu.CatalogUnit.UnitName, &tu.CatalogUnit.Nation, &tu.CatalogUnit.Race, &tu.CatalogUnit.A, &tu.CatalogUnit.M, &tu.CatalogUnit.F, &tu.CatalogUnit.S, &tu.CatalogUnit.D, &tu.CatalogUnit.CD, &tu.CatalogUnit.H, &tu.CatalogUnit.Pts, &tu.CatalogUnit.Base, &tu.CatalogUnit.BaseWidthMM, &tu.CatalogUnit.BaseDepthMM, &special, &equipment); err != nil {
			return nil, err
		}
		tu.AttachedToUnitID = nullableString(attachedToUnitID)
		_ = json.Unmarshal([]byte(special), &tu.CatalogUnit.Special)
		_ = json.Unmarshal([]byte(equipment), &tu.CatalogUnit.Equipment)
		tu.CatalogUnit.Terrain, _ = listStrings(s.db, `select terrain from catalog_unit_terrains where unit_id = ? order by terrain collate nocase`, tu.CatalogUnitID)
		out = append(out, tu)
	}
	return out, rows.Err()
}

func (s *Store) armyUnits(armyID string) ([]ArmyUnit, error) {
	rows, err := s.db.Query(`
select au.id, au.army_id, au.catalog_unit_id, au.moniker, au.mini_count, au.max_health, au.current_health, au.attached_to_unit_id, au.sort_order,
  cu.id, cu.unit_name, cu.nation, cu.race, cu.a, cu.m, cu.f, cu.s, cu.d, cu.cd, cu.h, cu.pts, cu.base, cu.base_width_mm, cu.base_depth_mm, cu.special_json, cu.equipment_json
from army_units au
join catalog_units cu on cu.id = au.catalog_unit_id
where au.army_id = ?
order by au.sort_order, au.created_at`, armyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ArmyUnit
	for rows.Next() {
		var au ArmyUnit
		var attachedToUnitID sql.NullString
		var special, equipment string
		if err := rows.Scan(&au.ID, &au.ArmyID, &au.CatalogUnitID, &au.Moniker, &au.MiniCount, &au.MaxHealth, &au.CurrentHealth, &attachedToUnitID, &au.SortOrder,
			&au.CatalogUnit.ID, &au.CatalogUnit.UnitName, &au.CatalogUnit.Nation, &au.CatalogUnit.Race, &au.CatalogUnit.A, &au.CatalogUnit.M, &au.CatalogUnit.F, &au.CatalogUnit.S, &au.CatalogUnit.D, &au.CatalogUnit.CD, &au.CatalogUnit.H, &au.CatalogUnit.Pts, &au.CatalogUnit.Base, &au.CatalogUnit.BaseWidthMM, &au.CatalogUnit.BaseDepthMM, &special, &equipment); err != nil {
			return nil, err
		}
		au.AttachedToUnitID = nullableString(attachedToUnitID)
		_ = json.Unmarshal([]byte(special), &au.CatalogUnit.Special)
		_ = json.Unmarshal([]byte(equipment), &au.CatalogUnit.Equipment)
		au.CatalogUnit.Terrain, _ = listStrings(s.db, `select terrain from catalog_unit_terrains where unit_id = ? order by terrain collate nocase`, au.CatalogUnitID)
		out = append(out, au)
	}
	return out, rows.Err()
}

func (s *Store) templatePoints(id string) (int, error) {
	return queryInt(s.db, `select coalesce(sum(cu.pts * atu.mini_count), 0) from army_template_units atu join catalog_units cu on cu.id = atu.catalog_unit_id where atu.template_id = ?`, id)
}

func (s *Store) armyPoints(id string) (int, error) {
	return queryInt(s.db, `select coalesce(sum(cu.pts * au.mini_count), 0) from army_units au join catalog_units cu on cu.id = au.catalog_unit_id where au.army_id = ?`, id)
}

func (s *Store) nextOrder(table, column, id string) (int, error) {
	return queryInt(s.db, fmt.Sprintf(`select coalesce(max(sort_order), 0) + 1 from %s where %s = ?`, table, column), id)
}

func listStrings(db *sql.DB, query string, args ...any) ([]string, error) {
	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]string, 0)
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		out = append(out, value)
	}
	return out, rows.Err()
}

func queryInt(db *sql.DB, query string, args ...any) (int, error) {
	var out int
	err := db.QueryRow(query, args...).Scan(&out)
	return out, err
}

func parseBase(base string) (int, int, error) {
	re := regexp.MustCompile(`(?i)^\s*(\d+)\s*x\s*(\d+)\s*$`)
	m := re.FindStringSubmatch(base)
	if len(m) != 3 {
		return 0, 0, fmt.Errorf("invalid base %q", base)
	}
	var width, depth int
	fmt.Sscanf(m[1], "%d", &width)
	fmt.Sscanf(m[2], "%d", &depth)
	return width, depth, nil
}

type attachmentValidationLine struct {
	id               string
	attachedToUnitID *string
	miniCount        int
	catalog          CatalogUnit
}

func validateTemplateAttachments(units []ArmyTemplateUnit) error {
	lines := make([]attachmentValidationLine, 0, len(units))
	for _, unit := range units {
		lines = append(lines, attachmentValidationLine{
			id: unit.ID, attachedToUnitID: unit.AttachedToUnitID,
			miniCount: unit.MiniCount, catalog: unit.CatalogUnit,
		})
	}
	return validateAttachments(lines)
}

func validateArmyAttachments(units []ArmyUnit) error {
	lines := make([]attachmentValidationLine, 0, len(units))
	for _, unit := range units {
		lines = append(lines, attachmentValidationLine{
			id: unit.ID, attachedToUnitID: unit.AttachedToUnitID,
			miniCount: unit.MiniCount, catalog: unit.CatalogUnit,
		})
	}
	return validateAttachments(lines)
}

func validateAttachments(lines []attachmentValidationLine) error {
	byID := make(map[string]attachmentValidationLine, len(lines))
	for _, line := range lines {
		byID[line.id] = line
	}
	attachedCounts := make(map[string]int)
	for _, line := range lines {
		if line.attachedToUnitID == nil {
			continue
		}
		parentID := *line.attachedToUnitID
		if parentID == "" {
			return attachmentError("attachedToUnitId for unit %q cannot be empty; use null to detach", line.id)
		}
		if parentID == line.id {
			return attachmentError("unit %q cannot attach to itself", line.id)
		}
		parent, ok := byID[parentID]
		if !ok {
			return attachmentError("parent unit %q does not exist in the same roster", parentID)
		}
		if parent.attachedToUnitID != nil {
			return attachmentError("unit %q cannot attach to %q because attached units cannot be nested or cyclic", line.id, parentID)
		}
		if catalogHasAbility(parent.catalog, "command") || catalogHasAbility(parent.catalog, "champion") {
			return attachmentError("unit %q cannot attach to character parent %q", line.id, parentID)
		}
		if line.miniCount != 1 {
			return attachmentError("attached unit %q must contain exactly one figure", line.id)
		}
		command := catalogHasAbility(line.catalog, "command")
		champion := catalogHasAbility(line.catalog, "champion")
		if !command && !champion {
			return attachmentError("unit %q must have Champion or Command (X) to be attached", line.id)
		}
		if champion && !command && !strings.EqualFold(line.catalog.Race, parent.catalog.Race) {
			return attachmentError("Champion unit %q has race %q but parent %q has race %q", line.id, line.catalog.Race, parentID, parent.catalog.Race)
		}
		if attachedCounts[parentID] != 0 {
			return attachmentError("parent unit %q cannot have more than one attached officer", parentID)
		}
		attachedCounts[parentID] += line.miniCount
	}
	for parentID, attachedCount := range attachedCounts {
		parent := byID[parentID]
		base, ok := game.Base(parent.catalog.BaseWidthMM, parent.catalog.BaseDepthMM)
		if !ok {
			return attachmentError("parent unit %q has unsupported base %q", parentID, parent.catalog.Base)
		}
		if parent.miniCount+attachedCount > base.MaxMinis {
			return attachmentError("parent unit %q has %d ordinary and %d attached figures, exceeding base maximum %d", parentID, parent.miniCount, attachedCount, base.MaxMinis)
		}
	}
	return nil
}

func catalogHasAbility(unit CatalogUnit, wanted string) bool {
	for _, raw := range unit.Special {
		normalized := strings.ToLower(strings.Join(strings.Fields(raw), " "))
		name := normalized
		hasValue := false
		if match := parameterizedAbility.FindStringSubmatch(normalized); len(match) == 3 {
			name = strings.TrimSpace(match[1])
			hasValue = true
		}
		if name != wanted {
			continue
		}
		if wanted == "command" {
			return hasValue
		}
		return !hasValue
	}
	return false
}

func attachmentError(format string, args ...any) error {
	allArgs := append([]any{ErrInvalidAttachment}, args...)
	return fmt.Errorf("%w: "+format, allArgs...)
}

func nullableString(value sql.NullString) *string {
	if !value.Valid {
		return nil
	}
	return new(value.String)
}

func validMiniCount(unit CatalogUnit, count int) int {
	base, ok := game.Base(unit.BaseWidthMM, unit.BaseDepthMM)
	if !ok {
		return 1
	}
	if count < 1 {
		return 1
	}
	if count > base.MaxMinis {
		return base.MaxMinis
	}
	return count
}

func defaultMiniCount(unit CatalogUnit, count int) int {
	if count > 0 {
		return validMiniCount(unit, count)
	}
	if catalogHasAbility(unit, "command") || catalogHasAbility(unit, "champion") {
		return 1
	}
	base, ok := game.Base(unit.BaseWidthMM, unit.BaseDepthMM)
	if !ok {
		return 1
	}
	return validMiniCount(unit, base.PerRank)
}

func slug(value string) string {
	value = strings.ToLower(value)
	var b strings.Builder
	dash := false
	for _, r := range value {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			dash = false
			continue
		}
		if !dash {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

func newID(prefix string) string {
	return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
}

func now() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}

func cleanName(value, fallback string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback
	}
	return value
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

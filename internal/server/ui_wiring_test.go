package server

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

func TestUITemplateEventHandlersReferenceImplementedAppMethods(t *testing.T) {
	root := repoRoot(t)
	appJS := mustReadFile(t, filepath.Join(root, "web/static/app.js"))
	implemented := appMethodNames(appJS)

	templatePaths := []string{
		"web/templates/index.html",
		"web/templates/battlemaps.html",
		"web/templates/armies.html",
	}

	var missing []string
	for _, templatePath := range templatePaths {
		body := mustReadFile(t, filepath.Join(root, templatePath))
		for _, expression := range alpineEventHandlerExpressions(body) {
			for _, method := range calledMethods(expression) {
				if !implemented[method] && !knownBrowserGlobal(method) {
					missing = append(missing, templatePath+": "+method+" in "+expression)
				}
			}
		}
	}

	if len(missing) > 0 {
		sort.Strings(missing)
		t.Fatalf("template event handlers call methods missing from app.js:\n%s", strings.Join(missing, "\n"))
	}
}

func TestSpecialRuleUIBindings(t *testing.T) {
	root := repoRoot(t)
	required := map[string][]string{
		"web/templates/index.html": {
			`@click="resolveChoice(option)"`,
			`@click="submitActiveTarget(target)"`,
			`@click="setActiveCommand('discorporate')"`,
			`x-model.number="pivot.facingDeg"`,
			`@submit.prevent="submitDiscorporateAtPoint(discorporate)"`,
			`x-model.number="discorporate.x"`,
			`x-model.number="discorporate.y"`,
			`:max="battlemapWidth()"`,
			`:max="battlemapHeight()"`,
			`assignedOfficerProfile(detailUnit())`,
			`class="assigned-officer-statblock"`,
		},
		"web/templates/armies.html": {
			`rosterDisplayGroups()`,
			`@click="toggleJoinUnit(group.parent)"`,
			`@click="joinUnit(group.parent, target)"`,
			`@click="leaveUnit(group.officer)"`,
		},
		"web/templates/battlemaps.html": {
			`<option value="water">`,
			`@change="updateEditorTerrainTypeLabel()"`,
		},
		"web/static/app.js": {
			`type: "resolve_choice"`,
			`attachedToUnitId: line.attachedToUnitId || null`,
			`miniCount: this.attachmentKind({ catalogUnit: unit }) ? 1 : undefined`,
			`line.miniCount = 1`,
			`this.effectiveActivationNumber(unit)`,
			`this.miniOfficerMarker(unit, mini)`,
			`action?.actionTargets`,
			`target.canUseIndirect`,
			`candidate.catalogUnit?.race || candidate.catalogUnit?.nation`,
			`line.catalogUnit?.race || line.catalogUnit?.nation`,
			`this.renderOverlays();`,
		},
	}
	for path, bindings := range required {
		body := mustReadFile(t, filepath.Join(root, path))
		for _, binding := range bindings {
			if !strings.Contains(body, binding) {
				t.Errorf("%s is missing UI binding %q", path, binding)
			}
		}
	}
}

func TestSpecialRuleUIBehaviorOrdering(t *testing.T) {
	root := repoRoot(t)
	appJS := mustReadFile(t, filepath.Join(root, "web/static/app.js"))

	attachmentKind := appMethodSource(t, appJS, "attachmentKind(line)")
	commander := strings.Index(attachmentKind, `return "Commander"`)
	champion := strings.Index(attachmentKind, `return "Champion"`)
	if commander < 0 || champion < 0 || commander > champion {
		t.Errorf("attachmentKind must give Commander precedence over Champion; source:\n%s", attachmentKind)
	}

	setGameFromResponse := appMethodSource(t, appJS, "async setGameFromResponse(response, options = {})")
	legalDetails := strings.Index(setGameFromResponse, "this.legalActionDetails")
	setGame := strings.Index(setGameFromResponse, "await this.setGame(")
	renderOverlays := strings.Index(setGameFromResponse, "this.renderOverlays();")
	if legalDetails < 0 || setGame < legalDetails || renderOverlays < setGame {
		t.Errorf("setGameFromResponse must refresh overlays after applying legal action details and the game; source:\n%s", setGameFromResponse)
	}
}

func TestOfficerAssignmentUIBehavior(t *testing.T) {
	root := repoRoot(t)
	appJS := mustReadFile(t, filepath.Join(root, "web/static/app.js"))

	eligibleParents := appMethodSource(t, appJS, "attachmentParentOptions(line)")
	for _, requirement := range []string{
		"candidate.attachedToUnitId",
		"this.attachmentKind(candidate)",
		"officer.attachedToUnitId === candidate.id",
		"Number(candidate.miniCount || 0) + 1 > maxFigures",
	} {
		if !strings.Contains(eligibleParents, requirement) {
			t.Errorf("attachmentParentOptions must reject ineligible parent lines using %q; source:\n%s", requirement, eligibleParents)
		}
	}

	join := appMethodSource(t, appJS, "async joinUnit(line, parent)")
	joinCount := strings.Index(join, "line.miniCount = 1")
	joinLink := strings.Index(join, "line.attachedToUnitId = parent.id")
	joinSave := strings.Index(join, "await this.saveLine")
	if joinCount < 0 || joinLink < joinCount || joinSave < joinLink {
		t.Errorf("joinUnit must set count one, link the parent, then persist; source:\n%s", join)
	}

	leave := appMethodSource(t, appJS, "async leaveUnit(line)")
	leaveCount := strings.Index(leave, "line.miniCount = 1")
	leaveLink := strings.Index(leave, "line.attachedToUnitId = null")
	leaveSave := strings.Index(leave, "await this.saveLine")
	if leaveCount < 0 || leaveLink < leaveCount || leaveSave < leaveLink {
		t.Errorf("leaveUnit must keep count one, clear the link, then persist; source:\n%s", leave)
	}

	armiesHTML := mustReadFile(t, filepath.Join(root, "web/templates/armies.html"))
	if strings.Contains(armiesHTML, `x-for="line in group.lines"`) {
		t.Fatal("roster lines must not use a nested x-for scope because its handlers can resolve the parent line for an officer card")
	}
	parentCard := strings.Index(armiesHTML, `:id="`+"`roster-line-${group.parent.id}`"+`"`)
	officerCard := strings.Index(armiesHTML, `:id="`+"`roster-line-${group.officer.id}`"+`"`)
	if parentCard < 0 || officerCard < parentCard {
		t.Errorf("roster markup must render the explicit parent card before the explicit officer card")
	}
	for _, binding := range []string{
		`@click="leaveUnit(group.officer)"`,
		`@change="saveLine(group.officer)"`,
		`@click="removeLine(group.officer)"`,
		`x-model.number="group.officer.miniCount"`,
	} {
		if !strings.Contains(armiesHTML, binding) {
			t.Errorf("officer card is missing deterministic officer binding %q", binding)
		}
	}
}

func TestAssignedOfficerGamePresentation(t *testing.T) {
	root := repoRoot(t)
	appJS := mustReadFile(t, filepath.Join(root, "web/static/app.js"))

	elected := appMethodSource(t, appJS, "electedAttachedOfficer(unit)")
	for _, requirement := range []string{"mini.isAttachment", "mini.isOfficer", "mini.removed", "mini.isTemporaryOfficer", "role.commander || role.champion"} {
		if !strings.Contains(elected, requirement) {
			t.Errorf("electedAttachedOfficer must require %q; source:\n%s", requirement, elected)
		}
	}

	effective := appMethodSource(t, appJS, "effectiveActivationNumber(unit)")
	officerActivation := strings.Index(effective, "officer?.stats?.a")
	baseActivation := strings.Index(effective, "unit?.activationNumber")
	if officerActivation < 0 || baseActivation < officerActivation {
		t.Errorf("effective activation must prefer the assigned officer and then fall back to the base unit; source:\n%s", effective)
	}

	marker := appMethodSource(t, appJS, "miniOfficerMarker(unit, mini)")
	commander := strings.Index(marker, `return "C"`)
	champion := strings.Index(marker, `return "H"`)
	ordinary := strings.Index(marker, `return "O"`)
	if commander < 0 || champion < commander || ordinary < champion {
		t.Errorf("SVG marker precedence must be Commander, Champion, then ordinary officer; source:\n%s", marker)
	}

	indexHTML := mustReadFile(t, filepath.Join(root, "web/templates/index.html"))
	for _, label := range []string{"Assigned Officer", "Race / Nation", "Equipment"} {
		if !strings.Contains(indexHTML, label) {
			t.Errorf("assigned officer statblock is missing %q", label)
		}
	}
	if strings.Contains(indexHTML, `class="mini-profiles"`) {
		t.Error("compact mini profiles must be replaced by the assigned officer statblock")
	}
}

func TestHistoryUsesActionSummaries(t *testing.T) {
	root := repoRoot(t)
	appJS := mustReadFile(t, filepath.Join(root, "web/static/app.js"))
	detail := appMethodSource(t, appJS, "actionHistoryDetail(action)")
	if !strings.Contains(detail, "action.messages") {
		t.Errorf("history details must use the action's user-facing messages; source:\n%s", detail)
	}
	if strings.Contains(detail, "JSON.stringify") {
		t.Errorf("history details must not expose raw result JSON; source:\n%s", detail)
	}

	indexHTML := mustReadFile(t, filepath.Join(root, "web/templates/index.html"))
	if !strings.Contains(indexHTML, `actionHistoryTitle(action)`) || !strings.Contains(indexHTML, `class="history-summary"`) {
		t.Errorf("history entries must render a human-readable title and summary")
	}
}

func appMethodSource(t *testing.T, appJS, signature string) string {
	t.Helper()
	start := strings.Index(appJS, signature+" {")
	if start < 0 {
		t.Fatalf("app.js is missing method %q", signature)
	}
	rest := appJS[start:]
	end := strings.Index(rest, "\n    },")
	if end < 0 {
		t.Fatalf("could not find end of app.js method %q", signature)
	}
	return rest[:end]
}

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("could not find repo root containing go.mod")
		}
		dir = parent
	}
}

func mustReadFile(t *testing.T, path string) string {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func appMethodNames(appJS string) map[string]bool {
	methods := map[string]bool{}
	methodPattern := regexp.MustCompile(`(?m)^\s*(?:async\s+)?([A-Za-z_$][A-Za-z0-9_$]*)\s*\([^)]*\)\s*\{`)
	for _, match := range methodPattern.FindAllStringSubmatch(appJS, -1) {
		methods[match[1]] = true
	}
	return methods
}

func alpineEventHandlerExpressions(template string) []string {
	attributePattern := regexp.MustCompile(`(?:@|x-on:)(?:click|change|input|submit|wheel)(?:\.[A-Za-z0-9_-]+)*="([^"]+)"`)
	matches := attributePattern.FindAllStringSubmatch(template, -1)
	expressions := make([]string, 0, len(matches))
	for _, match := range matches {
		expressions = append(expressions, match[1])
	}
	return expressions
}

func calledMethods(expression string) []string {
	callPattern := regexp.MustCompile(`\b([A-Za-z_$][A-Za-z0-9_$]*)\s*\(`)
	matches := callPattern.FindAllStringSubmatch(expression, -1)
	methods := make([]string, 0, len(matches))
	for _, match := range matches {
		methods = append(methods, match[1])
	}
	return methods
}

func knownBrowserGlobal(name string) bool {
	switch name {
	case "Boolean", "Math", "Number", "String":
		return true
	default:
		return false
	}
}

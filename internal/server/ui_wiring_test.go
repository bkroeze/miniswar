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
		},
		"web/templates/armies.html": {
			`x-model="line.attachedToUnitId"`,
			`attachmentParentOptions(line)`,
		},
		"web/templates/battlemaps.html": {
			`<option value="water">`,
			`@change="updateEditorTerrainTypeLabel()"`,
		},
		"web/static/app.js": {
			`type: "resolve_choice"`,
			`attachedToUnitId: line.attachedToUnitId || null`,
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
	command := strings.Index(attachmentKind, `return "Command"`)
	champion := strings.Index(attachmentKind, `return "Champion"`)
	if command < 0 || champion < 0 || command > champion {
		t.Errorf("attachmentKind must give Command precedence over Champion; source:\n%s", attachmentKind)
	}

	setGameFromResponse := appMethodSource(t, appJS, "async setGameFromResponse(response, options = {})")
	legalDetails := strings.Index(setGameFromResponse, "this.legalActionDetails")
	setGame := strings.Index(setGameFromResponse, "await this.setGame(")
	renderOverlays := strings.Index(setGameFromResponse, "this.renderOverlays();")
	if legalDetails < 0 || setGame < legalDetails || renderOverlays < setGame {
		t.Errorf("setGameFromResponse must refresh overlays after applying legal action details and the game; source:\n%s", setGameFromResponse)
	}

	targetedCommand := appMethodSource(t, appJS, "async submitTargetedCommand(target)")
	if !strings.Contains(targetedCommand, `options.useIndirect = Boolean(target.useIndirect)`) ||
		!strings.Contains(targetedCommand, `target.los?.indirect`) {
		t.Errorf("submitTargetedCommand must preserve explicit and LOS-derived indirect Fire Breath targeting; source:\n%s", targetedCommand)
	}

	targetOptions := appMethodSource(t, appJS, "actionTargetOptions(type)")
	if !strings.Contains(targetOptions, `["shoot", "fire_breath"].includes(type)`) {
		t.Errorf("actionTargetOptions must normalize indirect modes for shooting and Fire Breath; source:\n%s", targetOptions)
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

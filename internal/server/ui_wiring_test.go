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
		"web/templates/games.html",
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
			`miniCount: 1`,
			`this.effectiveActivationNumber(unit)`,
			`temporaryOfficer.textContent = "+"`,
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

func TestArmyTemplateJSONUIWiring(t *testing.T) {
	root := repoRoot(t)
	armiesHTML := mustReadFile(t, filepath.Join(root, "web/templates/armies.html"))
	for _, binding := range []string{
		`x-show="mode === 'template'"`,
		`id="army-template-json-file"`,
		`name="army-template-json-file"`,
		`accept=".json,application/json"`,
		`@change="loadTemplateJSON($event)"`,
		`id="load-template-json"`,
		`name="load-template-json"`,
		`@click="chooseTemplateJSONFile()"`,
		`id="save-template-json"`,
		`name="save-template-json"`,
		`@click="saveTemplateJSON()"`,
	} {
		if !strings.Contains(armiesHTML, binding) {
			t.Errorf("army template JSON controls are missing UI binding %q", binding)
		}
	}

	appJS := mustReadFile(t, filepath.Join(root, "web/static/app.js"))
	save := appMethodSource(t, appJS, "async saveTemplateJSON()")
	for _, requirement := range []string{
		`/export`,
		`response.blob()`,
		`link.download = filename`,
		`this.messages =`,
	} {
		if !strings.Contains(save, requirement) {
			t.Errorf("saveTemplateJSON must include %q; source:\n%s", requirement, save)
		}
	}

	load := appMethodSource(t, appJS, "async loadTemplateJSON(event)")
	for _, requirement := range []string{
		`JSON.parse(await file.text())`,
		`"/api/army-templates/import"`,
		`method: "POST"`,
		`await this.loadTemplates()`,
		`await this.selectTemplate(payload.template.id)`,
		`input.value = ""`,
		`this.messages =`,
	} {
		if !strings.Contains(load, requirement) {
			t.Errorf("loadTemplateJSON must include %q; source:\n%s", requirement, load)
		}
	}
}

func TestBattlemapJSONUIWiring(t *testing.T) {
	root := repoRoot(t)
	battlemapsHTML := mustReadFile(t, filepath.Join(root, "web/templates/battlemaps.html"))
	for _, binding := range []string{
		`id="battlemap-json-file"`,
		`name="battlemap-json-file"`,
		`accept=".json,application/json"`,
		`@change="loadBattlemapJSON($event)"`,
		`id="load-battlemap-json"`,
		`name="load-battlemap-json"`,
		`@click="chooseBattlemapJSONFile()"`,
		`id="save-battlemap-json"`,
		`name="save-battlemap-json"`,
		`@click="saveBattlemapJSON()"`,
		`:disabled="Boolean(battlemapJSONBusy) || !editorBattlemap"`,
	} {
		if !strings.Contains(battlemapsHTML, binding) {
			t.Errorf("battlemap JSON controls are missing UI binding %q", binding)
		}
	}

	appJS := mustReadFile(t, filepath.Join(root, "web/static/app.js"))
	save := appMethodSource(t, appJS, "async saveBattlemapJSON()")
	for _, requirement := range []string{
		`format: "miniswar-battlemap"`,
		`name: battlemap.name`,
		`widthMm: battlemap.widthMm`,
		`heightMm: battlemap.heightMm`,
		`terrains: battlemap.terrains || []`,
		`"/api/battlemaps/validate"`,
		`body: JSON.stringify(portableDocument)`,
		`if (!response.ok || !payload?.ok)`,
		`new Blob(`,
		`link.download = filename`,
		`this.messages =`,
		`this.battlemapJSONBusy = ""`,
	} {
		if !strings.Contains(save, requirement) {
			t.Errorf("saveBattlemapJSON must include %q; source:\n%s", requirement, save)
		}
	}

	load := appMethodSource(t, appJS, "async loadBattlemapJSON(event)")
	for _, requirement := range []string{
		`JSON.parse(await file.text())`,
		`"/api/battlemaps/import"`,
		`method: "POST"`,
		`await this.loadBattlemaps()`,
		`generation !== this.battlemapSelectionGeneration`,
		`this.selectBattlemapForEdit(payload.battlemap.id)`,
		`input.value = ""`,
		`this.messages =`,
		`this.battlemapJSONBusy = ""`,
	} {
		if !strings.Contains(load, requirement) {
			t.Errorf("loadBattlemapJSON must include %q; source:\n%s", requirement, load)
		}
	}

	selectForEdit := appMethodSource(t, appJS, "selectBattlemapForEdit(id)")
	if !strings.Contains(selectForEdit, "this.editorBattlemap.isBuiltin = Boolean(this.editorBattlemap.isBuiltin)") {
		t.Errorf("selectBattlemapForEdit must normalize an omitted custom-map isBuiltin flag to false; source:\n%s", selectForEdit)
	}
}

func TestRemotePlayerAccessUIWiring(t *testing.T) {
	root := repoRoot(t)
	indexHTML := mustReadFile(t, filepath.Join(root, "web/templates/index.html"))
	for _, binding := range []string{
		`x-model="setup.player1Control"`,
		`x-model="setup.player2Control"`,
		`<option value="human">Human</option>`,
		`<option value="remote">Remote</option>`,
		`x-show="remoteJoinKeysOpen"`,
		`aria-labelledby="remote-access-title"`,
		`x-for="access in remoteJoinKeys"`,
		`x-text="access.joinKey"`,
		`@click="copyRemoteJoinKey(access)"`,
		`role="status"`,
		`@click="dismissRemoteJoinKeys()"`,
	} {
		if !strings.Contains(indexHTML, binding) {
			t.Errorf("remote player access UI is missing binding %q", binding)
		}
	}
	if strings.Count(indexHTML, `<option value="human">Human</option>`) != 2 ||
		strings.Count(indexHTML, `<option value="remote">Remote</option>`) != 2 {
		t.Error("each player control selector must emit the exact human and remote values")
	}

	appJS := mustReadFile(t, filepath.Join(root, "web/static/app.js"))
	for _, defaultControl := range []string{
		`player1Control: "human"`,
		`player2Control: "human"`,
	} {
		if !strings.Contains(appJS, defaultControl) {
			t.Errorf("new-game setup is missing default %q", defaultControl)
		}
	}

	setupPayload := appMethodSource(t, appJS, "setupPayload()")
	for _, field := range []string{
		`player1Control: this.setup.player1Control`,
		`player2Control: this.setup.player2Control`,
	} {
		if !strings.Contains(setupPayload, field) {
			t.Errorf("setupPayload must send %q; source:\n%s", field, setupPayload)
		}
	}

	storageKey := appMethodSource(t, appJS, "playerAccessStorageKey(gameId, playerId)")
	for _, scope := range []string{`${String(gameId)}`, `${String(playerId)}`, `access-token`} {
		if !strings.Contains(storageKey, scope) {
			t.Errorf("player access storage key must be scoped by game and player using %q; source:\n%s", scope, storageKey)
		}
	}
	persist := appMethodSource(t, appJS, "persistHumanAccessTokens(gameId, playerAccess = [])")
	for _, requirement := range []string{
		`access?.control !== "human"`,
		`access.accessToken`,
		`localStorage.setItem`,
		`this.playerAccessStorageKey(gameId, access.playerId)`,
	} {
		if !strings.Contains(persist, requirement) {
			t.Errorf("human access token persistence must include %q; source:\n%s", requirement, persist)
		}
	}

	api := appMethodSource(t, appJS, "async api(path, options = {})")
	for _, requirement := range []string{
		`(placements|activate|actions)$/`,
		`(placements|activate|actions|rewind)$`,
		`try {`,
		`JSON.parse(request.body)`,
		`body = null`,
		`this.playerAccessToken(gameId, body.playerId)`,
		`if (token) headers.set("Authorization", ` + "`Bearer ${token}`" + `)`,
	} {
		if !strings.Contains(api, requirement) {
			t.Errorf("authenticated mutation wiring must include %q; source:\n%s", requirement, api)
		}
	}

	showKeys := appMethodSource(t, appJS, "showRemoteJoinKeys(playerAccess = [])")
	for _, requirement := range []string{
		`access?.control === "remote"`,
		`access.joinKey`,
		`this.remoteJoinKeysOpen = this.remoteJoinKeys.length > 0`,
	} {
		if !strings.Contains(showKeys, requirement) {
			t.Errorf("remote join-key display must include %q; source:\n%s", requirement, showKeys)
		}
	}
	if strings.Contains(showKeys, "location") || strings.Contains(showKeys, "URL") {
		t.Errorf("remote join keys must not be written to a URL; source:\n%s", showKeys)
	}

	copyKey := appMethodSource(t, appJS, "async copyRemoteJoinKey(access)")
	for _, requirement := range []string{
		`navigator.clipboard.writeText(access.joinKey)`,
		`"Copied."`,
		`"Copy failed. Select and copy the key manually."`,
	} {
		if !strings.Contains(copyKey, requirement) {
			t.Errorf("join-key copy feedback must include %q; source:\n%s", requirement, copyKey)
		}
	}
}

func TestBrowserJoinAndSeatControlUIWiring(t *testing.T) {
	root := repoRoot(t)
	indexHTML := mustReadFile(t, filepath.Join(root, "web/templates/index.html"))
	for _, binding := range []string{
		`@click="openJoinGame()"`,
		`x-show="joinGameOpen"`,
		`role="dialog"`,
		`aria-modal="true"`,
		`aria-labelledby="join-game-title"`,
		`x-model="joinCredential"`,
		`@submit.prevent="submitJoinGame()"`,
		`x-show="joinGameLoading"`,
		`x-show="joinGameError"`,
		`role="alert"`,
		`pendingChoice() && canControlPlayer(`,
		`pendingCombatChoice() && canControlPlayer(`,
		`x-show="game && !isSetupPhase() && canControlCurrentTurn()"`,
		`x-show="isSetupPhase() && canControlCurrentTurn()"`,
		`x-show="canControlCurrentTurn()" @click="confirmPlacement()"`,
	} {
		if !strings.Contains(indexHTML, binding) {
			t.Errorf("browser join and seat-control UI is missing binding %q", binding)
		}
	}

	appJS := mustReadFile(t, filepath.Join(root, "web/static/app.js"))
	submitJoin := appMethodSource(t, appJS, "async submitJoinGame()")
	for _, requirement := range []string{
		`credential.startsWith("join_")`,
		`credential.startsWith("mws_")`,
		`"/api/games/join"`,
		`"/api/games/session"`,
		`crypto.getRandomValues(bytes)`,
		`const pendingJoin = this.pendingJoin(credential)`,
		`this.persistPendingJoin(credential, this.joinRedemptionKey)`,
		`if (isJoinKey && !this.persistPendingJoin(credential, this.joinRedemptionKey))`,
		`if (isJoinKey && tokenPersisted) this.clearPendingJoin(credential)`,
		`body: JSON.stringify({ joinKey: credential, redemptionKey: this.joinRedemptionKey })`,
		"Authorization: `Bearer ${credential}`",
		`const token = isAccessToken ? credential : response.accessToken`,
		`this.persistPlayerAccessToken(response.game.id, response.playerId, token)`,
		`await this.setGameFromResponse(response`,
		`this.joinGameOpen = false`,
	} {
		if !strings.Contains(submitJoin, requirement) {
			t.Errorf("join/session submission must include %q; source:\n%s", requirement, submitJoin)
		}
	}
	pendingJoins := appMethodSource(t, appJS, "pendingJoins()")
	for _, requirement := range []string{`sessionStorage.getItem`, `Array.isArray(stored)`, `pending.joinKey.startsWith("join_")`, `/^redeem_[a-f0-9]{64}$/`} {
		if !strings.Contains(pendingJoins, requirement) {
			t.Errorf("pending join recovery must include %q; source:\n%s", requirement, pendingJoins)
		}
	}
	persistPendingJoin := appMethodSource(t, appJS, "persistPendingJoin(joinKey, redemptionKey)")
	if !strings.Contains(persistPendingJoin, "entry.joinKey === joinKey && entry.redemptionKey === redemptionKey") ||
		!strings.Contains(persistPendingJoin, "entry.joinKey !== joinKey") || !strings.Contains(persistPendingJoin, "pending.push({ joinKey, redemptionKey })") ||
		!strings.Contains(persistPendingJoin, "sessionStorage.setItem") || !strings.Contains(persistPendingJoin, "JSON.stringify(pending)") {
		t.Errorf("pending join persistence must retain both retry secrets; source:\n%s", persistPendingJoin)
	}
	clearPendingJoin := appMethodSource(t, appJS, "clearPendingJoin(joinKey)")
	if !strings.Contains(clearPendingJoin, "entry.joinKey !== joinKey") || !strings.Contains(clearPendingJoin, "JSON.stringify(pending)") {
		t.Errorf("successful join cleanup must preserve unresolved join pairs; source:\n%s", clearPendingJoin)
	}
	openJoin := appMethodSource(t, appJS, "openJoinGame()")
	if !strings.Contains(openJoin, "const pendingJoin = this.pendingJoin()") || !strings.Contains(openJoin, "this.joinCredential = pendingJoin.joinKey") {
		t.Errorf("join dialog must restore a pending retry after close or reload; source:\n%s", openJoin)
	}
	if strings.Contains(submitJoin, "location") || strings.Contains(submitJoin, "URLSearchParams") {
		t.Errorf("credentials must never be written to a URL; source:\n%s", submitJoin)
	}

	persistToken := appMethodSource(t, appJS, "persistPlayerAccessToken(gameId, playerId, accessToken)")
	for _, requirement := range []string{
		`this.playerAccessStorageKey(gameId, playerId)`,
		`this.playerAccessTokens`,
		`localStorage.setItem(key, accessToken)`,
	} {
		if !strings.Contains(persistToken, requirement) {
			t.Errorf("joined seat token persistence must include %q; source:\n%s", requirement, persistToken)
		}
	}

	playerToken := appMethodSource(t, appJS, "playerAccessToken(gameId, playerId)")
	if !strings.Contains(playerToken, `localStorage.getItem(key)`) {
		t.Errorf("seat scoping must restore persisted tokens on reload; source:\n%s", playerToken)
	}

	applyTimeline := appMethodSource(t, appJS, "applyTimelineFromResponse(response)")
	for _, requirement := range []string{
		`latestStateVersion < this.timelineStateVersion) return false`,
		`Object.prototype.hasOwnProperty.call(response, "accessRequired")`,
		`this.gameAccessRequired = Boolean(response.accessRequired)`,
		`response.game.id !== this.game?.id`,
		`this.assignedPlayerGameId = response.game?.id`,
		`this.assignedPlayerGameId = ""`,
	} {
		if !strings.Contains(applyTimeline, requirement) {
			t.Errorf("response accessRequired handling must include %q; source:\n%s", requirement, applyTimeline)
		}
	}
	setGameFromResponse := appMethodSource(t, appJS, "async setGameFromResponse(response, options = {})")
	for _, requirement := range []string{
		`responseGameId !== currentGameId && !options.allowGameChange`,
		`if (!this.applyTimelineFromResponse(response)) return false`,
	} {
		if !strings.Contains(setGameFromResponse, requirement) {
			t.Errorf("response installation must include %q; source:\n%s", requirement, setGameFromResponse)
		}
	}

	canControlPlayer := appMethodSource(t, appJS, "canControlPlayer(playerId)")
	for _, requirement := range []string{
		`if (!this.gameAccessRequired) return true`,
		`this.playerAccessToken(this.game.id, playerId)`,
	} {
		if !strings.Contains(canControlPlayer, requirement) {
			t.Errorf("player control derivation must include %q; source:\n%s", requirement, canControlPlayer)
		}
	}

	for signature, guard := range map[string]string{
		"async confirmPlacement()":                                `this.canControlPlayer(unit.playerId)`,
		"async resolveChoice(option)":                             `this.canControlPlayer(playerId)`,
		"async resolveCombatChoice(combatChoice, distanceMm = 0)": `this.canControlPlayer(choice.winningPlayerId)`,
		"canActivate()":                                           `this.canControlPlayer(this.game.activePlayer)`,
		"canAct()":                                                `this.canControlPlayer(this.game.currentActivation.playerId)`,
		"legalActionSummaries()":                                  `this.canControlCurrentTurn()`,
		"async arenaClicked(event)":                               `this.canControlCurrentTurn()`,
		"renderOverlays()":                                        `this.canControlCurrentTurn()`,
	} {
		source := appMethodSource(t, appJS, signature)
		if !strings.Contains(source, guard) {
			t.Errorf("%s must guard opponent commands with %q; source:\n%s", signature, guard, source)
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

func TestOfficerAssignmentUIBehavior(t *testing.T) {
	root := repoRoot(t)
	appJS := mustReadFile(t, filepath.Join(root, "web/static/app.js"))
	for _, signature := range []string{"async selectTemplate(id)", "async selectArmy(id)"} {
		source := appMethodSource(t, appJS, signature)
		if !strings.Contains(source, "const generation = ++this.selectionGeneration") || !strings.Contains(source, "generation === this.selectionGeneration") {
			t.Errorf("%s must supersede stale selection responses; source:\n%s", signature, source)
		}
	}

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
	if !strings.Contains(join, "if (this.officerAssignmentPending) return") || !strings.Contains(join, "await this.assignOfficer(line, parent.id") {
		t.Errorf("joinUnit must serialize officer assignment and persist through the authoritative helper; source:\n%s", join)
	}

	leave := appMethodSource(t, appJS, "async leaveUnit(line)")
	if !strings.Contains(leave, "if (this.officerAssignmentPending) return") || !strings.Contains(leave, "await this.assignOfficer(line, null") {
		t.Errorf("leaveUnit must serialize officer assignment and persist through the authoritative helper; source:\n%s", leave)
	}
	assign := appMethodSource(t, appJS, "async assignOfficer(line, attachedToUnitId, confirmation)")
	if !strings.Contains(assign, "this.officerAssignmentPending = true") || !strings.Contains(assign, "miniCount: 1") || !strings.Contains(assign, "this.officerAssignmentPending = false") ||
		!strings.Contains(assign, "this.applySelectedResponse(response, context)") || !strings.Contains(assign, "this.selectedContextIsCurrent(context)") {
		t.Errorf("assignOfficer must hold the assignment lock through the authoritative response; source:\n%s", assign)
	}
	for _, signature := range []string{
		"async saveSelectedMeta()",
		"async addUnit(unit)",
		"async saveLine(line, confirmation = \"\")",
		"async removeLine(line)",
	} {
		source := appMethodSource(t, appJS, signature)
		if !strings.Contains(source, "this.selectedContext()") || !strings.Contains(source, "this.applySelectedResponse(response, context)") {
			t.Errorf("%s must reject stale roster mutation responses; source:\n%s", signature, source)
		}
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
		`:disabled="officerAssignmentPending"`,
		`@change="saveLine(group.officer)"`,
		`@click="removeLine(group.officer)"`,
		`x-model.number="group.officer.miniCount"`,
	} {
		if !strings.Contains(armiesHTML, binding) {
			t.Errorf("officer card is missing deterministic officer binding %q", binding)
		}
	}
}

func TestLiveGameSSELifecycle(t *testing.T) {
	appJS := mustReadFile(t, filepath.Join(repoRoot(t), "web/static/app.js"))
	start := appMethodSource(t, appJS, "startGameEvents()")
	for _, requirement := range []string{
		"new EventSource",
		`source.addEventListener("state"`,
		"notification.stateVersion",
		"this.refreshGameFromEvents(gameId, generation)",
		"generation !== this.gameEventGeneration",
	} {
		if !strings.Contains(start, requirement) {
			t.Errorf("startGameEvents is missing %q; source:\n%s", requirement, start)
		}
	}
	refresh := appMethodSource(t, appJS, "async refreshGameFromEvents(gameId, generation)")
	for _, requirement := range []string{
		"await this.setGameFromResponse(response)",
		"this.viewStep > this.currentStep",
		"await this.waitForGameEventRetry",
		"failures += 1",
		"continue",
		"generation !== this.gameEventGeneration || this.game?.id !== gameId",
		"this.startGameEvents()",
	} {
		if !strings.Contains(refresh, requirement) {
			t.Errorf("refreshGameFromEvents is missing %q; source:\n%s", requirement, refresh)
		}
	}
	followFork := appMethodSource(t, appJS, "async followForkFromEvents(sourceGameId, childGameId, generation, notification)")
	for _, requirement := range []string{"allowGameChange: true", "this.preserveStepURL", "navigationGeneration !== this.navigationGeneration", "await this.refreshGameFromEvents(sourceGameId, generation)"} {
		if !strings.Contains(followFork, requirement) {
			t.Errorf("accepted fork event handoff is missing %q; source:\n%s", requirement, followFork)
		}
	}
	closeEvents := appMethodSource(t, appJS, "closeGameEvents()")
	if !strings.Contains(closeEvents, "gameEventSource?.close()") {
		t.Errorf("closeGameEvents must close the active stream; source:\n%s", closeEvents)
	}
	setGame := appMethodSource(t, appJS, "async setGameFromResponse(response, options = {})")
	if !strings.Contains(setGame, "this.startGameEvents()") {
		t.Errorf("historical and live views must retain the game SSE subscription; source:\n%s", setGame)
	}
}

func TestBrowserHistoryPansAndForksExplicitly(t *testing.T) {
	root := repoRoot(t)
	appJS := mustReadFile(t, filepath.Join(root, "web/static/app.js"))
	viewStep := appMethodSource(t, appJS, "async viewGameStep(step)")
	for _, requirement := range []string{"requestedStep", `/steps/${requestedStep}`, "this.game?.id !== gameId", "const installed = await this.setGameFromResponse(response", "if (!installed) return"} {
		if !strings.Contains(viewStep, requirement) {
			t.Errorf("viewGameStep is missing %q; source:\n%s", requirement, viewStep)
		}
	}
	fork := appMethodSource(t, appJS, "async forkHere()")
	for _, requirement := range []string{"/fork", "expectedStateVersion: this.timelineStateVersion", "playerId", "this.playerAccessToken(sourceGameId, playerId)", "this.game?.id !== sourceGameId", "if (!installed) return"} {
		if !strings.Contains(fork, requirement) {
			t.Errorf("forkHere is missing %q; source:\n%s", requirement, fork)
		}
	}
	canFork := appMethodSource(t, appJS, "canForkViewedStep()")
	for _, requirement := range []string{"!this.game.selectedGameId", "this.forkRequesterPlayerId(this.game.id) !== null"} {
		if !strings.Contains(canFork, requirement) {
			t.Errorf("fork availability is missing %q; source:\n%s", requirement, canFork)
		}
	}
	requester := appMethodSource(t, appJS, "forkRequesterPlayerId(gameId)")
	for _, requirement := range []string{"this.assignedPlayerGameId === gameId", "cached.some", "if (this.gameAccessRequired) return null"} {
		if !strings.Contains(requester, requirement) {
			t.Errorf("fork requester selection is missing %q; source:\n%s", requirement, requester)
		}
	}
	resolveChoice := appMethodSource(t, appJS, "async resolveChoice(option)")
	for _, requirement := range []string{
		"const sourceGameId = this.game.id",
		"this.gameNavigationContext()",
		"this.installMutationResponse(response, navigationContext",
	} {
		if !strings.Contains(resolveChoice, requirement) {
			t.Errorf("fork choice handoff is missing %q; source:\n%s", requirement, resolveChoice)
		}
	}
	indexHTML := mustReadFile(t, filepath.Join(root, "web/templates/index.html"))
	for _, requirement := range []string{`type="radio" name="history-step"`, `@change="viewGameStep(`, `@click="forkHere()"`} {
		if !strings.Contains(indexHTML, requirement) {
			t.Errorf("history controls are missing %q", requirement)
		}
	}
	if strings.Contains(indexHTML, `@click="rewind(`) {
		t.Error("history controls must not destructively rewind while panning")
	}
	if strings.Contains(indexHTML, "`${pendingChoice().unitId}`") || !strings.Contains(indexHTML, "pendingChoice().unitId].filter(Boolean)") {
		t.Error("unit-less pending choices must omit undefined unit metadata")
	}

	selectedSession := appMethodSource(t, appJS, "async selectedSessionForGame(gameId)")
	for _, requirement := range []string{`"/api/games/session"`, "this.cachedPlayerAccessEntries(gameId)", "this.copyPlayerAccessTokens(gameId, response.game.id)"} {
		if !strings.Contains(selectedSession, requirement) {
			t.Errorf("selected-session recovery is missing %q; source:\n%s", requirement, selectedSession)
		}
	}
	loadGame := appMethodSource(t, appJS, "async loadGameFromLocation()")
	for _, requirement := range []string{"reference.step === null", "this.selectedSessionForGame(reference.id)", "this.followSelectedGame(response)", "preserveStepURL: reference.step !== null"} {
		if !strings.Contains(loadGame, requirement) {
			t.Errorf("game-route recovery is missing %q; source:\n%s", requirement, loadGame)
		}
	}
	followSelected := appMethodSource(t, appJS, "async followSelectedGame(response)")
	for _, requirement := range []string{"response.game.selectedGameId", "visited.has(response.game.id)", "this.copyPlayerAccessTokens(response.game.id, selected.game.id)", "Unable to load selected game", "catch {"} {
		if !strings.Contains(followSelected, requirement) {
			t.Errorf("durable selected-game recovery is missing %q; source:\n%s", requirement, followSelected)
		}
	}
	refreshFromEvents := appMethodSource(t, appJS, "async refreshGameFromEvents(gameId, generation)")
	for _, requirement := range []string{"!this.preserveStepURL", "response = await this.followSelectedGame(response)", "allowGameChange: true"} {
		if !strings.Contains(refreshFromEvents, requirement) {
			t.Errorf("event recovery is missing %q; source:\n%s", requirement, refreshFromEvents)
		}
	}
	followFork := appMethodSource(t, appJS, "async followForkFromEvents(sourceGameId, childGameId, generation, notification)")
	for _, requirement := range []string{"this.preserveStepURL", "this.refreshGameFromEvents(sourceGameId, generation)", "this.followSelectedGame(response)", "response.game.id"} {
		if !strings.Contains(followFork, requirement) {
			t.Errorf("fork handoff is missing %q; source:\n%s", requirement, followFork)
		}
	}
	savedGameURL := appMethodSource(t, appJS, "savedGameURL(saved)")
	if strings.Contains(savedGameURL, "/steps/") || !strings.Contains(savedGameURL, "encodeURIComponent(saved.id)") {
		t.Errorf("saved-game links must use the canonical resumable route; source:\n%s", savedGameURL)
	}
	setGameFromResponse := appMethodSource(t, appJS, "async setGameFromResponse(response, options = {})")
	for _, requirement := range []string{`hasOwnProperty.call(options, "preserveStepURL")`, "this.preserveStepURL = Boolean(options.preserveStepURL)"} {
		if !strings.Contains(setGameFromResponse, requirement) {
			t.Errorf("step URL mode must persist via %q; source:\n%s", requirement, setGameFromResponse)
		}
	}
	viewGameStep := appMethodSource(t, appJS, "async viewGameStep(step)")
	if !strings.Contains(viewGameStep, "this.navigationGeneration += 1") {
		t.Errorf("history navigation must invalidate pending mutations; source:\n%s", viewGameStep)
	}
	for _, method := range []string{
		"async forkHere()",
		"async activate()",
		"async confirmPlacement()",
		"async takeAction(type, options = {})",
		"async shootTarget(targetOrUnitId)",
		"async resolveChoice(option)",
		"async resolveCombatChoice(combatChoice, distanceMm = 0)",
	} {
		source := appMethodSource(t, appJS, method)
		for _, requirement := range []string{"this.gameNavigationContext()", "this.installMutationResponse(response, navigationContext"} {
			if !strings.Contains(source, requirement) {
				t.Errorf("%s must guard response installation with %q; source:\n%s", method, requirement, source)
			}
		}
	}
	installMutation := appMethodSource(t, appJS, "async installMutationResponse(response, navigationContext, options = {})")
	for _, requirement := range []string{"this.gameNavigationIsCurrent(navigationContext)", "allowGameChange: handoff", "preserveStepURL: false", "this.copyPlayerAccessTokens(sourceGameId, responseGameId)"} {
		if !strings.Contains(installMutation, requirement) {
			t.Errorf("mutation handoff is missing %q; source:\n%s", requirement, installMutation)
		}
	}
	api := appMethodSource(t, appJS, "async api(path, options = {})")
	if strings.Contains(api, "this.setGameFromResponse(") || strings.Contains(api, "this.applyTimelineFromResponse(") {
		t.Errorf("transport helper must not install conflict responses before navigation guards; source:\n%s", api)
	}
	gameURL := appMethodSource(t, appJS, "gameURL(game = this.game, step = game === this.game ? this.viewStep : this.gameStep(game), preserveStep = false)")
	if !strings.Contains(gameURL, "step === this.currentStep") || !strings.Contains(gameURL, "return `/games/${encodeURIComponent(game.id)}`") {
		t.Errorf("active game URLs must be resumable without a step suffix; source:\n%s", gameURL)
	}
	parentURL := appMethodSource(t, appJS, "parentGameURL()")
	if !strings.Contains(parentURL, "encodeURIComponent(this.game.id)") || !strings.Contains(parentURL, "/fork-origin") {
		t.Errorf("fork-origin links must remain on the immutable child branch; source:\n%s", parentURL)
	}
	routeReference := appMethodSource(t, appJS, "gameRouteReference()")
	if !strings.Contains(routeReference, "/fork-origin") || !strings.Contains(routeReference, "origin: Boolean") {
		t.Errorf("fork-origin routes must remain distinct from numeric history; source:\n%s", routeReference)
	}
	rejectReadOnly := appMethodSource(t, appJS, "rejectReadOnlyAction()")
	if !strings.Contains(rejectReadOnly, "this.historyStepLoading") {
		t.Errorf("history navigation must lock mutations; source:\n%s", rejectReadOnly)
	}
	reconcileMutation := appMethodSource(t, appJS, "async installMutationResponse(response, navigationContext, options = {})")
	for _, requirement := range []string{"!response.ok && this.preserveStepURL", "this.applyTimelineFromResponse(response)", "this.applyAuthoritativeHistoryMetadata(response)"} {
		if !strings.Contains(reconcileMutation, requirement) {
			t.Errorf("pinned conflict reconciliation is missing %q; source:\n%s", requirement, reconcileMutation)
		}
	}
}

func TestHistoryVCRAndSidebarDisclosuresAreWired(t *testing.T) {
	root := repoRoot(t)
	appJS := mustReadFile(t, filepath.Join(root, "web/static/app.js"))
	if !strings.Contains(appJS, "sidebarSections: { details: true, feedback: true, history: true }") {
		t.Fatal("sidebar disclosure state must initialize each requested section as expanded")
	}
	toggle := appMethodSource(t, appJS, "toggleSidebarSection(section)")
	if !strings.Contains(toggle, "this.sidebarSections[section] = !this.sidebarSections[section]") {
		t.Errorf("toggleSidebarSection must invert the requested disclosure; source:\n%s", toggle)
	}

	indexHTML := mustReadFile(t, filepath.Join(root, "web/templates/index.html"))
	for _, section := range []string{"details", "feedback", "history"} {
		for _, requirement := range []string{
			`@click="toggleSidebarSection('` + section + `')"`,
			`aria-controls="` + section + `-section-body"`,
			`x-show="sidebarSections.` + section + `"`,
		} {
			if !strings.Contains(indexHTML, requirement) {
				t.Errorf("%s disclosure is missing %q", section, requirement)
			}
		}
	}
	for _, requirement := range []string{
		`@click="viewGameStep(0)"`,
		`@click="viewGameStep(viewStep - 1)"`,
		"x-text=\"`Step ${viewStep} of ${currentStep}`\"",
		`@click="viewGameStep(viewStep + 1)"`,
		`@click="viewGameStep(currentStep)"`,
		`:disabled="forkLoading || historyStepLoading`,
	} {
		if !strings.Contains(indexHTML, requirement) {
			t.Errorf("history VCR controls are missing %q", requirement)
		}
	}
	if !strings.Contains(indexHTML, `:disabled="historyStepLoading || isReadOnlyGame()"`) {
		t.Error("pending decisions must be disabled while history navigation is loading")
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

	renderArena := appMethodSource(t, appJS, "renderArena()")
	temporary := strings.Index(renderArena, "if (role.temporaryOfficer)")
	commander := strings.Index(renderArena, "else if (role.commander || role.champion)")
	officer := strings.Index(renderArena, "else if (role.officer)")
	if temporary < 0 || commander < temporary || officer < commander || !strings.Contains(renderArena[temporary:commander], `temporaryOfficer.textContent = "+"`) {
		t.Errorf("SVG marker precedence must be temporary officer, Commander or Champion, then ordinary officer; source:\n%s", renderArena)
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

func TestArenaUnitStatePresentation(t *testing.T) {
	root := repoRoot(t)
	appJS := mustReadFile(t, filepath.Join(root, "web/static/app.js"))
	status := appMethodSource(t, appJS, "unitFormationStatus(unit)")
	if !strings.Contains(status, "this.unitActivatedThisRound(unit.id)") || strings.Contains(status, "unitMovedThisRound") {
		t.Errorf("formation status must represent activation state; source:\n%s", status)
	}

	renderArena := appMethodSource(t, appJS, "renderArena()")
	for _, requirement := range []string{
		`const isInteractive = !unit.preview && !unit.broken`,
		`if (!isInteractive) {`,
		`group.setAttribute("pointer-events", "none")`,
		"if (isInteractive) {\n          group.addEventListener",
		"if (isInteractive) {\n            miniGroup.setAttribute(\"role\", \"button\")",
		`status.includes("✓") ? "activated" : ""`,
	} {
		if !strings.Contains(renderArena, requirement) {
			t.Errorf("renderArena is missing unit-state behavior %q; source:\n%s", requirement, renderArena)
		}
	}
	if strings.Contains(renderArena, `status.includes("✓") ? "moved"`) {
		t.Errorf("renderArena must not describe the activation indicator as movement; source:\n%s", renderArena)
	}

	appCSS := mustReadFile(t, filepath.Join(root, "web/static/app.css"))
	if !strings.Contains(appCSS, ".unit.broken,\n.unit.broken * {\n  pointer-events: none;") {
		t.Error("broken units and their descendants must be excluded from SVG hit-testing")
	}
}

func TestArenaUnitLabelsRemainReadable(t *testing.T) {
	appJS := mustReadFile(t, filepath.Join(repoRoot(t), "web/static/app.js"))
	renderArena := appMethodSource(t, appJS, "renderArena()")
	for _, requirement := range []string{
		`const labelWidth = Math.min(this.battlemapWidth(), Math.max(72, formationWidth))`,
		"transform: `translate(${labelAnchorX} ${labelAnchorY}) rotate(${-(unit.facingDeg || 0)})`",
		`x: Math.max(labelWidth / 2, Math.min(this.battlemapWidth() - labelWidth / 2, desiredLabelWorld.x))`,
		`y: Math.max(labelHeight / 2, Math.min(this.battlemapHeight() - labelHeight / 2, desiredLabelWorld.y))`,
	} {
		if !strings.Contains(renderArena, requirement) {
			t.Errorf("renderArena is missing readable unit-label behavior %q; source:\n%s", requirement, renderArena)
		}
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
	if !strings.Contains(indexHTML, `actionHistoryTitle(action,`) || !strings.Contains(indexHTML, `class="history-summary"`) {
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

# Miniswar App

## Summary

Miniswar is a Go web app with SQLite-backed game state, JSON APIs for all game actions, army and roster management, reusable battlemaps, and an SVG arena UI driven by Alpine.js. The current app supports catalog-backed armies, character attachments, templates, local and remote-controlled seats, multi-unit setup, activation rolls, alternating activations, movement, shooting and implemented special-ability actions, move-into-combat resolution, morale, pushback and rules choices, a saved-game browser, read-only history navigation, negotiated forks, administrative rewind, and URL-addressable game steps.

## Key Changes

- `cmd/miniswar` starts the HTTP server with `-addr` and `-db` flags. Local runs default to `miniswar.sqlite`; the production container passes `-db /storage/miniswar.sqlite` for Single Server persistent storage.
- `internal/version/VERSION` stores the base app version. Local `just` builds and runs pass the current branch through ldflags, Docker builds accept `APP_VERSION`, `APP_BRANCH`, and `APP_DEFAULT_BRANCH`, and branch builds display a sanitized `base-branch` suffix while default-branch builds display the bare base version.
- `.github/workflows/bump-version.yml` increments the minor decimal base version after merged PRs, skipping the initial `fm/miniswar-version-f9` versioning PR.
- `internal/game` owns rules, state transitions, layouts, activation, movement, shooting, combat, morale, legal actions, and rewind snapshots.
- `internal/store` persists games, linked history steps, fork origins and lineage, the imported unit catalog, army templates, and army rosters in SQLite. Ordinary filesystem database paths create missing parent directories before opening; `:memory:` and `file:` SQLite DSNs skip parent directory handling.
- `web` serves the landing page, management pages, CSS, Alpine.js, and SVG rendering.
- The store imports `data/units.json`, including each unit's nation and race, into `catalog_units` and `catalog_unit_terrains` when it opens. Missing races default to the unit's nation.
- The arena is rendered entirely in SVG using millimeter coordinates. Each unit has a player-colored formation footprint and an upright, map-edge-clamped label showing its name, assigned Commander or Champion name, activation checkmark, and broken marker. Minis are rectangles sized by base dimensions, with facing and officer-role markers; broken units remain visible but are non-interactive. Contextual controls remain adjacent to the selected unit.
- During play, the browser uses a top gameplay banner plus SVG controls near the active unit instead of a right-side action form. The active unit's move control opens clickable forward and backward movement bars, and eligible shooting units can open server-provided clickable target crosses. Feedback and read-only step history live in collapsible left-bar sections with unit details. Players may request a fork from a viewed step, the opposing player must accept it, and the URL follows the selected branch and step.
- Current and historical game-state responses include a monotonic `stateVersion`, a normalized machine-actionable `decision`, and complete legal action options with submit-ready request bodies and parameter constraints. Agents can preview deterministic actions without persistence and use SSE notifications to wait for state changes without the browser.
- Battlemaps are saved in SQLite with dimensions and rectangular terrain zones. The browser editor can load and save portable, versioned battlemap JSON files, and active games copy the chosen map definition so later library edits do not mutate saved or rewindable game state.
- Setup can use saved army rosters for either player, or fall back to manual units when no roster is selected.
- Unit layout uses stable mini keys like `p1-u1-m01`; the officer defaults to one of the center positions in the front rank. A roster or template can attach a single Champion or Command (X) character to a parent unit, subject to race, nesting, and maximum-size rules; the attached character becomes its officer.

## Public Interfaces

- Browser routes:
  - `GET /` renders the landing page and game shell.
  - `GET /games` renders the sortable saved-game browser with fork lineage.
  - `GET /games/{id}` renders the game shell and loads the latest saved state for that game.
  - `GET /games/{id}/steps/{step}` renders the game shell and loads a specific action-history step for that game.
  - `GET /games/{id}/fork-origin` renders the immutable ancestor state from which a fork was created.
  - `GET /armies` renders the army template and roster manager.
  - `GET /battlemaps` renders the reusable battlemap library and rectangular terrain editor.
  - `GET /static/*` serves CSS, JavaScript, and Alpine.js.
- The landing page footer renders the display version and `Copyright (c) 2026 Bruce Kroeze`.
- Catalog API:
  - `GET /api/catalog/units?nation=&terrain=` returns catalog units, optionally filtered by exact nation and terrain.
  - `GET /api/catalog/filters` returns available `nations` and `terrains`.
- Army template API:
  - `GET /api/army-templates` lists templates.
  - `POST /api/army-templates` creates a template from `{ "name": string, "targetPoints": number }`.
  - `GET /api/army-templates/{id}` returns a template with units.
  - `PATCH /api/army-templates/{id}` updates template name and target points.
  - `POST /api/army-templates/{id}/units` adds a catalog unit from `{ "catalogUnitId": string, "moniker": string, "miniCount": number, "attachedToUnitId": string|null }`.
  - `PATCH /api/army-templates/{id}/units/{unitID}` updates default moniker, mini count, and optional attachment.
  - `DELETE /api/army-templates/{id}/units/{unitID}` removes a template unit.
- Army roster API:
  - `GET /api/armies` lists rosters.
  - `POST /api/armies` creates a roster from `{ "name": string, "targetPoints": number }`.
  - `POST /api/armies/from-template` creates a roster from `{ "templateId": string, "name": string }`.
  - `GET /api/armies/{id}` returns a roster with units.
  - `PATCH /api/armies/{id}` updates roster name and target points.
  - `POST /api/armies/{id}/units` adds a catalog unit from `{ "catalogUnitId": string, "moniker": string, "miniCount": number, "attachedToUnitId": string|null }`.
  - `PATCH /api/armies/{id}/units/{unitID}` updates moniker, mini count, current health, and optional attachment.
  - `DELETE /api/armies/{id}/units/{unitID}` removes a roster unit.
- Battlemap API:
  - `GET /api/battlemaps` lists saved battlemaps.
  - `POST /api/battlemaps` creates a battlemap from `{ "name": string, "widthMm": number, "heightMm": number, "terrains": [] }`; omitted dimensions default to `760x520mm` and omitted terrain defaults to an empty list.
  - `POST /api/battlemaps/import` validates a portable battlemap document and creates a custom battlemap with a fresh internal ID.
  - `POST /api/battlemaps/validate` validates a portable battlemap document without changing stored data.
  - `GET /api/battlemaps/{id}` returns one battlemap.
  - `GET /api/battlemaps/{id}/export` returns a portable battlemap document with a safe JSON attachment filename.
  - `PATCH /api/battlemaps/{id}` updates custom battlemap name, dimensions, and terrain.
  - `DELETE /api/battlemaps/{id}` deletes custom battlemaps. Built-in starter maps are protected from update and delete.
- Game API: `GET /api/openapi.yaml` serves the authoritative OpenAPI 3.1 contract for game creation, remote-seat access, inspection, version-checked play, deterministic previews, SSE notifications, history, negotiated forks, selected-branch redirects, and administrator-authenticated rewind. The source document is `web/static/openapi.yaml`.
- Army and catalog responses use the same `ok`, domain object, and `messages` pattern.
- `battlemapId` defaults to a saved starter map. Game creation resolves the ID through the battlemap store, copies the map definition into the game, and rejects unknown IDs.
- Adding template or roster units with `miniCount` omitted or `0` uses one full rank for that base size, and counts above the base maximum are clamped. Roster `currentHealth` is clamped between `0` and the unit's max health.

## Game Behavior

- On round 1, randomly choose the first player and record the seed and opening initiative.
- Players alternate activations. Each unbroken unit activates once per round, then a new round begins.
- Activation roll: normally roll two ten-sided dice. A nearby friendly commander adds one die and each officer death removes one, with a minimum of one and maximum of three dice. If any die is greater than or equal to the unit activation number, activation succeeds.
- Player 1 unit activation number is `5`; player 2 unit activation number is `4`.
- Disordered units activate at activation number +1. If a disordered unit succeeds, disorder clears and that activation is limited to one simple action.
- Successful activation grants two actions. Failed activation grants one simple action.
- Legal active actions are:
  - `move`: straight forward up to movement limit, backward up to half. A second move in the same activation has half movement.
  - `pivot`: rotate unit around the officer by default, or around a selected mini key anchor when supplied.
  - `about_face`: reverse facing and reorganize ranks according to the base layout rules.
  - `shoot`: attack one legal enemy target with a listed shooting weapon.
  - `discorporate`: replace both normal actions with a teleport when the unit has Discorporate.
  - `fire_breath` and `poisonous_breath`: make the corresponding special ranged attack.
  - `skip`: end the activation.
- Rules that need player input expose `resolve_choice` as the only legal action until the client selects one of the machine-readable `pendingChoice.options`. This covers Command follow-up activations, Stone Gaze targets, Shielding levels, Wild Charge rerolls, and Champion Die officer targeting.
- `shoot` is legal only for a successful, non-simple activation when the unit has actions remaining, has not already shot this activation, is not in combat, has a listed shooting weapon or matching special ability, and has at least one enemy target in range and line of sight. Units in active combat cannot be shooting targets.
- Shooting weapons are matched from unit equipment, special abilities, or name. Current ranges are Bow `500mm`, Elf Bow `550mm`, Sling `300mm`, Light Catapult `800mm`, Heavy Catapult `1000mm`, Ballista `750mm`, and Fire Breath `300mm`.
- Legal shooting target details are returned in `legalActionDetails` as `shoot` targets with weapon, range, range limit, line-of-sight result, and target center for browser or automation targeting.
- Shooting action results include target unit, weapon, range, line of sight, dice count, target number, modifiers, rolls, hits, casualties, morale tests, broken units, and target removal.
- Shooting line of sight is traced from the officer base through the attacker's front arc. `Indirect Fire` uses a friendly spotter's line of sight, target `Large` or `Enormous` changes which blockers matter, `Shielding (X)` lets the defender choose a reduction up to X dice with a minimum of one remaining die, and terrain cover/obscuring hooks currently return no modifier or blocker until richer terrain data exists.
- A unit with an `M` stat moves `M * 25mm`; units without stats use `100mm`.
- Rough and water terrain double movement cost only for the overlapping portion of a move; Waterwalk ignores water's penalty. Impassable terrain blocks placement, movement, pivot, about-face, combat alignment, and pushback/withdraw movement. Path terrain is currently visual only.
- Unit placement, movement, combat alignment, pushback, and withdrawal use the active battlemap bounds instead of a fixed arena size.
- The browser camera uses the SVG `viewBox`: Fit shows the entire active map regardless of size, zoom clamps at a 200mm minimum visible side, and pan controls keep the view inside map bounds.
- Units may pass through friendly units only if the move fully clears them; otherwise movement backs up to the last clear position. Enemy contact during forward or backward movement triggers combat.
- Moving into an enemy creates an engagement, snaps the attacker flush to the defender face when possible, accepts a small geometry tolerance for angled contact, and resolves a combat round.
- Activating a unit already engaged with an enemy also resolves combat before ordinary actions continue.
- Combat records dice counts, target numbers, modifiers, rolls, hits, casualties, morale tests, broken units, winners, pending pushback choices, and automatic tied-combat pushback.
- Shooting records dice counts, target numbers, modifiers, rolls, hits, casualties, morale tests caused by shooting, broken units, and removed targets.
- While a pending combat choice exists, legal actions are limited to `combat_pushback` with one of `pushback_150`, `withdraw_25`, or `decline`; `pushback_150` must include the requested `distanceMm`.
- A combat winner may push the losing unit up to 150mm in the winner's facing direction, withdraw its own unit 25mm backward, or decline; tied combat automatically pushes both units 25mm directly away from each other. The browser sends the clicked pushback distance along the 150mm control. Pushback and withdrawal stop before impassable terrain or the battlemap edge, ignore rough terrain, and push contacted units far enough to maintain 25mm clearance.
- Passable-obstacle terrain does not block movement, but it marks a defender as fortified when the attacker crosses or contacts it while moving into combat.
- Roster health is copied into each mini when a game starts. Units with zero current health start removed, are skipped during placement and activation, and can immediately determine a win or draw after setup.
- When only one player has units left on the battlefield, that player wins and the game phase becomes `complete`. If no player has active units left, the game completes as a draw.
- Store linked pre-action states so administrative rewind and branch creation preserve active, pending-choice, pending-combat, completed, staged-dice, and Command-chain states.
- Browser play URLs use `/games/{id}/steps/{actionCount}`. The browser replaces the URL as play progresses, saved-game links open the current step, and historical step URLs load read-only state without rewinding the saved game.
- A player may request a fork from any branch-local step when no other choice is pending and the source has no selected child. The opposing player accepts or declines through the normal machine-readable choice flow; acceptance atomically creates a child at that step, transfers both player sessions, preserves an immutable fork-origin view, and makes active API routes on the accepted source redirect to the selected child.

## Test Plan

- Unit tests for base-size validation, max unit size, rank layout, officer placement, mini key stability, and catalog-derived movement/health.
- Unit tests for activation success/failure, commander activation chains and aura dice, disordered activation, legal action gating, movement limits, shooting eligibility, line of sight, special actions, staged choices, shooting resolution, rewind, and failed-activation simple action limits.
- Unit tests for combat alignment, Champion and Shielding dice, Wild Charge choices, target numbers, hit allocation, officer casualties and promotion, morale, broken cascades, pushback/withdraw/decline, and win completion.
- Store tests for catalog import including race defaults, filters, template CRUD, roster CRUD, character-attachment validation and conversion, battlemap CRUD, validation, army-to-game setup conversion, linked history, rewind and fork lineage, filesystem parent directory creation, and idempotent reopen behavior that preserves user-created rows.
- Version tests for base/default-branch display, branch suffix derivation, and branch-name sanitization.
- HTTP tests for catalog endpoints, army endpoints, battlemap endpoints, valid and invalid game creation, copied game battlemaps, place units, activate, apply actions including shooting, pivot, about-face, and combat pushback, list actions, persistence, rewind including invalid rewind requests, full multi-unit round progression, saved-game summaries, read-only history and fork-origin lookup, negotiated forks, selected-branch redirects, and the landing footer version/copyright text.
- HTTP-only agent-flow tests create, place, activate, preview, reject stale actions, and complete a game using only returned decision options. SSE tests cover immediate state, `Last-Event-ID` wake-up, fork handoff, framing, and disconnect cleanup; store tests guard atomic compare-and-swap persistence.
- UI wiring tests ensure Alpine template event handlers reference methods implemented by `web/static/app.js`.
- Manual browser check: manage templates/rosters/battlemaps and character attachments, create a game from rosters, place units, zoom/pan/fit the SVG arena, activate with the unit-adjacent `+`, open the move control and click forward/backward movement bars, use shoot and special-action controls and resolve prompted choices when eligible, reload the saved game, pivot/about-face from battlemap clicks, skip with `~`, enter combat, resolve combat choices and partial/full pushback distances, browse and sort saved-game lineage, navigate history with the VCR controls, request and accept or decline a fork, follow the selected child and its fork origin, and verify SVG updates, banner text, left-bar history, URL tracking, read-only historical state, landing footer, and action feedback.

## Assumptions

- Use Go 1.26.2 already available in the environment.
- Use `modernc.org/sqlite` to avoid CGO requirements.
- Use Alpine.js for the UI, with the app still fully operable through JSON APIs.
- Wheel movement, multiplayer sockets, authentication, and special abilities not described in `RULES.md` remain deferred.

---
name: miniswar-api-player
description: Play or automate Miniswar games through the HTTP API, including remote-seat joining, bearer authentication, decision-driven moves, previews, optimistic concurrency, and SSE turn waiting. Use whenever an agent needs to join, observe, play, test, or evaluate a Miniswar game without browser controls.
user-invocable: true
---

# Miniswar API player

Play through the API's normalized `decision` contract. Do not infer legal moves from UI
state or invent request fields. Examples require Bash, `curl`, and `python3`. Establish
bounded requests first:

```sh
export MINISWAR_URL="${MINISWAR_URL:-http://127.0.0.1:8080}"
miniswar_curl() {
  curl --silent --show-error --fail-with-body \
    --connect-timeout 10 --max-time 30 "$@"
}
miniswar_auth_config() {
  printf 'header = "Authorization: Bearer %s"\n' "$MINISWAR_TOKEN"
}
miniswar_admin_auth_config() {
  printf 'header = "Authorization: Bearer %s"\n' "$MINISWAR_ADMIN_TOKEN"
}
```

The live OpenAPI document is authoritative:

```sh
miniswar_curl "$MINISWAR_URL/api/openapi.yaml"
```

## Find or create a game

List resumable games with `GET /api/games`. Create one with a `Setup` document from the
OpenAPI schema:

```sh
GAME_RESPONSE=$(
  printf '%s' "$SETUP_JSON" |
    miniswar_curl -X POST "$MINISWAR_URL/api/games" \
      -H 'Content-Type: application/json' --data-binary @-
)
if (( $? != 0 )); then
  printf '%s\n' "$GAME_RESPONSE"
  unset GAME_RESPONSE
  false
fi
```

Set a seat control to `remote` when it will be claimed separately. A protected create
response contains one-time `playerAccess`: human creator seats receive bearer tokens and
remote seats receive join keys. Save only the credential for the seat the agent is
assigned to control. If the user names an existing game, GET it instead of creating a
replacement.

## Credentials and seats

A protected player seat uses an `mws_...` bearer token. Keep it in
`MINISWAR_TOKEN`; never put a token or one-time key in a URL, file, commit, or final
response. Use HTTPS for non-local servers.

Exchange a `join_...` key with a client-generated redemption key. Preserve both until
the response is safely parsed; retrying the same pair returns the same access token:

```sh
: "${MINISWAR_REDEMPTION_KEY:=$(python3 -c 'import secrets; print("redeem_" + secrets.token_urlsafe(32))')}"
export MINISWAR_REDEMPTION_KEY
JOIN_RESPONSE=$(
  python3 -c 'import json,os; print(json.dumps({"joinKey": os.environ["MINISWAR_JOIN_KEY"], "redemptionKey": os.environ["MINISWAR_REDEMPTION_KEY"]}))' |
    miniswar_curl -X POST "$MINISWAR_URL/api/games/join" \
      -H 'Content-Type: application/json' --data-binary @-
) || {
  printf '%s\n' "$JOIN_RESPONSE"
  unset JOIN_RESPONSE
  false
}

if MINISWAR_TOKEN=$(printf '%s' "$JOIN_RESPONSE" | python3 -c '
import json, sys
try:
    payload = json.load(sys.stdin)
    token = payload.get("accessToken")
    if payload.get("ok") is not True or not isinstance(token, str) or not token.startswith("mws_"):
        values = payload.get("errors") or payload.get("messages") or ["join response has no access token"]
        raise ValueError(values[0])
except Exception as error:
    print("error: " + json.dumps(str(error)), file=sys.stderr)
    sys.exit(1)
print(token)
'); then
  export MINISWAR_TOKEN
else
  unset MINISWAR_TOKEN JOIN_RESPONSE
  false
fi
```

Read `playerId`, `game.id`, `stateVersion`, and `decision` from `JOIN_RESPONSE`.
Clear `JOIN_RESPONSE`, `MINISWAR_JOIN_KEY`, and `MINISWAR_REDEMPTION_KEY` after extracting
what is needed. Until then, retry only with the same pair. After first redemption, the
join key alone or a different redemption key cannot recover the seat; retain the bearer
token securely.

Resume from an existing bearer token:

```sh
miniswar_curl "$MINISWAR_URL/api/games/session" \
  --config <(miniswar_auth_config)
```

The response identifies the assigned `playerId` and game without echoing the token.
Unprotected legacy games do not require a token.

## Decision loop

1. Fetch authoritative current state:
   ```sh
   miniswar_curl "$MINISWAR_URL/api/games/$GAME_ID"
   ```
2. Read top-level `stateVersion` and `decision`.
3. If `decision.kind` is `complete`, report the result and stop.
4. If `decision.playerId` is another seat, wait for a newer SSE state event.
5. Otherwise choose one advertised `decision.options[]` entry.
6. Copy that option's `request`. It already contains `expectedStateVersion`,
   `playerId`, `unitId`, and `type`.
7. Fill every field declared in that option's `parameters` using its min/max/enum
   constraints. Placement commonly requires `x` and `y`; movement commonly requires
   `distanceMm`. Do not remove existing request fields.
8. Submit the completed request to `MINISWAR_URL + decision.endpoint` with
   `decision.method` and the seat bearer token:
   ```sh
   printf '%s' "$REQUEST_JSON" |
     miniswar_curl -X POST "$MINISWAR_URL$DECISION_ENDPOINT" \
       --config <(miniswar_auth_config) \
       -H 'Content-Type: application/json' --data-binary @-
   ```
9. Read `ok`, `messages`, `errors`, `action`, the new `stateVersion`, and the next
   `decision`. Human-readable feedback is part of the result, not optional logging.
10. Repeat until the game is complete or the user asks to stop.

The endpoint changes by decision:

- `place` -> `/api/games/{id}/placements`
- `activate` -> `/api/games/{id}/activate`
- normal actions and required choices -> `/api/games/{id}/actions`

Pending choices take precedence over all other commands. Choose only their advertised
options. For shooting, combat, special abilities, casualty selection, rerolls, and
pushback, preserve all option-provided target and choice fields.

## Preview before committing

Preview completed option requests only when they are deterministic, such as movement,
position, range, line of sight, and legality checks:

```sh
printf '%s' "$REQUEST_JSON" |
  miniswar_curl -X POST "$MINISWAR_URL/api/games/$GAME_ID/preview" \
    -H 'Content-Type: application/json' --data-binary @-
```

A deterministic preview returns `preview: true`, feedback, and simulated state without
persisting state, snapshots, or history. Actions that would consume randomness cannot be
previewed and return HTTP 400; choose from the advertised option and commit directly.
Preview does not reserve the version. Before committing, ensure the authoritative state
is still the version in the request.

## Optimistic concurrency

Every mutation and preview MUST contain the current `expectedStateVersion`.

- HTTP 409 means another client changed the game. Do not resend the stale request.
- GET the game again, inspect its new `decision`, and decide from scratch.
- HTTP 401 means this token does not control the request's `playerId`; do not substitute
  another player ID.
- HTTP 400 means the request is illegal or incomplete, except that randomized preview
  requests are deliberately rejected. Commit those actions directly; otherwise use
  `errors` plus the advertised option and parameter constraints to correct the request.

## Waiting with SSE

SSE is a wake-up mechanism, not an action channel. The server may coalesce unread
updates to the newest persisted state, so always fetch current state after a wake-up.
Use the bounded helper instead of leaving `curl -N` running:

```sh
./scripts/miniswar-sse \
  --url "$MINISWAR_URL" \
  --game "$GAME_ID" \
  --last-event-id "$STATE_VERSION" \
  --timeout 60
```

The helper prints a compact TOON event and exits after one newer `state` event. It
ignores heartbeat comments. On timeout it prints `event: null` and exits successfully;
run it again if continued waiting is appropriate. Pass the last processed event ID on
reconnect. The SSE endpoint currently needs no bearer token.

After an event:

1. Treat `event.stateVersion` as a change notification.
2. GET `/api/games/$GAME_ID`.
3. Confirm the new decision belongs to this seat before acting.

Run `./scripts/miniswar-sse --help` for flags and examples.

## Observation, history, and rewind

- `GET /api/games/{id}/actions` returns persisted action history.
- `GET /api/games/{id}/steps/{step}` is historical and may set `readOnly: true`; never
  submit a mutation derived from a historical response.
- `POST /api/games/{id}/rewind` is a destructive administrator operation. Use it only
  when the user explicitly requests staging, rewind, or evaluation reset. Obtain the
  startup-log `mwa_...` token through a secure channel, keep it only in
  `MINISWAR_ADMIN_TOKEN`, and authenticate the request:
  ```sh
  printf '%s' "$REWIND_JSON" |
    miniswar_curl -X POST "$MINISWAR_URL/api/games/$GAME_ID/rewind" \
      --config <(miniswar_admin_auth_config) \
      -H 'Content-Type: application/json' --data-binary @-
  ```

## Invariants

- Act only for the bearer token's assigned `playerId`.
- Use advertised options and constraints; never guess legality.
- Preserve exact millimetre coordinates and distances returned by the API.
- Re-read after every conflict and after every SSE wake-up.
- Surface rolls, hits, casualties, morale, pending choices, and server messages in the
  final game report.

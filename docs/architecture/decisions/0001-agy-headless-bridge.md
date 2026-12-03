# ADR 0001: Integrate local `agy` via headless stream-json, one conversation per Studio session

- Status: Accepted
- Date: 2026-12-03

## Context
Learners want to prompt their locally configured Antigravity (`agy`) from inside a lesson, with
separate sessions, without any cloud dependency added by Studio itself.

## Decision
The Go daemon spawns `agy -p <prompt> --output-format stream-json [--conversation <id>]
[--model] [--effort] --sandbox` per turn and parses NDJSON (`init`, `step_update`, `result`).
The first turn records the returned `conversation_id` on the Studio session (SQLite
`agy_sessions`); later turns pass `--conversation` so `agy` owns the context. Transcripts are
mirrored in `agy_messages` for display. Deltas are streamed to the browser over `/ws/agy/chat/:id`.

## Alternatives considered
- `ConversationService` HTTP API: needs the language-server address/CSRF token, which are only
  injected into agent-spawned shells, so a standalone daemon cannot rely on it.
- `agy --input-format stream-json` long-lived process: lower per-turn latency, but adds process
  lifecycle/ownership complexity; revisit if turn startup (~seconds) proves painful.

## Consequences
- Each turn pays CLI startup cost; no new network surface or credentials are stored by Studio.
- Parent `ANTIGRAVITY_*` env vars are stripped so sessions never attach to a host agent.
- Runs with `--sandbox` and without auto-approving permissions.

# ADR 0002: Add local Codex to AI Mode

- Status: Accepted
- Date: 2026-12-03

## Decision

AI Mode sessions store an `agent` value (`agy` or `codex`). Existing rows migrate to `agy`.
The daemon keeps the existing session and transcript endpoints and routes a turn to the
session's agent. The browser selects an agent before creating a session and filters the
session picker by agent.

For Codex, the daemon runs `codex exec --json --sandbox read-only` and stores the emitted
thread id. Later turns use `codex exec ... resume <thread-id>`. JSON events supply the
answer, tool activity, and token counts. Codex uses the user's local configuration and
authentication; Studio stores no credentials. `CODEX_BIN` can override executable discovery.

## Consequences

Codex can read lesson and lab context but cannot change files from AI Mode. Coding changes
remain in the existing Mini-Lab playground. Older `agy` sessions and URLs remain valid.

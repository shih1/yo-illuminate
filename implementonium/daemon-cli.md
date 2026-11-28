# Daemon & API (`backend/cmd/illuminate/main.go`, `backend/internal/daemon/server.go`, `backend/internal/tasks/store.go`)

## Most Basic CLI
- **`illuminate <pid>`:** Resolves the live `agy` PID, extracts its transcript + Clef-Flash context, runs the local Clef-Flash calculation synchronously, and prints JSON (`pPercent`, `pConfidence`, `ctaReady`, `latencyMs`, `inputTokens`, `stateChars`, `humanPhraseCount`).

## Behavior & Invariants
- **One canonical backend (Commandment 1):** A single zero-dependency Go binary (`backend/bin/illuminate`) powers the HTTP server, static `ui/` serving, and terminal CLI.
- **Parent-linked daemon (`serve --watch-stdin`):** Runs local HTTP server on `127.0.0.1:17171`; exits automatically when the parent `mac/illuminate-hud` process closes stdin.

## CLI Reference (Target Linux `--help` Style)

> **Task:** Update `backend/cmd/illuminate/main.go` so `illuminate --help` and `<cmd> --help` print clean Linux-style usage, flags, and examples like below.

```text
USAGE:
  illuminate <command> [flags]

COMMANDS:
  serve       Start local HTTP daemon + UI server (default 127.0.0.1:17171)
  state       Print live agents, Clef-Flash status, and completed tasks as JSON (alias: agents)
  procs       List detected live CLI agent PIDs and CWDs
  complete    Record a completed task for a conversation
  completed   List completed tasks (filterable by conversation/repo)
  msg         Send or read agent-to-agent swarm messages (msg send|read)

FLAGS (serve):
  --addr <host:port>   Listen address (default: 127.0.0.1:17171)
  --watch-stdin        Exit automatically when stdin closes

FLAGS (complete):
  --title <str>        Short task title (required)
  --summary <str>      What changed (required)
  --conversation <id>  Agent conversation ID (auto-detected when possible)
  --plan <path>        Path to implementation_plan.md
  --commit <sha>       Git commit SHA (auto-captured from CWD)
  --verify <check>     Verification check run (repeatable)

EXAMPLES:
  illuminate serve --addr 127.0.0.1:17171
  illuminate procs
  illuminate complete --title "Add CTA glow" --summary "Highlight ready agents" --verify "go test ./..."
```

## API Surface (Two Core Tasks)

The HTTP API (`127.0.0.1:17171`) exists to serve the UI and external integrations (e.g., Claude Code / Codex status bars) around **two core jobs**:

### 1. Monitor Agents (Live, In-Progress & Historical)
- `GET /` — serves `ui/` static HTML/CSS/JS
- `GET /api/health` — daemon liveness
- `GET /api/state` — live CLI agents, in-progress telemetry (for parallel swarms), and Clef-Flash status
- `GET /api/tasks/plan?id=<taskId>` — reads linked `implementation_plan.md` (explicit error if missing)
- *(Target)* Per-conversation history endpoints to browse old conversations and inspect what each conversation completed.

### 2. Calculate `P(godspeed | context)` (Brainstorm & Planned Inputs)
Goal: Define a clean, explicit scoring API (`kwargs`: `context`, `model_type`, `history`) that computes $P(\text{godspeed} \mid \text{context})$ and supporting telemetry:

- **Human Length (`phrase_count`):**
  - Prefer **phrase count** (distinct directives/clauses/requirements) over raw character or word count — a lightweight indicator of *"how much has the human talked to the agent?"*
  - Hypothesis: A prerequisite for Godspeed is a moderate amount of human phrase length.
- **Agent Length (High-Signal Filtered):**
  - Raw agent output is **highly noisy** (mostly slop) and varies heavily by provider.
  - Keep full output in raw context if needed, but pass it through a **drop filter** separating **high-signal text** (plans, decisions, diffs, errors, tool results) from **high-noise text** (verbose filler) before measuring.
- **Model Provider Abstraction:**
  - Providers differ dramatically: Codex already distinguishes highlighted (high-signal) vs. unhighlighted text; Claude is verbose but creative; we currently use Antigravity (`agy`).
  - Goal: Abstract provider differences behind a common signal-filter interface so we don't have to maintain totally separate scoring logic per provider.
- **Additional Useful Signals (Beyond Length):**
  - **Finishing criteria clarity:** *"How well do you understand the finishing criteria?"* (goal + context + PR/test expectations).
  - **`P(context)`:** Probability that the agent has sufficient codebase/domain context to execute without guessing.

## Why `/api/tasks/completed` Exists (and Proposed Simplification)
- **Why it exists today:** The `WKWebView` browser sandbox (`ui/`) cannot read `~/.illuminate/completed-tasks.jsonl` directly from disk, so `GET /api/tasks/completed` (and `/api/state`) bridges disk → UI. `POST /api/tasks/completed` is **not** needed for local CLI/agent writes — `illuminate complete` already writes directly to disk.
- **Proposed direction:**
  - Store completed tasks **individually per agent conversation** on disk (JSON or YAML) so you can go back in time, open any old agent conversation, and see what was completed in it.
  - Drop `POST /api/tasks/completed`; keep only read-only `GET` on the daemon so the UI and external tools can read those on-disk files.

## Knobs & Defaults
- Daemon listen address: `127.0.0.1:17171` (`--addr` override), `ReadHeaderTimeout = 5s`.

## Open Questions
1. **Remove `POST /api/tasks/completed`?** Confirm we should drop the `POST` endpoint and move to per-conversation JSON/YAML files on disk (e.g., `~/.illuminate/conversations/<conversation-id>.yaml`), read-only via the daemon.
2. **Defining "phrase count":** Should human phrase count be a simple deterministic splitter (sentences / bullet items / directives) or counted by S1/lightweight NLP?
3. **Provider-agnostic drop filter:** Should we start with one universal structural filter (keep user turns, file paths, diffs, commands, errors; drop long assistant prose) plus optional thin adapters where a harness exposes native highlights (like Codex)?
4. **External `P(godspeed | context)` endpoint:** Should we expose `POST /api/s1/godspeed` (taking `{ context, model_type, history }`) so external tools, scripts, or Claude Code skills can query Godspeed probability directly?
5. **`P(context)` vs. finishing criteria:** Should `P(context)` and finishing-criteria clarity be separate S1 questions returned alongside `P(godspeed | context)`?

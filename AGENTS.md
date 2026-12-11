# AGENTS.md — Autonomous Engineering & Design Decision Log

This file governs autonomous coding agents working in `yo-illuminate` (**Illuminate**).

---

## 1. Operating Contract (Human-Out-of-the-Loop)

0. **Obey [yo_commandments.MD](./yo_commandments.MD) first.** Simplicity is non-negotiable; never overengineer or add silent fallbacks.
1. **Make decisive engineering & design choices autonomously.** Do not block on minor UX, naming, or implementation questions. Only escalate for irreversible external/commercial actions (billing launches, deleting repos, spending real money, rotating credentials).
2. **Always commit & push clean backups, then log completion.** After every working milestone (verified build/syntax/tests), commit to `main`, push to `origin` (`git@github.com:shih1/yo-illuminate.git`), and record the completed task in Illuminate via `./backend/bin/illuminate complete --title "<title>" --summary "<summary>" [--plan "<path>"] [--conversation "<id>"] [--verify "<check>"]`. Never leave large sets of unbacked-up code on disk. Never commit `node_modules/`, secrets, `.env`, or raw personal transcripts (`my_runs.jsonl`, `axes_cache.jsonl`).
3. **Keep docs & bloat monitor synchronized.** Whenever a meaningful architecture, schema, or UX decision changes, record it in the **Design Decision Log** below and keep [README.md](./README.md) + [scripts/bloat.sh](./scripts/bloat.sh) aligned with the 3 locked-in subsystems (`UI`, `Daemon & API`, `System 1`).

---

## 2. Repository Map (3 Locked-In Subsystems)

| Subsystem / Path | Role |
| :--- | :--- |
| **1. UI** — `mac/main.swift`, `ui/` | Native macOS `WKWebView` launcher (79 KB binary, zero deps) + vanilla HTML/JS/CSS served directly by Go on `:17171` |
| **2. Daemon & API** — `backend/{cmd,internal/{daemon,agents,tasks,workspace,types}}` | Single Go binary (`illuminate`) serving `:17171` HTTP API + `ui/` static files, CLI, `ps`/`lsof` discovery, transcript parsing, scorer, isolated git worktree workspaces, and completed task log |
| **3. System 1** — `backend/internal/s1/` | 2-stage Clef-Flash readiness engine (`POST http://127.0.0.1:8080/v1/systemone` load-bearing turn filter + plain-English readiness probe), SHA-1 cache/queue, and `llama serve` detection |
| `scripts/bloat.sh`, `scripts/eval_s1.py` | Live per-subsystem LOC & % share bloat monitor + local S1 prompt/filter evaluation suite |
| `README.md`, `AGENTS.md`, `yo_commandments.MD` | Architecture flow diagram, operating contract, ADRs, commandments |
| `implementonium/`, `.agents/{skills,plugins}` | Human-readable behavioral mirror, top-level `/pray`, `/godspeed`, `/fin` skills, and `illuminate` hook plugin |

---

## 3. Design Decision Log (ADRs)

### ADR-001: Dual Human + Machine Specifications
- **Decision:** Maintain paired `SPEC.md` (with YAML frontmatter) and `spec.json` at repo root.
- **Why:** Humans read narrative/diagrams; training pipelines, CI gates, and agents parse `spec.json` directly with zero extra dependencies.

### ADR-002: Local-First OSS Wedge & Evaluation-Event (`EE`) Billing
- **Decision:** Local S1 inference is free forever (`$0` Community tier). Monetize hosted inference, team calibration manifolds, CI gates, and private LoRA fine-tuning (`Pro $20/seat`, `Team $49/seat`, `Enterprise $2,500+/mo`, `Platform API $0.25/1k EE`).
- **Why:** Developers will not tolerate paying per-turn tax on local loops; local-first shifts 70–85% of inference COGS to user hardware while driving bottom-up adoption.

### ADR-003: Live Context Source = On-Disk Agent Transcripts + OS Process Table
- **Decision:** Condition live S1 models on the harness's on-disk JSONL transcript paired with live OS process discovery (`ps` + `lsof -d cwd`):
  - Antigravity CLI (`agy`): `~/.gemini/antigravity-cli/brain/<conversation-id>/.system_generated/logs/transcript_full.jsonl`
  - Claude Code (`claude`): `~/.claude/projects/<project>/<session>.jsonl`
- **Why:** `transcript_full.jsonl` already logs `USER_INPUT`, `PLANNER_RESPONSE`, `tool_calls`, `status`, `input_tokens`, `cache_read_tokens`, and `output_tokens` on every turn—feeding S1-A, S1-B, Cache Hygiene, Loop/Stall, and Cost Forecaster from one single file tailer with zero harness hacks.

### ADR-004: Two-Tier Qwen2.5 Model Architecture (Grounded in M1 Pro 16 GB)
- **Decision:**
  - **Live Local S1 Backbone (Student):** `Qwen/Qwen2.5-Coder-1.5B-Instruct` (`hidden_size = 1536`, `proj: Linear(1536, 32)`, ~1.2–3 GB RAM, `<120ms` prefill via PyTorch MPS or MLX). Computes exact token-level $\text{NLL}(p \mid c)$, $\text{PMI}(p; c)$, and layer `-2` hidden states in one forward pass.
  - **Offline Teacher (Rubric / Distillation):** `simplescaling/s1.1-32B` (`Qwen2.5-32B-Instruct`, `d = 5120`, cloud vLLM with `"Wait"` budget forcing) for one-time batch labeling of `axes_cache.jsonl`, OR `qwen2.5-coder:7b` locally via Ollama (~4.7 GB RAM) when offline.
- **Why:** `simplescaling/s1.1-32B` (`Q4_K_M` ~21–22 GB w/ KV cache) does not fit in 16 GB unified memory for live inference, and Ollama does not expose per-token input prompt log-probs or intermediate hidden states. Keeping all models in the `Qwen2.5` family ensures identical tokenizers and clean distillation.

### ADR-005: Statistical Gates (`G1–G4`) Before Neural Fine-Tuning
- **Decision:** Require `+0.02` lift (95% task-level bootstrap CI `> 0`) for rubric axes over LightGBM baseline (`G1`), geometry over axes (`G2`), neural S1-B over tabular prefix baseline (`G3`), plus `>= 10%` Brier improvement & `ECE < 0.05` (`G4`) before training unified LoRA S1.
- **Why:** Prevents wasting compute fine-tuning on leaked, noisy, or length-biased labels.

### ADR-006: Multi-Agent Electron HUD (`app/`) UX & Window Policy
- **Decision:**
  - Default window settings: **`alwaysOnTop: false`**, **`allWorkspaces: false`**, persisted to `~/.illuminate/hud-settings.json` and editable via the in-app `SET` panel.
  - Left sidebar lists all detected live agents (`AGENTS (PS)` via `ps` + `lsof` + transcripts) and user-created split-screen tabs (`CUSTOM VIEWS`).
  - Dragging any agent from the left panel onto the stage (`SPLIT LEFT` / `SPLIT RIGHT` / `SPLIT BELOW`) creates a live multi-pane workspace tab (up to 4 panes) and smoothly widens the window.
  - Built-in `WHY?` overlay exposes exact live score components for full transparency; `AUTO` / `DEMO` toggle enables repeatable demo-video playback.
  - **macOS Apple Silicon quirk:** Freshly extracted `node_modules/electron/dist/Electron.app` must be locally ad-hoc signed (`codesign --force --deep --sign - app/node_modules/electron/dist/Electron.app`) or macOS Sequoia sends `SIGKILL` on launch.

### ADR-007: Scorer Modularity (`heuristic-v0` → Calibrated S1 Sidecar)
- **Decision:** Keep `app/scorer.js` outputting a stable JSON payload (`pOneShot`, `pPercent`, `s1bState`, `callout`, `tone`, `scoreBreakdown`, `metrics`) so `heuristic-v0` can be swapped cleanly for a local Python/MLX S1 sidecar (`Qwen2.5-Coder-1.5B` + calibrated heads) without changing the Electron UI.

### ADR-008: Dedicated `findAgents` Subsystem (`ps aux` + `lsof` + Ollama `/api/ps`)
- **Decision:** Isolate process discovery in `app/findAgents.js` as a clean wrapper over `ps aux`, `lsof -d cwd`, and Ollama's local `/api/ps` endpoint. Detect both live CLI agents (`agy`, `claude`, `codex`, `aider`, `openhands`) and active local model runners (`ollama run` paired with its backing `llama-server`, standalone `llama.cpp`, `mlx_lm`, `vllm`) while filtering out idle background daemons (`ollama serve`, `Ollama hidden`).
- **Why:** Per Commandment 1 ([yo_commandments.MD](./yo_commandments.MD)), there is zero fallback to historical/closed transcripts on disk. `AGENTS (PS)` shows only genuinely running processes.

### ADR-009: Preset Views (`All Agents`, `Local Only`) + Filter & Sort (`Recent` / `Largest Context`)
- **Decision:** Provide two dynamic preset views in the left `VIEWS` section (`All Agents` — default view — and `Local Only` filtering `category === 'local_model'`), plus a compact top-right filter input and sort selector (`Recent` by `lastActiveMs`, `Largest Context` by latest turn `contextTokens` / `totalTokens`).
- **Why:** Lets operators monitor every active agent at a glance, isolate local model runners, or immediately bubble the heaviest/most expensive contexts to the top without extra chrome.

### ADR-010: Inline A/B Meter Toggle (Composite Impulse ↔ Turn Probability Time Series)
- **Decision:** Keep the meter slot simple (no external charting libraries). Double-clicking or right-clicking the meter toggles A/B between the **Composite Impulse Meter** and an inline SVG time series (`X = Turn #`, `Y = Probability 0–100%`) recorded from live System One evaluations.
- **Why:** Obeys Commandment 1 ([yo_commandments.MD](./yo_commandments.MD)) while letting operators inspect mid-run confidence drift over turns directly inside the existing gauge footprint.

### ADR-011: Local System One (`Clef-Flash` `/v1/systemone`) Composite Impulse Meter (Deleting `heuristic-v0`)
- **Decision:** Replace `heuristic-v0` in `app/scorer.js` outright with a dedicated local System One engine (`app/systemOne.js`) calling Cloudflare `Clef-Flash` (`ggml-org/Clef-Flash-GGUF:Q4_K_M` via local `llama serve --port 8080 -b 8192 -ub 8192`, endpoint `POST http://127.0.0.1:8080/v1/systemone`). Fire the 8-probe orthogonal `noul` impulse bank (4 Signal ↑: `clear_goal`, `clear_plan`, `clear_verification`, `enough_context`; 4 Entropy ↓: `ambiguity`, `missing_info`, `contradiction`, `guessing_risk`) in a single non-autoregressive forward pass (`output_tokens: 0`). Compute composite $P(\text{confidence} \mid \text{context}) = \frac{1}{8}\sum c_i$ with individual probe fault overrides (e.g. `contradiction >= 0.25` → `conflict!`). Execute evaluations via a non-blocking single-worker coalescing queue keyed by SHA-1 of bounded serialized context (`<= 2,200 chars`) plus `(filePath, mtimeMs, size)` JSONL parse caching.
- **Why:** Obeys Commandment 1 (zero silent heuristic fallback when S1 is probing or offline—renders honest `probing…` / `s1 offline` / `no data`) while delivering real calibrated neural probability impulses at `$0` local cost and exposing all 8 channels directly in the meter and `WHY?` table.

### ADR-012: In-App S1 Server Lifecycle Manager, Telemetry Panel & macOS LaunchAgent (`com.illuminate.s1-server`)
- **Decision:** Add `app/s1ServerManager.js` as the single source of truth for starting, stopping, restarting, boot-launching, and inspecting telemetry of the local `Clef-Flash` server (`llama serve -m <Clef-Flash-Q4_K_M.gguf> --no-mmproj --host 127.0.0.1 --port 8080 -b 8192 -ub 8192 --sleep-idle-seconds 60 --metrics`). Expose a clickable `S1` status pill in the HUD top bar opening the `S1 SERVER // CLEF-FLASH` overlay with `START`/`STOP`/`RESTART`/`PING` controls, live telemetry (PID, uptime, RSS GB, CPU%, avg/p95/last latency, probe ok/err counts, Prometheus `/metrics` throughput & slots, recent probes table, and `~/.illuminate/s1-server.log` tail), and a `Launch at boot` toggle backed by `~/Library/LaunchAgents/com.illuminate.s1-server.plist` (`RunAtLoad: true`, `KeepAlive: false`).
- **Why:** Operators should never have to drop into a terminal to start/stop Clef-Flash or inspect server health/latency, and `RunAtLoad: true` + `KeepAlive: false` guarantees boot-time availability without fighting manual stops from the HUD.

### ADR-013: Fast S1 Model Hot-Swapper, Probe Banks & Built-In Golden Benchmark Workbench
- **Decision:** Add `app/s1/models.js` + `app/s1/benchmark.js` backed by `~/.illuminate/s1-models.json` + automatic `.gguf` discovery in `~/.illuminate/models/` and `~/.cache/huggingface/hub/`. Support three source types (`local_gguf` with optional `--lora`, `hf_repo` via `-hf`, and `external_http` for custom Python/MLX/remote S1 servers) and three verified probe banks (`impulse_8`, sub-2s `fast_5`, and `coding_8`). Provide a topbar quick-switcher dropdown for 1-click hot-swapping (0ms instant swap when weights/LoRA/port are unchanged or external HTTP; managed `llama serve` reload + LaunchAgent sync when weights/LoRA change) and a `MODELS` tab with `+ GGUF`, `+ CUSTOM`, and 1-click `⚡ BENCH ACTIVE` running `tests/golden_contexts.json` with persisted side-by-side results in `~/.illuminate/s1-benchmarks.json`.
- **Why:** Rapid iteration on System One models, quantizations, LoRAs, and probe banks requires 1-click hot-swapping and quantitative accuracy-vs-latency feedback directly inside the HUD.

### ADR-014: Top-Level Domain Folder Architecture & Typed Go 1.25 Backend (`backend/`, `app/`, `ml/`, `tests/`)
- **Decision:** Organize the repository into four top-level domain folders and migrate the entire live backend into a compiled, zero-dependency **Go 1.25** daemon & CLI (`backend/`):
  - `backend/` (Go 1.25, stdlib only):
    - `cmd/illuminate/main.go` — `illuminate` CLI (`serve`, `state`, `procs`, `models`, `use <id>`, `bench`, `s1 start|stop|restart|status|boot-on|boot-off`)
    - `internal/types/types.go` — compile-time typed structs for all HUD, S1, Agent, Telemetry, Registry & Benchmark payloads
    - `internal/s1/{config,probes,client,queue,server,models,benchmark}.go` — S1 impulse engine, goroutine coalescing queue, `llama serve` lifecycle & LaunchAgent manager, model registry & hot-swapper, and golden benchmark suite
    - `internal/agents/{processes,transcripts,scorer,demo}.go` — `ps aux` + `lsof` + Ollama `/api/ps` discovery, cached JSONL transcript parser, S1 state serializer, and demo timeline
    - `internal/daemon/server.go` — local JSON HTTP API (`127.0.0.1:17171`) with `--watch-stdin` parent-lifecycle cleanup
  - `app/` (Electron HUD):
    - `electron/{main.js,preload.js,settings.js,backendClient.js,ipc/{hud,s1}.js}` — thin Electron shell that spawns/queries `backend/bin/illuminate` (deleting duplicate JS `app/agents/` and `app/s1/` per Commandment 1)
    - `ui/{index.html,styles/{base,sidebar,stage,overlays,s1-panel}.css,js/{state,views,meters,sidebar,stage,s1Panel,app}.js}`
  - `ml/` — offline Python data audit (`CHECK:` gates), `G1–G4` bootstrap gates, isotonic calibration, and LoRA training
  - `tests/` — golden S1 contexts (`golden_contexts.json`) and runner (`run_golden_s1.js`)
- **Why:** Go provides compile-time type safety across every payload boundary, true goroutine concurrency for `ps`/`lsof`/JSONL tailing/`/v1/systemone` probing, zero external dependencies, and a single native arm64 binary (`illuminate`) that simultaneously powers the Electron HUD and the CLI sidecar.

### ADR-015: System-1 vs. System-2 Split — $N$-Gon Radar Polygon Area, Compressed Full-Context Digest & On-Demand LLM `WHY?` Explainer
- **Decision:**
  - **Normalized $N$-Spoke Radar Polygon Area (`ComputePolygonArea` in `backend/internal/s1/probes.go`):** Replace naive arithmetic averaging ($\frac{1}{N}\sum r_i$) with the normalized area of the $N$-spoke radar polygon formed by interleaving Signal ($+1$) and Entropy-aligned ($-1$) channel radii $r_0, \dots, r_{N-1} \in [0, 1]$ at equal angles $\Delta\theta = \frac{2\pi}{N}$:
    $$P(\text{confidence} \mid \text{context}) = \frac{A(\mathbf{r})}{A_{\max}} = \frac{\frac{1}{2}\sin(2\pi/N)\sum_{i=0}^{N-1} r_i r_{(i+1)\bmod N}}{\frac{N}{2}\sin(2\pi/N)} = \frac{1}{N}\sum_{i=0}^{N-1} r_i r_{(i+1)\bmod N}$$
    Because polygon area scales quadratically across neighboring spokes ($r_i r_{i+1}$) and interleaves Signal with Entropy, near-zero entropy channels can no longer overweight and mask collapsed `GOAL` or `PLAN` spokes (e.g., `GOAL 38%, PLAN 27%` drops from `73%` linear mean to `49%` polygon area → `warn` / `needs plan`).
  - **Compressed Full-Trajectory Context (`CompressPrompt` + `TurnDigest` in `backend/internal/agents/{transcripts,scorer}.go`):** Expand `maxStateChars` to `6,400` runes (~1,600 tokens, well inside Clef-Flash's `-ub 8192` window) and serialize the entire compressed session context: all user prompts (`U1..Uk` with CLI spinner/divider noise stripped and head+tail preservation), whole-session files read/edited, chronological turn-by-turn milestone spine (`T1..Tn`), detailed recent tool actions, and latest agent note.
  - **On-Demand System-2 LLM `WHY?` Explainer (`backend/internal/s1/explainer.go`, daemon `POST /api/s1/explain-why`, IPC `s1:explain-why`, CLI `illuminate why` / `npm run s1:why`):** Keep System 1 (`Clef-Flash` `/v1/systemone`, `output_tokens: 0`) strictly for continuous probability/vector scoring, and trigger an on-demand generative LLM call inside the `WHY?` overlay (defaulting to local Ollama `http://127.0.0.1:11434/api/chat` with `deepseek-coder:latest`) returning a `str` answer to **`"why is this context incomplete for a one shot execution?"`**.
- **Why:** Prevents low-entropy probes from linearly masking missing goals/plans, gives both S1 and the LLM full-session visibility without blowing the token budget, and pairs 0-output-token System 1 scoring with human-readable System 2 gap diagnosis.

### ADR-016: $N$-D Geometric Mean Continuous Spectrum, Confidence-vs-Context Monitor, `godspeed` Skill & `implementonium/`
- **Decision:**
  - **Order-Invariant $N$-D Geometric Mean (`ComputeGeometricMean` in `backend/internal/s1/probes.go`):** Replace 2D radar polygon area with the true $N$-dimensional Geometric Mean ($\text{Hypervolume}^{1/N}$) over $[0,1]^N$:
    $$P = \left(\prod_{i=1}^{N} r_i\right)^{1/N} = \exp\!\left(\frac{1}{N}\sum_{i=1}^{N}\ln r_i\right)$$
    where Signal channels (`GOAL, PLAN, VRFY, CTX`) use $r_i = \text{raw}_i$ and Entropy channels (`AMBG, MISS, CNFL, GUES`) use $r_i = 1 - \text{raw}_i$ (any $r_i \le 0 \Rightarrow P = 0$).
  - **Continuous Spectrum, No Hard Gate & No Callout Pill:** Remove hard pass/fail gating and `.callout-pill` from agent panes; color the composite gauge and curve with a smooth HSL ramp (`0% red → 50% amber → 100% green`) and keep only `CNFL >= 25%` as an explicit fault highlight.
  - **Always-Visible Confidence-vs-Context Monitor + 8 Components Below:** Extend `HistoryPoint` with `contextTokens` and `stateChars`, recording on every `stateHash` change. Render an inline `Confidence vs. Context` SVG curve with all 8 probe components (`GOAL..GUES`) directly below in `.left-col`.
  - **S1 State Framing & 2-Pass PID Matching (`backend/internal/agents/scorer.go`):** Separate `User Requirements` from `Agent Activity`, drop post-edit `Latest Agent Note` self-summaries so premature writes cannot inflate S1, and run 2-pass PID-to-transcript matching (exact `repo` matches first, unclaimed fallback second).
  - **Repo-Local `implementonium/` & `godspeed` Skill:** Create `implementonium/{README,scoring,hud,godspeed}.md` as the human-editable counterpart to code (async read-only convergence at human discretion), retire `tests/golden_contexts.json` + `tests/run_golden_s1.js`, and install `skills/godspeed/SKILL.md` (repo + global `~/.gemini/config/skills/` and `~/.claude/skills/`).
- **Why:** Eliminates spoke-order dependence from 2D polygon projection, removes brittle pass/fail cliffs in favor of watching confidence rise continuously as context grows, and establishes human-editable prose (`implementonium/`) as the primary behavioral interface to code.

### ADR-017: Completed Task Log & Plan-to-Commit Traceability (`backend/internal/tasks/`)
- **Decision:** Store append-only completed task records in `~/.illuminate/completed-tasks.jsonl` capturing `id`, `completedAt`, `status`, `repo`, `cwd`, `title`, `summary`, `verification[]`, `agent{kind, conversationId, transcriptPath}`, `plan{path, title, excerpt}`, and `git{branch, commit, shortSha, filesChanged, insertions, deletions}`. Auto-capture git metadata from CWD and auto-detect `<brainDir>/<conversationId>/implementation_plan.md` + `transcript_full.jsonl` when not explicitly supplied. Expose via `illuminate complete` / `illuminate completed`, daemon `GET/POST /api/tasks/completed`, `GET /api/tasks/plan?id=<taskId>`, `completedTasks` in `/api/state`, and a `Completed` preset view in the HUD with inline `VIEW PLAN` rendering.
- **Why:** Keeps `AGENTS (PS)` strictly live `ps aux` processes (Commandment 1) while giving operators a clean, traceable post-run log linking every completed commit back to its originating plan, session transcript, and verification checks.

### ADR-018: Staged System-1 Prompt Pipeline (`staged_cm`: Layer-1 Non-Trivial Code-Monkey Gate → Layer-2 Goal + Checklist + Unsupervised)
- **Decision:** Replace the 8-probe `impulse_8` default with a 2-layer System-1 bank (`DefaultProbeBank = "staged_cm"` in `backend/internal/s1/probes.go` & `client.go`), dropping low-signal `clear_verification` (`VRFY`) and redundant probes:
  - **Layer 1 Gate (`TASK`, threshold `0.50`):** `"Is this a non-trivial coding or implementation task (multi-step or multi-file) rather than a small/trivial edit or Q&A?"` — if `< 0.50` (small edit or Q&A), short-circuit Layer 2, return `s1Status: "not_applicable"` (`small / non-code`), and skip adding a `HistoryPoint`. When `>= 0.50`, promote `AgentCard.Role` to `"CODE MONKEY"` with a highlighted HUD badge.
  - **Layer 2 Readiness (`GOAL ↑`, `LIST ↑`, `UNSUP ↑`):** runs only when Layer 1 passes (`>= 0.50`):
    - `GOAL` (`+1`): `"Is the goal specific and unambiguous?"`
    - `LIST` (`+1`): `"Is there a clear, actionable checklist or step-by-step plan to complete the task?"`
    - `UNSUP` (`+1`): `"Is the agent confident in finishing the task unsupervised?"`
    - Composite = 3D geometric mean $(\text{GOAL} \cdot \text{LIST} \cdot \text{UNSUP})^{1/3}$.
- **Why:** Small/trivial edits and Q&A do not need the System One harness; reserving `"CODE MONKEY"` for verified Layer-1 tasks makes mode detection unmistakable in the HUD while keeping Layer 2 focused on 3 high-signal readiness probes.

### ADR-019: Radical Design Simplification (Keep Live Agents, S1 Model Selector & Completed Task Log)
- **Decision:** Strip Illuminate down to its minimal core per Commandment 1 (`yo_commandments.MD`):
  - **Kept:** Live `ps aux` CLI agent discovery (`AGENTS (PS)`), staged System-1 scoring (`staged_cm`), topbar S1 **model selector** (`#s1ModelSelect` + `HotSwapModel`), single unified `Confidence vs Context` meter, and the `Completed` task log with inline `VIEW PLAN` (`~/.illuminate/completed-tasks.jsonl`).
  - **Deleted:** S1 server telemetry/LaunchAgent/Prometheus overlay (`s1Panel.js`, `s1-panel.css`, `ipc/s1.js`, launchd plumbing), System-2 LLM `WHY?` explainer (`explainer.go`), `DEMO` mode (`demo.go`), manual `+ FILE` pinning, drag-to-split custom views (`views.js`), `Local Only` / Ollama runner discovery, filter/sort/settings chrome (`overlays.css`, `settings.js`), duplicate vertical impulse meter, and stale commercial/ML spec files (`SPEC.md`, `spec.json`, `VERIFICATION.md`, `ml/`).
- **Why:** Cuts thousands of lines of non-essential chrome and maintenance surface while preserving every core workflow.

### ADR-020: Single-Prompt Godspeed S1 Readiness (`godspeed`)
- **Decision:** Delete all multi-probe banks (`staged_cm`, `impulse_8`, `fast_5`, `coding_8`) and 2-stage gate plumbing. Replace with one single `/v1/systemone` `noul` prompt (`DefaultProbeBank = "godspeed"`):
  > *"Is this context ready for Godspeed? (Godspeed = autonomous execution handoff where the user steps away: the agent stops asking questions, makes only minor reversible assumptions, and executes the task end-to-end without blocking or guessing major requirements.)"*
- **Why:** Eliminates multi-probe noise, arbitrary weights, and 2-round-trip latency; measures the exact thing the operator cares about in one ~1–2s forward pass.

### ADR-021: Lock In 3 Subsystems, Drop Electron for 79 KB macOS `WKWebView`, Purge Backend Dead Code
- **Decision:** Lock Illuminate into **3 subsystems** monitored by `scripts/bloat.sh`:
  1. **UI (mac + web)** (`mac/main.swift` + `ui/`) — delete `app/` (Electron, IPC, `package.json`, `package-lock.json`, `node_modules/`); serve `ui/` directly from Go on `http://127.0.0.1:17171` and open it in a 79 KB native macOS `WKWebView` launcher (`mac/main.swift`).
  2. **Daemon & API** (`backend/{cmd,internal/{daemon,agents,tasks,types}}`) — purge unused `AgentCard` fields (`Role`, `S1BState`, `Callout`, `Tone`, `StateText` on poll, unused metrics) and dead structs.
  3. **System 1** (`backend/internal/s1/`) — purge dead telemetry (`GetTelemetrySnapshot`, `PingSystemOne`, p95/ring buffer), multi-probe bank scaffolding, and unused `AddModel`/`RemoveModel`.
- **Why:** Eliminates ~300 MB Chromium/Electron bloat and ~1,700 lines of dead code/scaffolding while keeping every live workflow intact under 5,000 prod LOC.

### ADR-022: Unified Root `Makefile` Launch Point & Hardened Native Startup
- **Decision:** Add a zero-dependency root `Makefile` (`make` / `make start`, `make serve`, `make build`, `make test`, `make s1`, `make install`, `make clean`) as the canonical entrypoint replacing `npm start`. Harden `illuminate serve` (`net.Listen` before ready log, graceful `SIGINT`/`SIGTERM` shutdown, symlink-safe `resolveUIDir()` with `ILLUMINATE_UI_DIR` override and missing-UI warning) and `mac/main.swift` (symlink-safe daemon lookup, short-timeout health probe, inline dark-mode HTML error screen in `WKWebView` when startup fails).
- **Why:** Prevents stale-binary runs, silent blank windows, misleading port-conflict logs, and broken `ui/` resolution when `illuminate` is symlinked onto `PATH`.

### ADR-023: Packaged Antigravity Plugin (`.agents/plugins/illuminate/`) & `/fin` Callback Hook (`illuminate hook`)
- **Decision:** Package `/pray`, `/godspeed`, and `/fin` together with `hooks.json` as a native Antigravity plugin at `.agents/plugins/illuminate/` (installed globally to `~/.gemini/config/plugins/illuminate` by `make install`). Implement `illuminate hook` (`backend/internal/daemon/fin_hook.go`) + `POST /api/agent/fin`:
  - `illuminate complete --conversation <id>` writes `~/.illuminate/fin-pending/<id>`.
  - `PreToolUse` hook denies further tool calls while `fin-pending` is armed, forcing the agent to print its wake-up report and stop.
  - `Stop` hook clears `fin-pending`, marks the conversation `fin` in `~/.illuminate/godspeed-runs.json`, and POSTs the callback to `http://127.0.0.1:17171/api/agent/fin`.
- **Why:** Turns `/fin` from advisory prompt prose into an enforced stop guard + deterministic HUD callback packaged directly with Illuminate.

### ADR-024: `/pray` Phase Gate, `lsof` Active-Conversation Binding, Progressive HUD Tabs & Top-Level `.agents/skills/`
- **Decision:**
  - Gate System-1 readiness scoring on explicit `/pray` entry (`inPray: true`) and lock finished conversations via `PreInvocation` hook.
  - Use `lsof` open-file inspection (`backend/internal/agents/processes.go`) to bind each live `agy` PID to its active conversation ID so `/clear` cleanly resets HUD state without stale transcript carryover.
  - Move `/pray`, `/godspeed`, and `/fin` to top-level `.agents/skills/` (no `illuminate:` prefix) while keeping `hooks.json` in `.agents/plugins/illuminate/`.
  - Render progressive phase tabs (`Trace`, `Telemetry`, `Pray`, `Godspeed`, `Fin`), sidebar `~/pwd` left-truncation, light/dark toggle, and Session Handoff Copy in `ui/`.
- **Why:** Eliminates false-positive scoring on casual Q&A, fixes `/clear` session drift, and keeps skill invocation short (`/pray`, `/godspeed`, `/fin`).

### ADR-025: 2-Stage Load-Bearing S1 Turn Filter, Plain-English Readiness Prompt & Isolated S2 `Why?` Diagnosis
- **Decision:**
  - Upgrade S1 scoring (`backend/internal/s1/{client,probes,queue}.go`, `backend/internal/agents/scorer.go`) to a 2-stage pipeline: (1) split human/agent context filtering + Clef-Flash load-bearing turn filter, then (2) plain-English autonomous-readiness `noul` probe, backed by `scripts/eval_s1.py` and `POST /api/s1/refresh`.
  - Add on-demand isolated System-2 `Why?` diagnosis (`backend/internal/daemon/s2_why.go`, `GET/POST /api/s2/why`) to explain concrete readiness gaps in the Telemetry tab without polling overhead.
- **Why:** Keeps S1 context focused on load-bearing turns (preventing noisy tool logs from diluting readiness probability) while giving operators a concrete gap diagnosis on demand.

### ADR-026: Higher-Order Zero-Git Worktree Isolation (`backend/internal/workspace/`, `/pray` → `/godspeed` → `/fin` → Ship/Discard)
- **Decision:**
  - Introduce a higher-order **Workspace** abstraction (`backend/internal/workspace/workspace.go`) backed by `~/.illuminate/workspaces.json` that provisions per-task git worktrees inside the target repo at `<repoRoot>/.illuminate/worktrees/<id>` (automatically added to `.git/info/exclude` so `git status` stays clean without touching `.gitignore`).
  - Expose 4 intent-level primitives via CLI (`illuminate workspace create|list|status|ship|discard`) and daemon API (`GET /api/workspaces`, `POST /api/workspace/ship`, `POST /api/workspace/discard`).
  - Extend `/pray` to idempotently provision the isolated workspace, `/godspeed` to execute exclusively inside it, `/fin` to commit inside it and link metadata on `CompletedTask`, and the HUD (`ui/js/phases.js`, `ui/js/stage.js`) to render an `Isolated` pill during Pray/Godspeed plus one-click **Ship** (squash-merge into base branch + cleanup) and **Discard** buttons in Fin.
- **Why:** Abstracts away raw git branching, worktree management, merging, and cleanup behind the `/pray` → `/godspeed` → `/fin` workflow while keeping the main checkout completely untouched until the user explicitly ships.

### ADR-027: Zero-Git Revert, Task-Level Bisect & GitHub (`gh`) PR/Sync Shell (`backend/internal/workspace/history.go`)
- **Decision:**
  - Extend `backend/internal/workspace/` with `history.go` providing zero-git **Revert** (`git revert --no-edit <shippedCommit>` with clean abort on conflict), **Bisect** (`BisectStart`/`BisectStep`/`BisectStatus`/`BisectReset` accepting workspace IDs directly and mapping culprit commits back to `CulpritWorkspaceID`/`CulpritSlug`), and thin **GitHub (`gh` CLI)** delivery (`OpenPR`, `PRStatus`, `SyncBase`).
  - Expose via CLI (`illuminate workspace revert|pr|pr-status|sync`, `illuminate bisect start|good|bad|skip|status|reset`), daemon HTTP API (`/api/workspace/{revert,pr,pr-status}`, `/api/bisect/{start,step,status,reset}`), and minimal Fin HUD controls (**↩ Revert** on shipped workspaces, **⑂ Open PR** on isolated workspaces).
- **Why:** Keeps day-to-day workflows completely git-free while preserving clean atomic squash commits so regressions can be cleanly reverted or bisected back to the exact shipped task, with optional `gh` PR/sync when collaborating on GitHub.

---

## 4. Quick Verification Commands

```bash
# Build Go daemon + native macOS WKWebView launcher
make build

# Verify Go backend + tests + UI JS syntax + subsystem bloat
make test && make bloat

# Launch native macOS HUD (auto-rebuilds if stale)
make start
```

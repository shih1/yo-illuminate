---
spec_version: "0.1.0"
project: "yo-illuminate"
product_name: "Illuminate"
tagline: "Illuminate your prompt. Illuminate your agent."
status: "draft"
canonical_machine_spec: "./spec.json"
models:
  mvp:
    - id: "s1-a"
      family: "s1-confidence"
      question: "Is this prompt good for one-shot?"
      output_type: "calibrated_probability"
    - id: "s1-b"
      family: "s1-confidence"
      question: "Is the agent done?"
      output_type: "multiclass_calibrated"
      classes: ["not_done", "done_wrong", "done_correct"]
  roadmap:
    - id: "s1-cache-hygiene"
      question: "Keep warm, trim, or let go?"
      label_cost: "free"
    - id: "s1-loop-stall"
      question: "Is the run mechanically stuck?"
      label_cost: "free"
    - id: "s1-cost-forecaster"
      question: "What will it cost to finish?"
      label_cost: "free"
    - id: "s1-verification-triage"
      question: "Which stage should be checked next?"
      label_cost: "verifier_disagreements"
dataset:
  mvp_source: "nebius/swe-agent-trajectories"
  seed: 0
  n_rows_initial: 5000
  prefix_cuts: [5, 10, 20, 40]
  split_unit: "task_id"
  test_frac: 0.2
gate:
  metric_primary_s1a: "roc_auc_score"
  product_claim_metric: "brier_score_loss"
  metric_primary_s1b: "macro_f1"
  min_auroc_margin: 0.02
  bootstrap_unit: "task_id"
  bootstrap_samples: 1000
pricing_tiers:
  - id: "community"
    price_usd_monthly: 0
  - id: "pro"
    price_usd_monthly: 20
  - id: "team"
    price_usd_monthly: 49
  - id: "enterprise"
    price_usd_monthly: 2500
---

# Illuminate (`yo-illuminate`) — Project Specification

> **Illuminate your prompt. Illuminate your agent.**
> Real-time prompt and trajectory evaluation powered by the **S1** family of calibrated, geometry-aware small models.

**Machine-readable twin:** [spec.json](file:///Users/yoshih/yo-illuminate/spec.json) — every model ID, schema contract, training constant, verification `CHECK`, statistical gate, billing tier, and distribution target in this document is mirrored in `spec.json` for automated consumption by training scripts, CI pipelines, billing engines, and coding agents.

---

## 1. Marketing Pitch & Positioning

### 1.1 The Narrative
We live in remarkable times. Humans and machines are becoming increasingly intertwined.

There has been a great deal of yapping about **agent evaluation**—endless static leaderboards and post-hoc LLM-as-a-judge scorecards run *after* the tokens are burned and the pull request is broken. There has been almost none about **prompt evaluation**, and almost no tooling that watches a run *while it is happening*.

Most agent failures do not appear in the opening message. They appear later: when the goal drifts, when unstated constraints are assumed, when context bloats past prompt-cache efficiency, or when the agent loops on a failing test and declares victory on a plausible-looking wrong diff.

**Illuminate** turns prompt engineering and agent supervision from superstition into calibrated probability:

$$P(\text{confidence} \mid \text{context})$$

Prompt and trajectory evaluation is a measure of **confidence in vector extrapolation given the current context**. Instead of firing another slow, expensive frontier model to grade your run after it fails, Illuminate runs the **S1 model family**—tiny, calibrated, geometry-aware local/edge models—right beside your agent in real time.

### 1.2 Value Propositions

| Pillar | Problem Today | Illuminate Solution | Outcome |
| :--- | :--- | :--- | :--- |
| **Pre-Flight Prompt Radar (S1-A)** | Developers fire vague prompts into expensive coding agents and pray for a one-shot fix. | Scores the prompt *before* turn 1 with calibrated $P(\text{one-shot success})$, `goal`/`delivery` gap diagnosis, and an out-of-distribution (OOD) warning. | Catch underspecified tasks in `<150ms`; stop burning $5–$20 runs on doomed prompts. |
| **In-Flight Trajectory Radar (S1-B + S1 Family)** | Agents drift, loop mechanically, bust prompt caches, and submit broken patches while claiming success. | Live per-turn status: `not_done` / `done_wrong` / `done_correct`, loop/stall alerts, cache hygiene signals, and live cost-to-finish forecasts. | Intervene at turn 8 instead of turn 48; catch false completions before human review. |
| **Zero-Friction Personal Flywheel** | Generic evals don't know your codebase, conventions, or failure patterns. | Every scored local run appends to your private `my_runs.jsonl` (opt-in team sync), continually calibrating the geometric manifold to *your* repos. | Accuracy compounds automatically from work you are already doing. |

### 1.3 Target Personas (ICPs)

1. **Power Agent Operators (Individual / Staff Engineers)**: Running Claude Code, Codex, Cursor, Windsurf, Aider, Antigravity, or OpenHands daily; want an instant HUD showing prompt readiness, completion confidence, cache health, and burn rate.
2. **AI Engineering & DevEx Teams**: Spending $5k–$100k+/month on coding agents across 10–500 developers; need predictable token budgets, automated PR/issue readiness gates, and visibility into stalled runs.
3. **Agent Harness & Platform Builders**: Building internal or commercial autonomous coding/ops agents; need a sub-100ms sidecar/SDK for stop-conditions, verification triage, and cost circuit-breakers.

### 1.4 Differentiation
- **Real-time & In-flight** vs. post-hoc offline evals (Braintrust, LangSmith, Arize).
- **Calibrated Probabilities (Brier / Reliability)** vs. uncalibrated 1–10 LLM-as-a-judge vibes.
- **Sub-100ms Small Geometric Models (Local-first)** vs. slow, costly frontier judge loops.
- **Free-Supervision Coverage**: Three of the five S1 models learn from free runtime telemetry (usage logs, `ps`/git diffs, final token totals), delivering immediate ROI while supervised confidence models accumulate verified labels.

---

## 2. Product Surface & The S1 Model Family

### 2.1 The Family of S1 Models

| Model ID | Name | Core Question | Label Source | Rollout Phase |
| :--- | :--- | :--- | :--- | :--- |
| `s1-a` | **Confidence (Pre-flight)** | Is this prompt good for one-shot? | Verifier outcomes & human labels | **MVP (Phase 1)** |
| `s1-b` | **Confidence (In-flight)** | Is the agent done (`not_done` / `done_wrong` / `done_correct`)? | Trajectory prefixes + verifier outcomes | **MVP (Phase 1)** |
| `s1-cache-hygiene` | **Cache Hygiene** | Keep warm, trim, or let go? | Cache hit/miss & TTL stats in usage logs (**free**) | **Phase 3** |
| `s1-loop-stall` | **Loop / Stall Detector** | Is the run mechanically stuck? | `ps`, file diff velocity, log growth (**free**) | **Phase 3** |
| `s1-cost-forecaster` | **Cost Forecaster** | What will it cost to finish? | Past runs' final token & USD totals (**free**) | **Phase 3** |
| `s1-verification-triage` | **Verification Triage** | Which stage/check should be checked next? | Verifier disagreements & test cost | **Phase 4** |

### 2.2 User Experience Surfaces
1. **CLI & Terminal Sidecar (`illuminate`)**:
   - `illuminate check "<prompt>"` -> Calibrated $P(\text{success})$, OOD badge, `goal`/`delivery` scores, concrete missing-constraint callout.
   - `illuminate watch` -> Attaches to an active agent transcript, rendering a live terminal HUD of `S1-A`, `S1-B` state probabilities, cost forecast, cache TTL countdown, and stall risk.
2. **MCP Server (`illuminate-mcp`)**: Exposes `score_prompt`, `check_trajectory`, and `suggest_triage` tools directly inside agent harnesses.
3. **IDE Inline Meter**: Lightweight prompt-box meter (VS Code / Cursor / JetBrains) showing confidence pill + 1-click gap-fill.
4. **CI / GitHub Action**: Comments on issues (`ready-for-agent` vs `under-specified`) and PRs (trajectory `done_correct` confidence + post-mortem timeline card).

---

## 3. Billing, Packaging & Unit Economics

### 3.1 Monetization Principles
1. **Never tax the local loop**: Running open S1 weights locally on Apple Silicon / CPU / local GPU is free forever. Local utility drives developer adoption and builds the transcript adapter ecosystem.
2. **Monetize hosted speed, team manifolds, and org governance**: Teams pay for zero-setup hosted inference, shared private repo calibration, spend/stall dashboards, CI gates, and custom private LoRA fine-tuning.
3. **No surprise bills**: Because Illuminate guards agent spend, its own billing enforces configurable soft alerts, hard usage caps, and graceful fallback to local heuristics if quota is hit.

### 3.2 Packaging & Pricing Tiers

| Tier | Price | Target | Included Capabilities | Hosted Quota & Overage |
| :--- | :--- | :--- | :--- | :--- |
| **Community (OSS / Local)** | **$0** | Solo devs, OSS | Local CLI/daemon, MCP server, open S1-A/S1-B weights, local `my_runs.jsonl`, local loop/cache heuristics. | Local compute only (unlimited). |
| **Pro** | **$20 / seat / mo** | Power operators | Hosted low-latency S1 API, personal cloud calibration sync across devices, hosted rubric gap-rewrites, 30-day run history, IDE sync. | 10,000 hosted EEs/mo included; `$0.50 / 1,000 EEs` overage. |
| **Team** | **$49 / seat / mo** *(5-seat min)* | Engineering orgs | Shared org geometric manifold calibrated on private repos, GitHub/GitLab CI gates, Spend/Cache/Stall ROI dashboard, Slack/webhook alerts, SSO (OIDC), 1-year retention. | 50,000 hosted EEs/seat/mo included; `$0.35 / 1,000 EEs` overage. |
| **Enterprise** | **Custom** *(from `$2,500 / mo`)* | Regulated / high-scale orgs | Self-hosted VPC/air-gapped Helm/Docker, automated private S1 LoRA fine-tuning, custom verification triage policies, SAML/SCIM, audit logs, 99.9% SLA. | Custom / committed volume. |
| **Platform / Harness API** | **Usage-based** | Agent builders | Direct API access to all S1 heads + batch calibration endpoints. | `$0.25 / 1,000 EEs` (S1 core); `$2.00 / 1,000` deep rubric rewrites; volume discounts to `$0.10 / 1,000 EEs` at 1M+/mo. |

### 3.3 Metering Definition & Billing Architecture
- **Billable Unit — Evaluation Event (`EE`)**:
  - `1 EE` = one S1-A prompt score, OR one S1-B turn-prefix evaluation, OR one S1-Cache / S1-Stall / S1-Cost inference call.
  - Bundled turn evaluation (`S1-B + Cache + Stall + Cost` in a single shared-encoder forward pass) counts as **`1 EE`** (encourages multi-head adoption without penalizing users).
  - Deep rubric rewrite (`goal`/`delivery` JSON critique via generative LLM) is metered separately as a **Critique Event (`CE`)**.
- **Idempotency & Ledger**:
  - Every metered event carries a deterministic idempotency key: `sha256(org_id + run_id + turn_index + model_bundle_id)`.
  - Usage events stream asynchronously to an append-only metering ledger -> aggregated hourly -> synced to **Stripe Billing Meters** (or Lago -> Stripe) for invoice generation.
  - Entitlement checks happen via signed short-lived JWT capability tokens cached in the local daemon/edge gateway (zero billing DB round-trip on the inference hot path).

### 3.4 Unit Economics & Buyer ROI
- **Inference COGS**:
  - Shared `Qwen-0.5B`–`1.5B` encoder (INT8/FP16 on L4/A10G via vLLM/ONNX Runtime) + lightweight linear projection & heads achieves `<15ms` batched compute per EE -> estimated cloud COGS of **`$0.01–$0.03 per 1,000 EEs`**.
  - Local-first adoption offloads ~70–85% of total ecosystem inference to user hardware.
  - Target gross margins: **>85%** on Platform API, **>80%** blended across Pro/Team SaaS.
- **Buyer ROI Case**:
  - An active coding-agent developer consumes `$200–$800/mo` in frontier LLM API spend.
  - Preventing 10–15% wasted tokens (doomed one-shots, undetected retry loops, expired prompt caches) saves `$30–$120/seat/mo` plus engineering review hours—delivering a **2–5× payback** on Pro/Team pricing.

---

## 4. System Design & ML Architecture

### 4.1 End-to-End Architecture

```mermaid
flowchart LR
    subgraph Harnesses["Agent Harnesses & Surfaces"]
        H1["Claude Code / Codex / Cursor"]
        H2["SWE-agent / OpenHands"]
        H3["IDE / CLI / GitHub Action"]
    end

    subgraph Ingestion["Adapter & Canonical Bus"]
        AD["Transcript Adapters"]
        BUS["Canonical Schema\n(NormalizedRun / TurnEvent)"]
        RED["Secrets & PII Redactor"]
    end

    subgraph Runtime["S1 Evaluation Runtime (Local Sidecar or Hosted API)"]
        ENC["Shared Encoder\n(Qwen_small + proj 32d)"]
        HA["head_A: S1-A\nP(one-shot)"]
        HB["head_B: S1-B\nnot_done / wrong / correct"]
        HF["Future S1 Heads\nCache / Stall / Cost / Triage"]
        GEO["Geometry Index\n(PCA-16 / k-NN-20 + OOD)"]
        CAL["Isotonic Calibrator\n(Val-task fitted)"]
    end

    subgraph Outputs["Outputs & Data Flywheel"]
        HUD["Live HUD / MCP / Webhooks"]
        LOG["my_runs.jsonl\n(Local Flywheel)"]
        ORG["Opt-in Team Manifold\n& Billing Meter"]
    end

    H1 & H2 & H3 --> AD --> BUS --> RED
    RED --> ENC
    ENC --> HA & HB & HF & GEO
    HA & HB & GEO --> CAL --> HUD
    BUS --> LOG
    CAL --> LOG
    LOG -. "opt-in sync" .-> ORG
```

### 4.2 Canonical Data Schema & Leakage Rules

All offline training data and live agent transcripts normalize into one schema (`NormalizedRun`):

```json
{
  "run_id": "AnalogJ__lexicon-336::claude-3-5-sonnet",
  "task_id": "AnalogJ__lexicon-336",
  "repo": "AnalogJ__lexicon",
  "prompt": "Stripped issue/task text (first user message only)",
  "turns": [
    {"role": "user", "content": "...", "tool_calls": [], "timestamp_ms": 0},
    {"role": "assistant", "content": "...", "tool_calls": ["bash"], "timestamp_ms": 1200}
  ],
  "exit": "submitted",
  "failed": false
}
```

#### Mandatory Data Audit (`CHECK:` Gate — Phase 0)
Before trusting any model output on `nebius/swe-agent-trajectories` (`N_ROWS = 5000`, `SEED = 0`), the ingestion script **must** programmatically verify and log:
1. **`CHECK_TARGET_FIELD`**: Inspect `rows[0].keys()` and confirm pass/fail boolean is `"target"` (`is_failed(row) = not row["target"]`).
2. **`CHECK_TRAJECTORY_SCHEMA`**: Inspect `row["trajectory"]` element structure (`role` + `text` vs `content` vs `thought`/`action`).
3. **`CHECK_PROMPT_EXTRACTION`**: Confirm `first_user_message(turns)` skips any leading `system` prompt and strips harness wrapper templates so only the real issue/prompt text remains.
4. **`CHECK_EXIT_TAXONOMY`**: Enumerate all unique values of `row["exit_status"]`, map their frequencies and fail rates, and verify the exact token meaning "agent declared done" (assumed `"submitted"`).
5. **`CHECK_LEAKAGE_BOUNDARY`**: Enforce strict task-level splits (`split_by_task(runs, test_frac=0.2)` with fixed `SEED = 0`, plus a 3-way `train / val / test` task split for calibration). Never split by row—the same `task_id` repeats across multiple runs/models. Add a secondary **held-out repo split** (`split_by_repo`) to measure cross-repo transfer.

---

### 4.3 S1-A Pipeline: "Is this prompt good for one-shot?"

Strict causality rule: **S1-A may only consume information known before turn 1.** Zero access to patches, tool outputs, exit status, or agent tokens.

| Stage | Component | Specification | Purpose |
| :--- | :--- | :--- | :--- |
| **4a. Tabular Baseline** | `prompt_features` + LightGBM | `[len(p), len(p.split()), p.count("\`\`\`"), int("Traceback" in p), int("test" in p.lower()), repo_id_cat, length_bucket]` | Establish the zero-LLM floor to beat. |
| **4b. Embedding Baseline** | `embed(prompt)` + Logistic Regression | Start with small sentence embedder; transition to mean-pooled local Qwen hidden states (shared with S1). | Measure pure semantic signal without rubric prompting. |
| **4c. Rubric Axes** | Zero-shot Qwen + `rubric.md` | 1–5 anchored rubric on `goal` and `delivery`; `temperature=0`; strict JSON parser (`goal`, `delivery`, `evidence`, `gap`) with `retries=2`. Deduplicated & resumable cache (`axes_cache.jsonl`) keyed by unique prompt hash. | Human-interpretable actionable feedback + structured features. |
| **4d. Sanity Checks** | Diagnostic Suite | 1) `corr(goal, prompt_length)` (length bias check)<br>2) `corr(goal, delivery)` (orthogonality check; `~1.0` = collapse)<br>3) Within-repo AUROC (difficulty confounder control)<br>4) Per-task pass-rate distribution (identify deterministic always-pass/always-fail tasks) | Prevent fooling ourselves with spurious AUROC. |
| **4e. Geometry Feature** | PCA + k-NN Manifold | Fit `PCA(n_components=16)` on train embeddings only. Split train manifold into `good` (`~failed`) and `bad` (`failed`). For query $z_q$, compute mean distance to `k=20` nearest neighbors: `signal = d_bad - d_good` and `ood_flag = min(d_good, d_bad)`. | Captures local density, extrapolation confidence, and out-of-range detection. |
| **4f. Calibration** | Isotonic Regression | Fit `IsotonicRegression(out_of_bounds="clip")` on **val tasks** only. Evaluate **Brier score**, **ECE**, and **Reliability Diagram** on **test tasks**. | **Calibration is the product claim**, not raw AUROC. |

---

### 4.4 S1-B Pipeline: "Is the agent done?"

#### Label Construction (`make_prefixes`)
- Class labels: `NOT_DONE = 0`, `DONE_WRONG = 1`, `DONE_CORRECT = 2` (optional `ABORTED_LIMIT = 3` for timeout/budget/crash runs; skipped in MVP unless 4-class beats 3-class).
- For every run with length $T = \text{len}(\text{turns})$:
  - Emit a `NOT_DONE` sample for each `cut` in `PREFIX_CUTS = [5, 10, 20, 40]` where `cut < T - 1`.
  - If `run["exit"] == "<verified_submitted_status>"`: emit the full trajectory labeled `DONE_WRONG` if `run["failed"]` else `DONE_CORRECT`.

#### Modeling & Features
1. **Tabular Baseline (`prefix_features` + LightGBM)**:
   - `len(turns)`
   - `n_tool_calls(turns)`
   - `n_error_strings(turns)` (regex over tracebacks, non-zero exit codes, `FAILED`, `Error:`)
   - `n_repeated_commands(turns)` (exact or normalized duplicate command hash count)
   - `int(last_message_mentions_submit(turns))`
   - `turns_since_last_file_edit(turns)`
2. **Neural Baseline**: Mean/last-token local Qwen hidden state over the trailing `~4,000` tokens of the prefix + multinomial Logistic Regression.
3. **Evaluation**: Split strictly by `task_id`. Report **Macro-F1**, per-class Precision/Recall (especially `DONE_WRONG` recall—catching silent false completions), and **calibrated multi-class Brier / Log-Loss**.

---

### 4.5 The Statistical Gate (Go / No-Go Criteria)

No fine-tuning or productization happens until the MVP passes pre-registered gates evaluated via **task-level bootstrap** (`B = 1000` resamples over `task_id`, never rows):

| Gate ID | Hypothesis Tested | Pass Criterion | Failure Action |
| :--- | :--- | :--- | :--- |
| **G1: Rubric Value** | Rubric axes beat tabular prompt baseline | `AUROC(axes) >= AUROC(baseline) + 0.02` AND 95% task-bootstrap CI of delta `> 0` | Rework `rubric.md` anchors; **do NOT fine-tune**. |
| **G2: Geometry Value** | PCA+k-NN geometry adds lift over axes | `AUROC(axes + geometry) >= AUROC(axes) + 0.02` AND 95% CI `> 0` (or OOD flag reliably isolates high-Brier errors) | Drop geometry branch from MVP; revisit post-LoRA. |
| **G3: S1-B Signal** | Qwen hidden-state S1-B beats tabular prefix baseline | `MacroF1(qwen_prefix) >= MacroF1(lgbm_prefix) + 0.02` AND 95% CI `> 0` | Audit `"done"` label definition & prefix cut sampling before training neural S1. |
| **G4: Calibration** | Probabilities are trustworthy | Test Brier score improves over base-rate climatology by `>= 10%` and ECE `< 0.05` | Tune calibrator (Platt/Temperature vs Isotonic) or collect more val tasks. |

---

### 4.6 Post-Gate Unified S1 Architecture

Only after **G1–G4** pass do we train the unified multi-head **S1** model using a two-tier **Qwen2.5** stack (shared tokenizer):
- **Live Local Student Backbone:** `Qwen/Qwen2.5-Coder-1.5B-Instruct` (`hidden_dim = 1536`, ~1.2–3.0 GB RAM on Apple Silicon M1 Pro 16 GB, `<120ms` single prefill pass via PyTorch MPS or MLX—exposing exact token-level $\text{NLL}(p \mid c)$, $\text{PMI}(p; c)$, and layer `-2` hidden states).
- **Offline Teacher (Rubric / Distillation):** `simplescaling/s1.1-32B` (`Qwen2.5-32B-Instruct`, cloud vLLM with `"Wait"` budget forcing) for one-time batch labeling of `axes_cache.jsonl`, or local `qwen2.5-coder:7b` via Ollama (~4.7 GB RAM) when offline.

```python
class S1(nn.Module):
    # Stage 1: Frozen Qwen2.5-Coder-1.5B-Instruct -> train proj + heads only
    # Stage 2: Unfreeze via LoRA (r=8..16) on attention/MLP layers
    encoder: Qwen25Coder15BBackbone     # hidden_dim = 1536
    proj:    nn.Linear(1536, 32)        # learned 32-d confidence geometry z
    head_A:  nn.Linear(32, 1)           # S1-A: P(one-shot success) -> BCEWithLogitsLoss
    head_B:  nn.Linear(32, 3)           # S1-B: not_done / done_wrong / done_correct -> CrossEntropyLoss
    # Phase 3 pluggable heads sharing z:
    # head_cache: nn.Linear(32, 3)      # keep_warm / trim / let_go
    # head_stall: nn.Linear(32, 1)      # P(mechanically stuck)
    # head_cost:  nn.Linear(32, 2)      # log-normal (mu, sigma) remaining token forecast
```

- **Training Split**: `train_tasks` (60%) -> `val_tasks` (20%: early stopping, calibrator fitting, reference k-NN bank) -> `test_tasks` (20%: locked final evaluation) + `heldout_repos` (zero-shot domain transfer).
- **Export Formats**: GGUF / ONNX (INT4/INT8) + safetensors weights for local Apple Silicon (MLX/Metal), CPU, and hosted GPU (vLLM/Triton).

---

### 4.7 Live Runtime, Adapters & NFRs

- **Live Local System One Impulse Engine (`backend/internal/s1/` + `backend/cmd/illuminate/`)**:
  - Typed **Go 1.25** backend daemon & CLI (`backend/bin/illuminate`, zero external dependencies) powering both the `illuminate` CLI and the thin Electron HUD (`app/`).
  - Uses local Cloudflare `Clef-Flash` (`ggml-org/Clef-Flash-GGUF:Q4_K_M`, Qwen3.5-9B Apache-2.0, `$0` local via `llama serve --port 8080 -b 8192 -ub 8192 --sleep-idle-seconds 60 --metrics`) on `POST /v1/systemone` (`output_tokens: 0`, single forward pass).
  - Fires an 8-probe orthogonal `noul` impulse bank (4 Signal ↑: `clear_goal`, `clear_plan`, `clear_verification`, `enough_context`; 4 Entropy ↓: `ambiguity`, `missing_info`, `contradiction`, `guessing_risk`) over a compressed full-session context digest (`<= 6,400` runes: all user prompts `U1..Uk`, unique files read/edited, turn-by-turn trajectory spine `T1..Tn`, recent tool actions, and telemetry) to compute composite $P(\text{confidence} \mid \text{context})$ as the **normalized area of the interleaved $N$-spoke radar polygon** $\frac{A(\mathbf{r})}{A_{\max}} = \frac{1}{N}\sum_{i=0}^{N-1} r_i r_{(i+1)\bmod N}$ plus per-channel fault routing (`conflict!`, `need context`, `high entropy`, `no verify`, `needs plan`).
  - Zero silent heuristic fallback: if local S1 is probing or offline, the HUD surfaces explicit `probing…` / `s1 offline` states.
  - Managed directly inside the HUD (`backend/internal/s1/server.go`, `S1` topbar pill → `START`/`STOP`/`RESTART`/`PING`, live process + `/metrics` + probe telemetry, log tail, and optional macOS LaunchAgent `com.illuminate.s1-server` for automatic launch at boot).
  - Hot-swap S1 model workbench (`backend/internal/s1/models.go` + `backend/internal/s1/benchmark.go`, `~/.illuminate/s1-models.json`): topbar quick-switcher and `MODELS` tab supporting 0ms instant hot-swap across probe banks (`impulse_8`, `fast_5`, `coding_8`) or external HTTP sidecars, managed `llama serve` reload for local `.gguf` / `--lora` / `-hf` checkpoints, auto-discovery from `~/.illuminate/models/`, and 1-click golden benchmark comparison (`~/.illuminate/s1-benchmarks.json`).
  - On-demand System-2 LLM `WHY?` Explainer (`backend/internal/s1/explainer.go`, CLI `illuminate why` / `npm run s1:why`): pairs Clef-Flash's 0-output-token decision probes with an on-demand generative LLM call inside the `WHY?` drawer (defaulting to local Ollama `http://127.0.0.1:11434/api/chat`, or any OpenAI-compatible `/v1/chat/completions` endpoint) that returns a `str` answer to `"why is this context incomplete for a one shot execution?"` conditioned on the head+tail serialized prompt context and weakest S1 probe channels.
- **Adapter Layer ("The Real Work")**:
  - Live harnesses emit wildly different formats (JSONL session logs, OpenTelemetry traces, MCP tool logs, terminal PTY streams).
  - Each adapter implements a stateless parser `convert_to_schema(raw_transcript) -> NormalizedRun` plus incremental turn diffing so S1-B only encodes newly appended context.
  - Priority Adapters: (1) Claude Code JSONL, (2) SWE-agent / mini-swe-agent, (3) OpenHands, (4) Cursor/Codex/Generic OpenAI-format logs.
- **Data Flywheel (`my_runs.jsonl`)**:
  - Every live session writes anonymized/local feature snapshots + predictions + eventual ground truth (git commit merged / test suite exit code / user thumbs-up/down) to `~/.illuminate/my_runs.jsonl`.
- **Non-Functional Requirements (NFRs)**:
  - **Latency**: Local S1-A `< 150ms` p95; Local S1-B `< 100ms` p95 per turn; Hosted API `< 250ms` p95.
  - **Footprint**: Local quantized S1 runtime `< 1.2 GB` RAM, zero mandatory cloud dependency.
  - **Privacy & Security**: Zero raw code/prompt egress in Local mode. Cloud sync runs client-side secret/PII redaction (API keys, JWTs, emails, paths) and supports **embedding-only mode** (only 32-d `z` vectors + scalar labels leave the laptop for Team manifold sync).

---

## 5. Distribution, Go-To-Market & Growth Flywheel

### 5.1 Distribution Channels (Bottom-Up PLG -> Enterprise)

| Channel | Artifact / Package | Activation Mechanism | Conversion Path |
| :--- | :--- | :--- | :--- |
| **CLI & Local Sidecar** | `brew install illuminate`, `uvx yo-illuminate`, `npx illuminate` | Developer wraps their agent (`illuminate watch`) or checks a prompt in `<60 seconds`. | Hits cross-machine sync or hosted speed -> **Pro ($20/mo)**. |
| **MCP Server** | `illuminate-mcp` (Claude Code, Cursor, Antigravity, Zed) | 1-line MCP config lets any agent self-check its prompt and completion state before stopping. | High daily touchpoints -> organic team spread. |
| **IDE Extension** | VS Code / Cursor / JetBrains Marketplace | Inline calibrated confidence pill + 1-click missing-constraint prompt helper. | Visual habit loop on every single prompt. |
| **CI / GitHub Action** | `yo-illuminate/action@v1` | Auto-scores GitHub Issues (`ready-for-agent` badge) and Agent PRs (`done_correct` confidence). | Exposed to every engineer on the repo -> **Team ($49/seat)**. |
| **Agent SDK Middleware** | `yo-illuminate` (PyPI / npm) | 3-line hook for LangGraph, OpenHands, SWE-agent, Claude Agent SDK (`on_prompt`, `on_turn`). | Platform builders adopt **Usage API**. |

### 5.2 Open-Source & Content Wedge
1. **The Prompt Calibration Benchmark**: Publish our reproducible Phase 0–1 findings on `nebius/swe-agent-trajectories`—showing why raw prompt length fools naive judges, why task-level splits matter, and presenting actual reliability diagrams.
2. **Open Artifacts**: Open-source `rubric.md`, the Canonical Transcript Adapter Spec, and the base `S1-0.5B` weights on Hugging Face & GitHub (Apache 2.0) to become the default standard for trajectory metadata.
3. **Shareable Viral Artifact — Run Post-Mortem Cards**: Generate crisp SVG/Markdown trajectory timelines showing *"Turn 1: 78% confidence -> Turn 14: goal drifted -> Turn 22: loop detected -> $4.10 saved"* for Slack, PR comments, and X/HN.

### 5.3 The Compounding Flywheel

```mermaid
flowchart TD
    A["Open CLI / MCP / IDE Sidecar\n(Zero-friction local install)"] --> B["Daily local runs scored\n& logged to my_runs.jsonl"]
    B --> C["Local calibration adapts\nto user's repos & agents"]
    C --> D["Developer shares Run Card /\ninstalls GitHub Action in repo"]
    D --> E["Team upgrades for shared\norg manifold & spend/stall dashboard"]
    E --> F["Enterprise private S1 LoRA\n& verifier triage policies"]
    F -. "Better adapters & benchmarks" .-> A
```

---

## 6. Execution Roadmap & Immediate Next Steps

| Phase | Target Window | Key Deliverables | Exit Criterion |
| :--- | :--- | :--- | :--- |
| **Phase 0: Data Audit & Baselines** | Week 1 | Verify all 5 `CHECK:` items on `nebius/swe-agent-trajectories`; implement `normalize()`, `split_by_task()`, `rubric.md`, and LightGBM baselines for S1-A & S1-B. | Reproducible baseline AUROC (S1-A) & Macro-F1 (S1-B) logged with zero leakage. |
| **Phase 1: The Gate** | Weeks 2–3 | Embeddings + LogReg, Qwen zero-shot rubric cache (`axes_cache.jsonl`), sanity check suite, PCA-16/k-NN-20 geometry, isotonic calibration, task-bootstrapped Gate report. | Gates **G1–G4** evaluated and signed off (Go/No-Go decision). |
| **Phase 2: Unified S1 & Live Sidecar** | Weeks 4–6 | Train frozen-head -> LoRA `S1` (32-d projection); quantize for local execution; build first 2 live adapters (Claude Code + SWE-agent); launch `illuminate` CLI + `illuminate-mcp` + `my_runs.jsonl`. | `<150ms` local inference; 50+ dogfooded live runs logged. |
| **Phase 3: Full S1 Family & Billing** | Weeks 7–10 | Ship free-label models (`s1-cache-hygiene`, `s1-loop-stall`, `s1-cost-forecaster`); launch hosted API, Stripe metered billing, Pro/Team tiers, and GitHub Action. | First paying Pro & Team customers; verified >80% gross margin. |
| **Phase 4: Enterprise & Triage** | Weeks 11–16 | Launch `s1-verification-triage`, self-hosted VPC Helm chart, private LoRA training pipeline, IDE extensions. | Design-partner Enterprise deployments. |

---

## 7. Live Local HUD, `godspeed` Skill & `implementonium/`
- **Composite Confidence:** Order-invariant $N$-D Geometric Mean ($\prod r_i^{1/N}$ over $[0,1]^N$, `aligned = 1 - raw` for entropy channels) displayed on a smooth HSL spectrum (`0% → 100%`, no hard pass/fail gate or callout pill).
- **Confidence-vs-Context Monitor:** Always-visible inline SVG curve tracking composite confidence against context token growth, with all 8 probe components (`GOAL, PLAN, VRFY, CTX, AMBG, MISS, CNFL, GUES`) displayed directly below.
- **`godspeed` Skill (`skills/godspeed/SKILL.md`):** Autonomous handoff trigger ("stop asking questions, make simplest sensible assumptions, execute end-to-end, report assumptions").
- **`implementonium/`:** Repo-local human-readable, editable counterpart to code for async read-only convergence at human discretion (retiring `tests/golden_contexts.json`).

# Illuminate (`yo-illuminate`)

> **Illuminate your prompt. Illuminate your agent.**
> Real-time prompt and trajectory evaluation powered by the **S1** family of calibrated, geometry-aware small models.

---

## Why Illuminate?

There has been a great deal of yapping about **agent evaluation**—post-hoc leaderboards and slow LLM-as-a-judge scorecards run *after* tokens are burned and the PR is broken. There has been almost none about **prompt evaluation**, and almost nothing watching a run *while it is happening*.

Most agent failures do not appear in the opening message. They appear later—when the goal drifts, when constraints are assumed, when context bloats past prompt-cache efficiency, or when the agent loops on failing tests and submits a plausible-looking wrong diff.

**Prompt evaluation is a measure of confidence in vector extrapolation given the current context:**

$$P(\text{confidence} \mid \text{context})$$

Illuminate runs tiny, calibrated, geometry-aware **S1** models right beside your coding agent (`<150ms` locally) to answer the questions that actually save tokens and engineering time.

---

## The Family of S1 Models

| Model | Question It Answers | Label Source | Status |
| :--- | :--- | :--- | :--- |
| **S1-A — Confidence (Pre-flight)** | Is this prompt good for one-shot? | Verifier outcomes & human labels | MVP |
| **S1-B — Confidence (In-flight)** | Is the agent done (`not_done` / `done_wrong` / `done_correct`)? | Trajectory prefixes & verifier outcomes | MVP |
| **S1 Cache Hygiene** | Keep warm, trim, or let go? | Cache hit/miss in usage logs *(free)* | Planned |
| **S1 Loop / Stall Detector** | Is the run mechanically stuck? | `ps`, file changes, log growth *(free)* | Planned |
| **S1 Cost Forecaster** | What will it cost to finish? | Past runs' final token totals *(free)* | Planned |
| **S1 Verification Triage** | Which stage should be checked next? | Verifier disagreements | Planned |

---

## Project Specifications

This repository maintains paired human- and machine-readable specifications covering marketing positioning, billing & unit economics, ML system design, statistical go/no-go gates, and distribution:

- **Human-readable specification:** [SPEC.md](./SPEC.md)
- **Machine-readable specification:** [spec.json](./spec.json)

---

## Roadmap

- **Phase 0 (Week 1):** Data audit (`CHECK:` gates) on `nebius/swe-agent-trajectories`, `rubric.md`, and zero-leakage LightGBM baselines (strict `task_id` splits).
- **Phase 1 (Weeks 2–3):** Embeddings, cached Qwen rubric axes, sanity checks, PCA-16/k-NN-20 geometry, isotonic calibration, and task-bootstrapped Go/No-Go Gates (`G1–G4`).
- **Phase 2 (Weeks 4–6):** Unified multi-head `S1` (`Qwen_small` + 32-d projection), local quantized sidecar, CLI HUD, MCP server, and `my_runs.jsonl` flywheel.
- **Phase 3 (Weeks 7–10):** Free-label S1 models (Cache Hygiene, Loop/Stall, Cost Forecaster), hosted API, metered billing, and GitHub Action.
- **Phase 4 (Weeks 11–16):** Verification Triage, VPC/Enterprise Helm deployment, private LoRA fine-tuning, and IDE extensions.

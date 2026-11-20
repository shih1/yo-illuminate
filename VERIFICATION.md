---
document: "VERIFICATION"
project: "yo-illuminate"
spec_version: "0.1.0"
repo_url: "https://github.com/shih1/yo-illuminate"
status: "pending"
---

# Illuminate (`yo-illuminate`) — Verification Playbook & Sign-Off

Use this document to verify repository setup, Phase 0 dataset assumptions (`CHECK:` gates), Phase 1 statistical Go/No-Go gates (`G1–G4`), and Phase 2 runtime/privacy guarantees.

- **Target Repository (Private):** https://github.com/shih1/yo-illuminate
- **Human-Readable Spec:** [SPEC.md](./SPEC.md)
- **Machine-Readable Spec:** [spec.json](./spec.json)

---

## 1. Repository & Sync Verification

| Check | Command / Action | Expected Result | Status |
| :--- | :--- | :--- | :---: |
| **Private repo created** | Open https://github.com/shih1/yo-illuminate | Visibility badge shows **Private** under `shih1`. | [ ] |
| **SSH push working** | `git push -u origin main` | `main` branch pushed with zero auth errors. | [ ] |
| **Core docs present** | Inspect repo root on GitHub | `README.md`, `SPEC.md`, `spec.json`, `VERIFICATION.md` present on `main`. | [ ] |
| **Machine spec valid** | `python3 -m json.tool spec.json > /dev/null` | Exits `0` with valid JSON. | [ ] |

---

## 2. Phase 0: Data Audit Verification (`nebius/swe-agent-trajectories`)

Run on `N_ROWS = 5000`, `SEED = 0` before trusting any model metric.

| Check ID | What to Verify | Pass Criterion | Observed Value | Status |
| :--- | :--- | :--- | :--- | :---: |
| `CHECK_TARGET_FIELD` | Inspect `rows[0].keys()` | Confirm pass/fail column is `"target"` and `is_failed(row) = not row["target"]` matches actual pass/fail outcomes. | _TBD_ | [ ] |
| `CHECK_TRAJECTORY_SCHEMA` | Inspect `row["trajectory"]` | Confirm exact keys (`role`, `text`/`content`, tool fields) across sample rows. | _TBD_ | [ ] |
| `CHECK_PROMPT_EXTRACTION` | Inspect 10 random outputs of `first_user_message(turns)` | System prompt skipped; harness boilerplate template stripped; clean issue prompt remains. | _TBD_ | [ ] |
| `CHECK_EXIT_TAXONOMY` | Tabulate unique `row["exit_status"]` + fail rates | Exact value for "agent declared done" verified (assumed `"submitted"`); timeout/budget/crash statuses documented. | _TBD_ | [ ] |
| `CHECK_LEAKAGE_BOUNDARY` | Assert `set(train_tasks).isdisjoint(test_tasks)` | Zero shared `task_id` across train/val/test; zero post-run fields in `prompt_features`. | _TBD_ | [ ] |

---

## 3. Phase 1: Diagnostic Sanity Checks (Before Believing Any AUROC)

| Diagnostic | Formula / Check | Healthy Range / Warning Signal | Observed | Status |
| :--- | :--- | :--- | :--- | :---: |
| **Length bias** | `corr(goal, prompt_length)` | Low/moderate. High (`> 0.7`) indicates rubric rewards verbosity over clarity. | _TBD_ | [ ] |
| **Axis orthogonality** | `corr(goal, delivery)` | Clearly `< 0.85`. Near `1.0` means two axes collapsed into one. | _TBD_ | [ ] |
| **Repo confounding** | Within-repo AUROC across top repos | Above `0.55` inside individual repos (proves signal isn't just repo difficulty). | _TBD_ | [ ] |
| **Task variance** | Per-task pass-rate histogram | Document fraction of always-pass / always-fail tasks (low-signal tasks). | _TBD_ | [ ] |

---

## 4. Phase 1: Statistical Go / No-Go Gates (`G1–G4`)

All deltas must be evaluated via **task-level bootstrap** (`B = 1000` resamples over `task_id`, never over individual runs).

| Gate | Hypothesis | Pass Criterion | Observed Metric & 95% CI | If Failed | Status |
| :--- | :--- | :--- | :--- | :--- | :---: |
| **G1: Rubric Value** | Rubric axes beat LightGBM baseline | `AUROC(axes) >= AUROC(baseline) + 0.02` AND 95% CI low `> 0` | _TBD_ | Rework `rubric.md`; **do NOT fine-tune**. | [ ] |
| **G2: Geometry Value** | PCA-16 + k-NN-20 adds lift over axes | `AUROC(axes+geo) >= AUROC(axes) + 0.02` AND 95% CI low `> 0` | _TBD_ | Drop geometry from MVP. | [ ] |
| **G3: S1-B Signal** | Qwen prefix beats tabular prefix baseline | `MacroF1(qwen) >= MacroF1(lgbm) + 0.02` AND 95% CI low `> 0` | _TBD_ | Audit `"done"` label definition first. | [ ] |
| **G4: Calibration** | Test probabilities are calibrated | Brier improves `>= 10%` over base-rate climatology AND `ECE < 0.05` | _TBD_ | Tune calibrator or expand val tasks. | [ ] |

---

## 5. Phase 2: Live Runtime, Latency & Privacy Verification

| Check | Target | Verification Method | Status |
| :--- | :--- | :--- | :---: |
| **S1-A Local Latency** | `< 150ms` p95 | Benchmark 100 prompts on target local machine (Apple Silicon / CPU). | [ ] |
| **S1-B Incremental Latency** | `< 100ms` p95 | Benchmark turn-by-turn prefix updates on 4k-token transcript. | [ ] |
| **Memory Footprint** | `< 1.2 GB` RSS | Measure resident memory of quantized local S1 daemon under load. | [ ] |
| **Local Zero-Egress** | `0` outbound bytes | Run `illuminate check` and `illuminate watch` with network disabled / sniffer attached. | [ ] |
| **Redaction & Flywheel** | Clean `my_runs.jsonl` | Inject synthetic API keys/JWTs/emails; confirm redactor strips secrets before any sync and `my_runs.jsonl` validates against `canonical_run_schema` in `spec.json`. | [ ] |

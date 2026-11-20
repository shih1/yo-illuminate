# `ml/` — Offline Python ML, Statistical Gates (`G1–G4`) & LoRA Training

This folder houses the offline Python training, calibration, and statistical verification pipeline defined in [SPEC.md](../SPEC.md) Sections 4.2–4.6:

- **Phase 0 (`CHECK:` Data Audit & Baselines)**:
  - Programmatic verification of `nebius/swe-agent-trajectories` (`CHECK_TARGET_FIELD`, `CHECK_TRAJECTORY_SCHEMA`, `CHECK_PROMPT_EXTRACTION`, `CHECK_EXIT_TAXONOMY`, `CHECK_LEAKAGE_BOUNDARY`).
  - Strict `task_id` splitting (`split_by_task`, never row-level) and LightGBM tabular baselines for `S1-A` and `S1-B`.
- **Phase 1 (Statistical Gates `G1–G4`)**:
  - Zero-shot Qwen rubric cache (`axes_cache.jsonl`), PCA-16 + k-NN-20 geometry manifold, isotonic regression calibration on validation tasks, and 1,000-sample task-level bootstrap CI evaluation (`G1–G4`).
- **Phase 2 (Unified Multi-Head `S1` & GGUF Export)**:
  - Frozen `Qwen/Qwen2.5-Coder-1.5B-Instruct` -> 32-d projection + linear heads -> LoRA fine-tuning -> GGUF export for hot-swapping in `backend/` (`~/.illuminate/models/`).

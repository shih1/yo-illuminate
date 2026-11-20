# implementonium/

**Implementonium** is the human-readable, human-editable behavioral mirror of the live codebase in `yo-illuminate`.

## Charter
- **Plain prose, not code dumps:** Each file describes *what* a live subsystem does, its non-negotiable invariants, and the knobs you can edit.
- **Live code only:** Only running subsystems (`backend/`, `app/`, `skills/`) live here. Unimplemented roadmap phases (e.g. offline `ml/` training) stay in [`SPEC.md`](../SPEC.md) until code exists.
- **Human-first editing:** When you want behavior to change, edit prose in `implementonium/` directly.

## Document Boundaries (One Source of Truth)
- [`yo_commandments.MD`](../yo_commandments.MD) — Non-negotiable engineering principles.
- `implementonium/` — Editable behavioral mirror of live code.
- [`AGENTS.md`](../AGENTS.md) — Autonomous operating contract & chronological ADR history (*why* decisions were made).
- [`SPEC.md`](../SPEC.md) + [`spec.json`](../spec.json) — Product, billing, ML roadmap, and machine-readable spec.

## Module Format
Every module file stays short (~25–60 lines) and follows three parts:
1. **Header** naming the mapped source files.
2. **Behavior & Invariants** — what the subsystem does and must *never* do.
3. **Knobs & Defaults** — concrete thresholds, paths, endpoints, and env vars.

## Async Convergence (`doc <-> code`)
Convergence is manual and async—never a rigid CI gate or auto-codegen loop:
1. **Audit (read-only):** Ask an agent: *"Audit `implementonium/` against the codebase and list drift."* It compares prose to mapped files and reports gaps without editing code.
2. **Converge (builder):** Ask an agent: *"Converge code to `implementonium/<file>.md`"* (or *"Converge `implementonium/` to code"*). Targeted checks are left to agent discretion.

## Map
- [discovery.md](./discovery.md) — Live OS process discovery, JSONL transcript parsing, and 2-pass PID matching.
- [scoring.md](./scoring.md) — S1 probe banks, $N$-D Geometric Mean composite, state framing, and coalescing queue.
- [s1-runtime.md](./s1-runtime.md) — Managed `llama serve` lifecycle, LaunchAgent, model registry, hot-swapper, and telemetry.
- [explainer.md](./explainer.md) — On-demand System-2 LLM `WHY?` explainer and SHA-1 caching.
- [daemon-cli.md](./daemon-cli.md) — Local Go HTTP daemon (`127.0.0.1:17171`), `illuminate` CLI, and `~/.illuminate/` state.
- [hud.md](./hud.md) — Electron window policy, multi-pane views, Confidence-vs-Context curve, 8 probe bars, and overlays.
- [godspeed.md](./godspeed.md) — Autonomous execution handoff contract (`skills/godspeed/SKILL.md`).

## Known Drift (Initial Audit)
- `backend/internal/s1/explainer.go:124` still labels the score `"S1 Polygon Area Confidence"` (from ADR-015) instead of `"S1 Geometric Mean Confidence"` (ADR-016).
- `backend/internal/s1/benchmark.go`, `backend/internal/s1/config.go` (`GoldenCasesPath`), and `illuminate bench` still reference retired `tests/golden_contexts.json`.

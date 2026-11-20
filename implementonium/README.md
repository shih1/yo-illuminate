# implementonium/

**Implementonium** is the human-readable, editable counterpart to code in `yo-illuminate`.

## How It Works
- Each `.md` file here describes what a part of the system does in plain, adjustable human prose.
- You edit raw text in `implementonium/` whenever you want behavior to change.
- **Async convergence:** At your discretion, a read-only agent audits `implementonium/` against the codebase and suggests convergence edits (or a builder agent converges code to match).
- Targeted tests/checks are left to agent discretion — not every line of code needs a rigid test suite.

## Map
- [scoring.md](./scoring.md) — $N$-D Geometric Mean composite confidence, 8-probe impulse bank, S1 state serialization.
- [hud.md](./hud.md) — Continuous confidence spectrum, Confidence-vs-Context curve, 8 components below composite, 2-pass PID matching.
- [godspeed.md](./godspeed.md) — The `godspeed` autonomous handoff skill contract.

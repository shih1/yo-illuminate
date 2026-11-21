# Scoring (`backend/internal/s1/probes.go`, `client.go`, `queue.go`, `backend/internal/agents/scorer.go`)

## Behavior & Invariants
- **Single-prompt System-1 probing:** Sends bounded serialized context to local `POST /v1/systemone` (`output_tokens: 0`) in one non-autoregressive forward pass with a single `noul` question:
  > *"Is this context ready for Godspeed? (Godspeed = autonomous execution handoff where the user steps away: the agent stops asking questions, makes only minor reversible assumptions, and executes the task end-to-end without blocking or guessing major requirements.)"*
- **Honest states only (Commandment 1):** Never fall back to heuristic scores when S1 is probing, offline, or has no context—report `probing…`, `s1 offline`, or `no context` explicitly.
- **Continuous spectrum (no hard gate):** Confidence is the direct raw probability $P \in [0, 1]$ (`0%–100%`) rendered on a smooth red → amber → green curve as context grows.
- **S1 state framing:** `buildSystemOneState` separates **User Requirements & Decisions** (`U1..Uk`) from **Agent Activity** (whole-session files touched, turn-by-turn milestone spine, recent tool actions). Post-edit `Latest Agent Note` self-summaries are omitted once the agent has written files so premature prose cannot inflate S1.
- **Coalescing single-worker queue:** Deduplicates evaluations by SHA-1 of serialized state; records `{turn, p, contextTokens, stateChars}` into per-agent history whenever `stateHash` changes.

## Knobs & Defaults
- Probe bank: `godspeed` (1 prompt).
- `maxStateChars = 6400` runes (~1,600 tokens).
- Queue limits: `offlineBackoffMs = 5000`, `maxHistoryPoints = 40`.

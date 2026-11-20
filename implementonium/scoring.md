# Scoring (`backend/internal/s1/probes.go`, `client.go`, `queue.go`, `backend/internal/agents/scorer.go`)

## Behavior & Invariants
- **Zero-output-token System-1 probing:** Sends bounded serialized context to local `POST /v1/systemone` (`output_tokens: 0`) in a single non-autoregressive forward pass.
- **Honest states only (Commandment 1):** Never fall back to heuristic scores when S1 is probing, offline, or has no context—report `probing…`, `s1 offline`, or `no context` explicitly.
- **$N$-D Geometric Mean composite:** Maps each probe bank (`impulse_8` → 8D) into $\mathbf{r} \in [0, 1]^N$:
  - **Signal channels** (`+1`, e.g. `GOAL`, `PLAN`, `VRFY`, `CTX`): $r_i = \text{raw}_i$.
  - **Entropy channels** (`-1`, e.g. `AMBG`, `MISS`, `CNFL`, `GUES`): inverted so low entropy = high readiness, $r_i = 1 - \text{raw}_i$.
  - Order-invariant composite:
    $$P = \left(\prod_{i=1}^{N} r_i\right)^{1/N} = \exp\!\left(\frac{1}{N}\sum_{i=1}^{N}\ln r_i\right)$$
    Any $r_i \le 0 \Rightarrow P = 0$.
- **Continuous spectrum (no hard gate):** No binary pass/fail gate for Godspeed—confidence rises continuously from `0%` to `100%`. The only explicit fault flag is `contradiction >= 0.25` (`CNFL`).
- **S1 state framing:** `buildSystemOneState` separates **User Requirements & Decisions** (`U1..Uk`) from **Agent Activity** (whole-session files touched, turn-by-turn milestone spine, recent tool actions). Post-edit `Latest Agent Note` self-summaries are omitted once the agent has written files so premature prose cannot inflate S1.
- **Coalescing single-worker queue:** Deduplicates evaluations by SHA-1 of serialized state; records `{turn, p, signal, entropy, contextTokens, stateChars}` into per-agent history whenever `stateHash` changes.

## Knobs & Defaults
- Default probe bank: `staged_cm` (**Staged Code-Monkey 1→2**):
  - **Layer 1 gate (`TASK`, threshold `0.50`):** *"Is this a non-trivial coding or implementation task (multi-step or multi-file) rather than a small/trivial edit or Q&A?"* If `< 0.50`, Stage 2 is skipped (`s1Status: "not_applicable"`, `callout: "small / non-code"`, no history point added). When `>= 0.50`, `Role` is highlighted as `CODE MONKEY`.
  - **Layer 2 readiness (only when Layer 1 `>= 0.50`):**
    - `GOAL` (`+1`): *"Is the goal specific and unambiguous?"*
    - `LIST` (`+1`): *"Is there a clear, actionable checklist or step-by-step plan to complete the task?"*
    - `UNSUP` (`+1`): *"Is the agent confident in finishing the task unsupervised?"*
    - Composite = 3D geometric mean $(\text{GOAL} \cdot \text{LIST} \cdot \text{UNSUP})^{1/3}$.
- Legacy/alternate probe banks: `impulse_8` (4 Signal + 4 Entropy), `fast_5`, `coding_8`.
- `maxStateChars = 6400` runes (~1,600 tokens).
- Queue limits: `offlineBackoffMs = 5000`, `maxHistoryPoints = 40`, `maxLatencySamples = 50`, `maxRecentProbes = 12`.
- Contradiction fault threshold: `CNFL >= 0.25`.

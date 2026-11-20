# Scoring (`backend/internal/s1/probes.go`, `backend/internal/agents/scorer.go`)

## $N$-D Geometric Mean Composite
- Each context maps to an $N$-dimensional point $\mathbf{r} \in [0, 1]^N$ (`impulse_8` → 8D).
- **Signal channels** (`GOAL`, `PLAN`, `VRFY`, `CTX`): $r_i = \text{raw}_i$.
- **Entropy channels** (`AMBG`, `MISS`, `CNFL`, `GUES`): inverted so low entropy = high readiness, $r_i = 1 - \text{raw}_i$.
- Composite confidence is the order-invariant $N$-D **Geometric Mean** ($\text{Hypervolume}^{1/N}$):
  $$P = \left(\prod_{i=1}^{N} r_i\right)^{1/N} = \exp\!\left(\frac{1}{N}\sum_{i=1}^{N}\ln r_i\right)$$
  If any $r_i \le 0$, $P = 0$.

## Continuous Spectrum (No Hard Gate)
- There is **no binary pass/fail gate** for Godspeed — confidence improves continuously from `0%` to `100%`.
- The only explicit fault flag is `contradiction >= 0.25` (`CNFL`), highlighted on the component row.

## S1 State Framing
- `buildSystemOneState` separates **User Requirements & Decisions** from **Agent Activity**.
- Post-edit `Latest Agent Note` self-summaries are omitted when the agent has already written files, preventing confident agent prose after premature edits from inflating S1 confidence.
- Each S1 evaluation records `{turn, p, signal, entropy, contextTokens, stateChars}` into per-agent history whenever `stateHash` changes.

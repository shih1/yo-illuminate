# CTA — Call to Action (`backend/internal/s1/probes.go`, `client.go`, `queue.go`, `backend/internal/agents/scorer.go`)

## Simple Trigger Rule (Locked In)
- **Threshold:** `CTAReadyPct = 75` (`P >= 75%`).
- **Visual cue:** When any live `agy` agent reaches `>= 75%`, the **left sidebar panel turns green** (`.sidebar-cta-ready`) and the ready agent row lights up green with a `READY` indicator. Super simple, zero ambiguity.

## Purpose & Metaphor
If Illuminate is a quiet **Oura ring** running in the background, **CTA** is its **human-to-machine notification interface**.

Rather than passive "scoring", CTA's job is to tell the human: **"We are ready for Godspeed."**
It lets you prep a batch of prompts/sessions until each reaches high $P(\text{godspeed} \mid \text{context})$, then **full send** them for autonomous parallel execution (e.g., right before going to the gym or stepping into an hour-long meeting).

## Target Workflow: Batching & Parallel "Full Send"
- **Left-panel visual cue:** When an agent crosses into Godspeed-ready, something visibly changes in the left menu panel so you can tell at a glance which sessions are ready to launch.
- **Parallel PRs / Stacked PRs:** Plan changes across ~5 loosely dependent subsystems, prep each until CTA lights up, then launch them in parallel.
- **Cascading Data Work:** Queue ~5 separate analyses that cascade into one another.
- **Agent-to-agent coordination:** Once full-sent, agents can talk to each other while building (see [agent-comms.md](./agent-comms.md)).

## Underlying Engine (Current Behavior & Invariants)
- **Single-prompt System-1 probing:** Sends bounded serialized context to `POST /v1/systemone` (`output_tokens: 0`) in one non-autoregressive forward pass with a single `noul` question:
  > *"Is this context ready for Godspeed? (Godspeed = autonomous execution handoff where the user steps away: the agent stops asking questions, makes only minor reversible assumptions, and executes the task end-to-end without blocking or guessing major requirements.)"*
- **Honest states only (Commandment 1):** Never fall back to heuristic scores when S1 is probing, offline, or has no context — report `probing…`, `s1 offline`, or `no context` explicitly.
- **Continuous spectrum (no hard gate yet):** Confidence is the raw probability $P \in [0, 1]$ (`0%–100%`) rendered on a smooth red → amber → green ramp as context grows.
- **S1 state framing (Split Human vs. Agent):** `BuildSystemOneStateWithDebug` splits `context` into **Human** (all `U1..Uk` turns lightly filtered via `H1–H2`, kept verbatim with newlines intact) and **Agent** (aggressively filtered via `A1–A5`: drops tool narration, superseded replies, `file://` URLs, code/ASCII blocks, and telemetry spam, while keeping the clean latest plan even after file edits). See [s1.html](./s1.html) and [s1-runtime.md](./s1-runtime.md).
- **Coalescing single-worker queue:** Deduplicates evaluations by SHA-1 of serialized state; records `{turn, p, contextTokens}` into per-agent history whenever `stateHash` changes.

## Knobs & Defaults
- Probe bank: `godspeed` (1 prompt, hyper-optimized for Clef-Flash).
- `maxStateChars = 16000` runes (~4,000 tokens overflow safety cap; zero compression/flattening).
- CTA ready threshold: `CTAReadyPct = 75`.
- Queue limits: `offlineBackoffMs = 5000`, `maxHistoryPoints = 40`.

## Open Questions (Needs Human Input)
1. **CTA readiness trigger:** What should flip an agent into the "Ready for Godspeed" CTA state — a threshold like $P \ge 80\%$, a sustained band over N turns, or user-tunable per task type?
2. **Left-panel visual treatment:** What exact visual change do you want in the left sidebar when CTA fires (e.g., pulsing green dot/glow, a `READY TO SEND` group pinned at the top, macOS desktop notification)?
3. **Batch "Full Send" mechanics:** When you click "Full Send" on a batch of ready agents, should Illuminate actively dispatch `/godspeed` into each agent's terminal/session, or act as a launchpad checklist you confirm one-by-one?
4. **Dependency ordering:** For 5 subsystems or cascading data analyses, how should dependencies between batched tasks be declared (e.g., a lightweight DAG in the plan, or purely via peer messages in [agent-comms.md](./agent-comms.md))?
5. **Pre-CTA signals:** Should CTA rely solely on S1's $P(\text{godspeed} \mid \text{context})$, or also gate on minimum human phrase length and explicit finishing criteria (see [daemon-cli.md](./daemon-cli.md))?

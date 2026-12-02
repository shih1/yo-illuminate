# CTA — Godspeed Readiness (`backend/internal/s1/probes.go`, `client.go`, `queue.go`, `backend/internal/agents/scorer.go`)

## Purpose
CTA tells the human when a `/pray` planning session is concrete enough to hand off for autonomous `/godspeed` execution.

## Trigger Rule
- **Gated on `/pray`:** Sessions only enter S1 scoring after `/pray` is detected in the transcript (`inPray: true`). Idle sessions stay unscored.
- **Threshold:** `CTAReadyPct = 75` (`pPercent >= 75`).
- **Visual cue:** When `inPray && ctaReady`, the HUD flips the agent tile from dashed `◌ PRAY` to the glowing purple `⚡ GODSPEED` capsule and unlocks the `Pray` / `Godspeed` stage tabs.

## Scoring Engine (2-Stage Clef-Flash)
- **Stage 1 — Per-Turn Load-Bearing Gate (`H3` / `A6`):** Each new user turn and filtered agent reply is scored once (`noul >= 0.50` kept, `< 0.50` dropped) and permanently cached by SHA-1 in `queue.go`. Side-chatter and tangential questions never evict the locked Pre-Flight Spec.
- **Stage 2 — Plain-English Readiness Probe (`godspeed`):** Single `POST /v1/systemone` forward pass (`output_tokens = 0`) asking:
  > *"Is the plan clear and complete enough to start coding without asking more questions?"*
- **Honest states only (Commandment 1):** Never fall back to heuristic scores when Clef-Flash is probing, offline, or has no context — report `scoring` / `updating` / `offline` / `no_context` explicitly.
- **Coalescing queue & turn history:** Deduplicates Stage 2 evaluations by SHA-1 of serialized state and appends `{turn, p, contextTokens}` to per-agent history whenever `stateHash` changes.

## System-2 Diagnosis (`GET/POST /api/s2/why`)
- In the HUD **Telemetry** tab, an isolated System-2 `agy` call (`backend/internal/daemon/s2_why.go`) can explain *why* the current `/pray` readiness score is below 100% and what specific gap remains.

## Defaults
- `CTAReadyPct = 75`
- `maxStateChars = 16000` runes (~4k tokens overflow guard)
- `offlineBackoffMs = 5000`, `maxHistoryPoints = 40`

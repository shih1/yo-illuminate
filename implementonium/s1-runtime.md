# S1 Runtime — Hyper-Optimized for Clef-Flash (`backend/internal/s1/{config,client,queue,server}.go`)

## Design Principle: Hyper-Optimize for Clef-Flash
Instead of carrying a multi-model registry, LoRA flag parser, GGUF directory scanner, or hot-swap dropdown, Illuminate's System 1 runtime is **radically simplified and hyper-optimized around one model: `Clef-Flash` (`POST /v1/systemone`)**.

- **Zero registry bloat:** Removed `models.go`, `s1-models.json`, `/api/s1/models`, and the UI model selector dropdown.
- **Realtime latency budget (`maxStateChars = 2200` runes, ~450–550 tokens):** Tight high-signal serialization (user requirements + files touched + last 4 actions) keeps local Clef-Flash prefill fast (~1.5–3s instead of ~11s) with persistent HTTP keep-alive connection pooling.
- **Local or Cloud (Modal) via one env var:** Defaults to `http://127.0.0.1:8080/v1/systemone`. Point `ILLUMINATE_S1_URL` to a Modal-hosted Clef-Flash endpoint for trade-secret protection or multi-agent swarm scale — zero code changes required.

## How Clef-Flash Turns Context into a Probability
```text
High-Signal Context (<= 2,200 runes) + Question ("Is this context ready for Godspeed?")
        │
        ▼
  1. Tokenizer ──► Converts state + question into ~450-550 input tokens (inside -ub 8192)
        │
        ▼
  2. Single Prefill Forward Pass (output_tokens = 0, no autoregressive decoding)
        │
        ▼
  3. `noul` Head / Logit Extraction ──► Maps final logits directly to P ∈ [0, 1]
        │
        ▼
  JSON: { "answers": { "godspeed": { "noul": 0.84 } }, "usage": { "input_tokens": 480 } }
```

## Behavior & Invariants
- **Non-blocking coalescing queue:** Probes Clef-Flash via a single background worker keyed by SHA-1 of bounded serialized context (`<= 2,200` runes).
- **Honest states (Commandment 1):** Reports exact `scoring` / `offline` / `no_context` states with zero heuristic fallback.

## Open Questions
1. **Single question vs. curated set:** Keep the single `godspeed` prompt for peak Clef-Flash speed, or add 1–2 extra `noul` keys (e.g., `finishing_criteria`, `context_sufficient`) in the same forward pass?
2. **Modal auth:** When pointing `ILLUMINATE_S1_URL` at a Modal endpoint, do we need an `ILLUMINATE_S1_API_KEY` Bearer header?
3. **Parallel swarm concurrency:** When 5+ agents run in parallel against Modal, should the coalescing queue allow concurrent requests instead of a single worker?

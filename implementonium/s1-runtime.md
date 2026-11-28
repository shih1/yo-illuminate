# S1 Runtime (`backend/internal/s1/{config,client,queue,server,models}.go`)

## Why System 1? (The Realtime Evaluator)
System 1 (S1) models are the inspiration for Illuminate because they are **realtime, non-autoregressive evaluators**. Instead of generating a slow chain-of-thought completion, an S1 model reads the current agent context in a **single forward pass (`output_tokens: 0`)** and immediately outputs calibrated probabilities for targeted questions.

## How S1 Turns Context into a Probability
Understanding the pipeline from raw transcript to $P \in [0, 1]$ is the foundation for using S1 well:

```text
Serialized Context (<= 6,400 runes) + Question ("Is this context ready for Godspeed?")
        │
        ▼
  1. Tokenizer ──► Converts state + question prompt into input token IDs (fits inside -ub 8192)
        │
        ▼
  2. Single Prefill Forward Pass (output_tokens = 0, no autoregressive decoding)
        │
        ▼
  3. `noul` Head / Logit Extraction ──► Maps final token logits directly to a scalar probability
        │
        ▼
  JSON Response: { "answers": { "godspeed": { "noul": 0.84 } }, "usage": { "input_tokens": 1120 } }
```

- **Why context length matters:** Prefill latency scales with `input_tokens`, and noisy/bloated context dilutes attention on the actual user requirements.
- **Why question design is the highest-leverage knob:** Because S1 runs zero-shot on whatever question(s) we attach (`"Is there a goal?"`, `"Are finishing criteria clear?"`, `"Is this ready for Godspeed?"`), picking sharp, orthogonal questions matters more than almost any other tuning knob.

## Model Speed & Deployment Reference

| Tier / Target | Example Model | Where It Runs | Typical Latency | Best For |
| :--- | :--- | :--- | :--- | :--- |
| **Local Realtime (Default)** | `Clef-Flash` (`Q4_K_M`, ~1–2B class) | `localhost:8080` (`llama serve`) | ~0.5–2s | Continuous background polling on Apple Silicon |
| **Local Heavy / High-Quant** | Larger GGUF (`7B+` or `Q8_0`) | `localhost:8080` (`llama serve`) | ~2–8s+ | Offline calibration, harder ambiguity detection |
| **Cloud / Modal Endpoint** | Hosted S1 / custom fine-tuned weights | Modal / remote GPU (`external_http`) | Network + <300ms GPU | **Trade-secret / IP protection** (proprietary weights & prompts), scaling beyond localhost across swarms |

## Local vs. Cloud Execution (Localhost → Modal)
- **Localhost today:** Auto-discovers `.gguf` files in `~/.illuminate/models/` and `~/.cache/huggingface/hub/`, persists active selection in `~/.illuminate/s1-models.json`, and supports 1-click hot-swapping (`instant` when weights/port match, or `llama serve` restart when weights change).
- **Cloud / Modal path:** The runtime already supports `external_http` endpoints (`POST <url>/v1/systemone`). Running S1 on Modal lets us protect proprietary S1 weights/questions (trade secrets) and scale beyond a single laptop's memory when scoring many parallel swarm agents at once.

## Behavior & Invariants
- **Non-blocking coalescing queue:** Probes S1 via a single background worker keyed by SHA-1 of bounded serialized context (`<= 6,400` runes).
- **Honest states (Commandment 1):** Reports exact `scoring` / `offline` / `not_applicable` / `no_context` states with zero heuristic fallback.

## Open Questions (Needs Human Input)
1. **What questions should we ask S1?** Should we keep a single `godspeed` prompt for max speed, or run a small curated set in one pass (e.g., `"Is there a clear goal?"`, `"Are finishing criteria unambiguous?"`, `"Is there enough codebase context?"`)?
2. **Model roster & speed budget:** Which specific local GGUF models and Modal-hosted models do you want benchmarked side-by-side here, and what is your hard latency ceiling for "realtime" (e.g., `< 1.5s`)?
3. **Trade-secret boundary on Modal:** What specifically needs to live server-side on Modal (custom fine-tuned LoRA/weights, proprietary question banks, or both), and do we need API key / bearer auth on `external_http`?
4. **Tokenizer visibility:** Should Illuminate expose exact `input_tokens` and truncation warnings (when context exceeds `6,400` runes) so we can debug how S1's tokenizer sees each session?
5. **Parallel swarm throughput:** When 5+ agents are active simultaneously, should the coalescing queue allow concurrent S1 requests (especially against Modal) instead of a single worker?

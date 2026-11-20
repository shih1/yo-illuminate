# S1 Runtime (`backend/internal/s1/{config,client,queue,server,models}.go`)

## Behavior & Invariants
- **Non-blocking coalescing queue:** Probes local System One (`POST /v1/systemone`, default `http://127.0.0.1:8080/v1/systemone`) via a single background worker keyed by SHA-1 of bounded serialized context (`<= 6,400` runes).
- **Honest states (Commandment 1):** Reports exact `scoring` / `offline` / `not_applicable` / `no_context` states with zero heuristic fallback.
- **Model selector & hot-swap:** Auto-discovers `.gguf` files in `~/.illuminate/models/` and `~/.cache/huggingface/hub/`, persists active selection in `~/.illuminate/s1-models.json`, and supports 1-click hot-swapping (`instant` when weights/port match, or `llama serve` start/restart when weights change).

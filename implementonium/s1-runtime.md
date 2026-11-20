# S1 Runtime (`backend/internal/s1/config.go`, `server.go`, `models.go`)

## Behavior & Invariants
- **Single lifecycle manager:** Starts, stops, restarts, pings, and monitors the local `llama serve` process hosting `Clef-Flash` (or any selected GGUF/HF model) with `--no-mmproj`, `-b 8192 -ub 8192`, `--sleep-idle-seconds`, and `--metrics`.
- **macOS LaunchAgent (`com.illuminate.s1-server`):** Written to `~/Library/LaunchAgents/com.illuminate.s1-server.plist` with `RunAtLoad: true` and `KeepAlive: false` so the server boots automatically without fighting manual stops from the HUD.
- **Model registry & GGUF auto-discovery:** Persists registered models in `~/.illuminate/s1-models.json` and auto-discovers `.gguf` files (excluding `mmproj-*`) in `~/.illuminate/models/` (1 level deep) and `~/.cache/huggingface/hub/models--*/snapshots/*/`.
- **Supported model sources:**
  - `local_gguf` (local `.gguf` path with optional `--lora`).
  - `hf_repo` (Hugging Face repo via `llama serve -hf`).
  - `external_http` (custom local Python/MLX or remote `/v1/systemone` server).
- **1-click hot-swapping:** Instant 0ms switch when weights, LoRA, and port are unchanged (or switching to `external_http`); managed `llama serve` reload + LaunchAgent sync when weights/LoRA/port change.
- **Live telemetry:** Reports PID, uptime, RSS, CPU%, probe ok/err counts, avg/p95/last latency, recent probe log, Prometheus `/metrics`, and `~/.illuminate/s1-server.log` tail.

## Knobs & Defaults
- Default S1 endpoint: `http://127.0.0.1:8080/v1/systemone` (override: `ILLUMINATE_S1_URL`).
- Default idle sleep: `DefaultSleepIdleSec = 60` seconds.
- `llama` binary lookup: custom path → `ILLUMINATE_LLAMA_BIN` → `/opt/homebrew/bin/llama` → `/usr/local/bin/llama`.
- Default model lookup: custom path → `ILLUMINATE_S1_MODEL` → latest `~/.cache/huggingface/hub/models--ggml-org--Clef-Flash-GGUF/snapshots/*/Clef-Flash-Q4_K_M.gguf`.
- Persisted files: `~/.illuminate/s1-models.json`, `~/.illuminate/s1-server.log`, `~/Library/LaunchAgents/com.illuminate.s1-server.plist`.

# System-2 Explainer (`backend/internal/s1/explainer.go`)

## Behavior & Invariants
- **Strict System-1 vs. System-2 separation:** System 1 (`Clef-Flash`, 0 output tokens) scores continuously; System 2 runs a generative LLM **only on demand** when the user clicks `WHY?` or runs `illuminate why`.
- **Single diagnostic question:** Answers `"why is this context incomplete for a one shot execution?"` in 3 short, distinct 1-sentence bullet points (max ~65 words total) focused on:
  1. Target files or folder structure.
  2. Scope and architectural constraints.
  3. Verification or test criteria.
- **Context & probe grounding:** Feeds the LLM the repo name, current S1 confidence, weakest signal / elevated entropy probes (`summarizeProbes`), implied objective, and a head+tail slice of `StateText` (capped at 1,800 runes: 750 head + 1,000 tail).
- **Multi-backend HTTP support:** Auto-formats payloads for Ollama `/api/chat` (default), Ollama `/api/generate`, and OpenAI-compatible `/v1/chat/completions`.
- **SHA-1 caching & honest errors (Commandment 1):** Caches answers by `SHA-1(endpoint + model + userPrompt)` unless `force: true`. If the LLM is unreachable or returns empty text, returns an explicit error—never silently falls back to another model or canned text.

## Knobs & Defaults
- Default endpoint: `http://127.0.0.1:11434/api/chat` (override: `ILLUMINATE_LLM_URL` or `hud-settings.json`).
- Default model: `deepseek-coder:latest` (override: `ILLUMINATE_LLM_MODEL` or `hud-settings.json`).
- Request timeout: `28s`; `temperature = 0.2`; Ollama `num_ctx = 1024`, `num_predict = 180`, `repeat_penalty = 1.18`, `keep_alive = 5m` (OpenAI-compat `max_tokens = 160`).
- Cache size: `maxWhyCacheEntries = 64` (FIFO eviction).

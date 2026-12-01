# S1 Runtime & Model Kwargs (`backend/internal/s1/{config,client,queue,server}.go`, `backend/internal/agents/{transcripts,scorer}.go`)

> Interactive spec & filter simulator: [s1.html](./s1.html)

## Design Principle: Hyper-Optimize for Clef-Flash
Illuminate's System 1 runtime is hyper-optimized around one model: **`Clef-Flash` (`POST /v1/systemone`)** with `output_tokens = 0` (single prefill forward pass, `-ub 8192`).

- **Zero registry bloat:** Single model (`clef-flash`), persistent HTTP keep-alive connection pooling.
- **Local or Cloud (Modal) via one env var:** Defaults to `http://127.0.0.1:8080/v1/systemone`; set `ILLUMINATE_S1_URL` to point at a remote/Modal endpoint.

## S1 Model Kwargs (`POST /v1/systemone`)
Every S1 call passes 3 top-level kwargs:
1. **`model`**: `"clef-flash"`
2. **`questions`**: `{ "godspeed": { "type": "noul", "instructions": "..." } }`
3. **`state` (`context`)**: Built by splitting raw transcript context into **Human** vs. **Agent** streams and filtering them separately *before* any budget truncation:
   - **Human Stream (Light Filter — keep majority verbatim):**
     - `H1`: Strip harness/XML wrappers (`<USER_REQUEST>`, `<ADDITIONAL_METADATA>`, `<USER_SETTINGS_CHANGE>`, `<system-reminder>`, ANSI codes).
     - `H2`: Strip CLI spinners/dividers and collapse pasted terminal logs (>= 5 lines) or copy-pasted AI slop walls (> 350 runes) into 1-line stubs while keeping the human's own words and newlines intact.
     - Retain **all** human turns `U1..Uk` (no 3-turn hard window).
   - **Agent Stream (Aggressive Filter — strip most):**
     - `A1`: Drop intermediate tool-calling narration `PLANNER_RESPONSE` steps.
     - `A2`: Drop superseded prior assistant replies; keep only the **latest** substantive plan/response — **never suppressed by `LastTurnWroteFiles`**.
     - `A3`: Strip `file://` link URL bloat (`[scorer.go](file:///...)` → `scorer.go`).
     - `A4`: Collapse fenced code blocks and ASCII box-drawing wireframes into 1-line stubs.
     - `A5`: Omit duplicate `Evaluation Focus` boilerplate, raw `Telemetry` counter spam, and redundant `Recent Actions`; keep compact `Files: read=[...] | edited=[...]` only.
   - **Overflow Safety Guard (`maxStateChars = 16000` runes, ~4k tokens):** Zero compression and zero newline flattening. For ~95% of sessions nothing is truncated; if a marathon session exceeds 16k runes, oldest human turns are dropped cleanly at turn boundaries first.

## Live Diagnostics (`GET /api/s1/debug` + HUD Telemetry Tab)
- `GET /api/s1/debug?pid=<pid>` (or `?conversation=<id>`) returns `S1ContextDebug`: exact `stateText`, `model`, `questionPrompt`, Human/Agent raw vs. kept rune counts, `truncated`, `droppedTurns`, `events` (`H1–H2`, `A1–A5`, `OVERFLOW`), and cached `pPercent` / `latencyMs` / `inputTokens`.
- Rendered directly inside the HUD **Telemetry** tab (`ui/js/stage.js`) with `context (state)`, `Filter Log`, `questions`, and `Copy Kwargs JSON`.

## Behavior & Invariants
- **Non-blocking coalescing queue:** Probes Clef-Flash via a single background worker keyed by SHA-1 of serialized context.
- **Honest states (Commandment 1):** Reports exact `scoring` / `updating` / `ready` / `offline` / `no_context` states with zero heuristic fallback.

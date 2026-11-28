# Next Steps: Rewrite the Godspeed `%` Calculation

> **Problem statement:** Asking a simple verification question (e.g. *"the goal is to implement implementonium right?"* → agent replies *"Yes + full Pre-Flight Spec"*) dropped Illuminate's Godspeed `%` from **76% → 52%** (and a follow-up question dropped it to **7%**). A sanity check or confirmation turn should **never** nerf readiness like this.

---

## 1. How the Current Calculation Works (and Why It's Overengineered)

Today, `backend/internal/agents/scorer.go` computes `P(godspeed | context)` through a fragile 5-stage pipeline:

1. **Regex + heuristic prompt compression (`buildSystemOneState`):**
   - Takes `U1` (capped at 450 runes), up to 3 middle prompts (`U2..Uk-1`, 160 runes each), and `Uk` (`Latest Instruction`, 650 runes).
   - Appends a file list (`edited=[...] | read=[...]`), the last 4 tool actions (`Recent Actions`), and a telemetry line (`turns=..., steps=..., errors=..., cache_hit=...`).
   - Previously gated `Agent Plan` behind `len(UniqueFilesWritten) == 0` (meaning **any** multi-task conversation that had edited a file earlier hid the agent's reply completely!). Even with the `!LastTurnWroteFiles` patch, it still chops the response to 650 runes.
2. **Hard truncation at `2200` runes:** Whatever overflows gets sliced off mid-sentence.
3. **Single cold stateless probe (`POST /v1/systemone`):**
   - Sends the stitched text to Clef-Flash with one binary `noul` question:
     > *"Is this context ready for Godspeed? (Godspeed = autonomous execution handoff where the user steps away...)"*
4. **Raw single-turn overwrite:**
   - The UI displays the raw probability from the latest snapshot with zero memory of prior readiness and zero distinction between *"the user is confused / changing scope"* vs. *"the user just asked a 1-line verification check and the agent confirmed it."*

### Why This Is Bad
| Failure Mode | What Actually Happens |
| :--- | :--- |
| **Recency bias on `Latest Instruction`** | Because the prompt labels the last user message `Latest Instruction (Uk):`, a 1-line confirmation question (`"the goal is X right?"`) overwrites the focal point. Clef-Flash sees a `?` in `Latest Instruction` and immediately penalizes readiness. |
| **Lossy state stitching** | Hand-crafted compression (`CompressPrompt`, `TruncateHeadTail`, 4-section template) is overengineered: it drops structure, splits user/agent turns out of chronological order, and throws away the *actual* locked plan. |
| **Stateless oscillation** | Every single turn re-scores from scratch. A session with a 100% locked spec can swing `76% → 52% → 7%` on two harmless meta-questions even though **nothing about the plan changed**. |
| **Conflating "has a question mark" with "requirements are ambiguous"** | Clef-Flash can't distinguish a *clarifying/verification check that was already answered* from an *open blocking ambiguity* when the state format puts the user's question front-and-center and buries or trims the answer. |

---

## 2. Simpler, Better Alternatives (Proposals)

### Proposal A — Score the **Plan / Spec Artifact** (Simplest & Most Stable)
Stop feeding raw chat-turn soup into Clef-Flash.
- **Input to Clef-Flash:** Only two clean blocks:
  1. **Current Objective** (rolling 1-paragraph summary or latest `/pray` Pre-Flight Spec / `implementation_plan.md`).
  2. **Open Blockers** (any unanswered question from the last turn, or `None`).
- **Why it fixes the bug:** A verification question that the agent already answered (`"Yes — here is the spec"`) leaves `Open Blockers: None` and the spec intact → score stays at **80–90%** instead of cratering.
- **LOC impact:** Deletes ~150 lines of `CompressPrompt` / `TruncateHeadTail` / `TurnDigest` string surgery.

### Proposal B — Chronological `U/A` Pair Window + Confirmation-Aware Framing
Keep raw transcript input, but stop splitting `U1`, `Recent Context`, `Latest Instruction`, and `Agent Response` into separate buckets.
- **Input to Clef-Flash:** Just the last `N` chronological `(User → Agent)` pairs (e.g., last 3 turns, ~1,800 chars total) in natural dialogue order, with a cleaner question:
  > *"Assuming the agent's latest reply stands, are the requirements and plan concrete enough for autonomous execution without further human input?"*
- **Why it fixes the bug:** Clef-Flash naturally sees `"User: the goal is implementonium right?"` immediately followed by `"Agent: Yes — [Pre-Flight Spec]"` as a **resolved confirmation**, not an open question.

### Proposal C — Separate **Plan Readiness** from **Turn Delta** (Monotonic / High-Water Mark with Decay Only on Scope Change)
- Track `P_plan` (scored on the current plan/spec) separately from `P_turn`.
- A turn only lowers `P_plan` if it introduces **new scope / unresolved blockers** — never on a verification check or diagnostic question.
- Alternatively, apply simple **asymmetric smoothing** (fast rise when spec locks in; slow decay unless the user explicitly pivots scope).

---

## 3. Recommended Direction
Start with **Proposal B** (chronological `(User → Agent)` pairs + `"Assuming the agent's latest reply stands..."` question) as the 20-line replacement for `buildSystemOneState`, and layer **Proposal A** (score the Pre-Flight Spec / `implementation_plan.md` directly when present) right on top.

### Next Action
Run `/pray` on this doc to pick **Proposal A**, **Proposal B**, or **A + B**, delete the overengineered `CompressPrompt` / `TurnDigest` scaffolding in `backend/internal/agents/`, and validate on real `agy` transcripts (including verification-question turns) via `illuminate <pid>`.

# Two-Phase Handoff: `/pray` & `/godspeed` (`skills/pray/SKILL.md`, `skills/godspeed/SKILL.md`)

## Concept
Standard `/plan` workflows often leak into premature code edits before requirements are actually locked down. Illuminate pairs two general, repo-agnostic skills into a clean **two-phase handoff**:

1. **Phase 1 — `/pray` (Pre-Godspeed Planning):**
   - **Hard guardrail:** do **not** edit source files or start building yet — read-only inspection + planning only.
   - Converge on a structured **Pre-Flight Spec** (goal, non-goals, exact files to touch, execution plan, local vs. human verification split, default assumptions).
   - Ask only high-leverage clarifying questions (3–5 max) until $P(\text{godspeed} \mid \text{context})$ is high, then emit `Status: Ready for /godspeed`.
2. **Phase 2 — `/godspeed` (Autonomous Execution Handoff):**
   - **No more questions:** Never call `ask_question` or pause for minor clarifications once invoked.
   - **Fill minor gaps sensibly:** Pick the cleanest, most reversible assumption.
   - **Execute end-to-end:** Implement, run targeted local verification checks, and fix failures before stopping.
   - **Escalate only on irreversible external/destructive actions:** Deleting repos/data, spending real money, rotating credentials, or unrequested production pushes.
   - **Leave a wake-up report:** Summarize what changed, what was checked (local vs. human), and every assumption made.

> **Note:** Both skills are general-purpose and intentionally decoupled from `yo_commandments.MD`.

## Pre-Flight Requirements by Task Type

| Task Type | What `/pray` Must Lock In Before `/godspeed` | Maturity |
| :--- | :--- | :--- |
| **Code / Implementation** | 1. Goal & finishing criteria (+ non-goals)<br>2. Exact files to touch & what changes<br>3. Ordered execution plan<br>4. **Verification split:** local automated checks vs. human checks | Live |
| **UI / Design** | Visual reference/inspiration, ASCII layout wireframe, interactive states (empty/loading/error/ready), and visual verification method | Live v1 — iterate with use |
| **Data Workflows** | Input sources & schemas, transformations, output contracts, sanity/validation invariants, and cascade dependencies | Live v1 — iterate with use |
| **Parallel / Swarm Work** | Subsystem split, file-ownership boundaries, stacked vs. parallel PR order, and agent-to-agent contract handoffs | Live v1 |

## Knobs & Defaults
- Repo sources:
  - `skills/pray/SKILL.md`
  - `skills/godspeed/SKILL.md`
- Global skill installs (synced for both `agy` and `claude`):
  - `~/.gemini/config/skills/pray/SKILL.md`, `~/.claude/skills/pray/SKILL.md`
  - `~/.gemini/config/skills/godspeed/SKILL.md`, `~/.claude/skills/godspeed/SKILL.md`

## Open Questions
1. **Illuminate CTA handshake:** Should `Status: Ready for /godspeed` in the transcript act as an explicit boost/marker for Illuminate's CTA, or should Clef-Flash remain purely semantic?
2. **UI & Data workflow iteration:** As we use `/pray` on real UI design and data-pipeline tasks, refine the per-task checklist items based on what actually prevents mid-run stalls.

// lmao ok lts go for it. two skills 

/pray and /godspeed. 




# Godspeed Skill (`skills/godspeed/SKILL.md`)

## Concept
**Godspeed** is the autonomous execution handoff: *"We have carefully crafted the plan and requirements — now execute end-to-end without stopping while I step away."*

> **Note:** Godspeed is a general execution skill and does **not** need to couple to `yo_commandments.MD`.

## Two-Phase Flow (Craft First, Execute Second)
A recurring failure mode of standard `/plan` workflows is that agents start doing real implementation work before requirements are actually locked down. Godspeed works best as a **two-phase workflow**:

1. **Phase 1 — Pre-Godspeed Planning (Working Name: `/pray` or custom plan skill):**
   - Strict rule: **do not start building yet — define requirements first.**
   - Clarify the goal, scope, plan, and verification criteria until $P(\text{godspeed} \mid \text{context})$ is high.
2. **Phase 2 — Godspeed Execution (`/godspeed`):**
   - **No more questions:** Never call `ask_question` or pause for minor clarifications once invoked.
   - **Fill minor gaps sensibly:** Pick the cleanest, most reversible assumption.
   - **Execute end-to-end:** Implement, run targeted checks, and fix failures before stopping.
   - **Escalate only on irreversible external/destructive actions:** Deleting repos/data, spending real money, rotating credentials, or unrequested production pushes.
   - **Leave a wake-up report:** Summarize what changed, what was checked, and every assumption made.

## Pre-Flight Requirements by Task Type
What needs to be defined *before* invoking `/godspeed` depends on the kind of work:

| Task Type | What Must Be Defined Before Godspeed | Maturity |
| :--- | :--- | :--- |
| **Code-Monkey / Implementation** | 1. Clear goal<br>2. Actionable plan<br>3. Exact files to touch & what to change<br>4. Verification criteria: **which parts are testable locally vs. require human input** | Well-defined |
| **UI Design** | Visual inspiration/reference, layout wireframe, interactive states, and how visual output will be verified | WIP — needs iteration |
| **Data Workflows** | Large file ingestion/processing contracts, schemas, invariants, sample validation, and cascade dependencies | WIP — needs input from data engineers |

## Knobs & Defaults
- Repo source: `skills/godspeed/SKILL.md`.
- Global skill installs: `~/.gemini/config/skills/godspeed/SKILL.md`, `~/.claude/skills/godspeed/SKILL.md`.

## Open Questions
1. **Pre-Godspeed skill name & boundary:** Should we add a companion skill (e.g., `/pray` or `/prep`) whose sole job is *"do not edit code yet; lock in the pre-flight checklist"*?
2. **UI & Data workflow checklists:** What concrete pre-flight questions should `/pray` ask for UI design tasks and data ingestion/processing workflows?
3. **Illuminate CTA handshake:** When Phase 1 completes, should the agent emit a structured marker in the transcript so Illuminate's CTA immediately flags the session as ready for `/godspeed`?
4. **Decoupling from `yo_commandments.MD`:** Should we remove the `yo_commandments.MD` reference from `skills/godspeed/SKILL.md` now so the global skill stays repo-agnostic?

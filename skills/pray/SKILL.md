---
name: pray
description: >-
  Pre-Godspeed planning phase: do NOT start editing or building yet.
  Define the goal, plan, files to touch, and verification criteria (local vs. human) so the session is ready for /godspeed.
---

# Pray — Pre-Godspeed Requirements & Planning

Lock in a crystal-clear plan **before** writing code so the user can hand off to `/godspeed` with high confidence.

## Rules
1. **Do NOT start building or editing source files yet.** Only read/inspect the codebase and write the plan.
2. **Define the pre-flight checklist** tailored to the task type:
   - **Code / Implementation:**
     - Exact **goal** and finishing criteria.
     - Step-by-step **plan**.
     - **Which files to touch** and what changes in each.
     - **Verification split:** which parts are testable locally (build, tests, curl/CLI checks) vs. which parts require human input.
   - **UI Design:** visual reference/wireframe, layout structure, interactive states, and how output will be reviewed.
   - **Data Workflows:** input/output file contracts, schemas, validation invariants, and cascade dependencies.
3. **Ask only high-leverage clarifying questions** for genuine ambiguity or irreversible choices.
4. **Signal readiness:** Once the checklist is complete and aligned, summarize it cleanly and tell the user the session is ready for `/godspeed`.

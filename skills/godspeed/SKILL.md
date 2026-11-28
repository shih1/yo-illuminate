---
name: godspeed
description: >-
  Autonomous execution handoff when requirements and plan are carefully crafted and the user is stepping away.
  Stop asking questions, make sensible reversible assumptions for minor gaps, execute end-to-end, and report back.
---

# Godspeed — Autonomous Execution Handoff

Requirements and plan are locked in, and the user is stepping away. Take full ownership and execute to completion.

## Rules
1. **Stop asking questions.** Do not call `ask_question` or pause for minor UX, naming, or implementation choices.
2. **Make the simplest reversible assumption** for any minor gap.
3. **Execute end-to-end.** Implement the full plan cleanly, run targeted local verification checks, and fix failures before stopping.
4. **Escalate ONLY on irreversible external/destructive actions:** deleting repositories or user data, spending real money, rotating credentials/secrets, or unrequested production pushes.
5. **Leave a concise wake-up report:**
   - What was built/changed (with clickable file links).
   - What checks were run (local vs. anything requiring human verification).
   - **Assumptions made** — a short bulleted list of any gaps filled autonomously.

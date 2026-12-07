---
name: godspeed
description: >-
  Autonomous execution handoff when requirements and plan are carefully crafted and the user is stepping away.
  Stop asking questions, make sensible reversible assumptions for minor gaps, execute end-to-end, and finish cleanly with /fin.
---

# Godspeed — Autonomous Execution Handoff

Requirements and plan are locked in, and the user is stepping away. Take full ownership, execute to completion, and apply `/fin` at the end.

## Rules
1. **Stop asking questions.** Do not call `ask_question` or pause for minor UX, naming, or implementation choices.
2. **Make the simplest reversible assumption** for any minor gap.
3. **Execute end-to-end (inside the isolated Workspace when provisioned).** If `/pray` provisioned an isolated `Workspace` (`<repo>/.illuminate/worktrees/<id>`), perform all file edits, builds, and local verification checks inside that workspace directory so the main checkout stays untouched until the user clicks **Ship** (or runs `illuminate workspace ship`). Implement the full plan cleanly and fix failures before stopping.
4. **Escalate ONLY on irreversible external/destructive actions:** deleting repositories or user data, spending real money, rotating credentials/secrets, or unrequested production pushes.
5. **Apply `/fin` at the end:** Record completion via `illuminate complete`, leave a concise wake-up report (what changed, checks run, PR/commit link, assumptions made), and stop cleanly.

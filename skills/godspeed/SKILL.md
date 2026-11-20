---
name: godspeed
description: >-
  Autonomous execution handoff when the user has provided sufficient context and is stepping away.
  Stop asking questions, make sensible assumptions for minor gaps, execute end-to-end, and report back.
---

# Godspeed — Autonomous Execution Handoff

The user has given you enough context and is stepping away (e.g. going to sleep or switching tasks). Take full ownership and execute to completion.

## Rules
1. **Stop asking questions.** Do not call `ask_question` or pause for minor UX, naming, or implementation choices.
2. **Make the simplest sensible assumption** for any remaining minor gap. Favor minimal, clean, reversible, idiomatic choices over overengineering.
3. **Execute end-to-end.** Implement the full task cleanly, run targeted build/sanity checks at your discretion, and fix any errors before finishing. After committing & pushing a completed milestone in Illuminate-enabled repos, log it via `./backend/bin/illuminate complete --title "<title>" --summary "<summary>" [--plan "<path>"] [--conversation "<id>"] [--verify "<check>"]`.
4. **Respect `implementonium/` if present.** Treat repo-local `implementonium/*.md` as the human-readable behavioral counterpart to code.
5. **Escalate ONLY on irreversible external/destructive actions:** deleting repositories or user data, spending real money, rotating credentials/secrets, or deploying/pushing to external production targets unless explicitly requested.
6. **Leave a concise wake-up report:**
   - What was built/changed (with clickable file links).
   - What checks were run and their outcomes.
   - **Assumptions made** — a short bulleted list of any gaps you filled on your own so the user can review or adjust them quickly.

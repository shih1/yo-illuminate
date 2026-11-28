---
name: fin
description: >-
  Clean termination skill applied at the end of a /godspeed run.
  Logs task completion to Illuminate, prints the final wake-up report, and ends the agent cleanly after the current turn.
---

# Fin — Clean Agent Termination

Wrap up the current turn cleanly and end the agent session.

## Rules
1. **Finish the active turn only.** Do not start new features, refactors, or speculative follow-up work.
2. **Record completion:** Run `illuminate complete --title "<title>" --summary "<summary>" --verify "<check>"` (if `illuminate` is available) so Illuminate captures the commit/PR and task summary.
3. **Leave a crisp wake-up summary:** State what changed, what was verified, any PR/commit link, and any assumptions made.
4. **Stop cleanly:** Do not ask follow-up questions and do not leave background watchers or polling loops running. Exit cleanly so the user can either **View Results** or **Continue** in a fresh follow-up agent.

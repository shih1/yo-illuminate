---
name: fin
description: >-
  Clean termination skill applied at the end of a /godspeed run.
  Records task completion via `illuminate complete`, arms the /fin stop hook,
  prints the final wake-up report, and fires the Illuminate Stop callback cleanly.
---

# Fin — Clean Agent Termination

Wrap up the current turn cleanly and hand control back to Illuminate.

## Rules
1. **Finish the active turn only.** Do not start new features, refactors, or speculative follow-up work.
2. **Commit isolated work (if using a Workspace) & record completion as your final tool call:**
   - If this session ran inside an isolated Illuminate Workspace (`<repo>/.illuminate/worktrees/<id>`), stage and commit your verified changes inside that worktree first (do **not** merge into `main` yourself — the user clicks **Ship** or **Discard** in the HUD).
   - Run:
     ```bash
     illuminate complete \
       --title "<short title>" \
       --summary "<what changed>" \
       --conversation "<conversation-id>" \
       --cwd "<worktreePath-or-repo>" \
       --verify "<check>"
     ```
   Passing `--conversation "<conversation-id>"` arms the bundled `illuminate-fin` lifecycle hook:
   - **`PreToolUse` stop guard:** blocks any further tool calls in this turn so the agent cannot keep looping after completion.
   - **`Stop` callback hook:** fires automatically as soon as your turn ends, updating `~/.illuminate/godspeed-runs.json` and calling `POST http://127.0.0.1:17171/api/agent/fin` so the Illuminate HUD flips to **COMPLETE**.
   - **`PreInvocation` conversation lock:** rejects any subsequent user prompts in this finished conversation (`terminationBehavior: "terminate"`) before calling the model, directing the user to start a new session or click **Continue** in Illuminate.
3. **Leave a crisp wake-up summary:** State what changed, what was verified, any PR/commit link, and any assumptions made.
4. **Stop immediately:** Call no more tools, ask no follow-up questions, and leave no background watchers or polling loops running.

# Three-Phase Lifecycle: `/pray` → `/godspeed` → `/fin` (`.agents/skills/{pray,godspeed,fin}/SKILL.md`)

## Lifecycle
Illuminate structures autonomous coding sessions into three explicit terminal-driven phases:

1. **Phase 1 — `/pray` (Pre-Godspeed Planning):**
   - **Hard guardrail:** Do **not** edit source files or start building yet — read-only inspection + planning only.
   - Invoking `/pray` activates S1 scoring in Illuminate (`inPray: true`).
   - Converge on a structured **Pre-Flight Spec** (goal, folder scope, non-goals, exact files to touch, execution plan, local vs. human verification split, default assumptions) using at most 3–5 high-leverage clarifying questions per round.
   - When $P(\text{godspeed} \mid \text{context}) \ge 75\%$, Illuminate flips the tile to `⚡ GODSPEED`.
2. **Phase 2 — `/godspeed` (Autonomous Execution Handoff):**
   - Invoked by the user in their terminal once ready to step away.
   - **No more questions:** Make sensible, reversible assumptions for minor gaps; execute end-to-end and run local verification checks.
   - Escalate only on irreversible external/destructive actions (deleting repos/data, spending real money, rotating credentials, unrequested production pushes).
3. **Phase 3 — `/fin` (Clean Termination & Handoff):**
   - Records completion via `illuminate complete --title ... --summary ... --conversation <id> --verify ...`.
   - Arms the `illuminate` agy hook plugin (`.agents/plugins/illuminate/hooks.json`):
     - **`PreToolUse`:** blocks further tool calls in the finished turn.
     - **`Stop`:** updates `~/.illuminate/godspeed-runs.json` and notifies `POST /api/agent/fin` so the HUD flips to `✓ FIN`.
     - **`PreInvocation`:** locks the finished conversation so follow-up prompts direct the user to start a fresh session (using the HUD's **Session Handoff Copy** button).

## Installation & Paths
- Repo sources: `.agents/skills/{pray,godspeed,fin}/SKILL.md` and `.agents/plugins/illuminate/{plugin.json,hooks.json}`
- Installed via `make install` into `~/.gemini/config/skills/{pray,godspeed,fin}` and `~/.gemini/config/plugins/illuminate`.

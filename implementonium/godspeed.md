# Godspeed Skill (`skills/godspeed/SKILL.md`)

## Behavior & Invariants
**Godspeed** is the autonomous execution handoff: *"I've given you enough context and I'm stepping away. Do not ask me any more questions — make sensible assumptions for minor gaps and ship end-to-end."*

1. **No more questions:** Never call `ask_question` or pause for minor clarifications once invoked.
2. **Fill minor gaps sensibly:** Pick the simplest, cleanest, most reversible assumption aligned with `yo_commandments.MD`.
3. **Execute end-to-end:** Implement, run targeted checks at your discretion, and fix failures before stopping.
4. **Escalate only on irreversible external/destructive actions:** Deleting repos/data, spending real money, rotating credentials, or unrequested production pushes.
5. **Leave a wake-up report:** Summarize what changed, what was checked, and every assumption made.

## Knobs & Defaults
- Repo source: `skills/godspeed/SKILL.md`.
- Global skill installs: `~/.gemini/config/skills/godspeed/SKILL.md`, `~/.claude/skills/godspeed/SKILL.md`.

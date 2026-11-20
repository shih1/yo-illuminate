# Godspeed Skill (`skills/godspeed/SKILL.md`)

## Contract
**Godspeed** is the autonomous execution handoff: *"I've given you enough context and I'm stepping away. Do not ask me any more questions — make sensible assumptions for minor gaps and ship end-to-end."*

1. **No more questions.** Do not call `ask_question` or pause for minor clarifications.
2. **Fill minor gaps sensibly.** Pick the simplest, cleanest, most reversible assumption.
3. **Execute end-to-end.** Implement, run targeted checks at your discretion, and fix failures before stopping.
4. **Escalate only on irreversible external/destructive actions** (deleting repos/data, spending real money, rotating credentials, pushing to production if unrequested).
5. **Leave a wake-up report:** What changed, what was checked, and an explicit list of assumptions made.

# yo_commandments.MD

Non-negotiable engineering commandments for `yo-illuminate` (**Illuminate**). Every human and agent working in this repository must follow these without exception.

---

## Commandment 1 — Simplicity Is Non-Negotiable

- **Keep it simple.** Favor the smallest, clearest, most direct design that solves the real problem.
- **Overengineering is not acceptable.** Do not add silent fallbacks, speculative toggles, phantom entries, or fake data to mask empty or missing states.
- **One source of truth.** If `AGENTS (PS)` represents running processes from `ps aux`, show **only** running processes from `ps aux`. If none are running, show an empty list—never backfill closed or historical files to make the UI look busy.
- **Delete, don't gate.** When a fallback or unnecessary feature is wrong, remove it outright instead of burying it behind a settings flag.

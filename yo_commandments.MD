# yo_commandments.MD

Non-negotiable engineering commandments for `yo-illuminate` (**Illuminate**). Every human and agent working in this repository must follow these without exception.

---

## Commandment 1 — Simplicity Is Non-Negotiable

- **Keep it simple.** Favor the smallest, clearest, most direct design that solves the real problem.
- **Overengineering is not acceptable.** Do not add silent fallbacks, speculative toggles, phantom entries, or fake data to mask empty or missing states.
- **One source of truth.**
  - `AGENTS (PS)` represents running processes from `ps aux` — show **only** running processes from `ps aux`. If none are running, show an empty list. Never backfill closed or historical transcripts to make the UI look busy.
  - When a local S1 or LLM model is probing, unreachable, or has no context, report that exact state (`probing…`, `s1 offline`, `no context`, or the explicit error) — never silently fall back to heuristic scores or alternate models.
  - Keep one canonical implementation in the typed Go backend (`backend/`); never maintain duplicate backend logic across languages.
- **Delete, don't gate.** When a fallback or unnecessary feature is wrong, remove it outright instead of burying it behind a settings flag.

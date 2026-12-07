---
name: pray
description: >-
  Pre-Godspeed planning phase: do NOT edit source files or start building yet.
  Inspect the codebase, ask only high-leverage clarifying questions, and lock in a complete
  Pre-Flight Spec (goal, files to touch, execution plan, local vs. human verification)
  so the session is ready for /godspeed.
---

# Pray — Pre-Godspeed Requirements & Planning

Lock in a crystal-clear **Pre-Flight Spec** *before* writing code so the user can hand off to `/godspeed` and step away with high confidence.

## Hard Guardrails
1. **Do NOT build or edit source files yet.**
   - Allowed: read-only codebase inspection (`read_file`, search, `git status`/`git diff`/`git log`), provisioning an isolated task workspace via `illuminate workspace create`, asking clarifying questions, and writing a plan document/artifact.
   - Forbidden: editing or creating source files, running builds/migrations/commits, or "getting a head start" on implementation.
2. **Stay concise and high-signal.** No filler prose. Every line should raise $P(\text{godspeed} \mid \text{context})$.
3. **Ask only high-leverage questions.**
   - Do not ask about minor naming, formatting, or easily reversible details — list those as default assumptions instead.
   - Ask *only* about genuine product ambiguity, architectural forks, or irreversible choices (at most 3–5 crisp questions per round).

## Workflow
1. **Provision isolated workspace (when in a git repo):** Run:
   ```bash
   illuminate workspace create --conversation "<conversation-id>" --slug "<short-task-slug>"
   ```
   This idempotently creates an isolated worktree inside `<repo>/.illuminate/worktrees/<id>` (leaving the user's main checkout clean and abstracting away git branches/worktrees). Record the returned `worktreePath` as `Workspace` in the Pre-Flight Spec. Do **not** edit any files inside it during `/pray`.
2. **Inspect first:** Read the relevant files in the codebase so your plan cites real paths, symbols, and constraints rather than guesses.
3. **Detect the task type** and cover its required checklist items:
   - **Code / Implementation:** exact goal & finishing criteria, **Workspace** (the isolated `worktreePath` returned above), **Folder Scope** (the primary folder(s) where the bulk of the change should live — ask the user to confirm if ambiguous), non-goals, exact files to touch + what changes in each, ordered steps, and **Verification Split** (local automated checks vs. human-only checks).
   - **UI / Design:** visual reference/inspiration, ASCII layout wireframe, key interactive states (empty/loading/error/ready), and how visual output will be verified.
   - **Data / Analysis Workflows:** input files/sources & schemas, transformation logic, output contracts, sanity/validation invariants, and cascade dependencies.
   - **Parallel / Swarm Work:** subsystem split, file-ownership boundaries, dependency order (stacked vs. parallel PRs), and agent-to-agent contract handoffs.
4. **Resolve blockers:** If any blocking ambiguity remains, present your draft Pre-Flight Spec with a short **Open Questions** section and **stop** — wait for the user's answers before locking the plan.
5. **Lock & signal readiness:** Once all blocking questions are answered, output the finalized **Pre-Flight Spec** using the template below and stop so the user can invoke `/godspeed`.

## Pre-Flight Spec Template

```markdown
## Pre-Flight Spec

**Goal:** <1-2 sentences defining exact outcome and finishing criteria>
**Workspace:** `<worktreePath>` *(isolated via `illuminate workspace create`; main checkout stays untouched until Ship)*
**Folder Scope:** `<folder1/>, <folder2/>`
**Non-Goals:** <what is explicitly out of scope>

### Files to Touch
- `path/to/file.ext` — <exact change>

### Execution Plan
1. <concrete step>
2. <concrete step>

### Verification Split
- **Local (agent runs autonomously):** `<test/build/lint/curl commands>`
- **Human (requires user eyeball/action):** <e.g., visual UI check, restart app, external deploy>

### Default Assumptions
- <minor reversible choice already decided>

---
**Status:** Ready for `/godspeed` — invoke `/godspeed` when you want me to execute end-to-end.
```

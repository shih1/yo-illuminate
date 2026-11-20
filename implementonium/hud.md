# HUD (`app/ui/js/meters.js`, `app/ui/js/stage.js`, `app/ui/styles/stage.css`)

## Continuous Confidence Spectrum
- Composite confidence uses a smooth **HSL color ramp** directly from `P%` (`hue = P * 1.25`: `0% = red` → `50% = amber` → `100% = green`) — no discrete pass/fail gate or callout pill.
- The `.callout-pill` is removed from agent panes for simplicity.

## Confidence-vs-Context Monitor + Components Below
- Each live CLI agent pane shows an always-visible **Confidence vs. Context** inline SVG curve (`Y = P%`, `X = context tokens` growth, with current `%`, delta from previous point, and latest token count).
- Directly below the composite curve, all **8 probe components** (`GOAL`, `PLAN`, `VRFY`, `CTX` ↑ and `AMBG`, `MISS`, `CNFL`, `GUES` ↓) are displayed as compact bars with their raw `%` values so you can see exactly which dimensions are pulling the geometric mean up or down.

## 2-Pass PID-to-Transcript Matching (`backend/internal/agents/scorer.go`)
- **Pass 1:** Match every live CLI process whose `RepoFromCWD` exactly matches an unclaimed transcript's `Repo`.
- **Pass 2:** Assign remaining unclaimed transcripts to remaining processes (so an agent running in `~` never steals another agent's repo-matched transcript).

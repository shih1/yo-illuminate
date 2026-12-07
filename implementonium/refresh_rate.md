# Refresh Rate & Update Architecture

Behavioral contract for Illuminate's **3 refresh systems** (Deterministic, S1, and S2), deterministic phase detection, out-of-date visual signaling, and manual refresh controls.

---

## 1. The 3 Refresh Systems

| System | Cadence | What It Refreshes | AI / Cost |
| :--- | :--- | :--- | :--- |
| **1a. Deterministic — Fast** | **500ms** poll (or right-click `ILLUMINATE`) | Live transcript `stat` + cached JSONL parse, **`PRAY` / `GODSPEED` / `FIN` phase**, `lastActiveMs`, trace turns (reloaded immediately when `lastActiveMs` advances), `completedTasks`/`godspeedRuns`, and `isOutOfDate` flag | Zero AI, `<5ms` |
| **1b. Deterministic — Slow** | **5s** background sweep (or left-click `ILLUMINATE`) | `ps aux` + `lsof` PID-to-conversation binding, transcript directory scan (`DiscoverAllTranscripts`), `git` worktree diff stats (`workspaces.json`), `gh pr view` / `git rev-parse` result URLs, and local S1 server process check | Zero AI, cached off `/api/state` hot path |
| **2. S1 Refresh** | Async on transcript state-hash change during active `PRAY` (or left-click `ILLUMINATE`) | Local Clef-Flash Stage 1 per-turn load-bearing filter + Stage 2 `P(godspeed)` `%` score | Local neural (`output_tokens = 0`) |
| **3. S2 Refresh** | **60s** periodic during active `PRAY` or manual `Ask S2 Agent` | Isolated `agy` System-2 diagnosis (*"Why isn't the pray bar higher?"*) in Telemetry | Full LLM agent |

---

## 2. Deterministic Phase Detection (Zero AI)

The 3 sidebar states (**`◌ PRAY`**, **`⚡ GODSPEED`**, **`✓ FIN`**) are determined strictly from transcript events and completion records — **never** by the S1 AI score:

- **`◌ PRAY`**: User invoked `/pray` (or agent read `skills/pray/SKILL.md`).
- **`⚡ GODSPEED`**: User invoked `/godspeed` (or agent read `skills/godspeed/SKILL.md`). Never requires S1 `>= 75%` and never flips back to `PRAY` mid-run if S1 fluctuates.
- **`✓ FIN`**: User invoked `/fin`, agent read `skills/fin/SKILL.md`, or `illuminate complete` / `/fin` Stop hook fired.
- **Phase reset**: Invoking `/pray` again in a later turn of the same session resets phase cleanly back to `PRAY`.

---

## 3. Separate `isOutOfDate` Detector (Faded Grey, Strictly 3 States)

Illuminate keeps **strictly 3 phase states** (no 4th "pending" state). Out-of-date detection is an orthogonal per-agent boolean (`isOutOfDate`):

- **Trigger**: Active `PRAY` (`inPray && !inGodspeed && !isCompleted`) with context where:
  1. Stage 1 per-turn filters are still pending (`PendingFilterCount > 0`), **or**
  2. Stage 2 S1 status is `"updating"` or `"scoring"` (transcript state hash changed since last evaluation), **or**
  3. S1 server is `"offline"` and the transcript was modified after the last evaluation.
- **Visual treatment**: When `isOutOfDate` is `true` on a `PRAY` tile, the tile keeps its `◌ PRAY` label but renders in **faded grey** (muted border, background, VU bar, and `%`) instead of purple. The moment S1 catches up, `isOutOfDate` clears and the tile snaps back to monochrome purple.

---

## 4. Manual Refresh Controls (`ILLUMINATE` Brand Button)

- **Left-click `ILLUMINATE`** → `POST /api/refresh?mode=full` *(full update)*:
  - Runs an immediate synchronous **Deterministic Slow** sweep (`ps`/`lsof`/dirs/workspaces/URLs), clears the **S1** cache to re-score active `PRAY` agents, and forces immediate UI reload of trace, S1 diagnostics, and S2 status.
- **Right-click `ILLUMINATE`** → `POST /api/refresh?mode=fast` *(fast deterministic update only)*:
  - Immediately re-reads live transcripts, updates `PRAY`/`GODSPEED`/`FIN` phases, and reloads the active trace **without** clearing S1 cache or running slow `lsof`/`git`/`gh` sweeps.
- `POST /api/s1/refresh` remains supported as an alias to `mode=full`.

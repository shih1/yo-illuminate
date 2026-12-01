# Illuminate UX Specification (`ux.md`)

Canonical visual and interaction definition for the Illuminate macOS HUD (`ui/`). Designed and prototyped in `~/yo-figma`.

> **Visual HTML Spec:** Open [`ux.html`](ux.html) in a browser to view this spec with full-width interactive slides and theme toggle.

---

## 1. Core Philosophy — Passive Monitor Only
- **Monitor-only HUD (Oura-ring model):** Illuminate observes live agents and communicates readiness at a glance.
- **Zero action buttons on agent tiles:** Do **not** render `⚡ Godspeed`, `View Results`, or `Continue` buttons on tiles. The user decides when to instruct the agent to go `/godspeed` directly in their terminal.
- **Commandment 1 invariant:** `AGENTS (PS)` shows only live running processes from `ps aux`. If none are running, show a quiet empty state — never backfill closed sessions or synthetic scores.

---

## 2. Three-Word Lifecycle — Cohesive Purple Theme + Shape Language
Instead of competing traffic-light colors, Illuminate uses **one cohesive white → neon purple palette** and differentiates the three states through **shape, border geometry, height, and elevation**:

| State | Shape & Geometry | Purple Palette Treatment |
| :--- | :--- | :--- |
| **`PRAY`** | **Dashed blueprint rectangle** (`border: 2px dashed`, crisp `6px` corners, flat / zero glow) | Gradually washes from **crisp white (`0%`) → soft lavender (`#ede9fe`)** as $P(\text{godspeed} \mid \text{context})$ increases. |
| **`GODSPEED`** | **Tall, elevated pill-capsule** (`28px` radius on stage / `24px` in sidebar, bold solid border + glow halo) | **Full electric neon purple** (`#4c1d95 → #7c3aed → #c026d3`), crisp white text, and animated vertical VU meter on the left tile. |
| **`FIN`** | **Compact sealed archival bar** (shorter height, sharp `4px` corners, `3px double` border + solid left stamp stripe) | **Muted plum-lavender** (`#e8e3f3` in Light Grey, `#201c2a` in Dark Grey) so completed runs visually settle and never compete with `GODSPEED`. |

---

## 3. Layout & Information Hierarchy (No Split-Screen)
```text
┌───────────────────────────────────────────────────────────────────────────┐
│ ILLUMINATE                                                    [☾ Dark]    │
├──────────────────────┬────────────────────────────────────────────────────┤
│ ┌──────────────────┐ │  ┌──────────────────────────────────────────────┐  │
│ │ ┃ api-refactor   │ │  │ ┃         api-refactor          ⚡ GODSPEED │  │
│ │ ┃ ⚡ GODSPEED    │ │  │ ┃         1-line goal summary               │  │
│ └──────────────────┘ │  └──────────────────────────────────────────────┘  │
│ ┌──────────────────┐ │  ┌──────────────────────────────────────────────┐  │
│ │ ╻ ui-polish      │ │  │ ╻         ui-polish                   PRAY  │  │
│ │ ┃ PRAY           │ │  │ ┃         1-line goal summary               │  │
│ └──────────────────┘ │  └──────────────────────────────────────────────┘  │
│ ┌──────────────────┐ │  ┌──────────────────────────────────────────────┐  │
│ │   data-ingest    │ │  │           data-ingest                 PRAY  │  │
│ │ ╻ PRAY           │ │  │ ╻         1-line goal summary               │  │
│ └──────────────────┘ │  └──────────────────────────────────────────────┘  │
└──────────────────────┴────────────────────────────────────────────────────┘
```

- **Topbar:** Minimal — `ILLUMINATE` wordmark on the left, **Light Grey / Dark Grey mode toggle** on the right.
- **Left Panel (Agent Tiles):** Repeats the core state shape + purple intensity in compact form — every agent tile on the left has:
  1. Its own **vertical VU meter**
  2. The **state shape & purple treatment** (dashed blueprint `PRAY`, glowing neon capsule `GODSPEED`, compact sealed bar `FIN`)
  3. Agent label + state (`PRAY` / `GODSPEED` / `FIN`)
- **Right Stage (All Agents List):** Single clean vertical stack to view all live agents at once. **No split-screen multi-pane grid.**
- **No noisy micro-telemetry** on the primary tile (no token counts, file counts, error counts, or raw commands cluttering the scan line — keep just agent name + 1-line goal + state).

---

## 4. Vertical VU Meter Rules (Left Panel Only — Zero Duplication)
1. **Left-panel tiles ONLY:** Each agent tile in the left sidebar carries a compact **vertical VU meter** (smoothly animating upward during `GODSPEED`).
2. **Clean right stage:** Right-stage tiles carry the full **purple theme + state shape** without duplicating the VU bar widget.
3. **Percentages hidden by default:** Zero `%` numbers are shown anywhere until requested.
4. **Double-click VU meter to peek `%`:** Double-clicking any vertical VU meter reveals a compact `%` pill (e.g. `92%`); clicking away or double-clicking again hides it.

---

## 5. Double-Click Detailed View (`Trace` & `History`)
- **`Trace` and `History` do not exist in top-level navigation.**
- **Double-clicking any agent tile on the left panel** opens a **Detailed View** menu (`Trace` | `History`):
  - **Trace:** Local Braintrust-style turn stepper (`T1..Tn`, tool spans, user/assistant output).
  - **History:** Per-conversation completed tasks and `implementation_plan.md` viewer.

---

## 6. Themes (Stock Light Grey + Dark Grey Toggle)
- **Stock Light Grey (Default):**
  - App background: `#f2f2f5` · Sidebar: `#e9e9ee` · Topbar: `#f8f8fa`
- **Dark Grey Mode (Toggleable in Topbar):**
  - App background: `#16161a` · Sidebar: `#1c1c21` · Topbar: `#1e1e24`
- **Cohesive Purple + Shape Hierarchy (both themes):**
  - **`PRAY`:** Dashed sharp rectangle (`6px` radius), white → soft lavender wash
  - **`GODSPEED`:** Tall elevated pill-capsule (`28px` radius), full electric neon purple (`#4c1d95 → #7c3aed → #c026d3`)
  - **`FIN`:** Compact double-bordered bar (`4px` radius + solid left stripe), muted plum-lavender

---

## 7. Wireframes (from `~/yo-figma`)

### Slide 1 — `PRAY` (Dashed Blueprint)
*Dashed rectangular blueprint (sharp `6px` corners, flat white → soft lavender wash as `%` climbs, zero glow).*

![1. PRAY (Dashed Blueprint)](wireframes/slide-pray.svg)

### Slide 2 — `GODSPEED` (Neon Capsule)
*All 3 shapes side-by-side in Stock Light Grey: `GODSPEED` (tall glowing pill-capsule), `PRAY` (dashed blueprint), `FIN` (compact sealed archival bar).*

![2. GODSPEED (Neon Capsule)](wireframes/slide-godspeed.svg)

### Slide 3 — `FIN` (Sealed Bars)
*Compact, sealed, double-bordered archival bars (`82px` tall, sharp `4px` corners, solid purple left stamp stripe) that settle quietly beneath active `GODSPEED` capsules.*

![3. FIN (Sealed Bars)](wireframes/slide-fin.svg)

### Slide 4 — Dark Grey Mode (All 3 Shapes + 2x-Click VU `%` Peek)
*Dark Grey mode (`#16161a`) with all 3 purple shapes and the double-click VU `%` peek pill (`92%`).*

![4. Dark Grey (All 3 Shapes)](wireframes/slide-dark.svg)

### Slide 5 — 2x-Click Detailed View (`Trace` & `History`)
*Double-clicking any left-panel row opens the Detailed View (`Trace` | `History`) without cluttering top-level navigation.*

![5. 2x-Click Details](wireframes/slide-details.svg)

---

## 8. Visual Prototyping Companion
- Interactive PowerPoint-style mockups live outside this repo in **`~/yo-figma`** (`cd ~/yo-figma && make start` → `http://127.0.0.1:17172`).
- Update `~/yo-figma` and `ux.md` / `ux.html` first whenever iterating on layout, color ramps, or interaction rules before editing `ui/`.

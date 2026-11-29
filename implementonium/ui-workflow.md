# UI Workflow — `~/yo-figma` (Figma-at-Home)

Illuminate keeps visual prototyping out of this repo in a standalone PowerPoint-style local studio at **`~/yo-figma`**.

## Core Loop

1. **Launch `yo-figma`:**
   ```bash
   cd ~/yo-figma && make start
   ```
   Opens `http://127.0.0.1:17172` and mounts `~/yo-illuminate/ui` read-only at `/ui/`. The live HUD daemon on `:17171` stays 100% untouched per [yo_commandments.MD](../yo_commandments.MD).

2. **Sketch & Iterate Like PowerPoint:**
   - **Left Filmstrip:** Organize states as slides (starter deck pre-loads `1. PRAY State`, `2. GODSPEED State`, `3. Double-Click Details`, `4. Current Live UI`).
   - **Direct Manipulation:** Insert Text/Box/Pill/Arrow/HUD Frame, drag with snap guides, 8-handle resize, double-click inline text edit, Speaker Notes, and fullscreen **Present ▶**.
   - **Live CSS Tokens:** Tweak `--bg`, `--sidebar-bg`, `--card-bg`, `--ink`, `--plot-bg` live against Slide 4's mounted `ui/`.

3. **Handoff to `/pray` → `/godspeed`:**
   - Save decks to `~/yo-figma/decks/<name>.json`.
   - Click **Copy Spec** (Markdown slide summary) and/or **Copy CSS** (changed `:root` tokens) and paste into `/pray` in `~/yo-illuminate`.

4. **Verify Visually:**
   - Check the updated `ui/` in `~/yo-figma` Slide 4 and in `make start` (`mac/illuminate-hud`).

(() => {
  const HUD = window.HUD;
  const { els, state, esc, agentPhase, agentDisplayName, showToast } = HUD;

  let lastSidebarSig = '';
  let bound = false;
  let lastTileClick = { id: null, ts: 0 };
  let lastVuClick = { id: null, ts: 0 };

  async function focusAgentTerminal(agent) {
    if (!agent) return;
    const name = agentDisplayName(agent);
    const payload = {
      pid: agent.pid || 0,
      tty: agent.tty || '',
      cwd: agent.cwdFull || '',
    };
    try {
      const resp = await fetch('/api/agent/focus', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      });
      const res = await resp.json().catch(() => ({}));
      if (resp.ok && res.ok) {
        const suffix = res.via ? `via ${res.via}` : agent.pid ? `pid:${agent.pid}` : 'terminal';
        showToast(`↗ Focused ${name} (${suffix})`);
      } else {
        showToast(`↗ Focus failed: ${res.error || 'no matching terminal'}`);
      }
    } catch (err) {
      showToast(`↗ Focus failed: ${err.message || String(err)}`);
    }
  }

  function bindEventsOnce() {
    if (bound || !els.agentList) return;
    bound = true;

    // Right-click on any left-panel tile -> instant Focus Terminal deeplink (no context menu).
    els.agentList.addEventListener('contextmenu', (e) => {
      const tile = e.target.closest('[data-tile]');
      if (!tile) return;
      e.preventDefault();
      const id = tile.dataset.tile;
      const agent = (state.latestPayload.agents || []).find((a) => a.id === id);
      focusAgentTerminal(agent);
    });

    // Delegated timestamp click handler so innerHTML re-renders never drop double-clicks.
    els.agentList.addEventListener('click', (e) => {
      const vu = e.target.closest('[data-vu]');
      if (vu) {
        e.stopPropagation();
        const id = vu.dataset.vu;
        const now = Date.now();
        if (lastVuClick.id === id && now - lastVuClick.ts < 420) {
          lastVuClick = { id: null, ts: 0 };
          state.peekedId = state.peekedId === id ? null : id;
          HUD.renderSidebar(true);
        } else {
          lastVuClick = { id, ts: now };
        }
        return;
      }

      const tile = e.target.closest('[data-tile]');
      if (!tile) return;
      e.stopPropagation();
      const id = tile.dataset.tile;
      const now = Date.now();
      const isDbl = lastTileClick.id === id && now - lastTileClick.ts < 420;
      const agentChanged = state.selectedId !== id;
      const clickedAgent = (state.latestPayload.agents || []).find((a) => a.id === id);
      const phase = agentPhase(clickedAgent);
      state.selectedId = id;

      if (isDbl) {
        lastTileClick = { id: null, ts: 0 };
        state.activeTab = 'telemetry';
      } else {
        lastTileClick = { id, ts: now };
        state.activeTab = phase === 'fin' ? 'fin' : 'trace';
      }

      if (agentChanged) {
        state.trace.selectedSpanIdx = 0;
        state.trace.godspeedSpanIdx = 0;
        HUD.loadTraceForSelected(true);
      }
      HUD.renderAll(true);
    });
  }

  function renderSidebar(force = false) {
    bindEventsOnce();
    if (!els.agentList) return;

    const agents = state.latestPayload.agents || [];
    const sig = JSON.stringify({
      theme: state.theme,
      selectedId: state.selectedId,
      peekedId: state.peekedId,
      agents: agents.map((a) => [a.id, a.conversationId || '', agentDisplayName(a), agentPhase(a), a.pPercent]),
    });
    if (!force && sig === lastSidebarSig) return;
    lastSidebarSig = sig;

    if (agents.length === 0) {
      els.agentList.innerHTML = '<div class="hud-empty">no live agents</div>';
      return;
    }

    els.agentList.innerHTML = agents
      .map((a) => {
        const phase = agentPhase(a);
        const isSel = state.selectedId === a.id;
        const isPeek = state.peekedId === a.id;
        const styleAttr = phase === 'pray' ? `style="${HUD.prayStyle(a.pPercent, state.theme)}"` : '';
        const name = agentDisplayName(a);
        const label = HUD.stateLabel(phase);
        const stateHtml = label ? `<div class="hud-side-state">${label}</div>` : '';

        return `
          <div class="hud-side-tile st-${phase} ${isSel ? 'is-selected' : ''}" data-tile="${esc(a.id)}" ${styleAttr} title="Click: Trace · Double-click: Telemetry · Right-click: Focus terminal">
            ${HUD.renderSidebarVU(a, phase, isPeek)}
            <div class="hud-side-meta">
              <div class="hud-side-name">${esc(name)}</div>
              ${stateHtml}
            </div>
          </div>
        `;
      })
      .join('');
  }

  HUD.renderSidebar = renderSidebar;
})();

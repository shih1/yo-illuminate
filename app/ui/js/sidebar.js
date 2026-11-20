(() => {
  const HUD = window.HUD;
  const { els, PRESET_VIEWS, state, esc, formatTokens } = HUD;

  let lastSidebarSig = '';

  function renderSidebar(force = false) {
    const agents = state.latestPayload.agents || [];
    const completedCount = (state.latestPayload.completedTasks || []).length;

    const sig = JSON.stringify({
      sel: state.selection,
      completedCount,
      agents: agents.map((a) => [a.id, a.sidebarLabel, a.repo, a.contextTokens, a.pPercent, a.tone, a.s1Status]),
    });
    if (!force && sig === lastSidebarSig) return;
    lastSidebarSig = sig;

    if (agents.length === 0) {
      els.agentList.innerHTML = '<div class="empty-views">No live agents detected.</div>';
    } else {
      els.agentList.innerHTML = agents
        .map((a) => {
          const isSelected = state.selection.type === 'agent' && state.selection.id === a.id;
          const ctxChip = a.contextTokens ? ` · ${formatTokens(a.contextTokens)} ctx` : '';
          const badgeText =
            a.pPercent !== null && a.pPercent !== undefined
              ? `${a.pPercent}%`
              : a.s1Status === 'scoring'
                ? '…'
                : '—';
          return `
            <div class="side-item ${isSelected ? 'active' : ''}" data-agent-id="${esc(a.id)}">
              <div class="side-item-main">
                <div class="side-item-top">
                  <span class="status-dot ${a.isLive ? 'live' : ''}"></span>
                  <span class="side-title">${esc(a.sidebarLabel)}</span>
                </div>
                <span class="side-sub">${esc(a.repo)}${ctxChip}</span>
              </div>
              <span class="side-pct tone-${esc(a.tone)}">${badgeText}</span>
            </div>
          `;
        })
        .join('');
    }

    els.agentList.querySelectorAll('.side-item').forEach((el) => {
      el.addEventListener('click', () => {
        state.selection = { type: 'agent', id: el.dataset.agentId };
        HUD.renderAll(true);
      });
    });

    els.viewList.innerHTML = PRESET_VIEWS.map((p) => {
      const isSelected = state.selection.type === 'view' && state.selection.id === p.id;
      const count = p.id === 'preset:completed' ? completedCount : agents.length;
      const icon = p.id === 'preset:completed' ? '✓' : '⊞';
      return `
        <div class="side-item ${isSelected ? 'active' : ''}" data-view-id="${esc(p.id)}">
          <div class="side-item-main">
            <div class="side-item-top">
              <span class="side-title">${icon} ${esc(p.name)}</span>
            </div>
            <span class="side-sub">${esc(p.sub)}</span>
          </div>
          <span class="side-pct tone-good">${count}</span>
        </div>
      `;
    }).join('');

    els.viewList.querySelectorAll('.side-item').forEach((el) => {
      el.addEventListener('click', () => {
        state.selection = { type: 'view', id: el.dataset.viewId };
        HUD.renderAll(true);
      });
    });
  }

  HUD.renderSidebar = renderSidebar;
})();

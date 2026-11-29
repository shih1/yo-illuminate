(() => {
  const HUD = window.HUD;
  const { els, PRESET_VIEWS, state, esc } = HUD;

  let lastSidebarSig = '';

  function renderSidebar(force = false) {
    const agents = state.latestPayload.agents || [];
    const completedCount = (state.latestPayload.completedTasks || []).length;

    const sig = JSON.stringify({
      sel: state.selection,
      completedCount,
      agents: agents.map((a) => [a.id, a.sidebarLabel, a.repo, a.pPercent, a.s1Status, a.ctaReady, a.isCompleted]),
    });
    if (!force && sig === lastSidebarSig) return;
    lastSidebarSig = sig;

    const anyReady = agents.some((a) => a.ctaReady && !a.isCompleted);
    const sidebarEl = els.agentList && els.agentList.closest('.sidebar');
    if (sidebarEl) {
      sidebarEl.classList.toggle('sidebar-cta-ready', anyReady);
    }

    els.viewList.innerHTML = PRESET_VIEWS.map((p) => {
      const isSelected = state.selection.type === 'view' && state.selection.id === p.id;
      const count = p.id === 'preset:completed' ? completedCount : agents.length;
      return `
        <div class="side-item ${isSelected ? 'active' : ''}" data-view-id="${esc(p.id)}">
          <span class="side-title">${esc(p.name)}</span>
          <span class="side-count">${count}</span>
        </div>
      `;
    }).join('');

    els.viewList.querySelectorAll('.side-item').forEach((el) => {
      el.addEventListener('click', () => {
        state.selection = { type: 'view', id: el.dataset.viewId };
        HUD.renderAll(true);
      });
    });

    if (agents.length === 0) {
      els.agentList.innerHTML = '<div class="empty-note">No live agents.</div>';
    } else {
      els.agentList.innerHTML = agents
        .map((a) => {
          const isSelected = state.selection.type === 'agent' && state.selection.id === a.id;
          const hasScore = a.pPercent !== null && a.pPercent !== undefined;
          const badgeText = a.isCompleted ? 'DONE' : hasScore ? `${a.pPercent}%` : a.s1Status === 'scoring' ? '…' : '—';
          const badgeStyle = a.isCompleted
            ? 'style="color:#0369a1;font-weight:700"'
            : hasScore
              ? `style="color:${HUD.spectrumColor(a.pPercent)}"`
              : '';
          const ctaCls = a.isCompleted ? 'is-completed' : a.ctaReady ? 'cta-ready' : '';
          const subPrefix = a.isCompleted ? 'COMPLETE · ' : a.ctaReady ? 'READY · ' : '';
          const dotCls = a.isCompleted ? 'done' : a.ctaReady ? 'cta' : a.isLive ? 'live' : '';
          return `
            <div class="side-item ${isSelected ? 'active' : ''} ${ctaCls}" data-agent-id="${esc(a.id)}">
              <div class="side-item-main">
                <div class="side-item-top">
                  <span class="status-dot ${dotCls}"></span>
                  <span class="side-title">${esc(a.sidebarLabel)}</span>
                </div>
                <span class="side-sub">${subPrefix}${esc(a.repo)}</span>
              </div>
              <span class="side-count" ${badgeStyle}>${badgeText}</span>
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
  }

  HUD.renderSidebar = renderSidebar;
})();

(() => {
  const HUD = window.HUD;
  const { els, PRESET_VIEWS, state, esc, formatTokens } = HUD;

  let lastSidebarSig = '';

  function renderSidebar(force = false) {
    const agents = HUD.getFilteredSortedAgents();
    const activeIds = new Set(HUD.getActiveAgents().map((a) => a.id));

    const completedCount = (state.latestPayload.completedTasks || []).length;

    const sig = JSON.stringify({
      sel: state.selection,
      f: state.filterText,
      completedCount,
      views: state.customViews.map((v) => `${v.id}:${v.name}:${v.agentIds.join(',')}`),
      agents: agents.map((a) => [a.id, a.sidebarLabel, a.repo, a.contextTokens, a.pPercent, a.tone, a.s1Status]),
    });
    if (!force && sig === lastSidebarSig) return;
    lastSidebarSig = sig;

    if (agents.length === 0) {
      els.agentList.innerHTML = `<div class="empty-views">${
        state.filterText.trim() ? 'No agents match filter.' : 'No live agents detected.'
      }</div>`;
    } else {
      els.agentList.innerHTML = agents
        .map((a) => {
          const isSelected = state.selection.type === 'agent' && state.selection.id === a.id;
          const inView = state.selection.type === 'view' && activeIds.has(a.id);
          const ctxChip = a.contextTokens ? ` · ${formatTokens(a.contextTokens)} ctx` : '';
          const badgeText =
            a.pPercent !== null && a.pPercent !== undefined
              ? `${a.pPercent}%`
              : a.s1Status === 'scoring'
                ? '…'
                : '—';
          return `
            <div
              class="side-item ${isSelected ? 'active' : ''}"
              draggable="true"
              data-agent-id="${esc(a.id)}"
              title="Click to focus · Drag onto stage to split screen"
            >
              <div class="side-item-main">
                <div class="side-item-top">
                  <span class="status-dot ${a.isLive ? 'live' : ''}"></span>
                  <span class="side-title">${esc(a.sidebarLabel)}</span>
                </div>
                <span class="side-sub">${esc(a.repo)}${ctxChip}${inView ? ' · shown' : ''}</span>
              </div>
              <span class="side-pct tone-${esc(a.tone)}">${badgeText}</span>
            </div>
          `;
        })
        .join('');
    }

    els.agentList.querySelectorAll('.side-item').forEach((el) => {
      const id = el.dataset.agentId;
      el.addEventListener('click', () => {
        state.selection = { type: 'agent', id };
        HUD.renderAll(true);
      });
      el.addEventListener('dragstart', (ev) => {
        state.draggedAgentId = id;
        el.classList.add('dragging');
        ev.dataTransfer.effectAllowed = 'copyMove';
        ev.dataTransfer.setData('text/plain', id);
        els.dropZones.classList.remove('hidden');
      });
      el.addEventListener('dragend', () => {
        state.draggedAgentId = null;
        el.classList.remove('dragging');
        els.dropZones.classList.add('hidden');
        els.dropZones.querySelectorAll('.drop-zone').forEach((z) => z.classList.remove('over'));
      });
    });

    const allCount = agents.length;
    const localCount = agents.filter((a) => a.category === 'local_model').length;

    const presetHtml = PRESET_VIEWS.map((p) => {
      const isSelected = state.selection.type === 'view' && state.selection.id === p.id;
      const count =
        p.id === 'preset:local' ? localCount : p.id === 'preset:completed' ? completedCount : allCount;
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

    const customHtml = state.customViews
      .map((v) => {
        const isSelected = state.selection.type === 'view' && state.selection.id === v.id;
        return `
          <div class="side-item ${isSelected ? 'active' : ''}" data-view-id="${esc(v.id)}">
            <div class="side-item-main">
              <div class="side-item-top">
                <span class="side-title">◫ ${esc(v.name)}</span>
              </div>
              <span class="side-sub">${v.agentIds.length} panes · ${v.layout === 'rows' ? 'stacked' : 'split'}</span>
            </div>
            <button class="view-close" data-close-view="${esc(v.id)}" title="Close custom view">×</button>
          </div>
        `;
      })
      .join('');

    els.viewList.innerHTML = presetHtml + customHtml;

    els.viewList.querySelectorAll('.side-item').forEach((el) => {
      el.addEventListener('click', (ev) => {
        if (ev.target.closest('.view-close')) return;
        const vid = el.dataset.viewId;
        state.selection = { type: 'view', id: vid };
        const shown = HUD.getActiveAgents();
        const custom = state.customViews.find((v) => v.id === vid);
        if (shown.length >= 2 && (!custom || custom.layout === 'cols')) {
          window.illuminate.ensureWidth(1040);
        }
        HUD.renderAll(true);
      });
    });

    els.viewList.querySelectorAll('.view-close').forEach((btn) => {
      btn.addEventListener('click', (ev) => {
        ev.stopPropagation();
        const vid = btn.dataset.closeView;
        state.customViews = state.customViews.filter((v) => v.id !== vid);
        if (state.selection.type === 'view' && state.selection.id === vid) {
          state.selection = { type: 'view', id: 'preset:all' };
        }
        HUD.renderAll(true);
      });
    });
  }

  HUD.renderSidebar = renderSidebar;
})();

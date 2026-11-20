(() => {
  const HUD = window.HUD;
  const { state } = HUD;

  function getAgentById(id) {
    return (state.latestPayload.agents || []).find((a) => a.id === id) || null;
  }

  function getFilteredSortedAgents(list = state.latestPayload.agents || []) {
    const q = state.filterText.trim().toLowerCase();
    const filtered = q
      ? list.filter((a) => {
          const hay = `${a.header} ${a.repo} ${a.kind} ${a.role} ${a.currentCmd} ${a.impliedObjective} ${a.pid || ''}`.toLowerCase();
          return hay.includes(q);
        })
      : [...list];

    filtered.sort((a, b) => {
      if (state.sortBy === 'context') {
        const ctxDiff = (b.contextTokens || 0) - (a.contextTokens || 0);
        if (ctxDiff !== 0) return ctxDiff;
        const tokDiff = (b.metrics?.totalTokens || 0) - (a.metrics?.totalTokens || 0);
        if (tokDiff !== 0) return tokDiff;
      }
      const timeDiff = (b.lastActiveMs || 0) - (a.lastActiveMs || 0);
      if (timeDiff !== 0) return timeDiff;
      return (b.pid || 0) - (a.pid || 0);
    });

    return filtered;
  }

  function getActiveAgents() {
    const visible = getFilteredSortedAgents();

    if (state.selection.type === 'view') {
      if (state.selection.id === 'preset:all') return visible;
      if (state.selection.id === 'preset:local') {
        return visible.filter((a) => a.category === 'local_model');
      }
      const view = state.customViews.find((v) => v.id === state.selection.id);
      if (view) return view.agentIds.map(getAgentById).filter(Boolean);
    }

    if (state.selection.type === 'agent' && state.selection.id) {
      const a = getAgentById(state.selection.id);
      if (a) return [a];
    }

    return visible.slice(0, 1);
  }

  function shortPsLabel(agent) {
    if (!agent) return '?';
    return agent.pid ? `PS ${agent.pid}` : agent.repo || agent.kind;
  }

  function createSplitView(droppedId, dropPosition) {
    const currentIds = getActiveAgents().map((a) => a.id);
    let nextIds = [];

    if (currentIds.length === 0) {
      nextIds = [droppedId];
    } else if (currentIds.includes(droppedId) && currentIds.length === 1) {
      const other = getFilteredSortedAgents().find((a) => a.id !== droppedId);
      nextIds = other
        ? dropPosition === 'left'
          ? [droppedId, other.id]
          : [other.id, droppedId]
        : [droppedId];
    } else {
      const filtered = currentIds.filter((id) => id !== droppedId);
      nextIds = dropPosition === 'left' ? [droppedId, ...filtered] : [...filtered, droppedId];
      nextIds = nextIds.slice(0, 4);
    }

    const layout = dropPosition === 'bottom' ? 'rows' : 'cols';
    const viewName = nextIds.map((id) => shortPsLabel(getAgentById(id))).join(' + ');

    const existing = state.customViews.find(
      (v) => v.layout === layout && v.agentIds.join('|') === nextIds.join('|')
    );
    if (existing) {
      state.selection = { type: 'view', id: existing.id };
    } else {
      const view = {
        id: `view:${state.nextViewCounter++}`,
        name: viewName,
        layout,
        agentIds: nextIds,
      };
      state.customViews.push(view);
      state.selection = { type: 'view', id: view.id };
    }

    if (nextIds.length >= 2 && layout === 'cols') {
      window.illuminate.ensureWidth(1040);
    }
    HUD.renderAll(true);
  }

  function removePaneFromActiveView(agentIdToRemove) {
    if (state.selection.type !== 'view' || state.selection.id.startsWith('preset:')) return;
    const idx = state.customViews.findIndex((v) => v.id === state.selection.id);
    if (idx === -1) return;
    const view = state.customViews[idx];
    view.agentIds = view.agentIds.filter((id) => id !== agentIdToRemove);

    if (view.agentIds.length <= 1) {
      const remaining = view.agentIds[0] || null;
      state.customViews.splice(idx, 1);
      state.selection = remaining ? { type: 'agent', id: remaining } : { type: 'view', id: 'preset:all' };
    } else {
      view.name = view.agentIds.map((id) => shortPsLabel(getAgentById(id))).join(' + ');
    }
    HUD.renderAll(true);
  }

  Object.assign(HUD, {
    getAgentById,
    getFilteredSortedAgents,
    getActiveAgents,
    createSplitView,
    removePaneFromActiveView,
  });
})();

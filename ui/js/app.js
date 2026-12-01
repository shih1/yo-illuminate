(() => {
  const HUD = window.HUD;
  const { els, state } = HUD;

  function applyTheme() {
    const theme = state.theme === 'light' ? 'light' : 'dark';
    document.documentElement.dataset.hudTheme = theme;
    if (els.hudRoot) els.hudRoot.dataset.hudTheme = theme;
    if (els.themeToggleBtn) {
      els.themeToggleBtn.setAttribute('aria-checked', theme === 'dark' ? 'true' : 'false');
    }
    try {
      window.localStorage.setItem('illuminate.hud.theme', theme);
    } catch {
      // ignore storage restrictions
    }
  }

  function reconcileSelection() {
    const agents = state.latestPayload.agents || [];
    if (agents.length === 0) {
      state.selectedId = null;
      return;
    }
    const exists = state.selectedId && agents.some((a) => a.id === state.selectedId);
    if (!exists) {
      state.selectedId = agents[0].id;
      state.trace.selectedSpanIdx = 0;
      state.trace.godspeedSpanIdx = 0;
    }
  }

  function renderAll(force = false) {
    reconcileSelection();
    HUD.renderSidebar(force);
    HUD.renderStage(force);
  }

  function handlePayload(payload) {
    if (!payload || !payload.ok) return;
    const prevSelected = state.selectedId;
    const prevAgent = (state.latestPayload.agents || []).find((a) => a.id === prevSelected);
    const prevSession = prevAgent ? `${prevAgent.id}::${prevAgent.conversationId || ''}::${prevAgent.filePath || ''}` : null;
    state.latestPayload = payload;
    reconcileSelection();
    const curAgent = (state.latestPayload.agents || []).find((a) => a.id === state.selectedId);
    const curSession = curAgent ? `${curAgent.id}::${curAgent.conversationId || ''}::${curAgent.filePath || ''}` : null;
    const sessionChanged = state.selectedId !== prevSelected || curSession !== prevSession;
    renderAll(sessionChanged);
    HUD.loadTraceForSelected(sessionChanged);
  }

  if (els.themeToggleBtn) {
    els.themeToggleBtn.addEventListener('click', () => {
      state.theme = state.theme === 'dark' ? 'light' : 'dark';
      applyTheme();
      HUD.renderSidebar(true);
    });
  }

  // Clicking anywhere outside a VU meter dismisses any peeked % pill.
  document.addEventListener('click', (e) => {
    if (state.peekedId && !e.target.closest('[data-vu]')) {
      state.peekedId = null;
      HUD.renderSidebar(true);
    }
  });

  HUD.renderAll = renderAll;

  applyTheme();

  let polling = false;
  async function fetchState() {
    if (polling) return;
    polling = true;
    try {
      const resp = await fetch('/api/state');
      if (resp.ok) handlePayload(await resp.json());
    } catch {
      // ignore transient poll error
    } finally {
      polling = false;
    }
  }

  fetchState();
  setInterval(fetchState, 1000);
})();

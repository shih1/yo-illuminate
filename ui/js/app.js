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
    const prevLastActiveMs = prevAgent ? Number(prevAgent.lastActiveMs) || 0 : 0;
    state.latestPayload = payload;
    reconcileSelection();
    const curAgent = (state.latestPayload.agents || []).find((a) => a.id === state.selectedId);
    const curSession = curAgent ? `${curAgent.id}::${curAgent.conversationId || ''}::${curAgent.filePath || ''}` : null;
    const curLastActiveMs = curAgent ? Number(curAgent.lastActiveMs) || 0 : 0;
    const sessionChanged = state.selectedId !== prevSelected || curSession !== prevSession;
    const transcriptAdvanced = !sessionChanged && curLastActiveMs > prevLastActiveMs;
    renderAll(sessionChanged);
    HUD.loadTraceForSelected(sessionChanged || transcriptAdvanced);
    if (curAgent && curAgent.inPray && !curAgent.inGodspeed && !curAgent.isCompleted && HUD.loadS2WhyForSelected) {
      HUD.loadS2WhyForSelected({ auto: true, force: false });
    }
  }

  if (els.themeToggleBtn) {
    els.themeToggleBtn.addEventListener('click', () => {
      state.theme = state.theme === 'dark' ? 'light' : 'dark';
      applyTheme();
      HUD.renderSidebar(true);
    });
  }

  let refreshing = false;
  async function runRefresh(mode = 'full') {
    if (refreshing) return;
    refreshing = true;
    if (els.refreshBtn) {
      els.refreshBtn.classList.add('is-refreshing');
      els.refreshBtn.disabled = true;
    }
    try {
      const m = mode === 'fast' ? 'fast' : 'full';
      const resp = await fetch(`/api/refresh?mode=${m}`, { method: 'POST' });
      const data = await resp.json().catch(() => ({}));
      if (resp.ok && data.ok) {
        if (m === 'full') {
          state.s1Debug.lastFetchedAt = 0;
          state.s2Why.lastFetchedAt = 0;
        }
        if (data.payload) {
          handlePayload(data.payload);
          renderAll(true);
        }
        HUD.loadTraceForSelected(true);
        if (m === 'full' && HUD.loadS2WhyForSelected) {
          HUD.loadS2WhyForSelected({ auto: true, force: true });
        }
        if (m === 'fast') {
          HUD.showToast('⚡ Fast deterministic refresh');
        } else {
          const n = Number(data.refreshedCount) || 0;
          if (n > 0) {
            HUD.showToast(`↻ Full refresh (${n} pray ${n === 1 ? 'agent' : 'agents'} re-scoring)`);
          } else {
            HUD.showToast('↻ Full refresh complete');
          }
        }
      } else {
        HUD.showToast(`↻ Refresh failed: ${data.error || resp.status}`);
      }
    } catch (err) {
      HUD.showToast(`↻ Refresh failed: ${err.message || String(err)}`);
    } finally {
      refreshing = false;
      if (els.refreshBtn) {
        els.refreshBtn.classList.remove('is-refreshing');
        els.refreshBtn.disabled = false;
      }
    }
  }

  if (els.refreshBtn) {
    els.refreshBtn.addEventListener('click', () => runRefresh('full'));
    els.refreshBtn.addEventListener('contextmenu', (e) => {
      e.preventDefault();
      runRefresh('fast');
    });
  }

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
  setInterval(fetchState, 500);
})();

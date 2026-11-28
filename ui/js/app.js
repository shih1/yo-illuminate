(() => {
  const HUD = window.HUD;
  const { els, state } = HUD;

  function renderS1Badge() {
    const srv = state.latestPayload.s1Server;
    if (!els.s1StatusBadge || !els.s1StatusText || !srv) return;
    const st = srv.status || 'offline';
    els.s1StatusBadge.className = `s1-badge ${st}`;

    if (st === 'scoring') {
      els.s1StatusText.textContent = `Clef-Flash · probing (${srv.queueDepth || 1})`;
    } else if (st === 'online') {
      const ms = srv.lastLatencyMs ? ` ${(srv.lastLatencyMs / 1000).toFixed(1)}s` : '';
      els.s1StatusText.textContent = `Clef-Flash · online${ms}`;
    } else {
      els.s1StatusText.textContent = `Clef-Flash · ${st}`;
    }
    els.s1StatusBadge.title = srv.lastError ? `S1 error: ${srv.lastError}` : srv.endpoint || '';
  }

  function renderAll(force = false) {
    renderS1Badge();
    HUD.renderSidebar(force);
    HUD.renderStage(force);
  }

  function handlePayload(payload) {
    if (!payload || !payload.ok) return;
    state.latestPayload = payload;
    renderAll(false);
  }

  HUD.renderAll = renderAll;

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

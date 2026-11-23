(() => {
  const HUD = window.HUD;
  const { els, state, esc } = HUD;

  let lastModelSelectSig = '';

  function renderS1Badge() {
    const srv = state.latestPayload.s1Server;
    if (!els.s1StatusBadge || !els.s1StatusText || !srv) return;
    const st = srv.status || 'offline';
    els.s1StatusBadge.className = `s1-badge ${st}`;

    if (st === 'scoring') {
      els.s1StatusText.textContent = `S1 · probing (${srv.queueDepth || 1})`;
    } else if (st === 'starting' || st === 'restarting') {
      els.s1StatusText.textContent = `S1 · ${st}…`;
    } else if (st === 'online') {
      const ms = srv.lastLatencyMs ? ` ${(srv.lastLatencyMs / 1000).toFixed(1)}s` : '';
      els.s1StatusText.textContent = `S1 · online${ms}`;
    } else {
      els.s1StatusText.textContent = `S1 · ${st}`;
    }
    els.s1StatusBadge.title = srv.lastError ? `S1 error: ${srv.lastError}` : srv.endpoint || '';
  }

  function renderS1ModelSelect() {
    if (!els.s1ModelSelect) return;
    const reg = state.latestPayload.s1Models;
    const models = Array.isArray(reg?.models) ? reg.models : [];
    const activeId = reg?.activeId || '';
    const sig = JSON.stringify({ activeId, busy: state.s1Busy, m: models.map((x) => [x.id, x.name]) });
    if (sig === lastModelSelectSig) return;
    lastModelSelectSig = sig;

    if (models.length === 0) {
      els.s1ModelSelect.innerHTML = '<option value="">No S1 models</option>';
      els.s1ModelSelect.disabled = true;
      return;
    }

    els.s1ModelSelect.innerHTML = models
      .map((m) => `<option value="${esc(m.id)}" ${m.id === activeId ? 'selected' : ''}>${esc(m.name)}</option>`)
      .join('');
    els.s1ModelSelect.value = activeId;
    els.s1ModelSelect.disabled = state.s1Busy;
  }

  function renderAll(force = false) {
    renderS1Badge();
    renderS1ModelSelect();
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

  els.s1ModelSelect.addEventListener('change', async () => {
    const id = els.s1ModelSelect.value;
    if (!id || state.s1Busy) return;
    state.s1Busy = true;
    renderS1ModelSelect();
    try {
      await fetch('/api/s1/models/hot-swap', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ modelId: id }),
      });
    } finally {
      state.s1Busy = false;
      await fetchState();
    }
  });

  fetchState();
  setInterval(fetchState, 1000);
})();

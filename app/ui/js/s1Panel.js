(() => {
  const HUD = window.HUD;
  const { els, state, esc, formatTokens, fmtSec, fmtShortTime } = HUD;

  let lastS1ModelSelectSig = '';
  let lastS1PanelFetchMs = 0;

  function showS1Error(msg) {
    if (!els.s1ErrorBanner) return;
    if (msg) {
      els.s1ErrorBanner.textContent = msg;
      els.s1ErrorBanner.classList.remove('hidden');
    } else {
      els.s1ErrorBanner.textContent = '';
      els.s1ErrorBanner.classList.add('hidden');
    }
  }

  function renderS1Badge() {
    const srv = state.latestPayload.s1Server;
    if (!els.s1StatusBadge || !srv) return;
    const st = srv.status || 'offline';
    els.s1StatusBadge.className = `s1-badge ${st}`;
    if (st === 'scoring') {
      els.s1StatusBadge.textContent = `S1 · probing (${srv.queueDepth || 1})`;
    } else if (st === 'starting' || st === 'loading') {
      els.s1StatusBadge.textContent = 'S1 · starting…';
    } else if (st === 'stopping') {
      els.s1StatusBadge.textContent = 'S1 · stopping…';
    } else if (st === 'restarting') {
      els.s1StatusBadge.textContent = 'S1 · restarting…';
    } else if (st === 'sleeping') {
      els.s1StatusBadge.textContent = 'S1 · sleeping';
    } else if (st === 'online') {
      const ms = srv.lastLatencyMs ? ` ${(srv.lastLatencyMs / 1000).toFixed(1)}s` : '';
      const gb = srv.rssMb ? ` ${(srv.rssMb / 1024).toFixed(1)}G` : '';
      els.s1StatusBadge.textContent = `S1 · online${ms || gb}`;
    } else if (st === 'offline') {
      els.s1StatusBadge.textContent = 'S1 · offline';
    } else {
      els.s1StatusBadge.textContent = 'S1 · idle';
    }
    const bootTxt = srv.launchAtBoot?.enabled ? ' · boot: ON' : ' · boot: OFF';
    els.s1StatusBadge.title = srv.lastError
      ? `Click to manage S1 · Error: ${srv.lastError}`
      : `Click to start/stop & view telemetry · ${srv.endpoint || ''}${bootTxt}`;
  }

  function renderS1ModelSelect() {
    if (!els.s1ModelSelect) return;
    const reg = state.s1ModelsState || state.latestPayload.s1Models;
    const models = Array.isArray(reg?.models) ? reg.models : [];
    const activeId = reg?.activeId || '';
    const sig = JSON.stringify({ activeId, busy: state.s1Busy, m: models.map((x) => [x.id, x.name, x.swapMode]) });
    if (sig === lastS1ModelSelectSig) return;
    lastS1ModelSelectSig = sig;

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

  function renderS1Panel() {
    if (!els.s1Panel || els.s1Panel.classList.contains('hidden')) return;
    const t = state.s1Telemetry;
    if (!t) {
      els.s1TelemetryGrid.innerHTML = '<div class="s1-empty">Loading S1 telemetry…</div>';
      return;
    }

    const st = t.status || 'offline';
    const isRunning = Boolean(t.running);
    const busy = state.s1Busy || Boolean(t.transition);

    els.s1PanelStatus.className = `s1-badge ${st}`;
    els.s1PanelStatus.textContent = st;

    els.s1StartStopBtn.disabled = busy || !t.isLocal;
    els.s1StartStopBtn.textContent = busy
      ? `${(t.transition || 'working').toUpperCase()}…`
      : isRunning
        ? 'STOP'
        : 'START';
    els.s1StartStopBtn.className = `micro-btn s1-action-btn ${isRunning ? 'is-stop' : 'is-start'}`;

    els.s1RestartBtn.disabled = busy || !t.isLocal || !isRunning;
    els.s1PingBtn.disabled = busy || !isRunning;

    const boot = t.launchAtBoot || {};
    els.optS1BootPanel.disabled = busy || !boot.supported;
    els.optS1BootPanel.checked = Boolean(boot.enabled);
    if (els.optS1LaunchAtBoot) els.optS1LaunchAtBoot.checked = Boolean(boot.enabled);
    if (!boot.supported) {
      els.s1BootStatusText.textContent = 'macOS LaunchAgent only';
    } else if (boot.enabled) {
      els.s1BootStatusText.textContent = `${boot.label} · ${boot.loaded ? 'loaded' : 'plist ready'}`;
    } else {
      els.s1BootStatusText.textContent = 'LaunchAgent not installed';
    }

    showS1Error(t.lastError || '');

    const probes = t.probes || {};
    const prom = t.metrics || null;

    const pidVal = t.pid ? `PID ${t.pid}` : 'stopped';
    const pidSub = t.elapsed
      ? `uptime ${t.elapsed}${t.started ? ` · since ${t.started}` : ''}`
      : t.config?.modelName || 'Clef-Flash Q4_K_M';

    const rssVal = t.rssMb !== null && t.rssMb !== undefined ? `${(t.rssMb / 1024).toFixed(2)} GB` : '—';
    const rssSub =
      t.memPct !== null && t.memPct !== undefined
        ? `${t.memPct.toFixed(1)}% host RAM · sleep ${t.config?.sleepIdleSeconds || 0}s`
        : 'not loaded';

    const cpuVal = t.cpuPct !== null && t.cpuPct !== undefined ? `${t.cpuPct.toFixed(1)}%` : '—';
    const slotSub =
      prom && prom.available
        ? `active ${prom.requestsProcessing ?? 0} · deferred ${prom.requestsDeferred ?? 0}`
        : t.health?.statusText || '—';

    const latVal = probes.avgLatencyMs ? fmtSec(probes.avgLatencyMs) : fmtSec(probes.lastLatencyMs);
    const latSub = `last ${fmtSec(probes.lastLatencyMs)} · p95 ${fmtSec(probes.p95LatencyMs)}`;

    const probeVal = `${probes.successCount ?? 0} ok / ${probes.errorCount ?? 0} err`;
    const probeSub = `queue ${probes.queueDepth ?? 0}${probes.activeAgentId ? ` · ${probes.activeAgentId}` : ''}`;

    const totalTok =
      prom && prom.available && Number.isFinite(prom.promptTokensTotal)
        ? Math.max(prom.promptTokensTotal, probes.totalInputTokens || 0)
        : probes.totalInputTokens || 0;
    const tokVal = totalTok ? `${formatTokens(totalTok)} tok` : '—';
    const tokPerSec =
      prom && prom.available && Number.isFinite(prom.promptTokensPerSec) && prom.promptTokensPerSec > 0
        ? `${Math.round(prom.promptTokensPerSec)} tok/s`
        : prom && prom.available && Number.isFinite(prom.kvCacheUsageRatio)
          ? `kv ${Math.round(prom.kvCacheUsageRatio * 100)}%`
          : `port :${t.port}`;

    els.s1TelemetryGrid.innerHTML = `
      <div class="s1-kpi">
        <span class="s1-kpi-label">Process</span>
        <span class="s1-kpi-val">${esc(pidVal)}</span>
        <span class="s1-kpi-sub" title="${esc(pidSub)}">${esc(pidSub)}</span>
      </div>
      <div class="s1-kpi">
        <span class="s1-kpi-label">Memory (RSS)</span>
        <span class="s1-kpi-val">${esc(rssVal)}</span>
        <span class="s1-kpi-sub">${esc(rssSub)}</span>
      </div>
      <div class="s1-kpi">
        <span class="s1-kpi-label">CPU / Slots</span>
        <span class="s1-kpi-val">${esc(cpuVal)}</span>
        <span class="s1-kpi-sub">${esc(slotSub)}</span>
      </div>
      <div class="s1-kpi">
        <span class="s1-kpi-label">Avg Latency</span>
        <span class="s1-kpi-val">${esc(latVal)}</span>
        <span class="s1-kpi-sub">${esc(latSub)}</span>
      </div>
      <div class="s1-kpi">
        <span class="s1-kpi-label">Probes</span>
        <span class="s1-kpi-val">${esc(probeVal)}</span>
        <span class="s1-kpi-sub">${esc(probeSub)}</span>
      </div>
      <div class="s1-kpi">
        <span class="s1-kpi-label">Throughput</span>
        <span class="s1-kpi-val">${esc(tokVal)}</span>
        <span class="s1-kpi-sub">${esc(tokPerSec)}</span>
      </div>
    `;

    els.s1EndpointMeta.textContent = t.endpoint || '';

    const recent = Array.isArray(probes.recentProbes) ? probes.recentProbes : [];
    if (recent.length === 0) {
      els.s1RecentProbes.innerHTML =
        '<div class="s1-empty">No S1 probes recorded in this session yet. Click PING to test.</div>';
    } else {
      els.s1RecentProbes.innerHTML = `
        <table class="why-table">
          <thead>
            <tr>
              <th>Time</th>
              <th>Target</th>
              <th class="num">P%</th>
              <th>Callout</th>
              <th class="num">Tok</th>
              <th class="num">Lat</th>
            </tr>
          </thead>
          <tbody>
            ${recent
              .map(
                (r) => `
              <tr class="${r.ok ? '' : 'is-fault'}">
                <td>${esc(fmtShortTime(r.ts))}</td>
                <td>${esc(r.agentId)}</td>
                <td class="num">${r.ok && r.pPercent !== null ? `${r.pPercent}%` : '—'}</td>
                <td>${esc(r.ok ? r.callout : r.error || 'error')}</td>
                <td class="num">${r.inputTokens ?? '—'}</td>
                <td class="num">${fmtSec(r.latencyMs)}</td>
              </tr>
            `
              )
              .join('')}
          </tbody>
        </table>
      `;
    }

    const logs = Array.isArray(t.logTail) ? t.logTail : [];
    els.s1LogTail.textContent =
      logs.length > 0 ? logs.join('\n') : 'No server log lines yet (~/.illuminate/s1-server.log).';
    els.s1LogTail.scrollTop = els.s1LogTail.scrollHeight;
  }

  function renderS1ModelsPanel() {
    if (!els.s1ModelList) return;
    const reg = state.s1ModelsState || state.latestPayload.s1Models;
    const models = Array.isArray(reg?.models) ? reg.models : [];
    const busy = state.s1Busy || state.s1Benching;

    if (els.s1BenchActiveBtn) {
      els.s1BenchActiveBtn.disabled = busy || !reg?.activeId;
      els.s1BenchActiveBtn.textContent = state.s1Benching ? '⏳ BENCHING…' : '⚡ BENCH ACTIVE';
    }

    if (models.length === 0) {
      els.s1ModelList.innerHTML =
        '<div class="s1-empty">No S1 models registered yet. Click + GGUF or + CUSTOM.</div>';
      return;
    }

    els.s1ModelList.innerHTML = models
      .map((m) => {
        const targetStr =
          m.source === 'hf_repo'
            ? `hf:${m.hfRepo}`
            : m.source === 'external_http'
              ? m.endpoint
              : m.modelPath
                ? m.modelPath.split('/').pop()
                : 'default gguf';
        const loraStr = m.loraPath ? ` + lora:${m.loraPath.split('/').pop()}` : '';
        const swapTag = m.isActive
          ? '<span class="s1-chip active">ACTIVE</span>'
          : `<span class="s1-chip ${esc(m.swapMode)}" title="${
              m.swapMode === 'instant'
                ? '0ms instant hot-swap (no server restart)'
                : 'Restarts llama serve with new weights (~4-14s)'
            }">${m.swapMode === 'instant' ? '⚡ 0ms' : m.swapMode === 'start' ? '▶ start' : '↻ reload'}</span>`;

        let benchTag = '';
        if (m.benchmark) {
          const b = m.benchmark;
          const allOk = b.passed === b.total;
          const avgS = b.avgLatencyMs ? `${(b.avgLatencyMs / 1000).toFixed(1)}s` : '—';
          const pStr = b.meanGoldenP !== null && b.meanGoldenP !== undefined ? ` · P${b.meanGoldenP}%` : '';
          benchTag = `<span class="s1-chip ${allOk ? 'bench-ok' : 'bench-warn'}" title="Golden suite (${b.passed}/${b.total})">${b.passed}/${b.total} · ${avgS}${pStr}</span>`;
        }

        return `
          <div class="s1-model-card ${m.isActive ? 'is-active' : ''}" data-model-card="${esc(m.id)}">
            <div class="s1-model-main">
              <div class="s1-model-title-row">
                <span class="s1-model-name">${esc(m.name)}</span>
                ${swapTag}
                ${benchTag}
              </div>
              <span class="s1-model-sub" title="${esc(targetStr + loraStr)}">${esc(m.probeBankLabel || m.probeBank)} · ${esc(targetStr + loraStr)}</span>
            </div>
            <div class="s1-model-actions">
              ${
                m.isActive
                  ? `<button class="micro-btn" type="button" data-bench-model="${esc(m.id)}" ${busy ? 'disabled' : ''}>BENCH</button>`
                  : `<button class="micro-btn s1-action-btn is-start" type="button" data-use-model="${esc(m.id)}" ${busy ? 'disabled' : ''}>USE</button>`
              }
              ${
                models.length > 1
                  ? `<button class="view-close" type="button" data-del-model="${esc(m.id)}" title="Remove model" ${busy ? 'disabled' : ''}>×</button>`
                  : ''
              }
            </div>
          </div>
        `;
      })
      .join('');

    els.s1ModelList.querySelectorAll('[data-use-model]').forEach((btn) => {
      btn.addEventListener('click', () => handleHotSwapModel(btn.dataset.useModel));
    });
    els.s1ModelList.querySelectorAll('[data-bench-model]').forEach((btn) => {
      btn.addEventListener('click', () => handleRunBenchmark(btn.dataset.benchModel));
    });
    els.s1ModelList.querySelectorAll('[data-del-model]').forEach((btn) => {
      btn.addEventListener('click', async () => {
        const res = await window.illuminate.removeS1Model(btn.dataset.delModel);
        if (res?.registry) state.s1ModelsState = res.registry;
        if (res?.ok === false && res.error) showS1Error(res.error);
        renderS1ModelSelect();
        renderS1ModelsPanel();
      });
    });

    const active = models.find((m) => m.isActive);
    if (active?.benchmark && Array.isArray(active.benchmark.cases)) {
      const b = active.benchmark;
      els.s1BenchSummary.classList.remove('hidden');
      els.s1BenchSummary.innerHTML = `
        <div class="s1-subhead">
          <span>LAST GOLDEN BENCH · ${esc(b.modelName)}</span>
          <span class="s1-submeta">${b.passed}/${b.total} passed · avg ${fmtSec(b.avgLatencyMs)}</span>
        </div>
        <table class="why-table">
          <thead>
            <tr>
              <th>Case</th>
              <th class="num">P%</th>
              <th>Callout</th>
              <th class="num">Lat</th>
              <th>Status</th>
            </tr>
          </thead>
          <tbody>
            ${b.cases
              .map(
                (c) => `
              <tr class="${c.passed ? '' : 'is-fault'}">
                <td>${esc(c.id)}</td>
                <td class="num">${c.pPercent}%</td>
                <td>${esc(c.callout)}</td>
                <td class="num">${fmtSec(c.latencyMs)}</td>
                <td>${c.passed ? 'PASS' : esc(c.failures.join('; '))}</td>
              </tr>
            `
              )
              .join('')}
          </tbody>
        </table>
      `;
    } else {
      els.s1BenchSummary.classList.add('hidden');
    }
  }

  function setS1PanelTab(tab) {
    state.s1PanelTab = tab === 'models' ? 'models' : 'telemetry';
    if (els.s1TabTelemetry) els.s1TabTelemetry.classList.toggle('active', state.s1PanelTab === 'telemetry');
    if (els.s1TabModels) els.s1TabModels.classList.toggle('active', state.s1PanelTab === 'models');
    if (els.s1TelemetryView) els.s1TelemetryView.classList.toggle('hidden', state.s1PanelTab !== 'telemetry');
    if (els.s1ModelsView) els.s1ModelsView.classList.toggle('hidden', state.s1PanelTab !== 'models');
    if (state.s1PanelTab === 'models') renderS1ModelsPanel();
    else renderS1Panel();
  }

  async function refreshS1Telemetry(force = false) {
    const now = Date.now();
    if (!force && now - lastS1PanelFetchMs < 1400) return;
    lastS1PanelFetchMs = now;
    try {
      const [tel, reg] = await Promise.all([
        window.illuminate.getS1Telemetry(),
        window.illuminate.getS1Models(),
      ]);
      state.s1Telemetry = tel;
      state.s1ModelsState = reg;
      renderS1ModelSelect();
      renderS1Panel();
      if (state.s1PanelTab === 'models') renderS1ModelsPanel();
    } catch (err) {
      showS1Error(err.message || String(err));
    }
  }

  function openS1Panel(tab = null) {
    els.settingsPanel.classList.add('hidden');
    els.whyPanel.classList.add('hidden');
    els.s1Panel.classList.remove('hidden');
    setS1PanelTab(tab || state.s1PanelTab);
    refreshS1Telemetry(true);
  }

  async function runS1Action(fn) {
    if (state.s1Busy) return;
    state.s1Busy = true;
    renderS1Panel();
    try {
      const res = await fn();
      if (res && res.telemetry) {
        state.s1Telemetry = res.telemetry;
        if (res.ok === false && res.error) state.s1Telemetry.lastError = res.error;
      }
    } catch (err) {
      if (state.s1Telemetry) state.s1Telemetry.lastError = err.message || String(err);
    } finally {
      state.s1Busy = false;
      renderS1Panel();
      HUD.handlePayload(await window.illuminate.requestState());
    }
  }

  async function handleHotSwapModel(modelId) {
    if (!modelId || state.s1Busy) return;
    state.s1Busy = true;
    showS1Error('');
    renderS1ModelSelect();
    renderS1Panel();
    renderS1ModelsPanel();
    try {
      const res = await window.illuminate.hotSwapS1Model(modelId);
      if (res?.telemetry) state.s1Telemetry = res.telemetry;
      if (res?.registry) state.s1ModelsState = res.registry;
      if (res?.ok === false && res.error) showS1Error(res.error);
    } catch (err) {
      showS1Error(err.message || String(err));
    } finally {
      state.s1Busy = false;
      HUD.handlePayload(await window.illuminate.requestState());
      renderS1ModelSelect();
      renderS1Panel();
      renderS1ModelsPanel();
    }
  }

  async function handleRunBenchmark(modelId = null) {
    if (state.s1Benching || state.s1Busy) return;
    state.s1Benching = true;
    showS1Error('');
    renderS1ModelsPanel();
    try {
      const res = await window.illuminate.runS1Benchmark(modelId);
      if (res?.registry) state.s1ModelsState = res.registry;
      if (res?.ok === false && res.error) showS1Error(res.error);
    } catch (err) {
      showS1Error(err.message || String(err));
    } finally {
      state.s1Benching = false;
      renderS1ModelSelect();
      renderS1ModelsPanel();
      refreshS1Telemetry(true);
    }
  }

  function updateAddFormPlaceholders() {
    const src = els.s1NewSource?.value || 'local_gguf';
    if (!els.s1NewTarget) return;
    if (src === 'hf_repo') {
      els.s1NewTarget.placeholder = 'ggml-org/OpenJev-GGUF:Q4_K_M';
      els.s1BrowseTargetBtn?.classList.add('hidden');
      els.s1NewLora?.classList.remove('hidden');
      els.s1BrowseLoraBtn?.classList.remove('hidden');
    } else if (src === 'external_http') {
      els.s1NewTarget.placeholder = 'http://127.0.0.1:8081/v1/systemone';
      els.s1BrowseTargetBtn?.classList.add('hidden');
      els.s1NewLora?.classList.add('hidden');
      els.s1BrowseLoraBtn?.classList.add('hidden');
    } else {
      els.s1NewTarget.placeholder = '/path/to/model.gguf';
      els.s1BrowseTargetBtn?.classList.remove('hidden');
      els.s1NewLora?.classList.remove('hidden');
      els.s1BrowseLoraBtn?.classList.remove('hidden');
    }
  }

  function bindS1PanelEvents() {
    els.s1StatusBadge.addEventListener('click', () => {
      if (els.s1Panel.classList.contains('hidden')) openS1Panel();
      else els.s1Panel.classList.add('hidden');
    });

    els.s1ModelSelect?.addEventListener('change', () => {
      const id = els.s1ModelSelect.value;
      if (id) handleHotSwapModel(id);
    });

    els.s1TabTelemetry?.addEventListener('click', () => setS1PanelTab('telemetry'));
    els.s1TabModels?.addEventListener('click', () => setS1PanelTab('models'));

    els.s1QuickGgufBtn?.addEventListener('click', async () => {
      const picked = await window.illuminate.pickS1Gguf({ title: 'Add Local S1 Model (.gguf)' });
      if (!picked || picked.canceled) return;
      const res = await window.illuminate.addS1Model({
        name: picked.suggestedName,
        source: 'local_gguf',
        modelPath: picked.filePath,
        probeBank: 'impulse_8',
      });
      if (res?.registry) state.s1ModelsState = res.registry;
      renderS1ModelSelect();
      renderS1ModelsPanel();
    });

    els.s1ToggleAddFormBtn?.addEventListener('click', () => {
      els.s1AddModelForm.classList.toggle('hidden');
      updateAddFormPlaceholders();
    });
    els.s1CancelAddBtn?.addEventListener('click', () => els.s1AddModelForm.classList.add('hidden'));
    els.s1NewSource?.addEventListener('change', updateAddFormPlaceholders);

    els.s1BrowseTargetBtn?.addEventListener('click', async () => {
      const picked = await window.illuminate.pickS1Gguf({ title: 'Select S1 Base Model (.gguf)' });
      if (!picked || picked.canceled) return;
      els.s1NewTarget.value = picked.filePath;
      if (!els.s1NewName.value.trim()) els.s1NewName.value = picked.suggestedName;
    });

    els.s1BrowseLoraBtn?.addEventListener('click', async () => {
      const picked = await window.illuminate.pickS1Gguf({ title: 'Select LoRA Adapter (.gguf)' });
      if (!picked || picked.canceled) return;
      els.s1NewLora.value = picked.filePath;
    });

    els.s1AddModelForm?.addEventListener('submit', async (ev) => {
      ev.preventDefault();
      const name = els.s1NewName.value.trim();
      const source = els.s1NewSource.value;
      const probeBank = els.s1NewBank.value;
      const target = els.s1NewTarget.value.trim();
      const loraPath = els.s1NewLora.value.trim() || null;
      if (!name || !target) return;

      const payload = { name, source, probeBank, loraPath };
      if (source === 'local_gguf') payload.modelPath = target;
      else if (source === 'hf_repo') payload.hfRepo = target;
      else payload.endpoint = target;

      const res = await window.illuminate.addS1Model(payload);
      if (res?.registry) state.s1ModelsState = res.registry;
      els.s1AddModelForm.reset();
      els.s1AddModelForm.classList.add('hidden');
      renderS1ModelSelect();
      renderS1ModelsPanel();
    });

    els.s1BenchActiveBtn?.addEventListener('click', () => handleRunBenchmark(null));
    els.closeS1Btn.addEventListener('click', () => els.s1Panel.classList.add('hidden'));
    els.s1RefreshBtn.addEventListener('click', () => refreshS1Telemetry(true));

    els.s1StartStopBtn.addEventListener('click', () => {
      const isRunning = Boolean(state.s1Telemetry?.running);
      runS1Action(() => (isRunning ? window.illuminate.stopS1Server() : window.illuminate.startS1Server()));
    });
    els.s1RestartBtn.addEventListener('click', () => runS1Action(() => window.illuminate.restartS1Server()));
    els.s1PingBtn.addEventListener('click', () => runS1Action(() => window.illuminate.pingS1Server()));

    els.optS1BootPanel.addEventListener('change', () => {
      runS1Action(() => window.illuminate.setS1LaunchAtBoot(els.optS1BootPanel.checked));
    });
    els.optS1LaunchAtBoot?.addEventListener('change', () => {
      runS1Action(() => window.illuminate.setS1LaunchAtBoot(els.optS1LaunchAtBoot.checked));
    });
  }

  Object.assign(HUD, {
    renderS1Badge,
    renderS1ModelSelect,
    renderS1Panel,
    renderS1ModelsPanel,
    openS1Panel,
    refreshS1Telemetry,
    bindS1PanelEvents,
  });
})();

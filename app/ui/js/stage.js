(() => {
  const HUD = window.HUD;
  const { els, state, esc, formatTokens } = HUD;

  let lastStageSig = '';

  function renderStage(force = false) {
    const activeAgents = HUD.getActiveAgents();
    const isCustomSplit =
      state.selection.type === 'view' && !state.selection.id.startsWith('preset:') && activeAgents.length >= 2;
    const activeCustomView =
      state.selection.type === 'view' ? state.customViews.find((v) => v.id === state.selection.id) : null;
    const modeLabel = state.latestPayload.mode || 'AUTO';

    const sig = JSON.stringify({
      mode: modeLabel,
      sel: state.selection,
      layout: activeCustomView?.layout || 'auto',
      meterViews: activeAgents.map((a) => `${a.id}:${state.paneMeterView.get(a.id) || 'impulse'}`),
      agents: activeAgents.map((a) => [
        a.id,
        a.header,
        a.summary,
        a.pwd,
        a.currentCmd,
        a.impliedObjective,
        a.role,
        a.pPercent,
        a.tone,
        a.callout,
        a.s1Status,
        a.s1bState,
        a.contextTokens,
        a.metrics?.steps,
        a.metrics?.totalTokens,
        a.metrics?.cacheHitPct,
        a.metrics?.cpuPct,
        a.metrics?.rssMb,
        a.impulse?.evaluatedAt,
        a.history?.length,
        a.history?.length ? a.history[a.history.length - 1].p : null,
        a.history?.length ? a.history[a.history.length - 1].contextTokens : null,
      ]),
    });
    if (!force && sig === lastStageSig) return;
    lastStageSig = sig;

    els.paneGrid.className = 'pane-grid';
    if (activeAgents.length >= 3) {
      els.paneGrid.classList.add('split-quad');
    } else if (activeAgents.length === 2) {
      els.paneGrid.classList.add(activeCustomView?.layout === 'rows' ? 'split-rows' : 'split-cols');
    }

    if (activeAgents.length === 0) {
      const msg =
        state.selection.id === 'preset:local'
          ? 'No local models running (ollama / llama.cpp / s1).'
          : state.filterText.trim()
            ? `No live agents match "${state.filterText.trim()}".`
            : 'No live agents running.';
      els.paneGrid.innerHTML = `<div class="agent-pane"><div class="session-header">${esc(msg)}</div></div>`;
      return;
    }

    els.paneGrid.innerHTML = activeAgents
      .map((a) => {
        const m = a.metrics || {};
        let footerLeft;
        if (a.category === 'local_model') {
          const gb = m.rssMb ? `${(m.rssMb / 1024).toFixed(1)} GB` : '—';
          const ctxStr = a.contextTokens ? `ctx ${formatTokens(a.contextTokens)} · ` : '';
          footerLeft = `${ctxStr}CPU ${(m.cpuPct || 0).toFixed(1)}% · ${gb} (${(m.memPct || 0).toFixed(0)}%) · ${esc(a.s1bState)}`;
        } else {
          const ctxStr = a.contextTokens ? `ctx ${formatTokens(a.contextTokens)} · ` : '';
          const cacheStr =
            m.cacheHitPct !== null && m.cacheHitPct !== undefined ? `cache ${m.cacheHitPct}%` : 'cache —';
          const latStr = a.impulse?.latencyMs ? ` · s1 ${(a.impulse.latencyMs / 1000).toFixed(1)}s` : '';
          footerLeft = `${ctxStr}${cacheStr} · ${formatTokens(m.totalTokens)} tok · step ${m.steps || 0}${latStr}`;
        }

        const isSeries = state.paneMeterView.get(a.id) === 'series';
        const meterLabel = isSeries
          ? 'P(TURN)'
          : a.s1Status === 'updating'
            ? 'S1 IMPULSE · …'
            : 'S1 IMPULSE';

        return `
          <article class="agent-pane" data-pane-agent="${esc(a.id)}">
            <div class="pane-body">
              <div class="left-col">
                <div class="pane-head-row">
                  <h1 class="session-header" title="${esc(a.header)}">${esc(a.header)}</h1>
                  <div class="pane-tools">
                    <button class="micro-btn pane-why" data-why-agent="${esc(a.id)}" title="Inspect S1 impulse breakdown">WHY?</button>
                    ${
                      isCustomSplit
                        ? `<button class="micro-btn pane-remove" data-remove-pane="${esc(a.id)}" title="Remove from split view">×</button>`
                        : ''
                    }
                  </div>
                </div>

                <dl class="meta-list">
                  <div class="meta-row"><dt>Summary -</dt><dd title="${esc(a.summary)}">${esc(a.summary)}</dd></div>
                  <div class="meta-row"><dt>PWD -</dt><dd title="${esc(a.cwdFull || a.pwd)}">${esc(a.pwd)}</dd></div>
                  <div class="meta-row"><dt>Current CMD -</dt><dd class="mono" title="${esc(a.currentCmd)}">${esc(a.currentCmd)}</dd></div>
                  <div class="meta-row"><dt>Implied Objective -</dt><dd title="${esc(a.impliedObjective)}">${esc(a.impliedObjective)}</dd></div>
                  <div class="meta-row"><dt>Role -</dt><dd>${esc(a.role)}</dd></div>
                </dl>
                ${a.category !== 'local_model' ? HUD.renderConfidenceContextMonitor(a) : ''}
              </div>

              <aside class="right-col">
                <div
                  class="meter-slot"
                  data-meter-agent="${esc(a.id)}"
                  title="Double-click or right-click to toggle S1 Impulse Spectrum / Turn Series"
                >
                  ${isSeries ? HUD.renderTimeSeriesSvg(a) : HUD.renderCompositeImpulseMeter(a)}
                </div>
                <div class="gauge-label">${meterLabel}</div>
                <button class="mode-pill ${modeLabel === 'DEMO' ? 'is-demo' : ''}" data-toggle-mode="1">
                  ${esc(modeLabel)}
                </button>
              </aside>
            </div>

            <footer class="pane-footer">
              <span>${footerLeft}</span>
              <span>${esc(a.fileName || '')}</span>
            </footer>
          </article>
        `;
      })
      .join('');

    els.paneGrid.querySelectorAll('.meter-slot').forEach((slot) => {
      const id = slot.dataset.meterAgent;
      const toggleView = (ev) => {
        ev.preventDefault();
        state.paneMeterView.set(id, state.paneMeterView.get(id) === 'series' ? 'impulse' : 'series');
        renderStage(true);
      };
      slot.addEventListener('dblclick', toggleView);
      slot.addEventListener('contextmenu', toggleView);
      slot.addEventListener('click', () => {
        const ag = HUD.getAgentById(id);
        if (ag && (ag.s1Status === 'offline' || ag.s1Status === 's1_engine')) {
          HUD.openS1Panel();
        }
      });
    });

    els.paneGrid.querySelectorAll('.pane-why').forEach((btn) => {
      btn.addEventListener('click', () => {
        const ag = HUD.getAgentById(btn.dataset.whyAgent);
        if (ag && ag.s1Status === 's1_engine') {
          HUD.openS1Panel();
          return;
        }
        state.whyAgentId = btn.dataset.whyAgent;
        els.settingsPanel.classList.add('hidden');
        els.s1Panel.classList.add('hidden');
        els.whyPanel.classList.remove('hidden');
        renderBreakdown();
        requestWhyExplanation(state.whyAgentId, false);
      });
    });

    els.paneGrid.querySelectorAll('.pane-remove').forEach((btn) => {
      btn.addEventListener('click', () => HUD.removePaneFromActiveView(btn.dataset.removePane));
    });

    els.paneGrid.querySelectorAll('[data-toggle-mode]').forEach((btn) => {
      btn.addEventListener('click', async () => {
        const next = await window.illuminate.toggleMode();
        HUD.handlePayload(next);
      });
    });
  }

  async function requestWhyExplanation(agentId, force = false) {
    const agent = HUD.getAgentById(agentId) || HUD.getActiveAgents()[0];
    if (!agent || agent.s1Status === 's1_engine' || !window.illuminate?.explainWhy) return;

    const stateSig = `${agent.id}:${agent.pPercent ?? ''}:${agent.impliedObjective || ''}:${agent.currentCmd || ''}`;
    const existing = state.whyExplainByAgent.get(agent.id);
    if (!force && existing && (existing.loading || (existing.ok && existing.stateSig === stateSig))) {
      return;
    }

    state.whyExplainByAgent.set(agent.id, {
      loading: true,
      question: 'why is this context incomplete for a one shot execution?',
      stateSig,
    });
    if (!els.whyPanel.classList.contains('hidden')) renderBreakdown();

    try {
      const res = await window.illuminate.explainWhy({ agentId: agent.id, force });
      state.whyExplainByAgent.set(agent.id, {
        ...res,
        loading: false,
        stateSig,
      });
    } catch (err) {
      state.whyExplainByAgent.set(agent.id, {
        ok: false,
        loading: false,
        question: 'why is this context incomplete for a one shot execution?',
        error: err.message || String(err),
        stateSig,
      });
    }
    if (!els.whyPanel.classList.contains('hidden')) renderBreakdown();
  }

  function renderLlmWhyBlock(agent) {
    const ex = state.whyExplainByAgent.get(agent.id);
    const qText = ex?.question || 'why is this context incomplete for a one shot execution?';
    let metaText = 'System-2 LLM';
    let bodyClass = 'why-llm-output';
    let bodyText = 'Click ↻ RE-ASK to diagnose why this context is incomplete for a one-shot execution.';

    if (!ex || ex.loading) {
      metaText = 'generating via LLM…';
      bodyClass += ' is-loading';
      bodyText = 'Asking local System-2 LLM why this context is incomplete for a one-shot execution…';
    } else if (ex.ok && ex.response) {
      const lat = ex.latencyMs ? ` · ${(ex.latencyMs / 1000).toFixed(2)}s` : '';
      const cachedTag = ex.cached ? ' · cached' : '';
      metaText = `${ex.model || 'LLM'}${lat}${cachedTag}`;
      bodyText = ex.response;
    } else if (ex.error) {
      metaText = 'LLM error';
      bodyClass += ' is-error';
      bodyText = `System-2 LLM unreachable (${ex.error}). Configure LLM endpoint/model in SET.`;
    }

    return `
      <div class="why-llm-card">
        <div class="why-llm-head">
          <span class="why-llm-question">LLM // "${esc(qText)}"</span>
          <div class="why-llm-meta">
            <span>${esc(metaText)}</span>
            <button
              class="tiny-action"
              type="button"
              data-reask-why="${esc(agent.id)}"
              ${ex?.loading ? 'disabled' : ''}
            >↻ RE-ASK</button>
          </div>
        </div>
        <div class="${bodyClass}">${esc(bodyText)}</div>
      </div>
    `;
  }

  function renderBreakdown() {
    const agent = HUD.getAgentById(state.whyAgentId) || HUD.getActiveAgents()[0];
    if (!agent) return;
    els.whyTitle.textContent = `WHY? · S1 IMPULSE + LLM DIAGNOSIS · ${agent.sidebarLabel}`;
    const b = agent.scoreBreakdown;
    if (!b || !Array.isArray(b.channels)) {
      if (agent.s1Status === 'scoring') {
        els.whyBody.innerHTML = `${renderLlmWhyBlock(agent)}<div>Probing local System One (Clef-Flash /v1/systemone) on live context…</div>`;
      } else if (agent.s1Status === 'offline') {
        els.whyBody.innerHTML = `${renderLlmWhyBlock(agent)}<div>Local System One server unreachable (${esc(agent.s1Error || 'connection refused')}). No heuristic fallback is fabricated.</div>`;
      } else if (agent.s1Status === 's1_engine') {
        els.whyBody.textContent = 'This process is the local System One (Clef-Flash) scoring server powering Illuminate.';
      } else {
        els.whyBody.textContent =
          'No transcript or prompt context observed yet for this process — score is intentionally blank.';
      }
      bindWhyReaskButtons();
      return;
    }

    if (!state.whyExplainByAgent.has(agent.id)) {
      setTimeout(() => requestWhyExplanation(agent.id, false), 0);
    }

    const rows = b.channels
      .map((ch) => {
        const isFault = b.fault === ch.key || (ch.key === 'contradiction' && ch.raw >= 0.25);
        const pol = ch.polarity > 0 ? '↑ sig' : '↓ ent';
        return `
          <tr class="${isFault ? 'is-fault' : ''}">
            <td>${esc(ch.short)}</td>
            <td>${esc(ch.instructions)}</td>
            <td>${pol}</td>
            <td class="num">${(ch.raw * 100).toFixed(1)}%</td>
            <td class="num">${(ch.aligned * 100).toFixed(1)}%</td>
          </tr>
        `;
      })
      .join('');

    const lat = b.latencyMs ? `${(b.latencyMs / 1000).toFixed(2)}s` : '—';
    const tok = b.inputTokens ? `${b.inputTokens} in tok` : '—';

    els.whyBody.innerHTML = `
      ${renderLlmWhyBlock(agent)}
      <div>
        <strong>S1 Model:</strong> ${esc(b.model)} · <strong>Composite P(conf):</strong> <strong>${agent.pPercent}%</strong>
        · Signal ${Math.round(b.signalMean * 100)}% · Entropy ${Math.round(b.entropyMean * 100)}%
        · ${esc(tok)} · ${esc(lat)}
      </div>
      <table class="why-table">
        <thead>
          <tr>
            <th>Ch</th>
            <th>Impulse Probe (noul)</th>
            <th>Pol</th>
            <th class="num">Raw</th>
            <th class="num">Aligned</th>
          </tr>
        </thead>
        <tbody>${rows}</tbody>
      </table>
    `;
    bindWhyReaskButtons();
  }

  function bindWhyReaskButtons() {
    els.whyBody.querySelectorAll('[data-reask-why]').forEach((btn) => {
      btn.addEventListener('click', () => {
        requestWhyExplanation(btn.dataset.reaskWhy, true);
      });
    });
  }

  Object.assign(HUD, {
    renderStage,
    renderBreakdown,
    requestWhyExplanation,
  });
})();

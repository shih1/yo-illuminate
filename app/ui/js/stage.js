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
                <div class="callout-pill tone-${esc(a.tone)}">${esc(a.callout)}</div>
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

  function renderBreakdown() {
    const agent = HUD.getAgentById(state.whyAgentId) || HUD.getActiveAgents()[0];
    if (!agent) return;
    els.whyTitle.textContent = `S1 IMPULSE BREAKDOWN · ${agent.sidebarLabel}`;
    const b = agent.scoreBreakdown;
    if (!b || !Array.isArray(b.channels)) {
      if (agent.s1Status === 'scoring') {
        els.whyBody.textContent = 'Probing local System One (Clef-Flash /v1/systemone) on live context…';
      } else if (agent.s1Status === 'offline') {
        els.whyBody.textContent = `Local System One server unreachable (${agent.s1Error || 'connection refused'}). No heuristic fallback is fabricated.`;
      } else if (agent.s1Status === 's1_engine') {
        els.whyBody.textContent = 'This process is the local System One (Clef-Flash) scoring server powering Illuminate.';
      } else {
        els.whyBody.textContent =
          'No transcript or prompt context observed yet for this process — score is intentionally blank.';
      }
      return;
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
      <div>
        <strong>Model:</strong> ${esc(b.model)} · <strong>Composite P(conf):</strong> <strong>${agent.pPercent}%</strong>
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
  }

  Object.assign(HUD, {
    renderStage,
    renderBreakdown,
  });
})();

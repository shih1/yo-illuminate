(() => {
  const HUD = window.HUD;
  const {
    els,
    state,
    esc,
    formatTokens,
    formatElapsed,
    agentPhase,
    unlockedTabsForPhase,
    toggleHumanCheck,
    buildTraceGroups,
    renderPrayHtml,
    renderGodspeedHtml,
    renderFinHtml,
    openResultUrl,
  } = HUD;

  const TAB_LABELS = {
    trace: 'Trace',
    telemetry: 'Telemetry',
    pray: 'Pray',
    godspeed: 'Godspeed',
    fin: 'Fin',
  };

  let lastStageSig = '';
  let bound = false;

  function getSelectedAgent() {
    const agents = state.latestPayload.agents || [];
    if (agents.length === 0) return null;
    if (state.selectedId) {
      const found = agents.find((a) => a.id === state.selectedId);
      if (found) return found;
    }
    return agents[0];
  }

  function traceQueryForAgent(agent) {
    if (!agent) return '';
    if (agent.pid) return `pid=${encodeURIComponent(String(agent.pid))}`;
    if (agent.conversationId) return `conversation=${encodeURIComponent(agent.conversationId)}`;
    return '';
  }

  async function loadTraceForSelected(force = false) {
    const agent = getSelectedAgent();
    if (!agent) {
      state.trace = {
        agentId: null,
        loading: false,
        data: null,
        error: null,
        selectedSpanIdx: 0,
        godspeedSpanIdx: 0,
        lastFetchedAt: 0,
      };
      return;
    }

    const query = traceQueryForAgent(agent);
    if (!query) {
      state.trace = {
        agentId: agent.id,
        loading: false,
        data: null,
        error: 'no transcript yet',
        selectedSpanIdx: 0,
        godspeedSpanIdx: 0,
        lastFetchedAt: Date.now(),
      };
      renderStage(true);
      return;
    }

    const sameAgent = state.trace.agentId === agent.id;
    const age = Date.now() - (state.trace.lastFetchedAt || 0);
    if (!force && sameAgent && (state.trace.loading || age < 3500)) {
      return;
    }

    const targetAgentId = agent.id;
    state.trace.agentId = targetAgentId;
    if (!sameAgent) {
      state.trace.loading = true;
      state.trace.data = null;
      state.trace.error = null;
      state.trace.selectedSpanIdx = 0;
      state.trace.godspeedSpanIdx = 0;
      renderStage(true);
    }

    try {
      const resp = await fetch(`/api/trace?${query}`);
      const res = await resp.json();
      if (state.trace.agentId !== targetAgentId) return;
      state.trace.loading = false;
      state.trace.lastFetchedAt = Date.now();
      if (!res.ok) {
        state.trace.data = null;
        state.trace.error = res.error || 'transcript not found';
      } else {
        state.trace.data = res;
        state.trace.error = null;
      }
    } catch (err) {
      if (state.trace.agentId !== targetAgentId) return;
      state.trace.loading = false;
      state.trace.lastFetchedAt = Date.now();
      state.trace.error = err.message || String(err);
    }
    renderStage(true);
  }

  // Estimate USD cost from trace turns (or blended context token fallback).
  function computeTelemetry(agent) {
    const tr = state.trace.agentId === agent.id ? state.trace.data : null;
    const turns = Array.isArray(tr?.turns) ? tr.turns : [];

    let totalInput = 0;
    let totalCache = 0;
    let totalOutput = 0;
    turns.forEach((t) => {
      totalInput += Number(t.inputTokens) || 0;
      totalCache += Number(t.cacheReadTokens) || 0;
      totalOutput += Number(t.outputTokens) || 0;
    });

    const traceTokens = totalInput + totalOutput;
    const tokens = traceTokens > 0 ? traceTokens : Number(agent.contextTokens) || 0;

    // Approximate blended cost: $3 / 1M uncached input, $0.30 / 1M cached read, $15 / 1M output.
    let estUsd = 0;
    if (traceTokens > 0) {
      const uncachedIn = Math.max(0, totalInput - totalCache);
      estUsd = (uncachedIn * 3.0 + totalCache * 0.3 + totalOutput * 15.0) / 1_000_000;
    } else if (tokens > 0) {
      estUsd = (tokens * 4.5) / 1_000_000;
    }

    return {
      tokens: formatTokens(tokens),
      elapsed: formatElapsed(agent.elapsed),
      cost: `$${estUsd.toFixed(2)}`,
    };
  }

  function renderTelemetryHtml(agent) {
    const t = computeTelemetry(agent);
    return `
      <div class="hud-telemetry">
        <div class="hud-telem-grid">
          <div class="hud-telem-cell">
            <span class="hud-telem-label">TOKENS</span>
            <span class="hud-telem-val">${esc(t.tokens)}</span>
          </div>
          <div class="hud-telem-cell">
            <span class="hud-telem-label">ELAPSED</span>
            <span class="hud-telem-val">${esc(t.elapsed)}</span>
          </div>
          <div class="hud-telem-cell">
            <span class="hud-telem-label">EST. COST</span>
            <span class="hud-telem-val">${esc(t.cost)}</span>
          </div>
        </div>
      </div>
    `;
  }

  function renderTraceHtml(agent) {
    const tr = state.trace;
    if (tr.loading && tr.agentId === agent.id) {
      return '<div class="hud-empty">loading trace…</div>';
    }
    if (tr.error && tr.agentId === agent.id && !tr.data) {
      return `<div class="hud-empty">${esc(tr.error.toLowerCase())}</div>`;
    }

    const turns = Array.isArray(tr.data?.turns) ? tr.data.turns : [];
    if (turns.length === 0) {
      return '<div class="hud-empty">no turns recorded yet</div>';
    }

    const { flat, groups } = buildTraceGroups(turns);
    const idx = Math.max(0, Math.min(flat.length - 1, tr.selectedSpanIdx || 0));
    const cur = flat[idx];

    const railHtml = groups
      .map((g) => {
        const expandKey = `${agent.id}:${g.key}`;
        const isCollapsed = !state.expandedPrompts.has(expandKey);
        const hasChildren = g.children.length > 0;

        const childrenHtml =
          isCollapsed || !hasChildren
            ? ''
            : `<div class="hud-prompt-children">
                ${g.children
                  .map(({ span, idx: childIdx }) => {
                    const kindCls = `kind-${span.kind.toLowerCase()}`;
                    return `
                      <button type="button" class="hud-span-row ${childIdx === idx ? 'active' : ''}" data-span-idx="${childIdx}">
                        <div class="hud-span-top">
                          <div class="hud-span-left">
                            <span class="hud-span-kind ${kindCls}">${esc(span.kind)}</span>
                            <span class="hud-span-title">${esc(span.title)}</span>
                          </div>
                        </div>
                      </button>
                    `;
                  })
                  .join('')}
              </div>`;

        return `
          <div class="hud-prompt-group">
            <div class="hud-prompt-head">
              <button type="button" class="hud-collapse-btn" data-collapse="${esc(expandKey)}" title="${isCollapsed ? 'Expand subtasks' : 'Collapse subtasks'}" ${hasChildren ? '' : 'disabled'}>
                ${hasChildren ? (isCollapsed ? '▸' : '▾') : '·'}
              </button>
              <button type="button" class="hud-span-row ${g.head.idx === idx ? 'active' : ''}" data-span-idx="${g.head.idx}">
                <div class="hud-span-top">
                  <div class="hud-span-left">
                    <span class="hud-span-title">${esc(g.head.span.title)}</span>
                  </div>
                  <span class="hud-span-dur">${g.children.length}</span>
                </div>
              </button>
            </div>
            ${childrenHtml}
          </div>
        `;
      })
      .join('');

    return `
      <div class="hud-trace-body">
        <div class="hud-trace-rail">${railHtml}</div>
        <div class="hud-trace-pane">
          <div>
            <div class="hud-section-label">${cur.kind === 'USER' ? 'user input' : esc(cur.name)}</div>
            <pre class="hud-pre">${esc(cur.input)}</pre>
          </div>
          <div>
            <div class="hud-section-label">output</div>
            <pre class="hud-pre">${esc(cur.output)}</pre>
          </div>
        </div>
      </div>
    `;
  }

  function bindStageEventsOnce() {
    if (bound || !els.stage) return;
    bound = true;

    els.stage.addEventListener('click', (e) => {
      const tabBtn = e.target.closest('[data-tab]');
      if (tabBtn) {
        state.activeTab = tabBtn.dataset.tab;
        renderStage(true);
        return;
      }

      const collapseBtn = e.target.closest('[data-collapse]');
      if (collapseBtn && !collapseBtn.disabled) {
        const key = collapseBtn.dataset.collapse;
        if (state.expandedPrompts.has(key)) {
          state.expandedPrompts.delete(key);
        } else {
          state.expandedPrompts.add(key);
        }
        renderStage(true);
        return;
      }

      const openBtn = e.target.closest('[data-open-url]');
      if (openBtn) {
        openResultUrl(openBtn.dataset.openUrl);
        return;
      }

      const drawerBtn = e.target.closest('[data-drawer]');
      if (drawerBtn) {
        const key = drawerBtn.dataset.drawer;
        if (state.expandedDrawers.has(key)) {
          state.expandedDrawers.delete(key);
        } else {
          state.expandedDrawers.add(key);
        }
        renderStage(true);
        return;
      }

      const humanChk = e.target.closest('[data-human-check]');
      if (humanChk) {
        toggleHumanCheck(humanChk.dataset.humanCheck);
        renderStage(true);
        return;
      }

      const jumpBtn = e.target.closest('[data-jump-span]');
      if (jumpBtn) {
        const spanIdx = Number(jumpBtn.dataset.jumpSpan) || 0;
        const expandKey = jumpBtn.dataset.jumpExpand;
        if (expandKey) state.expandedPrompts.add(expandKey);
        state.trace.selectedSpanIdx = spanIdx;
        state.activeTab = 'trace';
        renderStage(true);
        return;
      }

      const gsSpanBtn = e.target.closest('[data-gs-span-idx]');
      if (gsSpanBtn) {
        state.trace.godspeedSpanIdx = Number(gsSpanBtn.dataset.gsSpanIdx) || 0;
        renderStage(true);
        return;
      }

      const spanBtn = e.target.closest('[data-span-idx]');
      if (spanBtn) {
        state.trace.selectedSpanIdx = Number(spanBtn.dataset.spanIdx) || 0;
        renderStage(true);
      }
    });
  }

  function renderStage(force = false) {
    bindStageEventsOnce();
    if (!els.stage) return;

    const agent = getSelectedAgent();
    if (!agent) {
      const emptySig = 'empty';
      if (!force && lastStageSig === emptySig) return;
      lastStageSig = emptySig;
      els.stage.innerHTML = '<div class="hud-detail"><div class="hud-empty">no live agents</div></div>';
      return;
    }

    const phase = agentPhase(agent);
    const tabs = unlockedTabsForPhase(phase);
    if (!tabs.includes(state.activeTab)) {
      state.activeTab = phase === 'fin' ? 'fin' : 'trace';
    }

    const tr = state.trace;
    const turns = Array.isArray(tr.data?.turns) ? tr.data.turns : [];
    const lastTurn = turns.length > 0 ? turns[turns.length - 1] : null;
    const completedCount = (state.latestPayload.completedTasks || []).length;
    const sig = JSON.stringify({
      agentId: agent.id,
      phase,
      tab: state.activeTab,
      tabs,
      contextTokens: agent.contextTokens,
      elapsed: agent.elapsed,
      completedTaskId: agent.completedTaskId || '',
      completedAt: agent.completedAt || '',
      resultUrl: agent.resultUrl || '',
      completedCount,
      loading: tr.loading,
      error: tr.error,
      selectedSpanIdx: tr.selectedSpanIdx,
      godspeedSpanIdx: tr.godspeedSpanIdx,
      expanded: Array.from(state.expandedPrompts),
      drawers: Array.from(state.expandedDrawers),
      humanChecks: Array.from(state.checkedHuman),
      turnCount: turns.length,
      lastTurnSpans: lastTurn ? (lastTurn.toolSpans || []).length : 0,
      lastTurnOutLen: lastTurn ? (lastTurn.assistantOutput || '').length : 0,
    });
    if (!force && sig === lastStageSig) return;
    lastStageSig = sig;

    let panelBody = '';
    if (state.activeTab === 'telemetry') {
      panelBody = renderTelemetryHtml(agent);
    } else if (state.activeTab === 'pray') {
      panelBody = renderPrayHtml(agent);
    } else if (state.activeTab === 'godspeed') {
      panelBody = renderGodspeedHtml(agent);
    } else if (state.activeTab === 'fin') {
      panelBody = renderFinHtml(agent);
    } else {
      panelBody = renderTraceHtml(agent);
    }

    const tabsHtml = tabs
      .map((t) => {
        const isPhaseTab = t === 'pray' || t === 'godspeed' || t === 'fin';
        const cls = `hud-tab ${isPhaseTab ? `hud-tab-phase tab-${t}` : ''} ${state.activeTab === t ? 'active' : ''}`;
        return `<button type="button" class="${cls}" data-tab="${t}">${TAB_LABELS[t] || t}</button>`;
      })
      .join('');

    els.stage.innerHTML = `
      <div class="hud-detail">
        <div class="hud-detail-head">
          <div class="hud-detail-tabs">
            ${tabsHtml}
          </div>
        </div>
        ${panelBody}
      </div>
    `;
  }

  HUD.loadTraceForSelected = loadTraceForSelected;
  HUD.renderStage = renderStage;
})();

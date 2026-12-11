(() => {
  const HUD = window.HUD;
  const {
    els,
    state,
    esc,
    formatTokens,
    formatElapsed,
    formatTimestamp,
    agentPhase,
    unlockedTabsForPhase,
    toggleHumanCheck,
    persistDiffViewed,
    persistDiffMode,
    buildTraceGroups,
    renderDiffHtml,
    renderPrayHtml,
    renderGodspeedHtml,
    renderFinHtml,
    getFinHandoffInfo,
    openResultUrl,
  } = HUD;

  const TAB_LABELS = {
    trace: 'Trace',
    telemetry: 'Telemetry',
    diff: 'Diff',
    pray: 'Pray',
    godspeed: 'Godspeed',
    fin: 'Fin',
  };

  let lastStageSig = '';
  let bound = false;
  let handoffCopiedAgentId = '';
  let handoffCopiedTimer = null;

  function copyTextToClipboard(text) {
    if (navigator.clipboard && navigator.clipboard.writeText) {
      return navigator.clipboard.writeText(text).catch(() => fallbackCopyText(text));
    }
    return fallbackCopyText(text);
  }

  function fallbackCopyText(text) {
    return new Promise((resolve, reject) => {
      try {
        const ta = document.createElement('textarea');
        ta.value = text;
        ta.setAttribute('readonly', '');
        ta.style.position = 'fixed';
        ta.style.opacity = '0';
        ta.style.pointerEvents = 'none';
        document.body.appendChild(ta);
        ta.select();
        const ok = document.execCommand('copy');
        document.body.removeChild(ta);
        if (ok) resolve();
        else reject(new Error('execCommand copy failed'));
      } catch (err) {
        reject(err);
      }
    });
  }

  function getSelectedAgent() {
    const agents = state.latestPayload.agents || [];
    if (agents.length === 0) return null;
    if (state.selectedId) {
      const found = agents.find((a) => a.id === state.selectedId);
      if (found) return found;
    }
    return agents[0];
  }

  function agentSessionKey(agent) {
    if (!agent) return '';
    return `${agent.id}::${agent.conversationId || ''}::${agent.filePath || ''}`;
  }

  function traceQueryForAgent(agent) {
    if (!agent || !agent.filePath) return '';
    if (agent.pid) return `pid=${encodeURIComponent(String(agent.pid))}`;
    if (agent.conversationId) return `conversation=${encodeURIComponent(agent.conversationId)}`;
    return '';
  }

  async function loadTraceForSelected(force = false) {
    const agent = getSelectedAgent();
    if (!agent) {
      state.trace = {
        agentId: null,
        sessionKey: null,
        loading: false,
        data: null,
        error: null,
        selectedSpanIdx: 0,
        godspeedSpanIdx: 0,
        lastFetchedAt: 0,
      };
      return;
    }

    const sessionKey = agentSessionKey(agent);
    const query = traceQueryForAgent(agent);
    if (!query) {
      state.trace = {
        agentId: agent.id,
        sessionKey,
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

    const sameSession = state.trace.sessionKey === sessionKey;
    const age = Date.now() - (state.trace.lastFetchedAt || 0);
    if (!force && sameSession && (state.trace.loading || age < 3500)) {
      return;
    }

    const targetSessionKey = sessionKey;
    state.trace.agentId = agent.id;
    state.trace.sessionKey = targetSessionKey;
    if (!sameSession) {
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
      if (state.trace.sessionKey !== targetSessionKey) return;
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
      if (state.trace.sessionKey !== targetSessionKey) return;
      state.trace.loading = false;
      state.trace.lastFetchedAt = Date.now();
      state.trace.error = err.message || String(err);
    }
    renderStage(true);
  }

  // Estimate USD cost from trace turns (or blended context token fallback).
  function computeTelemetry(agent) {
    const tr = state.trace.sessionKey === agentSessionKey(agent) ? state.trace.data : null;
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

  async function loadS1DebugForSelected(force = false) {
    const agent = getSelectedAgent();
    if (!agent) {
      state.s1Debug = {
        agentId: null,
        sessionKey: null,
        loading: false,
        data: null,
        error: null,
        subTab: state.s1Debug.subTab || 'state',
        lastFetchedAt: 0,
      };
      return;
    }

    const sessionKey = agentSessionKey(agent);
    const query = traceQueryForAgent(agent);
    if (!query) {
      state.s1Debug = {
        agentId: agent.id,
        sessionKey,
        loading: false,
        data: null,
        error: 'no transcript linked yet',
        subTab: state.s1Debug.subTab || 'state',
        lastFetchedAt: Date.now(),
      };
      renderStage(true);
      return;
    }

    const sameSession = state.s1Debug.sessionKey === sessionKey;
    const age = Date.now() - (state.s1Debug.lastFetchedAt || 0);
    if (!force && sameSession && (state.s1Debug.loading || age < 3500)) {
      return;
    }

    const targetSessionKey = sessionKey;
    state.s1Debug.agentId = agent.id;
    state.s1Debug.sessionKey = targetSessionKey;
    if (!sameSession) {
      state.s1Debug.loading = true;
      state.s1Debug.data = null;
      state.s1Debug.error = null;
      renderStage(true);
    } else {
      state.s1Debug.loading = true;
    }

    try {
      const resp = await fetch(`/api/s1/debug?${query}`);
      const res = await resp.json();
      if (state.s1Debug.sessionKey !== targetSessionKey) return;
      state.s1Debug.loading = false;
      state.s1Debug.lastFetchedAt = Date.now();
      if (!resp.ok || !res.ok) {
        state.s1Debug.data = null;
        state.s1Debug.error = res.error || 's1 context unavailable';
      } else {
        state.s1Debug.data = res;
        state.s1Debug.error = null;
      }
    } catch (err) {
      if (state.s1Debug.sessionKey !== targetSessionKey) return;
      state.s1Debug.loading = false;
      state.s1Debug.lastFetchedAt = Date.now();
      state.s1Debug.error = err.message || String(err);
    }
    renderStage(true);
  }

  async function loadS2WhyForSelected({ auto = false, force = false, trigger = false } = {}) {
    const agent = getSelectedAgent();
    if (!agent) {
      state.s2Why = {
        agentId: null,
        sessionKey: null,
        loading: false,
        data: null,
        error: null,
        lastFetchedAt: 0,
      };
      return;
    }

    const sessionKey = agentSessionKey(agent);
    const query = traceQueryForAgent(agent);
    if (!query) {
      state.s2Why = {
        agentId: agent.id,
        sessionKey,
        loading: false,
        data: null,
        error: 'no transcript linked yet',
        lastFetchedAt: Date.now(),
      };
      if (state.activeTab === 'telemetry') renderStage(true);
      return;
    }

    const sameSession = state.s2Why.sessionKey === sessionKey;
    const isRunning = sameSession && state.s2Why.data?.status === 'running';
    const minIntervalMs = isRunning ? 1800 : (state.activeTab === 'telemetry' ? 5000 : 15000);
    const age = Date.now() - (state.s2Why.lastFetchedAt || 0);
    if (!trigger && !force && sameSession && (state.s2Why.loading || age < minIntervalMs)) {
      return;
    }

    const targetSessionKey = sessionKey;
    state.s2Why.agentId = agent.id;
    state.s2Why.sessionKey = targetSessionKey;
    state.s2Why.loading = true;
    if (!sameSession) {
      state.s2Why.data = null;
      state.s2Why.error = null;
      if (state.activeTab === 'telemetry') renderStage(true);
    }

    try {
      let resp;
      if (trigger) {
        resp = await fetch('/api/s2/why', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({
            pid: agent.pid || 0,
            conversation: agent.conversationId || '',
            force: true,
          }),
        });
      } else {
        const autoSuffix = auto ? '&auto=1' : '';
        resp = await fetch(`/api/s2/why?${query}${autoSuffix}`);
      }
      const res = await resp.json();
      if (state.s2Why.sessionKey !== targetSessionKey) return;
      state.s2Why.loading = false;
      state.s2Why.lastFetchedAt = Date.now();
      if (!resp.ok && !res.status) {
        state.s2Why.data = null;
        state.s2Why.error = res.error || 'system 2 unavailable';
      } else {
        state.s2Why.data = res;
        state.s2Why.error = res.error || null;
      }
    } catch (err) {
      if (state.s2Why.sessionKey !== targetSessionKey) return;
      state.s2Why.loading = false;
      state.s2Why.lastFetchedAt = Date.now();
      state.s2Why.error = err.message || String(err);
    }
    if (state.activeTab === 'telemetry') renderStage(true);
  }

  function renderS2WhyPanelHtml(agent) {
    const s2 = state.s2Why;
    const isCurrent = s2.sessionKey === agentSessionKey(agent);
    const d = isCurrent ? s2.data : null;
    const status = d?.status || (s2.loading && isCurrent ? 'running' : 'idle');
    const isRunning = status === 'running';

    let badgeLabel = 'IDLE';
    let badgeCls = 'is-idle';
    if (isRunning) {
      badgeLabel = 'ANALYZING…';
      badgeCls = 'is-running';
    } else if (status === 'error') {
      badgeLabel = 'ERROR';
      badgeCls = 'is-error';
    } else if (status === 'ready') {
      badgeLabel = d?.stale ? 'STALE' : 'READY';
      badgeCls = d?.stale ? 'is-stale' : 'is-ready';
    } else if (status === 'no_context') {
      badgeLabel = 'NO CONTEXT';
      badgeCls = 'is-idle';
    }

    const metaParts = [];
    metaParts.push(d?.agent || 'agy (isolated)');
    if (typeof d?.pPercent === 'number') {
      metaParts.push(`scored at ${d.pPercent}%`);
    } else if (typeof agent.pPercent === 'number') {
      metaParts.push(`pray bar ${agent.pPercent}%`);
    }
    if (typeof d?.latencyMs === 'number' && d.latencyMs > 0) {
      metaParts.push(`${(d.latencyMs / 1000).toFixed(1)}s`);
    }
    if (d?.trigger) {
      metaParts.push(d.trigger === 'manual' ? 'manual' : 'periodic');
    }
    if (d?.updatedAt) {
      metaParts.push(`updated ${formatTimestamp(d.updatedAt)}`);
    }
    metaParts.push('auto 60s');

    let bodyHtml = '';
    if (d?.answer) {
      bodyHtml = `<pre class="hud-pre hud-s2-answer">${esc(d.answer)}</pre>`;
    } else if (isRunning) {
      bodyHtml = '<div class="hud-empty">running isolated system 2 agent…</div>';
    } else if (status === 'error' || (isCurrent && s2.error)) {
      bodyHtml = `<div class="hud-empty hud-s2-error">${esc(d?.error || s2.error || 'system 2 failed')}</div>`;
    } else if (status === 'no_context') {
      bodyHtml = '<div class="hud-empty">no s1 context available yet</div>';
    } else {
      bodyHtml = '<div class="hud-empty">waiting for periodic system 2 check — or click "Ask S2 Agent" to run now</div>';
    }

    const btnDisabled = isRunning || !agent.filePath;
    return `
      <div class="hud-s2-panel">
        <div class="hud-s1-head">
          <div class="hud-handoff-head-left">
            <span class="hud-s1-title">SYSTEM 2 // WHY ISN'T THE PRAY BAR HIGHER?</span>
            <span class="hud-s2-badge ${badgeCls}">${esc(badgeLabel)}</span>
          </div>
          <div class="hud-s1-actions">
            <button type="button" class="hud-s1-btn hud-s2-refresh-btn" data-s2-refresh="1" ${btnDisabled ? 'disabled' : ''}>${isRunning ? 'Analyzing…' : '↻ Ask S2 Agent'}</button>
          </div>
        </div>
        <div class="hud-s2-meta-row">
          <span class="hud-handoff-meta">${esc(metaParts.join(' · '))}</span>
        </div>
        <div class="hud-s2-body">${bodyHtml}</div>
      </div>
    `;
  }

  function renderS1DiagnosticsHtml(agent) {
    const dbgState = state.s1Debug;
    const isCurrent = dbgState.sessionKey === agentSessionKey(agent);
    const d = isCurrent ? dbgState.data : null;

    if (!isCurrent || (dbgState.loading && !d)) {
      return `
        <div class="hud-s1-diag">
          <div class="hud-s1-head">
            <span class="hud-s1-title">S1 MODEL KWARGS DIAGNOSTICS</span>
            <button type="button" class="hud-s1-btn" data-s1-refresh="1">↻ Refresh</button>
          </div>
          <div class="hud-empty">loading s1 context…</div>
        </div>
      `;
    }

    if (!d) {
      return `
        <div class="hud-s1-diag">
          <div class="hud-s1-head">
            <span class="hud-s1-title">S1 MODEL KWARGS DIAGNOSTICS</span>
            <button type="button" class="hud-s1-btn" data-s1-refresh="1">↻ Refresh</button>
          </div>
          <div class="hud-empty">${esc((dbgState.error || 'no s1 context').toLowerCase())}</div>
        </div>
      `;
    }

    const scoreVal = typeof d.pPercent === 'number' ? `${d.pPercent}%` : (d.s1Status || '—');
    const latStr = typeof d.latencyMs === 'number' && d.latencyMs > 0 ? `${(d.latencyMs / 1000).toFixed(1)}s` : d.s1Status || 'idle';
    const tokStr = typeof d.inputTokens === 'number' && d.inputTokens > 0
      ? `${d.inputTokens.toLocaleString()} tok in`
      : `~${(d.estTokens || 0).toLocaleString()} tok est`;

    const hRaw = Number(d.humanRawChars) || 0;
    const hKept = Number(d.humanKeptChars) || 0;
    const aRaw = Number(d.agentRawChars) || 0;
    const aKept = Number(d.agentKeptChars) || 0;
    const aDropPct = aRaw > 0 ? Math.max(0, Math.round(((aRaw - aKept) / aRaw) * 100)) : 0;

    const events = Array.isArray(d.events) ? d.events : [];
    const subTab = dbgState.subTab || 'state';

    let bodyHtml = '';
    if (subTab === 'log') {
      if (events.length === 0) {
        bodyHtml = '<div class="hud-empty">no filters triggered — raw context passed through cleanly</div>';
      } else {
        bodyHtml = `
          <div class="hud-s1-log">
            ${events
              .map((ev) => {
                const isDrop = ev.kind === 'dropped';
                const saved = ev.savedRunes > 0 ? `-${ev.savedRunes.toLocaleString()} r` : ev.kind;
                return `
                  <div class="hud-s1-log-item ${isDrop ? 'is-drop' : ''}">
                    <span class="hud-s1-rule">${esc(ev.rule)}</span>
                    <span class="hud-s1-log-msg">${esc(ev.summary)}</span>
                    <span class="hud-s1-log-saved">${esc(saved)}</span>
                  </div>
                `;
              })
              .join('')}
          </div>
        `;
      }
    } else if (subTab === 'questions') {
      const qObj = {
        model: d.model || 'clef-flash',
        questions: {
          [d.questionKey || 'godspeed']: {
            type: 'noul',
            instructions: d.questionPrompt || '',
          },
        },
      };
      bodyHtml = `<pre class="hud-pre hud-s1-pre">${esc(JSON.stringify(qObj, null, 2))}</pre>`;
    } else {
      bodyHtml = `<pre class="hud-pre hud-s1-pre">${esc(d.stateText || '(empty state)')}</pre>`;
    }

    return `
      <div class="hud-s1-diag">
        <div class="hud-s1-head">
          <span class="hud-s1-title">S1 MODEL KWARGS DIAGNOSTICS</span>
          <div class="hud-s1-actions">
            <button type="button" class="hud-s1-btn" data-s1-copy="1">Copy Kwargs JSON</button>
            <button type="button" class="hud-s1-btn" data-s1-refresh="1">↻</button>
          </div>
        </div>
        <div class="hud-s1-grid">
          <div class="hud-s1-cell">
            <span class="hud-telem-label">S1 SCORE</span>
            <span class="hud-s1-val">${esc(scoreVal)}</span>
            <span class="hud-s1-sub">${esc(latStr)} · ${esc(tokStr)}</span>
          </div>
          <div class="hud-s1-cell">
            <span class="hud-telem-label">HUMAN STREAM</span>
            <span class="hud-s1-val">${hKept.toLocaleString()} r</span>
            <span class="hud-s1-sub">${d.humanTurns || 0} turns · raw ${hRaw.toLocaleString()} r</span>
          </div>
          <div class="hud-s1-cell">
            <span class="hud-telem-label">AGENT STREAM</span>
            <span class="hud-s1-val">${aKept.toLocaleString()} r</span>
            <span class="hud-s1-sub">-${aDropPct}% filtered · raw ${aRaw.toLocaleString()} r</span>
          </div>
          <div class="hud-s1-cell ${d.truncated ? 'is-warn' : ''}">
            <span class="hud-telem-label">TRUNCATED</span>
            <span class="hud-s1-val">${d.truncated ? 'YES' : 'NO'}</span>
            <span class="hud-s1-sub">${d.droppedTurns > 0 ? `dropped ${d.droppedTurns} old turn(s)` : `${(d.totalChars || 0).toLocaleString()} / ${(d.budgetChars || 16000).toLocaleString()} r`}</span>
          </div>
        </div>
        <div class="hud-s1-tabs">
          <button type="button" class="hud-s1-tab ${subTab === 'state' ? 'active' : ''}" data-s1-tab="state">context (state)</button>
          <button type="button" class="hud-s1-tab ${subTab === 'log' ? 'active' : ''}" data-s1-tab="log">Filter Log (${events.length})</button>
          <button type="button" class="hud-s1-tab ${subTab === 'questions' ? 'active' : ''}" data-s1-tab="questions">questions</button>
        </div>
        <div class="hud-s1-body">${bodyHtml}</div>
      </div>
    `;
  }

  function renderHandoffPanelHtml(agent) {
    const isFin = agentPhase(agent) === 'fin';
    if (!isFin) {
      return `
        <div class="hud-handoff-panel is-pending">
          <div class="hud-s1-head">
            <div class="hud-handoff-head-left">
              <span class="hud-s1-title">SESSION HANDOFF</span>
              <span class="hud-handoff-badge is-pending">ON /FIN</span>
            </div>
            <div class="hud-s1-actions">
              <button type="button" class="hud-s1-btn hud-handoff-btn" data-copy-handoff="1" disabled title="Available when session finishes with /fin">⧉ Copy Handoff</button>
            </div>
          </div>
          <div class="hud-handoff-meta">Handoff is generated automatically when the session finishes with <code>/fin</code>.</div>
        </div>
      `;
    }

    const info = getFinHandoffInfo(agent);
    const copied = handoffCopiedAgentId === agent.id;
    const previewKey = `telem-handoff:${agent.id}`;
    const previewOpen = state.expandedDrawers.has(previewKey);

    const metaParts = [];
    if (info.repo) metaParts.push(info.repo);
    if (info.branch && info.shortSha) metaParts.push(`${info.branch} @ ${info.shortSha}`);
    else if (info.branch) metaParts.push(info.branch);
    else if (info.shortSha) metaParts.push(info.shortSha);
    metaParts.push(`${info.text.length.toLocaleString()} chars`);
    if (!info.hasWakeup && state.trace.loading && state.trace.agentId === agent.id) {
      metaParts.push('loading wake-up report…');
    }

    return `
      <div class="hud-handoff-panel">
        <div class="hud-s1-head">
          <div class="hud-handoff-head-left">
            <span class="hud-s1-title">SESSION HANDOFF</span>
            <span class="hud-handoff-badge is-ready">✓ FIN READY</span>
          </div>
          <div class="hud-s1-actions">
            <button type="button" class="hud-s1-btn hud-handoff-btn ${copied ? 'is-copied' : ''}" data-copy-handoff="1" ${info.text ? '' : 'disabled'}>${copied ? '✓ Copied' : '⧉ Copy Handoff'}</button>
          </div>
        </div>
        <div class="hud-handoff-meta-row">
          <span class="hud-handoff-meta">${esc(metaParts.join(' · '))}</span>
          <button type="button" class="hud-inspect-btn ${previewOpen ? 'is-open' : ''}" data-drawer="${esc(previewKey)}">Preview ${previewOpen ? '▾' : '▸'}</button>
        </div>
        ${
          previewOpen
            ? `<div class="hud-handoff-preview"><pre class="hud-pre hud-s1-pre">${esc(info.text || '(empty handoff)')}</pre></div>`
            : ''
        }
      </div>
    `;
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
        ${HUD.renderTurnHistoryChart(agent)}
        ${renderS2WhyPanelHtml(agent)}
        ${renderHandoffPanelHtml(agent)}
        ${renderS1DiagnosticsHtml(agent)}
      </div>
    `;
  }

  function renderTraceHtml(agent) {
    const tr = state.trace;
    const isCur = tr.sessionKey === agentSessionKey(agent);
    if (tr.loading && isCur) {
      return '<div class="hud-empty">loading trace…</div>';
    }
    if (tr.error && isCur && !tr.data) {
      return `<div class="hud-empty">${esc(tr.error.toLowerCase())}</div>`;
    }

    const turns = isCur && Array.isArray(tr.data?.turns) ? tr.data.turns : [];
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

  function diffQueryForAgent(agent) {
    if (!agent) return '';
    const params = new URLSearchParams();
    if (agent.pid) params.set('pid', String(agent.pid));
    if (agent.conversationId) params.set('conversation', agent.conversationId);
    if (agent.cwdFull) params.set('cwd', agent.cwdFull);
    return params.toString();
  }

  async function loadDiffForSelected(force = false) {
    const agent = getSelectedAgent();
    if (!agent) {
      state.diff.agentId = null;
      state.diff.sessionKey = null;
      state.diff.loading = false;
      state.diff.data = null;
      state.diff.error = null;
      return;
    }

    const sessionKey = agentSessionKey(agent);
    const query = diffQueryForAgent(agent);
    if (!query) {
      state.diff.agentId = agent.id;
      state.diff.sessionKey = sessionKey;
      state.diff.loading = false;
      state.diff.data = null;
      state.diff.error = 'no repository context';
      renderStage(true);
      return;
    }

    const sameSession = state.diff.sessionKey === sessionKey;
    const age = Date.now() - (state.diff.lastFetchedAt || 0);
    if (!force && sameSession && (state.diff.loading || age < 4000)) {
      return;
    }

    const targetSessionKey = sessionKey;
    state.diff.agentId = agent.id;
    state.diff.sessionKey = targetSessionKey;
    if (!sameSession) {
      state.diff.loading = true;
      state.diff.data = null;
      state.diff.error = null;
      state.diff.filter = '';
      state.diff.commitMsg = '';
      state.diff.focusedFile = '';
      state.diff.allCollapsed = false;
      state.diff.collapsedFiles = new Set();
      renderStage(true);
    } else {
      state.diff.loading = true;
    }

    try {
      const resp = await fetch(`/api/diff?${query}`);
      const res = await resp.json();
      if (state.diff.sessionKey !== targetSessionKey) return;
      state.diff.loading = false;
      state.diff.lastFetchedAt = Date.now();
      if (!resp.ok || !res.ok) {
        state.diff.error = res.error || 'failed to load git diff';
      } else {
        state.diff.data = res;
        state.diff.error = null;
      }
    } catch (err) {
      if (state.diff.sessionKey !== targetSessionKey) return;
      state.diff.loading = false;
      state.diff.lastFetchedAt = Date.now();
      state.diff.error = err.message || String(err);
    }
    renderStage(true);
  }

  function scrollToDiffFile(filePath) {
    if (!filePath || !els.stage) return;
    requestAnimationFrame(() => {
      const cards = els.stage.querySelectorAll('[data-diff-file-card]');
      for (const el of cards) {
        const p = el.getAttribute('data-diff-file-card') || '';
        if (p === filePath || filePath.endsWith(`/${p}`) || p.endsWith(`/${filePath}`)) {
          el.scrollIntoView({ behavior: 'smooth', block: 'start' });
          break;
        }
      }
    });
  }

  function bindStageEventsOnce() {
    if (bound || !els.stage) return;
    bound = true;

    window.addEventListener('keydown', (e) => {
      if (e.key === 'Escape' && state.activeTab === 'diff' && state.diff.expanded) {
        state.diff.expanded = false;
        renderStage(true);
      }
    });

    els.stage.addEventListener('input', (e) => {
      const filterEl = e.target.closest('[data-diff-filter]');
      if (filterEl) {
        const pos = filterEl.selectionStart;
        state.diff.filter = filterEl.value;
        renderStage(true);
        const next = els.stage.querySelector('[data-diff-filter]');
        if (next) {
          next.focus();
          if (typeof pos === 'number') next.setSelectionRange(pos, pos);
        }
        return;
      }
      const msgEl = e.target.closest('[data-diff-commit-msg]');
      if (msgEl) {
        state.diff.commitMsg = msgEl.value;
      }
    });

    els.stage.addEventListener('change', (e) => {
      const viewedChk = e.target.closest('[data-diff-viewed]');
      if (viewedChk) {
        const filePath = viewedChk.dataset.diffViewed;
        const scope = viewedChk.dataset.diffScope || '';
        const key = `${scope}::${filePath}`;
        if (viewedChk.checked) {
          state.diff.viewedFiles.add(key);
          state.diff.collapsedFiles.add(filePath);
        } else {
          state.diff.viewedFiles.delete(key);
          state.diff.collapsedFiles.delete(filePath);
        }
        persistDiffViewed();
        renderStage(true);
      }
    });

    els.stage.addEventListener('click', (e) => {
      const tabBtn = e.target.closest('[data-tab]');
      if (tabBtn) {
        state.activeTab = tabBtn.dataset.tab;
        if (state.activeTab === 'telemetry') {
          loadS1DebugForSelected(true);
          loadS2WhyForSelected({ auto: true, force: true });
        } else if (state.activeTab === 'diff') {
          loadDiffForSelected(true);
        }
        renderStage(true);
        return;
      }

      const diffExpandBtn = e.target.closest('[data-diff-expand]');
      if (diffExpandBtn) {
        state.diff.expanded = !state.diff.expanded;
        renderStage(true);
        return;
      }

      const diffModeBtn = e.target.closest('[data-diff-mode]');
      if (diffModeBtn) {
        const mode = diffModeBtn.dataset.diffMode;
        if (mode === 'unified' || mode === 'split') {
          state.diff.viewMode = mode;
          persistDiffMode(mode);
          renderStage(true);
        }
        return;
      }

      const diffTreeBtn = e.target.closest('[data-diff-tree]');
      if (diffTreeBtn) {
        const currentlyShown =
          state.diff.showTree !== false && (state.diff.expanded || state.diff.showTree === true);
        state.diff.showTree = !currentlyShown;
        renderStage(true);
        return;
      }

      const diffCollapseAllBtn = e.target.closest('[data-diff-collapse-all]');
      if (diffCollapseAllBtn) {
        const files = Array.isArray(state.diff.data?.files) ? state.diff.data.files : [];
        if (state.diff.allCollapsed) {
          state.diff.collapsedFiles.clear();
          state.diff.allCollapsed = false;
        } else {
          files.forEach((f) => state.diff.collapsedFiles.add(f.path));
          state.diff.allCollapsed = true;
        }
        renderStage(true);
        return;
      }

      const diffRefreshBtn = e.target.closest('[data-diff-refresh]');
      if (diffRefreshBtn) {
        loadDiffForSelected(true);
        return;
      }

      const diffToggleFileBtn = e.target.closest('[data-diff-toggle-file]');
      if (diffToggleFileBtn) {
        const fp = diffToggleFileBtn.dataset.diffToggleFile;
        if (state.diff.collapsedFiles.has(fp)) {
          state.diff.collapsedFiles.delete(fp);
        } else {
          state.diff.collapsedFiles.add(fp);
        }
        renderStage(true);
        return;
      }

      const diffCopyPathBtn = e.target.closest('[data-diff-copy-path]');
      if (diffCopyPathBtn) {
        const fp = diffCopyPathBtn.dataset.diffCopyPath;
        if (fp) {
          copyTextToClipboard(fp).then(
            () => HUD.showToast && HUD.showToast(`Copied ${fp}`),
            () => HUD.showToast && HUD.showToast('Copy failed')
          );
        }
        return;
      }

      const diffJumpBtn = e.target.closest('[data-diff-jump]');
      if (diffJumpBtn) {
        const fp = diffJumpBtn.dataset.diffJump;
        state.diff.focusedFile = fp;
        state.diff.collapsedFiles.delete(fp);
        renderStage(true);
        scrollToDiffFile(fp);
        return;
      }

      const jumpDiffFromGs = e.target.closest('[data-jump-diff]');
      if (jumpDiffFromGs) {
        const fp = jumpDiffFromGs.dataset.jumpDiff;
        state.activeTab = 'diff';
        state.diff.focusedFile = fp;
        loadDiffForSelected(true).then(() => scrollToDiffFile(fp));
        renderStage(true);
        return;
      }

      const s2RefreshBtn = e.target.closest('[data-s2-refresh]');
      if (s2RefreshBtn && !s2RefreshBtn.disabled) {
        loadS2WhyForSelected({ trigger: true });
        return;
      }

      const s1TabBtn = e.target.closest('[data-s1-tab]');
      if (s1TabBtn) {
        state.s1Debug.subTab = s1TabBtn.dataset.s1Tab;
        renderStage(true);
        return;
      }

      const s1RefreshBtn = e.target.closest('[data-s1-refresh]');
      if (s1RefreshBtn) {
        loadS1DebugForSelected(true);
        return;
      }

      const copyHandoffBtn = e.target.closest('[data-copy-handoff]');
      if (copyHandoffBtn && !copyHandoffBtn.disabled) {
        const agent = getSelectedAgent();
        if (agent && agentPhase(agent) === 'fin') {
          const info = getFinHandoffInfo(agent);
          if (info.text) {
            copyTextToClipboard(info.text).then(
              () => {
                handoffCopiedAgentId = agent.id;
                if (handoffCopiedTimer) clearTimeout(handoffCopiedTimer);
                handoffCopiedTimer = setTimeout(() => {
                  handoffCopiedAgentId = '';
                  handoffCopiedTimer = null;
                  renderStage(true);
                }, 1500);
                renderStage(true);
                if (HUD.showToast) HUD.showToast('Copied /fin handoff to clipboard');
              },
              () => HUD.showToast && HUD.showToast('Copy failed')
            );
          }
        }
        return;
      }

      const s1CopyBtn = e.target.closest('[data-s1-copy]');
      if (s1CopyBtn) {
        const d = state.s1Debug.data;
        if (d) {
          const payload = {
            model: d.model || 'clef-flash',
            state: d.stateText || '',
            questions: {
              [d.questionKey || 'godspeed']: {
                type: 'noul',
                instructions: d.questionPrompt || '',
              },
            },
          };
          const jsonText = JSON.stringify(payload, null, 2);
          copyTextToClipboard(jsonText).then(
            () => HUD.showToast && HUD.showToast('Copied S1 kwargs JSON'),
            () => HUD.showToast && HUD.showToast('Copy failed')
          );
        }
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

      const shipBtn = e.target.closest('[data-ws-ship]');
      if (shipBtn) {
        let msg = shipBtn.dataset.wsMsg || '';
        if (shipBtn.dataset.wsMsgInput === 'true') {
          const input = els.stage.querySelector('[data-diff-commit-msg]');
          if (input && input.value.trim()) msg = input.value.trim();
        }
        runWorkspaceAction('ship', shipBtn.dataset.wsShip, msg, shipBtn);
        return;
      }

      const discardBtn = e.target.closest('[data-ws-discard]');
      if (discardBtn) {
        runWorkspaceAction('discard', discardBtn.dataset.wsDiscard, '', discardBtn);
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
      if (els.hudRoot) els.hudRoot.classList.remove('is-diff-expanded');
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
    const s1d = state.s1Debug;
    const s2w = state.s2Why;
    const df = state.diff;
    if (state.activeTab === 'telemetry') {
      loadS1DebugForSelected(false);
      loadS2WhyForSelected({ auto: true, force: false });
    } else if (state.activeTab === 'diff') {
      loadDiffForSelected(false);
    }

    if (els.hudRoot) {
      const isExpandedDiff = state.activeTab === 'diff' && Boolean(df.expanded);
      els.hudRoot.classList.toggle('is-diff-expanded', isExpandedDiff);
    }
    const turns = Array.isArray(tr.data?.turns) ? tr.data.turns : [];
    const lastTurn = turns.length > 0 ? turns[turns.length - 1] : null;
    const completedCount = (state.latestPayload.completedTasks || []).length;
    const hist = Array.isArray(agent.history) ? agent.history : [];
    const lastHist = hist.length > 0 ? hist[hist.length - 1] : null;
    const sig = JSON.stringify({
      agentId: agent.id,
      sessionKey: agentSessionKey(agent),
      phase,
      tab: state.activeTab,
      tabs,
      pPercent: agent.pPercent,
      historyLen: hist.length,
      historyLast: lastHist ? `${lastHist.turn}:${lastHist.p}` : '',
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
      s1AgentId: s1d.agentId,
      s1Loading: s1d.loading,
      s1Error: s1d.error,
      s1SubTab: s1d.subTab,
      s1TotalChars: s1d.data ? s1d.data.totalChars : -1,
      s1PPercent: s1d.data ? s1d.data.pPercent : null,
      s1EventsLen: s1d.data && Array.isArray(s1d.data.events) ? s1d.data.events.length : 0,
      s2SessionKey: s2w.sessionKey,
      s2Loading: s2w.loading,
      s2Status: s2w.data ? s2w.data.status : '',
      s2Stale: s2w.data ? Boolean(s2w.data.stale) : false,
      s2UpdatedAt: s2w.data ? s2w.data.updatedAt || '' : '',
      s2AnswerLen: s2w.data && s2w.data.answer ? s2w.data.answer.length : 0,
      s2Error: s2w.error || '',
      diffSessionKey: df.sessionKey,
      diffLoading: df.loading,
      diffError: df.error || '',
      diffFiles: df.data ? df.data.totalFiles : -1,
      diffAdd: df.data ? df.data.totalAdd : 0,
      diffDel: df.data ? df.data.totalDel : 0,
      diffWsStatus: df.data ? df.data.workspaceStatus || '' : '',
      diffMode: df.viewMode,
      diffExpanded: df.expanded,
      diffShowTree: df.showTree,
      diffFilter: df.filter,
      diffFocused: df.focusedFile,
      diffAllCollapsed: df.allCollapsed,
      diffCollapsed: Array.from(df.collapsedFiles),
      diffViewedSize: df.viewedFiles.size,
    });
    if (!force && sig === lastStageSig) return;
    lastStageSig = sig;

    let panelBody = '';
    if (state.activeTab === 'telemetry') {
      panelBody = renderTelemetryHtml(agent);
    } else if (state.activeTab === 'diff') {
      panelBody = renderDiffHtml(agent);
    } else if (state.activeTab === 'pray') {
      panelBody = renderPrayHtml(agent);
    } else if (state.activeTab === 'godspeed') {
      panelBody = renderGodspeedHtml(agent);
    } else if (state.activeTab === 'fin') {
      panelBody = renderFinHtml(agent);
    } else {
      panelBody = renderTraceHtml(agent);
    }

    const diffCount =
      df.sessionKey === agentSessionKey(agent) && df.data && df.data.totalFiles > 0
        ? df.data.totalFiles
        : 0;
    const tabsHtml = tabs
      .map((t) => {
        const isPhaseTab = t === 'pray' || t === 'godspeed' || t === 'fin';
        const cls = `hud-tab ${isPhaseTab ? `hud-tab-phase tab-${t}` : ''} ${state.activeTab === t ? 'active' : ''}`;
        const label = t === 'diff' && diffCount > 0 ? `${TAB_LABELS[t]} (${diffCount})` : TAB_LABELS[t] || t;
        return `<button type="button" class="${cls}" data-tab="${t}">${label}</button>`;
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

  async function runWorkspaceAction(action, wsId, message, btnEl) {
    if (!wsId) return;
    if (btnEl) {
      btnEl.disabled = true;
      btnEl.textContent = action === 'ship' ? 'Shipping…' : 'Discarding…';
    }
    try {
      const endpoint = action === 'ship' ? '/api/workspace/ship' : '/api/workspace/discard';
      const payload = action === 'ship' ? { id: wsId, message } : { id: wsId };
      const resp = await fetch(endpoint, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      });
      const data = await resp.json().catch(() => ({}));
      if (resp.ok && data.ok) {
        if (action === 'ship') {
          const sha = data.workspace?.shippedCommit ? ` (${data.workspace.shippedCommit})` : '';
          HUD.showToast(`✓ Shipped to ${data.workspace?.baseBranch || 'main'}${sha}`);
        } else {
          HUD.showToast('✕ Workspace discarded');
        }
      } else {
        HUD.showToast(`${action === 'ship' ? 'Ship' : 'Discard'} failed: ${data.error || resp.status}`);
      }
      const stResp = await fetch('/api/state');
      if (stResp.ok) {
        state.latestPayload = await stResp.json();
        if (state.activeTab === 'diff') {
          await loadDiffForSelected(true);
        }
        renderStage(true);
      }
    } catch (err) {
      HUD.showToast(`Workspace ${action} error: ${err.message || String(err)}`);
      if (btnEl) btnEl.disabled = false;
    }
  }

  HUD.loadTraceForSelected = loadTraceForSelected;
  HUD.loadS2WhyForSelected = loadS2WhyForSelected;
  HUD.renderStage = renderStage;
})();

(() => {
  const HUD = window.HUD;
  const { els, state, esc, formatTokens } = HUD;

  let lastStageSig = '';

  function fmtDateTime(iso) {
    if (!iso) return '—';
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return iso;
    return `${d.toISOString().slice(0, 10)} ${d.toTimeString().slice(0, 5)}`;
  }

  function basename(p) {
    if (!p) return '';
    const parts = String(p).split(/[\\/]/);
    return parts[parts.length - 1] || p;
  }

  function getActiveAgents() {
    const agents = state.latestPayload.agents || [];
    if (state.selection.type === 'agent' && state.selection.id) {
      const found = agents.find((a) => a.id === state.selection.id);
      if (found) return [found];
    }
    return agents;
  }

  async function openTrace(key, query) {
    if (state.trace.open && state.trace.key === key && !state.trace.loading) {
      state.trace.open = false;
      renderStage(true);
      return;
    }
    state.trace = {
      open: true,
      loading: true,
      key,
      query,
      data: null,
      turnIdx: 0,
      error: null,
    };
    renderStage(true);

    try {
      const resp = await fetch(`/api/trace?${query}`);
      const res = await resp.json();
      if (!res.ok) {
        state.trace.loading = false;
        state.trace.error = res.error || 'Failed to load trace';
      } else {
        const turns = Array.isArray(res.turns) ? res.turns : [];
        state.trace.loading = false;
        state.trace.data = res;
        state.trace.turnIdx = Math.max(0, turns.length - 1);
      }
    } catch (err) {
      state.trace.loading = false;
      state.trace.error = err.message || String(err);
    }
    renderStage(true);
  }

  function renderTraceViewer() {
    const tr = state.trace;
    if (!tr || !tr.open) return '';

    if (tr.loading) {
      return `<section class="trace-viewer"><div class="trace-viewer-head"><strong>LOCAL TRACE</strong><button type="button" class="btn" data-trace-close>Close</button></div><div class="empty-note">Loading local transcript trace…</div></section>`;
    }
    if (tr.error || !tr.data) {
      return `<section class="trace-viewer"><div class="trace-viewer-head"><strong>LOCAL TRACE</strong><button type="button" class="btn" data-trace-close>Close</button></div><div class="plan-error">${esc(tr.error || 'No trace data')}</div></section>`;
    }

    const turns = Array.isArray(tr.data.turns) ? tr.data.turns : [];
    if (turns.length === 0) {
      return `<section class="trace-viewer"><div class="trace-viewer-head"><strong>LOCAL TRACE</strong><button type="button" class="btn" data-trace-close>Close</button></div><div class="empty-note">No turns recorded in this transcript yet.</div></section>`;
    }

    const idx = Math.max(0, Math.min(turns.length - 1, tr.turnIdx));
    const cur = turns[idx];
    const spans = Array.isArray(cur.toolSpans) ? cur.toolSpans : [];

    const treeHtml = turns
      .map((t, i) => {
        const active = i === idx ? 'active' : '';
        const errDot = t.errorCount > 0 ? '<span class="trace-err-dot" title="Contains errors"></span>' : '';
        const preview = (t.userPrompt || '').replace(/\s+/g, ' ').slice(0, 42);
        return `
          <button type="button" class="trace-turn-btn ${active}" data-trace-turn="${i}">
            <div class="trace-turn-top">
              <span class="trace-turn-num">T${t.turnIndex}</span>
              ${errDot}
              <span class="trace-span-count">${(t.toolSpans || []).length} spans</span>
            </div>
            <div class="trace-turn-preview">${esc(preview || '—')}</div>
          </button>
        `;
      })
      .join('');

    const spansHtml =
      spans.length === 0
        ? '<div class="trace-muted">No tool spans in this turn.</div>'
        : spans
            .map(
              (sp) => `
                <div class="trace-span-card ${sp.status === 'ERROR' ? 'is-err' : ''}">
                  <div class="trace-span-head">
                    <span class="trace-span-name">${esc(sp.name)}</span>
                    <span class="trace-span-sum">${esc(sp.summary || '')}</span>
                    <span class="trace-span-status">${esc(sp.status || 'DONE')}</span>
                  </div>
                  ${sp.outputPreview ? `<pre class="trace-span-out">${esc(sp.outputPreview)}</pre>` : ''}
                </div>
              `
            )
            .join('');

    return `
      <section class="trace-viewer">
        <div class="trace-viewer-head">
          <div class="trace-viewer-title">
            <strong>TRACE</strong>
            <span class="repo-tag">${esc(tr.data.repo || 'agy')}</span>
            <span class="time-tag">Turn ${idx + 1} / ${turns.length}</span>
          </div>
          <div class="trace-viewer-controls">
            <button type="button" class="btn" data-trace-prev ${idx <= 0 ? 'disabled' : ''}>← Prev</button>
            <button type="button" class="btn" data-trace-next ${idx >= turns.length - 1 ? 'disabled' : ''}>Next →</button>
            <button type="button" class="btn" data-trace-refresh>Refresh</button>
            <button type="button" class="btn" data-trace-close>Close</button>
          </div>
        </div>
        <div class="trace-viewer-body">
          <aside class="trace-rail">${treeHtml}</aside>
          <div class="trace-detail">
            <div class="trace-meta-chips">
              ${cur.model ? `<span class="verify-chip">${esc(cur.model)}</span>` : ''}
              <span class="verify-chip">in ${formatTokens(cur.inputTokens || 0)}</span>
              <span class="verify-chip">cache ${formatTokens(cur.cacheReadTokens || 0)}</span>
              <span class="verify-chip">out ${formatTokens(cur.outputTokens || 0)}</span>
              ${cur.timestamp ? `<span class="time-tag">${esc(fmtDateTime(cur.timestamp))}</span>` : ''}
            </div>
            <div class="trace-section">
              <div class="trace-label">USER INPUT</div>
              <pre class="trace-pre">${esc(cur.userPrompt || '')}</pre>
            </div>
            <div class="trace-section">
              <div class="trace-label">TOOL SPANS (${spans.length})</div>
              <div class="trace-spans">${spansHtml}</div>
            </div>
            ${
              cur.assistantOutput
                ? `<div class="trace-section">
                     <div class="trace-label">ASSISTANT OUTPUT</div>
                     <pre class="trace-pre">${esc(cur.assistantOutput)}</pre>
                   </div>`
                : ''
            }
          </div>
        </div>
      </section>
    `;
  }

  function bindTraceViewerEvents() {
    const prevBtn = els.stage.querySelector('[data-trace-prev]');
    const nextBtn = els.stage.querySelector('[data-trace-next]');
    const closeBtn = els.stage.querySelector('[data-trace-close]');
    const refreshBtn = els.stage.querySelector('[data-trace-refresh]');

    if (prevBtn) {
      prevBtn.addEventListener('click', () => {
        state.trace.turnIdx = Math.max(0, state.trace.turnIdx - 1);
        renderStage(true);
      });
    }
    if (nextBtn) {
      nextBtn.addEventListener('click', () => {
        const maxIdx = Math.max(0, (state.trace.data?.turns?.length || 1) - 1);
        state.trace.turnIdx = Math.min(maxIdx, state.trace.turnIdx + 1);
        renderStage(true);
      });
    }
    if (closeBtn) {
      closeBtn.addEventListener('click', () => {
        state.trace.open = false;
        renderStage(true);
      });
    }
    if (refreshBtn && state.trace.query) {
      refreshBtn.addEventListener('click', () => {
        const { key, query } = state.trace;
        state.trace.open = false;
        openTrace(key, query);
      });
    }
    els.stage.querySelectorAll('[data-trace-turn]').forEach((btn) => {
      btn.addEventListener('click', () => {
        state.trace.turnIdx = Number(btn.dataset.traceTurn) || 0;
        renderStage(true);
      });
    });
  }

  async function toggleTaskPlan(taskId) {
    const existing = state.expandedPlans.get(taskId);
    if (existing?.open) {
      state.expandedPlans.set(taskId, { ...existing, open: false });
      renderStage(true);
      return;
    }
    if (existing && existing.ok && existing.content !== undefined) {
      state.expandedPlans.set(taskId, { ...existing, open: true });
      renderStage(true);
      return;
    }

    state.expandedPlans.set(taskId, { open: true, loading: true });
    renderStage(true);

    try {
      const resp = await fetch(`/api/tasks/plan?id=${encodeURIComponent(String(taskId || ''))}`);
      const res = await resp.json();
      state.expandedPlans.set(taskId, { ...res, open: true, loading: false });
    } catch (err) {
      state.expandedPlans.set(taskId, {
        open: true,
        loading: false,
        ok: false,
        error: err.message || String(err),
      });
    }
    renderStage(true);
  }

  function renderCompletedStage(force = false) {
    const allTasks = state.latestPayload.completedTasks || [];
    const convs = state.latestPayload.conversations || [];
    const selConv = state.selectedConversationId;
    const tasks = selConv
      ? allTasks.filter((t) => (t.agent?.conversationId || (t.repo ? `repo:${t.repo}` : 'unassigned')) === selConv)
      : allTasks;

    const sig = JSON.stringify({
      view: 'preset:completed',
      selConv,
      convCount: convs.length,
      trace: [state.trace.open, state.trace.loading, state.trace.key, state.trace.turnIdx, state.trace.error],
      tasks: tasks.map((t) => [t.id, t.completedAt, t.title, t.git?.shortSha, t.plan?.path]),
      plans: tasks.map((t) => {
        const p = state.expandedPlans.get(t.id);
        return p ? [t.id, p.open, p.loading, p.ok, p.error || '', p.content?.length || 0] : [t.id, false];
      }),
    });
    if (!force && sig === lastStageSig) return;
    lastStageSig = sig;

    if (allTasks.length === 0) {
      els.stage.innerHTML =
        '<div class="empty-note">No completed tasks logged yet. Run <code>illuminate complete --title "..." --summary "..."</code>.</div>';
      return;
    }

    const convPills = [
      `<button type="button" class="conv-pill ${!selConv ? 'active' : ''}" data-conv-id="">All (${allTasks.length})</button>`,
      ...convs.map((c) => {
        const label = c.conversationId.startsWith('repo:')
          ? c.conversationId.slice(5)
          : `${c.agentKind || 'agy'} #${c.conversationId.slice(0, 8)}`;
        const active = selConv === c.conversationId ? 'active' : '';
        return `<button type="button" class="conv-pill ${active}" data-conv-id="${esc(c.conversationId)}" title="${esc(c.conversationId)}">${esc(label)} (${(c.tasks || []).length})</button>`;
      }),
    ].join('');

    const cardsHtml = tasks
      .map((t) => {
        const planState = state.expandedPlans.get(t.id);
        const isOpen = Boolean(planState?.open);
        const planLabel = t.plan?.title || basename(t.plan?.path) || '—';
        const convId = t.agent?.conversationId || '';
        const convShort = convId ? convId.slice(0, 8) : '';
        const sessionLabel = [t.agent?.kind, convShort ? `#${convShort}` : ''].filter(Boolean).join(' ');

        const git = t.git || {};
        const diffStat =
          git.filesChanged || git.insertions || git.deletions
            ? ` ${git.filesChanged || 0}f +${git.insertions || 0}/-${git.deletions || 0}`
            : '';
        const commitLabel = git.shortSha ? `${git.shortSha}${diffStat}` : '—';

        const verif = Array.isArray(t.verification) ? t.verification : [];
        const verifHtml = verif.map((v) => `<span class="verify-chip">${esc(v)}</span>`).join('');

        let planDrawerHtml = '';
        if (isOpen) {
          if (planState.loading) {
            planDrawerHtml = '<div class="plan-drawer"><div class="plan-meta">Loading plan…</div></div>';
          } else if (!planState.ok) {
            planDrawerHtml = `<div class="plan-drawer"><div class="plan-error">${esc(planState.error || 'Failed to load plan.')}</div></div>`;
          } else {
            planDrawerHtml = `
              <div class="plan-drawer">
                <div class="plan-meta">${esc(planState.path || t.plan?.path || '')}</div>
                <pre class="plan-markdown">${esc(planState.content || '')}</pre>
              </div>
            `;
          }
        }

        return `
          <article class="card" data-task-id="${esc(t.id)}">
            <div class="card-head">
              <div class="card-title-group">
                <h2 class="card-title" title="${esc(t.title)}">${esc(t.title)}</h2>
              </div>
              <div class="completed-meta">
                ${t.repo ? `<span class="repo-tag">${esc(t.repo)}</span>` : ''}
                <span class="time-tag">${esc(fmtDateTime(t.completedAt))}</span>
                ${convId ? `<button class="btn" type="button" data-trace-conv="${esc(convId)}">Trace</button>` : ''}
                ${convId ? `<button class="btn btn-continue" type="button" data-continue-task="${esc(t.id)}">Continue</button>` : ''}
                <button class="btn" type="button" data-plan-task="${esc(t.id)}">
                  ${isOpen ? 'Hide Plan' : 'Plan'}
                </button>
              </div>
            </div>
            ${t.summary ? `<p class="completed-summary">${esc(t.summary)}</p>` : ''}
            <div class="trace-row">
              <span class="trace-item" title="${esc(t.plan?.path || '')}">plan <strong>${esc(planLabel)}</strong></span>
              <span class="trace-item" title="${esc(git.commit || '')}">commit <strong>${esc(commitLabel)}</strong></span>
              ${sessionLabel ? `<span class="trace-item" title="${esc(t.agent?.transcriptPath || '')}">session <strong>${esc(sessionLabel)}</strong></span>` : ''}
              ${verifHtml}
            </div>
            ${planDrawerHtml}
          </article>
        `;
      })
      .join('');

    els.stage.innerHTML = `<div class="conv-bar">${convPills}</div>${renderTraceViewer()}<div class="card-list">${cardsHtml}</div>`;

    els.stage.querySelectorAll('[data-conv-id]').forEach((btn) => {
      btn.addEventListener('click', () => {
        state.selectedConversationId = btn.dataset.convId || null;
        renderCompletedStage(true);
      });
    });

    els.stage.querySelectorAll('[data-plan-task]').forEach((btn) => {
      btn.addEventListener('click', () => toggleTaskPlan(btn.dataset.planTask));
    });

    els.stage.querySelectorAll('[data-trace-conv]').forEach((btn) => {
      btn.addEventListener('click', () => {
        const cid = btn.dataset.traceConv;
        openTrace(`conv:${cid}`, `conversation=${encodeURIComponent(cid)}`);
      });
    });
    els.stage.querySelectorAll('[data-continue-task]').forEach((btn) => {
      btn.addEventListener('click', () => {
        const t = tasks.find((x) => x.id === btn.dataset.continueTask);
        if (t) {
          launchContinue({
            conversationId: t.agent?.conversationId || '',
            repo: t.repo || '',
            cwd: t.cwd || '',
            summary: t.summary || t.title || '',
            resultUrl: '',
          });
        }
      });
    });
    bindTraceViewerEvents();
  }

  async function launchGodspeed(agent) {
    if (!agent || !agent.conversationId) return;
    try {
      const resp = await fetch('/api/agent/godspeed', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          pid: agent.pid || 0,
          conversationId: agent.conversationId,
          repo: agent.repo || '',
          cwd: agent.cwdFull || '',
        }),
      });
      const res = await resp.json();
      if (res.ok && res.run) {
        state.latestPayload.godspeedRuns = [res.run, ...(state.latestPayload.godspeedRuns || [])];
        renderStage(true);
      }
    } catch {
      // ignore transient error
    }
  }

  async function launchContinue(payload) {
    try {
      await fetch('/api/agent/continue', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      });
    } catch {
      // ignore transient error
    }
  }

  async function openResultURL(url, fallbackConvId) {
    if (url) {
      try {
        await fetch('/api/open-url', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ url }),
        });
        return;
      } catch {
        // fall through to local trace viewer
      }
    }
    if (fallbackConvId) {
      openTrace(`conv:${fallbackConvId}`, `conversation=${encodeURIComponent(fallbackConvId)}`);
    }
  }

  function renderFinRunsStrip() {
    const runs = (state.latestPayload.godspeedRuns || []).slice(0, 4);
    if (runs.length === 0) return '';
    return `
      <section class="fin-strip">
        ${runs
          .map((r) => {
            const isFin = r.status === 'fin';
            const isRunning = r.status === 'running';
            const badge = isFin ? 'FIN' : isRunning ? 'GODSPEED → /fin…' : 'ERROR';
            const cls = isFin ? 'is-fin' : isRunning ? 'is-running' : 'is-err';
            const actions = isFin
              ? `
                <div class="fin-actions">
                  <button type="button" class="btn btn-primary" data-fin-results="${esc(r.id)}">View Results</button>
                  <button type="button" class="btn btn-continue" data-fin-continue="${esc(r.id)}">Continue</button>
                </div>
              `
              : '';
            return `
              <div class="fin-row ${cls}">
                <div class="fin-info">
                  <span class="fin-badge ${cls}">${badge}</span>
                  <strong>${esc(r.repo || 'agy')}</strong>
                  <span class="time-tag">#${esc((r.conversationId || '').slice(0, 8))}</span>
                  ${r.error ? `<span class="plan-error">${esc(r.error)}</span>` : ''}
                </div>
                ${actions}
              </div>
            `;
          })
          .join('')}
      </section>
    `;
  }

  function bindFinStripEvents() {
    const runs = state.latestPayload.godspeedRuns || [];
    els.stage.querySelectorAll('[data-fin-results]').forEach((btn) => {
      btn.addEventListener('click', () => {
        const r = runs.find((x) => x.id === btn.dataset.finResults);
        if (r) openResultURL(r.resultUrl, r.conversationId);
      });
    });
    els.stage.querySelectorAll('[data-fin-continue]').forEach((btn) => {
      btn.addEventListener('click', () => {
        const r = runs.find((x) => x.id === btn.dataset.finContinue);
        if (r) {
          launchContinue({
            conversationId: r.conversationId,
            repo: r.repo,
            cwd: r.cwd,
            summary: r.summary,
            resultUrl: r.resultUrl,
          });
        }
      });
    });
  }

  function renderStage(force = false) {
    if (state.selection.type === 'view' && state.selection.id === 'preset:completed') {
      renderCompletedStage(force);
      return;
    }

    const activeAgents = getActiveAgents();
    const runs = state.latestPayload.godspeedRuns || [];
    const sig = JSON.stringify({
      sel: state.selection,
      charts: [...state.expandedCharts].sort(),
      runs: runs.slice(0, 4).map((r) => [r.id, r.status, r.resultUrl, r.error]),
      trace: [state.trace.open, state.trace.loading, state.trace.key, state.trace.turnIdx, state.trace.error],
      agents: activeAgents.map((a) => [
        a.id,
        a.header,
        a.summary,
        a.pwd,
        a.currentCmd,
        a.impliedObjective,
        a.pPercent,
        a.ctaReady,
        a.isCompleted,
        a.resultUrl,
        a.s1Status,
        a.contextTokens,
        a.metrics?.steps,
        a.metrics?.cacheHitPct,
        a.metrics?.humanPhraseCount,
        a.metrics?.filesTouched,
        a.metrics?.errorCount,
        a.impulse?.evaluatedAt,
        a.history?.length,
        a.history?.length ? a.history[a.history.length - 1].p : null,
      ]),
    });
    if (!force && sig === lastStageSig) return;
    lastStageSig = sig;

    if (activeAgents.length === 0) {
      els.stage.innerHTML = '<div class="empty-note">No live agy agents running.</div>';
      return;
    }

    const readyAgents = activeAgents.filter((a) => a.ctaReady && !a.isCompleted);
    const ctaBannerHtml =
      readyAgents.length > 0
        ? `<div class="cta-banner">
             <span class="cta-banner-dot"></span>
             <strong>${readyAgents.length} ready for Godspeed</strong>
             <span class="cta-banner-list">${esc(readyAgents.map((a) => a.repo).join(' · '))}</span>
           </div>`
        : '';

    const gridCls = activeAgents.length > 1 ? 'card-list split-grid' : 'card-list';
    const cardsHtml = activeAgents
      .map((a) => {
        const hasScore = a.pPercent !== null && a.pPercent !== undefined;
        const scoreColor = hasScore ? HUD.spectrumColor(a.pPercent) : 'var(--ink-muted)';
        const pctText = hasScore ? `${a.pPercent}%` : a.s1Status === 'scoring' ? '…' : '—';

        const pts = Array.isArray(a.history) ? a.history : [];
        let deltaHtml = '';
        if (pts.length >= 2) {
          const diff = pts[pts.length - 1].p - pts[pts.length - 2].p;
          if (diff !== 0) {
            const sign = diff > 0 ? '+' : '';
            deltaHtml = `<span class="card-delta ${diff > 0 ? 'is-up' : 'is-down'}">${sign}${diff}%</span>`;
          }
        }

        const primaryText = a.impliedObjective || a.summary || '';
        const m = a.metrics || {};
        const stats = [];
        if (m.humanPhraseCount) stats.push(`phrases ${m.humanPhraseCount}`);
        if (m.filesTouched) stats.push(`files ${m.filesTouched}`);
        if (m.errorCount) stats.push(`errs ${m.errorCount}`);
        if (a.contextTokens) stats.push(`ctx ${formatTokens(a.contextTokens)}`);
        if (m.cacheHitPct !== null && m.cacheHitPct !== undefined) stats.push(`cache ${m.cacheHitPct}%`);
        if (m.steps) stats.push(`step ${m.steps}`);
        if (a.impulse?.latencyMs) stats.push(`s1 ${(a.impulse.latencyMs / 1000).toFixed(1)}s`);

        const traceBtn =
          a.pid !== null && a.pid !== undefined
            ? `<button type="button" class="btn" data-trace-pid="${a.pid}">${state.trace.open && state.trace.key === `pid:${a.pid}` ? 'Hide Trace' : 'Trace'}</button>`
            : '';

        const activeRun = runs.find((r) => r.conversationId === a.conversationId && r.status === 'running');
        let actionBtns = '';
        if (a.isCompleted) {
          actionBtns = `
            <button type="button" class="btn btn-primary" data-card-results="${esc(a.id)}">View Results</button>
            <button type="button" class="btn btn-continue" data-card-continue="${esc(a.id)}">Continue</button>
          `;
        } else if (a.conversationId) {
          actionBtns = activeRun
            ? `<button type="button" class="btn btn-godspeed running" disabled>Running /fin…</button>`
            : `<button type="button" class="btn btn-godspeed ${a.ctaReady ? 'is-ready' : ''}" data-godspeed-agent="${esc(a.id)}" title="Launch /godspeed and apply /fin at the end">⚡ Godspeed</button>`;
        }

        const statusChip = a.isCompleted
          ? '<span class="complete-chip">COMPLETE</span>'
          : a.ctaReady
            ? '<span class="cta-chip">READY</span>'
            : '';

        const showChart = state.expandedCharts.has(a.id);

        return `
          <article class="card ${a.isCompleted ? 'card-completed' : a.ctaReady ? 'card-cta-ready' : ''} ${showChart ? 'is-chart-open' : ''}" data-pane-agent="${esc(a.id)}">
            <div class="card-main">
              ${HUD.renderVUMeter(a, showChart)}
              <div class="card-body">
                <div class="card-head">
                  <div class="card-title-group">
                    <h1 class="card-title" title="${esc(a.header)}">${esc(a.header)}</h1>
                    ${statusChip}
                    ${a.pwd ? `<span class="card-sub-chip" title="${esc(a.cwdFull || a.pwd)}">${esc(a.pwd)}</span>` : ''}
                  </div>
                  <div class="card-score">
                    ${actionBtns}
                    ${traceBtn}
                    ${deltaHtml}
                    <span class="card-pct" style="color:${a.isCompleted ? '#0369a1' : scoreColor}">${a.isCompleted ? 'DONE' : pctText}</span>
                  </div>
                </div>

                ${primaryText ? `<div class="card-objective" title="${esc(primaryText)}">${esc(primaryText)}</div>` : ''}
                ${a.currentCmd ? `<div class="card-cmd" title="${esc(a.currentCmd)}">$ ${esc(a.currentCmd)}</div>` : ''}
                ${stats.length > 0 ? `<div class="card-footer"><span>${esc(stats.join(' · '))}</span></div>` : ''}
              </div>
            </div>

            ${showChart ? `<div class="meter-chart">${HUD.renderConfidenceContextMonitor(a)}</div>` : ''}
          </article>
        `;
      })
      .join('');

    els.stage.innerHTML = `${ctaBannerHtml}${renderFinRunsStrip()}<div class="${gridCls}">${cardsHtml}</div>${renderTraceViewer()}`;

    els.stage.querySelectorAll('[data-godspeed-agent]').forEach((btn) => {
      btn.addEventListener('click', () => {
        const ag = activeAgents.find((x) => x.id === btn.dataset.godspeedAgent);
        if (ag) launchGodspeed(ag);
      });
    });
    els.stage.querySelectorAll('[data-card-results]').forEach((btn) => {
      btn.addEventListener('click', () => {
        const ag = activeAgents.find((x) => x.id === btn.dataset.cardResults);
        if (ag) openResultURL(ag.resultUrl, ag.conversationId);
      });
    });
    els.stage.querySelectorAll('[data-card-continue]').forEach((btn) => {
      btn.addEventListener('click', () => {
        const ag = activeAgents.find((x) => x.id === btn.dataset.cardContinue);
        if (ag) {
          launchContinue({
            conversationId: ag.conversationId || '',
            repo: ag.repo || '',
            cwd: ag.cwdFull || '',
            summary: ag.summary || ag.impliedObjective || '',
            resultUrl: ag.resultUrl || '',
          });
        }
      });
    });
    els.stage.querySelectorAll('[data-trace-pid]').forEach((btn) => {
      btn.addEventListener('click', () => {
        const pid = btn.dataset.tracePid;
        openTrace(`pid:${pid}`, `pid=${encodeURIComponent(pid)}`);
      });
    });
    els.stage.querySelectorAll('[data-pane-agent]').forEach((cardEl) => {
      cardEl.addEventListener('contextmenu', (e) => {
        e.preventDefault();
        const id = cardEl.dataset.paneAgent;
        if (!id) return;
        if (state.expandedCharts.has(id)) {
          state.expandedCharts.delete(id);
        } else {
          state.expandedCharts.add(id);
        }
        renderStage(true);
      });
    });
    els.stage.querySelectorAll('[data-chart-close]').forEach((btn) => {
      btn.addEventListener('click', (e) => {
        e.stopPropagation();
        const id = btn.dataset.chartClose;
        if (id && state.expandedCharts.has(id)) {
          state.expandedCharts.delete(id);
          renderStage(true);
        }
      });
    });
    bindFinStripEvents();
    bindTraceViewerEvents();
  }

  HUD.renderStage = renderStage;
})();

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
      const res = await window.illuminate.getTaskPlan(taskId);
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
    const tasks = state.latestPayload.completedTasks || [];
    const sig = JSON.stringify({
      view: 'preset:completed',
      tasks: tasks.map((t) => [t.id, t.completedAt, t.title, t.git?.shortSha, t.plan?.path]),
      plans: tasks.map((t) => {
        const p = state.expandedPlans.get(t.id);
        return p ? [t.id, p.open, p.loading, p.ok, p.error || '', p.content?.length || 0] : [t.id, false];
      }),
    });
    if (!force && sig === lastStageSig) return;
    lastStageSig = sig;

    els.paneGrid.className = 'pane-grid completed-grid';

    if (tasks.length === 0) {
      els.paneGrid.innerHTML =
        '<div class="agent-pane"><div class="session-header">No completed tasks logged yet. Run `illuminate complete --title "..." --summary "..."`.</div></div>';
      return;
    }

    els.paneGrid.innerHTML = `<div class="completed-list">${tasks
      .map((t) => {
        const planState = state.expandedPlans.get(t.id);
        const isOpen = Boolean(planState?.open);
        const planLabel = t.plan?.title || basename(t.plan?.path) || 'none linked';
        const convShort = t.agent?.conversationId ? t.agent.conversationId.slice(0, 8) : '';
        const sessionLabel = [
          t.agent?.kind || 'agent',
          convShort ? `#${convShort}` : '',
          t.agent?.transcriptPath ? basename(t.agent.transcriptPath) : '',
        ]
          .filter(Boolean)
          .join(' · ');

        const git = t.git || {};
        const diffStat =
          git.filesChanged || git.insertions || git.deletions
            ? `${git.filesChanged || 0}f (+${git.insertions || 0}/-${git.deletions || 0})`
            : '';
        const commitLabel = git.shortSha
          ? `${git.shortSha}${git.branch ? ` (${git.branch})` : ''}${diffStat ? ` · ${diffStat}` : ''}`
          : 'none';

        const verif = Array.isArray(t.verification) ? t.verification : [];
        const verifHtml =
          verif.length > 0
            ? verif.map((v) => `<span class="verify-chip">${esc(v)}</span>`).join('')
            : '<span class="trace-muted">none</span>';

        let planDrawerHtml = '';
        if (isOpen) {
          if (planState.loading) {
            planDrawerHtml = '<div class="plan-drawer"><div class="plan-meta">Loading implementation plan…</div></div>';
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
          <article class="completed-card" data-task-id="${esc(t.id)}">
            <div class="completed-head">
              <div class="completed-title-wrap">
                <span class="completed-status">${esc(t.status || 'completed')}</span>
                <h2 class="completed-title" title="${esc(t.title)}">${esc(t.title)}</h2>
              </div>
              <div class="completed-head-right">
                <span class="completed-repo">${esc(t.repo || '—')}</span>
                <span class="completed-time">${esc(fmtDateTime(t.completedAt))}</span>
                <button class="micro-btn btn-view-plan" type="button" data-plan-task="${esc(t.id)}">
                  ${isOpen ? 'HIDE PLAN' : 'VIEW PLAN'}
                </button>
              </div>
            </div>
            ${t.summary ? `<p class="completed-summary">${esc(t.summary)}</p>` : ''}
            <div class="trace-chain">
              <div class="trace-node" title="${esc(t.plan?.path || 'No plan linked')}">
                <span class="trace-k">PLAN</span>
                <span class="trace-v">${esc(planLabel)}</span>
              </div>
              <span class="trace-arrow">→</span>
              <div class="trace-node" title="${esc(t.agent?.transcriptPath || t.agent?.conversationId || '')}">
                <span class="trace-k">SESSION</span>
                <span class="trace-v mono">${esc(sessionLabel || '—')}</span>
              </div>
              <span class="trace-arrow">→</span>
              <div class="trace-node" title="${esc(git.commit || '')}">
                <span class="trace-k">COMMIT</span>
                <span class="trace-v mono">${esc(commitLabel)}</span>
              </div>
              <span class="trace-arrow">→</span>
              <div class="trace-node trace-verify">
                <span class="trace-k">VERIFY</span>
                <span class="trace-v">${verifHtml}</span>
              </div>
            </div>
            ${planDrawerHtml}
          </article>
        `;
      })
      .join('')}</div>`;

    els.paneGrid.querySelectorAll('[data-plan-task]').forEach((btn) => {
      btn.addEventListener('click', () => toggleTaskPlan(btn.dataset.planTask));
    });
  }

  function renderStage(force = false) {
    if (state.selection.type === 'view' && state.selection.id === 'preset:completed') {
      renderCompletedStage(force);
      return;
    }

    const activeAgents = getActiveAgents();
    const sig = JSON.stringify({
      sel: state.selection,
      agents: activeAgents.map((a) => [
        a.id,
        a.header,
        a.summary,
        a.pwd,
        a.currentCmd,
        a.impliedObjective,
        a.role,
        a.pPercent,
        a.s1Status,
        a.contextTokens,
        a.metrics?.steps,
        a.metrics?.totalTokens,
        a.metrics?.cacheHitPct,
        a.impulse?.evaluatedAt,
        a.history?.length,
        a.history?.length ? a.history[a.history.length - 1].p : null,
      ]),
    });
    if (!force && sig === lastStageSig) return;
    lastStageSig = sig;

    els.paneGrid.className = 'pane-grid completed-grid';

    if (activeAgents.length === 0) {
      els.paneGrid.innerHTML = '<div class="agent-pane"><div class="session-header">No live agents running.</div></div>';
      return;
    }

    els.paneGrid.innerHTML = `<div class="completed-list">${activeAgents
      .map((a) => {
        const m = a.metrics || {};
        const ctxStr = a.contextTokens ? `ctx ${formatTokens(a.contextTokens)} · ` : '';
        const cacheStr =
          m.cacheHitPct !== null && m.cacheHitPct !== undefined ? `cache ${m.cacheHitPct}%` : 'cache —';
        const latStr = a.impulse?.latencyMs ? ` · s1 ${(a.impulse.latencyMs / 1000).toFixed(1)}s` : '';
        const footerLeft = `${ctxStr}${cacheStr} · ${formatTokens(m.totalTokens)} tok · step ${m.steps || 0}${latStr}`;

        return `
          <article class="agent-pane" data-pane-agent="${esc(a.id)}">
            <div class="left-col">
              <div class="pane-head-row">
                <h1 class="session-header" title="${esc(a.header)}">${esc(a.header)}</h1>
              </div>

              <dl class="meta-list">
                <div class="meta-row"><dt>Summary -</dt><dd title="${esc(a.summary)}">${esc(a.summary)}</dd></div>
                <div class="meta-row"><dt>PWD -</dt><dd title="${esc(a.cwdFull || a.pwd)}">${esc(a.pwd)}</dd></div>
                <div class="meta-row"><dt>Current CMD -</dt><dd class="mono" title="${esc(a.currentCmd)}">${esc(a.currentCmd)}</dd></div>
                <div class="meta-row"><dt>Implied Objective -</dt><dd title="${esc(a.impliedObjective)}">${esc(a.impliedObjective)}</dd></div>
                <div class="meta-row"><dt>Role -</dt><dd>${esc(a.role)}</dd></div>
              </dl>

              ${HUD.renderConfidenceContextMonitor(a)}
            </div>

            <footer class="pane-footer">
              <span>${footerLeft}</span>
              <span>${esc(a.fileName || '')}</span>
            </footer>
          </article>
        `;
      })
      .join('')}</div>`;
  }

  HUD.renderStage = renderStage;
})();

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
          : `${c.agentKind || 'agent'} #${c.conversationId.slice(0, 8)}`;
        const active = selConv === c.conversationId ? 'active' : '';
        return `<button type="button" class="conv-pill ${active}" data-conv-id="${esc(c.conversationId)}" title="${esc(c.conversationId)}">${esc(label)} (${(c.tasks || []).length})</button>`;
      }),
    ].join('');

    const cardsHtml = tasks
      .map((t) => {
        const planState = state.expandedPlans.get(t.id);
        const isOpen = Boolean(planState?.open);
        const planLabel = t.plan?.title || basename(t.plan?.path) || '—';
        const convShort = t.agent?.conversationId ? t.agent.conversationId.slice(0, 8) : '';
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

    els.stage.innerHTML = `<div class="conv-bar">${convPills}</div><div class="card-list">${cardsHtml}</div>`;

    els.stage.querySelectorAll('[data-conv-id]').forEach((btn) => {
      btn.addEventListener('click', () => {
        state.selectedConversationId = btn.dataset.convId || null;
        renderCompletedStage(true);
      });
    });

    els.stage.querySelectorAll('[data-plan-task]').forEach((btn) => {
      btn.addEventListener('click', () => toggleTaskPlan(btn.dataset.planTask));
    });
  }

  function renderStage(force = false) {
    if (state.selection.type === 'view' && state.selection.id === 'preset:completed') {
      renderCompletedStage(force);
      return;
    }

    const activeAgents = getActiveAgents();
    const swarmMsgs = state.latestPayload.swarmMessages || [];
    const sig = JSON.stringify({
      sel: state.selection,
      swarmLen: swarmMsgs.length,
      lastSwarmId: swarmMsgs.length ? swarmMsgs[swarmMsgs.length - 1].id : null,
      agents: activeAgents.map((a) => [
        a.id,
        a.header,
        a.summary,
        a.pwd,
        a.currentCmd,
        a.impliedObjective,
        a.pPercent,
        a.ctaReady,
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
      els.stage.innerHTML = '<div class="empty-note">No live agents running.</div>';
      return;
    }

    const readyAgents = activeAgents.filter((a) => a.ctaReady);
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

        return `
          <article class="card ${a.ctaReady ? 'card-cta-ready' : ''}" data-pane-agent="${esc(a.id)}">
            <div class="card-head">
              <div class="card-title-group">
                <h1 class="card-title" title="${esc(a.header)}">${esc(a.header)}</h1>
                ${a.ctaReady ? '<span class="cta-chip">READY</span>' : ''}
                ${a.pwd ? `<span class="card-sub-chip" title="${esc(a.cwdFull || a.pwd)}">${esc(a.pwd)}</span>` : ''}
              </div>
              <div class="card-score">
                ${deltaHtml}
                <span class="card-pct" style="color:${scoreColor}">${pctText}</span>
              </div>
            </div>

            ${primaryText ? `<div class="card-objective" title="${esc(primaryText)}">${esc(primaryText)}</div>` : ''}
            ${a.currentCmd ? `<div class="card-cmd" title="${esc(a.currentCmd)}">$ ${esc(a.currentCmd)}</div>` : ''}

            <div class="meter-row">
              ${HUD.renderVUMeter(a)}
              <div class="meter-chart">${HUD.renderConfidenceContextMonitor(a)}</div>
            </div>

            ${stats.length > 0 ? `<div class="card-footer"><span>${esc(stats.join(' · '))}</span></div>` : ''}
          </article>
        `;
      })
      .join('');

    const swarmHtml =
      swarmMsgs.length > 0
        ? `<section class="swarm-panel">
             <div class="swarm-head">SWARM COMMS (${swarmMsgs.length})</div>
             <div class="swarm-list">
               ${swarmMsgs
                 .slice(-6)
                 .map(
                   (m) =>
                     `<div class="swarm-row"><span class="swarm-tag">${esc(m.swarmId)}</span> <strong>${esc(m.from)} → ${esc(m.to)}</strong> <span class="swarm-kind">[${esc(m.kind)}]</span> ${esc(m.body)}</div>`
                 )
                 .join('')}
             </div>
           </section>`
        : '';

    els.stage.innerHTML = `${ctaBannerHtml}<div class="${gridCls}">${cardsHtml}</div>${swarmHtml}`;
  }

  HUD.renderStage = renderStage;
})();

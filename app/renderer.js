const els = {
  pulseDot: document.getElementById('pulseDot'),
  agentCountBadge: document.getElementById('agentCountBadge'),
  modeTopBtn: document.getElementById('modeTopBtn'),
  pickFileBtn: document.getElementById('pickFileBtn'),
  settingsBtn: document.getElementById('settingsBtn'),
  closeBtn: document.getElementById('closeBtn'),
  agentList: document.getElementById('agentList'),
  viewList: document.getElementById('viewList'),
  quickSplitBtn: document.getElementById('quickSplitBtn'),
  stage: document.getElementById('stage'),
  paneGrid: document.getElementById('paneGrid'),
  dropZones: document.getElementById('dropZones'),
  settingsPanel: document.getElementById('settingsPanel'),
  closeSettingsBtn: document.getElementById('closeSettingsBtn'),
  whyPanel: document.getElementById('whyPanel'),
  whyTitle: document.getElementById('whyTitle'),
  whyBody: document.getElementById('whyBody'),
  closeWhyBtn: document.getElementById('closeWhyBtn'),
  optAlwaysOnTop: document.getElementById('optAlwaysOnTop'),
  optAllWorkspaces: document.getElementById('optAllWorkspaces'),
  optShowIdle: document.getElementById('optShowIdle'),
  optLoopThreshold: document.getElementById('optLoopThreshold'),
  optPollMs: document.getElementById('optPollMs'),
};

let latestPayload = { mode: 'AUTO', agents: [], liveCount: 0, settings: {} };
let selection = { type: 'agent', id: null }; // { type: 'agent', id } | { type: 'view', id }
let customViews = []; // [{ id, name, layout: 'cols'|'rows', agentIds: [id1, id2, ...] }]
let nextViewCounter = 1;
let draggedAgentId = null;
let whyAgentId = null;

function esc(str) {
  return String(str ?? '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;');
}

function formatTokens(n) {
  if (!n) return '0 tok';
  if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(1)}M tok`;
  if (n >= 1_000) return `${(n / 1_000).toFixed(1)}k tok`;
  return `${n} tok`;
}

function getAgentById(id) {
  return (latestPayload.agents || []).find((a) => a.id === id) || null;
}

function getActiveAgentIds() {
  const agents = latestPayload.agents || [];
  if (agents.length === 0) return [];

  if (selection.type === 'view') {
    const view = customViews.find((v) => v.id === selection.id);
    if (view) {
      const resolved = view.agentIds.filter((id) => Boolean(getAgentById(id)));
      if (resolved.length > 0) return resolved;
    }
  }

  if (selection.type === 'agent' && selection.id && getAgentById(selection.id)) {
    return [selection.id];
  }

  selection = { type: 'agent', id: agents[0].id };
  return [agents[0].id];
}

function shortPsLabel(agent) {
  if (!agent) return '?';
  return agent.pid ? `PS ${agent.pid}` : agent.repo || agent.kind;
}

function createSplitView(droppedId, dropPosition) {
  const currentIds = getActiveAgentIds();
  let nextIds = [];

  if (currentIds.length === 0) {
    nextIds = [droppedId];
  } else if (currentIds.includes(droppedId) && currentIds.length === 1) {
    // Dragging the same single agent onto itself: pair with another detected agent if available
    const other = (latestPayload.agents || []).find((a) => a.id !== droppedId);
    nextIds = other
      ? dropPosition === 'left'
        ? [droppedId, other.id]
        : [other.id, droppedId]
      : [droppedId];
  } else {
    const filtered = currentIds.filter((id) => id !== droppedId);
    nextIds = dropPosition === 'left' ? [droppedId, ...filtered] : [...filtered, droppedId];
    nextIds = nextIds.slice(0, 4);
  }

  const layout = dropPosition === 'bottom' ? 'rows' : 'cols';
  const labels = nextIds.map((id) => shortPsLabel(getAgentById(id)));
  const viewName = labels.join(' + ');

  // Reuse if exact same split view already exists
  const existing = customViews.find(
    (v) => v.layout === layout && v.agentIds.join('|') === nextIds.join('|')
  );
  if (existing) {
    selection = { type: 'view', id: existing.id };
  } else {
    const view = {
      id: `view:${nextViewCounter++}`,
      name: viewName,
      layout,
      agentIds: nextIds,
    };
    customViews.push(view);
    selection = { type: 'view', id: view.id };
  }

  if (nextIds.length >= 2 && layout === 'cols') {
    window.illuminate.ensureWidth(1040);
  }
  renderAll();
}

function removePaneFromActiveView(agentIdToRemove) {
  if (selection.type !== 'view') return;
  const idx = customViews.findIndex((v) => v.id === selection.id);
  if (idx === -1) return;
  const view = customViews[idx];
  view.agentIds = view.agentIds.filter((id) => id !== agentIdToRemove);

  if (view.agentIds.length <= 1) {
    const remaining = view.agentIds[0] || latestPayload.agents?.[0]?.id || null;
    customViews.splice(idx, 1);
    selection = { type: 'agent', id: remaining };
  } else {
    view.name = view.agentIds.map((id) => shortPsLabel(getAgentById(id))).join(' + ');
  }
  renderAll();
}

function renderSidebar() {
  const agents = latestPayload.agents || [];
  const activeIds = new Set(getActiveAgentIds());

  // 1. Detected Agents list
  if (agents.length === 0) {
    els.agentList.innerHTML = '<div class="empty-views">No active agents detected yet.</div>';
  } else {
    els.agentList.innerHTML = agents
      .map((a) => {
        const isSelected = selection.type === 'agent' && selection.id === a.id;
        const inSplit = selection.type === 'view' && activeIds.has(a.id);
        return `
          <div
            class="side-item ${isSelected ? 'active' : ''}"
            draggable="true"
            data-agent-id="${esc(a.id)}"
            title="Click to switch · Drag onto stage to split screen"
          >
            <div class="side-item-main">
              <div class="side-item-top">
                <span class="status-dot ${a.isLive ? 'live' : ''}"></span>
                <span class="side-title">${esc(a.sidebarLabel)}</span>
              </div>
              <span class="side-sub">${esc(a.repo)}${inSplit ? ' · in view' : ''}</span>
            </div>
            <span class="side-pct tone-${esc(a.tone)}">${a.pPercent}%</span>
          </div>
        `;
      })
      .join('');
  }

  // Bind click + drag events on agent items
  els.agentList.querySelectorAll('.side-item').forEach((el) => {
    const id = el.dataset.agentId;
    el.addEventListener('click', () => {
      selection = { type: 'agent', id };
      renderAll();
    });
    el.addEventListener('dragstart', (ev) => {
      draggedAgentId = id;
      el.classList.add('dragging');
      ev.dataTransfer.effectAllowed = 'copyMove';
      ev.dataTransfer.setData('text/plain', id);
      els.dropZones.classList.remove('hidden');
    });
    el.addEventListener('dragend', () => {
      draggedAgentId = null;
      el.classList.remove('dragging');
      els.dropZones.classList.add('hidden');
      els.dropZones.querySelectorAll('.drop-zone').forEach((z) => z.classList.remove('over'));
    });
  });

  // 2. Custom Split Views list
  if (customViews.length === 0) {
    els.viewList.innerHTML =
      '<div class="empty-views">Drag an agent onto the stage to create a split view tab</div>';
  } else {
    els.viewList.innerHTML = customViews
      .map((v) => {
        const isSelected = selection.type === 'view' && selection.id === v.id;
        return `
          <div class="side-item ${isSelected ? 'active' : ''}" data-view-id="${esc(v.id)}">
            <div class="side-item-main">
              <div class="side-item-top">
                <span class="side-title">⊞ ${esc(v.name)}</span>
              </div>
              <span class="side-sub">${v.agentIds.length} panes · ${v.layout === 'rows' ? 'stacked' : 'side-by-side'}</span>
            </div>
            <button class="view-close" data-close-view="${esc(v.id)}" title="Close custom view">×</button>
          </div>
        `;
      })
      .join('');

    els.viewList.querySelectorAll('.side-item').forEach((el) => {
      el.addEventListener('click', (ev) => {
        if (ev.target.closest('.view-close')) return;
        selection = { type: 'view', id: el.dataset.viewId };
        const view = customViews.find((v) => v.id === el.dataset.viewId);
        if (view && view.agentIds.length >= 2 && view.layout === 'cols') {
          window.illuminate.ensureWidth(1040);
        }
        renderAll();
      });
    });

    els.viewList.querySelectorAll('.view-close').forEach((btn) => {
      btn.addEventListener('click', (ev) => {
        ev.stopPropagation();
        const vid = btn.dataset.closeView;
        customViews = customViews.filter((v) => v.id !== vid);
        if (selection.type === 'view' && selection.id === vid) {
          selection = { type: 'agent', id: latestPayload.agents?.[0]?.id || null };
        }
        renderAll();
      });
    });
  }
}

function renderStage() {
  const activeIds = getActiveAgentIds();
  const activeAgents = activeIds.map(getAgentById).filter(Boolean);
  const isSplit = selection.type === 'view' && activeAgents.length >= 2;
  const activeView = selection.type === 'view' ? customViews.find((v) => v.id === selection.id) : null;

  els.paneGrid.className = 'pane-grid';
  if (activeAgents.length >= 3) {
    els.paneGrid.classList.add('split-quad');
  } else if (activeAgents.length === 2) {
    els.paneGrid.classList.add(activeView?.layout === 'rows' ? 'split-rows' : 'split-cols');
  }

  if (activeAgents.length === 0) {
    els.paneGrid.innerHTML =
      '<div class="agent-pane"><div class="session-header">Waiting for active agent transcripts…</div></div>';
    return;
  }

  const modeLabel = latestPayload.mode || 'AUTO';

  els.paneGrid.innerHTML = activeAgents
    .map((a) => {
      const pct = Math.max(4, Math.min(100, a.pPercent || 0));
      const m = a.metrics || {};
      let footerLeft;
      if (a.category === 'local_model') {
        const gb = m.rssMb ? `${(m.rssMb / 1024).toFixed(1)} GB` : '—';
        footerLeft = `CPU ${(m.cpuPct || 0).toFixed(1)}% · ${gb} (${(m.memPct || 0).toFixed(0)}%) · ${esc(a.s1bState)}`;
      } else {
        const cacheStr =
          m.cacheHitPct !== null && m.cacheHitPct !== undefined ? `cache ${m.cacheHitPct}%` : 'cache —';
        footerLeft = `${cacheStr} · ${formatTokens(m.totalTokens)} · step ${m.steps || 0} · ${esc(a.s1bState)}`;
      }
      return `
        <article class="agent-pane" data-pane-agent="${esc(a.id)}">
          <div class="pane-body">
            <div class="left-col">
              <div class="pane-head-row">
                <h1 class="session-header" title="${esc(a.header)}">${esc(a.header)}</h1>
                <div class="pane-tools">
                  <button class="micro-btn pane-why" data-why-agent="${esc(a.id)}" title="Inspect score breakdown">WHY?</button>
                  ${
                    isSplit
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
              <div class="gauge-track">
                <div class="gauge-fill tone-${esc(a.tone)}" style="height: ${pct}%"></div>
                <span class="gauge-pct">${a.pPercent}%</span>
              </div>
              <div class="gauge-label">${a.category === 'local_model' ? 'LOCAL S1' : 'ONE-SHOT'}</div>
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

  els.paneGrid.querySelectorAll('.pane-why').forEach((btn) => {
    btn.addEventListener('click', () => {
      whyAgentId = btn.dataset.whyAgent;
      els.settingsPanel.classList.add('hidden');
      els.whyPanel.classList.remove('hidden');
      renderBreakdown();
    });
  });

  els.paneGrid.querySelectorAll('.pane-remove').forEach((btn) => {
    btn.addEventListener('click', () => removePaneFromActiveView(btn.dataset.removePane));
  });

  els.paneGrid.querySelectorAll('[data-toggle-mode]').forEach((btn) => {
    btn.addEventListener('click', async () => {
      const next = await window.illuminate.toggleMode();
      handlePayload(next);
    });
  });
}

function renderBreakdown() {
  const agent = getAgentById(whyAgentId) || getAgentById(getActiveAgentIds()[0]);
  if (!agent) return;
  els.whyTitle.textContent = `SCORE BREAKDOWN · ${agent.sidebarLabel}`;
  const b = agent.scoreBreakdown;
  if (!b) {
    els.whyBody.textContent =
      'DEMO mode replays a scripted multi-agent trajectory arc. Switch DEMO -> AUTO for live transcript breakdowns.';
    return;
  }

  const fmtDelta = (d) => `${d >= 0 ? '+' : ''}${d}`;
  const chips = (arr) =>
    arr.length === 0
      ? '<span class="why-chip">none</span>'
      : arr
          .map(
            (r) =>
              `<span class="why-chip ${r.delta >= 0 ? 'pos' : 'neg'}">${esc(r.label)} (${fmtDelta(r.delta)})</span>`
          )
          .join('');

  els.whyBody.innerHTML = `
    <div><strong>S1-A prompt base:</strong> sigmoid(${b.baseLogit}) = <strong>${Math.round(b.baseProb * 100)}%</strong></div>
    <div class="why-chip-row">${chips(b.promptSignals || [])}</div>
    <div><strong>S1-B live adjustments:</strong></div>
    <div class="why-chip-row">${chips(b.trajectoryAdjustments || [])}</div>
    <div><strong>Final P(one-shot):</strong> <strong>${agent.pPercent}%</strong> (clamped 8%–96%)</div>
  `;
}

function syncSettingsUI(s) {
  if (!s) return;
  els.optAlwaysOnTop.checked = Boolean(s.alwaysOnTop);
  els.optAllWorkspaces.checked = Boolean(s.allWorkspaces);
  els.optShowIdle.checked = Boolean(s.showIdleTranscripts);
  els.optLoopThreshold.value = String(s.loopThreshold || 3);
  els.optPollMs.value = String(s.pollIntervalMs || 1000);
}

function renderAll() {
  const mode = latestPayload.mode || 'AUTO';
  els.modeTopBtn.textContent = mode;
  els.modeTopBtn.classList.toggle('is-demo', mode === 'DEMO');
  els.pulseDot.classList.toggle('demo', mode === 'DEMO');
  els.agentCountBadge.textContent = `${latestPayload.liveCount || 0} live`;

  renderSidebar();
  renderStage();
  if (!els.whyPanel.classList.contains('hidden')) renderBreakdown();
}

function handlePayload(payload) {
  if (!payload || !payload.ok) return;
  latestPayload = payload;
  if (payload.settings) syncSettingsUI(payload.settings);
  renderAll();
}

// Drop-zone wiring for drag-to-split
els.dropZones.querySelectorAll('.drop-zone').forEach((zone) => {
  zone.addEventListener('dragover', (ev) => {
    ev.preventDefault();
    ev.dataTransfer.dropEffect = 'copy';
    zone.classList.add('over');
  });
  zone.addEventListener('dragleave', () => {
    zone.classList.remove('over');
  });
  zone.addEventListener('drop', (ev) => {
    ev.preventDefault();
    zone.classList.remove('over');
    els.dropZones.classList.add('hidden');
    const droppedId = ev.dataTransfer.getData('text/plain') || draggedAgentId;
    if (droppedId) createSplitView(droppedId, zone.dataset.drop);
  });
});

// Quick split button (pairs top 2 detected agents in 1 click)
els.quickSplitBtn.addEventListener('click', () => {
  const agents = latestPayload.agents || [];
  if (agents.length < 2) return;
  const current = getActiveAgentIds()[0] || agents[0].id;
  const second = agents.find((a) => a.id !== current) || agents[1];
  selection = { type: 'agent', id: current };
  createSplitView(second.id, 'right');
});

// Topbar & settings controls
els.modeTopBtn.addEventListener('click', async () => {
  const next = await window.illuminate.toggleMode();
  selection = { type: 'agent', id: next.agents?.[0]?.id || null };
  handlePayload(next);
});

els.pickFileBtn.addEventListener('click', async () => {
  const next = await window.illuminate.pickTranscript();
  handlePayload(next);
});

els.settingsBtn.addEventListener('click', () => {
  els.whyPanel.classList.add('hidden');
  els.settingsPanel.classList.toggle('hidden');
});

els.closeSettingsBtn.addEventListener('click', () => {
  els.settingsPanel.classList.add('hidden');
});

els.closeWhyBtn.addEventListener('click', () => {
  els.whyPanel.classList.add('hidden');
});

async function savePatch(patch) {
  const updated = await window.illuminate.updateSettings(patch);
  syncSettingsUI(updated);
}

els.optAlwaysOnTop.addEventListener('change', () =>
  savePatch({ alwaysOnTop: els.optAlwaysOnTop.checked })
);
els.optAllWorkspaces.addEventListener('change', () =>
  savePatch({ allWorkspaces: els.optAllWorkspaces.checked })
);
els.optShowIdle.addEventListener('change', () =>
  savePatch({ showIdleTranscripts: els.optShowIdle.checked })
);
els.optLoopThreshold.addEventListener('change', () =>
  savePatch({ loopThreshold: Number(els.optLoopThreshold.value) })
);
els.optPollMs.addEventListener('change', () =>
  savePatch({ pollIntervalMs: Number(els.optPollMs.value) })
);

els.closeBtn.addEventListener('click', () => {
  window.illuminate.closeApp();
});

window.illuminate.onState(handlePayload);
window.illuminate.requestState().then(handlePayload);
window.illuminate.getSettings().then(syncSettingsUI);

const els = {
  pulseDot: document.getElementById('pulseDot'),
  agentCountBadge: document.getElementById('agentCountBadge'),
  filterInput: document.getElementById('filterInput'),
  sortSelect: document.getElementById('sortSelect'),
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
  optLoopThreshold: document.getElementById('optLoopThreshold'),
  optPollMs: document.getElementById('optPollMs'),
};

const PRESET_VIEWS = [
  { id: 'preset:all', name: 'All Agents', sub: 'all live processes' },
  { id: 'preset:local', name: 'Local Only', sub: 'ollama / llama.cpp / mlx' },
];

let latestPayload = { mode: 'AUTO', agents: [], liveCount: 0, settings: {} };
let selection = { type: 'view', id: 'preset:all' }; // default to All Agents preset
let customViews = []; // [{ id, name, layout: 'cols'|'rows', agentIds: [id1, id2, ...] }]
let nextViewCounter = 1;
let filterText = '';
let sortBy = 'recent'; // 'recent' | 'context'
let draggedAgentId = null;
let whyAgentId = null;
const paneMeterView = new Map(); // agentId -> 'bar' | 'series'

function esc(str) {
  return String(str ?? '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;');
}

function formatTokens(n) {
  if (!n) return '0';
  if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(1)}M`;
  if (n >= 1_000) return `${(n / 1_000).toFixed(1)}k`;
  return String(n);
}

function getAgentById(id) {
  return (latestPayload.agents || []).find((a) => a.id === id) || null;
}

function getFilteredSortedAgents(list = latestPayload.agents || []) {
  const q = filterText.trim().toLowerCase();
  const filtered = q
    ? list.filter((a) => {
        const hay = `${a.header} ${a.repo} ${a.kind} ${a.role} ${a.currentCmd} ${a.impliedObjective} ${a.pid || ''}`.toLowerCase();
        return hay.includes(q);
      })
    : [...list];

  filtered.sort((a, b) => {
    if (sortBy === 'context') {
      const ctxDiff = (b.contextTokens || 0) - (a.contextTokens || 0);
      if (ctxDiff !== 0) return ctxDiff;
      const tokDiff = (b.metrics?.totalTokens || 0) - (a.metrics?.totalTokens || 0);
      if (tokDiff !== 0) return tokDiff;
    }
    const timeDiff = (b.lastActiveMs || 0) - (a.lastActiveMs || 0);
    if (timeDiff !== 0) return timeDiff;
    return (b.pid || 0) - (a.pid || 0);
  });

  return filtered;
}

function getActiveAgents() {
  const visible = getFilteredSortedAgents();

  if (selection.type === 'view') {
    if (selection.id === 'preset:all') {
      return visible;
    }
    if (selection.id === 'preset:local') {
      return visible.filter((a) => a.category === 'local_model');
    }
    const view = customViews.find((v) => v.id === selection.id);
    if (view) {
      return view.agentIds.map(getAgentById).filter(Boolean);
    }
  }

  if (selection.type === 'agent' && selection.id) {
    const a = getAgentById(selection.id);
    if (a) return [a];
  }

  return visible.slice(0, 1);
}

function shortPsLabel(agent) {
  if (!agent) return '?';
  return agent.pid ? `PS ${agent.pid}` : agent.repo || agent.kind;
}

function createSplitView(droppedId, dropPosition) {
  const currentIds = getActiveAgents().map((a) => a.id);
  let nextIds = [];

  if (currentIds.length === 0) {
    nextIds = [droppedId];
  } else if (currentIds.includes(droppedId) && currentIds.length === 1) {
    const other = getFilteredSortedAgents().find((a) => a.id !== droppedId);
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
  const viewName = nextIds.map((id) => shortPsLabel(getAgentById(id))).join(' + ');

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
  if (selection.type !== 'view' || selection.id.startsWith('preset:')) return;
  const idx = customViews.findIndex((v) => v.id === selection.id);
  if (idx === -1) return;
  const view = customViews[idx];
  view.agentIds = view.agentIds.filter((id) => id !== agentIdToRemove);

  if (view.agentIds.length <= 1) {
    const remaining = view.agentIds[0] || null;
    customViews.splice(idx, 1);
    selection = remaining ? { type: 'agent', id: remaining } : { type: 'view', id: 'preset:all' };
  } else {
    view.name = view.agentIds.map((id) => shortPsLabel(getAgentById(id))).join(' + ');
  }
  renderAll();
}

function renderSidebar() {
  const agents = getFilteredSortedAgents();
  const activeIds = new Set(getActiveAgents().map((a) => a.id));

  // 1. Detected Agents list (filtered + sorted)
  if (agents.length === 0) {
    els.agentList.innerHTML = `<div class="empty-views">${
      filterText.trim() ? 'No agents match filter.' : 'No live agents detected.'
    }</div>`;
  } else {
    els.agentList.innerHTML = agents
      .map((a) => {
        const isSelected = selection.type === 'agent' && selection.id === a.id;
        const inView = selection.type === 'view' && activeIds.has(a.id);
        const ctxChip = a.contextTokens ? ` · ${formatTokens(a.contextTokens)} ctx` : '';
        return `
          <div
            class="side-item ${isSelected ? 'active' : ''}"
            draggable="true"
            data-agent-id="${esc(a.id)}"
            title="Click to focus · Drag onto stage to split screen"
          >
            <div class="side-item-main">
              <div class="side-item-top">
                <span class="status-dot ${a.isLive ? 'live' : ''}"></span>
                <span class="side-title">${esc(a.sidebarLabel)}</span>
              </div>
              <span class="side-sub">${esc(a.repo)}${ctxChip}${inView ? ' · shown' : ''}</span>
            </div>
            <span class="side-pct tone-${esc(a.tone)}">${a.pPercent !== null && a.pPercent !== undefined ? `${a.pPercent}%` : '—'}</span>
          </div>
        `;
      })
      .join('');
  }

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

  // 2. Preset Views + Custom Split Views
  const allCount = agents.length;
  const localCount = agents.filter((a) => a.category === 'local_model').length;

  const presetHtml = PRESET_VIEWS.map((p) => {
    const isSelected = selection.type === 'view' && selection.id === p.id;
    const count = p.id === 'preset:local' ? localCount : allCount;
    return `
      <div class="side-item ${isSelected ? 'active' : ''}" data-view-id="${esc(p.id)}">
        <div class="side-item-main">
          <div class="side-item-top">
            <span class="side-title">⊞ ${esc(p.name)}</span>
          </div>
          <span class="side-sub">${esc(p.sub)}</span>
        </div>
        <span class="side-pct tone-good">${count}</span>
      </div>
    `;
  }).join('');

  const customHtml = customViews
    .map((v) => {
      const isSelected = selection.type === 'view' && selection.id === v.id;
      return `
        <div class="side-item ${isSelected ? 'active' : ''}" data-view-id="${esc(v.id)}">
          <div class="side-item-main">
            <div class="side-item-top">
              <span class="side-title">◫ ${esc(v.name)}</span>
            </div>
            <span class="side-sub">${v.agentIds.length} panes · ${v.layout === 'rows' ? 'stacked' : 'split'}</span>
          </div>
          <button class="view-close" data-close-view="${esc(v.id)}" title="Close custom view">×</button>
        </div>
      `;
    })
    .join('');

  els.viewList.innerHTML = presetHtml + customHtml;

  els.viewList.querySelectorAll('.side-item').forEach((el) => {
    el.addEventListener('click', (ev) => {
      if (ev.target.closest('.view-close')) return;
      const vid = el.dataset.viewId;
      selection = { type: 'view', id: vid };
      const shown = getActiveAgents();
      const custom = customViews.find((v) => v.id === vid);
      if (shown.length >= 2 && (!custom || custom.layout === 'cols')) {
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
        selection = { type: 'view', id: 'preset:all' };
      }
      renderAll();
    });
  });
}

function renderTimeSeriesSvg(agent) {
  const W = 124;
  const H = 128;
  const pts = Array.isArray(agent.history) ? agent.history : [];
  if (pts.length === 0 || agent.pPercent === null || agent.pPercent === undefined) {
    return `
      <svg class="ts-svg" viewBox="0 0 ${W} ${H}" preserveAspectRatio="none">
        <text x="${W / 2}" y="${H / 2 + 3}" text-anchor="middle" fill="rgba(255,255,255,0.45)" font-size="9.5" font-family="SF Mono, monospace">no data</text>
      </svg>
    `;
  }
  const padL = 22;
  const padR = 7;
  const padT = 16;
  const padB = 16;
  const plotW = W - padL - padR;
  const plotH = H - padT - padB;

  const strokeColor =
    agent.tone === 'bad' ? '#ff5c5c' : agent.tone === 'warn' ? '#facc15' : '#22d648';
  const fillColor =
    agent.tone === 'bad'
      ? 'rgba(255,92,92,0.22)'
      : agent.tone === 'warn'
        ? 'rgba(250,204,21,0.22)'
        : 'rgba(34,214,72,0.22)';

  const coords = pts.map((pt, i) => {
    const x = pts.length === 1 ? padL + plotW / 2 : padL + (i / (pts.length - 1)) * plotW;
    const y = padT + (1 - Math.max(0, Math.min(100, pt.p)) / 100) * plotH;
    return [Number(x.toFixed(1)), Number(y.toFixed(1))];
  });

  const linePoints = coords.map(([x, y]) => `${x},${y}`).join(' ');
  const firstX = coords[0][0];
  const lastX = coords[coords.length - 1][0];
  const lastY = coords[coords.length - 1][1];
  const baseY = padT + plotH;
  const areaPoints = `${firstX},${baseY} ${linePoints} ${lastX},${baseY}`;
  const midY = (padT + plotH / 2).toFixed(1);
  const lastTurn = pts[pts.length - 1].turn;

  return `
    <svg class="ts-svg" viewBox="0 0 ${W} ${H}" preserveAspectRatio="none">
      <line x1="${padL}" y1="${midY}" x2="${W - padR}" y2="${midY}" stroke="rgba(255,255,255,0.16)" stroke-dasharray="2,2" />
      <line x1="${padL}" y1="${baseY}" x2="${W - padR}" y2="${baseY}" stroke="rgba(255,255,255,0.22)" />
      <line x1="${padL}" y1="${padT}" x2="${padL}" y2="${baseY}" stroke="rgba(255,255,255,0.22)" />
      ${pts.length > 1 ? `<polygon points="${areaPoints}" fill="${fillColor}" />` : ''}
      ${pts.length > 1 ? `<polyline points="${linePoints}" fill="none" stroke="${strokeColor}" stroke-width="1.8" stroke-linejoin="round" stroke-linecap="round" />` : ''}
      <circle cx="${lastX}" cy="${lastY}" r="2.8" fill="${strokeColor}" />
      <text x="3" y="${padT + 4}" fill="rgba(255,255,255,0.55)" font-size="7.5" font-family="SF Mono, monospace">100</text>
      <text x="7" y="${Number(midY) + 3}" fill="rgba(255,255,255,0.45)" font-size="7.5" font-family="SF Mono, monospace">50</text>
      <text x="11" y="${baseY}" fill="rgba(255,255,255,0.45)" font-size="7.5" font-family="SF Mono, monospace">0</text>
      <text x="${padL}" y="${H - 4}" fill="rgba(255,255,255,0.5)" font-size="7.5" font-family="SF Mono, monospace">T1</text>
      <text x="${W - padR}" y="${H - 4}" text-anchor="end" fill="rgba(255,255,255,0.5)" font-size="7.5" font-family="SF Mono, monospace">T${lastTurn}</text>
      <text x="${W - padR}" y="11" text-anchor="end" fill="rgba(255,255,255,0.9)" font-size="9" font-weight="700" font-family="SF Mono, monospace">${agent.pPercent}%</text>
    </svg>
  `;
}

function renderStage() {
  const activeAgents = getActiveAgents();
  const isCustomSplit =
    selection.type === 'view' && !selection.id.startsWith('preset:') && activeAgents.length >= 2;
  const activeCustomView =
    selection.type === 'view' ? customViews.find((v) => v.id === selection.id) : null;

  els.paneGrid.className = 'pane-grid';
  if (activeAgents.length >= 3) {
    els.paneGrid.classList.add('split-quad');
  } else if (activeAgents.length === 2) {
    els.paneGrid.classList.add(activeCustomView?.layout === 'rows' ? 'split-rows' : 'split-cols');
  }

  if (activeAgents.length === 0) {
    const msg =
      selection.id === 'preset:local'
        ? 'No local models running (ollama / llama.cpp / mlx).'
        : filterText.trim()
          ? `No live agents match "${filterText.trim()}".`
          : 'No live agents running.';
    els.paneGrid.innerHTML = `<div class="agent-pane"><div class="session-header">${esc(msg)}</div></div>`;
    return;
  }

  const modeLabel = latestPayload.mode || 'AUTO';

  els.paneGrid.innerHTML = activeAgents
    .map((a) => {
      const hasScore = a.pPercent !== null && a.pPercent !== undefined;
      const pct = hasScore ? Math.max(4, Math.min(100, a.pPercent)) : 0;
      const pctLabel = hasScore ? `${a.pPercent}%` : '—';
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
        footerLeft = `${ctxStr}${cacheStr} · ${formatTokens(m.totalTokens)} tok · step ${m.steps || 0} · ${esc(a.s1bState)}`;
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
                title="Double-click or right-click to toggle Bar / Time Series"
              >
                ${
                  paneMeterView.get(a.id) === 'series'
                    ? renderTimeSeriesSvg(a)
                    : `<div class="gauge-track">
                        <div class="gauge-fill tone-${esc(a.tone)}" style="height: ${pct}%"></div>
                        <span class="gauge-pct">${pctLabel}</span>
                      </div>`
                }
              </div>
              <div class="gauge-label">${
                paneMeterView.get(a.id) === 'series'
                  ? 'P(TURN)'
                  : a.category === 'local_model'
                    ? 'LOCAL S1'
                    : 'ONE-SHOT'
              }</div>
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
    const toggleView = (ev) => {
      ev.preventDefault();
      const id = slot.dataset.meterAgent;
      paneMeterView.set(id, paneMeterView.get(id) === 'series' ? 'bar' : 'series');
      renderStage();
    };
    slot.addEventListener('dblclick', toggleView);
    slot.addEventListener('contextmenu', toggleView);
  });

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
  const agent = getAgentById(whyAgentId) || getActiveAgents()[0];
  if (!agent) return;
  els.whyTitle.textContent = `SCORE BREAKDOWN · ${agent.sidebarLabel}`;
  const b = agent.scoreBreakdown;
  if (!b) {
    els.whyBody.textContent =
      latestPayload.mode === 'DEMO'
        ? 'DEMO mode replays a scripted multi-agent trajectory arc. Switch DEMO -> AUTO for live breakdowns.'
        : 'No transcript or prompt observed yet for this process — score is intentionally blank (no fabricated default).';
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
    <div><strong>Engine:</strong> ${esc(b.engine)} · <strong>Base:</strong> ${Math.round(b.baseProb * 100)}%</div>
    <div class="why-chip-row">${chips(b.promptSignals || [])}</div>
    <div><strong>Live adjustments:</strong></div>
    <div class="why-chip-row">${chips(b.trajectoryAdjustments || [])}</div>
    <div><strong>Final score:</strong> <strong>${agent.pPercent}%</strong></div>
  `;
}

function syncSettingsUI(s) {
  if (!s) return;
  els.optAlwaysOnTop.checked = Boolean(s.alwaysOnTop);
  els.optAllWorkspaces.checked = Boolean(s.allWorkspaces);
  els.optLoopThreshold.value = String(s.loopThreshold || 3);
  els.optPollMs.value = String(s.pollIntervalMs || 1000);
}

let initialWidthAdjusted = false;
function renderAll() {
  const mode = latestPayload.mode || 'AUTO';
  els.modeTopBtn.textContent = mode;
  els.modeTopBtn.classList.toggle('is-demo', mode === 'DEMO');
  els.pulseDot.classList.toggle('demo', mode === 'DEMO');
  els.agentCountBadge.textContent = `${latestPayload.liveCount || 0} live`;

  if (!initialWidthAdjusted && getActiveAgents().length >= 2) {
    initialWidthAdjusted = true;
    window.illuminate.ensureWidth(1040);
  }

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

// Top-right filter & sort
els.filterInput.addEventListener('input', () => {
  filterText = els.filterInput.value;
  renderAll();
});

els.sortSelect.addEventListener('change', () => {
  sortBy = els.sortSelect.value;
  renderAll();
});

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

// Quick split button (pairs top 2 visible agents in 1 click)
els.quickSplitBtn.addEventListener('click', () => {
  const agents = getFilteredSortedAgents();
  if (agents.length < 2) return;
  const first = agents[0];
  const second = agents[1];
  selection = { type: 'agent', id: first.id };
  createSplitView(second.id, 'right');
});

els.modeTopBtn.addEventListener('click', async () => {
  const next = await window.illuminate.toggleMode();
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

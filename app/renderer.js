const els = {
  pulseDot: document.getElementById('pulseDot'),
  agentCountBadge: document.getElementById('agentCountBadge'),
  s1StatusBadge: document.getElementById('s1StatusBadge'),
  s1ModelSelect: document.getElementById('s1ModelSelect'),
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
  optS1Endpoint: document.getElementById('optS1Endpoint'),
  optS1SleepSec: document.getElementById('optS1SleepSec'),
  optS1LaunchAtBoot: document.getElementById('optS1LaunchAtBoot'),
  s1Panel: document.getElementById('s1Panel'),
  s1PanelStatus: document.getElementById('s1PanelStatus'),
  s1StartStopBtn: document.getElementById('s1StartStopBtn'),
  s1RestartBtn: document.getElementById('s1RestartBtn'),
  s1PingBtn: document.getElementById('s1PingBtn'),
  closeS1Btn: document.getElementById('closeS1Btn'),
  s1ErrorBanner: document.getElementById('s1ErrorBanner'),
  optS1BootPanel: document.getElementById('optS1BootPanel'),
  s1BootStatusText: document.getElementById('s1BootStatusText'),
  s1TelemetryGrid: document.getElementById('s1TelemetryGrid'),
  s1EndpointMeta: document.getElementById('s1EndpointMeta'),
  s1RecentProbes: document.getElementById('s1RecentProbes'),
  s1RefreshBtn: document.getElementById('s1RefreshBtn'),
  s1LogTail: document.getElementById('s1LogTail'),
  s1TabTelemetry: document.getElementById('s1TabTelemetry'),
  s1TabModels: document.getElementById('s1TabModels'),
  s1TelemetryView: document.getElementById('s1TelemetryView'),
  s1ModelsView: document.getElementById('s1ModelsView'),
  s1QuickGgufBtn: document.getElementById('s1QuickGgufBtn'),
  s1ToggleAddFormBtn: document.getElementById('s1ToggleAddFormBtn'),
  s1BenchActiveBtn: document.getElementById('s1BenchActiveBtn'),
  s1AddModelForm: document.getElementById('s1AddModelForm'),
  s1NewName: document.getElementById('s1NewName'),
  s1NewSource: document.getElementById('s1NewSource'),
  s1NewBank: document.getElementById('s1NewBank'),
  s1NewTarget: document.getElementById('s1NewTarget'),
  s1BrowseTargetBtn: document.getElementById('s1BrowseTargetBtn'),
  s1NewLora: document.getElementById('s1NewLora'),
  s1BrowseLoraBtn: document.getElementById('s1BrowseLoraBtn'),
  s1CancelAddBtn: document.getElementById('s1CancelAddBtn'),
  s1ModelList: document.getElementById('s1ModelList'),
  s1BenchSummary: document.getElementById('s1BenchSummary'),
};

const PRESET_VIEWS = [
  { id: 'preset:all', name: 'All Agents', sub: 'all live processes' },
  { id: 'preset:local', name: 'Local Only', sub: 'ollama / llama.cpp / s1' },
];

let latestPayload = { mode: 'AUTO', agents: [], liveCount: 0, s1Server: null, settings: {} };
let selection = { type: 'view', id: 'preset:all' }; // default to All Agents preset
let customViews = []; // [{ id, name, layout: 'cols'|'rows', agentIds: [id1, id2, ...] }]
let nextViewCounter = 1;
let filterText = '';
let sortBy = 'recent'; // 'recent' | 'context'
let draggedAgentId = null;
let whyAgentId = null;
const paneMeterView = new Map(); // agentId -> 'impulse' | 'series'
let lastSidebarSig = '';
let lastStageSig = '';
let s1Busy = false;
let s1Benching = false;
let s1PanelTab = 'telemetry'; // 'telemetry' | 'models'
let s1Telemetry = null;
let s1ModelsState = null;
let lastS1ModelSelectSig = '';
let lastS1PanelFetchMs = 0;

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
  renderAll(true);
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
  renderAll(true);
}

function renderSidebar(force = false) {
  const agents = getFilteredSortedAgents();
  const activeIds = new Set(getActiveAgents().map((a) => a.id));

  const sig = JSON.stringify({
    sel: selection,
    f: filterText,
    views: customViews.map((v) => `${v.id}:${v.name}:${v.agentIds.join(',')}`),
    agents: agents.map((a) => [a.id, a.sidebarLabel, a.repo, a.contextTokens, a.pPercent, a.tone, a.s1Status]),
  });
  if (!force && sig === lastSidebarSig) return;
  lastSidebarSig = sig;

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
        const badgeText =
          a.pPercent !== null && a.pPercent !== undefined
            ? `${a.pPercent}%`
            : a.s1Status === 'scoring'
              ? '…'
              : '—';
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
            <span class="side-pct tone-${esc(a.tone)}">${badgeText}</span>
          </div>
        `;
      })
      .join('');
  }

  els.agentList.querySelectorAll('.side-item').forEach((el) => {
    const id = el.dataset.agentId;
    el.addEventListener('click', () => {
      selection = { type: 'agent', id };
      renderAll(true);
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
      renderAll(true);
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
      renderAll(true);
    });
  });
}

function renderCompositeImpulseMeter(agent) {
  const hasScore = agent.pPercent !== null && agent.pPercent !== undefined;
  const pct = hasScore ? Math.max(4, Math.min(100, agent.pPercent)) : 0;
  const pctLabel = hasScore ? `${agent.pPercent}%` : '—';
  const channels = agent.impulse?.channels || [];
  const fault = agent.impulse?.fault || null;
  const isProbing = agent.s1Status === 'scoring';

  if (channels.length === 0) {
    const emptyMsg =
      agent.s1Status === 'scoring'
        ? 'probing\nClef-Flash…'
        : agent.s1Status === 'offline'
          ? 'S1 offline\n:8080'
          : agent.s1Status === 's1_engine'
            ? 'local S1\nscorer'
            : 'no context';
    return `
      <div class="impulse-meter ${isProbing ? 'is-probing' : ''}">
        <div class="impulse-composite">
          <div class="gauge-fill tone-none" style="height: 0%"></div>
          <span class="gauge-pct">—</span>
        </div>
        <div class="impulse-spectrum is-empty">
          <div class="impulse-empty-msg">${esc(emptyMsg).replace(/\n/g, '<br/>')}</div>
        </div>
      </div>
    `;
  }

  const signalRows = channels.filter((c) => c.polarity > 0);
  const entropyRows = channels.filter((c) => c.polarity < 0);

  const renderChannelRow = (ch) => {
    const isFault = fault === ch.key || (ch.key === 'contradiction' && ch.raw >= 0.25);
    let fillClass;
    if (ch.polarity > 0) {
      fillClass = ch.pct >= 60 ? 'sig-good' : ch.pct >= 35 ? 'sig-warn' : 'sig-bad';
    } else {
      const highCut = ch.key === 'contradiction' ? 25 : 45;
      const warnCut = ch.key === 'contradiction' ? 12 : 20;
      fillClass = ch.pct >= highCut ? 'ent-high' : ch.pct >= warnCut ? 'ent-warn' : 'ent-low';
    }
    const barW = Math.max(2, Math.min(100, ch.pct));
    return `
      <div class="imp-row ${isFault ? 'is-fault' : ''}" title="${esc(ch.instructions)} → ${ch.pct}%">
        <span class="imp-key">${esc(ch.short)}</span>
        <div class="imp-track"><div class="imp-fill ${fillClass}" style="width: ${barW}%"></div></div>
        <span class="imp-val">${ch.pct}</span>
      </div>
    `;
  };

  return `
    <div class="impulse-meter">
      <div class="impulse-composite" title="Composite P(confidence | context) = ${pctLabel}">
        <div class="gauge-fill tone-${esc(agent.tone)}" style="height: ${pct}%"></div>
        <span class="gauge-pct">${pctLabel}</span>
      </div>
      <div class="impulse-spectrum">
        ${signalRows.map(renderChannelRow).join('')}
        <div class="impulse-divider"></div>
        ${entropyRows.map(renderChannelRow).join('')}
      </div>
    </div>
  `;
}

function renderTimeSeriesSvg(agent) {
  const W = 130;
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
  const firstTurn = pts[0].turn;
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
      <text x="${padL}" y="${H - 4}" fill="rgba(255,255,255,0.5)" font-size="7.5" font-family="SF Mono, monospace">T${firstTurn}</text>
      <text x="${W - padR}" y="${H - 4}" text-anchor="end" fill="rgba(255,255,255,0.5)" font-size="7.5" font-family="SF Mono, monospace">T${lastTurn}</text>
      <text x="${W - padR}" y="11" text-anchor="end" fill="rgba(255,255,255,0.9)" font-size="9" font-weight="700" font-family="SF Mono, monospace">${agent.pPercent}%</text>
    </svg>
  `;
}

function renderStage(force = false) {
  const activeAgents = getActiveAgents();
  const isCustomSplit =
    selection.type === 'view' && !selection.id.startsWith('preset:') && activeAgents.length >= 2;
  const activeCustomView =
    selection.type === 'view' ? customViews.find((v) => v.id === selection.id) : null;
  const modeLabel = latestPayload.mode || 'AUTO';

  const sig = JSON.stringify({
    mode: modeLabel,
    sel: selection,
    layout: activeCustomView?.layout || 'auto',
    meterViews: activeAgents.map((a) => `${a.id}:${paneMeterView.get(a.id) || 'impulse'}`),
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
      selection.id === 'preset:local'
        ? 'No local models running (ollama / llama.cpp / s1).'
        : filterText.trim()
          ? `No live agents match "${filterText.trim()}".`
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

      const isSeries = paneMeterView.get(a.id) === 'series';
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
                  <button class="micro-btn pane-why" data-why-agent="${esc(a.id)}" title="Inspect 8-probe S1 impulse breakdown">WHY?</button>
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
                ${isSeries ? renderTimeSeriesSvg(a) : renderCompositeImpulseMeter(a)}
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
      paneMeterView.set(id, paneMeterView.get(id) === 'series' ? 'impulse' : 'series');
      renderStage(true);
    };
    slot.addEventListener('dblclick', toggleView);
    slot.addEventListener('contextmenu', toggleView);
    slot.addEventListener('click', () => {
      const ag = getAgentById(id);
      if (ag && (ag.s1Status === 'offline' || ag.s1Status === 's1_engine')) {
        openS1Panel();
      }
    });
  });

  els.paneGrid.querySelectorAll('.pane-why').forEach((btn) => {
    btn.addEventListener('click', () => {
      const ag = getAgentById(btn.dataset.whyAgent);
      if (ag && ag.s1Status === 's1_engine') {
        openS1Panel();
        return;
      }
      whyAgentId = btn.dataset.whyAgent;
      els.settingsPanel.classList.add('hidden');
      els.s1Panel.classList.add('hidden');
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

function syncSettingsUI(s) {
  if (!s) return;
  els.optAlwaysOnTop.checked = Boolean(s.alwaysOnTop);
  els.optAllWorkspaces.checked = Boolean(s.allWorkspaces);
  els.optLoopThreshold.value = String(s.loopThreshold || 3);
  els.optPollMs.value = String(s.pollIntervalMs || 1000);
  if (document.activeElement !== els.optS1Endpoint) {
    els.optS1Endpoint.value = s.s1Endpoint || 'http://127.0.0.1:8080/v1/systemone';
  }
  if (els.optS1SleepSec) {
    els.optS1SleepSec.value = String(s.s1SleepIdleSec ?? 60);
  }
  const bootEnabled = Boolean(latestPayload.s1Server?.launchAtBoot?.enabled);
  if (els.optS1LaunchAtBoot) els.optS1LaunchAtBoot.checked = bootEnabled;
  if (els.optS1BootPanel) els.optS1BootPanel.checked = bootEnabled;
}

function renderS1Badge() {
  const srv = latestPayload.s1Server;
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

function fmtSec(ms) {
  if (ms === null || ms === undefined || !Number.isFinite(ms)) return '—';
  return `${(ms / 1000).toFixed(2)}s`;
}

function fmtShortTime(iso) {
  if (!iso) return '—';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '—';
  return d.toTimeString().slice(0, 8);
}

function renderS1Panel() {
  if (!els.s1Panel || els.s1Panel.classList.contains('hidden')) return;
  const t = s1Telemetry;
  if (!t) {
    els.s1TelemetryGrid.innerHTML = '<div class="s1-empty">Loading S1 telemetry…</div>';
    return;
  }

  const st = t.status || 'offline';
  const isRunning = Boolean(t.running);
  const busy = s1Busy || Boolean(t.transition);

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

  if (t.lastError) {
    els.s1ErrorBanner.textContent = t.lastError;
    els.s1ErrorBanner.classList.remove('hidden');
  } else {
    els.s1ErrorBanner.classList.add('hidden');
    els.s1ErrorBanner.textContent = '';
  }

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
    els.s1RecentProbes.innerHTML = '<div class="s1-empty">No S1 probes recorded in this session yet. Click PING to test.</div>';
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
  els.s1LogTail.textContent = logs.length > 0 ? logs.join('\n') : 'No server log lines yet (~/.illuminate/s1-server.log).';
  els.s1LogTail.scrollTop = els.s1LogTail.scrollHeight;
}

function renderS1ModelSelect() {
  if (!els.s1ModelSelect) return;
  const reg = s1ModelsState || latestPayload.s1Models;
  const models = Array.isArray(reg?.models) ? reg.models : [];
  const activeId = reg?.activeId || '';
  const sig = JSON.stringify({ activeId, busy: s1Busy, m: models.map((x) => [x.id, x.name, x.swapMode]) });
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
  els.s1ModelSelect.disabled = s1Busy;
}

function setS1PanelTab(tab) {
  s1PanelTab = tab === 'models' ? 'models' : 'telemetry';
  if (els.s1TabTelemetry) els.s1TabTelemetry.classList.toggle('active', s1PanelTab === 'telemetry');
  if (els.s1TabModels) els.s1TabModels.classList.toggle('active', s1PanelTab === 'models');
  if (els.s1TelemetryView) els.s1TelemetryView.classList.toggle('hidden', s1PanelTab !== 'telemetry');
  if (els.s1ModelsView) els.s1ModelsView.classList.toggle('hidden', s1PanelTab !== 'models');
  if (s1PanelTab === 'models') {
    renderS1ModelsPanel();
  } else {
    renderS1Panel();
  }
}

function renderS1ModelsPanel() {
  if (!els.s1ModelList) return;
  const reg = s1ModelsState || latestPayload.s1Models;
  const models = Array.isArray(reg?.models) ? reg.models : [];
  const busy = s1Busy || s1Benching;

  if (els.s1BenchActiveBtn) {
    els.s1BenchActiveBtn.disabled = busy || !reg?.activeId;
    els.s1BenchActiveBtn.textContent = s1Benching ? '⏳ BENCHING…' : '⚡ BENCH ACTIVE';
  }

  if (models.length === 0) {
    els.s1ModelList.innerHTML = '<div class="s1-empty">No S1 models registered yet. Click + GGUF or + CUSTOM.</div>';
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
      const swapTag =
        m.isActive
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
      if (res?.registry) s1ModelsState = res.registry;
      if (res?.ok === false && res.error) showS1Error(res.error);
      renderS1ModelSelect();
      renderS1ModelsPanel();
    });
  });

  // Show active model's latest benchmark breakdown if available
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

async function handleHotSwapModel(modelId) {
  if (!modelId || s1Busy) return;
  s1Busy = true;
  showS1Error('');
  renderS1ModelSelect();
  renderS1Panel();
  renderS1ModelsPanel();
  try {
    const res = await window.illuminate.hotSwapS1Model(modelId);
    if (res?.telemetry) s1Telemetry = res.telemetry;
    if (res?.registry) s1ModelsState = res.registry;
    if (res?.ok === false && res.error) showS1Error(res.error);
  } catch (err) {
    showS1Error(err.message || String(err));
  } finally {
    s1Busy = false;
    const state = await window.illuminate.requestState();
    handlePayload(state);
    renderS1ModelSelect();
    renderS1Panel();
    renderS1ModelsPanel();
  }
}

async function handleRunBenchmark(modelId = null) {
  if (s1Benching || s1Busy) return;
  s1Benching = true;
  showS1Error('');
  renderS1ModelsPanel();
  try {
    const res = await window.illuminate.runS1Benchmark(modelId);
    if (res?.registry) s1ModelsState = res.registry;
    if (res?.ok === false && res.error) showS1Error(res.error);
  } catch (err) {
    showS1Error(err.message || String(err));
  } finally {
    s1Benching = false;
    renderS1ModelSelect();
    renderS1ModelsPanel();
    refreshS1Telemetry(true);
  }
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
    s1Telemetry = tel;
    s1ModelsState = reg;
    renderS1ModelSelect();
    renderS1Panel();
    if (s1PanelTab === 'models') renderS1ModelsPanel();
  } catch (err) {
    showS1Error(err.message || String(err));
  }
}

function openS1Panel(tab = null) {
  els.settingsPanel.classList.add('hidden');
  els.whyPanel.classList.add('hidden');
  els.s1Panel.classList.remove('hidden');
  if (tab) setS1PanelTab(tab);
  else setS1PanelTab(s1PanelTab);
  refreshS1Telemetry(true);
}

let initialWidthAdjusted = false;
function renderAll(force = false) {
  const mode = latestPayload.mode || 'AUTO';
  els.modeTopBtn.textContent = mode;
  els.modeTopBtn.classList.toggle('is-demo', mode === 'DEMO');
  els.pulseDot.classList.toggle('demo', mode === 'DEMO');
  els.agentCountBadge.textContent = `${latestPayload.liveCount || 0} live`;
  if (latestPayload.s1Models) s1ModelsState = latestPayload.s1Models;
  renderS1Badge();
  renderS1ModelSelect();

  if (!initialWidthAdjusted && getActiveAgents().length >= 2) {
    initialWidthAdjusted = true;
    window.illuminate.ensureWidth(1040);
  }

  renderSidebar(force);
  renderStage(force);
  if (!els.whyPanel.classList.contains('hidden')) renderBreakdown();
  if (els.s1Panel && !els.s1Panel.classList.contains('hidden')) {
    if (s1PanelTab === 'models') renderS1ModelsPanel();
    refreshS1Telemetry(false);
  }
}

function handlePayload(payload) {
  if (!payload || !payload.ok) return;
  latestPayload = payload;
  if (payload.settings) syncSettingsUI(payload.settings);
  renderAll(false);
}

// Top-right filter & sort
els.filterInput.addEventListener('input', () => {
  filterText = els.filterInput.value;
  renderAll(true);
});

els.sortSelect.addEventListener('change', () => {
  sortBy = els.sortSelect.value;
  renderAll(true);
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
  els.s1Panel.classList.add('hidden');
  els.settingsPanel.classList.toggle('hidden');
});

els.s1StatusBadge.addEventListener('click', () => {
  if (els.s1Panel.classList.contains('hidden')) {
    openS1Panel();
  } else {
    els.s1Panel.classList.add('hidden');
  }
});

if (els.s1ModelSelect) {
  els.s1ModelSelect.addEventListener('change', () => {
    const id = els.s1ModelSelect.value;
    if (id) handleHotSwapModel(id);
  });
}

if (els.s1TabTelemetry) {
  els.s1TabTelemetry.addEventListener('click', () => setS1PanelTab('telemetry'));
}
if (els.s1TabModels) {
  els.s1TabModels.addEventListener('click', () => setS1PanelTab('models'));
}

if (els.s1QuickGgufBtn) {
  els.s1QuickGgufBtn.addEventListener('click', async () => {
    const picked = await window.illuminate.pickS1Gguf({ title: 'Add Local S1 Model (.gguf)' });
    if (!picked || picked.canceled) return;
    const res = await window.illuminate.addS1Model({
      name: picked.suggestedName,
      source: 'local_gguf',
      modelPath: picked.filePath,
      probeBank: 'impulse_8',
    });
    if (res?.registry) s1ModelsState = res.registry;
    renderS1ModelSelect();
    renderS1ModelsPanel();
  });
}

function updateAddFormPlaceholders() {
  const src = els.s1NewSource?.value || 'local_gguf';
  if (!els.s1NewTarget) return;
  if (src === 'hf_repo') {
    els.s1NewTarget.placeholder = 'ggml-org/OpenJev-GGUF:Q4_K_M';
    if (els.s1BrowseTargetBtn) els.s1BrowseTargetBtn.classList.add('hidden');
    if (els.s1NewLora) els.s1NewLora.classList.remove('hidden');
    if (els.s1BrowseLoraBtn) els.s1BrowseLoraBtn.classList.remove('hidden');
  } else if (src === 'external_http') {
    els.s1NewTarget.placeholder = 'http://127.0.0.1:8081/v1/systemone';
    if (els.s1BrowseTargetBtn) els.s1BrowseTargetBtn.classList.add('hidden');
    if (els.s1NewLora) els.s1NewLora.classList.add('hidden');
    if (els.s1BrowseLoraBtn) els.s1BrowseLoraBtn.classList.add('hidden');
  } else {
    els.s1NewTarget.placeholder = '/path/to/model.gguf';
    if (els.s1BrowseTargetBtn) els.s1BrowseTargetBtn.classList.remove('hidden');
    if (els.s1NewLora) els.s1NewLora.classList.remove('hidden');
    if (els.s1BrowseLoraBtn) els.s1BrowseLoraBtn.classList.remove('hidden');
  }
}

if (els.s1ToggleAddFormBtn) {
  els.s1ToggleAddFormBtn.addEventListener('click', () => {
    els.s1AddModelForm.classList.toggle('hidden');
    updateAddFormPlaceholders();
  });
}
if (els.s1CancelAddBtn) {
  els.s1CancelAddBtn.addEventListener('click', () => {
    els.s1AddModelForm.classList.add('hidden');
  });
}
if (els.s1NewSource) {
  els.s1NewSource.addEventListener('change', updateAddFormPlaceholders);
}
if (els.s1BrowseTargetBtn) {
  els.s1BrowseTargetBtn.addEventListener('click', async () => {
    const picked = await window.illuminate.pickS1Gguf({ title: 'Select S1 Base Model (.gguf)' });
    if (!picked || picked.canceled) return;
    els.s1NewTarget.value = picked.filePath;
    if (!els.s1NewName.value.trim()) els.s1NewName.value = picked.suggestedName;
  });
}
if (els.s1BrowseLoraBtn) {
  els.s1BrowseLoraBtn.addEventListener('click', async () => {
    const picked = await window.illuminate.pickS1Gguf({ title: 'Select LoRA Adapter (.gguf)' });
    if (!picked || picked.canceled) return;
    els.s1NewLora.value = picked.filePath;
  });
}
if (els.s1AddModelForm) {
  els.s1AddModelForm.addEventListener('submit', async (ev) => {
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
    if (res?.registry) s1ModelsState = res.registry;
    els.s1AddModelForm.reset();
    els.s1AddModelForm.classList.add('hidden');
    renderS1ModelSelect();
    renderS1ModelsPanel();
  });
}
if (els.s1BenchActiveBtn) {
  els.s1BenchActiveBtn.addEventListener('click', () => handleRunBenchmark(null));
}

els.closeS1Btn.addEventListener('click', () => {
  els.s1Panel.classList.add('hidden');
});

els.s1RefreshBtn.addEventListener('click', () => {
  refreshS1Telemetry(true);
});

async function runS1Action(fn) {
  if (s1Busy) return;
  s1Busy = true;
  renderS1Panel();
  try {
    const res = await fn();
    if (res && res.telemetry) {
      s1Telemetry = res.telemetry;
      if (res.ok === false && res.error) {
        s1Telemetry.lastError = res.error;
      }
    }
  } catch (err) {
    if (s1Telemetry) s1Telemetry.lastError = err.message || String(err);
  } finally {
    s1Busy = false;
    renderS1Panel();
    const state = await window.illuminate.requestState();
    handlePayload(state);
  }
}

els.s1StartStopBtn.addEventListener('click', () => {
  const isRunning = Boolean(s1Telemetry?.running);
  runS1Action(() => (isRunning ? window.illuminate.stopS1Server() : window.illuminate.startS1Server()));
});

els.s1RestartBtn.addEventListener('click', () => {
  runS1Action(() => window.illuminate.restartS1Server());
});

els.s1PingBtn.addEventListener('click', () => {
  runS1Action(() => window.illuminate.pingS1Server());
});

els.optS1BootPanel.addEventListener('change', () => {
  const want = els.optS1BootPanel.checked;
  runS1Action(() => window.illuminate.setS1LaunchAtBoot(want));
});

if (els.optS1LaunchAtBoot) {
  els.optS1LaunchAtBoot.addEventListener('change', () => {
    const want = els.optS1LaunchAtBoot.checked;
    runS1Action(() => window.illuminate.setS1LaunchAtBoot(want));
  });
}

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
els.optS1Endpoint.addEventListener('change', () => {
  const v = els.optS1Endpoint.value.trim();
  if (v) savePatch({ s1Endpoint: v });
});
if (els.optS1SleepSec) {
  els.optS1SleepSec.addEventListener('change', () => {
    savePatch({ s1SleepIdleSec: Number(els.optS1SleepSec.value) });
  });
}

els.closeBtn.addEventListener('click', () => {
  window.illuminate.closeApp();
});

window.illuminate.onState(handlePayload);
window.illuminate.requestState().then(handlePayload);
window.illuminate.getSettings().then(syncSettingsUI);

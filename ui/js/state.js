(() => {
  const byId = (id) => document.getElementById(id);

  const els = {
    hudRoot: byId('hudRoot'),
    refreshBtn: byId('refreshBtn'),
    themeToggleBtn: byId('themeToggleBtn'),
    agentList: byId('agentList'),
    stage: byId('stage'),
    focusToast: byId('focusToast'),
  };

  let savedTheme = 'dark';
  try {
    const t = window.localStorage.getItem('illuminate.hud.theme');
    if (t === 'light' || t === 'dark') savedTheme = t;
  } catch {
    // ignore storage restrictions
  }

  const HUMAN_CHECKS_KEY = 'illuminate.hud.humanChecks';
  const savedHumanChecks = new Set();
  try {
    const raw = window.localStorage.getItem(HUMAN_CHECKS_KEY);
    if (raw) {
      const arr = JSON.parse(raw);
      if (Array.isArray(arr)) {
        arr.forEach((k) => {
          if (typeof k === 'string' && k) savedHumanChecks.add(k);
        });
      }
    }
  } catch {
    // ignore storage restrictions
  }

  function persistHumanChecks() {
    try {
      window.localStorage.setItem(HUMAN_CHECKS_KEY, JSON.stringify(Array.from(savedHumanChecks)));
    } catch {
      // ignore storage restrictions
    }
  }

  const DIFF_VIEWED_KEY = 'illuminate.hud.diffViewed';
  const DIFF_MODE_KEY = 'illuminate.hud.diffViewMode';
  const savedDiffViewed = new Set();
  let savedDiffMode = 'unified';
  try {
    const rawViewed = window.localStorage.getItem(DIFF_VIEWED_KEY);
    if (rawViewed) {
      const arr = JSON.parse(rawViewed);
      if (Array.isArray(arr)) {
        arr.forEach((k) => {
          if (typeof k === 'string' && k) savedDiffViewed.add(k);
        });
      }
    }
    const mode = window.localStorage.getItem(DIFF_MODE_KEY);
    if (mode === 'unified' || mode === 'split') savedDiffMode = mode;
  } catch {
    // ignore storage restrictions
  }

  function persistDiffViewed() {
    try {
      window.localStorage.setItem(DIFF_VIEWED_KEY, JSON.stringify(Array.from(savedDiffViewed).slice(-300)));
    } catch {
      // ignore storage restrictions
    }
  }

  function persistDiffMode(mode) {
    try {
      window.localStorage.setItem(DIFF_MODE_KEY, mode);
    } catch {
      // ignore storage restrictions
    }
  }

  const state = {
    theme: savedTheme,
    latestPayload: {
      agents: [],
      completedTasks: [],
      godspeedRuns: [],
      liveCount: 0,
    },
    selectedId: null,
    activeTab: 'trace', // 'trace' | 'telemetry' | 'diff' | 'pray' | 'godspeed' | 'fin'
    expandedPrompts: new Set(),
    expandedDrawers: new Set(),
    checkedHuman: savedHumanChecks,
    focusToast: null,
    toastTimer: null,
    trace: {
      agentId: null,
      sessionKey: null,
      loading: false,
      data: null,
      error: null,
      selectedSpanIdx: 0,
      godspeedSpanIdx: 0,
      lastFetchedAt: 0,
    },
    s1Debug: {
      agentId: null,
      sessionKey: null,
      loading: false,
      data: null,
      error: null,
      subTab: 'state', // 'state' | 'log' | 'questions'
      lastFetchedAt: 0,
    },
    s2Why: {
      agentId: null,
      sessionKey: null,
      loading: false,
      data: null,
      error: null,
      lastFetchedAt: 0,
    },
    diff: {
      agentId: null,
      sessionKey: null,
      loading: false,
      data: null,
      error: null,
      lastFetchedAt: 0,
      viewMode: savedDiffMode,
      expanded: false,
      showTree: null, // null = auto (open when expanded), boolean = user override
      filter: '',
      commitMsg: '',
      focusedFile: '',
      allCollapsed: false,
      collapsedFiles: new Set(),
      viewedFiles: savedDiffViewed,
    },
  };

  function toggleHumanCheck(key) {
    if (!key) return;
    if (state.checkedHuman.has(key)) {
      state.checkedHuman.delete(key);
    } else {
      state.checkedHuman.add(key);
    }
    persistHumanChecks();
  }

  function esc(str) {
    return String(str ?? '')
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;');
  }

  function formatTokens(n) {
    const v = Number(n) || 0;
    if (v <= 0) return '0';
    if (v >= 1_000_000) return `${(v / 1_000_000).toFixed(1)}M`;
    if (v >= 1_000) return `${(v / 1_000).toFixed(1)}k`;
    return String(Math.round(v));
  }

  // Format `ps` etime strings like "04:12", "1:02:15", "2-03:04:05" into "4m 12s", "1h 2m", "2d 3h".
  function formatElapsed(raw) {
    const s = String(raw || '').trim();
    if (!s) return '—';
    let days = 0;
    let rest = s;
    const dash = rest.indexOf('-');
    if (dash !== -1) {
      days = Number(rest.slice(0, dash)) || 0;
      rest = rest.slice(dash + 1);
    }
    const parts = rest.split(':').map((x) => Number(x) || 0);
    let hrs = 0;
    let mins = 0;
    let secs = 0;
    if (parts.length === 3) {
      [hrs, mins, secs] = parts;
    } else if (parts.length === 2) {
      [mins, secs] = parts;
    } else if (parts.length === 1) {
      secs = parts[0];
    }
    secs = Math.floor(secs);
    if (days > 0) return `${days}d ${hrs}h`;
    if (hrs > 0) return `${hrs}h ${mins}m`;
    if (mins > 0) return `${mins}m ${String(secs).padStart(2, '0')}s`;
    return `${secs}s`;
  }

  // Classify a live AgentCard into 'fin' | 'godspeed' | 'pray' | 'idle'.
  function agentPhase(agent) {
    if (!agent) return 'idle';
    if (agent.isCompleted) return 'fin';
    if (agent.inPray && agent.ctaReady) return 'godspeed';
    const runs = state.latestPayload.godspeedRuns || [];
    if (
      agent.conversationId &&
      runs.some((r) => r.status === 'running' && r.conversationId === agent.conversationId)
    ) {
      return 'godspeed';
    }
    if (agent.inPray) return 'pray';
    return 'idle';
  }

  // Progressive tab unlock list based on agent lifecycle phase.
  function unlockedTabsForPhase(phase) {
    if (phase === 'fin') return ['trace', 'telemetry', 'diff', 'pray', 'godspeed', 'fin'];
    if (phase === 'godspeed') return ['trace', 'telemetry', 'diff', 'pray', 'godspeed'];
    return ['trace', 'telemetry', 'diff'];
  }

  function formatDurationMs(ms) {
    const v = Number(ms);
    if (!Number.isFinite(v) || v <= 0) return '—';
    const totalSecs = Math.round(v / 1000);
    if (totalSecs < 60) return `${totalSecs}s`;
    const mins = Math.floor(totalSecs / 60);
    const secs = totalSecs % 60;
    if (mins < 60) return `${mins}m ${String(secs).padStart(2, '0')}s`;
    const hrs = Math.floor(mins / 60);
    const remMins = mins % 60;
    return `${hrs}h ${remMins}m`;
  }

  function formatTimestamp(iso) {
    if (!iso) return '';
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return String(iso);
    try {
      return d.toLocaleString(undefined, {
        month: 'short',
        day: 'numeric',
        hour: 'numeric',
        minute: '2-digit',
      });
    } catch {
      return d.toISOString();
    }
  }

  function agentDisplayName(agent) {
    if (!agent) return '';
    return agent.repo || agent.sidebarLabel || agent.id || 'agent';
  }

  function agentSidebarPath(agent) {
    if (!agent) return '';
    const raw = String(agent.cwdFull || '').trim();
    if (!raw) return agentDisplayName(agent);
    if (raw === '/') return '/';
    const cleaned = raw.replace(/\/+$/, '');
    const homeMatch = cleaned.match(/^\/(?:Users|home)\/[^/]+(\/.*)?$/);
    if (homeMatch) {
      return homeMatch[1] ? `~${homeMatch[1]}` : '~/';
    }
    return cleaned || '/';
  }

  function showToast(msg) {
    state.focusToast = msg;
    if (els.focusToast) {
      els.focusToast.textContent = msg;
      els.focusToast.hidden = false;
    }
    if (state.toastTimer) clearTimeout(state.toastTimer);
    state.toastTimer = setTimeout(() => {
      state.focusToast = null;
      if (els.focusToast) els.focusToast.hidden = true;
    }, 2200);
  }

  window.HUD = {
    els,
    state,
    esc,
    formatTokens,
    formatElapsed,
    formatDurationMs,
    formatTimestamp,
    agentPhase,
    unlockedTabsForPhase,
    agentDisplayName,
    agentSidebarPath,
    toggleHumanCheck,
    persistDiffViewed,
    persistDiffMode,
    showToast,
  };
})();

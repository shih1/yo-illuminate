(() => {
  const byId = (id) => document.getElementById(id);

  const els = {
    s1StatusBadge: byId('s1StatusBadge'),
    s1StatusText: byId('s1StatusText'),
    agentList: byId('agentList'),
    viewList: byId('viewList'),
    stage: byId('stage'),
  };

  const PRESET_VIEWS = [
    { id: 'preset:all', name: 'Live' },
    { id: 'preset:completed', name: 'History' },
  ];

  const state = {
    latestPayload: {
      agents: [],
      completedTasks: [],
      conversations: [],
      godspeedRuns: [],
      liveCount: 0,
      s1Server: null,
    },
    selection: { type: 'view', id: 'preset:all' },
    selectedConversationId: null,
    expandedPlans: new Map(),
    expandedCharts: new Set(),
    trace: {
      open: false,
      loading: false,
      key: null,
      query: null,
      data: null,
      turnIdx: 0,
      error: null,
    },
  };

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

  window.HUD = {
    els,
    PRESET_VIEWS,
    state,
    esc,
    formatTokens,
  };
})();

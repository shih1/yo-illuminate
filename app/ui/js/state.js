(() => {
  const byId = (id) => document.getElementById(id);

  const els = {
    s1StatusBadge: byId('s1StatusBadge'),
    s1StatusText: byId('s1StatusText'),
    s1ModelSelect: byId('s1ModelSelect'),
    closeBtn: byId('closeBtn'),
    agentList: byId('agentList'),
    viewList: byId('viewList'),
    stage: byId('stage'),
  };

  const PRESET_VIEWS = [
    { id: 'preset:all', name: 'Live' },
    { id: 'preset:completed', name: 'Completed' },
  ];

  const state = {
    latestPayload: { agents: [], completedTasks: [], liveCount: 0, s1Server: null, s1Models: null },
    selection: { type: 'view', id: 'preset:all' },
    expandedPlans: new Map(),
    s1Busy: false,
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

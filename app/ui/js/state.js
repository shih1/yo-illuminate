(() => {
  const byId = (id) => document.getElementById(id);

  const els = {
    agentCountBadge: byId('agentCountBadge'),
    s1StatusBadge: byId('s1StatusBadge'),
    s1ModelSelect: byId('s1ModelSelect'),
    closeBtn: byId('closeBtn'),
    agentList: byId('agentList'),
    viewList: byId('viewList'),
    paneGrid: byId('paneGrid'),
  };

  const PRESET_VIEWS = [
    { id: 'preset:all', name: 'All Agents', sub: 'live ps processes' },
    { id: 'preset:completed', name: 'Completed', sub: 'plan → session → commit' },
  ];

  const state = {
    latestPayload: { agents: [], completedTasks: [], liveCount: 0, s1Server: null, s1Models: null },
    selection: { type: 'view', id: 'preset:all' },
    expandedPlans: new Map(), // taskId -> { open, loading, ok, path, title, content, error }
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

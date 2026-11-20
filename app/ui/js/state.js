(() => {
  const byId = (id) => document.getElementById(id);

  const els = {
    pulseDot: byId('pulseDot'),
    agentCountBadge: byId('agentCountBadge'),
    s1StatusBadge: byId('s1StatusBadge'),
    s1ModelSelect: byId('s1ModelSelect'),
    filterInput: byId('filterInput'),
    sortSelect: byId('sortSelect'),
    modeTopBtn: byId('modeTopBtn'),
    pickFileBtn: byId('pickFileBtn'),
    settingsBtn: byId('settingsBtn'),
    closeBtn: byId('closeBtn'),
    agentList: byId('agentList'),
    viewList: byId('viewList'),
    quickSplitBtn: byId('quickSplitBtn'),
    stage: byId('stage'),
    paneGrid: byId('paneGrid'),
    dropZones: byId('dropZones'),
    settingsPanel: byId('settingsPanel'),
    closeSettingsBtn: byId('closeSettingsBtn'),
    whyPanel: byId('whyPanel'),
    whyTitle: byId('whyTitle'),
    whyBody: byId('whyBody'),
    closeWhyBtn: byId('closeWhyBtn'),
    optAlwaysOnTop: byId('optAlwaysOnTop'),
    optAllWorkspaces: byId('optAllWorkspaces'),
    optLoopThreshold: byId('optLoopThreshold'),
    optPollMs: byId('optPollMs'),
    optS1Endpoint: byId('optS1Endpoint'),
    optS1SleepSec: byId('optS1SleepSec'),
    optS1LaunchAtBoot: byId('optS1LaunchAtBoot'),
    optLlmEndpoint: byId('optLlmEndpoint'),
    optLlmModel: byId('optLlmModel'),
    s1Panel: byId('s1Panel'),
    s1PanelStatus: byId('s1PanelStatus'),
    s1StartStopBtn: byId('s1StartStopBtn'),
    s1RestartBtn: byId('s1RestartBtn'),
    s1PingBtn: byId('s1PingBtn'),
    closeS1Btn: byId('closeS1Btn'),
    s1ErrorBanner: byId('s1ErrorBanner'),
    optS1BootPanel: byId('optS1BootPanel'),
    s1BootStatusText: byId('s1BootStatusText'),
    s1TelemetryGrid: byId('s1TelemetryGrid'),
    s1EndpointMeta: byId('s1EndpointMeta'),
    s1RecentProbes: byId('s1RecentProbes'),
    s1RefreshBtn: byId('s1RefreshBtn'),
    s1LogTail: byId('s1LogTail'),
    s1TabTelemetry: byId('s1TabTelemetry'),
    s1TabModels: byId('s1TabModels'),
    s1TelemetryView: byId('s1TelemetryView'),
    s1ModelsView: byId('s1ModelsView'),
    s1QuickGgufBtn: byId('s1QuickGgufBtn'),
    s1ToggleAddFormBtn: byId('s1ToggleAddFormBtn'),
    s1AddModelForm: byId('s1AddModelForm'),
    s1NewName: byId('s1NewName'),
    s1NewSource: byId('s1NewSource'),
    s1NewBank: byId('s1NewBank'),
    s1NewTarget: byId('s1NewTarget'),
    s1BrowseTargetBtn: byId('s1BrowseTargetBtn'),
    s1NewLora: byId('s1NewLora'),
    s1BrowseLoraBtn: byId('s1BrowseLoraBtn'),
    s1CancelAddBtn: byId('s1CancelAddBtn'),
    s1ModelList: byId('s1ModelList'),
  };

  const PRESET_VIEWS = [
    { id: 'preset:all', name: 'All Agents', sub: 'all live processes' },
    { id: 'preset:local', name: 'Local Only', sub: 'ollama / llama.cpp / s1' },
    { id: 'preset:completed', name: 'Completed', sub: 'plan → session → commit' },
  ];

  const state = {
    latestPayload: { mode: 'AUTO', agents: [], completedTasks: [], liveCount: 0, s1Server: null, settings: {} },
    selection: { type: 'view', id: 'preset:all' },
    customViews: [], // [{ id, name, layout: 'cols'|'rows', agentIds: [] }]
    nextViewCounter: 1,
    filterText: '',
    sortBy: 'recent', // 'recent' | 'context'
    draggedAgentId: null,
    whyAgentId: null,
    whyExplainByAgent: new Map(), // agentId -> { loading, ok, question, response, model, latencyMs, error, stateSig }
    expandedPlans: new Map(), // taskId -> { open, loading, ok, path, title, content, error }
    paneMeterView: new Map(), // agentId -> 'impulse' | 'series'
    s1Busy: false,
    s1PanelTab: 'telemetry', // 'telemetry' | 'models'
    s1Telemetry: null,
    s1ModelsState: null,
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

  window.HUD = {
    els,
    PRESET_VIEWS,
    state,
    esc,
    formatTokens,
    fmtSec,
    fmtShortTime,
  };
})();

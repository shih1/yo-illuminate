const { app, BrowserWindow } = require('electron');
const path = require('path');
const { discoverAgents } = require('../agents/scorer');
const { DEMO_AGENTS_TIMELINE } = require('../agents/demoData');
const { DEFAULT_S1_URL, DEFAULT_SLEEP_IDLE_SEC } = require('../s1/config');
const { setOnUpdate, getTelemetrySnapshot } = require('../s1/queue');
const s1Server = require('../s1/server');
const s1Models = require('../s1/models');
const { loadSettings, saveSettings } = require('./settings');
const { registerHudIpc } = require('./ipc/hud');
const { registerS1Ipc } = require('./ipc/s1');

let settings = loadSettings();
let mainWindow = null;
let mode = 'AUTO'; // 'AUTO' | 'DEMO'
let pinnedFiles = [];
let pollTimer = null;
let demoTimer = null;
let demoIndex = 0;
let pushing = false;

function applyWindowSettings() {
  if (!mainWindow || mainWindow.isDestroyed()) return;
  mainWindow.setAlwaysOnTop(Boolean(settings.alwaysOnTop));
  mainWindow.setVisibleOnAllWorkspaces(Boolean(settings.allWorkspaces), {
    visibleOnFullScreen: Boolean(settings.allWorkspaces),
  });
}

function s1ManagerOptions() {
  const active = s1Models.getActiveModel();
  if (active) {
    return s1Models.getModelManagerOptions(active, settings.s1SleepIdleSec);
  }
  return {
    endpoint: settings.s1Endpoint || DEFAULT_S1_URL,
    sleepIdleSeconds:
      settings.s1SleepIdleSec !== undefined ? Number(settings.s1SleepIdleSec) : DEFAULT_SLEEP_IDLE_SEC,
    modelPath: settings.s1ModelPath || undefined,
  };
}

function mergeS1Status(probeStatus, procTelemetry, activeModel) {
  let status = procTelemetry.status;
  if (procTelemetry.transition) {
    status = procTelemetry.transition;
  } else if (probeStatus.status === 'scoring') {
    status = 'scoring';
  } else if (!procTelemetry.isLocal && probeStatus.status === 'online') {
    status = 'online';
  } else if (activeModel?.source === 'external_http' && probeStatus.status === 'online') {
    status = 'online';
  }
  return {
    ...probeStatus,
    status,
    running: procTelemetry.running || (!procTelemetry.isLocal && probeStatus.status === 'online'),
    pid: procTelemetry.pid,
    cpuPct: procTelemetry.cpuPct,
    memPct: procTelemetry.memPct,
    rssMb: procTelemetry.rssMb,
    elapsed: procTelemetry.elapsed,
    launchAtBoot: procTelemetry.launchAtBoot,
    activeModelId: activeModel?.id || null,
    activeModelName: activeModel?.name || null,
    activeProbeBank: activeModel?.probeBank || 'impulse_8',
    model: activeModel?.name || probeStatus.model || procTelemetry.config?.modelName || 'Clef-Flash',
    lastError: procTelemetry.lastError || probeStatus.lastError || null,
  };
}

async function getFullS1Telemetry() {
  const active = s1Models.getActiveModel();
  const procTel = await s1Server.getTelemetry({
    ...s1ManagerOptions(),
    checkHealth: true,
    includeMetrics: true,
    includeLogs: true,
  });
  const probeSnap = getTelemetrySnapshot();
  return {
    ...procTel,
    status: procTel.transition || (probeSnap.activeAgentId ? 'scoring' : procTel.status),
    activeModel: active,
    probes: probeSnap,
  };
}

async function getCurrentPayload() {
  const active = s1Models.getActiveModel();
  const activeEndpoint = active?.endpoint || settings.s1Endpoint || DEFAULT_S1_URL;
  const activeApiModel = active?.apiModel || 'clef-flash';
  const activeProbeBank = active?.probeBank || 'impulse_8';

  if (mode === 'DEMO') {
    const agents = DEMO_AGENTS_TIMELINE[demoIndex % DEMO_AGENTS_TIMELINE.length];
    return {
      ok: true,
      mode: 'DEMO',
      agents,
      liveCount: agents.length,
      s1Server: {
        status: 'online',
        running: true,
        endpoint: activeEndpoint,
        model: active?.name || 'Clef-Flash (demo)',
        activeModelId: active?.id || null,
        activeModelName: active?.name || null,
        activeProbeBank,
        lastLatencyMs: 3620,
        queueDepth: 0,
        launchAtBoot: s1Server.getLaunchAtBootState(),
      },
      s1Models: s1Models.getRegistrySnapshot(null),
      settings,
      updatedAt: new Date().toISOString(),
    };
  }

  const result = await discoverAgents({
    loopThreshold: settings.loopThreshold,
    s1Endpoint: activeEndpoint,
    s1Model: activeApiModel,
    s1ModelId: active?.id || activeApiModel,
    s1ProbeBank: activeProbeBank,
    pinnedFiles,
  });
  const procTel = await s1Server.getTelemetry({
    ...s1ManagerOptions(),
    s1Proc: result.s1Proc,
  });
  return {
    ok: true,
    mode: 'AUTO',
    agents: result.agents,
    liveCount: result.liveCount,
    s1Server: mergeS1Status(result.s1Server, procTel, active),
    s1Models: s1Models.getRegistrySnapshot(result.s1Proc),
    settings,
    updatedAt: result.updatedAt,
  };
}

function sendState(payload) {
  if (mainWindow && !mainWindow.isDestroyed()) {
    mainWindow.webContents.send('hud:state', payload);
  }
}

async function pushLiveState() {
  if (!mainWindow || mainWindow.isDestroyed() || pushing) return;
  pushing = true;
  try {
    sendState(await getCurrentPayload());
  } finally {
    pushing = false;
  }
}

function restartPollTimer() {
  if (pollTimer) clearInterval(pollTimer);
  const ms = Math.max(400, Number(settings.pollIntervalMs) || 800);
  pollTimer = setInterval(() => {
    if (mode === 'AUTO') pushLiveState();
  }, ms);
}

function startTimers() {
  restartPollTimer();
  if (demoTimer) clearInterval(demoTimer);
  demoTimer = setInterval(() => {
    if (mode === 'DEMO') {
      demoIndex = (demoIndex + 1) % DEMO_AGENTS_TIMELINE.length;
      pushLiveState();
    }
  }, 2800);
}

function createWindow() {
  mainWindow = new BrowserWindow({
    width: 780,
    height: 360,
    minWidth: 640,
    minHeight: 300,
    frame: false,
    transparent: false,
    resizable: true,
    alwaysOnTop: Boolean(settings.alwaysOnTop),
    backgroundColor: '#d9d9dd',
    vibrancy: 'under-window',
    roundedCorners: true,
    hasShadow: true,
    title: 'Illuminate S1',
    webPreferences: {
      preload: path.join(__dirname, 'preload.js'),
      contextIsolation: true,
      nodeIntegration: false,
    },
  });

  applyWindowSettings();
  mainWindow.loadFile(path.join(__dirname, '..', 'ui', 'index.html'));
  mainWindow.webContents.on('did-finish-load', () => {
    pushLiveState();
  });
}

const ipcContext = {
  getMainWindow: () => mainWindow,
  getSettings: () => settings,
  updateSettings: (patch) => {
    settings = { ...settings, ...(patch || {}) };
    saveSettings(settings);
    return settings;
  },
  toggleMode: () => {
    if (mode === 'AUTO') {
      mode = 'DEMO';
      demoIndex = 0;
    } else {
      mode = 'AUTO';
    }
  },
  addPinnedFile: (fp) => {
    if (!pinnedFiles.includes(fp)) pinnedFiles.push(fp);
    mode = 'AUTO';
  },
  applyWindowSettings,
  restartPollTimer,
  s1ManagerOptions,
  getFullS1Telemetry,
  getCurrentPayload,
  sendState,
  pushLiveState,
};

registerHudIpc(ipcContext);
registerS1Ipc(ipcContext);

app.whenReady().then(() => {
  setOnUpdate(() => {
    if (mode === 'AUTO') pushLiveState();
  });
  createWindow();
  startTimers();
});

app.on('window-all-closed', () => {
  if (pollTimer) clearInterval(pollTimer);
  if (demoTimer) clearInterval(demoTimer);
  app.quit();
});

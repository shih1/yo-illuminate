const { app, BrowserWindow, ipcMain, dialog } = require('electron');
const fs = require('fs');
const os = require('os');
const path = require('path');
const { BRAIN_DIR, DEMO_AGENTS_TIMELINE, discoverAgents } = require('./scorer');
const {
  DEFAULT_S1_URL,
  setOnUpdate,
  clearOfflineBackoff,
  resetCache,
  getTelemetrySnapshot,
  pingSystemOne,
} = require('./systemOne');
const s1Manager = require('./s1ServerManager');
const s1Registry = require('./s1ModelRegistry');

const SETTINGS_DIR = path.join(os.homedir(), '.illuminate');
const SETTINGS_PATH = path.join(SETTINGS_DIR, 'hud-settings.json');

const DEFAULT_SETTINGS = {
  alwaysOnTop: false,
  allWorkspaces: false,
  pollIntervalMs: 1000,
  loopThreshold: 3,
  s1Endpoint: DEFAULT_S1_URL,
  s1SleepIdleSec: s1Manager.DEFAULT_SLEEP_IDLE_SEC,
  s1ModelPath: '',
};

function loadSettings() {
  try {
    if (fs.existsSync(SETTINGS_PATH)) {
      const parsed = JSON.parse(fs.readFileSync(SETTINGS_PATH, 'utf8'));
      return { ...DEFAULT_SETTINGS, ...parsed };
    }
  } catch {
    // fallback
  }
  return { ...DEFAULT_SETTINGS };
}

function saveSettings(next) {
  try {
    fs.mkdirSync(SETTINGS_DIR, { recursive: true });
    fs.writeFileSync(SETTINGS_PATH, JSON.stringify(next, null, 2) + '\n', 'utf8');
  } catch {
    // non-fatal
  }
}

let settings = loadSettings();
let mainWindow = null;
let mode = 'AUTO'; // 'AUTO' | 'DEMO'
let pinnedFiles = [];
let pollTimer = null;
let demoTimer = null;
let demoIndex = 0;

function applyWindowSettings() {
  if (!mainWindow || mainWindow.isDestroyed()) return;
  mainWindow.setAlwaysOnTop(Boolean(settings.alwaysOnTop));
  mainWindow.setVisibleOnAllWorkspaces(Boolean(settings.allWorkspaces), {
    visibleOnFullScreen: Boolean(settings.allWorkspaces),
  });
}

function getActiveS1Model() {
  return s1Registry.getActiveModel();
}

function s1ManagerOptions() {
  const active = getActiveS1Model();
  if (active) {
    return s1Registry.getModelManagerOptions(active, settings.s1SleepIdleSec);
  }
  return {
    endpoint: settings.s1Endpoint || DEFAULT_S1_URL,
    sleepIdleSeconds:
      settings.s1SleepIdleSec !== undefined ? Number(settings.s1SleepIdleSec) : s1Manager.DEFAULT_SLEEP_IDLE_SEC,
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
  const active = getActiveS1Model();
  const [procTel] = await Promise.all([
    s1Manager.getTelemetry({
      ...s1ManagerOptions(),
      checkHealth: true,
      includeMetrics: true,
      includeLogs: true,
    }),
  ]);
  const probeSnap = getTelemetrySnapshot();
  return {
    ...procTel,
    status: procTel.transition || (probeSnap.activeAgentId ? 'scoring' : procTel.status),
    activeModel: active,
    probes: probeSnap,
  };
}

async function getCurrentPayload() {
  const active = getActiveS1Model();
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
        launchAtBoot: s1Manager.getLaunchAtBootState(),
      },
      s1Models: s1Registry.getRegistrySnapshot(null),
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
  const procTel = await s1Manager.getTelemetry({
    ...s1ManagerOptions(),
    s1Proc: result.s1Proc,
  });
  return {
    ok: true,
    mode: 'AUTO',
    agents: result.agents,
    liveCount: result.liveCount,
    s1Server: mergeS1Status(result.s1Server, procTel, active),
    s1Models: s1Registry.getRegistrySnapshot(result.s1Proc),
    settings,
    updatedAt: result.updatedAt,
  };
}

let pushing = false;
async function pushLiveState() {
  if (!mainWindow || mainWindow.isDestroyed() || pushing) return;
  pushing = true;
  try {
    const payload = await getCurrentPayload();
    if (mainWindow && !mainWindow.isDestroyed()) {
      mainWindow.webContents.send('hud:state', payload);
    }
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
  mainWindow.loadFile(path.join(__dirname, 'index.html'));
  mainWindow.webContents.on('did-finish-load', () => {
    pushLiveState();
  });
}

ipcMain.handle('hud:get-state', async () => getCurrentPayload());
ipcMain.handle('hud:get-settings', () => settings);

ipcMain.handle('hud:update-settings', async (_event, patch) => {
  const prevEndpoint = settings.s1Endpoint;
  settings = { ...settings, ...(patch || {}) };
  if (settings.s1Endpoint !== prevEndpoint) {
    resetCache();
  }
  saveSettings(settings);
  applyWindowSettings();
  restartPollTimer();
  await pushLiveState();
  return settings;
});

ipcMain.handle('hud:toggle-mode', async () => {
  if (mode === 'AUTO') {
    mode = 'DEMO';
    demoIndex = 0;
  } else {
    mode = 'AUTO';
  }
  const payload = await getCurrentPayload();
  if (mainWindow && !mainWindow.isDestroyed()) {
    mainWindow.webContents.send('hud:state', payload);
  }
  return payload;
});

ipcMain.handle('hud:pick-transcript', async () => {
  const res = await dialog.showOpenDialog(mainWindow, {
    title: 'Add Agent Transcript (.jsonl)',
    defaultPath: fs.existsSync(BRAIN_DIR) ? BRAIN_DIR : undefined,
    properties: ['openFile'],
    filters: [{ name: 'JSONL Transcripts', extensions: ['jsonl', 'json'] }],
  });
  if (!res.canceled && res.filePaths.length > 0) {
    const fp = res.filePaths[0];
    if (!pinnedFiles.includes(fp)) pinnedFiles.push(fp);
    mode = 'AUTO';
    await pushLiveState();
  }
  return getCurrentPayload();
});

ipcMain.handle('hud:ensure-width', (_event, minWidthNeeded) => {
  if (!mainWindow || mainWindow.isDestroyed()) return;
  const [w, h] = mainWindow.getSize();
  if (w < minWidthNeeded) {
    mainWindow.setSize(minWidthNeeded, Math.max(h, 360), true);
  }
});

ipcMain.handle('s1:get-telemetry', async () => getFullS1Telemetry());

ipcMain.handle('s1:start', async () => {
  const startPromise = s1Manager.startServer(s1ManagerOptions());
  setImmediate(pushLiveState);
  const res = await startPromise;
  if (res.ok) clearOfflineBackoff();
  await pushLiveState();
  return { ...res, telemetry: await getFullS1Telemetry() };
});

ipcMain.handle('s1:stop', async () => {
  const stopPromise = s1Manager.stopServer(s1ManagerOptions());
  setImmediate(pushLiveState);
  const res = await stopPromise;
  await pushLiveState();
  return { ...res, telemetry: await getFullS1Telemetry() };
});

ipcMain.handle('s1:restart', async () => {
  const restartPromise = s1Manager.restartServer(s1ManagerOptions());
  setImmediate(pushLiveState);
  const res = await restartPromise;
  if (res.ok) clearOfflineBackoff();
  await pushLiveState();
  return { ...res, telemetry: await getFullS1Telemetry() };
});

ipcMain.handle('s1:set-boot', async (_event, enabled) => {
  const res = await s1Manager.setLaunchAtBoot(Boolean(enabled), s1ManagerOptions());
  if (res.ok && enabled) clearOfflineBackoff();
  await pushLiveState();
  return { ...res, telemetry: await getFullS1Telemetry() };
});

ipcMain.handle('s1:ping-probe', async () => {
  const active = getActiveS1Model();
  const res = await pingSystemOne({
    endpoint: active?.endpoint || settings.s1Endpoint,
    model: active?.apiModel || 'clef-flash',
    probeBank: active?.probeBank || 'impulse_8',
  });
  await pushLiveState();
  return { ...res, telemetry: await getFullS1Telemetry() };
});

ipcMain.handle('s1:get-models', () => s1Registry.getRegistrySnapshot());

ipcMain.handle('s1:hot-swap', async (_event, modelId) => {
  const swapPromise = s1Registry.hotSwapModel(modelId, {
    sleepIdleSeconds: settings.s1SleepIdleSec,
  });
  setImmediate(pushLiveState);
  const res = await swapPromise;
  if (res.ok && res.model) {
    settings.s1Endpoint = res.model.endpoint || settings.s1Endpoint;
    saveSettings(settings);
    resetCache();
  }
  await pushLiveState();
  return {
    ...res,
    telemetry: await getFullS1Telemetry(),
    registry: s1Registry.getRegistrySnapshot(),
  };
});

ipcMain.handle('s1:add-model', async (_event, input) => {
  const res = s1Registry.addModel(input);
  await pushLiveState();
  return { ...res, registry: s1Registry.getRegistrySnapshot() };
});

ipcMain.handle('s1:remove-model', async (_event, modelId) => {
  const res = s1Registry.removeModel(modelId);
  await pushLiveState();
  return { ...res, registry: s1Registry.getRegistrySnapshot() };
});

ipcMain.handle('s1:pick-gguf', async (_event, opts = {}) => {
  const defaultDir = fs.existsSync(s1Registry.MODELS_DIR) ? s1Registry.MODELS_DIR : os.homedir();
  const res = await dialog.showOpenDialog(mainWindow, {
    title: opts.title || 'Select Local S1 Model (.gguf)',
    defaultPath: defaultDir,
    properties: ['openFile'],
    filters: [{ name: 'GGUF Models', extensions: ['gguf'] }],
  });
  if (res.canceled || res.filePaths.length === 0) {
    return { canceled: true };
  }
  const filePath = res.filePaths[0];
  return {
    canceled: false,
    filePath,
    suggestedName: path.basename(filePath).replace(/\.gguf$/i, ''),
  };
});

ipcMain.handle('s1:run-benchmark', async (_event, modelId) => {
  try {
    const res = await s1Registry.runGoldenBenchmark(modelId || null);
    await pushLiveState();
    return { ...res, registry: s1Registry.getRegistrySnapshot() };
  } catch (err) {
    return { ok: false, error: err.message || String(err), registry: s1Registry.getRegistrySnapshot() };
  }
});

ipcMain.on('hud:close', () => {
  app.quit();
});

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

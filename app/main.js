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

function s1ManagerOptions() {
  return {
    endpoint: settings.s1Endpoint || DEFAULT_S1_URL,
    sleepIdleSeconds:
      settings.s1SleepIdleSec !== undefined ? Number(settings.s1SleepIdleSec) : s1Manager.DEFAULT_SLEEP_IDLE_SEC,
    modelPath: settings.s1ModelPath || undefined,
  };
}

function mergeS1Status(probeStatus, procTelemetry) {
  let status = procTelemetry.status;
  if (procTelemetry.transition) {
    status = procTelemetry.transition;
  } else if (probeStatus.status === 'scoring') {
    status = 'scoring';
  } else if (!procTelemetry.isLocal && probeStatus.status === 'online') {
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
    model: probeStatus.model || procTelemetry.config?.modelName || 'Clef-Flash',
    lastError: procTelemetry.lastError || probeStatus.lastError || null,
  };
}

async function getFullS1Telemetry() {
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
    probes: probeSnap,
  };
}

async function getCurrentPayload() {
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
        endpoint: settings.s1Endpoint,
        model: 'Clef-Flash (demo)',
        lastLatencyMs: 3620,
        queueDepth: 0,
        launchAtBoot: s1Manager.getLaunchAtBootState(),
      },
      settings,
      updatedAt: new Date().toISOString(),
    };
  }
  const result = await discoverAgents({
    loopThreshold: settings.loopThreshold,
    s1Endpoint: settings.s1Endpoint,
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
    s1Server: mergeS1Status(result.s1Server, procTel),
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
  const res = await pingSystemOne({ endpoint: settings.s1Endpoint });
  await pushLiveState();
  return { ...res, telemetry: await getFullS1Telemetry() };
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

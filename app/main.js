const { app, BrowserWindow, ipcMain, dialog } = require('electron');
const fs = require('fs');
const os = require('os');
const path = require('path');
const { BRAIN_DIR, DEMO_AGENTS_TIMELINE, discoverAgents } = require('./scorer');
const { DEFAULT_S1_URL, setOnUpdate, resetCache } = require('./systemOne');

const SETTINGS_DIR = path.join(os.homedir(), '.illuminate');
const SETTINGS_PATH = path.join(SETTINGS_DIR, 'hud-settings.json');

const DEFAULT_SETTINGS = {
  alwaysOnTop: false,
  allWorkspaces: false,
  pollIntervalMs: 1000,
  loopThreshold: 3,
  s1Endpoint: DEFAULT_S1_URL,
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

async function getCurrentPayload() {
  if (mode === 'DEMO') {
    const agents = DEMO_AGENTS_TIMELINE[demoIndex % DEMO_AGENTS_TIMELINE.length];
    return {
      ok: true,
      mode: 'DEMO',
      agents,
      liveCount: agents.length,
      s1Server: { status: 'online', endpoint: settings.s1Endpoint, model: 'Clef-Flash (demo)', lastLatencyMs: 3620, queueDepth: 0 },
      settings,
      updatedAt: new Date().toISOString(),
    };
  }
  const result = await discoverAgents({
    loopThreshold: settings.loopThreshold,
    s1Endpoint: settings.s1Endpoint,
    pinnedFiles,
  });
  return {
    ok: true,
    mode: 'AUTO',
    agents: result.agents,
    liveCount: result.liveCount,
    s1Server: result.s1Server,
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

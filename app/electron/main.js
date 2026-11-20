const { app, BrowserWindow } = require('electron');
const path = require('path');
const { requestDaemon, startBackendDaemon, stopBackendDaemon } = require('./backendClient');
const { loadSettings } = require('./settings');
const { registerHudIpc } = require('./ipc/hud');
const { registerS1Ipc } = require('./ipc/s1');

let settings = loadSettings();
let mainWindow = null;
let pollTimer = null;
let pushing = false;

function applyWindowSettings() {
  if (!mainWindow || mainWindow.isDestroyed()) return;
  mainWindow.setAlwaysOnTop(Boolean(settings.alwaysOnTop));
  mainWindow.setVisibleOnAllWorkspaces(Boolean(settings.allWorkspaces), {
    visibleOnFullScreen: Boolean(settings.allWorkspaces),
  });
}

async function getCurrentPayload() {
  const payload = await requestDaemon('GET', '/api/state');
  if (payload?.settings) settings = payload.settings;
  return payload;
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
  } catch {
    // ignore transient poll failure while daemon warms
  } finally {
    pushing = false;
  }
}

function restartPollTimer() {
  if (pollTimer) clearInterval(pollTimer);
  const ms = Math.max(400, Number(settings.pollIntervalMs) || 1000);
  pollTimer = setInterval(pushLiveState, ms);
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
  setLocalSettings: (next) => {
    settings = { ...settings, ...(next || {}) };
  },
  applyWindowSettings,
  restartPollTimer,
  getCurrentPayload,
  sendState,
  pushLiveState,
};

registerHudIpc(ipcContext);
registerS1Ipc(ipcContext);

app.whenReady().then(async () => {
  await startBackendDaemon();
  createWindow();
  restartPollTimer();
});

app.on('will-quit', () => {
  if (pollTimer) clearInterval(pollTimer);
  stopBackendDaemon();
});

app.on('window-all-closed', () => {
  app.quit();
});

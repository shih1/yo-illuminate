const { app, BrowserWindow } = require('electron');
const path = require('path');
const { requestDaemon, startBackendDaemon, stopBackendDaemon } = require('./backendClient');
const { registerHudIpc } = require('./ipc/hud');

let mainWindow = null;
let pollTimer = null;
let pushing = false;

async function getCurrentPayload() {
  return requestDaemon('GET', '/api/state');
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

function createWindow() {
  mainWindow = new BrowserWindow({
    width: 820,
    height: 420,
    minWidth: 640,
    minHeight: 320,
    frame: false,
    transparent: false,
    resizable: true,
    alwaysOnTop: false,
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

  mainWindow.loadFile(path.join(__dirname, '..', 'ui', 'index.html'));
  mainWindow.webContents.on('did-finish-load', () => {
    pushLiveState();
  });
}

registerHudIpc({
  getCurrentPayload,
  pushLiveState,
});

app.whenReady().then(async () => {
  await startBackendDaemon();
  createWindow();
  pollTimer = setInterval(pushLiveState, 1000);
});

app.on('will-quit', () => {
  if (pollTimer) clearInterval(pollTimer);
  stopBackendDaemon();
});

app.on('window-all-closed', () => {
  app.quit();
});

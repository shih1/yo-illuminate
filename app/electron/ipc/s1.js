const fs = require('fs');
const os = require('os');
const path = require('path');
const { dialog, ipcMain } = require('electron');
const { MODELS_DIR, requestDaemon } = require('../backendClient');

function registerS1Ipc(ctx) {
  ipcMain.handle('s1:get-telemetry', () => requestDaemon('GET', '/api/s1/telemetry'));

  ipcMain.handle('s1:start', async () => {
    const res = await requestDaemon('POST', '/api/s1/start');
    await ctx.pushLiveState();
    return res;
  });

  ipcMain.handle('s1:stop', async () => {
    const res = await requestDaemon('POST', '/api/s1/stop');
    await ctx.pushLiveState();
    return res;
  });

  ipcMain.handle('s1:restart', async () => {
    const res = await requestDaemon('POST', '/api/s1/restart');
    await ctx.pushLiveState();
    return res;
  });

  ipcMain.handle('s1:set-boot', async (_event, enabled) => {
    const res = await requestDaemon('POST', '/api/s1/boot', { enabled: Boolean(enabled) });
    await ctx.pushLiveState();
    return res;
  });

  ipcMain.handle('s1:ping-probe', async () => {
    const res = await requestDaemon('POST', '/api/s1/ping');
    await ctx.pushLiveState();
    return res;
  });

  ipcMain.handle('s1:get-models', () => requestDaemon('GET', '/api/s1/models'));

  ipcMain.handle('s1:hot-swap', async (_event, modelId) => {
    const res = await requestDaemon('POST', '/api/s1/models/hot-swap', { modelId });
    await ctx.pushLiveState();
    return res;
  });

  ipcMain.handle('s1:add-model', async (_event, input) => {
    const res = await requestDaemon('POST', '/api/s1/models/add', input);
    await ctx.pushLiveState();
    return res;
  });

  ipcMain.handle('s1:remove-model', async (_event, modelId) => {
    const res = await requestDaemon('POST', '/api/s1/models/remove', { modelId });
    await ctx.pushLiveState();
    return res;
  });

  ipcMain.handle('s1:pick-gguf', async (_event, opts = {}) => {
    const defaultDir = fs.existsSync(MODELS_DIR) ? MODELS_DIR : os.homedir();
    const res = await dialog.showOpenDialog(ctx.getMainWindow(), {
      title: opts.title || 'Select Local S1 Model (.gguf)',
      defaultPath: defaultDir,
      properties: ['openFile'],
      filters: [{ name: 'GGUF Models', extensions: ['gguf'] }],
    });
    if (res.canceled || res.filePaths.length === 0) return { canceled: true };
    const filePath = res.filePaths[0];
    return {
      canceled: false,
      filePath,
      suggestedName: path.basename(filePath).replace(/\.gguf$/i, ''),
    };
  });

  ipcMain.handle('s1:run-benchmark', async (_event, modelId) => {
    const res = await requestDaemon('POST', '/api/s1/benchmark', { modelId: modelId || '' }, 120000);
    await ctx.pushLiveState();
    return res;
  });

  ipcMain.handle('s1:explain-why', async (_event, req = {}) => {
    return requestDaemon('POST', '/api/s1/explain-why', req || {}, 35000);
  });
}

module.exports = { registerS1Ipc };

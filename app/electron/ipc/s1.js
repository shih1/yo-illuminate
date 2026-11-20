const fs = require('fs');
const os = require('os');
const path = require('path');
const { dialog, ipcMain } = require('electron');
const { MODELS_DIR } = require('../../s1/config');
const { clearOfflineBackoff, resetCache, pingSystemOne } = require('../../s1/queue');
const s1Server = require('../../s1/server');
const s1Models = require('../../s1/models');

function registerS1Ipc(ctx) {
  ipcMain.handle('s1:get-telemetry', async () => ctx.getFullS1Telemetry());

  ipcMain.handle('s1:start', async () => {
    const p = s1Server.startServer(ctx.s1ManagerOptions());
    setImmediate(ctx.pushLiveState);
    const res = await p;
    if (res.ok) clearOfflineBackoff();
    await ctx.pushLiveState();
    return { ...res, telemetry: await ctx.getFullS1Telemetry() };
  });

  ipcMain.handle('s1:stop', async () => {
    const p = s1Server.stopServer(ctx.s1ManagerOptions());
    setImmediate(ctx.pushLiveState);
    const res = await p;
    await ctx.pushLiveState();
    return { ...res, telemetry: await ctx.getFullS1Telemetry() };
  });

  ipcMain.handle('s1:restart', async () => {
    const p = s1Server.restartServer(ctx.s1ManagerOptions());
    setImmediate(ctx.pushLiveState);
    const res = await p;
    if (res.ok) clearOfflineBackoff();
    await ctx.pushLiveState();
    return { ...res, telemetry: await ctx.getFullS1Telemetry() };
  });

  ipcMain.handle('s1:set-boot', async (_event, enabled) => {
    const res = await s1Server.setLaunchAtBoot(Boolean(enabled), ctx.s1ManagerOptions());
    if (res.ok && enabled) clearOfflineBackoff();
    await ctx.pushLiveState();
    return { ...res, telemetry: await ctx.getFullS1Telemetry() };
  });

  ipcMain.handle('s1:ping-probe', async () => {
    const active = s1Models.getActiveModel();
    const res = await pingSystemOne({
      endpoint: active?.endpoint || ctx.getSettings().s1Endpoint,
      model: active?.apiModel || 'clef-flash',
      probeBank: active?.probeBank || 'impulse_8',
    });
    await ctx.pushLiveState();
    return { ...res, telemetry: await ctx.getFullS1Telemetry() };
  });

  ipcMain.handle('s1:get-models', () => s1Models.getRegistrySnapshot());

  ipcMain.handle('s1:hot-swap', async (_event, modelId) => {
    const p = s1Models.hotSwapModel(modelId, {
      sleepIdleSeconds: ctx.getSettings().s1SleepIdleSec,
    });
    setImmediate(ctx.pushLiveState);
    const res = await p;
    if (res.ok && res.model) {
      ctx.updateSettings({ s1Endpoint: res.model.endpoint || ctx.getSettings().s1Endpoint });
      resetCache();
    }
    await ctx.pushLiveState();
    return {
      ...res,
      telemetry: await ctx.getFullS1Telemetry(),
      registry: s1Models.getRegistrySnapshot(),
    };
  });

  ipcMain.handle('s1:add-model', async (_event, input) => {
    const res = s1Models.addModel(input);
    await ctx.pushLiveState();
    return { ...res, registry: s1Models.getRegistrySnapshot() };
  });

  ipcMain.handle('s1:remove-model', async (_event, modelId) => {
    const res = s1Models.removeModel(modelId);
    await ctx.pushLiveState();
    return { ...res, registry: s1Models.getRegistrySnapshot() };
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
    try {
      const res = await s1Models.runGoldenBenchmark(modelId || null);
      await ctx.pushLiveState();
      return { ...res, registry: s1Models.getRegistrySnapshot() };
    } catch (err) {
      return { ok: false, error: err.message || String(err), registry: s1Models.getRegistrySnapshot() };
    }
  });
}

module.exports = { registerS1Ipc };

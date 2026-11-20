const fs = require('fs');
const { app, dialog, ipcMain } = require('electron');
const { BRAIN_DIR, requestDaemon } = require('../backendClient');

function registerHudIpc(ctx) {
  ipcMain.handle('hud:get-state', async () => ctx.getCurrentPayload());
  ipcMain.handle('hud:get-settings', () => ctx.getSettings());

  ipcMain.handle('hud:update-settings', async (_event, patch) => {
    const next = await requestDaemon('POST', '/api/settings', patch || {});
    ctx.setLocalSettings(next);
    ctx.applyWindowSettings();
    ctx.restartPollTimer();
    await ctx.pushLiveState();
    return next;
  });

  ipcMain.handle('hud:toggle-mode', async () => {
    const payload = await requestDaemon('POST', '/api/mode/toggle');
    ctx.sendState(payload);
    return payload;
  });

  ipcMain.handle('hud:pick-transcript', async () => {
    const res = await dialog.showOpenDialog(ctx.getMainWindow(), {
      title: 'Add Agent Transcript (.jsonl)',
      defaultPath: fs.existsSync(BRAIN_DIR) ? BRAIN_DIR : undefined,
      properties: ['openFile'],
      filters: [{ name: 'JSONL Transcripts', extensions: ['jsonl', 'json'] }],
    });
    if (!res.canceled && res.filePaths.length > 0) {
      const payload = await requestDaemon('POST', '/api/pin-transcript', {
        filePath: res.filePaths[0],
      });
      ctx.sendState(payload);
      return payload;
    }
    return ctx.getCurrentPayload();
  });

  ipcMain.handle('hud:ensure-width', (_event, minWidthNeeded) => {
    const win = ctx.getMainWindow();
    if (!win || win.isDestroyed()) return;
    const [w, h] = win.getSize();
    if (w < minWidthNeeded) {
      win.setSize(minWidthNeeded, Math.max(h, 360), true);
    }
  });

  ipcMain.handle('tasks:get-plan', async (_event, taskId) => {
    const q = encodeURIComponent(String(taskId || ''));
    return requestDaemon('GET', `/api/tasks/plan?id=${q}`);
  });

  ipcMain.on('hud:close', () => {
    app.quit();
  });
}

module.exports = { registerHudIpc };

const fs = require('fs');
const { app, dialog, ipcMain } = require('electron');
const { BRAIN_DIR } = require('../../agents/transcripts');
const { resetCache } = require('../../s1/queue');

function registerHudIpc(ctx) {
  ipcMain.handle('hud:get-state', async () => ctx.getCurrentPayload());
  ipcMain.handle('hud:get-settings', () => ctx.getSettings());

  ipcMain.handle('hud:update-settings', async (_event, patch) => {
    const prevEndpoint = ctx.getSettings().s1Endpoint;
    const next = ctx.updateSettings(patch);
    if (next.s1Endpoint !== prevEndpoint) resetCache();
    ctx.applyWindowSettings();
    ctx.restartPollTimer();
    await ctx.pushLiveState();
    return next;
  });

  ipcMain.handle('hud:toggle-mode', async () => {
    ctx.toggleMode();
    const payload = await ctx.getCurrentPayload();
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
      ctx.addPinnedFile(res.filePaths[0]);
      await ctx.pushLiveState();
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

  ipcMain.on('hud:close', () => {
    app.quit();
  });
}

module.exports = { registerHudIpc };

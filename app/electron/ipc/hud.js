const { app, ipcMain } = require('electron');
const { requestDaemon } = require('../backendClient');

function registerHudIpc(ctx) {
  ipcMain.handle('hud:get-state', async () => ctx.getCurrentPayload());

  ipcMain.handle('s1:hot-swap', async (_event, modelId) => {
    const res = await requestDaemon('POST', '/api/s1/models/hot-swap', { modelId });
    await ctx.pushLiveState();
    return res;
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

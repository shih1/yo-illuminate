const { contextBridge, ipcRenderer } = require('electron');

contextBridge.exposeInMainWorld('illuminate', {
  onState: (cb) => ipcRenderer.on('hud:state', (_event, payload) => cb(payload)),
  requestState: () => ipcRenderer.invoke('hud:get-state'),
  hotSwapS1Model: (modelId) => ipcRenderer.invoke('s1:hot-swap', modelId),
  getTaskPlan: (taskId) => ipcRenderer.invoke('tasks:get-plan', taskId),
  closeApp: () => ipcRenderer.send('hud:close'),
});

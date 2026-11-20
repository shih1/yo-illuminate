const { contextBridge, ipcRenderer } = require('electron');

contextBridge.exposeInMainWorld('illuminate', {
  onState: (cb) => ipcRenderer.on('hud:state', (_event, payload) => cb(payload)),
  requestState: () => ipcRenderer.invoke('hud:get-state'),
  getSettings: () => ipcRenderer.invoke('hud:get-settings'),
  updateSettings: (patch) => ipcRenderer.invoke('hud:update-settings', patch),
  toggleMode: () => ipcRenderer.invoke('hud:toggle-mode'),
  pickTranscript: () => ipcRenderer.invoke('hud:pick-transcript'),
  ensureWidth: (w) => ipcRenderer.invoke('hud:ensure-width', w),
  closeApp: () => ipcRenderer.send('hud:close'),
});

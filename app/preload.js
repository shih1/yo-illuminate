const { contextBridge, ipcRenderer } = require('electron');

contextBridge.exposeInMainWorld('illuminate', {
  onState: (cb) => ipcRenderer.on('hud:state', (_event, payload) => cb(payload)),
  requestState: () => ipcRenderer.invoke('hud:get-state'),
  getSettings: () => ipcRenderer.invoke('hud:get-settings'),
  updateSettings: (patch) => ipcRenderer.invoke('hud:update-settings', patch),
  toggleMode: () => ipcRenderer.invoke('hud:toggle-mode'),
  pickTranscript: () => ipcRenderer.invoke('hud:pick-transcript'),
  ensureWidth: (w) => ipcRenderer.invoke('hud:ensure-width', w),
  getS1Telemetry: () => ipcRenderer.invoke('s1:get-telemetry'),
  startS1Server: () => ipcRenderer.invoke('s1:start'),
  stopS1Server: () => ipcRenderer.invoke('s1:stop'),
  restartS1Server: () => ipcRenderer.invoke('s1:restart'),
  setS1LaunchAtBoot: (enabled) => ipcRenderer.invoke('s1:set-boot', enabled),
  pingS1Server: () => ipcRenderer.invoke('s1:ping-probe'),
  closeApp: () => ipcRenderer.send('hud:close'),
});

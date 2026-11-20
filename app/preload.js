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
  getS1Models: () => ipcRenderer.invoke('s1:get-models'),
  hotSwapS1Model: (modelId) => ipcRenderer.invoke('s1:hot-swap', modelId),
  addS1Model: (input) => ipcRenderer.invoke('s1:add-model', input),
  removeS1Model: (modelId) => ipcRenderer.invoke('s1:remove-model', modelId),
  pickS1Gguf: (opts) => ipcRenderer.invoke('s1:pick-gguf', opts),
  runS1Benchmark: (modelId) => ipcRenderer.invoke('s1:run-benchmark', modelId),
  closeApp: () => ipcRenderer.send('hud:close'),
});

(() => {
  const HUD = window.HUD;
  const { els, state } = HUD;

  let initialWidthAdjusted = false;

  function syncSettingsUI(s) {
    if (!s) return;
    els.optAlwaysOnTop.checked = Boolean(s.alwaysOnTop);
    els.optAllWorkspaces.checked = Boolean(s.allWorkspaces);
    els.optLoopThreshold.value = String(s.loopThreshold || 3);
    els.optPollMs.value = String(s.pollIntervalMs || 1000);
    if (document.activeElement !== els.optS1Endpoint) {
      els.optS1Endpoint.value = s.s1Endpoint || 'http://127.0.0.1:8080/v1/systemone';
    }
    if (els.optS1SleepSec) {
      els.optS1SleepSec.value = String(s.s1SleepIdleSec ?? 60);
    }
    if (els.optLlmEndpoint && document.activeElement !== els.optLlmEndpoint) {
      els.optLlmEndpoint.value = s.llmEndpoint || 'http://127.0.0.1:11434/api/chat';
    }
    if (els.optLlmModel && document.activeElement !== els.optLlmModel) {
      els.optLlmModel.value = s.llmModel || 'deepseek-coder:latest';
    }
    const bootEnabled = Boolean(state.latestPayload.s1Server?.launchAtBoot?.enabled);
    if (els.optS1LaunchAtBoot) els.optS1LaunchAtBoot.checked = bootEnabled;
    if (els.optS1BootPanel) els.optS1BootPanel.checked = bootEnabled;
  }

  function renderAll(force = false) {
    const mode = state.latestPayload.mode || 'AUTO';
    els.modeTopBtn.textContent = mode;
    els.modeTopBtn.classList.toggle('is-demo', mode === 'DEMO');
    els.pulseDot.classList.toggle('demo', mode === 'DEMO');
    els.agentCountBadge.textContent = `${state.latestPayload.liveCount || 0} live`;
    if (state.latestPayload.s1Models) state.s1ModelsState = state.latestPayload.s1Models;

    HUD.renderS1Badge();
    HUD.renderS1ModelSelect();

    if (!initialWidthAdjusted && HUD.getActiveAgents().length >= 2) {
      initialWidthAdjusted = true;
      window.illuminate.ensureWidth(1040);
    }

    HUD.renderSidebar(force);
    HUD.renderStage(force);
    if (!els.whyPanel.classList.contains('hidden')) HUD.renderBreakdown();
    if (els.s1Panel && !els.s1Panel.classList.contains('hidden')) {
      if (state.s1PanelTab === 'models') HUD.renderS1ModelsPanel();
      HUD.refreshS1Telemetry(false);
    }
  }

  function handlePayload(payload) {
    if (!payload || !payload.ok) return;
    state.latestPayload = payload;
    if (payload.settings) syncSettingsUI(payload.settings);
    renderAll(false);
  }

  async function savePatch(patch) {
    syncSettingsUI(await window.illuminate.updateSettings(patch));
  }

  Object.assign(HUD, { renderAll, handlePayload });

  // Top-right filter & sort
  els.filterInput.addEventListener('input', () => {
    state.filterText = els.filterInput.value;
    renderAll(true);
  });

  els.sortSelect.addEventListener('change', () => {
    state.sortBy = els.sortSelect.value;
    renderAll(true);
  });

  // Drop-zone wiring for drag-to-split
  els.dropZones.querySelectorAll('.drop-zone').forEach((zone) => {
    zone.addEventListener('dragover', (ev) => {
      ev.preventDefault();
      ev.dataTransfer.dropEffect = 'copy';
      zone.classList.add('over');
    });
    zone.addEventListener('dragleave', () => zone.classList.remove('over'));
    zone.addEventListener('drop', (ev) => {
      ev.preventDefault();
      zone.classList.remove('over');
      els.dropZones.classList.add('hidden');
      const droppedId = ev.dataTransfer.getData('text/plain') || state.draggedAgentId;
      if (droppedId) HUD.createSplitView(droppedId, zone.dataset.drop);
    });
  });

  // Quick split button
  els.quickSplitBtn.addEventListener('click', () => {
    const agents = HUD.getFilteredSortedAgents();
    if (agents.length < 2) return;
    state.selection = { type: 'agent', id: agents[0].id };
    HUD.createSplitView(agents[1].id, 'right');
  });

  els.modeTopBtn.addEventListener('click', async () => handlePayload(await window.illuminate.toggleMode()));
  els.pickFileBtn.addEventListener('click', async () => handlePayload(await window.illuminate.pickTranscript()));

  els.settingsBtn.addEventListener('click', () => {
    els.whyPanel.classList.add('hidden');
    els.s1Panel.classList.add('hidden');
    els.settingsPanel.classList.toggle('hidden');
  });

  els.closeSettingsBtn.addEventListener('click', () => els.settingsPanel.classList.add('hidden'));
  els.closeWhyBtn.addEventListener('click', () => els.whyPanel.classList.add('hidden'));

  els.optAlwaysOnTop.addEventListener('change', () => savePatch({ alwaysOnTop: els.optAlwaysOnTop.checked }));
  els.optAllWorkspaces.addEventListener('change', () => savePatch({ allWorkspaces: els.optAllWorkspaces.checked }));
  els.optLoopThreshold.addEventListener('change', () => savePatch({ loopThreshold: Number(els.optLoopThreshold.value) }));
  els.optPollMs.addEventListener('change', () => savePatch({ pollIntervalMs: Number(els.optPollMs.value) }));
  els.optS1Endpoint.addEventListener('change', () => {
    const v = els.optS1Endpoint.value.trim();
    if (v) savePatch({ s1Endpoint: v });
  });
  els.optS1SleepSec?.addEventListener('change', () => savePatch({ s1SleepIdleSec: Number(els.optS1SleepSec.value) }));
  els.optLlmEndpoint?.addEventListener('change', () => {
    const v = els.optLlmEndpoint.value.trim();
    if (v) savePatch({ llmEndpoint: v });
  });
  els.optLlmModel?.addEventListener('change', () => {
    const v = els.optLlmModel.value.trim();
    if (v) savePatch({ llmModel: v });
  });
  els.closeBtn.addEventListener('click', () => window.illuminate.closeApp());

  HUD.bindS1PanelEvents();

  window.illuminate.onState(handlePayload);
  window.illuminate.requestState().then(handlePayload);
  window.illuminate.getSettings().then(syncSettingsUI);
})();

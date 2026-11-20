const fs = require('fs');
const path = require('path');
const {
  DEFAULT_S1_URL,
  DEFAULT_SLEEP_IDLE_SEC,
  ILLUMINATE_DIR,
  MODELS_DIR,
  REGISTRY_PATH,
  HF_HUB_DIR,
  parseEndpoint,
  resolveModelPath,
} = require('./config');
const { DEFAULT_PROBE_BANK, PROBE_BANKS } = require('./probes');
const server = require('./server');
const { loadBenchmarks, runGoldenSuite } = require('./benchmark');

function slugifyId(text) {
  return (
    String(text || 'model')
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, '-')
      .replace(/^-+|-+$/g, '')
      .slice(0, 40) || 'model'
  );
}

/**
 * Auto-discovers local GGUF model files on disk (ignoring vision mmproj projectors).
 * Scans ~/.illuminate/models and ~/.cache/huggingface/hub.
 */
function discoverLocalGgufs() {
  const found = [];
  const seenRealPaths = new Set();

  function addFile(filePath, origin) {
    try {
      const base = path.basename(filePath);
      const lower = base.toLowerCase();
      if (!lower.endsWith('.gguf') || lower.startsWith('mmproj-')) return;
      const real = fs.realpathSync(filePath);
      if (seenRealPaths.has(real)) return;
      seenRealPaths.add(real);
      const stat = fs.statSync(filePath);
      found.push({
        filePath,
        fileName: base,
        sizeBytes: stat.size,
        sizeGb: Number((stat.size / (1024 * 1024 * 1024)).toFixed(2)),
        mtimeMs: stat.mtimeMs,
        origin,
      });
    } catch {
      // skip unreadable
    }
  }

  if (fs.existsSync(MODELS_DIR)) {
    try {
      for (const entry of fs.readdirSync(MODELS_DIR, { withFileTypes: true })) {
        const full = path.join(MODELS_DIR, entry.name);
        if (entry.isFile() || entry.isSymbolicLink()) {
          addFile(full, 'illuminate');
        } else if (entry.isDirectory()) {
          for (const sub of fs.readdirSync(full, { withFileTypes: true })) {
            if (sub.isFile() || sub.isSymbolicLink()) {
              addFile(path.join(full, sub.name), 'illuminate');
            }
          }
        }
      }
    } catch {
      // ignore
    }
  }

  if (fs.existsSync(HF_HUB_DIR)) {
    try {
      for (const repoDir of fs.readdirSync(HF_HUB_DIR, { withFileTypes: true })) {
        if (!repoDir.isDirectory() || !repoDir.name.startsWith('models--')) continue;
        const snapsDir = path.join(HF_HUB_DIR, repoDir.name, 'snapshots');
        if (!fs.existsSync(snapsDir)) continue;
        for (const snap of fs.readdirSync(snapsDir, { withFileTypes: true })) {
          if (!snap.isDirectory()) continue;
          const snapPath = path.join(snapsDir, snap.name);
          for (const f of fs.readdirSync(snapPath, { withFileTypes: true })) {
            if (f.isFile() || f.isSymbolicLink()) {
              addFile(path.join(snapPath, f.name), 'hf_cache');
            }
          }
        }
      }
    } catch {
      // ignore
    }
  }

  return found.sort((a, b) => b.mtimeMs - a.mtimeMs);
}

function buildDefaultModels() {
  const defaultGguf = resolveModelPath();
  if (!defaultGguf) return [];
  const base = {
    source: 'local_gguf',
    modelPath: defaultGguf,
    hfRepo: null,
    loraPath: null,
    endpoint: DEFAULT_S1_URL,
    apiModel: 'clef-flash',
    batchSize: 8192,
    sleepIdleSeconds: DEFAULT_SLEEP_IDLE_SEC,
    builtin: true,
  };
  return [
    { ...base, id: 'clef-flash-8p', name: 'Clef-Flash Q4 · 8-probe', probeBank: 'impulse_8' },
    { ...base, id: 'clef-flash-fast5', name: 'Clef-Flash Q4 · Fast 5-probe', probeBank: 'fast_5' },
    { ...base, id: 'clef-flash-coding8', name: 'Clef-Flash Q4 · Coding Gate', probeBank: 'coding_8' },
  ];
}

function normalizeModel(raw) {
  const source = ['local_gguf', 'hf_repo', 'external_http'].includes(raw?.source)
    ? raw.source
    : raw?.hfRepo
      ? 'hf_repo'
      : raw?.modelPath
        ? 'local_gguf'
        : 'external_http';
  const probeBank = PROBE_BANKS[raw?.probeBank] ? raw.probeBank : DEFAULT_PROBE_BANK;
  const endpoint = String(raw?.endpoint || DEFAULT_S1_URL).trim() || DEFAULT_S1_URL;
  return {
    id: String(raw?.id || slugifyId(raw?.name)),
    name: String(raw?.name || 'Unnamed S1 Model').trim(),
    source,
    modelPath: raw?.modelPath ? String(raw.modelPath).trim() : null,
    hfRepo: raw?.hfRepo ? String(raw.hfRepo).trim() : null,
    loraPath: raw?.loraPath ? String(raw.loraPath).trim() : null,
    endpoint,
    apiModel: String(raw?.apiModel || 'clef-flash').trim() || 'clef-flash',
    probeBank,
    batchSize: Number(raw?.batchSize) || 8192,
    sleepIdleSeconds:
      raw?.sleepIdleSeconds !== undefined && raw?.sleepIdleSeconds !== null
        ? Number(raw.sleepIdleSeconds)
        : DEFAULT_SLEEP_IDLE_SEC,
    builtin: Boolean(raw?.builtin),
  };
}

function saveRegistry(state) {
  try {
    fs.mkdirSync(ILLUMINATE_DIR, { recursive: true });
    fs.writeFileSync(REGISTRY_PATH, JSON.stringify(state, null, 2) + '\n', 'utf8');
  } catch {
    // non-fatal
  }
}

function loadRegistry() {
  let saved = null;
  try {
    if (fs.existsSync(REGISTRY_PATH)) {
      const parsed = JSON.parse(fs.readFileSync(REGISTRY_PATH, 'utf8'));
      if (Array.isArray(parsed.models)) saved = parsed;
    }
  } catch {
    // will re-seed below
  }

  let models = saved ? saved.models.map(normalizeModel) : buildDefaultModels();
  if (models.length === 0) models = buildDefaultModels();

  const discovered = discoverLocalGgufs();
  const knownPaths = new Set(models.map((m) => m.modelPath).filter(Boolean));
  let dirty = !saved;

  for (const g of discovered) {
    if (knownPaths.has(g.filePath)) continue;
    knownPaths.add(g.filePath);
    const baseLabel = g.fileName.replace(/\.gguf$/i, '');
    let id = slugifyId(baseLabel);
    if (models.some((m) => m.id === id)) id = `${id}-${Math.floor(g.sizeGb * 10)}`;
    models.push(
      normalizeModel({
        id,
        name: `${baseLabel} (${g.sizeGb}G)`,
        source: 'local_gguf',
        modelPath: g.filePath,
        endpoint: DEFAULT_S1_URL,
        apiModel: baseLabel,
        probeBank: DEFAULT_PROBE_BANK,
        builtin: false,
      })
    );
    dirty = true;
  }

  let activeId = saved?.activeId || models[0]?.id || null;
  if (activeId && !models.some((m) => m.id === activeId)) {
    activeId = models[0]?.id || null;
    dirty = true;
  }

  const state = { activeId, models };
  if (dirty) saveRegistry(state);
  return state;
}

function getActiveModel() {
  const reg = loadRegistry();
  return reg.models.find((m) => m.id === reg.activeId) || reg.models[0] || null;
}

function addModel(input) {
  const reg = loadRegistry();
  const baseId = slugifyId(input?.id || input?.name || path.basename(input?.modelPath || input?.hfRepo || 'model'));
  let id = baseId;
  let n = 2;
  while (reg.models.some((m) => m.id === id)) {
    id = `${baseId}-${n++}`;
  }
  const model = normalizeModel({ ...input, id, builtin: false });
  reg.models.push(model);
  if (!reg.activeId) reg.activeId = model.id;
  saveRegistry(reg);
  return { ok: true, model, registry: reg };
}

function removeModel(modelId) {
  const reg = loadRegistry();
  const idx = reg.models.findIndex((m) => m.id === modelId);
  if (idx === -1) return { ok: false, error: `Model not found: ${modelId}` };
  if (reg.models.length <= 1) return { ok: false, error: 'Cannot remove the last remaining S1 model.' };
  reg.models.splice(idx, 1);
  if (reg.activeId === modelId) reg.activeId = reg.models[0]?.id || null;
  saveRegistry(reg);
  return { ok: true, registry: reg };
}

/**
 * Checks whether switching to `targetModel` can happen with 0ms instant hot-swap
 * (same running weights/LoRA/port, or external HTTP endpoint) vs requiring llama serve reload.
 */
function classifySwapMode(targetModel, runningProc) {
  if (!targetModel) return 'reload';
  if (targetModel.source === 'external_http') return 'instant';
  if (!runningProc) return 'start';

  const ep = parseEndpoint(targetModel.endpoint);
  const runningCmd = String(runningProc.command || '');
  const samePort = (runningProc.port || 8080) === ep.port;
  const targetLora = targetModel.loraPath || '';
  const loraMatch = runningCmd.match(/(?:^|\s)--lora\s+(\S+)/);
  const runningLora = loraMatch ? loraMatch[1] : '';

  if (!samePort || targetLora !== runningLora) return 'reload';

  if (targetModel.source === 'local_gguf' && targetModel.modelPath) {
    if (runningProc.modelPath === targetModel.modelPath || runningCmd.includes(targetModel.modelPath)) {
      return 'instant';
    }
  }
  if (targetModel.source === 'hf_repo' && targetModel.hfRepo) {
    if (runningCmd.includes(targetModel.hfRepo)) return 'instant';
  }
  return 'reload';
}

function getModelManagerOptions(model, fallbackSleepSec) {
  return {
    source: model.source,
    endpoint: model.endpoint || DEFAULT_S1_URL,
    modelPath: model.modelPath || undefined,
    hfRepo: model.hfRepo || undefined,
    loraPath: model.loraPath || undefined,
    batchSize: model.batchSize || 8192,
    sleepIdleSeconds:
      model.sleepIdleSeconds !== undefined && model.sleepIdleSeconds !== null
        ? Number(model.sleepIdleSeconds)
        : fallbackSleepSec ?? DEFAULT_SLEEP_IDLE_SEC,
  };
}

/**
 * Hot-swaps to `modelId`:
 *  - Instant (0ms) if external_http or weights/LoRA/port already loaded on llama serve
 *  - Managed restart (~4-14s) if weights/LoRA/port changed (also syncs LaunchAgent if enabled)
 */
async function hotSwapModel(modelId, options = {}) {
  const reg = loadRegistry();
  const target = reg.models.find((m) => m.id === modelId);
  if (!target) return { ok: false, error: `Unknown S1 model id: ${modelId}` };

  const runningProc = server.findS1Process(target.endpoint);
  const swapMode = classifySwapMode(target, runningProc);

  reg.activeId = target.id;
  saveRegistry(reg);

  if (swapMode === 'instant') {
    return { ok: true, swapMode: 'instant', model: target, registry: reg };
  }

  const mgrOpts = getModelManagerOptions(target, options.sleepIdleSeconds);
  const srvRes =
    swapMode === 'start'
      ? await server.startServer(mgrOpts)
      : await server.restartServer(mgrOpts);

  if (!srvRes.ok) {
    return { ok: false, swapMode, error: srvRes.error || 'Failed to load model', model: target, registry: reg };
  }
  return { ok: true, swapMode, pid: srvRes.pid || null, model: target, registry: reg };
}

async function runGoldenBenchmark(modelId = null) {
  const reg = loadRegistry();
  const target = (modelId ? reg.models.find((m) => m.id === modelId) : getActiveModel()) || null;
  if (!target) return { ok: false, error: 'No S1 model selected.' };
  return runGoldenSuite(target, { persist: true });
}

function getRegistrySnapshot(runningProc = undefined) {
  const reg = loadRegistry();
  const benchmarks = loadBenchmarks();
  const proc = runningProc !== undefined ? runningProc : server.findS1Process();
  const models = reg.models.map((m) => ({
    ...m,
    isActive: m.id === reg.activeId,
    swapMode: classifySwapMode(m, proc),
    probeBankLabel: PROBE_BANKS[m.probeBank]?.label || m.probeBank,
    benchmark: benchmarks[m.id] || null,
    existsOnDisk: m.source === 'local_gguf' ? Boolean(m.modelPath && fs.existsSync(m.modelPath)) : true,
  }));

  return {
    activeId: reg.activeId,
    models,
    probeBanks: Object.values(PROBE_BANKS).map((b) => ({
      id: b.id,
      label: b.label,
      desc: b.desc,
      count: b.probes.length,
    })),
    modelsDir: MODELS_DIR,
    registryPath: REGISTRY_PATH,
    benchmarks,
  };
}

// CLI: `node s1/models.js list|use <id>|bench [id]`
if (require.main === module) {
  const [cmd, arg] = process.argv.slice(2);
  (async () => {
    if (cmd === 'use' && arg) {
      const res = await hotSwapModel(arg);
      console.log(JSON.stringify(res, null, 2));
      if (!res.ok) process.exit(1);
    } else if (cmd === 'bench') {
      const res = await runGoldenBenchmark(arg || null);
      console.log(JSON.stringify(res, null, 2));
      if (!res.ok) process.exit(1);
    } else {
      console.log(JSON.stringify(getRegistrySnapshot(), null, 2));
    }
  })().catch((err) => {
    console.error(err.message || err);
    process.exit(1);
  });
}

module.exports = {
  discoverLocalGgufs,
  loadRegistry,
  saveRegistry,
  getActiveModel,
  addModel,
  removeModel,
  classifySwapMode,
  getModelManagerOptions,
  hotSwapModel,
  runGoldenBenchmark,
  getRegistrySnapshot,
};

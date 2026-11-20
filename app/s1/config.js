const fs = require('fs');
const os = require('os');
const path = require('path');

const DEFAULT_S1_URL = process.env.ILLUMINATE_S1_URL || 'http://127.0.0.1:8080/v1/systemone';
const DEFAULT_SLEEP_IDLE_SEC = 60;
const LAUNCHD_LABEL = 'com.illuminate.s1-server';

const ILLUMINATE_DIR = path.join(os.homedir(), '.illuminate');
const MODELS_DIR = path.join(ILLUMINATE_DIR, 'models');
const SETTINGS_PATH = path.join(ILLUMINATE_DIR, 'hud-settings.json');
const REGISTRY_PATH = path.join(ILLUMINATE_DIR, 's1-models.json');
const BENCHMARKS_PATH = path.join(ILLUMINATE_DIR, 's1-benchmarks.json');
const LOG_PATH = path.join(ILLUMINATE_DIR, 's1-server.log');

const LAUNCH_AGENTS_DIR = path.join(os.homedir(), 'Library', 'LaunchAgents');
const PLIST_PATH = path.join(LAUNCH_AGENTS_DIR, `${LAUNCHD_LABEL}.plist`);

const HF_HUB_DIR = path.join(os.homedir(), '.cache', 'huggingface', 'hub');
const HF_CLEF_SNAPSHOTS_DIR = path.join(HF_HUB_DIR, 'models--ggml-org--Clef-Flash-GGUF', 'snapshots');
const GOLDEN_CASES_PATH = path.join(__dirname, '..', '..', 'tests', 'golden_contexts.json');

function parseEndpoint(endpoint = DEFAULT_S1_URL) {
  let url;
  try {
    url = new URL(endpoint || DEFAULT_S1_URL);
  } catch {
    url = new URL(DEFAULT_S1_URL);
  }
  const protocol = url.protocol === 'https:' ? 'https:' : 'http:';
  const host = url.hostname || '127.0.0.1';
  const port = Number(url.port) || (protocol === 'https:' ? 443 : 8080);
  const baseUrl = `${protocol}//${host}:${port}`;
  const isLocal = host === '127.0.0.1' || host === 'localhost' || host === '::1';
  return { protocol, host, port, baseUrl, isLocal, endpoint: url.toString() };
}

function resolveLlamaBinary(customPath) {
  const candidates = [
    customPath,
    process.env.ILLUMINATE_LLAMA_BIN,
    '/opt/homebrew/bin/llama',
    '/usr/local/bin/llama',
  ].filter(Boolean);

  for (const p of candidates) {
    try {
      if (fs.existsSync(p) && fs.statSync(p).isFile()) return p;
    } catch {
      // keep checking
    }
  }
  return null;
}

function resolveModelPath(customPath) {
  if (customPath) {
    try {
      if (fs.existsSync(customPath)) return customPath;
    } catch {
      // fall through
    }
  }
  if (process.env.ILLUMINATE_S1_MODEL && fs.existsSync(process.env.ILLUMINATE_S1_MODEL)) {
    return process.env.ILLUMINATE_S1_MODEL;
  }
  if (!fs.existsSync(HF_CLEF_SNAPSHOTS_DIR)) return null;

  try {
    const snapshots = fs
      .readdirSync(HF_CLEF_SNAPSHOTS_DIR, { withFileTypes: true })
      .filter((d) => d.isDirectory())
      .map((d) => {
        const dir = path.join(HF_CLEF_SNAPSHOTS_DIR, d.name);
        let mtimeMs = 0;
        try {
          mtimeMs = fs.statSync(dir).mtimeMs;
        } catch {
          // ignore
        }
        return { dir, mtimeMs };
      })
      .sort((a, b) => b.mtimeMs - a.mtimeMs);

    for (const snap of snapshots) {
      const preferred = path.join(snap.dir, 'Clef-Flash-Q4_K_M.gguf');
      if (fs.existsSync(preferred)) return preferred;
      const files = fs.readdirSync(snap.dir);
      const anyGguf = files.find(
        (f) => f.toLowerCase().endsWith('.gguf') && !f.toLowerCase().startsWith('mmproj-')
      );
      if (anyGguf) return path.join(snap.dir, anyGguf);
    }
  } catch {
    // ignore
  }
  return null;
}

module.exports = {
  DEFAULT_S1_URL,
  DEFAULT_SLEEP_IDLE_SEC,
  LAUNCHD_LABEL,
  ILLUMINATE_DIR,
  MODELS_DIR,
  SETTINGS_PATH,
  REGISTRY_PATH,
  BENCHMARKS_PATH,
  LOG_PATH,
  LAUNCH_AGENTS_DIR,
  PLIST_PATH,
  HF_HUB_DIR,
  HF_CLEF_SNAPSHOTS_DIR,
  GOLDEN_CASES_PATH,
  parseEndpoint,
  resolveLlamaBinary,
  resolveModelPath,
};

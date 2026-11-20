const { execFileSync, spawn } = require('child_process');
const fs = require('fs');
const path = require('path');
const { runPsAux, classifyProcess } = require('../agents/processes');
const {
  DEFAULT_S1_URL,
  DEFAULT_SLEEP_IDLE_SEC,
  LAUNCHD_LABEL,
  ILLUMINATE_DIR,
  LOG_PATH,
  LAUNCH_AGENTS_DIR,
  PLIST_PATH,
  HF_CLEF_SNAPSHOTS_DIR,
  parseEndpoint,
  resolveLlamaBinary,
  resolveModelPath,
} = require('./config');
const { checkHealth, fetchPrometheusMetrics } = require('./client');

// In-memory lifecycle state for active Electron session
const lifecycle = {
  transition: null, // null | 'starting' | 'stopping' | 'restarting'
  lastError: null,
  managedPid: null,
  startedAtMs: null,
};

function xmlEsc(str) {
  return String(str ?? '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&apos;');
}

function sleep(ms) {
  return new Promise((r) => setTimeout(r, ms));
}

function isPidAlive(pid) {
  if (!pid || !Number.isFinite(pid)) return false;
  try {
    process.kill(pid, 0);
    return true;
  } catch {
    return false;
  }
}

function buildServeArgs(options = {}) {
  const ep = parseEndpoint(options.endpoint || DEFAULT_S1_URL);
  const source = options.source || (options.hfRepo ? 'hf_repo' : 'local_gguf');
  const sleepSec =
    options.sleepIdleSeconds !== undefined && options.sleepIdleSeconds !== null
      ? Number(options.sleepIdleSeconds)
      : DEFAULT_SLEEP_IDLE_SEC;
  const batchSize = Number(options.batchSize) || 8192;

  const args = ['serve'];
  let modelPath = null;
  let hfRepo = null;

  if (source === 'hf_repo' && options.hfRepo) {
    hfRepo = String(options.hfRepo).trim();
    args.push('-hf', hfRepo);
  } else {
    modelPath = resolveModelPath(options.modelPath);
    if (!modelPath) {
      throw new Error(
        `Clef-Flash GGUF model not found in ${HF_CLEF_SNAPSHOTS_DIR}. Download ggml-org/Clef-Flash-GGUF:Q4_K_M or add a local GGUF model.`
      );
    }
    args.push('-m', modelPath);
  }

  if (options.loraPath && String(options.loraPath).trim()) {
    const lora = String(options.loraPath).trim();
    if (!fs.existsSync(lora)) {
      throw new Error(`LoRA adapter not found: ${lora}`);
    }
    args.push('--lora', lora);
  }

  args.push(
    '--no-mmproj',
    '--host',
    ep.host,
    '--port',
    String(ep.port),
    '-b',
    String(batchSize),
    '-ub',
    String(batchSize),
    '--metrics'
  );

  if (Number.isFinite(sleepSec) && sleepSec > 0) {
    args.push('--sleep-idle-seconds', String(Math.round(sleepSec)));
  }

  return { args, modelPath, hfRepo, loraPath: options.loraPath || null, source, ep };
}

function buildLaunchdPlistXml(options = {}) {
  const llamaBin = resolveLlamaBinary(options.llamaBin);
  if (!llamaBin) {
    throw new Error('llama binary not found at /opt/homebrew/bin/llama or /usr/local/bin/llama.');
  }
  const { args } = buildServeArgs(options);
  const programArgs = [llamaBin, ...args]
    .map((a) => `    <string>${xmlEsc(a)}</string>`)
    .join('\n');

  return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>${xmlEsc(LAUNCHD_LABEL)}</string>
  <key>ProgramArguments</key>
  <array>
${programArgs}
  </array>
  <key>RunAtLoad</key>
  <true/>
  <key>KeepAlive</key>
  <false/>
  <key>StandardOutPath</key>
  <string>${xmlEsc(LOG_PATH)}</string>
  <key>StandardErrorPath</key>
  <string>${xmlEsc(LOG_PATH)}</string>
  <key>EnvironmentVariables</key>
  <dict>
    <key>PATH</key>
    <string>/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin</string>
  </dict>
</dict>
</plist>
`;
}

function getGuiDomain() {
  const uid = typeof process.getuid === 'function' ? process.getuid() : 501;
  return `gui/${uid}`;
}

function runLaunchctl(args) {
  try {
    const stdout = execFileSync('launchctl', args, {
      encoding: 'utf8',
      timeout: 4000,
      stdio: ['ignore', 'pipe', 'pipe'],
    });
    return { ok: true, stdout, stderr: '' };
  } catch (err) {
    return {
      ok: false,
      stdout: err.stdout ? String(err.stdout) : '',
      stderr: err.stderr ? String(err.stderr) : err.message || String(err),
    };
  }
}

function getLaunchAtBootState() {
  if (process.platform !== 'darwin') {
    return { supported: false, enabled: false, loaded: false, launchdPid: null, plistPath: PLIST_PATH, label: LAUNCHD_LABEL };
  }
  const enabled = fs.existsSync(PLIST_PATH);
  let loaded = false;
  let launchdPid = null;
  const res = runLaunchctl(['print', `${getGuiDomain()}/${LAUNCHD_LABEL}`]);
  if (res.ok) {
    loaded = true;
    const m = res.stdout.match(/\bpid\s*=\s*(\d+)/);
    if (m) launchdPid = Number(m[1]);
  }
  return {
    supported: true,
    enabled,
    loaded,
    launchdPid,
    plistPath: PLIST_PATH,
    label: LAUNCHD_LABEL,
  };
}

function findS1Process(endpoint = DEFAULT_S1_URL, preloadedRows = null) {
  const ep = parseEndpoint(endpoint);
  const rows = Array.isArray(preloadedRows) ? preloadedRows : runPsAux();
  for (const row of rows) {
    const classified = classifyProcess(row);
    if (!classified) continue;
    if (classified.isS1Server) return classified;
    if (
      classified.category === 'local_model_server' &&
      !classified.isOllamaBackend &&
      classified.port === ep.port
    ) {
      return classified;
    }
  }
  return null;
}

function readLogTail(maxLines = 24) {
  try {
    if (!fs.existsSync(LOG_PATH)) return [];
    const stat = fs.statSync(LOG_PATH);
    const bytesToRead = Math.min(stat.size, 16384);
    const fd = fs.openSync(LOG_PATH, 'r');
    const buf = Buffer.alloc(bytesToRead);
    fs.readSync(fd, buf, 0, bytesToRead, Math.max(0, stat.size - bytesToRead));
    fs.closeSync(fd);
    return buf
      .toString('utf8')
      .split(/\r?\n/)
      .filter((l) => l.trim().length > 0)
      .slice(-maxLines);
  } catch {
    return [];
  }
}

async function waitForHealth(endpoint, timeoutMs = 20000, pidToWatch = null) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    const health = await checkHealth(endpoint, 600);
    if (health.state === 'online') return { ok: true, health };
    if (pidToWatch && !isPidAlive(pidToWatch)) {
      const tail = readLogTail(5).join(' | ');
      return { ok: false, error: tail || `S1 server process (PID ${pidToWatch}) exited prematurely.` };
    }
    await sleep(400);
  }
  const finalHealth = await checkHealth(endpoint, 600);
  if (finalHealth.state === 'loading') {
    return { ok: true, health: finalHealth, stillLoading: true };
  }
  return { ok: false, error: 'Timed out waiting for S1 server /health to respond.' };
}

async function startServer(options = {}) {
  const endpoint = options.endpoint || DEFAULT_S1_URL;
  const ep = parseEndpoint(endpoint);
  if (!ep.isLocal) {
    const msg = `Cannot start remote S1 endpoint (${ep.baseUrl}). Point s1Endpoint to 127.0.0.1 to manage locally.`;
    lifecycle.lastError = msg;
    return { ok: false, error: msg };
  }

  // Never spawn a duplicate server if already healthy or running
  const existingHealth = await checkHealth(endpoint, 600);
  const existingProc = findS1Process(endpoint);
  if (existingHealth.state === 'online' || existingProc) {
    lifecycle.lastError = null;
    lifecycle.transition = null;
    return { ok: true, alreadyRunning: true, pid: existingProc?.pid || null };
  }

  lifecycle.transition = 'starting';
  lifecycle.lastError = null;

  try {
    const llamaBin = resolveLlamaBinary(options.llamaBin);
    if (!llamaBin) {
      throw new Error('llama binary not found at /opt/homebrew/bin/llama or /usr/local/bin/llama.');
    }
    const { args } = buildServeArgs(options);
    fs.mkdirSync(ILLUMINATE_DIR, { recursive: true });

    const bootState = getLaunchAtBootState();
    let watchedPid = null;

    if (bootState.supported && bootState.enabled) {
      fs.mkdirSync(LAUNCH_AGENTS_DIR, { recursive: true });
      fs.writeFileSync(PLIST_PATH, buildLaunchdPlistXml(options), 'utf8');
      const domain = getGuiDomain();
      const target = `${domain}/${LAUNCHD_LABEL}`;

      runLaunchctl(['enable', target]);
      if (bootState.loaded) {
        runLaunchctl(['bootout', target]);
        await sleep(200);
      }
      const bootRes = runLaunchctl(['bootstrap', domain, PLIST_PATH]);
      if (!bootRes.ok) {
        const kickRes = runLaunchctl(['kickstart', '-k', target]);
        if (!kickRes.ok) {
          throw new Error(`launchctl start failed: ${bootRes.stderr || kickRes.stderr}`);
        }
      }
      lifecycle.startedAtMs = Date.now();
    } else {
      const logFd = fs.openSync(LOG_PATH, 'a');
      fs.writeSync(logFd, `\n--- [Illuminate] Starting S1 server at ${new Date().toISOString()} ---\n`);
      const child = spawn(llamaBin, args, {
        detached: true,
        stdio: ['ignore', logFd, logFd],
        env: {
          ...process.env,
          PATH: `/opt/homebrew/bin:/usr/local/bin:${process.env.PATH || '/usr/bin:/bin'}`,
        },
      });
      fs.closeSync(logFd);
      child.unref();
      watchedPid = child.pid;
      lifecycle.managedPid = child.pid;
      lifecycle.startedAtMs = Date.now();
    }

    const ready = await waitForHealth(endpoint, 22000, watchedPid);
    if (!ready.ok) {
      lifecycle.lastError = ready.error;
      return { ok: false, error: ready.error };
    }
    const liveProc = findS1Process(endpoint);
    if (liveProc) lifecycle.managedPid = liveProc.pid;
    lifecycle.lastError = null;
    return { ok: true, pid: liveProc?.pid || watchedPid, stillLoading: Boolean(ready.stillLoading) };
  } catch (err) {
    lifecycle.lastError = err.message || String(err);
    return { ok: false, error: lifecycle.lastError };
  } finally {
    lifecycle.transition = null;
  }
}

async function stopServer(options = {}) {
  const endpoint = options.endpoint || DEFAULT_S1_URL;
  lifecycle.transition = 'stopping';
  lifecycle.lastError = null;

  try {
    const bootState = getLaunchAtBootState();
    const proc = findS1Process(endpoint);
    const pidsToStop = new Set();
    if (proc?.pid) pidsToStop.add(proc.pid);
    if (bootState.launchdPid) pidsToStop.add(bootState.launchdPid);
    if (lifecycle.managedPid && isPidAlive(lifecycle.managedPid)) pidsToStop.add(lifecycle.managedPid);

    if (bootState.supported && bootState.loaded && bootState.launchdPid) {
      runLaunchctl(['kill', 'SIGTERM', `${getGuiDomain()}/${LAUNCHD_LABEL}`]);
    }

    for (const pid of pidsToStop) {
      try {
        process.kill(pid, 'SIGTERM');
      } catch {
        // already exited
      }
    }

    const deadline = Date.now() + 3500;
    while (Date.now() < deadline) {
      if (![...pidsToStop].some(isPidAlive)) break;
      await sleep(200);
    }

    for (const pid of pidsToStop) {
      if (isPidAlive(pid)) {
        try {
          process.kill(pid, 'SIGKILL');
        } catch {
          // ignore
        }
      }
    }

    lifecycle.managedPid = null;
    lifecycle.startedAtMs = null;
    return { ok: true, stoppedPids: [...pidsToStop] };
  } catch (err) {
    lifecycle.lastError = err.message || String(err);
    return { ok: false, error: lifecycle.lastError };
  } finally {
    lifecycle.transition = null;
  }
}

async function restartServer(options = {}) {
  lifecycle.transition = 'restarting';
  try {
    await stopServer(options);
    await sleep(300);
    return await startServer(options);
  } finally {
    lifecycle.transition = null;
  }
}

async function setLaunchAtBoot(enabled, options = {}) {
  if (process.platform !== 'darwin') {
    const msg = 'Launch at boot via LaunchAgent is currently supported on macOS only.';
    lifecycle.lastError = msg;
    return { ok: false, error: msg };
  }

  const endpoint = options.endpoint || DEFAULT_S1_URL;
  const domain = getGuiDomain();
  const target = `${domain}/${LAUNCHD_LABEL}`;
  lifecycle.lastError = null;

  try {
    if (enabled) {
      fs.mkdirSync(ILLUMINATE_DIR, { recursive: true });
      fs.mkdirSync(LAUNCH_AGENTS_DIR, { recursive: true });
      const plistXml = buildLaunchdPlistXml(options);

      const existingProc = findS1Process(endpoint);
      const prevBoot = getLaunchAtBootState();
      if (prevBoot.loaded) {
        runLaunchctl(['bootout', target]);
        await sleep(250);
      }
      if (existingProc && existingProc.pid !== prevBoot.launchdPid) {
        await stopServer(options);
        await sleep(250);
      }

      fs.writeFileSync(PLIST_PATH, plistXml, 'utf8');
      runLaunchctl(['enable', target]);
      const bootRes = runLaunchctl(['bootstrap', domain, PLIST_PATH]);
      if (!bootRes.ok) {
        throw new Error(`launchctl bootstrap failed: ${bootRes.stderr}`);
      }
      await waitForHealth(endpoint, 12000);
      return { ok: true, launchAtBoot: getLaunchAtBootState() };
    }

    runLaunchctl(['bootout', target]);
    if (fs.existsSync(PLIST_PATH)) {
      fs.unlinkSync(PLIST_PATH);
    }
    lifecycle.managedPid = null;
    return { ok: true, launchAtBoot: getLaunchAtBootState() };
  } catch (err) {
    lifecycle.lastError = err.message || String(err);
    return { ok: false, error: lifecycle.lastError, launchAtBoot: getLaunchAtBootState() };
  }
}

/**
 * Full live telemetry snapshot combining OS process table, `/health`, optional `/metrics`,
 * LaunchAgent boot state, and log tail. Never fabricates numbers when offline.
 */
async function getTelemetry(options = {}) {
  const endpoint = options.endpoint || DEFAULT_S1_URL;
  const ep = parseEndpoint(endpoint);
  const proc = options.s1Proc !== undefined ? options.s1Proc : findS1Process(endpoint);
  const boot = getLaunchAtBootState();
  const llamaBin = resolveLlamaBinary(options.llamaBin);
  const modelPath = resolveModelPath(options.modelPath);
  const sleepIdleSeconds =
    options.sleepIdleSeconds !== undefined && options.sleepIdleSeconds !== null
      ? Number(options.sleepIdleSeconds)
      : DEFAULT_SLEEP_IDLE_SEC;

  const shouldCheckHealth =
    Boolean(proc) || Boolean(lifecycle.transition) || Boolean(options.checkHealth) || Boolean(options.includeMetrics);
  const health = shouldCheckHealth
    ? await checkHealth(endpoint, 600)
    : { reachable: false, httpStatus: 0, state: 'offline', statusText: 'stopped', error: null };

  let serverStatus = 'offline';
  if (lifecycle.transition) {
    serverStatus = lifecycle.transition;
  } else if (health.state === 'loading') {
    serverStatus = 'loading';
  } else if (health.state === 'online') {
    serverStatus = 'online';
  } else if (proc) {
    serverStatus = 'starting';
  }

  let metrics = null;
  if (options.includeMetrics && (health.state === 'online' || health.state === 'loading')) {
    metrics = await fetchPrometheusMetrics(endpoint, 800);
  }

  const logTail = options.includeLogs ? readLogTail(24) : null;

  return {
    status: serverStatus,
    endpoint: ep.endpoint,
    baseUrl: ep.baseUrl,
    host: ep.host,
    port: ep.port,
    isLocal: ep.isLocal,
    running: Boolean(proc) || health.reachable,
    pid: proc?.pid || boot.launchdPid || null,
    cpuPct: proc ? proc.cpuPct : null,
    memPct: proc ? proc.memPct : null,
    rssMb: proc ? proc.rssMb : null,
    elapsed: proc?.elapsed || null,
    started: proc?.started || null,
    command: proc?.command || null,
    health,
    metrics,
    launchAtBoot: boot,
    config: {
      llamaBin,
      modelPath,
      modelName: modelPath ? path.basename(modelPath) : null,
      sleepIdleSeconds,
      logPath: LOG_PATH,
    },
    transition: lifecycle.transition,
    lastError: lifecycle.lastError,
    logTail,
  };
}

// CLI: `node s1/server.js start|stop|restart|status|boot-on|boot-off`
if (require.main === module) {
  const cmd = process.argv[2] || 'status';
  (async () => {
    let res;
    if (cmd === 'start') res = await startServer();
    else if (cmd === 'stop') res = await stopServer();
    else if (cmd === 'restart') res = await restartServer();
    else if (cmd === 'boot-on') res = await setLaunchAtBoot(true);
    else if (cmd === 'boot-off') res = await setLaunchAtBoot(false);
    else res = await getTelemetry({ checkHealth: true, includeMetrics: true, includeLogs: true });

    console.log(JSON.stringify(res, null, 2));
    if (res && res.ok === false) process.exit(1);
  })().catch((err) => {
    console.error(err.message || err);
    process.exit(1);
  });
}

module.exports = {
  buildServeArgs,
  buildLaunchdPlistXml,
  getLaunchAtBootState,
  findS1Process,
  readLogTail,
  startServer,
  stopServer,
  restartServer,
  setLaunchAtBoot,
  getTelemetry,
};

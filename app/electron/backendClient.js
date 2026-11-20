const { execFileSync, spawn } = require('child_process');
const fs = require('fs');
const http = require('http');
const os = require('os');
const path = require('path');

const DAEMON_HOST = '127.0.0.1';
const DAEMON_PORT = Number(process.env.ILLUMINATE_DAEMON_PORT) || 17171;
const DAEMON_BASE = `http://${DAEMON_HOST}:${DAEMON_PORT}`;

const BACKEND_DIR = path.join(__dirname, '..', '..', 'backend');
const BIN_PATH = path.join(BACKEND_DIR, 'bin', 'illuminate');
const MODELS_DIR = path.join(os.homedir(), '.illuminate', 'models');
const BRAIN_DIR = path.join(os.homedir(), '.gemini', 'antigravity-cli', 'brain');

let daemonChild = null;

function resolveGoBinary() {
  for (const p of ['/opt/homebrew/bin/go', '/usr/local/bin/go', 'go']) {
    if (p === 'go' || fs.existsSync(p)) return p;
  }
  return 'go';
}

function ensureBackendBinary() {
  if (fs.existsSync(BIN_PATH)) return BIN_PATH;
  fs.mkdirSync(path.dirname(BIN_PATH), { recursive: true });
  execFileSync(resolveGoBinary(), ['build', '-o', BIN_PATH, './cmd/illuminate'], {
    cwd: BACKEND_DIR,
    stdio: 'inherit',
  });
  return BIN_PATH;
}

function requestDaemon(method, apiPath, body = null, timeoutMs = 45000) {
  return new Promise((resolve, reject) => {
    const payload = body !== null ? Buffer.from(JSON.stringify(body), 'utf8') : null;
    const req = http.request(
      {
        hostname: DAEMON_HOST,
        port: DAEMON_PORT,
        path: apiPath,
        method,
        timeout: timeoutMs,
        headers: payload
          ? { 'Content-Type': 'application/json', 'Content-Length': payload.length }
          : {},
      },
      (res) => {
        let chunks = '';
        res.on('data', (c) => {
          chunks += c;
        });
        res.on('end', () => {
          try {
            resolve(JSON.parse(chunks));
          } catch (err) {
            reject(new Error(`Invalid JSON from Go daemon (${apiPath}): ${err.message}`));
          }
        });
      }
    );
    req.on('timeout', () => req.destroy(new Error(`Daemon timeout on ${apiPath}`)));
    req.on('error', reject);
    if (payload) req.write(payload);
    req.end();
  });
}

async function isDaemonHealthy() {
  try {
    const res = await requestDaemon('GET', '/api/health', null, 500);
    return Boolean(res && res.ok);
  } catch {
    return false;
  }
}

async function startBackendDaemon() {
  if (await isDaemonHealthy()) return;

  const bin = ensureBackendBinary();
  daemonChild = spawn(bin, ['serve', '--addr', `${DAEMON_HOST}:${DAEMON_PORT}`, '--watch-stdin'], {
    cwd: BACKEND_DIR,
    stdio: ['pipe', 'ignore', 'inherit'],
  });

  const deadline = Date.now() + 5000;
  while (Date.now() < deadline) {
    if (await isDaemonHealthy()) return;
    await new Promise((r) => setTimeout(r, 80));
  }
  throw new Error(`Typed Go backend daemon failed to start on ${DAEMON_BASE}`);
}

function stopBackendDaemon() {
  if (daemonChild) {
    try {
      daemonChild.stdin.end();
      daemonChild.kill('SIGTERM');
    } catch {
      // already exited
    }
    daemonChild = null;
  }
}

module.exports = {
  MODELS_DIR,
  BRAIN_DIR,
  BIN_PATH,
  ensureBackendBinary,
  requestDaemon,
  startBackendDaemon,
  stopBackendDaemon,
};

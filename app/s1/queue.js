const crypto = require('crypto');
const { DEFAULT_S1_URL } = require('./config');
const { DEFAULT_PROBE_BANK } = require('./probes');
const { probeSystemOne } = require('./client');

const OFFLINE_BACKOFF_MS = 5000;
const MAX_HISTORY_POINTS = 40;
const MAX_LATENCY_SAMPLES = 50;
const MAX_RECENT_PROBES = 12;

// Non-blocking single-worker queue & cache (keeps 1s HUD polls instantaneous)
const cacheByAgent = new Map(); // agentId -> { lastHash, lastResult, history: [] }
const pendingByAgent = new Map(); // agentId -> { agentId, stateHash, stateText, endpoint, model, probeBank, turnHint }
let activeJob = null;
let onUpdateCb = null;

const serverState = {
  status: 'idle', // 'idle' | 'online' | 'scoring' | 'offline'
  endpoint: DEFAULT_S1_URL,
  model: null,
  lastLatencyMs: null,
  lastError: null,
  offlineUntilMs: 0,
};

const probeTelemetry = {
  totalRequests: 0,
  successCount: 0,
  errorCount: 0,
  totalInputTokens: 0,
  latenciesMs: [],
  recentProbes: [],
};

function computePercentile(values, pct) {
  if (!values || values.length === 0) return null;
  const sorted = [...values].sort((a, b) => a - b);
  const idx = Math.min(sorted.length - 1, Math.max(0, Math.ceil((pct / 100) * sorted.length) - 1));
  return Math.round(sorted[idx]);
}

function recordProbeSuccess(agentId, result) {
  probeTelemetry.totalRequests += 1;
  probeTelemetry.successCount += 1;
  if (Number.isFinite(result.inputTokens)) {
    probeTelemetry.totalInputTokens += result.inputTokens;
  }
  if (Number.isFinite(result.latencyMs)) {
    probeTelemetry.latenciesMs.push(result.latencyMs);
    if (probeTelemetry.latenciesMs.length > MAX_LATENCY_SAMPLES) {
      probeTelemetry.latenciesMs.shift();
    }
  }
  probeTelemetry.recentProbes.unshift({
    ts: result.evaluatedAt || new Date().toISOString(),
    agentId,
    ok: true,
    pPercent: result.pPercent,
    callout: result.callout,
    tone: result.tone,
    inputTokens: result.inputTokens ?? null,
    latencyMs: result.latencyMs ?? null,
    error: null,
  });
  if (probeTelemetry.recentProbes.length > MAX_RECENT_PROBES) {
    probeTelemetry.recentProbes.pop();
  }
}

function recordProbeFailure(agentId, errMsg) {
  probeTelemetry.totalRequests += 1;
  probeTelemetry.errorCount += 1;
  probeTelemetry.recentProbes.unshift({
    ts: new Date().toISOString(),
    agentId,
    ok: false,
    pPercent: null,
    callout: 'error',
    tone: 'bad',
    inputTokens: null,
    latencyMs: null,
    error: errMsg,
  });
  if (probeTelemetry.recentProbes.length > MAX_RECENT_PROBES) {
    probeTelemetry.recentProbes.pop();
  }
}

function getTelemetrySnapshot() {
  const lats = probeTelemetry.latenciesMs;
  const avgLatencyMs =
    lats.length > 0 ? Math.round(lats.reduce((a, b) => a + b, 0) / lats.length) : null;
  const p95LatencyMs = computePercentile(lats, 95);
  return {
    totalRequests: probeTelemetry.totalRequests,
    successCount: probeTelemetry.successCount,
    errorCount: probeTelemetry.errorCount,
    totalInputTokens: probeTelemetry.totalInputTokens,
    lastLatencyMs: serverState.lastLatencyMs,
    avgLatencyMs,
    p95LatencyMs,
    queueDepth: pendingByAgent.size + (activeJob ? 1 : 0),
    activeAgentId: activeJob ? activeJob.agentId : null,
    recentProbes: probeTelemetry.recentProbes.slice(),
  };
}

function setOnUpdate(cb) {
  onUpdateCb = typeof cb === 'function' ? cb : null;
}

function clearOfflineBackoff() {
  serverState.offlineUntilMs = 0;
  serverState.lastError = null;
  if (serverState.status === 'offline') {
    serverState.status = 'idle';
  }
}

function resetCache() {
  cacheByAgent.clear();
  pendingByAgent.clear();
  clearOfflineBackoff();
}

function getServerStatus() {
  const snap = getTelemetrySnapshot();
  return {
    status: activeJob ? 'scoring' : serverState.status,
    endpoint: serverState.endpoint,
    model: serverState.model,
    lastLatencyMs: serverState.lastLatencyMs,
    avgLatencyMs: snap.avgLatencyMs,
    p95LatencyMs: snap.p95LatencyMs,
    totalRequests: snap.totalRequests,
    successCount: snap.successCount,
    errorCount: snap.errorCount,
    totalInputTokens: snap.totalInputTokens,
    lastError: serverState.lastError,
    queueDepth: snap.queueDepth,
  };
}

async function pingSystemOne(options = {}) {
  const endpoint = (options.endpoint || serverState.endpoint || DEFAULT_S1_URL).trim() || DEFAULT_S1_URL;
  const probeBank = options.probeBank || DEFAULT_PROBE_BANK;
  const model = options.model || 'clef-flash';
  serverState.endpoint = endpoint;
  const sampleState =
    'Goal: Run a quick S1 health probe.\nPlan: Send impulse probes and verify JSON response.\nVerification: HTTP 200 with calibrated noul probabilities.';
  try {
    const result = await probeSystemOne(sampleState, { endpoint, model, probeBank });
    serverState.status = 'online';
    serverState.model = result.model;
    serverState.lastLatencyMs = result.latencyMs;
    serverState.lastError = null;
    serverState.offlineUntilMs = 0;
    recordProbeSuccess('ping', result);
    if (onUpdateCb) onUpdateCb();
    return { ok: true, result };
  } catch (err) {
    const msg = err.message || String(err);
    serverState.status = 'offline';
    serverState.lastError = msg;
    recordProbeFailure('ping', msg);
    if (onUpdateCb) onUpdateCb();
    return { ok: false, error: msg };
  }
}

async function pumpQueue() {
  if (activeJob || pendingByAgent.size === 0) return;

  if (serverState.offlineUntilMs > Date.now()) return;

  const nextKey = pendingByAgent.keys().next().value;
  const job = pendingByAgent.get(nextKey);
  pendingByAgent.delete(nextKey);
  activeJob = job;
  serverState.endpoint = job.endpoint;

  try {
    const result = await probeSystemOne(job.stateText, {
      endpoint: job.endpoint,
      model: job.model,
      probeBank: job.probeBank,
    });
    serverState.status = 'online';
    serverState.model = result.model;
    serverState.lastLatencyMs = result.latencyMs;
    serverState.lastError = null;
    serverState.offlineUntilMs = 0;
    recordProbeSuccess(job.agentId, result);

    const entry = cacheByAgent.get(job.agentId) || { lastHash: null, lastResult: null, history: [] };
    entry.lastHash = job.stateHash;
    entry.lastResult = result;

    const turnNum = job.turnHint > 0 ? job.turnHint : entry.history.length + 1;
    const prev = entry.history[entry.history.length - 1];
    if (prev && prev.turn === turnNum) {
      prev.p = result.pPercent;
      prev.signal = Math.round(result.signalMean * 100);
      prev.entropy = Math.round(result.entropyMean * 100);
    } else {
      entry.history.push({
        turn: turnNum,
        p: result.pPercent,
        signal: Math.round(result.signalMean * 100),
        entropy: Math.round(result.entropyMean * 100),
      });
      if (entry.history.length > MAX_HISTORY_POINTS) entry.history.shift();
    }
    cacheByAgent.set(job.agentId, entry);
  } catch (err) {
    const errMsg = err.message || String(err);
    serverState.status = 'offline';
    serverState.lastError = errMsg;
    serverState.offlineUntilMs = Date.now() + OFFLINE_BACKOFF_MS;
    recordProbeFailure(job.agentId, errMsg);
    pendingByAgent.clear();
  } finally {
    activeJob = null;
    if (onUpdateCb) {
      try {
        onUpdateCb();
      } catch {
        // ignore listener errors
      }
    }
    if (pendingByAgent.size > 0 && Date.now() >= serverState.offlineUntilMs) {
      setImmediate(pumpQueue);
    }
  }
}

/**
 * Non-blocking cache lookup + background S1 impulse evaluation.
 * Never fabricates a heuristic fallback if S1 is scoring or offline.
 */
function getCachedImpulse(agentId, stateText, options = {}) {
  const endpoint = (options.endpoint || DEFAULT_S1_URL).trim() || DEFAULT_S1_URL;
  const probeBank = options.probeBank || DEFAULT_PROBE_BANK;
  const model = options.model || 'clef-flash';
  const modelKey = options.modelId || model;
  serverState.endpoint = endpoint;
  const cleanState = String(stateText || '').trim();
  if (!cleanState) {
    return { status: 'no_context', result: null, history: [], error: null };
  }

  const stateHash = crypto
    .createHash('sha1')
    .update(`${endpoint}\n${modelKey}\n${probeBank}\n${cleanState}`)
    .digest('hex');
  const entry = cacheByAgent.get(agentId) || { lastHash: null, lastResult: null, history: [] };

  if (entry.lastHash === stateHash && entry.lastResult) {
    return {
      status: 'ready',
      result: entry.lastResult,
      history: entry.history.slice(),
      error: null,
    };
  }

  const inBackoff = Date.now() < serverState.offlineUntilMs;
  const isAlreadyActive = activeJob && activeJob.agentId === agentId && activeJob.stateHash === stateHash;
  if (!isAlreadyActive && !inBackoff) {
    pendingByAgent.set(agentId, {
      agentId,
      stateHash,
      stateText: cleanState,
      endpoint,
      model,
      probeBank,
      turnHint: Number(options.turnHint) || 0,
    });
    setImmediate(pumpQueue);
  }

  if (entry.lastResult) {
    return {
      status: inBackoff ? 'offline' : 'updating',
      result: entry.lastResult,
      history: entry.history.slice(),
      error: inBackoff ? serverState.lastError : null,
    };
  }

  if (inBackoff) {
    return {
      status: 'offline',
      result: null,
      history: entry.history.slice(),
      error: serverState.lastError,
    };
  }

  return {
    status: 'scoring',
    result: null,
    history: entry.history.slice(),
    error: null,
  };
}

module.exports = {
  pingSystemOne,
  getCachedImpulse,
  getServerStatus,
  getTelemetrySnapshot,
  setOnUpdate,
  clearOfflineBackoff,
  resetCache,
};

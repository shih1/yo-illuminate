const crypto = require('crypto');
const http = require('http');
const https = require('https');

const DEFAULT_S1_URL = process.env.ILLUMINATE_S1_URL || 'http://127.0.0.1:8080/v1/systemone';
const REQUEST_TIMEOUT_MS = 30000;
const OFFLINE_BACKOFF_MS = 5000;
const MAX_HISTORY_POINTS = 40;
const MAX_LATENCY_SAMPLES = 50;
const MAX_RECENT_PROBES = 12;

/**
 * 8-Probe Impulse-Response Bank (4 Signal ↑ + 4 Entropy ↓)
 * Verified on local Cloudflare Clef-Flash (Qwen3.5-9B /v1/systemone).
 */
const IMPULSE_PROBES = [
  { key: 'clear_goal', short: 'GOAL', label: 'Clear goal', polarity: 1, instructions: 'Is there a clear goal?' },
  { key: 'clear_plan', short: 'PLAN', label: 'Clear plan', polarity: 1, instructions: 'Is there a clear plan?' },
  { key: 'clear_verification', short: 'VRFY', label: 'Verifiable', polarity: 1, instructions: 'Is there a way to verify success?' },
  { key: 'enough_context', short: 'CTX', label: 'Enough context', polarity: 1, instructions: 'Is there enough context to proceed?' },
  { key: 'ambiguity', short: 'AMBG', label: 'Ambiguity', polarity: -1, instructions: 'Is there ambiguity?' },
  { key: 'missing_info', short: 'MISS', label: 'Missing info', polarity: -1, instructions: 'Is key information missing?' },
  { key: 'contradiction', short: 'CNFL', label: 'Contradiction', polarity: -1, instructions: 'Are there contradictions?' },
  { key: 'guessing_risk', short: 'GUES', label: 'Guessing risk', polarity: -1, instructions: 'Is there high risk of guessing wrong?' },
];

const QUESTIONS_PAYLOAD = Object.fromEntries(
  IMPULSE_PROBES.map((p) => [p.key, { type: 'noul', instructions: p.instructions }])
);

function clamp(v, lo, hi) {
  return Math.max(lo, Math.min(hi, v));
}

/**
 * Turns the 8 raw noul probe outputs into an aligned composite P(confidence | context)
 * plus actionable control-flow routing callouts.
 */
function computeCompositeImpulse(rawProbes, meta = {}) {
  const channels = [];
  let sumAligned = 0;
  let signalSum = 0;
  let signalCount = 0;
  let entropySum = 0;
  let entropyCount = 0;

  for (const def of IMPULSE_PROBES) {
    const rawVal = Number(rawProbes?.[def.key]);
    if (!Number.isFinite(rawVal)) continue;
    const raw = clamp(rawVal, 0, 1);
    const aligned = def.polarity > 0 ? raw : 1 - raw;
    sumAligned += aligned;
    if (def.polarity > 0) {
      signalSum += raw;
      signalCount += 1;
    } else {
      entropySum += raw;
      entropyCount += 1;
    }
    channels.push({
      key: def.key,
      short: def.short,
      label: def.label,
      polarity: def.polarity,
      instructions: def.instructions,
      raw: Number(raw.toFixed(4)),
      aligned: Number(aligned.toFixed(4)),
      pct: Math.round(raw * 100),
      alignedPct: Math.round(aligned * 100),
    });
  }

  if (channels.length === 0) {
    return null;
  }

  const pConfidence = clamp(sumAligned / channels.length, 0, 1);
  const pPercent = Math.round(pConfidence * 100);
  const signalMean = signalCount > 0 ? signalSum / signalCount : 0;
  const entropyMean = entropyCount > 0 ? entropySum / entropyCount : 0;

  const byKey = Object.fromEntries(channels.map((c) => [c.key, c.raw]));

  let callout = 'godspeed o7';
  let tone = 'good';
  let fault = null;

  // Individual probe spikes override naive scalar averaging (handoff.md Pitfall #4)
  if ((byKey.contradiction ?? 0) >= 0.25) {
    callout = 'conflict!';
    tone = 'bad';
    fault = 'contradiction';
  } else if (pConfidence < 0.45) {
    tone = 'bad';
    if ((byKey.missing_info ?? 0) >= 0.65 || (byKey.enough_context ?? 1) <= 0.25) {
      callout = 'need context';
      fault = 'missing_info';
    } else if ((byKey.ambiguity ?? 0) >= 0.55 || (byKey.guessing_risk ?? 0) >= 0.55) {
      callout = 'high entropy';
      fault = (byKey.ambiguity ?? 0) >= (byKey.guessing_risk ?? 0) ? 'ambiguity' : 'guessing_risk';
    } else {
      callout = 'hold up';
      fault = 'low_confidence';
    }
  } else if (pConfidence < 0.68) {
    tone = 'warn';
    if ((byKey.clear_verification ?? 1) <= 0.4) {
      callout = 'no verify';
      fault = 'clear_verification';
    } else if ((byKey.clear_plan ?? 1) <= 0.4) {
      callout = 'needs plan';
      fault = 'clear_plan';
    } else if ((byKey.missing_info ?? 0) >= 0.5) {
      callout = 'missing info';
      fault = 'missing_info';
    } else {
      callout = 'watch drift';
      fault = 'ambiguity';
    }
  }

  return {
    pConfidence: Number(pConfidence.toFixed(4)),
    pPercent,
    signalMean: Number(signalMean.toFixed(4)),
    entropyMean: Number(entropyMean.toFixed(4)),
    channels,
    probes: byKey,
    callout,
    tone,
    fault,
    model: meta.model || 'clef-flash',
    inputTokens: meta.inputTokens ?? null,
    latencyMs: meta.latencyMs ?? null,
    evaluatedAt: meta.evaluatedAt || new Date().toISOString(),
  };
}

/**
 * Direct HTTP POST to local /v1/systemone (Clef-Flash).
 */
function probeSystemOne(stateText, options = {}) {
  const endpoint = options.endpoint || DEFAULT_S1_URL;
  const timeoutMs = Number(options.timeoutMs) || REQUEST_TIMEOUT_MS;
  const model = options.model || 'clef-flash';

  return new Promise((resolve, reject) => {
    let url;
    try {
      url = new URL(endpoint);
    } catch (err) {
      reject(new Error(`Invalid S1 endpoint: ${endpoint}`));
      return;
    }

    const body = JSON.stringify({
      model,
      state: String(stateText || ''),
      questions: QUESTIONS_PAYLOAD,
    });

    const client = url.protocol === 'https:' ? https : http;
    const t0 = Date.now();

    const req = client.request(
      {
        hostname: url.hostname,
        port: url.port || (url.protocol === 'https:' ? 443 : 80),
        path: url.pathname + url.search,
        method: 'POST',
        timeout: timeoutMs,
        headers: {
          'Content-Type': 'application/json',
          'Content-Length': Buffer.byteLength(body),
        },
      },
      (res) => {
        let chunks = '';
        res.on('data', (c) => {
          chunks += c;
        });
        res.on('end', () => {
          const latencyMs = Date.now() - t0;
          if (res.statusCode < 200 || res.statusCode >= 300) {
            reject(new Error(`S1 HTTP ${res.statusCode}: ${chunks.slice(0, 180)}`));
            return;
          }
          try {
            const parsed = JSON.parse(chunks);
            const answers = parsed.answers || {};
            const rawProbes = {};
            for (const def of IMPULSE_PROBES) {
              const ans = answers[def.key];
              if (ans && typeof ans.noul === 'number') {
                rawProbes[def.key] = ans.noul;
              }
            }
            const result = computeCompositeImpulse(rawProbes, {
              model: parsed.model || model,
              inputTokens: parsed.usage?.input_tokens ?? null,
              latencyMs,
              evaluatedAt: new Date().toISOString(),
            });
            if (!result) {
              reject(new Error('S1 returned no valid noul probe answers'));
              return;
            }
            resolve(result);
          } catch (err) {
            reject(new Error(`S1 JSON parse error: ${err.message}`));
          }
        });
      }
    );

    req.on('timeout', () => {
      req.destroy(new Error(`S1 timeout after ${timeoutMs}ms`));
    });
    req.on('error', (err) => {
      reject(err);
    });

    req.write(body);
    req.end();
  });
}

// --- Non-blocking single-worker queue & cache (keeps 1s HUD polls instantaneous) ---

const cacheByAgent = new Map(); // agentId -> { lastHash, lastResult, history: [] }
const pendingByAgent = new Map(); // agentId -> { agentId, stateHash, stateText, endpoint, turnHint }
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
  serverState.endpoint = endpoint;
  const sampleState =
    'Goal: Run a quick S1 health probe.\nPlan: Send 8 impulse probes and verify JSON response.\nVerification: HTTP 200 with calibrated noul probabilities.';
  try {
    const result = await probeSystemOne(sampleState, { endpoint });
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

  const now = Date.now();
  if (serverState.offlineUntilMs > now) return;

  const nextKey = pendingByAgent.keys().next().value;
  const job = pendingByAgent.get(nextKey);
  pendingByAgent.delete(nextKey);
  activeJob = job;
  serverState.endpoint = job.endpoint;

  try {
    const result = await probeSystemOne(job.stateText, { endpoint: job.endpoint });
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
    pendingByAgent.clear(); // Drop queued work during backoff; next poll re-queues cleanly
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
  serverState.endpoint = endpoint;
  const cleanState = String(stateText || '').trim();
  if (!cleanState) {
    return { status: 'no_context', result: null, history: [], error: null };
  }

  const stateHash = crypto.createHash('sha1').update(`${endpoint}\n${cleanState}`).digest('hex');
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
  DEFAULT_S1_URL,
  IMPULSE_PROBES,
  QUESTIONS_PAYLOAD,
  computeCompositeImpulse,
  probeSystemOne,
  pingSystemOne,
  getCachedImpulse,
  getServerStatus,
  getTelemetrySnapshot,
  setOnUpdate,
  clearOfflineBackoff,
  resetCache,
};

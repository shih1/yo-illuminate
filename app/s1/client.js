const http = require('http');
const https = require('https');
const { DEFAULT_S1_URL, parseEndpoint } = require('./config');
const { getProbeBank, buildQuestionsPayload, computeCompositeImpulse } = require('./probes');

const REQUEST_TIMEOUT_MS = 30000;

/**
 * Direct HTTP POST to local /v1/systemone (Clef-Flash / compatible S1 server).
 */
function probeSystemOne(stateText, options = {}) {
  const endpoint = options.endpoint || DEFAULT_S1_URL;
  const timeoutMs = Number(options.timeoutMs) || REQUEST_TIMEOUT_MS;
  const model = options.model || 'clef-flash';
  const bank = getProbeBank(options.probeBank);
  const questions = buildQuestionsPayload(bank.id);

  return new Promise((resolve, reject) => {
    let url;
    try {
      url = new URL(endpoint);
    } catch {
      reject(new Error(`Invalid S1 endpoint: ${endpoint}`));
      return;
    }

    const body = JSON.stringify({
      model,
      state: String(stateText || ''),
      questions,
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
            for (const def of bank.probes) {
              const ans = answers[def.key];
              if (ans && typeof ans.noul === 'number') {
                rawProbes[def.key] = ans.noul;
              }
            }
            const result = computeCompositeImpulse(rawProbes, {
              model: parsed.model || model,
              probeBank: bank.id,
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

function httpGetText(urlStr, timeoutMs = 800) {
  return new Promise((resolve) => {
    let url;
    try {
      url = new URL(urlStr);
    } catch {
      resolve({ ok: false, statusCode: 0, body: '', error: 'invalid url' });
      return;
    }
    const client = url.protocol === 'https:' ? https : http;
    const req = client.get(
      {
        hostname: url.hostname,
        port: url.port || (url.protocol === 'https:' ? 443 : 80),
        path: url.pathname + url.search,
        timeout: timeoutMs,
      },
      (res) => {
        let body = '';
        res.on('data', (c) => {
          body += c;
        });
        res.on('end', () => {
          resolve({
            ok: res.statusCode >= 200 && res.statusCode < 300,
            statusCode: res.statusCode,
            body,
            error: null,
          });
        });
      }
    );
    req.on('timeout', () => {
      req.destroy();
      resolve({ ok: false, statusCode: 0, body: '', error: 'timeout' });
    });
    req.on('error', (err) => {
      resolve({ ok: false, statusCode: 0, body: '', error: err.code || err.message || 'error' });
    });
  });
}

async function checkHealth(endpoint = DEFAULT_S1_URL, timeoutMs = 700) {
  const ep = parseEndpoint(endpoint);
  const res = await httpGetText(`${ep.baseUrl}/health`, timeoutMs);
  if (res.statusCode === 200) {
    let parsed = null;
    try {
      parsed = JSON.parse(res.body);
    } catch {
      // plain text ok
    }
    return {
      reachable: true,
      httpStatus: 200,
      state: 'online',
      statusText: parsed?.status || 'ok',
      error: null,
    };
  }
  if (res.statusCode === 503) {
    let parsed = null;
    try {
      parsed = JSON.parse(res.body);
    } catch {
      // ignore
    }
    return {
      reachable: true,
      httpStatus: 503,
      state: 'loading',
      statusText: parsed?.error?.message || 'loading model',
      error: null,
    };
  }
  return {
    reachable: false,
    httpStatus: res.statusCode,
    state: 'offline',
    statusText: res.error || (res.statusCode ? `HTTP ${res.statusCode}` : 'unreachable'),
    error: res.error || (res.statusCode ? `HTTP ${res.statusCode}` : 'unreachable'),
  };
}

/**
 * Minimal zero-dependency Prometheus text parser for llama.cpp `/metrics`.
 */
function parsePrometheusMetrics(text) {
  const out = {};
  if (!text) return out;
  for (const rawLine of String(text).split('\n')) {
    const line = rawLine.trim();
    if (!line || line.startsWith('#')) continue;
    const m = line.match(
      /^([a-zA-Z_:][a-zA-Z0-9_:]*)(?:\{[^}]*\})?\s+([-+]?(?:\d+\.?\d*|\.\d+)(?:[eE][-+]?\d+)?|NaN|[+-]?Inf)/
    );
    if (!m) continue;
    const val = Number(m[2]);
    if (Number.isFinite(val)) out[m[1]] = val;
  }
  return out;
}

async function fetchPrometheusMetrics(endpoint = DEFAULT_S1_URL, timeoutMs = 800) {
  const ep = parseEndpoint(endpoint);
  const res = await httpGetText(`${ep.baseUrl}/metrics`, timeoutMs);
  if (!res.ok) {
    return {
      available: false,
      reason: res.statusCode === 501 ? 'disabled (--metrics not set)' : res.error || `HTTP ${res.statusCode}`,
    };
  }
  const raw = parsePrometheusMetrics(res.body);
  return {
    available: true,
    promptTokensTotal: raw['llamacpp:prompt_tokens_total'] ?? null,
    promptSecondsTotal: raw['llamacpp:prompt_seconds_total'] ?? null,
    promptTokensPerSec: raw['llamacpp:prompt_tokens_seconds'] ?? null,
    tokensPredictedTotal: raw['llamacpp:tokens_predicted_total'] ?? null,
    requestsProcessing: raw['llamacpp:requests_processing'] ?? null,
    requestsDeferred: raw['llamacpp:requests_deferred'] ?? null,
    kvCacheUsageRatio: raw['llamacpp:kv_cache_usage_ratio'] ?? null,
    kvCacheTokens: raw['llamacpp:kv_cache_tokens'] ?? null,
  };
}

module.exports = {
  REQUEST_TIMEOUT_MS,
  probeSystemOne,
  httpGetText,
  checkHealth,
  parsePrometheusMetrics,
  fetchPrometheusMetrics,
};

const fs = require('fs');
const { ILLUMINATE_DIR, BENCHMARKS_PATH, GOLDEN_CASES_PATH, DEFAULT_S1_URL } = require('./config');
const { DEFAULT_PROBE_BANK } = require('./probes');
const { probeSystemOne } = require('./client');

function loadBenchmarks() {
  try {
    if (fs.existsSync(BENCHMARKS_PATH)) {
      const parsed = JSON.parse(fs.readFileSync(BENCHMARKS_PATH, 'utf8'));
      if (parsed && typeof parsed === 'object') return parsed;
    }
  } catch {
    // ignore
  }
  return {};
}

function saveBenchmarks(map) {
  try {
    fs.mkdirSync(ILLUMINATE_DIR, { recursive: true });
    fs.writeFileSync(BENCHMARKS_PATH, JSON.stringify(map, null, 2) + '\n', 'utf8');
  } catch {
    // non-fatal
  }
}

function checkGoldenExpectation(tc, res) {
  const exp = tc.expect || {};
  const failures = [];
  if (typeof exp.minP === 'number' && res.pPercent < exp.minP) {
    failures.push(`P ${res.pPercent}% < ${exp.minP}%`);
  }
  if (typeof exp.maxP === 'number' && res.pPercent > exp.maxP) {
    failures.push(`P ${res.pPercent}% > ${exp.maxP}%`);
  }
  if (exp.tone && res.tone !== exp.tone) {
    failures.push(`tone ${res.tone} != ${exp.tone}`);
  }
  if (exp.expectedCallout && res.probes.contradiction !== undefined && res.callout !== exp.expectedCallout) {
    failures.push(`callout "${res.callout}" != "${exp.expectedCallout}"`);
  }
  if (
    typeof exp.minContradiction === 'number' &&
    res.probes.contradiction !== undefined &&
    res.probes.contradiction < exp.minContradiction
  ) {
    failures.push(`cnfl ${res.probes.contradiction} < ${exp.minContradiction}`);
  }
  if (
    typeof exp.maxContradiction === 'number' &&
    res.probes.contradiction !== undefined &&
    res.probes.contradiction > exp.maxContradiction
  ) {
    failures.push(`cnfl ${res.probes.contradiction} > ${exp.maxContradiction}`);
  }
  return failures;
}

/**
 * Runs the golden context evaluation suite (`tests/golden_contexts.json`) against a target model
 * and persists the summary to ~/.illuminate/s1-benchmarks.json for side-by-side comparison.
 */
async function runGoldenSuite(target, options = {}) {
  const casesPath = options.casesPath || GOLDEN_CASES_PATH;
  if (!fs.existsSync(casesPath)) {
    return { ok: false, error: `Golden suite not found at ${casesPath}` };
  }

  let cases = JSON.parse(fs.readFileSync(casesPath, 'utf8'));
  if (options.filter) {
    cases = cases.filter((c) => c.id.includes(options.filter) || c.bucket.includes(options.filter));
  }

  const endpoint = target.endpoint || DEFAULT_S1_URL;
  const apiModel = target.apiModel || 'clef-flash';
  const probeBank = target.probeBank || DEFAULT_PROBE_BANK;

  const results = [];
  let passedCount = 0;
  let totalLatency = 0;

  for (const tc of cases) {
    const res = await probeSystemOne(tc.state, { endpoint, model: apiModel, probeBank });
    const failures = checkGoldenExpectation(tc, res);
    const passed = failures.length === 0;
    if (passed) passedCount += 1;
    totalLatency += res.latencyMs || 0;

    const item = {
      id: tc.id,
      bucket: tc.bucket,
      passed,
      failures,
      pPercent: res.pPercent,
      tone: res.tone,
      callout: res.callout,
      latencyMs: res.latencyMs,
      inputTokens: res.inputTokens,
      result: options.includeFullResult ? res : undefined,
    };
    results.push(item);
    if (typeof options.onCase === 'function') options.onCase(tc, item, res);
  }

  const goldenCases = results.filter((r) => r.bucket === 'golden_complete');
  const meanGoldenP =
    goldenCases.length > 0
      ? Math.round(goldenCases.reduce((acc, r) => acc + r.pPercent, 0) / goldenCases.length)
      : null;

  const summary = {
    modelId: target.id || apiModel,
    modelName: target.name || apiModel,
    probeBank,
    ranAt: new Date().toISOString(),
    passed: passedCount,
    total: results.length,
    avgLatencyMs: results.length > 0 ? Math.round(totalLatency / results.length) : null,
    meanGoldenP,
    cases: results.map(({ result: _omit, ...lean }) => lean),
  };

  let allBench = null;
  if (options.persist !== false && target.id) {
    allBench = loadBenchmarks();
    allBench[target.id] = summary;
    saveBenchmarks(allBench);
  }

  return { ok: true, benchmark: summary, benchmarks: allBench, fullResults: results };
}

module.exports = {
  loadBenchmarks,
  saveBenchmarks,
  checkGoldenExpectation,
  runGoldenSuite,
};

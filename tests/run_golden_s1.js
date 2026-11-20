#!/usr/bin/env node
/**
 * Golden Context Evaluation Suite for Local System One (Clef-Flash /v1/systemone)
 *
 * Usage:
 *   node tests/run_golden_s1.js
 *   node tests/run_golden_s1.js --filter golden_
 *   node tests/run_golden_s1.js --json
 */

const fs = require('fs');
const path = require('path');
const { DEFAULT_S1_URL, probeSystemOne } = require('../app/systemOne');

const CASES_PATH = path.join(__dirname, 'golden_contexts.json');

function parseArgs(argv) {
  const opts = { filter: null, json: false, endpoint: DEFAULT_S1_URL };
  for (let i = 2; i < argv.length; i++) {
    if (argv[i] === '--filter' && argv[i + 1]) opts.filter = argv[++i];
    else if (argv[i] === '--endpoint' && argv[i + 1]) opts.endpoint = argv[++i];
    else if (argv[i] === '--json') opts.json = true;
  }
  return opts;
}

function checkExpectations(tc, res) {
  const exp = tc.expect || {};
  const failures = [];

  if (typeof exp.minP === 'number' && res.pPercent < exp.minP) {
    failures.push(`pPercent ${res.pPercent}% < minP ${exp.minP}%`);
  }
  if (typeof exp.maxP === 'number' && res.pPercent > exp.maxP) {
    failures.push(`pPercent ${res.pPercent}% > maxP ${exp.maxP}%`);
  }
  if (exp.tone && res.tone !== exp.tone) {
    failures.push(`tone "${res.tone}" !== expected "${exp.tone}"`);
  }
  if (exp.expectedCallout && res.callout !== exp.expectedCallout) {
    failures.push(`callout "${res.callout}" !== expected "${exp.expectedCallout}"`);
  }
  if (typeof exp.minContradiction === 'number' && (res.probes.contradiction ?? 0) < exp.minContradiction) {
    failures.push(`contradiction ${res.probes.contradiction} < ${exp.minContradiction}`);
  }
  if (typeof exp.maxContradiction === 'number' && (res.probes.contradiction ?? 0) > exp.maxContradiction) {
    failures.push(`contradiction ${res.probes.contradiction} > ${exp.maxContradiction}`);
  }
  return failures;
}

function pad(str, len, right = false) {
  const s = String(str);
  if (s.length >= len) return s.slice(0, len);
  return right ? ' '.repeat(len - s.length) + s : s + ' '.repeat(len - s.length);
}

async function main() {
  const opts = parseArgs(process.argv);
  let cases = JSON.parse(fs.readFileSync(CASES_PATH, 'utf8'));
  if (opts.filter) {
    cases = cases.filter((c) => c.id.includes(opts.filter) || c.bucket.includes(opts.filter));
  }

  const results = [];
  let failedCount = 0;

  if (!opts.json) {
    console.log(`\nRunning ${cases.length} golden System One cases against ${opts.endpoint}\n`);
    console.log(
      [
        pad('CASE', 28),
        pad('P%', 4, true),
        pad('SIG', 4, true),
        pad('ENT', 4, true),
        pad('GOAL', 4, true),
        pad('PLAN', 4, true),
        pad('VRFY', 4, true),
        pad('CTX', 4, true),
        pad('AMBG', 4, true),
        pad('MISS', 4, true),
        pad('CNFL', 4, true),
        pad('GUES', 4, true),
        pad('CALLOUT', 13),
        pad('TOK', 4, true),
        pad('SEC', 5, true),
        'STATUS',
      ].join(' ')
    );
    console.log('-'.repeat(118));
  }

  for (const tc of cases) {
    const res = await probeSystemOne(tc.state, { endpoint: opts.endpoint });
    const failures = checkExpectations(tc, res);
    const passed = failures.length === 0;
    if (!passed) failedCount += 1;

    const p = res.probes;
    const pct = (v) => Math.round((v ?? 0) * 100);
    results.push({ id: tc.id, bucket: tc.bucket, passed, failures, result: res });

    if (!opts.json) {
      const targetNote =
        tc.expect?.targetP && res.pPercent < tc.expect.targetP
          ? ` (below ${tc.expect.targetP}% target)`
          : '';
      console.log(
        [
          pad(tc.id, 28),
          pad(`${res.pPercent}%`, 4, true),
          pad(`${pct(res.signalMean)}`, 4, true),
          pad(`${pct(res.entropyMean)}`, 4, true),
          pad(pct(p.clear_goal), 4, true),
          pad(pct(p.clear_plan), 4, true),
          pad(pct(p.clear_verification), 4, true),
          pad(pct(p.enough_context), 4, true),
          pad(pct(p.ambiguity), 4, true),
          pad(pct(p.missing_info), 4, true),
          pad(pct(p.contradiction), 4, true),
          pad(pct(p.guessing_risk), 4, true),
          pad(res.callout, 13),
          pad(res.inputTokens ?? '-', 4, true),
          pad(res.latencyMs ? `${(res.latencyMs / 1000).toFixed(1)}s` : '-', 5, true),
          passed ? `PASS${targetNote}` : `FAIL: ${failures.join('; ')}`,
        ].join(' ')
      );
    }
  }

  if (opts.json) {
    console.log(JSON.stringify({ endpoint: opts.endpoint, failedCount, results }, null, 2));
  } else {
    const golden = results.filter((r) => r.bucket === 'golden_complete');
    if (golden.length > 0) {
      const meanGolden =
        golden.reduce((acc, r) => acc + r.result.pPercent, 0) / golden.length;
      const minGolden = Math.min(...golden.map((r) => r.result.pPercent));
      const maxGolden = Math.max(...golden.map((r) => r.result.pPercent));
      console.log('-'.repeat(118));
      console.log(
        `Golden complete summary (${golden.length} cases): mean=${meanGolden.toFixed(1)}% · range=${minGolden}%–${maxGolden}%`
      );
    }
    console.log(`Suite result: ${results.length - failedCount}/${results.length} passed\n`);
  }

  process.exit(failedCount === 0 ? 0 : 1);
}

main().catch((err) => {
  console.error('Golden suite error:', err.message || err);
  process.exit(2);
});

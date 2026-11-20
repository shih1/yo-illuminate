#!/usr/bin/env node
/**
 * Golden Context Evaluation Suite for Local System One (Clef-Flash /v1/systemone)
 *
 * Usage:
 *   node tests/run_golden_s1.js
 *   node tests/run_golden_s1.js --filter golden_
 *   node tests/run_golden_s1.js --json
 */

const path = require('path');
const { DEFAULT_S1_URL } = require('../app/s1/config');
const { runGoldenSuite } = require('../app/s1/benchmark');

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

function pad(str, len, right = false) {
  const s = String(str);
  if (s.length >= len) return s.slice(0, len);
  return right ? ' '.repeat(len - s.length) + s : s + ' '.repeat(len - s.length);
}

async function main() {
  const opts = parseArgs(process.argv);
  const pct = (v) => Math.round((v ?? 0) * 100);

  if (!opts.json) {
    console.log(`\nRunning golden System One cases against ${opts.endpoint}\n`);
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

  const run = await runGoldenSuite(
    { endpoint: opts.endpoint, apiModel: 'clef-flash', probeBank: 'impulse_8' },
    {
      casesPath: CASES_PATH,
      filter: opts.filter,
      persist: false,
      includeFullResult: true,
      onCase: (tc, item, res) => {
        if (opts.json) return;
        const p = res.probes;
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
            item.passed ? `PASS${targetNote}` : `FAIL: ${item.failures.join('; ')}`,
          ].join(' ')
        );
      },
    }
  );

  if (!run.ok) {
    throw new Error(run.error || 'Golden suite failed');
  }

  const failedCount = run.benchmark.total - run.benchmark.passed;

  if (opts.json) {
    console.log(JSON.stringify({ endpoint: opts.endpoint, failedCount, results: run.fullResults }, null, 2));
  } else {
    const golden = run.fullResults.filter((r) => r.bucket === 'golden_complete');
    if (golden.length > 0) {
      const meanGolden = golden.reduce((acc, r) => acc + r.pPercent, 0) / golden.length;
      const minGolden = Math.min(...golden.map((r) => r.pPercent));
      const maxGolden = Math.max(...golden.map((r) => r.pPercent));
      console.log('-'.repeat(118));
      console.log(
        `Golden complete summary (${golden.length} cases): mean=${meanGolden.toFixed(1)}% · range=${minGolden}%–${maxGolden}%`
      );
    }
    console.log(`Suite result: ${run.benchmark.passed}/${run.benchmark.total} passed\n`);
  }

  process.exit(failedCount === 0 ? 0 : 1);
}

main().catch((err) => {
  console.error('Golden suite error:', err.message || err);
  process.exit(2);
});

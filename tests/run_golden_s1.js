#!/usr/bin/env node
/**
 * Golden Context Evaluation Suite for Local System One (delegates to typed Go backend)
 *
 * Usage:
 *   node tests/run_golden_s1.js
 *   node tests/run_golden_s1.js --json
 */

const { execFileSync } = require('child_process');
const path = require('path');
const { ensureBackendBinary } = require('../app/electron/backendClient');

const bin = ensureBackendBinary();
const isJson = process.argv.includes('--json');

try {
  const out = execFileSync(bin, ['bench'], {
    cwd: path.join(__dirname, '..'),
    encoding: 'utf8',
    maxBuffer: 8 * 1024 * 1024,
  });
  const parsed = JSON.parse(out);
  if (isJson) {
    console.log(JSON.stringify(parsed, null, 2));
  } else {
    const b = parsed.benchmark || {};
    console.log(`\nGolden Suite (${b.modelName || 'active'} · ${b.probeBank || 'impulse_8'})`);
    console.log('-'.repeat(88));
    for (const c of b.cases || []) {
      const lat = c.latencyMs ? `${(c.latencyMs / 1000).toFixed(1)}s` : '-';
      const status = c.passed ? 'PASS' : `FAIL: ${(c.failures || []).join('; ')}`;
      console.log(
        `${String(c.id).padEnd(28)} ${String(c.pPercent + '%').padStart(4)}  ${String(c.callout).padEnd(14)} ${lat.padStart(6)}  ${status}`
      );
    }
    console.log('-'.repeat(88));
    console.log(
      `Result: ${b.passed}/${b.total} passed · avg=${b.avgLatencyMs ? (b.avgLatencyMs / 1000).toFixed(2) + 's' : '-'} · meanGoldenP=${b.meanGoldenP ?? '-'}%\n`
    );
  }
  process.exit(parsed.ok && parsed.benchmark?.passed === parsed.benchmark?.total ? 0 : 1);
} catch (err) {
  console.error('Golden suite error:', err.stdout || err.stderr || err.message);
  process.exit(2);
}

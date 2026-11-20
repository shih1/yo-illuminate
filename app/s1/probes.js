/**
 * Empirically verified System One impulse probe banks & composite confidence math.
 */

const PROBE_BANKS = {
  impulse_8: {
    id: 'impulse_8',
    label: '8-probe Impulse',
    desc: 'Full 4 signal + 4 entropy orthogonal bank (~3.5s)',
    probes: [
      { key: 'clear_goal', short: 'GOAL', label: 'Clear goal', polarity: 1, instructions: 'Is there a clear goal?' },
      { key: 'clear_plan', short: 'PLAN', label: 'Clear plan', polarity: 1, instructions: 'Is there a clear plan?' },
      { key: 'clear_verification', short: 'VRFY', label: 'Verifiable', polarity: 1, instructions: 'Is there a way to verify success?' },
      { key: 'enough_context', short: 'CTX', label: 'Enough context', polarity: 1, instructions: 'Is there enough context to proceed?' },
      { key: 'ambiguity', short: 'AMBG', label: 'Ambiguity', polarity: -1, instructions: 'Is there ambiguity?' },
      { key: 'missing_info', short: 'MISS', label: 'Missing info', polarity: -1, instructions: 'Is key information missing?' },
      { key: 'contradiction', short: 'CNFL', label: 'Contradiction', polarity: -1, instructions: 'Are there contradictions?' },
      { key: 'guessing_risk', short: 'GUES', label: 'Guessing risk', polarity: -1, instructions: 'Is there high risk of guessing wrong?' },
    ],
  },
  fast_5: {
    id: 'fast_5',
    label: '5-probe Fast',
    desc: 'Compact sub-2s bank (plan, verify, ambiguity, missing, conflict)',
    probes: [
      { key: 'clear_plan', short: 'PLAN', label: 'Clear plan', polarity: 1, instructions: 'Is there a clear plan?' },
      { key: 'clear_verification', short: 'VRFY', label: 'Verifiable', polarity: 1, instructions: 'Is there a way to verify success?' },
      { key: 'ambiguity', short: 'AMBG', label: 'Ambiguity', polarity: -1, instructions: 'Is there ambiguity?' },
      { key: 'missing_info', short: 'MISS', label: 'Missing info', polarity: -1, instructions: 'Is key information missing?' },
      { key: 'contradiction', short: 'CNFL', label: 'Contradiction', polarity: -1, instructions: 'Are there contradictions?' },
    ],
  },
  coding_8: {
    id: 'coding_8',
    label: '8-probe Coding Gate',
    desc: 'Strict pre-edit coding rubric',
    probes: [
      { key: 'clear_goal', short: 'GOAL', label: 'Coding goal', polarity: 1, instructions: 'Is there a clear, specific coding goal?' },
      { key: 'clear_verification', short: 'VRFY', label: 'Verify steps', polarity: 1, instructions: 'Are there clear verification steps (tests, commands, or demo criteria) to prove the task is done?' },
      { key: 'clear_checklist_plan', short: 'PLAN', label: 'Checklist plan', polarity: 1, instructions: 'Is there a clear step-by-step checklist plan derived from the context?' },
      { key: 'targets_identified', short: 'FILE', label: 'Targets known', polarity: 1, instructions: 'Are the exact files, functions, or modules to change identified?' },
      { key: 'context_sufficient', short: 'CTX', label: 'Code context', polarity: 1, instructions: 'Does the context provide the relevant code, interfaces, or schemas needed without guessing?' },
      { key: 'bounded_scope', short: 'SCOP', label: 'Bounded scope', polarity: 1, instructions: 'Is the scope tightly bounded with clear boundaries on what to change?' },
      { key: 'edge_cases_specified', short: 'EDGE', label: 'Edge cases', polarity: 1, instructions: 'Are key constraints, error cases, or edge cases specified?' },
      { key: 'decisions_resolved', short: 'DECN', label: 'No ambiguity', polarity: 1, instructions: 'Are all major architecture and design choices already decided without unresolved ambiguities?' },
    ],
  },
};

const DEFAULT_PROBE_BANK = 'impulse_8';
const IMPULSE_PROBES = PROBE_BANKS.impulse_8.probes;

function getProbeBank(bankId) {
  return PROBE_BANKS[bankId] || PROBE_BANKS[DEFAULT_PROBE_BANK];
}

function buildQuestionsPayload(bankId = DEFAULT_PROBE_BANK) {
  const bank = getProbeBank(bankId);
  return Object.fromEntries(
    bank.probes.map((p) => [p.key, { type: 'noul', instructions: p.instructions }])
  );
}

function clamp(v, lo, hi) {
  return Math.max(lo, Math.min(hi, v));
}

/**
 * Turns raw noul probe outputs into an aligned composite P(confidence | context)
 * plus actionable control-flow routing callouts.
 */
function computeCompositeImpulse(rawProbes, meta = {}) {
  const bank = getProbeBank(meta.probeBank);
  const channels = [];
  let sumAligned = 0;
  let signalSum = 0;
  let signalCount = 0;
  let entropySum = 0;
  let entropyCount = 0;

  for (const def of bank.probes) {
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

  // Individual probe spikes override naive scalar averaging
  if ((byKey.contradiction ?? 0) >= 0.25) {
    callout = 'conflict!';
    tone = 'bad';
    fault = 'contradiction';
  } else if (pConfidence < 0.45) {
    tone = 'bad';
    if (
      (byKey.missing_info ?? 0) >= 0.65 ||
      (byKey.enough_context ?? 1) <= 0.25 ||
      (byKey.context_sufficient ?? 1) <= 0.25
    ) {
      callout = 'need context';
      fault = byKey.context_sufficient !== undefined ? 'context_sufficient' : 'missing_info';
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
    } else if ((byKey.clear_plan ?? 1) <= 0.4 || (byKey.clear_checklist_plan ?? 1) <= 0.4) {
      callout = 'needs plan';
      fault = byKey.clear_checklist_plan !== undefined ? 'clear_checklist_plan' : 'clear_plan';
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
    probeBank: bank.id,
    callout,
    tone,
    fault,
    model: meta.model || 'clef-flash',
    inputTokens: meta.inputTokens ?? null,
    latencyMs: meta.latencyMs ?? null,
    evaluatedAt: meta.evaluatedAt || new Date().toISOString(),
  };
}

module.exports = {
  PROBE_BANKS,
  DEFAULT_PROBE_BANK,
  IMPULSE_PROBES,
  getProbeBank,
  buildQuestionsPayload,
  computeCompositeImpulse,
};

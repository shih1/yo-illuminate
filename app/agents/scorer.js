const crypto = require('crypto');
const fs = require('fs');
const path = require('path');
const { findAgents } = require('./processes');
const { truncate, discoverAllTranscripts, parseTranscriptCached } = require('./transcripts');
const { DEFAULT_S1_URL } = require('../s1/config');
const { getCachedImpulse, getServerStatus } = require('../s1/queue');

const MAX_STATE_CHARS = 2200;

function humanizeModel(raw, fallback = 'AGY') {
  if (!raw) return fallback;
  const s = String(raw).toLowerCase();
  if (s.includes('claude')) return 'Claude';
  if (s.includes('gemini') || s.includes('neon')) return 'Gemini';
  if (s.includes('gpt') || s.includes('codex')) return 'Codex';
  if (s.includes('qwen')) return 'Qwen';
  return raw.split(/[-_]/)[0];
}

function extractRepoFromPaths(paths) {
  for (let i = paths.length - 1; i >= 0; i--) {
    const p = paths[i];
    if (!p || typeof p !== 'string') continue;
    const m = p.match(/^\/Users\/[^/]+\/([^/.][^/]*)(?:\/|$)/);
    if (m && !['Desktop', 'Downloads', 'Documents', 'Library'].includes(m[1])) {
      return m[1];
    }
  }
  return null;
}

function inferRole(toolNames, recentCmds) {
  const recent = toolNames.slice(-10);
  const joinedCmds = recentCmds.slice(-6).join(' ').toLowerCase();
  const writes = recent.filter((n) => n === 'write_file' || n === 'edit_file' || n === 'Edit' || n === 'Write').length;
  const reads = recent.filter((n) => n === 'read_file' || n === 'search_web' || n === 'Read').length;
  const cmds = recent.filter((n) => n === 'run_command' || n === 'Bash').length;

  if (/\b(git |gh |ssh )/.test(joinedCmds) && writes === 0) return 'git ops';
  if (/\b(pytest|jest|vitest|cargo test|npm test|debug)/.test(joinedCmds)) return 'debugger';
  if (writes >= 2 && cmds >= 1) return 'code monkey';
  if (writes >= 2) return 'builder';
  if (reads >= 2 && writes === 0) return 'researcher';
  if (cmds >= 2) return 'sys ops';
  return 'code monkey';
}

/**
 * Serializes a bounded, high-signal context string for local S1 /v1/systemone.
 */
function buildSystemOneState({ agentLabel, repo, parsed }) {
  const rootPrompt = parsed.userPrompts[0] || '';
  const latestPrompt = parsed.userPrompts[parsed.userPrompts.length - 1] || '';
  if (!rootPrompt && !latestPrompt) return '';

  const parts = [`Agent: ${agentLabel} in repo ${repo}`];
  if (rootPrompt) parts.push(`Initial User Request:\n${truncate(rootPrompt, 650)}`);
  if (latestPrompt && latestPrompt !== rootPrompt) {
    parts.push(`Latest User Instruction:\n${truncate(latestPrompt, 550)}`);
  }
  if (parsed.recentTrace.length > 0) {
    parts.push(`Recent Actions:\n- ${parsed.recentTrace.slice(-6).join('\n- ')}`);
  }
  if (parsed.latestAssistantNote) {
    parts.push(`Latest Agent Note:\n${truncate(parsed.latestAssistantNote, 350)}`);
  }

  const cacheStr =
    parsed.lastCacheHitRate !== null ? `${Math.round(parsed.lastCacheHitRate * 100)}%` : 'n/a';
  parts.push(
    `Telemetry: turns=${parsed.assistantTurns}, steps=${parsed.stepsCount}, tools=${parsed.toolNames.length}, errors=${parsed.errorCount}, consecutive_errors=${parsed.consecutiveErrors}, repeated_cmds=${parsed.repeatedCmds}, cache_hit=${cacheStr}`
  );

  const combined = parts.join('\n\n');
  return combined.length > MAX_STATE_CHARS ? combined.slice(0, MAX_STATE_CHARS) : combined;
}

function buildScoreBreakdown(res, s1Endpoint) {
  if (!res) return null;
  return {
    engine: 'system-one-impulse',
    model: res.model,
    endpoint: s1Endpoint,
    inputTokens: res.inputTokens,
    latencyMs: res.latencyMs,
    pConfidence: res.pConfidence,
    signalMean: res.signalMean,
    entropyMean: res.entropyMean,
    channels: res.channels,
    fault: res.fault,
    evaluatedAt: res.evaluatedAt,
  };
}

function scoreTranscriptFile(filePath, options = {}) {
  const loopThreshold = Number(options.loopThreshold) || 3;
  const s1Endpoint = options.s1Endpoint || DEFAULT_S1_URL;
  const s1Model = options.s1Model || 'clef-flash';
  const s1ModelId = options.s1ModelId || s1Model;
  const s1ProbeBank = options.s1ProbeBank || undefined;
  const skipS1 = Boolean(options.skipS1);
  const proc = options.proc || null;
  const kind = options.kind || (proc ? proc.kind : 'AGY');

  if (!filePath || !fs.existsSync(filePath)) {
    const repo = proc?.repoFromCwd || 'workspace';
    const psNum = proc?.pid || 0;
    return {
      ok: true,
      id: proc ? `pid:${proc.pid}` : 'empty',
      pid: proc ? proc.pid : null,
      isLive: Boolean(proc),
      kind,
      filePath: filePath || null,
      fileName: 'no transcript yet',
      repo,
      header: `${kind} - ${repo} - PS ${psNum}`,
      sidebarLabel: `${kind} · PS ${psNum}`,
      summary: proc ? truncate(proc.command || 'initializing agent…', 44) : 'no transcript found',
      pwd: proc?.cwd ? `in repo ${repo}` : 'waiting for workspace',
      cwdFull: proc?.cwd || null,
      currentCmd: '"starting session…"',
      impliedObjective: 'waiting for first prompt',
      role: 'booting',
      pOneShot: null,
      pPercent: null,
      impulse: null,
      s1Status: 'no_context',
      history: [],
      scoreBreakdown: null,
      s1bState: 'blind',
      callout: 'no data',
      tone: 'none',
      lastActiveMs: Date.now(),
      contextTokens: 0,
      metrics: { steps: 0, toolCalls: 0, errors: 0, repeatedCmds: 0, cacheHitPct: null, totalTokens: 0, contextTokens: 0 },
      updatedAt: new Date().toISOString(),
    };
  }

  const parsed = parseTranscriptCached(filePath);
  if (!parsed) return scoreTranscriptFile(null, options);

  const latestPrompt = parsed.userPrompts[parsed.userPrompts.length - 1] || '';
  const rootPrompt = parsed.userPrompts[0] || '';
  const repoFromFile =
    extractRepoFromPaths(parsed.seenPaths) || (parsed.claudeCwd ? path.basename(parsed.claudeCwd) : null);
  const repo = proc?.repoFromCwd || repoFromFile || path.basename(process.cwd());
  const agentLabel = humanizeModel(parsed.latestModel, kind);
  const psBadge = proc ? proc.pid : parsed.lastStepIndex;
  const fileHash = crypto.createHash('sha1').update(filePath).digest('hex').slice(0, 8);
  const id = proc ? `pid:${proc.pid}` : `file:${fileHash}`;

  const stateText = buildSystemOneState({ agentLabel, repo, parsed });
  const hasContext = Boolean(stateText);

  let s1Lookup = { status: 'no_context', result: null, history: [], error: null };
  if (hasContext && !skipS1) {
    s1Lookup = getCachedImpulse(id, stateText, {
      endpoint: s1Endpoint,
      model: s1Model,
      modelId: s1ModelId,
      probeBank: s1ProbeBank,
      turnHint: parsed.assistantTurns || 1,
    });
  }

  const res = s1Lookup.result;
  let callout = 'no data';
  let tone = 'none';
  let s1bState = 'blind';

  if (hasContext) {
    s1bState = 'not_done';
    if (parsed.consecutiveErrors >= 2 || parsed.repeatedCmds >= loopThreshold) {
      s1bState = 'done_wrong';
    } else if (
      (parsed.lastStepType === 'PLANNER_RESPONSE' || parsed.lastStepType === 'assistant') &&
      parsed.consecutiveErrors === 0 &&
      parsed.cmdHistory.length > 0 &&
      res &&
      res.pConfidence >= 0.68
    ) {
      s1bState = 'done_correct';
    }

    if (res) {
      callout = res.callout;
      tone = res.tone;
      if ((parsed.repeatedCmds >= loopThreshold || parsed.consecutiveErrors >= 2) && tone !== 'bad') {
        callout = 'loop alert!';
        tone = 'bad';
      }
    } else if (s1Lookup.status === 'scoring') {
      callout = 'probing…';
    } else if (s1Lookup.status === 'offline') {
      callout = 's1 offline';
    }
  }

  return {
    ok: true,
    id,
    pid: proc ? proc.pid : null,
    isLive: Boolean(proc),
    kind,
    filePath,
    fileName: path.basename(filePath),
    repo,
    header: `${agentLabel} - ${repo} - PS ${psBadge}`,
    sidebarLabel: proc ? `${agentLabel} · PS ${proc.pid}` : `${agentLabel} · ${repo}`,
    summary: truncate(
      parsed.latestSummary || `live tail (${parsed.stepsCount} steps, ${parsed.toolNames.length} tools)`,
      44
    ),
    pwd: `in repo ${repo}`,
    cwdFull: proc?.cwd || parsed.claudeCwd || null,
    currentCmd: parsed.latestCmd || '"waiting for tool…"',
    impliedObjective: truncate(latestPrompt || rootPrompt || 'listening to prompt stream', 44),
    role: inferRole(parsed.toolNames, parsed.cmdHistory),
    pOneShot: res ? res.pConfidence : null,
    pPercent: res ? res.pPercent : null,
    impulse: res,
    s1Status: s1Lookup.status,
    s1Error: s1Lookup.error || null,
    history: s1Lookup.history,
    scoreBreakdown: buildScoreBreakdown(res, s1Endpoint),
    s1bState,
    callout,
    tone,
    lastActiveMs: parsed.fileMtimeMs,
    contextTokens: parsed.lastTurnContextTokens,
    metrics: {
      steps: parsed.stepsCount,
      toolCalls: parsed.toolNames.length,
      errors: parsed.errorCount,
      repeatedCmds: parsed.repeatedCmds,
      cacheHitPct: parsed.lastCacheHitRate !== null ? Math.round(parsed.lastCacheHitRate * 100) : null,
      contextTokens: parsed.lastTurnContextTokens,
      totalTokens: parsed.totalInput + parsed.totalCacheRead + parsed.totalOutput,
    },
    updatedAt: new Date().toISOString(),
  };
}

function scoreLocalModelProcess(proc, options = {}) {
  const s1Endpoint = options.s1Endpoint || DEFAULT_S1_URL;
  const modelLabel = proc.modelName || proc.kind || 'local-model';
  const rssGb = (proc.rssMb / 1024).toFixed(1);
  const cpuStr = `${proc.cpuPct.toFixed(1)}% CPU`;
  const memStr = `${rssGb} GB RAM (${proc.memPct.toFixed(0)}%)`;
  const id = `pid:${proc.pid}`;

  const endpoint = proc.port ? `127.0.0.1:${proc.port}` : 'local runtime';
  const ctxInfo = proc.ctxSize ? ` · ctx ${proc.ctxSize}` : '';
  const cmdDisplay = proc.clientCommand
    ? `"${truncate(proc.clientCommand, 34)}"`
    : `"${proc.bin}${proc.ctxSize ? ` -c ${proc.ctxSize}` : ''}"`;

  const baseMetrics = {
    steps: 0,
    toolCalls: 0,
    errors: 0,
    repeatedCmds: 0,
    cacheHitPct: null,
    contextTokens: proc.ctxSize || 0,
    totalTokens: 0,
    cpuPct: proc.cpuPct,
    memPct: proc.memPct,
    rssMb: proc.rssMb,
  };

  // Local System One server itself: honest status, no self-scoring loop
  if (proc.isS1Server) {
    return {
      ok: true,
      id,
      pid: proc.pid,
      isLive: true,
      category: 'local_model',
      kind: proc.kind,
      filePath: proc.modelPath || null,
      fileName: `s1 engine · ${memStr}`,
      repo: modelLabel,
      header: `${proc.kind} - ${modelLabel} - PS ${proc.pid}`,
      sidebarLabel: `${proc.kind} · PS ${proc.pid}`,
      summary: `${cpuStr} · ${memStr} · /v1/systemone`,
      pwd: `${endpoint}${ctxInfo}`,
      cwdFull: proc.cwd || proc.modelPath || null,
      currentCmd: cmdDisplay,
      impliedObjective: 'scoring live agent impulse vectors',
      role: 's1 engine',
      pOneShot: null,
      pPercent: null,
      impulse: null,
      s1Status: 's1_engine',
      s1Error: null,
      history: [],
      scoreBreakdown: null,
      s1bState: proc.cpuPct >= 5 ? 'probing' : 'ready',
      callout: 's1 engine',
      tone: 'none',
      lastActiveMs: proc.cpuPct >= 5 ? Date.now() : Date.now() - 5000,
      contextTokens: proc.ctxSize || 0,
      metrics: baseMetrics,
      updatedAt: new Date().toISOString(),
    };
  }

  let s1Lookup = { status: 'no_context', result: null, history: [], error: null };
  if (proc.cliPrompt && proc.cliPrompt.trim()) {
    s1Lookup = getCachedImpulse(id, `Local Model: ${modelLabel}\nPrompt:\n${proc.cliPrompt.trim()}`, {
      endpoint: s1Endpoint,
      model: options.s1Model || 'clef-flash',
      modelId: options.s1ModelId || options.s1Model || 'clef-flash',
      probeBank: options.s1ProbeBank,
      turnHint: 1,
    });
  }

  const res = s1Lookup.result;
  let callout = 'no context';
  let tone = 'none';
  if (res) {
    callout = res.callout;
    tone = res.tone;
  } else if (s1Lookup.status === 'scoring') {
    callout = 'probing…';
  } else if (s1Lookup.status === 'offline') {
    callout = 's1 offline';
  }

  return {
    ok: true,
    id,
    pid: proc.pid,
    isLive: true,
    category: 'local_model',
    kind: proc.kind,
    filePath: proc.modelPath || null,
    fileName: `${proc.kind.toLowerCase()} · ${memStr}`,
    repo: modelLabel,
    header: `${proc.kind} - ${modelLabel} - PS ${proc.pid}`,
    sidebarLabel: `${proc.kind} · PS ${proc.pid}`,
    summary: `${cpuStr} · ${memStr}${proc.quantization ? ` · ${proc.quantization}` : ''}`,
    pwd: `${endpoint}${ctxInfo}`,
    cwdFull: proc.cwd || proc.modelPath || null,
    currentCmd: cmdDisplay,
    impliedObjective: truncate(proc.cliPrompt || `serving ${modelLabel} locally`, 44),
    role: 'local model',
    pOneShot: res ? res.pConfidence : null,
    pPercent: res ? res.pPercent : null,
    impulse: res,
    s1Status: s1Lookup.status,
    s1Error: s1Lookup.error || null,
    history: s1Lookup.history,
    scoreBreakdown: buildScoreBreakdown(res, s1Endpoint),
    s1bState: proc.cpuPct >= 5 ? 'generating' : 'idle',
    callout,
    tone,
    lastActiveMs: proc.cpuPct >= 5 ? Date.now() : Date.now() - 5000,
    contextTokens: proc.ctxSize || 0,
    metrics: baseMetrics,
    updatedAt: new Date().toISOString(),
  };
}

async function discoverAgents(options = {}) {
  const loopThreshold = Number(options.loopThreshold) || 3;
  const s1Endpoint = options.s1Endpoint || DEFAULT_S1_URL;
  const s1Model = options.s1Model || 'clef-flash';
  const s1ModelId = options.s1ModelId || s1Model;
  const s1ProbeBank = options.s1ProbeBank || undefined;
  const pinnedFiles = Array.isArray(options.pinnedFiles) ? options.pinnedFiles : [];

  const liveProcs = await findAgents();
  const transcripts = discoverAllTranscripts();

  const scoredTranscripts = transcripts.slice(0, 10).map((t) => ({
    meta: t,
    preview: scoreTranscriptFile(t.filePath, { loopThreshold, kind: t.kind, skipS1: true }),
    claimed: false,
  }));

  const agents = [];

  for (const proc of liveProcs) {
    if (proc.category === 'local_model') {
      agents.push(scoreLocalModelProcess(proc, { s1Endpoint, s1Model, s1ModelId, s1ProbeBank }));
      continue;
    }

    let match = scoredTranscripts.find(
      (st) => !st.claimed && st.meta.kind === proc.kind && proc.repoFromCwd && st.preview.repo === proc.repoFromCwd
    );
    if (!match) {
      match = scoredTranscripts.find((st) => !st.claimed && st.meta.kind === proc.kind);
    }
    if (match) {
      match.claimed = true;
      agents.push(
        scoreTranscriptFile(match.meta.filePath, {
          loopThreshold,
          s1Endpoint,
          s1Model,
          s1ModelId,
          s1ProbeBank,
          proc,
          kind: proc.kind,
        })
      );
    } else {
      agents.push(
        scoreTranscriptFile(null, { loopThreshold, s1Endpoint, s1Model, s1ModelId, s1ProbeBank, proc, kind: proc.kind })
      );
    }
  }

  const shownPaths = new Set(agents.map((a) => a.filePath).filter(Boolean));
  for (const fp of pinnedFiles) {
    if (!fp || shownPaths.has(fp) || !fs.existsSync(fp)) continue;
    shownPaths.add(fp);
    agents.push(scoreTranscriptFile(fp, { loopThreshold, s1Endpoint, s1Model, s1ModelId, s1ProbeBank, kind: 'PIN' }));
  }

  const s1Proc = liveProcs.find((p) => p.isS1Server) || null;

  return {
    agents,
    liveCount: liveProcs.length,
    s1Proc,
    s1Server: getServerStatus(),
    updatedAt: new Date().toISOString(),
  };
}

async function inspectLatestTranscript() {
  return discoverAgents();
}

module.exports = {
  discoverAgents,
  scoreTranscriptFile,
  scoreLocalModelProcess,
  inspectLatestTranscript,
};

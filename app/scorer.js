const crypto = require('crypto');
const fs = require('fs');
const os = require('os');
const path = require('path');
const { findAgents } = require('./findAgents');
const {
  DEFAULT_S1_URL,
  computeCompositeImpulse,
  getCachedImpulse,
  getServerStatus,
} = require('./systemOne');

const BRAIN_DIR = path.join(os.homedir(), '.gemini', 'antigravity-cli', 'brain');
const CLAUDE_DIR = path.join(os.homedir(), '.claude', 'projects');
const MAX_STATE_CHARS = 2200;

function cleanUserPrompt(text) {
  if (!text) return '';
  let s = String(text);
  const reqMatch = s.match(/<USER_REQUEST>([\s\S]*?)<\/USER_REQUEST>/i);
  if (reqMatch) s = reqMatch[1];
  s = s.replace(/<ADDITIONAL_METADATA>[\s\S]*?<\/ADDITIONAL_METADATA>/gi, '');
  s = s.replace(/<\/?USER_REQUEST>/gi, '');
  return s.replace(/\s+/g, ' ').trim();
}

function truncate(str, maxLen = 58) {
  if (!str) return '—';
  const clean = String(str).replace(/\s+/g, ' ').trim();
  if (clean.length <= maxLen) return clean;
  return clean.slice(0, maxLen - 1).trimEnd() + '…';
}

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

function formatToolCmd(tc) {
  if (!tc || !tc.name) return null;
  const args = tc.args || tc.arguments || {};
  if (tc.name === 'run_command') {
    const cmd = args.CommandLine || args.command || '';
    return cmd ? `"${truncate(cmd, 34)}"` : '"run_command"';
  }
  if (tc.name === 'write_file' || tc.name === 'edit_file' || tc.name === 'read_file') {
    const p = args.Path || args.path || '';
    const base = p ? path.basename(p) : 'file';
    const verb = tc.name.replace('_file', '');
    return `"${verb} ${truncate(base, 26)}"`;
  }
  return `"${truncate(tc.name, 30)}"`;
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

function discoverAllTranscripts() {
  const found = [];

  // 1. Antigravity CLI transcripts
  if (fs.existsSync(BRAIN_DIR)) {
    try {
      for (const entry of fs.readdirSync(BRAIN_DIR, { withFileTypes: true })) {
        if (!entry.isDirectory()) continue;
        const fullPath = path.join(
          BRAIN_DIR,
          entry.name,
          '.system_generated',
          'logs',
          'transcript_full.jsonl'
        );
        const compactPath = path.join(
          BRAIN_DIR,
          entry.name,
          '.system_generated',
          'logs',
          'transcript.jsonl'
        );
        const candidate = fs.existsSync(fullPath)
          ? fullPath
          : fs.existsSync(compactPath)
            ? compactPath
            : null;
        if (!candidate) continue;
        try {
          const stat = fs.statSync(candidate);
          found.push({
            kind: 'AGY',
            filePath: candidate,
            sessionId: entry.name,
            mtimeMs: stat.mtimeMs,
          });
        } catch {
          // ignore
        }
      }
    } catch {
      // ignore EPERM
    }
  }

  // 2. Claude Code transcripts (~/.claude/projects/*/*.jsonl)
  if (fs.existsSync(CLAUDE_DIR)) {
    try {
      for (const proj of fs.readdirSync(CLAUDE_DIR, { withFileTypes: true })) {
        if (!proj.isDirectory()) continue;
        const projDir = path.join(CLAUDE_DIR, proj.name);
        try {
          for (const f of fs.readdirSync(projDir, { withFileTypes: true })) {
            if (!f.isFile() || !f.name.endsWith('.jsonl')) continue;
            const fp = path.join(projDir, f.name);
            try {
              const stat = fs.statSync(fp);
              found.push({
                kind: 'Claude',
                filePath: fp,
                sessionId: f.name.replace(/\.jsonl$/, ''),
                mtimeMs: stat.mtimeMs,
                claudeProjectDir: proj.name,
              });
            } catch {
              // ignore
            }
          }
        } catch {
          // ignore
        }
      }
    } catch {
      // ignore EPERM
    }
  }

  return found.sort((a, b) => b.mtimeMs - a.mtimeMs);
}

function findLatestTranscript() {
  const all = discoverAllTranscripts();
  return all.length > 0 ? all[0].filePath : null;
}

// --- Cached JSONL transcript parsing (keyed by filePath + mtimeMs + size) ---
const parsedTranscriptCache = new Map();

function parseTranscriptCached(filePath) {
  let stat;
  try {
    stat = fs.statSync(filePath);
  } catch {
    return null;
  }

  const cached = parsedTranscriptCache.get(filePath);
  if (cached && cached.mtimeMs === stat.mtimeMs && cached.size === stat.size) {
    return cached.data;
  }

  const raw = fs.readFileSync(filePath, 'utf8');
  const lines = raw.split('\n').filter((l) => l.trim().length > 0);
  const steps = [];
  for (const line of lines) {
    try {
      steps.push(JSON.parse(line));
    } catch {
      // Ignore partial line being flushed
    }
  }

  let latestModel = null;
  const userPrompts = [];
  const toolNames = [];
  const cmdHistory = [];
  const shellCmdHistory = [];
  const recentTrace = [];
  const seenPaths = [];
  let latestCmd = null;
  let latestSummary = null;
  let latestAssistantNote = '';
  let errorCount = 0;
  let consecutiveErrors = 0;
  let totalInput = 0;
  let totalCacheRead = 0;
  let totalOutput = 0;
  let lastTurnContextTokens = 0;
  let lastCacheHitRate = null;
  let assistantTurns = 0;
  let lastStepIndex = steps.length;
  let lastStepType = null;
  let claudeCwd = null;

  for (const step of steps) {
    if (typeof step.step_index === 'number') lastStepIndex = step.step_index;
    lastStepType = step.type || lastStepType;
    if (step.cwd && typeof step.cwd === 'string') claudeCwd = step.cwd;

    if (step.model) latestModel = step.model;
    if (step.message?.model) latestModel = step.message.model;

    if (step.status === 'ERROR') {
      errorCount += 1;
      consecutiveErrors += 1;
    } else if (step.status === 'DONE') {
      consecutiveErrors = 0;
    }

    // Antigravity token fields
    if (typeof step.input_tokens === 'number' || typeof step.cache_read_tokens === 'number') {
      const inp = step.input_tokens || 0;
      const cache = step.cache_read_tokens || 0;
      const out = step.output_tokens || 0;
      totalInput += inp;
      totalCacheRead += cache;
      totalOutput += out;
      const denom = inp + cache;
      if (denom > 0) {
        lastCacheHitRate = cache / denom;
        lastTurnContextTokens = denom;
      }
    }

    // Claude Code usage fields
    const usage = step.message?.usage;
    if (usage && (typeof usage.input_tokens === 'number' || typeof usage.cache_read_input_tokens === 'number')) {
      const inp = usage.input_tokens || 0;
      const cache = usage.cache_read_input_tokens || 0;
      const out = usage.output_tokens || 0;
      totalInput += inp;
      totalCacheRead += cache;
      totalOutput += out;
      const denom = inp + cache;
      if (denom > 0) {
        lastCacheHitRate = cache / denom;
        lastTurnContextTokens = denom;
      }
    }

    // Antigravity USER_INPUT
    if (step.type === 'USER_INPUT' && step.content) {
      const cleaned = cleanUserPrompt(step.content);
      if (cleaned) userPrompts.push(cleaned);
    }

    // Claude Code user messages
    if (step.type === 'user' && step.message?.content) {
      const content = step.message.content;
      if (typeof content === 'string') {
        const cleaned = cleanUserPrompt(content);
        if (cleaned) userPrompts.push(cleaned);
      } else if (Array.isArray(content)) {
        const textPart = content.find((c) => c && c.type === 'text' && c.text);
        if (textPart) {
          const cleaned = cleanUserPrompt(textPart.text);
          if (cleaned) userPrompts.push(cleaned);
        }
      }
    }

    // Assistant text snippets (gives S1 visibility into agent's plan/status)
    if (step.type === 'PLANNER_RESPONSE') {
      assistantTurns += 1;
      if (typeof step.content === 'string' && step.content.trim()) {
        latestAssistantNote = step.content.trim();
      }
    } else if (step.type === 'assistant') {
      assistantTurns += 1;
      if (typeof step.message?.content === 'string' && step.message.content.trim()) {
        latestAssistantNote = step.message.content.trim();
      } else if (Array.isArray(step.message?.content)) {
        const txt = step.message.content
          .filter((b) => b && b.type === 'text' && b.text)
          .map((b) => b.text)
          .join(' ')
          .trim();
        if (txt) latestAssistantNote = txt;
      }
    }

    // Antigravity tool_calls
    const tcs = Array.isArray(step.tool_calls) ? step.tool_calls : [];
    for (const tc of tcs) {
      if (!tc || !tc.name) continue;
      toolNames.push(tc.name);
      const args = tc.args || tc.arguments || {};
      if (args.Path) seenPaths.push(args.Path);
      if (args.CommandLine) {
        const m = String(args.CommandLine).match(/\/Users\/[^/\s]+\/[^/\s]+/g);
        if (m) seenPaths.push(...m);
      }
      const formatted = formatToolCmd(tc);
      if (formatted) {
        latestCmd = formatted;
        cmdHistory.push(formatted);
        recentTrace.push(`${tc.name}: ${formatted}${step.status === 'ERROR' ? ' [ERROR]' : ''}`);
        if (tc.name === 'run_command') {
          const fullCmd = String(args.CommandLine || args.command || formatted).trim();
          shellCmdHistory.push(fullCmd);
        }
      }
      if (args.toolSummary) latestSummary = args.toolSummary;
    }

    // Claude Code assistant tool_use blocks
    if (Array.isArray(step.message?.content)) {
      for (const blk of step.message.content) {
        if (blk && blk.type === 'tool_use') {
          toolNames.push(blk.name);
          const inp = blk.input || {};
          if (inp.file_path) seenPaths.push(inp.file_path);
          const cmdStr = inp.command
            ? `"${truncate(inp.command, 34)}"`
            : inp.file_path
              ? `"${blk.name.toLowerCase()} ${path.basename(inp.file_path)}"`
              : `"${blk.name}"`;
          latestCmd = cmdStr;
          cmdHistory.push(cmdStr);
          recentTrace.push(`${blk.name}: ${cmdStr}`);
          if (blk.name === 'Bash' && inp.command) {
            shellCmdHistory.push(String(inp.command).trim());
          }
        }
      }
    }
  }

  const recentShellCmds = shellCmdHistory.slice(-8);
  const cmdCounts = new Map();
  let repeatedCmds = 0;
  for (const c of recentShellCmds) {
    const prev = cmdCounts.get(c) || 0;
    if (prev >= 1) repeatedCmds += 1;
    cmdCounts.set(c, prev + 1);
  }

  const data = {
    fileMtimeMs: stat.mtimeMs,
    stepsCount: steps.length,
    assistantTurns,
    latestModel,
    userPrompts,
    toolNames,
    cmdHistory,
    recentTrace: recentTrace.slice(-8),
    seenPaths,
    latestCmd,
    latestSummary,
    latestAssistantNote,
    errorCount,
    consecutiveErrors,
    repeatedCmds,
    totalInput,
    totalCacheRead,
    totalOutput,
    lastTurnContextTokens,
    lastCacheHitRate,
    lastStepIndex,
    lastStepType,
    claudeCwd,
  };

  parsedTranscriptCache.set(filePath, { mtimeMs: stat.mtimeMs, size: stat.size, data });
  return data;
}

/**
 * Serializes a bounded, high-signal context string for Clef-Flash /v1/systemone.
 * Always stays well below -ub 8192 tokens (~4,800 chars ≈ 1,100–1,400 tokens).
 */
function buildSystemOneState({ agentLabel, repo, parsed }) {
  const rootPrompt = parsed.userPrompts[0] || '';
  const latestPrompt = parsed.userPrompts[parsed.userPrompts.length - 1] || '';
  if (!rootPrompt && !latestPrompt) return '';

  const parts = [`Agent: ${agentLabel} in repo ${repo}`];

  if (rootPrompt) {
    parts.push(`Initial User Request:\n${truncate(rootPrompt, 650)}`);
  }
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
  if (!parsed) {
    return scoreTranscriptFile(null, options);
  }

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
  let pOneShot = res ? res.pConfidence : null;
  let pPercent = res ? res.pPercent : null;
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
      tone = 'none';
    } else if (s1Lookup.status === 'offline') {
      callout = 's1 offline';
      tone = 'none';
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
    pOneShot,
    pPercent,
    impulse: res,
    s1Status: s1Lookup.status,
    s1Error: s1Lookup.error || null,
    history: s1Lookup.history,
    scoreBreakdown: res
      ? {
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
        }
      : null,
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

  // Local System One server itself (Clef-Flash): honest status, no self-scoring loop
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
      metrics: {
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
      },
      updatedAt: new Date().toISOString(),
    };
  }

  // Only score local model processes when an actual CLI prompt context exists (Commandment 1)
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
    scoreBreakdown: res
      ? {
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
        }
      : null,
    s1bState: proc.cpuPct >= 5 ? 'generating' : 'idle',
    callout,
    tone,
    lastActiveMs: proc.cpuPct >= 5 ? Date.now() : Date.now() - 5000,
    contextTokens: proc.ctxSize || 0,
    metrics: {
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
    },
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

  // Pre-parse recent transcripts once (skipping S1 calls) to pair live CLI PIDs accurately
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

    // CLI agent: pair with matching transcript (repo/cwd match first, then newest of same kind)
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
      agents.push(scoreTranscriptFile(null, { loopThreshold, s1Endpoint, s1Model, s1ModelId, s1ProbeBank, proc, kind: proc.kind }));
    }
  }

  // Include manually pinned files explicitly chosen by the user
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

// Verified Clef-Flash impulse baselines (from handoff.md) for DEMO playback
function makeDemoAgent(base, rawProbes, history) {
  const impulse = computeCompositeImpulse(rawProbes, {
    model: 'ggml-org/Clef-Flash-GGUF:Q4_K_M',
    inputTokens: 948,
    latencyMs: 3620,
  });
  return {
    ok: true,
    isLive: true,
    s1Status: 'ready',
    pOneShot: impulse.pConfidence,
    pPercent: impulse.pPercent,
    impulse,
    history,
    callout: impulse.callout,
    tone: impulse.tone,
    scoreBreakdown: {
      engine: 'system-one-impulse',
      model: impulse.model,
      endpoint: DEFAULT_S1_URL,
      inputTokens: impulse.inputTokens,
      latencyMs: impulse.latencyMs,
      pConfidence: impulse.pConfidence,
      signalMean: impulse.signalMean,
      entropyMean: impulse.entropyMean,
      channels: impulse.channels,
      fault: impulse.fault,
      evaluatedAt: impulse.evaluatedAt,
    },
    ...base,
  };
}

const DEMO_AGENTS_TIMELINE = [
  [
    makeDemoAgent(
      {
        id: 'demo:793',
        pid: 793,
        kind: 'Claude',
        fileName: 'po-box.jsonl (demo)',
        repo: 'PO-BOX',
        header: 'Claude - PO-BOX - PS 793',
        sidebarLabel: 'Claude · PS 793',
        summary: 'clean spec + tight verification criteria',
        pwd: 'in repo PO-BOX',
        currentCmd: '"git log -n 5"',
        impliedObjective: 'implement webhook signature check',
        role: 'code monkey',
        s1bState: 'not_done',
        contextTokens: 16400,
        metrics: { steps: 4, toolCalls: 3, errors: 0, repeatedCmds: 0, cacheHitPct: 89, totalTokens: 16400 },
      },
      {
        clear_goal: 0.818,
        clear_plan: 0.811,
        clear_verification: 0.889,
        enough_context: 0.59,
        ambiguity: 0.074,
        missing_info: 0.325,
        contradiction: 0.009,
        guessing_risk: 0.144,
      },
      [{ turn: 1, p: 82 }]
    ),
    makeDemoAgent(
      {
        id: 'demo:39258',
        pid: 39258,
        kind: 'AGY',
        fileName: 'yo-illuminate.jsonl (demo)',
        repo: 'yo-illuminate',
        header: 'Gemini - yo-illuminate - PS 39258',
        sidebarLabel: 'Gemini · PS 39258',
        summary: 'composite impulse bank wired to Clef-Flash',
        pwd: 'in repo yo-illuminate',
        currentCmd: '"edit systemOne.js"',
        impliedObjective: 'replace meter with S1 impulse probes',
        role: 'builder',
        s1bState: 'not_done',
        contextTokens: 42100,
        metrics: { steps: 11, toolCalls: 9, errors: 0, repeatedCmds: 0, cacheHitPct: 92, totalTokens: 42100 },
      },
      {
        clear_goal: 0.902,
        clear_plan: 0.845,
        clear_verification: 0.831,
        enough_context: 0.774,
        ambiguity: 0.068,
        missing_info: 0.192,
        contradiction: 0.011,
        guessing_risk: 0.115,
      },
      [
        { turn: 1, p: 79 },
        { turn: 2, p: 85 },
        { turn: 3, p: 87 },
      ]
    ),
  ],
  [
    makeDemoAgent(
      {
        id: 'demo:793',
        pid: 793,
        kind: 'Claude',
        fileName: 'po-box.jsonl (demo)',
        repo: 'PO-BOX',
        header: 'Claude - PO-BOX - PS 793',
        sidebarLabel: 'Claude · PS 793',
        summary: 'contradiction spike (30x) in spec constraints',
        pwd: 'in repo PO-BOX',
        currentCmd: '"npm test --watch"',
        impliedObjective: 'reconciling conflicting webhook headers',
        role: 'debugger',
        s1bState: 'not_done',
        contextTokens: 69200,
        metrics: { steps: 16, toolCalls: 18, errors: 1, repeatedCmds: 1, cacheHitPct: 62, totalTokens: 69200 },
      },
      {
        clear_goal: 0.87,
        clear_plan: 0.595,
        clear_verification: 0.65,
        enough_context: 0.486,
        ambiguity: 0.207,
        missing_info: 0.332,
        contradiction: 0.303,
        guessing_risk: 0.137,
      },
      [
        { turn: 1, p: 82 },
        { turn: 2, p: 70 },
      ]
    ),
    makeDemoAgent(
      {
        id: 'demo:39258',
        pid: 39258,
        kind: 'AGY',
        fileName: 'yo-illuminate.jsonl (demo)',
        repo: 'yo-illuminate',
        header: 'Gemini - yo-illuminate - PS 39258',
        sidebarLabel: 'Gemini · PS 39258',
        summary: 'all checks green · Clef-Flash calibrated',
        pwd: 'in repo yo-illuminate',
        currentCmd: '"git push -u origin main"',
        impliedObjective: 'verify S1 impulse HUD & push',
        role: 'git ops',
        s1bState: 'done_correct',
        contextTokens: 58300,
        metrics: { steps: 19, toolCalls: 16, errors: 0, repeatedCmds: 0, cacheHitPct: 95, totalTokens: 58300 },
      },
      {
        clear_goal: 0.935,
        clear_plan: 0.912,
        clear_verification: 0.928,
        enough_context: 0.884,
        ambiguity: 0.041,
        missing_info: 0.095,
        contradiction: 0.006,
        guessing_risk: 0.062,
      },
      [
        { turn: 1, p: 79 },
        { turn: 2, p: 85 },
        { turn: 3, p: 87 },
        { turn: 4, p: 93 },
      ]
    ),
  ],
  [
    makeDemoAgent(
      {
        id: 'demo:793',
        pid: 793,
        kind: 'Claude',
        fileName: 'po-box.jsonl (demo)',
        repo: 'PO-BOX',
        header: 'Claude - PO-BOX - PS 793',
        sidebarLabel: 'Claude · PS 793',
        summary: 'high entropy · missing key info & guessing',
        pwd: 'in repo PO-BOX',
        currentCmd: '"npm test --watch"',
        impliedObjective: 'guessing mock payload schema blindly',
        role: 'debugger',
        s1bState: 'done_wrong',
        contextTokens: 118500,
        metrics: { steps: 24, toolCalls: 29, errors: 3, repeatedCmds: 3, cacheHitPct: 28, totalTokens: 118500 },
      },
      {
        clear_goal: 0.678,
        clear_plan: 0.133,
        clear_verification: 0.272,
        enough_context: 0.091,
        ambiguity: 0.689,
        missing_info: 0.825,
        contradiction: 0.005,
        guessing_risk: 0.69,
      },
      [
        { turn: 1, p: 82 },
        { turn: 2, p: 70 },
        { turn: 3, p: 37 },
      ]
    ),
    makeDemoAgent(
      {
        id: 'demo:39258',
        pid: 39258,
        kind: 'AGY',
        fileName: 'yo-illuminate.jsonl (demo)',
        repo: 'yo-illuminate',
        header: 'Gemini - yo-illuminate - PS 39258',
        sidebarLabel: 'Gemini · PS 39258',
        summary: 'ready for next prompt',
        pwd: 'in repo yo-illuminate',
        currentCmd: '"npm start"',
        impliedObjective: 'live multi-agent S1 impulse HUD',
        role: 'code monkey',
        s1bState: 'done_correct',
        contextTokens: 64100,
        metrics: { steps: 22, toolCalls: 19, errors: 0, repeatedCmds: 0, cacheHitPct: 94, totalTokens: 64100 },
      },
      {
        clear_goal: 0.91,
        clear_plan: 0.88,
        clear_verification: 0.9,
        enough_context: 0.84,
        ambiguity: 0.06,
        missing_info: 0.12,
        contradiction: 0.008,
        guessing_risk: 0.08,
      },
      [
        { turn: 1, p: 79 },
        { turn: 2, p: 85 },
        { turn: 3, p: 87 },
        { turn: 4, p: 93 },
        { turn: 5, p: 91 },
      ]
    ),
  ],
];

async function inspectLatestTranscript() {
  return discoverAgents();
}

module.exports = {
  BRAIN_DIR,
  CLAUDE_DIR,
  DEMO_AGENTS_TIMELINE,
  findAgents,
  discoverAllTranscripts,
  discoverAgents,
  findLatestTranscript,
  scoreTranscriptFile,
  scoreLocalModelProcess,
  inspectLatestTranscript,
};

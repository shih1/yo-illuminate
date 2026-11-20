const crypto = require('crypto');
const fs = require('fs');
const os = require('os');
const path = require('path');
const { findAgents } = require('./findAgents');

const BRAIN_DIR = path.join(os.homedir(), '.gemini', 'antigravity-cli', 'brain');
const CLAUDE_DIR = path.join(os.homedir(), '.claude', 'projects');

function clamp(v, lo, hi) {
  return Math.max(lo, Math.min(hi, v));
}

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
  const writes = recent.filter((n) => n === 'write_file' || n === 'edit_file').length;
  const reads = recent.filter((n) => n === 'read_file' || n === 'search_web').length;
  const cmds = recent.filter((n) => n === 'run_command').length;

  if (/\b(git |gh |ssh )/.test(joinedCmds) && writes === 0) return 'git ops';
  if (/\b(pytest|jest|vitest|cargo test|npm test|debug)/.test(joinedCmds)) return 'debugger';
  if (writes >= 2 && cmds >= 1) return 'code monkey';
  if (writes >= 2) return 'builder';
  if (reads >= 2 && writes === 0) return 'researcher';
  if (cmds >= 2) return 'sys ops';
  return 'code monkey';
}

function scorePromptS1A(promptText) {
  if (!promptText) {
    return { prob: 0.55, logit: 0.2, reasons: [{ label: 'no prompt yet', delta: 0 }] };
  }
  const p = promptText.trim();
  const words = p.split(/\s+/).filter(Boolean).length;
  let logit = 0.05;
  const reasons = [];

  if (words >= 12 && words <= 180) {
    logit += 0.45;
    reasons.push({ label: `clear length (${words}w)`, delta: +0.45 });
  } else if (words < 6) {
    logit -= 0.65;
    reasons.push({ label: `very short (${words}w)`, delta: -0.65 });
  } else if (words > 400) {
    logit -= 0.15;
    reasons.push({ label: `very long (${words}w)`, delta: -0.15 });
  }

  if (/```/.test(p)) {
    logit += 0.35;
    reasons.push({ label: 'code block', delta: +0.35 });
  }
  if (/\.(py|js|ts|tsx|md|json|yaml|yml|rs|go|sh|html|css|png)\b/i.test(p)) {
    logit += 0.4;
    reasons.push({ label: 'file reference', delta: +0.4 });
  }
  if (/(https?:\/\/|\/Users\/|~\/)/.test(p)) {
    logit += 0.3;
    reasons.push({ label: 'path / URL anchor', delta: +0.3 });
  }
  if (/\b(test|verify|check|spec|schema|private|electron|exact|build)\b/i.test(p)) {
    logit += 0.25;
    reasons.push({ label: 'verifiable intent', delta: +0.25 });
  }
  if (/\b(fix it|make it better|idk|something wrong)\b/i.test(p)) {
    logit -= 0.7;
    reasons.push({ label: 'vague phrasing', delta: -0.7 });
  }

  const prob = clamp(1 / (1 + Math.exp(-logit)), 0.12, 0.94);
  return { prob, logit: Number(logit.toFixed(2)), reasons };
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

function scoreTranscriptFile(filePath, options = {}) {
  const loopThreshold = Number(options.loopThreshold) || 3;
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
      summary: proc ? truncate(proc.args || 'initializing agent…', 44) : 'no transcript found',
      pwd: proc?.cwd ? `in repo ${repo}` : 'waiting for workspace',
      cwdFull: proc?.cwd || null,
      currentCmd: '"starting session…"',
      impliedObjective: 'waiting for first prompt',
      role: 'booting',
      pOneShot: null,
      pPercent: null,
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

  let fileMtimeMs = Date.now();
  try {
    fileMtimeMs = fs.statSync(filePath).mtimeMs;
  } catch {
    // keep now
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
  const seenPaths = [];
  let latestCmd = null;
  let latestSummary = null;
  let errorCount = 0;
  let consecutiveErrors = 0;
  let totalInput = 0;
  let totalCacheRead = 0;
  let totalOutput = 0;
  let lastTurnContextTokens = 0;
  let lastCacheHitRate = null;
  let turnsSinceEdit = 0;
  let lastStepIndex = steps.length;
  let lastStepType = null;
  let claudeCwd = null;
  const history = [];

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

    // Antigravity tool_calls
    const tcs = Array.isArray(step.tool_calls) ? step.tool_calls : [];
    let editedThisStep = false;
    for (const tc of tcs) {
      if (!tc || !tc.name) continue;
      toolNames.push(tc.name);
      const args = tc.args || tc.arguments || {};
      if (args.Path) seenPaths.push(args.Path);
      if (args.CommandLine) {
        const m = String(args.CommandLine).match(/\/Users\/[^/\s]+\/[^/\s]+/g);
        if (m) seenPaths.push(...m);
      }
      if (tc.name === 'write_file' || tc.name === 'edit_file') editedThisStep = true;
      const formatted = formatToolCmd(tc);
      if (formatted) {
        latestCmd = formatted;
        cmdHistory.push(formatted);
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
          if (blk.name === 'Edit' || blk.name === 'Write') editedThisStep = true;
          const cmdStr = inp.command
            ? `"${truncate(inp.command, 34)}"`
            : inp.file_path
              ? `"${blk.name.toLowerCase()} ${path.basename(inp.file_path)}"`
              : `"${blk.name}"`;
          latestCmd = cmdStr;
          cmdHistory.push(cmdStr);
          if (blk.name === 'Bash' && inp.command) {
            shellCmdHistory.push(String(inp.command).trim());
          }
        }
      }
    }

    if (tcs.length > 0 || editedThisStep) {
      turnsSinceEdit = editedThisStep ? 0 : turnsSinceEdit + 1;
    }

    // Record per-turn probability point for time series (X = turn #, Y = probability)
    if (step.type === 'PLANNER_RESPONSE' || step.type === 'assistant') {
      const curPrompt = userPrompts[userPrompts.length - 1] || userPrompts[0] || '';
      let pStep = scorePromptS1A(curPrompt).prob;
      const winShell = shellCmdHistory.slice(-8);
      const seen = new Map();
      let rep = 0;
      for (const c of winShell) {
        const prev = seen.get(c) || 0;
        if (prev >= 1) rep += 1;
        seen.set(c, prev + 1);
      }
      pStep -= Math.min(0.28, rep * 0.09);
      pStep -= Math.min(0.24, consecutiveErrors * 0.12);
      if (lastCacheHitRate !== null && lastCacheHitRate >= 0.7) pStep += 0.06;
      if (turnsSinceEdit === 0 && consecutiveErrors === 0) pStep += 0.05;
      history.push({ turn: history.length + 1, p: Math.round(clamp(pStep, 0.08, 0.96) * 100) });
    }
  }

  const recentCmds = cmdHistory.slice(-8);
  const recentShellCmds = shellCmdHistory.slice(-8);
  const cmdCounts = new Map();
  let repeatedCmds = 0;
  for (const c of recentShellCmds) {
    const prev = cmdCounts.get(c) || 0;
    if (prev >= 1) repeatedCmds += 1;
    cmdCounts.set(c, prev + 1);
  }

  const latestPrompt = userPrompts[userPrompts.length - 1] || '';
  const rootPrompt = userPrompts[0] || '';
  const hasPrompt = Boolean((latestPrompt || rootPrompt).trim());

  let pConfidence = null;
  let pPercent = null;
  let s1a = null;
  const adjustments = [];
  let s1bState = 'blind';
  let callout = 'no data';
  let tone = 'none';

  if (hasPrompt) {
    s1a = scorePromptS1A(latestPrompt || rootPrompt);
    pConfidence = s1a.prob;
    const loopPenalty = Math.min(0.28, repeatedCmds * 0.09);
    if (loopPenalty > 0) {
      pConfidence -= loopPenalty;
      adjustments.push({ label: `${repeatedCmds}x repeat cmd`, delta: -Number(loopPenalty.toFixed(2)) });
    }
    const errPenalty = Math.min(0.24, consecutiveErrors * 0.12);
    if (errPenalty > 0) {
      pConfidence -= errPenalty;
      adjustments.push({ label: `${consecutiveErrors}x error streak`, delta: -Number(errPenalty.toFixed(2)) });
    }
    if (lastCacheHitRate !== null && lastCacheHitRate >= 0.7) {
      pConfidence += 0.06;
      adjustments.push({ label: `warm cache (${Math.round(lastCacheHitRate * 100)}%)`, delta: +0.06 });
    }
    if (turnsSinceEdit === 0 && consecutiveErrors === 0) {
      pConfidence += 0.05;
      adjustments.push({ label: 'fresh file edit', delta: +0.05 });
    }
    pConfidence = clamp(pConfidence, 0.08, 0.96);
    pPercent = Math.round(pConfidence * 100);

    s1bState = 'not_done';
    if (lastStepType === 'PLANNER_RESPONSE' && consecutiveErrors === 0 && recentCmds.length > 0) {
      s1bState = pConfidence >= 0.65 ? 'done_correct' : 'not_done';
    }
    if (consecutiveErrors >= 2 || repeatedCmds >= loopThreshold) {
      s1bState = 'done_wrong';
    }

    callout = 'godspeed o7';
    tone = 'good';
    if (repeatedCmds >= loopThreshold || consecutiveErrors >= 2) {
      callout = 'loop alert!';
      tone = 'bad';
    } else if (pConfidence < 0.45) {
      callout = 'hold up';
      tone = 'bad';
    } else if (pConfidence < 0.65) {
      callout = 'watch drift';
      tone = 'warn';
    }
  }

  const repoFromFile = extractRepoFromPaths(seenPaths) || (claudeCwd ? path.basename(claudeCwd) : null);
  const repo = proc?.repoFromCwd || repoFromFile || path.basename(process.cwd());
  const agentLabel = humanizeModel(latestModel, kind);
  const psBadge = proc ? proc.pid : lastStepIndex;
  const fileHash = crypto.createHash('sha1').update(filePath).digest('hex').slice(0, 8);
  const id = proc ? `pid:${proc.pid}` : `file:${fileHash}`;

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
    summary: truncate(latestSummary || `live tail (${steps.length} steps, ${toolNames.length} tools)`, 44),
    pwd: `in repo ${repo}`,
    cwdFull: proc?.cwd || claudeCwd || null,
    currentCmd: latestCmd || '"waiting for tool…"',
    impliedObjective: truncate(latestPrompt || rootPrompt || 'listening to prompt stream', 44),
    role: inferRole(toolNames, cmdHistory),
    pOneShot: pConfidence !== null ? Number(pConfidence.toFixed(3)) : null,
    pPercent,
    history: hasPrompt ? (history.length > 0 ? history : [{ turn: 1, p: pPercent }]) : [],
    scoreBreakdown: hasPrompt
      ? {
          engine: 'heuristic-v0',
          baseProb: Number(s1a.prob.toFixed(3)),
          baseLogit: s1a.logit,
          promptSignals: s1a.reasons,
          trajectoryAdjustments: adjustments,
        }
      : null,
    s1bState,
    callout,
    tone,
    lastActiveMs: fileMtimeMs,
    contextTokens: lastTurnContextTokens,
    metrics: {
      steps: steps.length,
      toolCalls: toolNames.length,
      errors: errorCount,
      repeatedCmds,
      cacheHitPct: lastCacheHitRate !== null ? Math.round(lastCacheHitRate * 100) : null,
      contextTokens: lastTurnContextTokens,
      totalTokens: totalInput + totalCacheRead + totalOutput,
    },
    updatedAt: new Date().toISOString(),
  };
}

const localHistoryByPid = new Map();

function scoreLocalModelProcess(proc) {
  const modelLabel = proc.modelName || proc.kind || 'local-model';
  const rssGb = (proc.rssMb / 1024).toFixed(1);
  const cpuStr = `${proc.cpuPct.toFixed(1)}% CPU`;
  const memStr = `${rssGb} GB RAM (${proc.memPct.toFixed(0)}%)`;

  // Local model operational health / headroom heuristic
  let score = 0.86;
  const reasons = [];
  if (proc.cpuPct >= 10) {
    reasons.push({ label: `active compute (${cpuStr})`, delta: +0.05 });
    score += 0.05;
  } else {
    reasons.push({ label: `idle / waiting (${cpuStr})`, delta: 0 });
  }

  const adjustments = [];
  if (proc.memPct >= 75) {
    adjustments.push({ label: `high RAM pressure (${proc.memPct.toFixed(0)}%)`, delta: -0.35 });
    score -= 0.35;
  } else if (proc.memPct >= 50) {
    adjustments.push({ label: `heavy RAM load (${rssGb} GB)`, delta: -0.14 });
    score -= 0.14;
  } else {
    adjustments.push({ label: `comfortable RAM (${rssGb} GB)`, delta: +0.04 });
    score += 0.04;
  }

  if (proc.cliPrompt) {
    const promptS1A = scorePromptS1A(proc.cliPrompt);
    reasons.push(...promptS1A.reasons);
    score = score * 0.55 + promptS1A.prob * 0.45;
  }

  score = clamp(score, 0.12, 0.96);
  const pPercent = Math.round(score * 100);

  const hist = localHistoryByPid.get(proc.pid) || [];
  hist.push({ turn: hist.length + 1, p: pPercent });
  if (hist.length > 40) hist.shift();
  localHistoryByPid.set(proc.pid, hist);

  let callout = 'godspeed o7';
  let tone = 'good';
  if (proc.memPct >= 75 || pPercent < 45) {
    callout = 'ram tight!';
    tone = 'bad';
  } else if (pPercent < 65) {
    callout = 'warm load';
    tone = 'warn';
  }

  const endpoint = proc.port ? `127.0.0.1:${proc.port}` : 'local runtime';
  const ctxInfo = proc.ctxSize ? ` · ctx ${proc.ctxSize}` : '';
  const cmdDisplay = proc.clientCommand
    ? `"${truncate(proc.clientCommand, 34)}"`
    : `"${proc.bin}${proc.ctxSize ? ` -c ${proc.ctxSize}` : ''}"`;

  return {
    ok: true,
    id: `pid:${proc.pid}`,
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
    pOneShot: Number(score.toFixed(3)),
    pPercent,
    history: hist.map((pt, i) => ({ turn: i + 1, p: pt.p })),
    scoreBreakdown: {
      engine: 'ps-aux-local-v0',
      baseProb: Number(score.toFixed(3)),
      baseLogit: 0,
      promptSignals: reasons,
      trajectoryAdjustments: adjustments,
    },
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
  const pinnedFiles = Array.isArray(options.pinnedFiles) ? options.pinnedFiles : [];

  const liveProcs = await findAgents();
  const transcripts = discoverAllTranscripts();

  // Pre-score recent transcripts once to pair live CLI PIDs accurately
  const scoredTranscripts = transcripts.slice(0, 10).map((t) => ({
    meta: t,
    preview: scoreTranscriptFile(t.filePath, { loopThreshold, kind: t.kind }),
    claimed: false,
  }));

  const agents = [];

  for (const proc of liveProcs) {
    if (proc.category === 'local_model') {
      agents.push(scoreLocalModelProcess(proc));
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
          proc,
          kind: proc.kind,
        })
      );
    } else {
      agents.push(scoreTranscriptFile(null, { loopThreshold, proc, kind: proc.kind }));
    }
  }

  // Include manually pinned files explicitly chosen by the user
  const shownPaths = new Set(agents.map((a) => a.filePath).filter(Boolean));
  for (const fp of pinnedFiles) {
    if (!fp || shownPaths.has(fp) || !fs.existsSync(fp)) continue;
    shownPaths.add(fp);
    agents.push(scoreTranscriptFile(fp, { loopThreshold, kind: 'PIN' }));
  }

  return {
    agents,
    liveCount: liveProcs.length,
    updatedAt: new Date().toISOString(),
  };
}

const DEMO_AGENTS_TIMELINE = [
  [
    {
      ok: true,
      id: 'demo:793',
      pid: 793,
      isLive: true,
      kind: 'Claude',
      fileName: 'po-box.jsonl (demo)',
      repo: 'PO-BOX',
      header: 'Claude - PO-BOX - PS 793',
      sidebarLabel: 'Claude · PS 793',
      summary: 'clean spec + tight scope on turn 1',
      pwd: 'in repo PO-BOX',
      currentCmd: '"git log -n 5"',
      impliedObjective: 'implement webhook signature check',
      role: 'code monkey',
      pOneShot: 0.84,
      pPercent: 84,
      s1bState: 'not_done',
      callout: 'godspeed o7',
      tone: 'good',
      metrics: { steps: 4, toolCalls: 3, errors: 0, repeatedCmds: 0, cacheHitPct: 89, totalTokens: 16400 },
    },
    {
      ok: true,
      id: 'demo:39258',
      pid: 39258,
      isLive: true,
      kind: 'AGY',
      fileName: 'yo-illuminate.jsonl (demo)',
      repo: 'yo-illuminate',
      header: 'Gemini - yo-illuminate - PS 39258',
      sidebarLabel: 'Gemini · PS 39258',
      summary: 'scaffolding S1 calibration pipeline',
      pwd: 'in repo yo-illuminate',
      currentCmd: '"edit scorer.js"',
      impliedObjective: 'build multi-agent split HUD',
      role: 'architect',
      pOneShot: 0.78,
      pPercent: 78,
      s1bState: 'not_done',
      callout: 'godspeed o7',
      tone: 'good',
      metrics: { steps: 11, toolCalls: 9, errors: 0, repeatedCmds: 0, cacheHitPct: 92, totalTokens: 42100 },
    },
  ],
  [
    {
      ok: true,
      id: 'demo:793',
      pid: 793,
      isLive: true,
      kind: 'Claude',
      fileName: 'po-box.jsonl (demo)',
      repo: 'PO-BOX',
      header: 'Claude - PO-BOX - PS 793',
      sidebarLabel: 'Claude · PS 793',
      summary: 'goal drifting · unstated constraint',
      pwd: 'in repo PO-BOX',
      currentCmd: '"npm test --watch"',
      impliedObjective: 'retrying failing mock test',
      role: 'debugger',
      pOneShot: 0.46,
      pPercent: 46,
      s1bState: 'not_done',
      callout: 'watch drift',
      tone: 'warn',
      metrics: { steps: 16, toolCalls: 18, errors: 1, repeatedCmds: 1, cacheHitPct: 62, totalTokens: 69200 },
    },
    {
      ok: true,
      id: 'demo:39258',
      pid: 39258,
      isLive: true,
      kind: 'AGY',
      fileName: 'yo-illuminate.jsonl (demo)',
      repo: 'yo-illuminate',
      header: 'Gemini - yo-illuminate - PS 39258',
      sidebarLabel: 'Gemini · PS 39258',
      summary: 'all tests green · cache warm',
      pwd: 'in repo yo-illuminate',
      currentCmd: '"git push -u origin main"',
      impliedObjective: 'verify HUD & push release',
      role: 'git ops',
      pOneShot: 0.91,
      pPercent: 91,
      s1bState: 'done_correct',
      callout: 'godspeed o7',
      tone: 'good',
      metrics: { steps: 19, toolCalls: 16, errors: 0, repeatedCmds: 0, cacheHitPct: 95, totalTokens: 58300 },
    },
  ],
  [
    {
      ok: true,
      id: 'demo:793',
      pid: 793,
      isLive: true,
      kind: 'Claude',
      fileName: 'po-box.jsonl (demo)',
      repo: 'PO-BOX',
      header: 'Claude - PO-BOX - PS 793',
      sidebarLabel: 'Claude · PS 793',
      summary: '3x repeated cmd · cache expiring',
      pwd: 'in repo PO-BOX',
      currentCmd: '"npm test --watch"',
      impliedObjective: 'stuck in retry loop on mock',
      role: 'debugger',
      pOneShot: 0.23,
      pPercent: 23,
      s1bState: 'done_wrong',
      callout: 'loop alert!',
      tone: 'bad',
      metrics: { steps: 24, toolCalls: 29, errors: 3, repeatedCmds: 3, cacheHitPct: 28, totalTokens: 118500 },
    },
    {
      ok: true,
      id: 'demo:39258',
      pid: 39258,
      isLive: true,
      kind: 'AGY',
      fileName: 'yo-illuminate.jsonl (demo)',
      repo: 'yo-illuminate',
      header: 'Gemini - yo-illuminate - PS 39258',
      sidebarLabel: 'Gemini · PS 39258',
      summary: 'ready for next prompt',
      pwd: 'in repo yo-illuminate',
      currentCmd: '"npm start"',
      impliedObjective: 'live multi-agent confidence HUD',
      role: 'code monkey',
      pOneShot: 0.88,
      pPercent: 88,
      s1bState: 'done_correct',
      callout: 'godspeed o7',
      tone: 'good',
      metrics: { steps: 22, toolCalls: 19, errors: 0, repeatedCmds: 0, cacheHitPct: 94, totalTokens: 64100 },
    },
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

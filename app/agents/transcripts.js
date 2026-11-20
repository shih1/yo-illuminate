const fs = require('fs');
const os = require('os');
const path = require('path');

const BRAIN_DIR = path.join(os.homedir(), '.gemini', 'antigravity-cli', 'brain');
const CLAUDE_DIR = path.join(os.homedir(), '.claude', 'projects');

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

function discoverAllTranscripts() {
  const found = [];

  if (fs.existsSync(BRAIN_DIR)) {
    try {
      for (const entry of fs.readdirSync(BRAIN_DIR, { withFileTypes: true })) {
        if (!entry.isDirectory()) continue;
        const logsDir = path.join(BRAIN_DIR, entry.name, '.system_generated', 'logs');
        const fullPath = path.join(logsDir, 'transcript_full.jsonl');
        const compactPath = path.join(logsDir, 'transcript.jsonl');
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

// Cached JSONL transcript parsing (keyed by filePath + mtimeMs + size)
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
          shellCmdHistory.push(String(args.CommandLine || args.command || formatted).trim());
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

module.exports = {
  BRAIN_DIR,
  CLAUDE_DIR,
  cleanUserPrompt,
  truncate,
  discoverAllTranscripts,
  findLatestTranscript,
  parseTranscriptCached,
};

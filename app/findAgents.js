const { execFileSync } = require('child_process');
const http = require('http');
const path = require('path');

/**
 * findAgents subsystem — wrapper around `ps aux` + `lsof -d cwd` + Ollama `/api/ps`
 * Detects live coding-agent CLIs (agy, claude, codex, aider, openhands) and
 * active local LLM inference runners (ollama run / llama-server / llama-cli / mlx_lm / vllm).
 */

function parsePsAux(stdout) {
  const rows = [];
  const lines = String(stdout || '').split('\n');
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i].trim();
    if (!line || line.startsWith('USER ')) continue;
    // USER PID %CPU %MEM VSZ RSS TT STAT STARTED TIME COMMAND...
    const m = line.match(
      /^(\S+)\s+(\d+)\s+([\d.]+)\s+([\d.]+)\s+(\d+)\s+(\d+)\s+(\S+)\s+(\S+)\s+(\S+)\s+(\S+)\s+(.*)$/
    );
    if (!m) continue;
    rows.push({
      user: m[1],
      pid: Number(m[2]),
      cpuPct: Number(m[3]),
      memPct: Number(m[4]),
      vszKb: Number(m[5]),
      rssKb: Number(m[6]),
      rssMb: Math.round(Number(m[6]) / 1024),
      tty: m[7],
      stat: m[8],
      started: m[9],
      elapsed: m[10],
      command: m[11] || '',
    });
  }
  return rows;
}

function runPsAux() {
  try {
    const out = execFileSync('ps', ['aux'], {
      encoding: 'utf8',
      timeout: 1500,
      maxBuffer: 4 * 1024 * 1024,
    });
    return parsePsAux(out);
  } catch {
    return [];
  }
}

function resolveCwds(pids) {
  const cwdMap = new Map();
  if (!pids || pids.length === 0) return cwdMap;
  try {
    const out = execFileSync('lsof', ['-a', '-p', pids.join(','), '-d', 'cwd', '-Fn'], {
      encoding: 'utf8',
      timeout: 1500,
    });
    let curPid = null;
    for (const line of out.split('\n')) {
      if (line.startsWith('p')) curPid = Number(line.slice(1));
      else if (line.startsWith('n') && curPid !== null) cwdMap.set(curPid, line.slice(1));
    }
  } catch {
    // lsof optional
  }
  return cwdMap;
}

function queryOllamaPs(timeoutMs = 350) {
  return new Promise((resolve) => {
    const req = http.get(
      { hostname: '127.0.0.1', port: 11434, path: '/api/ps', timeout: timeoutMs },
      (res) => {
        let data = '';
        res.on('data', (chunk) => {
          data += chunk;
        });
        res.on('end', () => {
          try {
            const parsed = JSON.parse(data);
            resolve(Array.isArray(parsed.models) ? parsed.models : []);
          } catch {
            resolve([]);
          }
        });
      }
    );
    req.on('error', () => resolve([]));
    req.on('timeout', () => {
      req.destroy();
      resolve([]);
    });
  });
}

function extractFlag(cmd, flag) {
  const re = new RegExp(`(?:^|\\s)${flag}\\s+(\\S+)`);
  const m = cmd.match(re);
  return m ? m[1] : null;
}

function classifyProcess(row) {
  const cmd = row.command.trim();
  if (!cmd) return null;

  const firstToken = cmd.split(/\s+/)[0];
  const bin = path.basename(firstToken).toLowerCase();
  const cmdLower = cmd.toLowerCase();

  // Exclude shell wrappers, package managers, grep, Electron HUD itself, macOS UI services
  if (
    bin === 'grep' ||
    bin === 'zsh' ||
    bin === 'bash' ||
    bin === 'sh' ||
    bin === 'ruby' ||
    cmdLower.includes('brew.rb') ||
    cmdLower.includes('cursoruiviewservice') ||
    cmdLower.includes('yo-illuminate/app')
  ) {
    return null;
  }

  // 1. Antigravity CLI (`agy`)
  if (bin === 'agy') {
    if (cmdLower.includes('remote-control') || cmdLower.includes('mic-serve')) return null;
    return { category: 'cli_agent', kind: 'AGY', bin, ...row };
  }

  // 2. Claude Code CLI (`claude`)
  if (bin === 'claude' && !cmdLower.includes('claude.app')) {
    return { category: 'cli_agent', kind: 'Claude', bin, ...row };
  }

  // 3. Codex CLI (`codex`)
  if (bin === 'codex') {
    return { category: 'cli_agent', kind: 'Codex', bin, ...row };
  }

  // 4. Aider / OpenHands
  if (bin === 'aider' || /\bpython[\d.]*\s+.*\baider\b/.test(cmdLower)) {
    return { category: 'cli_agent', kind: 'Aider', bin, ...row };
  }
  if (/\bopenhands\b/.test(cmdLower)) {
    return { category: 'cli_agent', kind: 'OpenHands', bin, ...row };
  }

  // 5. Ollama active client (`ollama run <model> [prompt]`)
  if (bin === 'ollama' && /\bollama\s+run\s+(\S+)(?:\s+(.*))?$/.test(cmd)) {
    const m = cmd.match(/\bollama\s+run\s+(\S+)(?:\s+(.*))?$/);
    return {
      category: 'local_model_client',
      kind: 'Ollama',
      bin,
      modelName: m ? m[1] : null,
      cliPrompt: m && m[2] ? m[2].trim() : null,
      ...row,
    };
  }

  // 6. Active llama-server / llama-cli / llama serve (Ollama backend OR standalone llama.cpp!)
  if (bin === 'llama-server' || bin === 'llama-cli' || bin === 'llama') {
    const isOllamaBackend = cmdLower.includes('ollama.app') || cmdLower.includes('.ollama/models');
    const hfModel = extractFlag(cmd, '-hf') || extractFlag(cmd, '--hf-repo');
    const modelPath = extractFlag(cmd, '--model') || extractFlag(cmd, '-m');
    const port = extractFlag(cmd, '--port');
    const ctxSize = extractFlag(cmd, '-c') || extractFlag(cmd, '--ctx-size');
    const resolvedName =
      (hfModel ? hfModel.split('/').pop() : null) ||
      (modelPath && !modelPath.includes('sha256-') ? path.basename(modelPath) : null);
    const isS1Server =
      !isOllamaBackend &&
      (cmdLower.includes('clef-flash') ||
        cmdLower.includes('clef_flash') ||
        cmdLower.includes('openjev') ||
        cmdLower.includes('systemone') ||
        (cmdLower.includes('serve') &&
          cmdLower.includes('--metrics') &&
          cmdLower.includes('-ub 8192')));
    return {
      category: 'local_model_server',
      kind: isOllamaBackend ? 'Ollama' : isS1Server ? 'SystemOne' : 'llama.cpp',
      bin,
      isOllamaBackend,
      isS1Server,
      modelPath: modelPath || hfModel || null,
      modelName: resolvedName,
      port: port ? Number(port) : null,
      ctxSize: ctxSize ? Number(ctxSize) : null,
      ...row,
    };
  }

  // 7. MLX / vLLM local inference servers
  if (/\b(mlx_lm\.server|mlx_lm\.generate|vllm\.entrypoints)\b/.test(cmdLower)) {
    const kind = cmdLower.includes('mlx') ? 'MLX' : 'vLLM';
    const modelName = extractFlag(cmd, '--model');
    const port = extractFlag(cmd, '--port');
    return {
      category: 'local_model_server',
      kind,
      bin,
      modelName,
      port: port ? Number(port) : null,
      ...row,
    };
  }

  return null;
}

/**
 * Main entry point: runs `ps aux` + `lsof` + optional Ollama `/api/ps`,
 * merges Ollama client + backend llama-server rows cleanly, and returns live processes.
 */
async function findAgents() {
  const rawRows = runPsAux();
  const classified = rawRows.map(classifyProcess).filter(Boolean);

  const cliAgents = classified.filter((p) => p.category === 'cli_agent');
  const modelClients = classified.filter((p) => p.category === 'local_model_client');
  const modelServers = classified.filter((p) => p.category === 'local_model_server');

  // Enrich Ollama backends with `/api/ps` metadata (model tag, quant, size)
  const hasOllama = modelClients.length > 0 || modelServers.some((s) => s.isOllamaBackend);
  const ollamaPsModels = hasOllama ? await queryOllamaPs() : [];

  const localModels = [];
  const usedClients = new Set();

  // Pair Ollama llama-server runners with their active `ollama run` client & `/api/ps` info
  for (let i = 0; i < modelServers.length; i++) {
    const srv = modelServers[i];
    let pairedClient = null;
    if (srv.isOllamaBackend) {
      const idx = modelClients.findIndex((_, cIdx) => !usedClients.has(cIdx));
      if (idx !== -1) {
        usedClients.add(idx);
        pairedClient = modelClients[idx];
      }
    }

    const psModel = srv.isOllamaBackend ? ollamaPsModels[i] || ollamaPsModels[0] || null : null;
    const resolvedModel =
      pairedClient?.modelName ||
      psModel?.name ||
      srv.modelName ||
      (srv.isOllamaBackend ? 'ollama-model' : 'llama.cpp');

    localModels.push({
      ...srv,
      category: 'local_model',
      modelName: resolvedModel,
      cliPrompt: pairedClient?.cliPrompt || null,
      clientPid: pairedClient?.pid || null,
      clientCommand: pairedClient?.command || null,
      quantization: psModel?.details?.quantization_level || null,
      paramSize: psModel?.details?.parameter_size || null,
      vramMb: psModel?.size_vram ? Math.round(psModel.size_vram / (1024 * 1024)) : srv.rssMb,
    });
  }

  // Any standalone `ollama run` whose backend server hasn't spawned yet
  modelClients.forEach((cli, idx) => {
    if (usedClients.has(idx)) return;
    localModels.push({
      ...cli,
      category: 'local_model',
      modelName: cli.modelName || 'ollama-model',
    });
  });

  const combined = [...cliAgents, ...localModels];
  const cwdMap = resolveCwds(combined.map((p) => p.pid));

  for (const proc of combined) {
    const cwd = cwdMap.get(proc.pid) || null;
    proc.cwd = cwd;
    proc.repoFromCwd = cwd && cwd !== '/' ? path.basename(cwd) : null;
  }

  return combined.sort((a, b) => {
    if (a.category !== b.category) return a.category === 'cli_agent' ? -1 : 1;
    return b.pid - a.pid;
  });
}

module.exports = {
  parsePsAux,
  runPsAux,
  resolveCwds,
  queryOllamaPs,
  classifyProcess,
  findAgents,
};
